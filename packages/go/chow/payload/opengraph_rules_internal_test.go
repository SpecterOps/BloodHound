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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"runtime/debug"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openGraphRuleAssertion is one OpenGraph item and whether its JSON Schema accepts it. Each assertion is checked
// against both the JSON Schema and the native rule, so a wrong expectation fails as loudly as a wrong rule.
type openGraphRuleAssertion struct {
	name  string
	raw   string
	valid bool
	// fallsBack marks an item the native rule leaves to the JSON Schema path, such as one that repeats an object name.
	fallsBack bool
}

var nodeRuleAssertions = []openGraphRuleAssertion{
	{name: "minimal node", raw: `{"id":"node-1","kinds":["User"]}`, valid: true},
	{name: "no kinds", raw: `{"id":"node-1","kinds":[]}`, valid: true},
	{name: "three kinds", raw: `{"id":"node-1","kinds":["A","B","C"]}`, valid: true},
	{name: "four kinds", raw: `{"id":"node-1","kinds":["A","B","C","D"]}`, valid: false},
	{name: "additional top level names", raw: `{"id":"node-1","kinds":["User"],"extra":{"nested":[1]}}`, valid: true},
	{name: "invalid UTF-8 in id", raw: "{\"id\":\"\xff\",\"kinds\":[\"User\"]}", valid: true},

	{name: "missing id", raw: `{"kinds":["User"]}`, valid: false},
	{name: "numeric id", raw: `{"id":1,"kinds":["User"]}`, valid: false},
	{name: "null id", raw: `{"id":null,"kinds":["User"]}`, valid: false},
	{name: "missing kinds", raw: `{"id":"node-1"}`, valid: false},
	{name: "null kinds", raw: `{"id":"node-1","kinds":null}`, valid: false},
	{name: "string kinds", raw: `{"id":"node-1","kinds":"User"}`, valid: false},
	{name: "numeric kind", raw: `{"id":"node-1","kinds":[1]}`, valid: false},

	{name: "kind tag", raw: `{"id":"node-1","kinds":["tag"]}`, valid: false},
	{name: "kind TAG", raw: `{"id":"node-1","kinds":["TAG"]}`, valid: false},
	{name: "kind tAg_Admin", raw: `{"id":"node-1","kinds":["tAg_Admin"]}`, valid: false},
	{name: "kind Tag_", raw: `{"id":"node-1","kinds":["User","Tag_"]}`, valid: false},
	{name: "kind tagged", raw: `{"id":"node-1","kinds":["tagged"]}`, valid: true},
	{name: "kind tag-admin", raw: `{"id":"node-1","kinds":["tag-admin"]}`, valid: true},
	{name: "kind ta", raw: `{"id":"node-1","kinds":["ta"]}`, valid: true},
	{name: "kind with tag inside", raw: `{"id":"node-1","kinds":["xtag_"]}`, valid: true},
	{name: "kind with newline after tag", raw: `{"id":"node-1","kinds":["tag\n"]}`, valid: true},

	{name: "null properties", raw: `{"id":"node-1","kinds":["User"],"properties":null}`, valid: true},
	{name: "empty properties", raw: `{"id":"node-1","kinds":["User"],"properties":{}}`, valid: true},
	{name: "array properties", raw: `{"id":"node-1","kinds":["User"],"properties":[]}`, valid: false},
	{name: "string properties", raw: `{"id":"node-1","kinds":["User"],"properties":"name"}`, valid: false},
	{name: "primitive property values", raw: `{"id":"node-1","kinds":["User"],"properties":{"name":"alpha","score":-1.5e3,"count":0,"enabled":false}}`, valid: true},
	{name: "objectid property", raw: `{"id":"node-1","kinds":["User"],"properties":{"objectid":"node-1"}}`, valid: false},
	{name: "null objectid property", raw: `{"id":"node-1","kinds":["User"],"properties":{"objectid":null}}`, valid: false},
	{name: "objectid with other case", raw: `{"id":"node-1","kinds":["User"],"properties":{"ObjectID":"node-1"}}`, valid: true},
	{name: "null property value", raw: `{"id":"node-1","kinds":["User"],"properties":{"name":null}}`, valid: false},
	{name: "object property value", raw: `{"id":"node-1","kinds":["User"],"properties":{"profile":{"name":"Alice"}}}`, valid: false},
	{name: "empty array property value", raw: `{"id":"node-1","kinds":["User"],"properties":{"items":[]}}`, valid: true},
	{name: "string array property value", raw: `{"id":"node-1","kinds":["User"],"properties":{"items":["a","b"]}}`, valid: true},
	{name: "number array property value", raw: `{"id":"node-1","kinds":["User"],"properties":{"items":[1,2.5,-3]}}`, valid: true},
	{name: "boolean array property value", raw: `{"id":"node-1","kinds":["User"],"properties":{"items":[true,false]}}`, valid: true},
	{name: "mixed array property value", raw: `{"id":"node-1","kinds":["User"],"properties":{"items":["one",2]}}`, valid: false},
	{name: "mixed array after matching elements", raw: `{"id":"node-1","kinds":["User"],"properties":{"items":[true,true,"no"]}}`, valid: false},
	{name: "null array element", raw: `{"id":"node-1","kinds":["User"],"properties":{"items":[null]}}`, valid: false},
	{name: "nested array element", raw: `{"id":"node-1","kinds":["User"],"properties":{"items":[["a"]]}}`, valid: false},
	{name: "object array element", raw: `{"id":"node-1","kinds":["User"],"properties":{"items":[{"a":1}]}}`, valid: false},

	{name: "string item", raw: `"node-1"`, valid: false},
	{name: "array item", raw: `[]`, valid: false},
	{name: "null item", raw: `null`, valid: false},
	{name: "repeated id keeps last value", raw: `{"id":1,"id":"node-1","kinds":["User"]}`, valid: true, fallsBack: true},
	{name: "repeated property name keeps last value", raw: `{"id":"node-1","kinds":["User"],"properties":{"a":{},"a":1}}`, valid: true, fallsBack: true},
	{name: "escaped names", raw: `{"\u0069d":"node-1","k\u0069nds":["User"]}`, valid: true},
	{name: "escaped properties name", raw: `{"id":"node-1","kinds":["User"],"propert\u0069es":{"objectid":"x"}}`, valid: false},
	{name: "escaped objectid name", raw: `{"id":"node-1","kinds":["User"],"properties":{"object\u0069d":"x"}}`, valid: false},
	{name: "escaped tag kind", raw: `{"id":"node-1","kinds":["\u0054ag_Admin"]}`, valid: false},
	{name: "number out of range in an additional name", raw: `{"id":"node-1","kinds":["User"],"extra":{"deep":[1e400]}}`, valid: false},
	{name: "lone surrogate escape", raw: `{"id":"\ud800","kinds":["User"]}`, valid: true},
	{name: "trailing value", raw: `{"id":"node-1","kinds":["User"]}0`, valid: false},
	{name: "repeated kinds keeps last value", raw: `{"id":"node-1","kinds":["User"],"kinds":["TAG"]}`, valid: false},
	{name: "number out of range", raw: `{"id":"node-1","kinds":["User"],"properties":{"size":1e400}}`, valid: false},
}

