// Copyright 2026 Specter Ops, Inc.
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
package services

import (
	"testing"

	"github.com/specterops/bloodhound/server/assetgrouptags"
	"github.com/specterops/bloodhound/server/savedqueries"
	"github.com/stretchr/testify/assert"
)

// TestToSavedQueriesAdapterInput checks that every saved query field reaches the saved queries slice.
func TestToSavedQueriesAdapterInput(t *testing.T) {
	t.Parallel()

	type expected struct {
		result savedqueries.SavedQueriesInput
	}

	type testData struct {
		name     string
		input    SavedQueriesInput
		expected expected
	}

	tt := []testData{
		{
			name: "success_-_maps_every_field",
			input: SavedQueriesInput{
				{QueryKey: "ext-query", Name: "Query", Query: "MATCH (n) RETURN n", Description: "Finds nodes", Category: "Extension"},
				{QueryKey: "ext-other", Name: "Other", Query: "MATCH (m) RETURN m"},
			},
			expected: expected{result: savedqueries.SavedQueriesInput{
				{QueryKey: "ext-query", Name: "Query", Query: "MATCH (n) RETURN n", Description: "Finds nodes", Category: "Extension"},
				{QueryKey: "ext-other", Name: "Other", Query: "MATCH (m) RETURN m"},
			}},
		},
		{
			name:  "success_-_maps_no_entries",
			input: nil,
			// An empty, non-nil slice: UpsertExtension's tests expect the adapters to receive one.
			expected: expected{result: savedqueries.SavedQueriesInput{}},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected.result, toSavedQueriesAdapterInput(testCase.input))
		})
	}
}

// TestToPZRulesAdapterInput checks that every PZ rule field and seed reaches the asset group tags slice.
func TestToPZRulesAdapterInput(t *testing.T) {
	t.Parallel()

	type expected struct {
		result assetgrouptags.PZRulesInput
	}

	type testData struct {
		name     string
		input    PZRulesInput
		expected expected
	}

	tt := []testData{
		{
			name: "success_-_maps_every_field",
			input: PZRulesInput{
				{ExtensionRuleId: "ext-rule", Name: "Rule", Description: "Tags extension nodes", Enabled: true, AllowDisable: true,
					Seeds: []SelectorSeedInput{{Type: SelectorTypeObjectId, Value: "S-1-5-21-1"}, {Type: SelectorTypeCypher, Value: "MATCH (n) RETURN n"}}},
				{ExtensionRuleId: "ext-other", Name: "Other"},
			},
			// The seed types are written as numbers (1 ObjectId, 2 Cypher) because assetgrouptags does not export
			// its constants. A rule without seeds gets an empty, non-nil list.
			expected: expected{result: assetgrouptags.PZRulesInput{
				{ExtensionRuleId: "ext-rule", Name: "Rule", Description: "Tags extension nodes", Enabled: true, AllowDisable: true,
					Seeds: []assetgrouptags.SelectorSeed{{Type: 1, Value: "S-1-5-21-1"}, {Type: 2, Value: "MATCH (n) RETURN n"}}},
				{ExtensionRuleId: "ext-other", Name: "Other", Seeds: []assetgrouptags.SelectorSeed{}},
			}},
		},
		{
			name:     "success_-_maps_no_entries",
			input:    nil,
			expected: expected{result: assetgrouptags.PZRulesInput{}},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.expected.result, toPZRulesAdapterInput(testCase.input))
		})
	}
}
