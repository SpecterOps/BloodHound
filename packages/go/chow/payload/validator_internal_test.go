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
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractJsonSchemaErrors_SortsByLocation(t *testing.T) {
	var (
		node = map[string]any{
			"id":    float64(1),
			"kinds": []any{"User"},
			"properties": map[string]any{
				"z": map[string]any{},
				"a": map[string]any{},
			},
		}
		expectedDetails = []ValidationErrorDetail{
			{Location: "/id", Error: "got number, want string"},
			{Location: "/properties/a", Error: "invalid type"},
			{Location: "/properties/z", Error: "invalid type"},
		}
		schema, schemaLoadErr = LoadSchema()
		schemaErr             *jsonschema.ValidationError
	)

	require.NoError(t, schemaLoadErr)
	require.ErrorAs(t, schema.NodeSchema.Validate(node), &schemaErr)

	errorDetails, err := extractJsonSchemaErrors(schemaErr)
	require.NoError(t, err)
	assert.Equal(t, expectedDetails, errorDetails)
	assert.Equal(t, "validation error: /id: got number, want string; /properties/a: invalid type; /properties/z: invalid type", ValidationError{Errors: errorDetails}.Error())
}

func TestUnmarshalOpenGraphItemMatchesEncodingJSON(t *testing.T) {
	t.Parallel()

	var (
		deeplyNested = strings.Repeat(`{"a":`, 64) + "1" + strings.Repeat("}", 64)
		assertions   = []struct {
			name    string
			rawItem string
		}{
			{name: "node", rawItem: `{"id":"node-1","kinds":["Base","User"],"properties":{"name":"node","enabled":true,"count":3}}`},
			{name: "edge", rawItem: `{"start":{"match_by":"id","value":"a"},"end":{"value":"b"},"kind":"MemberOf","properties":{}}`},
			{name: "invalid UTF-8 in a value", rawItem: "{\"id\":\"\xff\xfe\",\"kinds\":[\"Base\"]}"},
			{name: "invalid UTF-8 in a name", rawItem: "{\"\xff\":1}"},
			{name: "lone surrogate escape", rawItem: `{"name":"\ud800"}`},
			{name: "escapes and surrogate pairs", rawItem: `{"name":"é😀\n\"\\\/"}`},
			{name: "repeated name", rawItem: `{"id":"first","id":"last"}`},
			{name: "repeated name holding objects", rawItem: `{"properties":{"a":1},"properties":{"b":2}}`},
			{name: "repeated nested name holding objects", rawItem: `{"properties":{"x":{"a":1},"x":{"b":2}}}`},
			{name: "names that differ only by case", rawItem: `{"ID":"upper","id":"lower"}`},
			{name: "numbers", rawItem: `{"numbers":[0,-0,1.5,1e300,-1e-300,12345678901234567890]}`},
			{name: "number out of range", rawItem: `{"number":1e400}`},
			{name: "null, booleans and empty containers", rawItem: `{"a":null,"b":true,"c":false,"d":[],"e":{}}`},
			{name: "deep nesting", rawItem: deeplyNested},
			{name: "string item", rawItem: `"node"`},
			{name: "array item", rawItem: `[1,"two",null]`},
			{name: "null item", rawItem: `null`},
		}
	)

	for _, assertion := range assertions {
		t.Run(assertion.name, func(t *testing.T) {
			t.Parallel()

			var expected any

			expectedErr := json.Unmarshal([]byte(assertion.rawItem), &expected)
			actual, err := unmarshalOpenGraphItem([]byte(assertion.rawItem))

			if expectedErr != nil {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, expected, actual)
			}
		})
	}
}
