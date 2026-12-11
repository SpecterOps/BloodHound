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
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/services/graphify/endpoint"
	"github.com/specterops/bloodhound/packages/go/chow/payload/payloadtest"
)

const (
	// envGoldenDirectory names the directory holding recorded ingest outcomes. Keep it outside the
	// repository: outcomes are derived from the collector payloads.
	envGoldenDirectory = "BH_INGEST_PAYLOADS_GOLDEN"
	// envUpdateGolden, when set to 1, records outcomes instead of comparing against them.
	envUpdateGolden = "BH_INGEST_PAYLOADS_UPDATE_GOLDEN"

	maxReportedMismatches = 5
	maxReportedBytes      = 4096
)

// ingestOutcome summarizes the graph updates ingest submitted for one file. Digest covers every update,
// compared as a set because some updates are submitted in map iteration order. UpdateDigests, kept for
// production-shaped files only, holds a short digest per update so that a mismatch can be traced to the
// updates that changed.
type ingestOutcome struct {
	Error                  string
	SourceObjectsAttempted int64
	NodeUpdates            int64
	RelationshipUpdates    int64
	Digest                 string
	UpdateDigests          []string `json:",omitempty"`
}

// TestIngestCollectorPayloadParity records the graph updates ingest builds from every collector payload file and compares
// later runs against that record, so a decoder rewrite can show it writes the same graph from real data.
// Updates are compared in a canonical, type-aware form: a property that changes from int64 to float64,
// or a kind that changes order, is a mismatch. The order updates are submitted in is not compared.
//
// Record a baseline before changing ingest decoding, then compare after:
//
//	BH_INGEST_PAYLOADS=/path/to/payloads BH_INGEST_PAYLOADS_GOLDEN=/path/outside/repo BH_INGEST_PAYLOADS_UPDATE_GOLDEN=1 go test -run TestIngestCollectorPayloadParity ./cmd/api/src/services/graphify/
//	BH_INGEST_PAYLOADS=/path/to/payloads BH_INGEST_PAYLOADS_GOLDEN=/path/outside/repo go test -run TestIngestCollectorPayloadParity ./cmd/api/src/services/graphify/
func TestIngestCollectorPayloadParity(t *testing.T) {
	t.Parallel()

	var (
		sets            = payloadtest.LoadCollectorPayloads(t)
		goldenDirectory = os.Getenv(envGoldenDirectory)
		updateGolden    = os.Getenv(envUpdateGolden) == "1"
	)

	if goldenDirectory == "" {
		t.Skipf("%s is not set; skipping ingest parity test", envGoldenDirectory)
	}

	for _, set := range sets {
		t.Run(set.Name(), func(t *testing.T) {
			t.Parallel()

			var (
				// Each subtest has its own resolver: a resolver's workers start and stop with each file it
				// ingests, so parallel subtests cannot share one.
				resolver          = endpoint.NewResolver(idOnlyDatabase{})
				goldenPath        = filepath.Join(goldenDirectory, "ingest_"+string(set.Collector)+"_"+string(set.Shape)+".json")
				preparedFiles     = prepareIngestFiles(t, set)
				filesByName       = make(map[string]preparedIngestFile, len(preparedFiles))
				keepUpdateDigests = set.Shape == payloadtest.ShapeProduction
				outcomes          = make(map[string]ingestOutcome, len(preparedFiles))
			)

			for _, file := range preparedFiles {
				filesByName[file.Name] = file
				outcomes[file.Name], _ = runIngest(file, resolver, keepUpdateDigests, false)
			}

			current, err := json.MarshalIndent(outcomes, "", "  ")
			if err != nil {
				t.Fatalf("encoding outcomes: %v", err)
			}

			if updateGolden {
				if err := os.MkdirAll(goldenDirectory, 0o700); err != nil {
					t.Fatalf("creating golden directory: %v", err)
				} else if err := os.WriteFile(goldenPath, current, 0o600); err != nil {
					t.Fatalf("writing golden file: %v", err)
				}

				t.Logf("recorded %d outcomes to %s", len(outcomes), goldenPath)
				return
			}

			recorded, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("reading golden file (record one with %s=1): %v", envUpdateGolden, err)
			}

			if !bytes.Equal(recorded, current) {
				reportIngestMismatches(t, recorded, outcomes, filesByName, resolver)
			}
		})
	}
}

