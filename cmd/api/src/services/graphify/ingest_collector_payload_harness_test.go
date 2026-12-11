// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
package graphify_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/services/graphify"
	"github.com/specterops/bloodhound/cmd/api/src/services/graphify/endpoint"
	"github.com/specterops/bloodhound/packages/go/chow/payload"
	"github.com/specterops/bloodhound/packages/go/chow/payload/payloadtest"
	"github.com/specterops/bloodhound/packages/go/ein"
	"github.com/specterops/bloodhound/packages/go/graphschema/common"
	"github.com/specterops/dawgs/graph"
)

// fixedIngestTime is fixed so that the lastseen values written into every update are reproducible.
var fixedIngestTime = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

// idOnlyDatabase satisfies the endpoint resolver without a database. The resolver only uses its
// transaction for endpoints matched by name or property, which would use the nil transaction and panic
// in a resolver worker; prepareIngestFiles rejects payloads with such endpoints before any ingest runs.
type idOnlyDatabase struct {
	graph.Database
}

func (s idOnlyDatabase) ReadTransaction(ctx context.Context, txDelegate graph.TransactionDelegate, options ...graph.TransactionOption) error {
	return txDelegate(nil)
}

// countingBatch stands in for the dawgs batch during benchmarks: it only counts submitted updates.
type countingBatch struct {
	nodeUpdates         int64
	relationshipUpdates int64
}

func (s *countingBatch) UpdateNodeBy(update graph.NodeUpdate) error {
	s.nodeUpdates++
	return nil
}

func (s *countingBatch) UpdateRelationshipBy(update graph.RelationshipUpdate) error {
	s.relationshipUpdates++
	return nil
}

func (s *countingBatch) Nodes() graph.NodeQuery {
	return nil
}

func (s *countingBatch) Relationships() graph.RelationshipQuery {
	return nil
}

// recordedUpdate is the digest of one update's canonical form, plus that form when it was kept.
type recordedUpdate struct {
	digest        [sha256.Size]byte
	canonicalText string
}

// recordingBatch stands in for the dawgs batch during parity tests. It digests a canonical form of
// every submitted update and compares them as a set: production ingest submits some updates in map
// iteration order (AzureHound managed identities, for one), so submission order is not reproducible.
// It can keep each update's digest or canonical text so that a mismatch can be traced to an update.
type recordingBatch struct {
	nodeUpdates         int64
	relationshipUpdates int64
	keepCanonicalText   bool
	updates             []recordedUpdate
	scratch             bytes.Buffer
}

func newRecordingBatch(keepCanonicalText bool) *recordingBatch {
	return &recordingBatch{
		keepCanonicalText: keepCanonicalText,
	}
}

func (s *recordingBatch) UpdateNodeBy(update graph.NodeUpdate) error {
	s.nodeUpdates++
	s.scratch.Reset()
	s.scratch.WriteString("node ")
	writeCanonicalKind(&s.scratch, update.IdentityKind)
	writeCanonicalStrings(&s.scratch, update.IdentityProperties)
	writeCanonicalNode(&s.scratch, update.Node)
	s.record()

	return nil
}

func (s *recordingBatch) UpdateRelationshipBy(update graph.RelationshipUpdate) error {
	s.relationshipUpdates++
	s.scratch.Reset()
	s.scratch.WriteString("relationship ")

	if update.Relationship == nil {
		s.scratch.WriteString("<nil>")
	} else {
		writeCanonicalKind(&s.scratch, update.Relationship.Kind)
		writeCanonicalProperties(&s.scratch, update.Relationship.Properties)
	}

	writeCanonicalStrings(&s.scratch, update.IdentityProperties)
	s.scratch.WriteString(" start ")
	writeCanonicalKind(&s.scratch, update.StartIdentityKind)
	writeCanonicalStrings(&s.scratch, update.StartIdentityProperties)
	writeCanonicalNode(&s.scratch, update.Start)
	s.scratch.WriteString(" end ")
	writeCanonicalKind(&s.scratch, update.EndIdentityKind)
	writeCanonicalStrings(&s.scratch, update.EndIdentityProperties)
	writeCanonicalNode(&s.scratch, update.End)
	s.record()

	return nil
}

func (s *recordingBatch) Nodes() graph.NodeQuery {
	return nil
}

func (s *recordingBatch) Relationships() graph.RelationshipQuery {
	return nil
}

func (s *recordingBatch) record() {
	update := recordedUpdate{digest: sha256.Sum256(s.scratch.Bytes())}

	if s.keepCanonicalText {
		update.canonicalText = s.scratch.String()
	}

	s.updates = append(s.updates, update)
}

// sortedUpdates returns the recorded updates ordered by digest, which makes their order independent
// of submission order.
func (s *recordingBatch) sortedUpdates() []recordedUpdate {
	sorted := append([]recordedUpdate(nil), s.updates...)

	sort.Slice(sorted, func(left, right int) bool {
		return bytes.Compare(sorted[left].digest[:], sorted[right].digest[:]) < 0
	})

	return sorted
}

