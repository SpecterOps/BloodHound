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

package appdb_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_GetAssetGroupTagSelectorsByExtensionId(t *testing.T) {
	t.Parallel()

	createdAt := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Hour)

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectQuery(`SELECT id, asset_group_tag_id, created_at, created_by, updated_at, updated_by, disabled_at, disabled_by, name, description, is_default, allow_disable, auto_certify, rule_key, extension_id FROM asset_group_tag_selectors WHERE extension_id = \$1 ORDER BY name ASC, asset_group_tag_id ASC, id ASC`).
			WithArgs(int32(73)).
			WillReturnRows(pool.NewRows([]string{
				"id", "asset_group_tag_id", "created_at", "created_by", "updated_at", "updated_by",
				"disabled_at", "disabled_by", "name", "description", "is_default", "allow_disable",
				"auto_certify", "rule_key", "extension_id",
			}).AddRow(
				15, 8, createdAt, "creator", updatedAt, "updater",
				nil, nil, "selector", "description", true, false,
				2, "rule-key", int32(73),
			))

		selectors, err := store.GetAssetGroupTagSelectorsByExtensionId(context.Background(), 73)

		require.NoError(t, err)
		require.Len(t, selectors, 1)
		assert.Equal(t, services.AssetGroupTagSelector{
			ID:              15,
			AssetGroupTagId: 8,
			CreatedAt:       createdAt,
			CreatedBy:       "creator",
			UpdatedAt:       updatedAt,
			UpdatedBy:       "updater",
			Name:            "selector",
			Description:     "description",
			AutoCertify:     services.SelectorAutoCertifyMethodSeedsOnly,
			IsDefault:       true,
			RuleKey:         null.StringFrom("rule-key"),
			ExtensionId:     null.Int32From(73),
		}, selectors[0])
	})

	t.Run("empty result", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectQuery(`SELECT id, asset_group_tag_id, created_at, created_by, updated_at, updated_by, disabled_at, disabled_by, name, description, is_default, allow_disable, auto_certify, rule_key, extension_id FROM asset_group_tag_selectors WHERE extension_id = \$1 ORDER BY name ASC, asset_group_tag_id ASC, id ASC`).
			WithArgs(int32(73)).
			WillReturnRows(pool.NewRows([]string{
				"id", "asset_group_tag_id", "created_at", "created_by", "updated_at", "updated_by",
				"disabled_at", "disabled_by", "name", "description", "is_default", "allow_disable",
				"auto_certify", "rule_key", "extension_id",
			}))

		selectors, err := store.GetAssetGroupTagSelectorsByExtensionId(context.Background(), 73)

		require.NoError(t, err)
		assert.NotNil(t, selectors)
		assert.Empty(t, selectors)
	})

	t.Run("query error", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)
		queryErr := errors.New("db unavailable")

		pool.ExpectQuery(`SELECT id, asset_group_tag_id, created_at, created_by, updated_at, updated_by, disabled_at, disabled_by, name, description, is_default, allow_disable, auto_certify, rule_key, extension_id FROM asset_group_tag_selectors WHERE extension_id = \$1 ORDER BY name ASC, asset_group_tag_id ASC, id ASC`).
			WithArgs(int32(73)).
			WillReturnError(queryErr)

		selectors, err := store.GetAssetGroupTagSelectorsByExtensionId(context.Background(), 73)

		assert.Nil(t, selectors)
		assert.ErrorIs(t, err, queryErr)
	})
}