func runIngest(file preparedIngestFile, resolver *endpoint.Resolver, keepUpdateDigests, keepCanonicalText bool) (ingestOutcome, *recordingBatch) {
	var (
		batch              = newRecordingBatch(keepCanonicalText)
		ingestContext, err = ingestPayloadFile(file, batch, resolver)
		outcome            = ingestOutcome{
			SourceObjectsAttempted: ingestContext.Stats.SourceObjectsAttempted.Load(),
			NodeUpdates:            batch.nodeUpdates,
			RelationshipUpdates:    batch.relationshipUpdates,
			Digest:                 batch.setDigest(),
		}
	)

	if keepUpdateDigests {
		outcome.UpdateDigests = batch.shortUpdateDigests()
	}

	if err != nil {
		outcome.Error = err.Error()
	}

	return outcome, batch
}

func reportIngestMismatches(t *testing.T, recorded []byte, currentOutcomes map[string]ingestOutcome, filesByName map[string]preparedIngestFile, resolver *endpoint.Resolver) {
	t.Helper()

	var (
		recordedOutcomes map[string]ingestOutcome
		mismatchedNames  []string
	)

	if err := json.Unmarshal(recorded, &recordedOutcomes); err != nil {
		t.Fatalf("decoding golden file: %v", err)
	}

	for name, currentOutcome := range currentOutcomes {
		if recordedOutcome, found := recordedOutcomes[name]; !found || !outcomesEqual(recordedOutcome, currentOutcome) {
			mismatchedNames = append(mismatchedNames, name)
		}
	}

	for name := range recordedOutcomes {
		if _, found := currentOutcomes[name]; !found {
			mismatchedNames = append(mismatchedNames, name)
		}
	}

	sort.Strings(mismatchedNames)
	t.Errorf("%d of %d files differ from the recorded outcomes", len(mismatchedNames), len(recordedOutcomes))

	for index, name := range mismatchedNames {
		if index == maxReportedMismatches {
			t.Errorf("... and %d more", len(mismatchedNames)-maxReportedMismatches)
			break
		}

		var (
			recordedOutcome, wasRecorded = recordedOutcomes[name]
			currentOutcome, isCurrent    = currentOutcomes[name]
		)

		if !wasRecorded || !isCurrent {
			t.Errorf("%s: recorded=%t current=%t", name, wasRecorded, isCurrent)
			continue
		}

		t.Errorf("%s\nrecorded: error=%q objects=%d nodes=%d relationships=%d\ncurrent:  error=%q objects=%d nodes=%d relationships=%d",
			name,
			recordedOutcome.Error, recordedOutcome.SourceObjectsAttempted, recordedOutcome.NodeUpdates, recordedOutcome.RelationshipUpdates,
			currentOutcome.Error, currentOutcome.SourceObjectsAttempted, currentOutcome.NodeUpdates, currentOutcome.RelationshipUpdates)

		if len(recordedOutcome.UpdateDigests) > 0 {
			reportChangedUpdates(t, recordedOutcome, filesByName[name], resolver)
		}
	}
}

// reportChangedUpdates re-runs one file keeping each update's canonical text, then reports how many
// recorded updates are gone, how many are new, and the canonical text of the first new update.
func reportChangedUpdates(t *testing.T, recordedOutcome ingestOutcome, file preparedIngestFile, resolver *endpoint.Resolver) {
	t.Helper()

	var (
		_, batch        = runIngest(file, resolver, true, true)
		remainingCounts = make(map[string]int, len(recordedOutcome.UpdateDigests))
		newUpdates      []string
		missingUpdates  int
	)

	for _, shortDigest := range recordedOutcome.UpdateDigests {
		remainingCounts[shortDigest]++
	}

	for _, update := range batch.sortedUpdates() {
		shortDigest := hex.EncodeToString(update.digest[:8])

		if remainingCounts[shortDigest] > 0 {
			remainingCounts[shortDigest]--
		} else {
			newUpdates = append(newUpdates, update.canonicalText)
		}
	}

	for _, remaining := range remainingCounts {
		missingUpdates += remaining
	}

	t.Errorf("%d recorded updates are gone and %d updates are new", missingUpdates, len(newUpdates))

	if len(newUpdates) > 0 {
		t.Errorf("first new update:\n%s", truncateForReport(newUpdates[0]))
	}
}

func outcomesEqual(left, right ingestOutcome) bool {
	leftEncoded, leftErr := json.Marshal(left)
	rightEncoded, rightErr := json.Marshal(right)

	return leftErr == nil && rightErr == nil && bytes.Equal(leftEncoded, rightEncoded)
}

func truncateForReport(text string) string {
	if len(text) > maxReportedBytes {
		return text[:maxReportedBytes] + "..."
	}

	return text
}