var edgeRuleAssertions = []openGraphRuleAssertion{
	{name: "id endpoints", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: true},
	{name: "explicit match_by id and name", raw: `{"start":{"match_by":"id","value":"node-1"},"end":{"match_by":"name","value":"node-2"},"kind":"RELATED"}`, valid: true},
	{name: "endpoint kind filters", raw: `{"start":{"value":"node-1","kind":"tag_Admin"},"end":{"value":"node-2","kind":"User"},"kind":"RELATED"}`, valid: true},
	{name: "additional names", raw: `{"start":{"value":"node-1","note":1},"end":{"value":"node-2"},"kind":"RELATED","extra":{"nested":true}}`, valid: true},

	{name: "missing start", raw: `{"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "missing end", raw: `{"start":{"value":"node-1"},"kind":"RELATED"}`, valid: false},
	{name: "null start", raw: `{"start":null,"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "string end", raw: `{"start":{"value":"node-1"},"end":"node-2","kind":"RELATED"}`, valid: false},

	{name: "missing kind", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"}}`, valid: false},
	{name: "null kind", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":null}`, valid: false},
	{name: "empty kind", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":""}`, valid: false},
	{name: "kind with digits and underscores", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"_Member_Of_2"}`, valid: true},
	{name: "kind with hyphen", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"bad-kind"}`, valid: false},
	{name: "kind with trailing newline", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED\n"}`, valid: false},
	{name: "kind with non-ASCII letter", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"Ä"}`, valid: false},
	{name: "kind tag", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"tag"}`, valid: false},
	{name: "kind TAG_Admin", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"TAG_Admin"}`, valid: false},
	{name: "kind tagged", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"tagged"}`, valid: true},

	{name: "unknown match_by", raw: `{"start":{"match_by":"objectid","value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "null match_by", raw: `{"start":{"match_by":null,"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "numeric match_by", raw: `{"start":{"match_by":1,"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "numeric value", raw: `{"start":{"value":1},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "null value", raw: `{"start":{"value":null},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "numeric endpoint kind", raw: `{"start":{"value":"node-1","kind":1},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "id endpoint requires value", raw: `{"start":{"match_by":"id"},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "endpoint without match_by or value", raw: `{"start":{},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},

	{name: "property endpoint", raw: `{"start":{"match_by":"property","property_matchers":[{"key":"name","operator":"equals","value":"Alice"},{"key":"age","operator":"equals","value":3},{"key":"admin","operator":"equals","value":true}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: true},
	{name: "property matcher with additional names", raw: `{"start":{"match_by":"property","property_matchers":[{"key":"name","operator":"equals","value":"Alice","note":1}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: true},
	{name: "property endpoint requires matchers", raw: `{"start":{"match_by":"property"},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property endpoint cannot use value", raw: `{"start":{"match_by":"property","value":"node-1","property_matchers":[{"key":"name","operator":"equals","value":"Alice"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property endpoint cannot use null value", raw: `{"start":{"match_by":"property","value":null,"property_matchers":[{"key":"name","operator":"equals","value":"Alice"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "id endpoint cannot use matchers", raw: `{"start":{"match_by":"id","value":"node-1","property_matchers":[{"key":"name","operator":"equals","value":"Alice"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "endpoint without match_by cannot use matchers", raw: `{"start":{"value":"node-1","property_matchers":[{"key":"name","operator":"equals","value":"Alice"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "empty property matchers", raw: `{"start":{"match_by":"property","property_matchers":[]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "object property matchers", raw: `{"start":{"match_by":"property","property_matchers":{"key":"name"}},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "string property matcher", raw: `{"start":{"match_by":"property","property_matchers":["name"]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property matcher missing key", raw: `{"start":{"match_by":"property","property_matchers":[{"operator":"equals","value":"Alice"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property matcher numeric key", raw: `{"start":{"match_by":"property","property_matchers":[{"key":1,"operator":"equals","value":"Alice"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property matcher missing operator", raw: `{"start":{"match_by":"property","property_matchers":[{"key":"name","value":"Alice"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property matcher other operator", raw: `{"start":{"match_by":"property","property_matchers":[{"key":"name","operator":"contains","value":"Alice"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property matcher missing value", raw: `{"start":{"match_by":"property","property_matchers":[{"key":"name","operator":"equals"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property matcher null value", raw: `{"start":{"match_by":"property","property_matchers":[{"key":"name","operator":"equals","value":null}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property matcher object value", raw: `{"start":{"match_by":"property","property_matchers":[{"key":"name","operator":"equals","value":{"first":"Alice"}}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "property matcher array value", raw: `{"start":{"match_by":"property","property_matchers":[{"key":"name","operator":"equals","value":["Alice"]}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},

	{name: "null properties", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED","properties":null}`, valid: true},
	{name: "objectid property", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED","properties":{"objectid":"edge-1"}}`, valid: true},
	{name: "primitive and array property values", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED","properties":{"name":"a","weight":1,"active":true,"labels":["a"],"ports":[],"flags":[false]}}`, valid: true},
	{name: "array properties", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED","properties":[]}`, valid: false},
	{name: "null property value", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED","properties":{"name":null}}`, valid: false},
	{name: "object property value", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED","properties":{"profile":{"name":"Alice"}}}`, valid: false},
	{name: "mixed array property value", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED","properties":{"items":[1,"two"]}}`, valid: false},

	{name: "string item", raw: `"edge"`, valid: false},
	{name: "null item", raw: `null`, valid: false},
	{name: "repeated kind keeps last value", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"bad-kind","kind":"RELATED"}`, valid: true, fallsBack: true},
	{name: "escaped match_by value", raw: `{"start":{"match_by":"propert\u0079","property_matchers":[{"key":"name","operator":"equal\u0073","value":"Alice"}]},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: true},
	{name: "escaped edge kind", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED\u002d"}`, valid: false},
	{name: "trailing value", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED"}0`, valid: false},
	{name: "number out of range in an endpoint", raw: `{"start":{"value":"node-1","note":1e400},"end":{"value":"node-2"},"kind":"RELATED"}`, valid: false},
	{name: "number out of range", raw: `{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED","properties":{"size":-1e400}}`, valid: false},
}

// pinnedSchemaDigests are the SHA-256 digests of the schema files the native rules mirror, using LF line endings.
var pinnedSchemaDigests = map[string]string{
	"jsonschema/node.json": "5fdb4d16674399eadf5ee06f0dc311a336a5de2d9d671f2a581b644a896ce278",
	"jsonschema/edge.json": "5cbcaf2539dc4e6b45a24f8832f5bab6af52f74bf7a7cd4e03df1c3e2d5b0afa",
}

// jsonSchemaModule and pinnedJSONSchemaVersion pin the JSON Schema library the native rules were checked against. A new
// version can change what the schemas accept without either schema file changing.
const (
	jsonSchemaModule        = "github.com/santhosh-tekuri/jsonschema/v6"
	pinnedJSONSchemaVersion = "v6.0.3"
)

// schemaAcceptsOpenGraphItem reports whether schema accepts rawItem, decoding it as the validator does.
func schemaAcceptsOpenGraphItem(schema *jsonschema.Schema, rawItem []byte) bool {
	item, err := unmarshalOpenGraphItem(rawItem)
	return err == nil && schema.Validate(item) == nil
}

func assertOpenGraphRuleMatchesSchema(t *testing.T, schema *jsonschema.Schema, rule openGraphItemRule, assertions []openGraphRuleAssertion) {
	t.Helper()

	for _, assertion := range assertions {
		t.Run(assertion.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, assertion.valid, schemaAcceptsOpenGraphItem(schema, []byte(assertion.raw)), "JSON Schema")

			if assertion.fallsBack {
				assert.False(t, rule([]byte(assertion.raw)), "native rule must leave this item to the JSON Schema")
			} else {
				assert.Equal(t, assertion.valid, rule([]byte(assertion.raw)), "native rule")
			}
		})
	}
}

func TestOpenGraphNodeRuleMatchesSchema(t *testing.T) {
	t.Parallel()

	schema, err := LoadSchema()
	require.NoError(t, err)

	assertOpenGraphRuleMatchesSchema(t, schema.NodeSchema, acceptsOpenGraphNode, nodeRuleAssertions)
}

func TestOpenGraphEdgeRuleMatchesSchema(t *testing.T) {
	t.Parallel()

	schema, err := LoadSchema()
	require.NoError(t, err)

	assertOpenGraphRuleMatchesSchema(t, schema.EdgeSchema, acceptsOpenGraphEdge, edgeRuleAssertions)
}

// schemaExamples returns the "examples" listed in one of the embedded schema files.
func schemaExamples(t testing.TB, path string) []json.RawMessage {
	t.Helper()

	var document struct {
		Examples []json.RawMessage `json:"examples"`
	}

	rawSchema, err := fs.ReadFile(schemaFiles, path)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(rawSchema, &document))
	require.NotEmpty(t, document.Examples)

	return document.Examples
}

func TestOpenGraphRulesAcceptSchemaExamples(t *testing.T) {
	t.Parallel()

	var (
		nodeExamples = schemaExamples(t, "jsonschema/node.json")
		edgeExamples = schemaExamples(t, "jsonschema/edge.json")
	)

	for _, example := range nodeExamples {
		assert.True(t, acceptsOpenGraphNode([]byte(example)), "node example: %s", example)
	}

	for _, example := range edgeExamples {
		assert.True(t, acceptsOpenGraphEdge([]byte(example)), "edge example: %s", example)
	}
}

func TestOpenGraphRuleSchemasArePinned(t *testing.T) {
	t.Parallel()

	for path, pinnedDigest := range pinnedSchemaDigests {
		rawSchema, err := fs.ReadFile(schemaFiles, path)
		require.NoError(t, err)

		digest := sha256.Sum256(bytes.ReplaceAll(rawSchema, []byte("\r\n"), []byte("\n")))
		assert.Equal(t, pinnedDigest, hex.EncodeToString(digest[:]),
			"%s changed: update the native rules in opengraph_rules.go to match it, add assertions for the change in "+
				"opengraph_rules_internal_test.go, then update pinnedSchemaDigests", path)
	}
}

// TestOpenGraphRulesRunOnlyForEmbeddedSchemas checks that the native rules never stand in for a schema they do not
// mirror: a Schema built by hand has no rules, and replacing NodeSchema or EdgeSchema after LoadSchema turns off the
// rule for that array only.
func TestOpenGraphRulesRunOnlyForEmbeddedSchemas(t *testing.T) {
	t.Parallel()

	var (
		rejectEverythingFS = fstest.MapFS{"jsonschema/node.json": {Data: []byte(`{"not":{}}`)}}
		rawPayload         = `{"graph":{"nodes":[{"id":"node-1","kinds":["User"]}],"edges":[{"start":{"value":"node-1"},"end":{"value":"node-2"},"kind":"RELATED"}]}}`
	)

	assert.Nil(t, Schema{}.openGraphNodeRule())
	assert.Nil(t, Schema{}.openGraphEdgeRule())

	schema, err := LoadSchema()
	require.NoError(t, err)

	schema.NodeSchema, err = loadSchemaFromFS(rejectEverythingFS, "node.json")
	require.NoError(t, err)
	assert.Nil(t, schema.openGraphNodeRule())
	assert.NotNil(t, schema.openGraphEdgeRule())

	validator := NewValidator(strings.NewReader(rawPayload), schema)
	parsedData, report, err := validator.ParseAndValidate()

	assert.ErrorIs(t, err, ErrValidationErrors)
	assert.Equal(t, 1, parsedData.OpengraphData.NodesValidated)
	assert.Equal(t, 1, parsedData.OpengraphData.EdgesValidated)
	require.Len(t, report.ValidationErrors, 1)
	assert.Equal(t, "/graph/nodes[0]", report.ValidationErrors[0].Location)
}

func TestOpenGraphRuleSchemaLibraryIsPinned(t *testing.T) {
	t.Parallel()

	var (
		buildInfo, found = debug.ReadBuildInfo()
		version          = ""
	)

	require.True(t, found, "test binary has no build information")

	for _, dependency := range buildInfo.Deps {
		if dependency.Path == jsonSchemaModule {
			version = dependency.Version
			if dependency.Replace != nil {
				version = dependency.Replace.Path + "@" + dependency.Replace.Version
			}
		}
	}

	require.NotEmpty(t, version, "%s is not in the test binary's build information", jsonSchemaModule)
	assert.Equal(t, pinnedJSONSchemaVersion, version,
		"%s changed: review the new version for changes in what node.json and edge.json accept, add assertions for any "+
			"to opengraph_rules_internal_test.go, run FuzzOpenGraphNodeRuleNeverAcceptsSchemaRejects and "+
			"FuzzOpenGraphEdgeRuleNeverAcceptsSchemaRejects for several minutes each, then update pinnedJSONSchemaVersion",
		jsonSchemaModule)
}

// builtWithRaceDetector reports whether the test binary was built with -race, which instruments memory accesses and
// changes what allocates.
func builtWithRaceDetector() bool {
	buildInfo, found := debug.ReadBuildInfo()
	if !found {
		return false
	}

	for _, setting := range buildInfo.Settings {
		if setting.Key == "-race" {
			return setting.Value == "true"
		}
	}

	return false
}

// TestOpenGraphRulesAcceptWithoutAllocating holds the rules to accepting a valid item without allocating. That relies on
// jsontext reading a bytes.Buffer in place and on the scanner staying in the pool, either of which a Go or jsontext
// change could quietly undo.
func TestOpenGraphRulesAcceptWithoutAllocating(t *testing.T) {
	if builtWithRaceDetector() {
		t.Skip("the race detector changes what allocates")
	}

	var assertions = []struct {
		name    string
		rule    openGraphItemRule
		rawItem string
	}{
		{name: "node", rule: acceptsOpenGraphNode, rawItem: `{"id":"node-1","kinds":["User","Base"],"properties":{"name":"alpha","score":1.5,"enabled":true,"labels":["a","b"],"ports":[1,2],"flags":[false],"empty":[]}}`},
		{name: "edge", rule: acceptsOpenGraphEdge, rawItem: `{"start":{"value":"node-1","kind":"User"},"end":{"match_by":"property","property_matchers":[{"key":"name","operator":"equals","value":"Bob"}]},"kind":"MemberOf","properties":{"weight":1}}`},
		{name: "escaped names and kinds", rule: acceptsOpenGraphNode, rawItem: `{"\u0069d":"node-1","kinds":["\u0055ser"],"properties":{"n\u0061me":"\u00e9"}}`},
	}

	for _, assertion := range assertions {
		rawItem := []byte(assertion.rawItem)
		require.True(t, assertion.rule(rawItem), assertion.name)

		allocations := testing.AllocsPerRun(100, func() {
			assertion.rule(rawItem)
		})

		assert.Zero(t, allocations, "%s: accepting a valid item allocated", assertion.name)
	}
}

func TestOpenGraphItemScannerResetForPoolDropsLargeUnquotedBuffer(t *testing.T) {
	t.Parallel()

	var (
		smallBuffer = make([]byte, 0, maxPooledUnquotedBytes)
		largeBuffer = make([]byte, 0, maxPooledUnquotedBytes+1)
		scanner     = &openGraphItemScanner{unquoted: smallBuffer}
	)

	scanner.resetForPool()
	assert.Equal(t, maxPooledUnquotedBytes, cap(scanner.unquoted), "a buffer within the limit is kept")

	scanner.unquoted = largeBuffer
	scanner.resetForPool()
	assert.Nil(t, scanner.unquoted, "a buffer over the limit is dropped")
}

// TestParseAndValidateMatchesWithoutOpenGraphRules checks that the native rules change nothing a caller can see: the
// same payload gives the same parsed data, report and error whether or not the rules run.
func TestParseAndValidateMatchesWithoutOpenGraphRules(t *testing.T) {
	t.Parallel()

	var (
		nodes = make([]string, 0, len(nodeRuleAssertions))
		edges = make([]string, 0, len(edgeRuleAssertions))
	)

	schemaWithRules, err := LoadSchema()
	require.NoError(t, err)
	require.NotNil(t, schemaWithRules.openGraphNodeRule())
	require.NotNil(t, schemaWithRules.openGraphEdgeRule())

	// Identical schemas compiled separately are different schemas to the rules, so they turn the rules off.
	schemaWithoutRules := schemaWithRules
	schemaWithoutRules.NodeSchema, err = loadSchema("node.json")
	require.NoError(t, err)
	schemaWithoutRules.EdgeSchema, err = loadSchema("edge.json")
	require.NoError(t, err)
	require.Nil(t, schemaWithoutRules.openGraphNodeRule())
	require.Nil(t, schemaWithoutRules.openGraphEdgeRule())

	// Items whose decoding fails end validation, so they are left out to let every other item be validated.
	for _, assertion := range nodeRuleAssertions {
		if _, err := unmarshalOpenGraphItem([]byte(assertion.raw)); err == nil {
			nodes = append(nodes, assertion.raw)
		}
	}

	for _, assertion := range edgeRuleAssertions {
		if _, err := unmarshalOpenGraphItem([]byte(assertion.raw)); err == nil {
			edges = append(edges, assertion.raw)
		}
	}

	rawPayload := []byte(`{"metadata":{"source_kind":"Base"},"graph":{"nodes":[` + strings.Join(nodes, ",") + `],"edges":[` + strings.Join(edges, ",") + `]}}`)

	for _, maxValidationErrors := range []int{0, 15} {
		var (
			validatorWithRules    = NewValidator(bytes.NewReader(rawPayload), schemaWithRules)
			validatorWithoutRules = NewValidator(bytes.NewReader(rawPayload), schemaWithoutRules)
		)

		validatorWithRules.maxValidationErrors = maxValidationErrors
		validatorWithoutRules.maxValidationErrors = maxValidationErrors

		parsedWithRules, reportWithRules, errWithRules := validatorWithRules.ParseAndValidate()
		parsedWithoutRules, reportWithoutRules, errWithoutRules := validatorWithoutRules.ParseAndValidate()

		assert.Equal(t, parsedWithoutRules, parsedWithRules, "max validation errors %d", maxValidationErrors)
		assert.Equal(t, reportWithoutRules, reportWithRules, "max validation errors %d", maxValidationErrors)
		assert.Equal(t, errWithoutRules, errWithRules, "max validation errors %d", maxValidationErrors)
		assert.NotEmpty(t, reportWithRules.ValidationErrors, "max validation errors %d", maxValidationErrors)
	}
}

// fuzzOpenGraphRule fails when rule accepts an item that schema rejects, the one mistake a native rule must never make.
func fuzzOpenGraphRule(f *testing.F, schema *jsonschema.Schema, rule openGraphItemRule, assertions []openGraphRuleAssertion, examples []json.RawMessage) {
	for _, assertion := range assertions {
		f.Add([]byte(assertion.raw))
	}

	for _, example := range examples {
		f.Add([]byte(example))
	}

	f.Fuzz(func(t *testing.T, rawItem []byte) {
		if rule(rawItem) && !schemaAcceptsOpenGraphItem(schema, rawItem) {
			t.Fatalf("native rule accepted an item the JSON Schema rejects: %q", rawItem)
		}
	})
}

func FuzzOpenGraphNodeRuleNeverAcceptsSchemaRejects(f *testing.F) {
	schema, err := LoadSchema()
	require.NoError(f, err)

	fuzzOpenGraphRule(f, schema.NodeSchema, acceptsOpenGraphNode, nodeRuleAssertions, schemaExamples(f, "jsonschema/node.json"))
}

func FuzzOpenGraphEdgeRuleNeverAcceptsSchemaRejects(f *testing.F) {
	schema, err := LoadSchema()
	require.NoError(f, err)

	fuzzOpenGraphRule(f, schema.EdgeSchema, acceptsOpenGraphEdge, edgeRuleAssertions, schemaExamples(f, "jsonschema/edge.json"))
}
