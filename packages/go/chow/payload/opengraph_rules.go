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
package payload

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"sync"
)

// The rules in this file accept exactly the OpenGraph nodes and edges that jsonschema/node.json and jsonschema/edge.json
// accept, in native Go. The validator runs a rule first and validates an item against its JSON Schema only when the
// rule rejects it, so the JSON Schema still produces every validation error a caller sees.
//
// The rules mirror the schemas as the pinned version of the JSON Schema library reads them (pinnedJSONSchemaVersion in
// the internal tests). A new library version can change what the schemas accept without either schema file changing.
//
// A rule must never accept an item its schema rejects. A rule that rejects an item its schema accepts costs only speed.
// The internal tests hold the rules to the schemas, and pin the schema files: when either schema changes, update these
// rules to match and then update the pinned digests.
//
// The rules walk the item's JSON tokens instead of decoding it, so a valid item costs no allocations. Anything the walk
// does not settle by itself is rejected and left to the schema path, which decodes the item and treats it exactly as
// before:
//   - a repeated object name, which the walk's decoder reports as an error, because decoding keeps the last value;
//   - a number outside the float64 range anywhere in the item, which decoding reports as an error;
//   - any syntax the decoder rejects.

// openGraphItemRule reports whether a raw OpenGraph node or edge is valid without consulting its JSON Schema.
type openGraphItemRule func(rawItem jsontext.Value) bool

// acceptsOpenGraphNode reports whether rawItem is a node that jsonschema/node.json accepts.
func acceptsOpenGraphNode(rawItem jsontext.Value) bool {
	scanner := acquireOpenGraphItemScanner(rawItem)
	defer releaseOpenGraphItemScanner(scanner)

	return scanner.node() && scanner.atEnd()
}

// acceptsOpenGraphEdge reports whether rawItem is an edge that jsonschema/edge.json accepts.
func acceptsOpenGraphEdge(rawItem jsontext.Value) bool {
	scanner := acquireOpenGraphItemScanner(rawItem)
	defer releaseOpenGraphItemScanner(scanner)

	return scanner.edge() && scanner.atEnd()
}

// openGraphItemScanner walks one raw OpenGraph item. Every method reports false for an item it cannot accept,
// including one the decoder fails on, and leaves the scanner unusable for the rest of that item.
type openGraphItemScanner struct {
	buffer   bytes.Buffer
	decoder  jsontext.Decoder
	unquoted []byte
}

var openGraphItemScanners = sync.Pool{
	New: func() any {
		return &openGraphItemScanner{}
	},
}

// openGraphItemScannerOptions accepts invalid UTF-8, as the validator's decoders do. It leaves the decoder's default of
// rejecting repeated object names in place: the schema path decodes a repeated name keeping its last value, so an item
// that repeats a name is left to it.
var openGraphItemScannerOptions = jsontext.AllowInvalidUTF8(true)

// maxPooledUnquotedBytes is the largest unescape buffer a pooled scanner keeps, the same limit jsontext applies to its
// own buffers. A larger buffer, grown by one long escaped string, is dropped rather than kept alive in the pool.
const maxPooledUnquotedBytes = 1 << 10

func acquireOpenGraphItemScanner(rawItem jsontext.Value) *openGraphItemScanner {
	scanner := openGraphItemScanners.Get().(*openGraphItemScanner)

	// The decoder reads directly from a bytes.Buffer, so the item is never copied.
	scanner.buffer = *bytes.NewBuffer(rawItem)
	scanner.decoder.Reset(&scanner.buffer, openGraphItemScannerOptions)

	return scanner
}

func releaseOpenGraphItemScanner(scanner *openGraphItemScanner) {
	scanner.resetForPool()
	openGraphItemScanners.Put(scanner)
}

// resetForPool drops everything the scanner should not keep alive while it waits in the pool: the references to the
// last item, which would pin the validator's read buffer, and an unescape buffer grown past maxPooledUnquotedBytes.
func (s *openGraphItemScanner) resetForPool() {
	s.buffer = bytes.Buffer{}
	s.decoder.Reset(&s.buffer)

	if cap(s.unquoted) > maxPooledUnquotedBytes {
		s.unquoted = nil
	}
}

// node mirrors jsonschema/node.json.
func (s *openGraphItemScanner) node() bool {
	var (
		hasID    = false
		hasKinds = false
	)

	if !s.enter(jsontext.KindBeginObject) {
		return false
	}

	for s.decoder.PeekKind() == jsontext.KindString {
		name, ok := s.name()
		if !ok {
			return false
		}

		switch string(name) {
		case "id":
			hasID = true
			if !s.consumeString() {
				return false
			}
		case "kinds":
			hasKinds = true
			if !s.nodeKinds() {
				return false
			}
		case "properties":
			if !s.propertyMap(true) {
				return false
			}
		default:
			if !s.skip() {
				return false
			}
		}
	}

	return s.enter(jsontext.KindEndObject) && hasID && hasKinds
}

