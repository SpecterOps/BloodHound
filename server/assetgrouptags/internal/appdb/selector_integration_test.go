// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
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

//go:build integration

package appdb_test

import (
	"context"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_SelectorCRUD_Integration(t *testing.T) {
	var (
		ctx              = context.Background()
		store, pool      = setupStore(t)
		actor            = services.Actor{ActorID: "selector-integration-actor", Email: "selector-integration@example.com"}
		selector         services.AssetGroupTagSelector
		updatedSelector  services.AssetGroupTagSelector
		tierZeroTag      services.AssetGroupTag
		extensionID      int32
		selectorName     = "Selector Integration Rule"
		updatedRuleName  = "Updated Selector Integration Rule"
		extensionName    = "SelectorIntegrationExtension"
		extensionVersion = "1.0.0"
	)

	tierZeroTag, err := store.GetTierZeroTag(ctx)
	require.NoError(t, err)

	err = pool.QueryRow(ctx, `
		INSERT INTO schema_extensions (name, display_name, version, is_builtin, namespace, created_at, updated_at)
		VALUES ($1, $1, $2, FALSE, $1, NOW(), NOW())
		RETURNING id
	`, extensionName, extensionVersion).Scan(&extensionID)
	require.NoError(t, err)

	t.Run("create selector with seed and creation history", func(t *testing.T) {
		var createInput = services.AssetGroupTagSelector{
			AssetGroupTagId: tierZeroTag.ID,
			ExtensionId:     null.Int32From(extensionID),
			RuleKey:         null.StringFrom("PZ_INTEGRATION_rule"),
			Name:            selectorName,
			Description:     "initial description",
			IsDefault:       true,
			AllowDisable:    true,
			AutoCertify:     services.SelectorAutoCertifyMethodDisabled,
			Seeds: []services.SelectorSeed{{
				Type:  services.SelectorTypeCypher,
				Value: "MATCH (n:IntegrationRule) RETURN n",
			}},
		}

		createdSelector, err := store.CreateSelectorWithSeedsAndHistory(ctx, actor, createInput)
		require.NoError(t, err)

		selector = createdSelector
		assert.NotZero(t, selector.ID)
		assert.Equal(t, tierZeroTag.ID, selector.AssetGroupTagId)
		assert.Equal(t, extensionID, selector.ExtensionId.Int32)
		assert.Equal(t, actor.ActorID, selector.CreatedBy)
		assert.Equal(t, selectorName, selector.Name)
		require.Len(t, selector.Seeds, 1)
		assert.Equal(t, createInput.Seeds[0], selector.Seeds[0])

		var historyCount int
		err = pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM asset_group_history
			WHERE actor = $1 AND target = $2 AND action = $3 AND asset_group_tag_id = $4
		`, actor.ActorID, selectorName, services.AssetGroupHistoryActionCreateSelector, tierZeroTag.ID).Scan(&historyCount)
		require.NoError(t, err)
		assert.Equal(t, 1, historyCount)
	})

	t.Run("create rejects duplicate selector name", func(t *testing.T) {
		duplicateSelector := selector
		duplicateSelector.RuleKey = null.StringFrom("PZ_INTEGRATION_duplicate_name")

		_, err := store.CreateSelectorWithSeedsAndHistory(ctx, actor, duplicateSelector)

		assert.ErrorIs(t, err, services.ErrDuplicateAssetGroupTagSelectorName)
	})

	t.Run("create rejects duplicate extension rule key", func(t *testing.T) {
		duplicateSelector := selector
		duplicateSelector.Name = "Another Selector Integration Rule"

		_, err := store.CreateSelectorWithSeedsAndHistory(ctx, actor, duplicateSelector)

		assert.ErrorIs(t, err, services.ErrDuplicateAssetGroupTagSelectorRuleKey)
	})

	t.Run("update selector and replace seeds", func(t *testing.T) {
		updateInput := selector
		updateInput.Name = updatedRuleName
		updateInput.Description = "updated description"
		updateInput.Seeds = []services.SelectorSeed{{
			Type:  services.SelectorTypeObjectId,
			Value: "S-1-5-21-integration",
		}}

		var err error
		updatedSelector, err = store.UpdateOpengraphSelectorWithSeedsAndHistory(ctx, extensionID, updateInput)
		require.NoError(t, err)

		assert.Equal(t, selector.ID, updatedSelector.ID)
		assert.Equal(t, updatedRuleName, updatedSelector.Name)
		assert.Equal(t, "updated description", updatedSelector.Description)
		assert.Equal(t, services.OpengraphActor.ActorID, updatedSelector.UpdatedBy)
		require.Len(t, updatedSelector.Seeds, 1)
		assert.Equal(t, updateInput.Seeds[0], updatedSelector.Seeds[0])

		var historyCount int
		err = pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM asset_group_history
			WHERE actor = $1 AND target = $2 AND action = $3 AND asset_group_tag_id = $4
		`, services.OpengraphActor.ActorID, updatedRuleName, services.AssetGroupHistoryActionUpdateSelector, tierZeroTag.ID).Scan(&historyCount)
		require.NoError(t, err)
		assert.Equal(t, 1, historyCount)
	})

	t.Run("update returns not found for missing selector", func(t *testing.T) {
		missingSelector := selector
		missingSelector.RuleKey = null.StringFrom("PZ_INTEGRATION_missing")

		_, err := store.UpdateOpengraphSelectorWithSeedsAndHistory(ctx, extensionID, missingSelector)

		assert.ErrorIs(t, err, services.ErrAssetGroupTagSelectorNotFound)
	})

	t.Run("get selector by extension", func(t *testing.T) {
		selectors, err := store.GetSelectorsByExtensionId(ctx, extensionID)
		require.NoError(t, err)
		require.Len(t, selectors, 1)

		assert.Equal(t, updatedSelector.ID, selectors[0].ID)
		assert.Equal(t, tierZeroTag.ID, selectors[0].AssetGroupTagId)
		assert.Equal(t, updatedRuleName, selectors[0].Name)
		assert.Equal(t, "updated description", selectors[0].Description)

		var (
			seedType  services.SelectorType
			seedValue string
		)
		err = pool.QueryRow(ctx, `
			SELECT type, value FROM asset_group_tag_selector_seeds
			WHERE selector_id = $1
		`, updatedSelector.ID).Scan(&seedType, &seedValue)
		require.NoError(t, err)
		assert.Equal(t, services.SelectorTypeObjectId, seedType)
		assert.Equal(t, "S-1-5-21-integration", seedValue)
	})

	t.Run("get returns empty result for extension without selectors", func(t *testing.T) {
		selectors, err := store.GetSelectorsByExtensionId(ctx, extensionID+1_000_000)

		require.NoError(t, err)
		assert.Empty(t, selectors)
	})

	t.Run("delete selector and record deletion history", func(t *testing.T) {
		err := store.DeleteSelectorWithSeedsAndHistory(ctx, actor, updatedSelector.ID)
		require.NoError(t, err)

		selectors, err := store.GetSelectorsByExtensionId(ctx, extensionID)
		require.NoError(t, err)
		assert.Empty(t, selectors)

		var seedCount int
		err = pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM asset_group_tag_selector_seeds
			WHERE selector_id = $1
		`, updatedSelector.ID).Scan(&seedCount)
		require.NoError(t, err)
		assert.Zero(t, seedCount)

		var historyCount int
		err = pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM asset_group_history
			WHERE actor = $1 AND target = $2 AND action = $3 AND asset_group_tag_id = $4
		`, actor.ActorID, updatedRuleName, services.AssetGroupHistoryActionDeleteSelector, tierZeroTag.ID).Scan(&historyCount)
		require.NoError(t, err)
		assert.Equal(t, 1, historyCount)
	})

	t.Run("delete returns not found when selector is already deleted", func(t *testing.T) {
		err := store.DeleteSelectorWithSeedsAndHistory(ctx, actor, updatedSelector.ID)

		assert.ErrorIs(t, err, services.ErrAssetGroupTagSelectorNotFound)

		var historyCount int
		err = pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM asset_group_history
			WHERE actor = $1 AND target = $2 AND action = $3 AND asset_group_tag_id = $4
		`, actor.ActorID, updatedRuleName, services.AssetGroupHistoryActionDeleteSelector, tierZeroTag.ID).Scan(&historyCount)
		require.NoError(t, err)
		assert.Equal(t, 1, historyCount)
	})
}
