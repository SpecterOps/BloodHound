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

package services

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/specterops/dawgs/cypher/frontend"
	"github.com/stretchr/testify/require"
)

func validExtensionInput() GraphExtensionInput {
	return GraphExtensionInput{
		ExtensionInput:            ExtensionInput{Name: "Test", Version: "v1.0.0", Namespace: "TEST"},
		NodeKindsInput:            NodesInput{{Name: "TEST_Node"}, {Name: "TEST_Environment"}},
		RelationshipKindsInput:    []RelationshipKindInput{{Name: "TEST_Edge"}},
		EnvironmentsInput:         EnvironmentsInput{{EnvironmentKindName: "TEST_Environment", SourceKindName: "Base", PrincipalKinds: []string{"TEST_Node"}}},
		RelationshipFindingsInput: []RelationshipFindingInput{{Name: "TEST_Finding", RelationshipKindName: "TEST_Edge", EnvironmentKindName: "TEST_Environment"}},
		SavedQueriesInput:         SavedQueriesInput{{QueryKey: "TEST_query", Name: "Query", Query: "MATCH (n) RETURN n"}},
		PZRulesInput:              PZRulesInput{{ExtensionRuleId: "TEST_rule", Name: "Rule", Seeds: []SelectorSeedInput{{Type: SelectorTypeCypher, Value: "MATCH (n) RETURN n"}}}},
	}
}