// setDigest digests every recorded update as a set.
func (s *recordingBatch) setDigest() string {
	var setDigest = sha256.New()

	for _, update := range s.sortedUpdates() {
		setDigest.Write(update.digest[:])
	}

	return hex.EncodeToString(setDigest.Sum(nil))
}

// shortUpdateDigests returns a short digest per update, ordered by digest.
func (s *recordingBatch) shortUpdateDigests() []string {
	var (
		sorted       = s.sortedUpdates()
		shortDigests = make([]string, len(sorted))
	)

	for index, update := range sorted {
		shortDigests[index] = hex.EncodeToString(update.digest[:8])
	}

	return shortDigests
}

func writeCanonicalKind(buffer *bytes.Buffer, kind graph.Kind) {
	if kind == nil {
		buffer.WriteString("<nil>")
	} else {
		buffer.WriteString(strconv.Quote(kind.String()))
	}
}

func writeCanonicalKinds(buffer *bytes.Buffer, kinds graph.Kinds) {
	buffer.WriteByte('[')
	for index, kind := range kinds {
		if index > 0 {
			buffer.WriteByte(',')
		}
		writeCanonicalKind(buffer, kind)
	}
	buffer.WriteByte(']')
}

func writeCanonicalStrings(buffer *bytes.Buffer, values []string) {
	buffer.WriteByte('[')
	for index, value := range values {
		if index > 0 {
			buffer.WriteByte(',')
		}
		buffer.WriteString(strconv.Quote(value))
	}
	buffer.WriteByte(']')
}

func writeCanonicalNode(buffer *bytes.Buffer, node *graph.Node) {
	if node == nil {
		buffer.WriteString("<nil>")
		return
	}

	buffer.WriteString("kinds=")
	writeCanonicalKinds(buffer, node.Kinds)
	buffer.WriteString(" added=")
	writeCanonicalKinds(buffer, node.AddedKinds)
	buffer.WriteString(" deleted=")
	writeCanonicalKinds(buffer, node.DeletedKinds)
	buffer.WriteByte(' ')
	writeCanonicalProperties(buffer, node.Properties)
}

func writeCanonicalProperties(buffer *bytes.Buffer, properties *graph.Properties) {
	if properties == nil {
		buffer.WriteString("props=<nil>")
		return
	}

	var maskedProperties map[string]any

	if properties.Map != nil {
		maskedProperties = make(map[string]any, len(properties.Map))
		for key, value := range properties.Map {
			if _, isLifecycle := lifecycleProperties[key]; isLifecycle || isWallClockLastCollected(key, value) {
				maskedProperties[key] = lifecycleMask(fmt.Sprintf("%T", value))
			} else {
				maskedProperties[key] = value
			}
		}
	}

	buffer.WriteString("props=")
	writeCanonicalValue(buffer, reflect.ValueOf(maskedProperties))
	buffer.WriteString(" deleted=")
	writeCanonicalStrings(buffer, sortedKeys(properties.Deleted))
	buffer.WriteString(" modified=")
	writeCanonicalStrings(buffer, sortedKeys(properties.Modified))
}

// lifecycleProperties are timestamps ingest stamps onto entities rather than values decoded from the payload, so
// the canonical form records only their presence and type. Ingest does not stamp firstseen (post-processing does),
// so a payload's firstseen stays part of the canonical form.
var lifecycleProperties = map[string]struct{}{
	common.LastSeen.String(): {},
}

// isWallClockLastCollected reports whether value is a lastcollected timestamp ingest took from the wall clock
// rather than from the ingest time, as it does for the CA registry node. Only those are masked: every other
// lastcollected value, whether stamped from fixedIngestTime or supplied by the payload, stays in the canonical form.
func isWallClockLastCollected(key string, value any) bool {
	timeValue, isTime := value.(time.Time)
	return key == common.LastCollected.String() && isTime && !timeValue.Equal(fixedIngestTime)
}

// lifecycleMask stands in for a lifecycle property's value and holds the value's Go type.
type lifecycleMask string

func sortedKeys(set map[string]struct{}) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}

	sort.Strings(keys)
	return keys
}

