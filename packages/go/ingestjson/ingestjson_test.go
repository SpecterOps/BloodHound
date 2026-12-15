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
package ingestjson_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/specterops/bloodhound/packages/go/ingestjson"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type embeddedEntity struct {
	Id string `json:"id"`
}

type sampleObject struct {
	embeddedEntity
	DisplayName string          `json:"displayName,omitempty"`
	Enabled     bool            `json:"accountEnabled"`
	Count       int             `json:"count"`
	Tags        []string        `json:"tags"`
	Properties  map[string]any  `json:"properties"`
	Extra       any             `json:"extra"`
	Owner       json.RawMessage `json:"owner"`
	Nested      *sampleObject   `json:"nested"`
	Untagged    string
}

// AssertUnmarshalsLikeEncodingJSON requires ingestjson.Unmarshal to give the value, or the error, that
// encoding/json.Unmarshal gives for rawValue.
func AssertUnmarshalsLikeEncodingJSON[T any](t *testing.T, rawValue string) {
	t.Helper()

	var (
		expected T
		actual   T
	)

	expectedErr := json.Unmarshal([]byte(rawValue), &expected)
	actualErr := ingestjson.Unmarshal([]byte(rawValue), &actual)

	if expectedErr != nil {
		require.Error(t, actualErr)
		assert.Equal(t, expectedErr.Error(), actualErr.Error())
	} else {
		require.NoError(t, actualErr)
		assert.Equal(t, expected, actual)
	}
}

func TestUnmarshalMatchesEncodingJSON(t *testing.T) {
	t.Parallel()

	var (
		invalidUTF8  = "\xff\xfe"
		deepNesting  = strings.Repeat(`{"nested":`, 32) + `{"id":"deep"}` + strings.Repeat("}", 32)
		objectInputs = []struct {
			name     string
			rawValue string
		}{
			{name: "complete object", rawValue: `{"id":"a","displayName":"A","accountEnabled":true,"count":3,"tags":["x"],"properties":{"n":1.5,"s":"v","b":false,"z":null,"l":[1,"two"]},"extra":{"k":[1]},"owner":{"@odata.type":"#microsoft.graph.user","id":"o"},"Untagged":"u"}`},
			{name: "names in other cases", rawValue: `{"ID":"a","DISPLAYNAME":"A","AccountEnabled":true,"untagged":"u"}`},
			{name: "names with underscores or dashes do not match", rawValue: `{"display_name":"A","account-enabled":true}`},
			{name: "repeated name", rawValue: `{"id":"first","id":"last"}`},
			{name: "repeated name in another case", rawValue: `{"displayName":"first","DisplayName":"last"}`},
			{name: "repeated embedded name", rawValue: `{"id":"first","nested":{"id":"inner"},"id":"last"}`},
			{name: "repeated property holding objects", rawValue: `{"properties":{"a":{"x":1},"a":{"y":2}}}`},
			{name: "repeated any field holding objects", rawValue: `{"extra":{"x":1},"extra":{"y":2}}`},
			{name: "repeated raw field", rawValue: `{"owner":{"id":"first"},"owner":{"id":"last"}}`},
			{name: "raw field keeps whitespace and invalid UTF-8", rawValue: "{\"owner\": { \"id\" :\n\t\"" + invalidUTF8 + "\" } }"},
			{name: "invalid UTF-8 in values and names", rawValue: `{"id":"` + invalidUTF8 + `","properties":{"` + invalidUTF8 + `":"` + invalidUTF8 + `"}}`},
			{name: "nulls", rawValue: `{"id":null,"tags":null,"properties":null,"extra":null,"owner":null,"nested":null,"count":null}`},
			{name: "unknown names", rawValue: `{"id":"a","unknown":{"deep":[1,2,{"x":null}]}}`},
			{name: "wrong type for a string", rawValue: `{"id":5}`},
			{name: "wrong type for a bool", rawValue: `{"accountEnabled":"true"}`},
			{name: "fractional number for an int", rawValue: `{"count":1.5}`},
			{name: "int out of range", rawValue: `{"count":99999999999999999999}`},
			{name: "number out of range in properties", rawValue: `{"properties":{"big":1e400}}`},
			{name: "deep nesting", rawValue: deepNesting},
			{name: "not an object", rawValue: `["a"]`},
		}
	)

	for _, input := range objectInputs {
		t.Run("struct/"+input.name, func(t *testing.T) {
			t.Parallel()

			AssertUnmarshalsLikeEncodingJSON[sampleObject](t, input.rawValue)
		})

		t.Run("any/"+input.name, func(t *testing.T) {
			t.Parallel()

			AssertUnmarshalsLikeEncodingJSON[any](t, input.rawValue)
		})
	}
}

func TestUnmarshalResetsTargetBeforeFallingBack(t *testing.T) {
	t.Parallel()

	var target sampleObject

	// The fast path fills "id" before rejecting the repeated "count"; encoding/json then decodes into a zero value.
	require.NoError(t, ingestjson.Unmarshal([]byte(`{"id":"a","count":1,"count":2,"tags":["x"]}`), &target))
	assert.Equal(t, sampleObject{embeddedEntity: embeddedEntity{Id: "a"}, Count: 2, Tags: []string{"x"}}, target)
}

func TestCheckFastPath(t *testing.T) {
	t.Parallel()

	// Two fields with the same JSON name at the same depth: built at run time because go vet rejects it in source.
	var conflictingNames = reflect.StructOf([]reflect.StructField{
		{Name: "First", Type: reflect.TypeFor[string](), Tag: `json:"name"`},
		{Name: "Second", Type: reflect.TypeFor[string](), Tag: `json:"name"`},
	})

	// The same type reached only through a slice field of an otherwise supported struct.
	var nestedConflict = reflect.StructOf([]reflect.StructField{
		{Name: "Id", Type: reflect.TypeFor[string](), Tag: `json:"id"`},
		{Name: "Items", Type: reflect.SliceOf(conflictingNames), Tag: `json:"items"`},
	})

	assert.NoError(t, ingestjson.CheckFastPath(new(sampleObject)))
	assert.Error(t, ingestjson.CheckFastPath(reflect.New(conflictingNames).Interface()))
	assert.Error(t, ingestjson.CheckFastPath(reflect.New(nestedConflict).Interface()))
}