func TestGraphExtensionInput_validate(t *testing.T) {
	t.Parallel()
	var tests = []struct {
		name      string
		configure func(*GraphExtensionInput)
		wantError string
	}{
		{
			name: "valid full extension",
		},
		{
			name:      "missing name",
			configure: func(input *GraphExtensionInput) { input.ExtensionInput.Name = "" },
			wantError: "extension name is required",
		},
		{
			name:      "missing version",
			configure: func(input *GraphExtensionInput) { input.ExtensionInput.Version = "" },
			wantError: "extension version is required",
		},
		{
			name:      "invalid version",
			configure: func(input *GraphExtensionInput) { input.ExtensionInput.Version = "invalid" },
			wantError: "not valid semver",
		},
		{
			name:      "missing namespace",
			configure: func(input *GraphExtensionInput) { input.ExtensionInput.Namespace = " " },
			wantError: "extension namespace is required",
		},
		{
			name:      "reserved namespace",
			configure: func(input *GraphExtensionInput) { input.ExtensionInput.Namespace = "tAg_audit" },
			wantError: "uses reserved namespace 'tag'",
		},
		{
			name:      "no node kinds",
			configure: func(input *GraphExtensionInput) { input.NodeKindsInput = nil },
			wantError: "node kinds are required",
		},
		{
			name: "duplicate nodes",
			configure: func(input *GraphExtensionInput) {
				input.NodeKindsInput = append(input.NodeKindsInput, input.NodeKindsInput[0])
			},
			wantError: "duplicate graph kinds",
		},
		{
			name:      "node namespace",
			configure: func(input *GraphExtensionInput) { input.NodeKindsInput[0].Name = "Other_Node" },
			wantError: "node kind Other_Node is missing extension namespace prefix",
		},
		{
			name:      "empty node name",
			configure: func(input *GraphExtensionInput) { input.NodeKindsInput[0].Name = "TEST_ " },
			wantError: "node kind cannot be empty after the namespace prefix",
		},
		{
			name:      "invalid icon color",
			configure: func(input *GraphExtensionInput) { input.NodeKindsInput[0].IconColor = "red" },
			wantError: "invalid hex color",
		},
		{
			name: "duplicate relationships",
			configure: func(input *GraphExtensionInput) {
				input.RelationshipKindsInput = append(input.RelationshipKindsInput, input.RelationshipKindsInput[0])
			},
			wantError: "duplicate graph kinds",
		},
		{
			name:      "relationship namespace",
			configure: func(input *GraphExtensionInput) { input.RelationshipKindsInput[0].Name = "Other_Edge" },
			wantError: "edge kind Other_Edge is missing extension namespace prefix",
		},
		{
			name:      "empty relationship name",
			configure: func(input *GraphExtensionInput) { input.RelationshipKindsInput[0].Name = "TEST_ " },
			wantError: "edge kind cannot be empty after the namespace prefix",
		},
		{
			name:      "node and relationship collision",
			configure: func(input *GraphExtensionInput) { input.RelationshipKindsInput[0].Name = "TEST_Node" },
			wantError: "duplicate graph kinds",
		},
		{
			name:      "environment namespace",
			configure: func(input *GraphExtensionInput) { input.EnvironmentsInput[0].EnvironmentKindName = "Other_Environment" },
			wantError: "environment kind Other_Environment is missing extension namespace prefix",
		},
		{
			name:      "empty environment name",
			configure: func(input *GraphExtensionInput) { input.EnvironmentsInput[0].EnvironmentKindName = "TEST_ " },
			wantError: "environment kind cannot be empty after the namespace prefix",
		},
		{
			name:      "undeclared environment",
			configure: func(input *GraphExtensionInput) { input.EnvironmentsInput[0].EnvironmentKindName = "TEST_Missing" },
			wantError: "environment TEST_Missing not declared as a node kind",
		},
		{
			name: "duplicate environments",
			configure: func(input *GraphExtensionInput) {
				input.EnvironmentsInput = append(input.EnvironmentsInput, input.EnvironmentsInput[0])
			},
			wantError: "duplicate graph environments",
		},
		{
			name:      "empty source",
			configure: func(input *GraphExtensionInput) { input.EnvironmentsInput[0].SourceKindName = "" },
			wantError: "source kind cannot be empty",
		},
		{
			name:      "source collides with node",
			configure: func(input *GraphExtensionInput) { input.EnvironmentsInput[0].SourceKindName = "TEST_Node" },
			wantError: "conflicts with existing node kind",
		},
		{
			name:      "source collides with relationship",
			configure: func(input *GraphExtensionInput) { input.EnvironmentsInput[0].SourceKindName = "TEST_Edge" },
			wantError: "conflicts with existing relationship kind",
		},
		{
			name: "principal namespace",
			configure: func(input *GraphExtensionInput) {
				input.EnvironmentsInput[0].PrincipalKinds = []string{"Other_Principal"}
			},
			wantError: "principal kind Other_Principal is missing extension namespace prefix",
		},
		{
			name:      "empty principal name",
			configure: func(input *GraphExtensionInput) { input.EnvironmentsInput[0].PrincipalKinds = []string{"TEST_ "} },
			wantError: "principal kind cannot be empty after the namespace prefix",
		},
		{
			name:      "principal kind not declared as a node kind",
			configure: func(input *GraphExtensionInput) { input.EnvironmentsInput[0].PrincipalKinds = []string{"TEST_Missing"} },
			wantError: "principal kind TEST_Missing not declared node kind",
		},
		{
			name:      "finding namespace",
			configure: func(input *GraphExtensionInput) { input.RelationshipFindingsInput[0].Name = "Other_Finding" },
			wantError: "finding Other_Finding is missing extension namespace prefix",
		},
		{
			name:      "empty finding name",
			configure: func(input *GraphExtensionInput) { input.RelationshipFindingsInput[0].Name = "TEST_ " },
			wantError: "finding cannot be empty after the namespace prefix",
		},
		{
			name: "finding relationship namespace",
			configure: func(input *GraphExtensionInput) {
				input.RelationshipFindingsInput[0].RelationshipKindName = "Other_Edge"
			},
			wantError: "finding relationship kind Other_Edge is missing extension namespace prefix",
		},
		{
			name: "undeclared finding relationship",
			configure: func(input *GraphExtensionInput) {
				input.RelationshipFindingsInput[0].RelationshipKindName = "TEST_Missing"
			},
			wantError: "finding relationship kind TEST_Missing not declared as a relationship kind",
		},
		{
			name:      "empty finding environment kind",
			configure: func(input *GraphExtensionInput) { input.RelationshipFindingsInput[0].EnvironmentKindName = "" },
			wantError: "graph schema relationship finding TEST_Finding environment kind is required",
		},
		{
			name:      "whitespace finding environment kind",
			configure: func(input *GraphExtensionInput) { input.RelationshipFindingsInput[0].EnvironmentKindName = "  " },
			wantError: "graph schema relationship finding TEST_Finding environment kind is required",
		},
		{
			name: "finding environment kind from another extension",
			configure: func(input *GraphExtensionInput) {
				input.RelationshipFindingsInput[0].EnvironmentKindName = "OTHER_Environment"
			},
		},
		{
			name: "findings without PZ rules",
			configure: func(input *GraphExtensionInput) {
				input.PZRulesInput = nil
			},
		},
		{
			name: "duplicate findings",
			configure: func(input *GraphExtensionInput) {
				input.RelationshipFindingsInput = append(input.RelationshipFindingsInput, input.RelationshipFindingsInput[0])
			},
			wantError: "duplicate graph schema relationship finding",
		},
		{
			name:      "invalid node info",
			configure: func(input *GraphExtensionInput) { input.NodeKindsInput[0].Info = KindInfoInputs{{}} },
			wantError: "invalid kind info title",
		},
		{
			name:      "invalid relationship info",
			configure: func(input *GraphExtensionInput) { input.RelationshipKindsInput[0].Info = KindInfoInputs{{}} },
			wantError: "invalid kind info title",
		},
		{
			name:      "invalid PZ rule",
			configure: func(input *GraphExtensionInput) { input.PZRulesInput[0].ExtensionRuleId = "" },
			wantError: "privilege zone rule requires a 'key' value",
		},
		{
			name:      "invalid saved query",
			configure: func(input *GraphExtensionInput) { input.SavedQueriesInput[0].QueryKey = "" },
			wantError: "saved query key is required",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var input = validExtensionInput()
			if testCase.configure != nil {
				testCase.configure(&input)
			}
			var err = input.validate()
			if testCase.wantError != "" {
				require.ErrorContains(t, err, testCase.wantError)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestValidateKindInfo(t *testing.T) {
	t.Parallel()
	var tests = []struct {
		name      string
		configure func(KindInfoInputs) KindInfoInputs
		wantError error
	}{
		{
			name: "valid info and template",
		},
		{
			name: "invalid key",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].InfoKey = "Invalid Key!"
				return info
			},
			wantError: ErrInvalidKindInfoKey,
		},
		{
			name: "key too long",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].InfoKey = strings.Repeat("a", 129)
				return info
			},
			wantError: ErrInvalidKindInfoKey,
		},
		{
			name: "blank title",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].Title = " "
				return info
			},
			wantError: ErrInvalidKindInfoTitle,
		},
		{
			name: "too many entries",
			configure: func(info KindInfoInputs) KindInfoInputs {
				return make(KindInfoInputs, 101)
			},
			wantError: ErrTooManyKindInfoEntries,
		},
		{
			name: "negative position",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].Position = -1
				return info
			},
			wantError: ErrInvalidKindInfoPosition,
		},
		{
			name: "missing content",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].Content = nil
				return info
			},
			wantError: ErrInvalidKindInfoContent,
		},
		{
			name: "missing markdown content string",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].Content = json.RawMessage(`{"markdown":{}}`)
				return info
			},
			wantError: ErrInvalidKindInfoContent,
		},
		{
			name: "unknown content field",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].Content = json.RawMessage(`{"markdown":{"content":"safe","extra":true}}`)
				return info
			},
			wantError: ErrInvalidKindInfoContent,
		},
		{
			name: "empty markdown is allowed",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].Content = json.RawMessage(`{"markdown":{"content":""}}`)
				return info
			},
		},
		{
			name: "invalid template",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].Content = json.RawMessage(`{"markdown":{"content":"{{ end }}"}}`)
				return info
			},
			wantError: ErrInvalidKindInfoTemplate,
		},
		{
			name: "unsupported template function",
			configure: func(info KindInfoInputs) KindInfoInputs {
				info[0].Content = json.RawMessage(`{"markdown":{"content":"{{ regexMatch \"a\" \"a\" }}"}}`)
				return info
			},
			wantError: ErrInvalidKindInfoTemplate,
		},
		{
			name: "duplicate key",
			configure: func(info KindInfoInputs) KindInfoInputs {
				return append(info, KindInfoInput{InfoKey: info[0].InfoKey, Title: "Other", Position: 1, Content: info[0].Content})
			},
			wantError: ErrKindInfoDuplicateInfoKey,
		},
		{
			name: "duplicate position",
			configure: func(info KindInfoInputs) KindInfoInputs {
				return append(info, KindInfoInput{InfoKey: "other", Title: "Other", Position: 0, Content: info[0].Content})
			},
			wantError: ErrKindInfoDuplicatePosition,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var info = KindInfoInputs{{InfoKey: "overview", Title: "Overview", Content: json.RawMessage(`{"markdown":{"content":"{{ .Properties.name | upper }}"}}`)}}
			if testCase.configure != nil {
				info = testCase.configure(info)
			}
			var err = validateKindInfo("TEST_Node", info)
			if testCase.wantError != nil {
				require.ErrorIs(t, err, testCase.wantError)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestSavedQueriesInput_Validate(t *testing.T) {
	t.Parallel()
	var tests = []struct {
		name      string
		configure func(SavedQueriesInput) SavedQueriesInput
		wantError string
		wantCause error
	}{
		{
			name: "valid query",
		},
		{
			name: "blank key",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				queries[0].QueryKey = " "
				return queries
			},
			wantError: "saved query key is required",
		},
		{
			name: "wrong namespace",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				queries[0].QueryKey = "OTHER_query"
				return queries
			},
			wantError: "missing extension namespace prefix",
		},
		{
			name: "blank key suffix",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				queries[0].QueryKey = "TEST_ "
				return queries
			},
			wantError: "key cannot be empty after namespace",
		},
		{
			name: "blank name",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				queries[0].Name = " "
				return queries
			},
			wantError: "saved query name is required",
		},
		{
			name: "blank query",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				queries[0].Query = " "
				return queries
			},
			wantError: "saved query text is required",
		},
		{
			name: "duplicate key",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				return append(queries, SavedQueryInput{QueryKey: queries[0].QueryKey, Name: "Other", Query: "RETURN 1"})
			},
			wantError: "duplicate graph schema saved query key",
		},
		{
			name: "duplicate name",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				return append(queries, SavedQueryInput{QueryKey: "TEST_other", Name: queries[0].Name, Query: "RETURN 1"})
			},
			wantError: "duplicate graph schema saved query name",
		},
		{
			name: "invalid cypher",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				queries[0].Query = "MATCH (n RETURN n"
				return queries
			},
			wantError: "contains invalid Cypher",
		},
		{
			name: "updating cypher",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				queries[0].Query = "CREATE (n) RETURN n"
				return queries
			},
			wantError: "updating clauses are not supported",
		},
		{
			name: "procedure invocation",
			configure: func(queries SavedQueriesInput) SavedQueriesInput {
				queries[0].Query = "CALL db.labels()"
				return queries
			},
			wantError: "contains invalid Cypher",
			wantCause: frontend.ErrProcedureInvocationNotSupported,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var queries = validExtensionInput().SavedQueriesInput
			if testCase.configure != nil {
				queries = testCase.configure(queries)
			}
			var err = queries.Validate("TEST")
			if testCase.wantError != "" {
				require.ErrorContains(t, err, testCase.wantError)
			} else {
				require.NoError(t, err)
			}
			if testCase.wantCause != nil {
				require.ErrorIs(t, err, testCase.wantCause)
			}
		})
	}
}