// writeCanonicalValue writes a deterministic, type-annotated form of value: maps are written in
// sorted key order and every scalar carries its Go type, so int64(1) and float64(1) differ.
func writeCanonicalValue(buffer *bytes.Buffer, value reflect.Value) {
	if !value.IsValid() {
		buffer.WriteString("nil")
		return
	}

	if timeValue, isTime := value.Interface().(time.Time); isTime {
		buffer.WriteString("time(" + timeValue.UTC().Format(time.RFC3339Nano) + ")")
		return
	}

	switch value.Kind() {
	case reflect.Interface, reflect.Pointer:
		if value.IsNil() {
			buffer.WriteString(value.Type().String() + "(nil)")
		} else {
			writeCanonicalValue(buffer, value.Elem())
		}
	case reflect.String:
		buffer.WriteString(value.Type().String() + "(" + strconv.Quote(value.String()) + ")")
	case reflect.Slice, reflect.Array:
		if value.Kind() == reflect.Slice && value.IsNil() {
			buffer.WriteString(value.Type().String() + "(nil)")
			return
		}

		buffer.WriteString(value.Type().String() + "[")
		for index := 0; index < value.Len(); index++ {
			if index > 0 {
				buffer.WriteByte(',')
			}
			writeCanonicalValue(buffer, value.Index(index))
		}
		buffer.WriteByte(']')
	case reflect.Map:
		if value.IsNil() {
			buffer.WriteString(value.Type().String() + "(nil)")
			return
		}

		var (
			mapKeys  = value.MapKeys()
			keyTexts = make([]string, len(mapKeys))
			order    = make([]int, len(mapKeys))
		)

		for index, mapKey := range mapKeys {
			keyTexts[index] = fmt.Sprint(mapKey.Interface())
			order[index] = index
		}

		sort.Slice(order, func(left, right int) bool {
			return keyTexts[order[left]] < keyTexts[order[right]]
		})

		buffer.WriteString(value.Type().String() + "{")
		for position, index := range order {
			if position > 0 {
				buffer.WriteByte(',')
			}
			buffer.WriteString(strconv.Quote(keyTexts[index]) + ":")
			writeCanonicalValue(buffer, value.MapIndex(mapKeys[index]))
		}
		buffer.WriteByte('}')
	default:
		fmt.Fprintf(buffer, "%s(%v)", value.Type().String(), value.Interface())
	}
}

// preparedIngestFile pairs a payload file with the metadata the validator extracted from it, so that
// timed runs measure only the decode stage that follows validation.
type preparedIngestFile struct {
	payloadtest.File
	parsedData payload.ParsedData
}

func prepareIngestFiles(tb testing.TB, set payloadtest.PayloadSet) []preparedIngestFile {
	tb.Helper()

	var (
		preparedFiles = make([]preparedIngestFile, 0, len(set.Files))
		schema, err   = payload.LoadSchema()
	)

	if err != nil {
		tb.Fatalf("loading ingest schema: %v", err)
	}

	for _, file := range set.Files {
		validator := payload.NewValidator(bytes.NewReader(file.Content), schema)

		parsedData, err := validator.ParseMetadata()
		if err != nil {
			tb.Fatalf("%s: parsing metadata: %v", file.Name, err)
		}

		if set.Collector == payloadtest.CollectorOpenGraph {
			requireIDMatchedEndpoints(tb, file)
		}

		preparedFiles = append(preparedFiles, preparedIngestFile{File: file, parsedData: parsedData})
	}

	return preparedFiles
}

// requireIDMatchedEndpoints fails tb when an OpenGraph edge in file matches an endpoint by name or
// property. Resolving those endpoints needs a database, which the harness does not have; see idOnlyDatabase.
func requireIDMatchedEndpoints(tb testing.TB, file payloadtest.File) {
	tb.Helper()

	var document struct {
		Graph struct {
			Edges []struct {
				Start ein.EdgeEndpoint `json:"start"`
				End   ein.EdgeEndpoint `json:"end"`
			} `json:"edges"`
		} `json:"graph"`
	}

	if err := json.Unmarshal(file.Content, &document); err != nil {
		tb.Fatalf("%s: decoding OpenGraph edges: %v", file.Name, err)
	}

	for index, edge := range document.Graph.Edges {
		for _, edgeEndpoint := range []struct {
			name     string
			endpoint ein.EdgeEndpoint
		}{{"start", edge.Start}, {"end", edge.End}} {
			switch matchBy := ein.IngestMatchStrategy(edgeEndpoint.endpoint.MatchBy); matchBy {
			case ein.MatchByName, ein.MatchByProperty:
				tb.Fatalf("%s: edge %d %s is matched by %s, which needs a database; the ingest harness resolves only ID-matched endpoints", file.Name, index, edgeEndpoint.name, matchBy)
			}
		}
	}
}

// ingestPayloadFile runs the production decode path (IngestWrapper) for one file against batch.
func ingestPayloadFile(file preparedIngestFile, batch graphify.BatchUpdater, resolver *endpoint.Resolver) (*graphify.IngestContext, error) {
	var (
		ingestContext = graphify.NewIngestContext(
			context.Background(),
			graphify.WithBatchUpdater(batch),
			graphify.WithEndpointResolver(resolver),
			graphify.WithIngestTime(fixedIngestTime),
		)
		readOptions = graphify.ReadOptions{
			RegisterSourceKind: func(kind graph.Kind) error {
				return nil
			},
		}
	)

	err := graphify.IngestWrapper(ingestContext, bytes.NewReader(file.Content), file.parsedData, readOptions)
	return ingestContext, err
}