// nodeKinds mirrors the kinds definition in jsonschema/node.json: at most 3 strings, none with the reserved tag prefix.
func (s *openGraphItemScanner) nodeKinds() bool {
	count := 0

	if !s.enter(jsontext.KindBeginArray) {
		return false
	}

	for s.decoder.PeekKind() == jsontext.KindString {
		if count++; count > 3 {
			return false
		} else if kind, ok := s.stringValue(); !ok || hasReservedTagPrefix(kind) {
			return false
		}
	}

	return s.enter(jsontext.KindEndArray)
}

// edge mirrors jsonschema/edge.json.
func (s *openGraphItemScanner) edge() bool {
	var (
		hasStart = false
		hasEnd   = false
		hasKind  = false
	)

	if !s.enter(jsontext.KindBeginObject) {
		return false
	}

	for s.decoder.PeekKind() == jsontext.KindString {
		name, ok := s.name()
		if !ok {
			return false
		}

		switch string(name) {
		case "start":
			hasStart = true
			if !s.endpoint() {
				return false
			}
		case "end":
			hasEnd = true
			if !s.endpoint() {
				return false
			}
		case "kind":
			hasKind = true
			if kind, ok := s.stringValue(); !ok || !isValidEdgeKind(kind) {
				return false
			}
		case "properties":
			if !s.propertyMap(false) {
				return false
			}
		default:
			if !s.skip() {
				return false
			}
		}
	}

	return s.enter(jsontext.KindEndObject) && hasStart && hasEnd && hasKind
}

// endpoint mirrors the endpoint definition in jsonschema/edge.json, including its if/then/else: an endpoint with
// match_by "property" needs property_matchers and no value, and any other endpoint needs a value and no
// property_matchers. An absent match_by takes the else branch.
func (s *openGraphItemScanner) endpoint() bool {
	var (
		matchesByProperty = false
		hasValue          = false
		hasMatchers       = false
	)

	if !s.enter(jsontext.KindBeginObject) {
		return false
	}

	for s.decoder.PeekKind() == jsontext.KindString {
		name, ok := s.name()
		if !ok {
			return false
		}

		switch string(name) {
		case "match_by":
			matchBy, ok := s.stringValue()
			if !ok {
				return false
			}

			switch string(matchBy) {
			case "property":
				matchesByProperty = true
			case "id", "name":
			default:
				return false
			}
		case "value":
			hasValue = true
			if !s.consumeString() {
				return false
			}
		case "kind":
			if !s.consumeString() {
				return false
			}
		case "property_matchers":
			hasMatchers = true
			if !s.propertyMatchers() {
				return false
			}
		default:
			if !s.skip() {
				return false
			}
		}
	}

	if !s.enter(jsontext.KindEndObject) {
		return false
	} else if matchesByProperty {
		return hasMatchers && !hasValue
	}

	return hasValue && !hasMatchers
}

// propertyMatchers mirrors the property_matchers definition in jsonschema/edge.json.
func (s *openGraphItemScanner) propertyMatchers() bool {
	count := 0

	if !s.enter(jsontext.KindBeginArray) {
		return false
	}

	for s.decoder.PeekKind() == jsontext.KindBeginObject {
		count++

		if !s.propertyMatcher() {
			return false
		}
	}

	return s.enter(jsontext.KindEndArray) && count > 0
}

func (s *openGraphItemScanner) propertyMatcher() bool {
	var (
		hasKey      = false
		hasOperator = false
		hasValue    = false
	)

	if !s.enter(jsontext.KindBeginObject) {
		return false
	}

	for s.decoder.PeekKind() == jsontext.KindString {
		name, ok := s.name()
		if !ok {
			return false
		}

		switch string(name) {
		case "key":
			hasKey = true
			if !s.consumeString() {
				return false
			}
		case "operator":
			hasOperator = true
			if operator, ok := s.stringValue(); !ok || string(operator) != "equals" {
				return false
			}
		case "value":
			hasValue = true
			if !s.consumePrimitive() {
				return false
			}
		default:
			if !s.skip() {
				return false
			}
		}
	}

	return s.enter(jsontext.KindEndObject) && hasKey && hasOperator && hasValue
}

// propertyMap mirrors the property_map definitions in jsonschema/node.json and jsonschema/edge.json: null, or an
// object whose values are strings, numbers, booleans or homogeneous arrays of one of those. The node definition also
// reserves the objectid name, which rejectObjectID enforces.
func (s *openGraphItemScanner) propertyMap(rejectObjectID bool) bool {
	if s.decoder.PeekKind() == jsontext.KindNull {
		return s.enter(jsontext.KindNull)
	} else if !s.enter(jsontext.KindBeginObject) {
		return false
	}

	for s.decoder.PeekKind() == jsontext.KindString {
		if name, ok := s.name(); !ok || (rejectObjectID && string(name) == "objectid") {
			return false
		}

		if s.decoder.PeekKind() == jsontext.KindBeginArray {
			if !s.homogeneousPrimitiveArray() {
				return false
			}
		} else if !s.consumePrimitive() {
			return false
		}
	}

	return s.enter(jsontext.KindEndObject)
}

