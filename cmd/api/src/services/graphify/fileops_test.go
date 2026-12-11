// Copyright 2024 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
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
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/services/graphify"
	"github.com/specterops/bloodhound/packages/go/ein"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type dataTagAssertion struct {
	rawString string
	err       error
}

func TestSeekToKey(t *testing.T) {
	t.Parallel()

	t.Run("seek to data tag", func(t *testing.T) {
		t.Parallel()

		key := "data"
		assertions := generateAssertionsForKey(key)

		for _, assertion := range assertions {
			r := strings.NewReader(assertion.rawString)
			j := jsontext.NewDecoder(r)

			err := graphify.SeekToKey(j, key, 1)
			assert.ErrorIs(t, err, assertion.err, assertion.rawString)
		}
	})

	t.Run("seek to nodes tag at depth 2", func(t *testing.T) {
		t.Parallel()

		r := strings.NewReader(`{"graph":{"nodes":[]}}`)
		j := jsontext.NewDecoder(r)

		err := graphify.SeekToKey(j, "nodes", 2)
		require.Nil(t, err)
	})

	t.Run("seek to metadata tag at depth 1", func(t *testing.T) {
		t.Parallel()

		r := strings.NewReader(`{"graph":{},"metadata":{}}`)
		j := jsontext.NewDecoder(r)

		err := graphify.SeekToKey(j, "metadata", 1)
		require.Nil(t, err)
	})

	t.Run("seek to edges tag after nodes at depth 2", func(t *testing.T) {
		t.Parallel()

		r := strings.NewReader(`{"graph":{"nodes":[{"id":"edges","kinds":["edges"]}],"edges":[{"kind":"MemberOf"}]}}`)
		j := jsontext.NewDecoder(r)

		require.NoError(t, graphify.SeekToKey(j, "edges", 2))

		value, err := j.ReadValue()
		require.NoError(t, err)
		assert.Equal(t, `{"kind":"MemberOf"}`, string(value))
	})

	t.Run("missing edges tag after nodes at depth 2", func(t *testing.T) {
		t.Parallel()

		r := strings.NewReader(`{"graph":{"nodes":[{"id":"node-1"}]},"metadata":{"source_kind":"Base"}}`)
		j := jsontext.NewDecoder(r)

		assert.ErrorIs(t, graphify.SeekToKey(j, "edges", 2), graphify.ErrDataTagNotFound)
	})

	t.Run("empty object at the target depth", func(t *testing.T) {
		t.Parallel()

		r := strings.NewReader(`{"graph":{},"metadata":{}}`)
		j := jsontext.NewDecoder(r)

		assert.ErrorIs(t, graphify.SeekToKey(j, "nodes", 2), graphify.ErrDataTagNotFound)
	})

	t.Run("string values that equal the key are not mistaken for it", func(t *testing.T) {
		t.Parallel()

		r := strings.NewReader(`{"type":"data","data":[1]}`)
		j := jsontext.NewDecoder(r)

		require.NoError(t, graphify.SeekToKey(j, "data", 1))

		value, err := j.ReadValue()
		require.NoError(t, err)
		assert.Equal(t, `1`, string(value))
	})
}

func TestIngestDecoder(t *testing.T) {
	t.Parallel()

	t.Run("reads every element of the array", func(t *testing.T) {
		t.Parallel()

		decoder, err := graphify.CreateIngestDecoder(strings.NewReader(`{"data":[{"ObjectIdentifier":"a"},{"ObjectIdentifier":"b"}],"meta":{}}`), "data", 1)
		require.NoError(t, err)

		var objectIDs []string
		for decoder.More() {
			var user ein.User
			require.NoError(t, decoder.Decode(&user))
			objectIDs = append(objectIDs, user.ObjectIdentifier)
		}

		assert.Equal(t, []string{"a", "b"}, objectIDs)
	})

	t.Run("reports input that ends inside the array", func(t *testing.T) {
		t.Parallel()

		decoder, err := graphify.CreateIngestDecoder(strings.NewReader(`{"data":[{"ObjectIdentifier":"a"}`), "data", 1)
		require.NoError(t, err)

		var user ein.User
		require.True(t, decoder.More())
		require.NoError(t, decoder.Decode(&user))
		require.True(t, decoder.More())
		assert.ErrorIs(t, decoder.Decode(&user), io.ErrUnexpectedEOF)
	})
}

// assertDecodesLikeEncodingJSON decodes rawItem as the only element of an ingest array and requires the result,
// or the presence of an error, to match encoding/json.Unmarshal.
func assertDecodesLikeEncodingJSON[T any](t *testing.T, rawItem string) {
	t.Helper()

	var (
		expected T
		actual   T
	)

	expectedErr := json.Unmarshal([]byte(rawItem), &expected)

	decoder, err := graphify.CreateIngestDecoder(strings.NewReader(`{"data":[`+rawItem+`]}`), "data", 1)
	require.NoError(t, err)
	require.True(t, decoder.More())

	actualErr := decoder.Decode(&actual)
	if expectedErr != nil {
		assert.Error(t, actualErr)
		assert.Equal(t, expectedErr.Error(), actualErr.Error())
	} else {
		require.NoError(t, actualErr)
		assert.Equal(t, expected, actual)
	}
}

