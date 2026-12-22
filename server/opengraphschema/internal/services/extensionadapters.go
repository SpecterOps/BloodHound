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
	"github.com/specterops/bloodhound/server/assetgrouptags"
	"github.com/specterops/bloodhound/server/savedqueries"
)

// toSavedQueriesAdapterInput converts the upload's saved queries to the saved queries slice's input type.
func toSavedQueriesAdapterInput(savedQueriesInput SavedQueriesInput) savedqueries.SavedQueriesInput {
	var adapterInput = make(savedqueries.SavedQueriesInput, 0, len(savedQueriesInput))

	for _, savedQueryInput := range savedQueriesInput {
		// The two structs have the same fields, so a conversion keeps them in step: if either changes,
		// this stops compiling.
		adapterInput = append(adapterInput, savedqueries.SavedQueryInput(savedQueryInput))
	}

	return adapterInput
}

// toPZRulesAdapterInput converts the upload's PZ rules to the asset group tags slice's input type. Seed
// types carry over by value because both slices number them the same.
func toPZRulesAdapterInput(pzRulesInput PZRulesInput) assetgrouptags.PZRulesInput {
	var adapterInput = make(assetgrouptags.PZRulesInput, 0, len(pzRulesInput))

	for _, pzRuleInput := range pzRulesInput {
		var seeds = make([]assetgrouptags.SelectorSeed, 0, len(pzRuleInput.Seeds))

		for _, seed := range pzRuleInput.Seeds {
			seeds = append(seeds, assetgrouptags.SelectorSeed{Type: assetgrouptags.SelectorType(seed.Type), Value: seed.Value})
		}

		adapterInput = append(adapterInput, assetgrouptags.PZRuleInput{
			ExtensionRuleId: pzRuleInput.ExtensionRuleId,
			Name:            pzRuleInput.Name,
			Description:     pzRuleInput.Description,
			Seeds:           seeds,
			Enabled:         pzRuleInput.Enabled,
			AllowDisable:    pzRuleInput.AllowDisable,
		})
	}

	return adapterInput
}
