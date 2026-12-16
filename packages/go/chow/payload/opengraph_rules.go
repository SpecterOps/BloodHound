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
	"encoding/json/jsontext"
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

// openGraphItemRule reports whether a raw OpenGraph node or edge is valid without consulting its JSON Schema.
type openGraphItemRule func(rawItem jsontext.Value) bool

// acceptsOpenGraphNode reports whether rawItem is a node that jsonschema/node.json accepts. It decodes the item as the
// validator does, so repeated names, invalid UTF-8 and out-of-range numbers are treated as the schema path treats them.
func acceptsOpenGraphNode(rawItem jsontext.Value) bool {
	item, err := unmarshalOpenGraphItem(rawItem)
	return err == nil && isValidOpenGraphNode(item)
}

// acceptsOpenGraphEdge reports whether rawItem is an edge that jsonschema/edge.json accepts. It decodes the item as the
// validator does, so repeated names, invalid UTF-8 and out-of-range numbers are treated as the schema path treats them.
func acceptsOpenGraphEdge(rawItem jsontext.Value) bool {
	item, err := unmarshalOpenGraphItem(rawItem)
	return err == nil && isValidOpenGraphEdge(item)
}

// isValidOpenGraphNode mirrors jsonschema/node.json.
func isValidOpenGraphNode(item any) bool {
	node, isObject := item.(map[string]any)
	if !isObject {
		return false
	}

	if _, isString := node["id"].(string); !isString {
		return false
	}

	kinds, isArray := node["kinds"].([]any)
	if !isArray || len(kinds) > 3 {
		return false
	}

	for _, rawKind := range kinds {
		if kind, isString := rawKind.(string); !isString || hasReservedTagPrefix(kind) {
			return false
		}
	}

	if rawProperties, found := node["properties"]; found && !isValidPropertyMap(rawProperties, true) {
		return false
	}

	return true
}

// isValidOpenGraphEdge mirrors jsonschema/edge.json.
func isValidOpenGraphEdge(item any) bool {
	edge, isObject := item.(map[string]any)
	if !isObject {
		return false
	}

	if kind, isString := edge["kind"].(string); !isString || !isValidEdgeKind(kind) {
		return false
	}

	if rawStart, found := edge["start"]; !found || !isValidEdgeEndpoint(rawStart) {
		return false
	}

	if rawEnd, found := edge["end"]; !found || !isValidEdgeEndpoint(rawEnd) {
		return false
	}

	if rawProperties, found := edge["properties"]; found && !isValidPropertyMap(rawProperties, false) {
		return false
	}

	return true
}

// isValidEdgeEndpoint mirrors the endpoint definition in jsonschema/edge.json, including its if/then/else: an endpoint
// with match_by "property" needs property_matchers and no value, and any other endpoint needs a value and no
// property_matchers. An absent match_by takes the else branch.
func isValidEdgeEndpoint(rawEndpoint any) bool {
	endpoint, isObject := rawEndpoint.(map[string]any)
	if !isObject {
		return false
	}

	var (
		matchesByProperty        = false
		rawValue, hasValue       = endpoint["value"]
		rawMatchers, hasMatchers = endpoint["property_matchers"]
		rawKind, hasKind         = endpoint["kind"]
		rawMatchBy, hasMatchBy   = endpoint["match_by"]
		matchBy, matchByIsString = rawMatchBy.(string)
	)

	if hasMatchBy {
		if !matchByIsString || (matchBy != "id" && matchBy != "name" && matchBy != "property") {
			return false
		}

		matchesByProperty = matchBy == "property"
	}

	if hasValue {
		if _, isString := rawValue.(string); !isString {
			return false
		}
	}

	if hasKind {
		if _, isString := rawKind.(string); !isString {
			return false
		}
	}

	if hasMatchers && !isValidPropertyMatchers(rawMatchers) {
		return false
	}

	if matchesByProperty {
		return hasMatchers && !hasValue
	}

	return hasValue && !hasMatchers
}

// isValidPropertyMatchers mirrors the property_matchers definition in jsonschema/edge.json.
func isValidPropertyMatchers(rawMatchers any) bool {
	matchers, isArray := rawMatchers.([]any)
	if !isArray || len(matchers) == 0 {
		return false
	}

	for _, rawMatcher := range matchers {
		matcher, isObject := rawMatcher.(map[string]any)
		if !isObject {
			return false
		}

		if _, isString := matcher["key"].(string); !isString {
			return false
		}

		if operator, isString := matcher["operator"].(string); !isString || operator != "equals" {
			return false
		}

		if rawValue, found := matcher["value"]; !found || !isPrimitive(rawValue) {
			return false
		}
	}

	return true
}

// isValidPropertyMap mirrors the property_map definitions in jsonschema/node.json and jsonschema/edge.json: null, or an
// object whose values are strings, numbers, booleans or homogeneous arrays of one of those. The node definition also
// reserves the objectid name, which rejectObjectID enforces.
func isValidPropertyMap(rawProperties any, rejectObjectID bool) bool {
	if rawProperties == nil {
		return true
	}

	properties, isObject := rawProperties.(map[string]any)
	if !isObject {
		return false
	}

	if _, found := properties["objectid"]; found && rejectObjectID {
		return false
	}

	for _, rawValue := range properties {
		if isPrimitive(rawValue) {
			continue
		} else if values, isArray := rawValue.([]any); !isArray || !isHomogeneousPrimitiveArray(values) {
			return false
		}
	}

	return true
}

// isPrimitive reports whether value is a JSON string, number or boolean as decoded into any.
func isPrimitive(value any) bool {
	switch value.(type) {
	case string, float64, bool:
		return true
	default:
		return false
	}
}

// isHomogeneousPrimitiveArray reports whether every element of values is a string, every element is a number, or every
// element is a boolean. An empty array satisfies all three.
func isHomogeneousPrimitiveArray(values []any) bool {
	if len(values) == 0 {
		return true
	}

	switch values[0].(type) {
	case string:
		return allElementsAre[string](values)
	case float64:
		return allElementsAre[float64](values)
	case bool:
		return allElementsAre[bool](values)
	default:
		return false
	}
}

func allElementsAre[T any](values []any) bool {
	for _, value := range values {
		if _, isType := value.(T); !isType {
			return false
		}
	}

	return true
}

// hasReservedTagPrefix reports whether value matches ^[Tt][Aa][Gg](?:_|$), the prefix reserved for tag kinds.
func hasReservedTagPrefix(value string) bool {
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
func isValidEdgeKind(kind string) bool {
	if kind == "" || hasReservedTagPrefix(kind) {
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