func TestPZRulesInputValidate(t *testing.T) {
	t.Parallel()

	var tests = []struct {
		name      string
		configure func(PZRulesInput)
		wantErr   string
	}{
		{
			name: "success_-_one_cypher_seed",
		},
		{
			name: "error_-_wrong_namespace_prefix",
			configure: func(rules PZRulesInput) {
				rules[0].ExtensionRuleId = "OTHER_rule"
			},
			wantErr: "privilege zone rule key OTHER_rule is missing extension namespace prefix",
		},
		{
			name: "error_-_blank_key_suffix",
			configure: func(rules PZRulesInput) {
				rules[0].ExtensionRuleId = "TEST_ "
			},
			wantErr: "privilege zone rule key cannot be empty after namespace",
		},
		{
			name: "error_-_multiple_seeds",
			configure: func(rules PZRulesInput) {
				rules[0].Seeds = append(rules[0].Seeds, rules[0].Seeds[0])
			},
			wantErr: "requires exactly one seed",
		},
		{
			name: "error_-_object_id_seed",
			configure: func(rules PZRulesInput) {
				rules[0].Seeds[0].Type = SelectorTypeObjectId
			},
			wantErr: "must be of cypher type",
		},
		{
			name: "error_-_invalid_cypher_seed",
			configure: func(rules PZRulesInput) {
				rules[0].Seeds[0].Value = "MATCH (n RETURN n"
			},
			wantErr: "contains invalid Cypher seed",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var rules = PZRulesInput{{
				ExtensionRuleId: "TEST_rule",
				Name:            "Rule",
				Seeds:           []SelectorSeedInput{{Type: SelectorTypeCypher, Value: "MATCH (n) RETURN n"}},
			}}
			if testCase.configure != nil {
				testCase.configure(rules)
			}

			var err = rules.Validate("TEST")
			if testCase.wantErr != "" {
				require.ErrorContains(t, err, testCase.wantErr)
				return
			}

			require.NoError(t, err)
		})
	}
}

func TestMarkdownValidator_Validate(t *testing.T) {
	t.Parallel()

	var testCases = []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name: "success_-_plain_markdown_safe", input: "**hello** [x](http://y)", wantErr: false},
		{
			name: "success_-_aligned_table_safe", input: "| a | b |\n|:--|--:|\n| 1 | 2 |\n", wantErr: false},
		{
			name: "success_-_fenced_code_with_language_safe", input: "```go\nfmt.Println(1)\n```\n", wantErr: false},
		{
			name: "error_-_script_tag_rejected", input: "<script>alert(1)</script>", wantErr: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				validator = newMarkdownValidator()
				err       = validator.validate(testCase.input)
			)
			if testCase.wantErr {
				require.ErrorIs(t, err, errUnsafeMarkdownContent)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
