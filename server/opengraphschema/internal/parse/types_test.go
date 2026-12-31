// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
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

package parse_test

import (
	"encoding/json"
	"testing"

	"github.com/specterops/bloodhound/server/opengraphschema/internal/parse"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/require"
)

func TestToGraphExtensionInput(t *testing.T) {
	var (
		enabled      = false
		allowDisable = true
		payload      = parse.ExtensionPayload{
			GraphSchemaExtension: parse.GraphSchemaExtensionPayload{
				Name:        "Test",
				DisplayName: "Test Extension",
				Version:     "v1.0.0",
				Namespace:   "TEST",
			},
			GraphSchemaNodeKinds: []parse.GraphSchemaNodeKindsPayload{{
				Name: "TEST_Node",
				Info: map[string]parse.KindInfoPayload{
					"overview": {
						Title:    "Overview",
						Position: 2,
						Markdown: json.RawMessage(`{"content":"Node details"}`),
					},
				},
			}},
			GraphSchemaRelationshipKinds: []parse.GraphSchemaRelationshipKindsPayload{{
				Name:          "TEST_Relationship",
				Description:   "Relationship description",
				IsTraversable: true,
			}},
			GraphEnvironments: []parse.EnvironmentPayload{{
				EnvironmentKind: "TEST_Environment",
				SourceKind:      "Base",
				PrincipalKinds:  []string{"TEST_Node"},
			}},
			GraphRelationshipFindings: []parse.RelationshipFindingsPayload{{
				Name:             "TEST_Finding",
				DisplayName:      "Test Finding",
				RelationshipKind: "TEST_Relationship",
				EnvironmentKind:  "TEST_Environment",
				Remediation: parse.RemediationPayload{
					ShortDescription: "Short description",
					LongDescription:  "Long description",
					ShortRemediation: "Short remediation",
					LongRemediation:  "Long remediation",
				},
			}},
			PZRules: &parse.PZRulesPayload{{
				Name:         "Test Rule",
				RuleKey:      "test-rule",
				Seeds:        []parse.SelectorSeedPayload{{Type: parse.SelectorType(2), Value: "MATCH (n) RETURN n"}},
				Enabled:      &enabled,
				AllowDisable: &allowDisable,
			}},
			SavedQueries: &parse.SavedQueriesPayload{{
				QueryKey:    "test-query",
				Name:        "Test Query",
				Query:       "MATCH (n) RETURN n",
				Description: "Query description",
				Category:    "Test",
			}},
		}
		expected = services.GraphExtensionInput{
			ExtensionInput: services.ExtensionInput{
				Name:        "Test",
				DisplayName: "Test Extension",
				Version:     "v1.0.0",
				Namespace:   "TEST",
			},
			NodeKindsInput: services.NodesInput{{
				Name: "TEST_Node",
				Info: services.KindInfoInputs{{
					InfoKey:  "overview",
					Title:    "Overview",
					Position: 2,
					Content:  json.RawMessage(`{"markdown":{"content":"Node details"}}`),
				}},
			}},
			RelationshipKindsInput: []services.RelationshipKindInput{{
				Name:          "TEST_Relationship",
				Description:   "Relationship description",
				IsTraversable: true,
				Info:          services.KindInfoInputs{},
			}},
			EnvironmentsInput: services.EnvironmentsInput{{
				EnvironmentKindName: "TEST_Environment",
				SourceKindName:      "Base",
				PrincipalKinds:      []string{"TEST_Node"},
			}},
			RelationshipFindingsInput: []services.RelationshipFindingInput{{
				Name:                 "TEST_Finding",
				DisplayName:          "Test Finding",
				RelationshipKindName: "TEST_Relationship",
				EnvironmentKindName:  "TEST_Environment",
				RemediationInput: services.RemediationInput{
					ShortDescription: "Short description",
					LongDescription:  "Long description",
					ShortRemediation: "Short remediation",
					LongRemediation:  "Long remediation",
				},
			}},
			PZRulesInput: services.PZRulesInput{{
				ExtensionRuleId: "test-rule",
				Name:            "Test Rule",
				Seeds:           []services.SelectorSeedInput{{Type: services.SelectorType(2), Value: "MATCH (n) RETURN n"}},
				Enabled:         false,
				AllowDisable:    true,
			}},
			SavedQueriesInput: services.SavedQueriesInput{{
				QueryKey:    "test-query",
				Name:        "Test Query",
				Query:       "MATCH (n) RETURN n",
				Description: "Query description",
				Category:    "Test",
			}},
		}
	)

	actual, err := payload.ToGraphExtensionInput()
	require.NoError(t, err)
	require.Equal(t, expected, actual)
}

// TestToGraphExtensionInput_Defaults checks the values filled in for omitted payload fields.
func TestToGraphExtensionInput_Defaults(t *testing.T) {
	t.Parallel()

	var testCases = []struct {
		name    string
		payload parse.ExtensionPayload
		want    services.GraphExtensionInput
		wantErr string
	}{
		{
			name: "success_-_empty_payload",
			want: services.GraphExtensionInput{
				NodeKindsInput:         services.NodesInput{},
				RelationshipKindsInput: []services.RelationshipKindInput{},
				EnvironmentsInput:      services.EnvironmentsInput{},
				SavedQueriesInput:      services.SavedQueriesInput{},
			},
		},
		{
			name: "success_-_privilege_zone_rule_defaults",
			payload: parse.ExtensionPayload{
				PZRules: &parse.PZRulesPayload{{
					RuleKey: "rule_1",
					Name:    "Rule 1",
					Seeds:   []parse.SelectorSeedPayload{{Type: parse.SelectorType(2), Value: "MATCH (n) RETURN n"}},
				}},
			},
			want: services.GraphExtensionInput{
				NodeKindsInput:         services.NodesInput{},
				RelationshipKindsInput: []services.RelationshipKindInput{},
				EnvironmentsInput:      services.EnvironmentsInput{},
				SavedQueriesInput:      services.SavedQueriesInput{},
				PZRulesInput: services.PZRulesInput{{
					ExtensionRuleId: "rule_1",
					Name:            "Rule 1",
					Seeds:           []services.SelectorSeedInput{{Type: services.SelectorType(2), Value: "MATCH (n) RETURN n"}},
					Enabled:         true,
					AllowDisable:    true,
				}},
			},
		},
		{
			name: "error_-_invalid_node_info_markdown",
			payload: parse.ExtensionPayload{
				GraphSchemaNodeKinds: []parse.GraphSchemaNodeKindsPayload{{
					Name: "Bad_Node",
					Info: map[string]parse.KindInfoPayload{"bad": {Title: "Bad", Position: 1, Markdown: json.RawMessage(`{invalid json`)}},
				}},
			},
			wantErr: "error parsing node kind Bad_Node info",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			graphExtensionInput, err := testCase.payload.ToGraphExtensionInput()

			if testCase.wantErr != "" {
				require.ErrorContains(t, err, testCase.wantErr)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, testCase.want, graphExtensionInput)
		})
	}
}
