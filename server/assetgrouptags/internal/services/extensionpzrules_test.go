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
	"context"
	"errors"
	"testing"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services/mocks"
	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"
)

func TestService_ReconcileExtensionPZRules(t *testing.T) {
	t.Parallel()

	type mock struct {
		database *mocks.MockDatabase
	}

	type expected struct {
		result  reconcile.Result[services.AssetGroupTagSelector]
		err     error
		message string
	}

	type testData struct {
		name       string
		inputs     services.PZRulesInput
		setupMocks func(mock)
		expected   expected
	}

	var (
		ctx               = context.Background()
		extensionID       = int32(7)
		tierZeroTag       = services.AssetGroupTag{ID: 1}
		unexpectedErr     = errors.New("database unavailable")
		seed              = services.SelectorSeed{Type: services.SelectorTypeCypher, Value: "MATCH (n) RETURN n"}
		userDisabledAt    = null.TimeFrom(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
		userDisabledBy    = null.StringFrom("user@example.com")
		storedA           = services.AssetGroupTagSelector{ID: 10, RuleKey: null.StringFrom("ext_a"), DisabledAt: userDisabledAt, DisabledBy: userDisabledBy}
		storedB           = services.AssetGroupTagSelector{ID: 11, RuleKey: null.StringFrom("ext_b"), DisabledAt: userDisabledAt, DisabledBy: userDisabledBy}
		storedNoKey       = services.AssetGroupTagSelector{ID: 12}
		inputA            = services.PZRuleInput{ExtensionRuleId: "ext_a", Name: "A", Description: "Rule A", Seeds: []services.SelectorSeed{seed}, Enabled: true, AllowDisable: true}
		inputB            = services.PZRuleInput{ExtensionRuleId: "ext_b", Name: "B", Description: "Rule B"}
		inputC            = services.PZRuleInput{ExtensionRuleId: "ext_c", Name: "C", Description: "Rule C", Seeds: []services.SelectorSeed{seed}, Enabled: true}
		inputD            = services.PZRuleInput{ExtensionRuleId: "ext_d", Name: "D", Description: "Rule D"}
		selectorA         = services.AssetGroupTagSelector{AssetGroupTagId: tierZeroTag.ID, Name: inputA.Name, Description: inputA.Description, AutoCertify: services.SelectorAutoCertifyMethodDisabled, IsDefault: true, AllowDisable: true, RuleKey: storedA.RuleKey, ExtensionId: null.Int32From(extensionID), Seeds: inputA.Seeds, DisabledAt: userDisabledAt, DisabledBy: userDisabledBy}
		selectorB         = services.AssetGroupTagSelector{AssetGroupTagId: tierZeroTag.ID, Name: inputB.Name, Description: inputB.Description, AutoCertify: services.SelectorAutoCertifyMethodDisabled, IsDefault: true, RuleKey: storedB.RuleKey, ExtensionId: null.Int32From(extensionID), Seeds: []services.SelectorSeed{}}
		selectorC         = services.AssetGroupTagSelector{AssetGroupTagId: tierZeroTag.ID, Name: inputC.Name, Description: inputC.Description, AutoCertify: services.SelectorAutoCertifyMethodDisabled, IsDefault: true, RuleKey: null.StringFrom(inputC.ExtensionRuleId), ExtensionId: null.Int32From(extensionID), Seeds: inputC.Seeds}
		updatedA          = services.AssetGroupTagSelector{ID: storedA.ID, Name: inputA.Name, RuleKey: storedA.RuleKey}
		updatedB          = services.AssetGroupTagSelector{ID: storedB.ID, Name: inputB.Name, RuleKey: storedB.RuleKey}
		createdC          = services.AssetGroupTagSelector{ID: 13, Name: inputC.Name, RuleKey: selectorC.RuleKey}
		createdD          = services.AssetGroupTagSelector{ID: 14, Name: inputD.Name, RuleKey: null.StringFrom(inputD.ExtensionRuleId)}
		disabledSelectorD = testifymock.MatchedBy(func(selector services.AssetGroupTagSelector) bool {
			return selector.RuleKey == createdD.RuleKey && selector.DisabledAt.Valid && selector.DisabledBy == null.StringFrom(services.OpengraphActor.ActorID)
		})
		userEnabledA    = services.AssetGroupTagSelector{ID: storedA.ID, RuleKey: storedA.RuleKey}
		bundleDisabledA = services.PZRuleInput{ExtensionRuleId: inputA.ExtensionRuleId, Name: inputA.Name, Description: inputA.Description, Seeds: inputA.Seeds, AllowDisable: true}
		stillEnabledA   = services.AssetGroupTagSelector{AssetGroupTagId: tierZeroTag.ID, Name: inputA.Name, Description: inputA.Description, AutoCertify: services.SelectorAutoCertifyMethodDisabled, IsDefault: true, AllowDisable: true, RuleKey: storedA.RuleKey, ExtensionId: null.Int32From(extensionID), Seeds: inputA.Seeds}
	)

	tt := []testData{
		{
			name:   "success_-_deletes_updates_and_creates_by_rule_key",
			inputs: services.PZRulesInput{inputA, inputB, inputC},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return([]services.AssetGroupTagSelector{storedA, storedB, storedNoKey}, nil)
				mock.database.EXPECT().GetTierZeroTag(ctx).Return(tierZeroTag, nil)
				mock.database.EXPECT().DeleteSelectorWithSeedsAndHistory(ctx, services.OpengraphActor, storedNoKey.ID).Return(nil)
				mock.database.EXPECT().UpdateOpengraphSelectorWithSeedsAndHistory(ctx, extensionID, selectorA).Return(updatedA, nil)
				mock.database.EXPECT().UpdateOpengraphSelectorWithSeedsAndHistory(ctx, extensionID, selectorB).Return(updatedB, nil)
				mock.database.EXPECT().CreateSelectorWithSeedsAndHistory(ctx, services.OpengraphActor, selectorC).Return(createdC, nil)
			},
			expected: expected{result: reconcile.Result[services.AssetGroupTagSelector]{
				Created: []services.AssetGroupTagSelector{createdC},
				Updated: []services.AssetGroupTagSelector{updatedA, updatedB},
				Deleted: []services.AssetGroupTagSelector{storedNoKey},
			}},
		},
		{
			name:   "success_-_creates_disabled_rule_as_opengraph_actor",
			inputs: services.PZRulesInput{inputD},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return(nil, nil)
				mock.database.EXPECT().GetTierZeroTag(ctx).Return(tierZeroTag, nil)
				mock.database.EXPECT().CreateSelectorWithSeedsAndHistory(ctx, services.OpengraphActor, disabledSelectorD).Return(createdD, nil)
			},
			expected: expected{result: reconcile.Result[services.AssetGroupTagSelector]{Created: []services.AssetGroupTagSelector{createdD}}},
		},
		{
			name:   "success_-_keeps_user_enabled_rule",
			inputs: services.PZRulesInput{bundleDisabledA},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return([]services.AssetGroupTagSelector{userEnabledA}, nil)
				mock.database.EXPECT().GetTierZeroTag(ctx).Return(tierZeroTag, nil)
				mock.database.EXPECT().UpdateOpengraphSelectorWithSeedsAndHistory(ctx, extensionID, stillEnabledA).Return(updatedA, nil)
			},
			expected: expected{result: reconcile.Result[services.AssetGroupTagSelector]{Updated: []services.AssetGroupTagSelector{updatedA}}},
		},
		{
			name:   "error_-_fetching_existing_selectors",
			inputs: services.PZRulesInput{inputA},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:   "error_-_fetching_tier_zero_tag",
			inputs: services.PZRulesInput{inputA},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return(nil, nil)
				mock.database.EXPECT().GetTierZeroTag(ctx).Return(services.AssetGroupTag{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:   "error_-_creating_selector",
			inputs: services.PZRulesInput{inputC},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return(nil, nil)
				mock.database.EXPECT().GetTierZeroTag(ctx).Return(tierZeroTag, nil)
				mock.database.EXPECT().CreateSelectorWithSeedsAndHistory(ctx, services.OpengraphActor, selectorC).Return(services.AssetGroupTagSelector{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:   "error_-_updating_selector",
			inputs: services.PZRulesInput{inputA},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return([]services.AssetGroupTagSelector{storedA}, nil)
				mock.database.EXPECT().GetTierZeroTag(ctx).Return(tierZeroTag, nil)
				mock.database.EXPECT().UpdateOpengraphSelectorWithSeedsAndHistory(ctx, extensionID, selectorA).Return(services.AssetGroupTagSelector{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:   "error_-_duplicate_name_on_create",
			inputs: services.PZRulesInput{inputC},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return(nil, nil)
				mock.database.EXPECT().GetTierZeroTag(ctx).Return(tierZeroTag, nil)
				mock.database.EXPECT().CreateSelectorWithSeedsAndHistory(ctx, services.OpengraphActor, selectorC).Return(services.AssetGroupTagSelector{}, services.ErrDuplicateAssetGroupTagSelectorName)
			},
			expected: expected{err: services.ErrDuplicateAssetGroupTagSelectorName, message: "duplicate asset group tag selector name: C"},
		},
		{
			name:   "error_-_duplicate_name_on_update",
			inputs: services.PZRulesInput{inputA},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return([]services.AssetGroupTagSelector{storedA}, nil)
				mock.database.EXPECT().GetTierZeroTag(ctx).Return(tierZeroTag, nil)
				mock.database.EXPECT().UpdateOpengraphSelectorWithSeedsAndHistory(ctx, extensionID, selectorA).Return(services.AssetGroupTagSelector{}, services.ErrDuplicateAssetGroupTagSelectorName)
			},
			expected: expected{err: services.ErrDuplicateAssetGroupTagSelectorName, message: "duplicate asset group tag selector name: A"},
		},
		{
			name:   "error_-_deleting_selector",
			inputs: services.PZRulesInput{},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSelectorsByExtensionId(ctx, extensionID).Return([]services.AssetGroupTagSelector{storedA}, nil)
				mock.database.EXPECT().GetTierZeroTag(ctx).Return(tierZeroTag, nil)
				mock.database.EXPECT().DeleteSelectorWithSeedsAndHistory(ctx, services.OpengraphActor, storedA.ID).Return(unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = mocks.NewMockDatabase(t)
				service      = services.NewService(databaseMock)
			)

			testCase.setupMocks(mock{database: databaseMock})
			actual, err := service.ReconcileExtensionPZRules(ctx, extensionID, testCase.inputs)

			assert.Equal(t, testCase.expected.result, actual)
			assert.ErrorIs(t, err, testCase.expected.err)
			if testCase.expected.message != "" {
				assert.EqualError(t, err, testCase.expected.message)
			}
		})
	}
}
