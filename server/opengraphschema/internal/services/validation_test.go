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

package services_test

import (
	"encoding/json"
	"testing"

	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/require"
)

func TestService_ValidateExtension(t *testing.T) {
	t.Parallel()
	var tests = []struct {
		name      string
		configure func(*services.GraphExtensionInput)
		wantError string
	}{
		{
			name: "valid extension with markdown",
			configure: func(input *services.GraphExtensionInput) {
				var info = services.KindInfoInputs{{InfoKey: "overview", Title: "Overview", Content: json.RawMessage(`{"markdown":{"content":"**Safe** markdown"}}`)}}
				input.NodeKindsInput[0].Info = info
				input.RelationshipKindsInput[0].Info = info
				input.RelationshipFindingsInput = []services.RelationshipFindingInput{{Name: "TEST_Finding", RelationshipKindName: "TEST_Relationship", RemediationInput: services.RemediationInput{ShortDescription: "**Safe**", LongDescription: "[Link](https://example.com)", ShortRemediation: "Use `code`", LongRemediation: "Plain text"}}}
			},
		},
		{
			name:      "invalid schema",
			configure: func(input *services.GraphExtensionInput) { input.ExtensionInput.Name = "" },
			wantError: "graph schema extension name is required",
		},
		{
			name: "unsafe node kind markdown",
			configure: func(input *services.GraphExtensionInput) {
				input.NodeKindsInput[0].Info = unsafeKindInfo()
			},
			wantError: "markdown content contains unsafe or disallowed HTML",
		},
		{
			name: "unsafe relationship kind markdown",
			configure: func(input *services.GraphExtensionInput) {
				input.RelationshipKindsInput[0].Info = unsafeKindInfo()
			},
			wantError: "markdown content contains unsafe or disallowed HTML",
		},
		{
			name: "unsafe remediation markdown",
			configure: func(input *services.GraphExtensionInput) {
				input.RelationshipFindingsInput = []services.RelationshipFindingInput{{
					Name:                 "TEST_Finding",
					RelationshipKindName: "TEST_Relationship",
					RemediationInput:     services.RemediationInput{LongRemediation: "<script>alert(1)</script>"},
				}}
			},
			wantError: "markdown content contains unsafe or disallowed HTML",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				service = services.NewService(nil, nil, nil, nil, nil)
				input   = services.GraphExtensionInput{
					ExtensionInput:         services.ExtensionInput{Name: "Test", Namespace: "TEST", Version: "v1.0.0"},
					NodeKindsInput:         services.NodesInput{{Name: "TEST_Node"}},
					RelationshipKindsInput: []services.RelationshipKindInput{{Name: "TEST_Relationship"}},
				}
			)
			if testCase.configure != nil {
				testCase.configure(&input)
			}
			if err := service.ValidateExtension(input); testCase.wantError != "" {
				require.ErrorIs(t, err, services.ErrGraphExtensionValidation)
				require.ErrorContains(t, err, testCase.wantError)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func unsafeKindInfo() services.KindInfoInputs {
	return services.KindInfoInputs{{InfoKey: "overview", Title: "Overview", Content: json.RawMessage(`{"markdown":{"content":"<script>alert(1)</script>"}}`)}}
}

func TestService_ValidateZipBundle(t *testing.T) {
	t.Parallel()
	var tests = []struct {
		name      string
		findings  []services.RelationshipFindingInput
		rules     services.PZRulesInput
		wantError string
	}{
		{name: "no findings or rules"},
		{name: "findings without rules component", findings: []services.RelationshipFindingInput{{Name: "Finding"}}, wantError: `extension declares relationship findings and requires a "pz_rules.json" component`},
		{name: "findings with empty rules component", findings: []services.RelationshipFindingInput{{Name: "Finding"}}, rules: services.PZRulesInput{}, wantError: `extension declares relationship findings and "pz_rules.json" must contain at least one rule`},
		{name: "findings with rules", findings: []services.RelationshipFindingInput{{Name: "Finding"}}, rules: services.PZRulesInput{{Name: "Rule"}}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				service = services.NewService(nil, nil, nil, nil, nil)
				input   = services.GraphExtensionInput{RelationshipFindingsInput: testCase.findings, PZRulesInput: testCase.rules}
				err     = service.ValidateZipBundle(input)
			)
			if testCase.wantError != "" {
				require.EqualError(t, err, testCase.wantError)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