// homogeneousPrimitiveArray reports whether the next value is an array whose elements are all strings, all numbers or
// all booleans. An empty array satisfies all three.
func (s *openGraphItemScanner) homogeneousPrimitiveArray() bool {
	var (
		firstKind = jsontext.Kind(0)
		count     = 0
	)

	if !s.enter(jsontext.KindBeginArray) {
		return false
	}

	for nextKind := s.decoder.PeekKind(); nextKind != jsontext.KindEndArray; nextKind = s.decoder.PeekKind() {
		// true and false are both booleans.
		if nextKind == jsontext.KindFalse {
			nextKind = jsontext.KindTrue
		}

		if count++; count == 1 {
			firstKind = nextKind
		} else if nextKind != firstKind {
			return false
		}

		if !s.consumePrimitive() {
			return false
		}
	}

	return s.enter(jsontext.KindEndArray)
}

// consumePrimitive consumes the next value and reports whether it is a string, a number within the float64 range or a boolean.
func (s *openGraphItemScanner) consumePrimitive() bool {
	switch s.decoder.PeekKind() {
	case jsontext.KindString:
		return s.consumeString()
	case jsontext.KindNumber:
		return s.consumeNumber()
	case jsontext.KindTrue, jsontext.KindFalse:
		_, err := s.decoder.ReadToken()
		return err == nil
	default:
		return false
	}
}

// name reads the next object name and returns it unescaped. The result is only valid until the next read.
func (s *openGraphItemScanner) name() ([]byte, bool) {
	return s.stringValue()
}

// consumeString consumes the next value and reports whether it is a string.
func (s *openGraphItemScanner) consumeString() bool {
	if s.decoder.PeekKind() != jsontext.KindString {
		return false
	}

	_, err := s.decoder.ReadValue()
	return err == nil
}

// stringValue consumes the next value, which must be a string, and returns it unescaped. The result is only valid
// until the next read.
func (s *openGraphItemScanner) stringValue() ([]byte, bool) {
	if s.decoder.PeekKind() != jsontext.KindString {
		return nil, false
	}

	rawString, err := s.decoder.ReadValue()
	if err != nil {
		return nil, false
	} else if bytes.IndexByte(rawString, '\\') < 0 {
		return rawString[1 : len(rawString)-1], true
	} else if s.unquoted, err = jsontext.AppendUnquote(s.unquoted[:0], rawString); err != nil {
		return nil, false
	}

	return s.unquoted, true
}

// consumeNumber consumes the next value and reports whether it is a number within the float64 range.
func (s *openGraphItemScanner) consumeNumber() bool {
	if s.decoder.PeekKind() != jsontext.KindNumber {
		return false
	}

	rawNumber, err := s.decoder.ReadValue()
	return err == nil && checkFloat64Range(rawNumber) == nil
}

// skip consumes the next value of any shape, reporting false for a number outside the float64 range anywhere in it.
func (s *openGraphItemScanner) skip() bool {
	return skipValueCheckingNumbers(&s.decoder) == nil
}

// atEnd reports whether the item holds nothing after its value, as decoding requires.
func (s *openGraphItemScanner) atEnd() bool {
	_, err := s.decoder.ReadToken()
	return errors.Is(err, io.EOF)
}

// enter consumes the next token and reports whether it has the expected kind.
func (s *openGraphItemScanner) enter(kind jsontext.Kind) bool {
	if s.decoder.PeekKind() != kind {
		return false
	}

	_, err := s.decoder.ReadToken()
	return err == nil
}

// hasReservedTagPrefix reports whether value matches ^[Tt][Aa][Gg](?:_|$), the prefix reserved for tag kinds.
func hasReservedTagPrefix[Text ~string | ~[]byte](value Text) bool {
	if len(value) < 3 {
		return false
	}

	var (
		firstIsT  = value[0] == 'T' || value[0] == 't'
		secondIsA = value[1] == 'A' || value[1] == 'a'
		thirdIsG  = value[2] == 'G' || value[2] == 'g'
	)

	if !firstIsT || !secondIsA || !thirdIsG {
		return false
	}

	return len(value) == 3 || value[3] == '_'
}

// isValidEdgeKind reports whether kind matches ^[A-Za-z0-9_]+$ and does not carry the reserved tag prefix.
func isValidEdgeKind[Text ~string | ~[]byte](kind Text) bool {
	if len(kind) == 0 || hasReservedTagPrefix(kind) {
		return false
	}

	for index := 0; index < len(kind); index++ {
		var (
			character   = kind[index]
			isUpper     = character >= 'A' && character <= 'Z'
			isLower     = character >= 'a' && character <= 'z'
			isDigit     = character >= '0' && character <= '9'
			isUnderline = character == '_'
		)

		if !isUpper && !isLower && !isDigit && !isUnderline {
			return false
		}
	}

	return true
}