func TestIngestDecoderMatchesEncodingJSON(t *testing.T) {
	t.Parallel()

	var invalidUTF8 = "\xff\xfe"

	userAssertions := []struct {
		name    string
		rawItem string
	}{
		{name: "user", rawItem: `{"ObjectIdentifier":"S-1-5-21-1","Properties":{"name":"USER@DOMAIN","enabled":true,"pwdlastset":1700000000,"ratio":0.5,"spns":["a","b"],"description":null},"Aces":[{"PrincipalSID":"S-1-5-21-2","PrincipalType":"Group","RightName":"GenericAll","IsInherited":false}],"IsDeleted":false,"ContainedBy":{"ObjectIdentifier":"OU","ObjectType":"OU"},"PrimaryGroupSID":"S-1-5-21-513","SPNTargets":[{"ComputerSID":"S-1-5-21-3","Port":1433,"Service":"SQLAdmin"}]}`},
		{name: "names in other cases", rawItem: `{"objectidentifier":"S-1","PROPERTIES":{"Name":"x"},"containedby":{"objectidentifier":"OU"}}`},
		{name: "names with underscores do not match", rawItem: `{"Object_Identifier":"S-1","is_deleted":true}`},
		{name: "repeated name", rawItem: `{"ObjectIdentifier":"first","ObjectIdentifier":"last"}`},
		{name: "repeated name in another case", rawItem: `{"ObjectIdentifier":"first","objectidentifier":"last"}`},
		{name: "repeated property", rawItem: `{"Properties":{"name":"first","name":"last"}}`},
		{name: "repeated property holding objects", rawItem: `{"Properties":{"nested":{"a":1},"nested":{"b":2}}}`},
		{name: "repeated struct field holding objects", rawItem: `{"ContainedBy":{"ObjectIdentifier":"first"},"ContainedBy":{"ObjectType":"OU"}}`},
		{name: "invalid UTF-8 in a value", rawItem: `{"ObjectIdentifier":"` + invalidUTF8 + `","Properties":{"name":"` + invalidUTF8 + `"}}`},
		{name: "invalid UTF-8 in a property name", rawItem: `{"Properties":{"` + invalidUTF8 + `":1}}`},
		{name: "nulls", rawItem: `{"ObjectIdentifier":null,"Properties":null,"Aces":null,"ContainedBy":null,"IsDeleted":null}`},
		{name: "unknown names", rawItem: `{"ObjectIdentifier":"S-1","Unknown":{"deep":[1,2,3]}}`},
		{name: "wrong type", rawItem: `{"ObjectIdentifier":"S-1","IsDeleted":"yes"}`},
		{name: "fractional number for an int", rawItem: `{"SPNTargets":[{"Port":1433.5}]}`},
		{name: "number out of range in properties", rawItem: `{"Properties":{"big":1e400}}`},
		{name: "not an object", rawItem: `"S-1"`},
	}

	for _, assertion := range userAssertions {
		t.Run("user/"+assertion.name, func(t *testing.T) {
			t.Parallel()

			assertDecodesLikeEncodingJSON[ein.User](t, assertion.rawItem)
		})
	}

	t.Run("domain with any-typed field", func(t *testing.T) {
		t.Parallel()

		assertDecodesLikeEncodingJSON[ein.Domain](t, `{"ObjectIdentifier":"S-1","Trusts":[{"TargetDomainSid":"S-2","TrustAttributes":4,"IsTransitive":true}]}`)
	})

	t.Run("generic node", func(t *testing.T) {
		t.Parallel()

		assertDecodesLikeEncodingJSON[ein.GenericNode](t, `{"id":"node-1","kinds":["Base"],"properties":{"count":3,"tags":["a"],"name":"`+invalidUTF8+`"}}`)
	})

	t.Run("generic edge with property matchers", func(t *testing.T) {
		t.Parallel()

		assertDecodesLikeEncodingJSON[ein.GenericEdge](t, `{"start":{"match_by":"property","property_matchers":[{"key":"name","operator":"equals","value":5}]},"end":{"value":"b"},"kind":"MemberOf","properties":{"a":null}}`)
	})

	t.Run("azure envelope keeps raw data bytes", func(t *testing.T) {
		t.Parallel()

		assertDecodesLikeEncodingJSON[graphify.AzureBase](t, "{\"kind\":\"AZUser\",\"data\":{ \"id\" : \"a\",\n\t\"name\":\""+invalidUTF8+"\" }}")
	})
}

func generateAssertionsForKey(key string) []dataTagAssertion {
	return []dataTagAssertion{
		{
			rawString: fmt.Sprintf("{\"%s\": []}", key),
			err:       nil,
		},
		{
			rawString: fmt.Sprintf("{\"%s\": {}}", key),
			err:       graphify.ErrInvalidDataTag,
		},
		{
			rawString: fmt.Sprintf("{\"%s\": ]}", key),
			err:       graphify.ErrJSONDecoderInternal,
		},
		{
			rawString: "",
			err:       graphify.ErrDataTagNotFound,
		},
		{
			rawString: "{[]}",
			err:       graphify.ErrJSONDecoderInternal,
		},
		{
			rawString: fmt.Sprintf("{\"%s\": \"oops\"}", key),
			err:       graphify.ErrInvalidDataTag,
		},
		{
			rawString: "{\"nothing\": [}",
			err:       graphify.ErrJSONDecoderInternal,
		},
		{
			rawString: fmt.Sprintf(`{"meta": {"methods": 0, "type": "sessions", "count": 0, "version": 5}, "%s": []}`, key),
			err:       nil,
		},
		{
			rawString: fmt.Sprintf(`{"test": {"%s": {}}, "meta": {"methods": 0, "type": "sessions", "count": 0, "version": 5}, "%s": []}`, key, key),
			err:       nil,
		},
	}
}
