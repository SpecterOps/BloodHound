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

	"github.com/pashagolub/pgxmock/v6"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_GetSelectorsByExtensionId(t *testing.T) {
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

		selectors, err := store.GetSelectorsByExtensionId(context.Background(), 73)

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

		selectors, err := store.GetSelectorsByExtensionId(context.Background(), 73)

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

		selectors, err := store.GetSelectorsByExtensionId(context.Background(), 73)

		assert.Nil(t, selectors)
		assert.ErrorIs(t, err, queryErr)
	})
}

const createAssetGroupTagSelectorQuery = `INSERT INTO asset_group_tag_selectors \(asset_group_tag_id, extension_id, rule_key, created_at, created_by, updated_at, updated_by, disabled_at, disabled_by, name, description, is_default, allow_disable, auto_certify\) VALUES \(\$1, \$2, \$3, NOW\(\), \$4, NOW\(\), \$5, \$6, \$7, \$8, \$9, \$10, \$11, \$12\) RETURNING id, asset_group_tag_id, created_at, created_by, updated_at, updated_by, disabled_at, disabled_by, name, description, is_default, allow_disable, auto_certify, rule_key, extension_id`

func expectCreateAssetGroupTagSelector(pool pgxmock.PgxPoolIface, createdAt time.Time) {
	pool.ExpectQuery(createAssetGroupTagSelectorQuery).
		WithArgs(
			pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
		).
		WillReturnRows(pool.NewRows([]string{
			"id", "asset_group_tag_id", "created_at", "created_by", "updated_at", "updated_by",
			"disabled_at", "disabled_by", "name", "description", "is_default", "allow_disable",
			"auto_certify", "rule_key", "extension_id",
		}).AddRow(
			15, 8, createdAt, "actor-id", createdAt, "actor-id",
			nil, nil, "selector", "description", true, false,
			2, nil, nil,
		))
}

func expectInsertSelectorSeed(pool pgxmock.PgxPoolIface, queryErr error) {
	expectation := pool.ExpectExec(`INSERT INTO asset_group_tag_selector_seeds \(selector_id, type, value\) VALUES \(\$1, \$2, \$3\)`).
		WithArgs(15, services.SelectorTypeObjectId, "seed-value")

	if queryErr != nil {
		expectation.WillReturnError(queryErr)
	} else {
		expectation.WillReturnResult(pgxmock.NewResult("INSERT", 1))
	}
}

func expectInsertSelectorHistory(pool pgxmock.PgxPoolIface, queryErr error) {
	expectation := pool.ExpectExec(`INSERT INTO asset_group_history \(actor, email, target, action, asset_group_tag_id, environment_id, note, created_at\) VALUES \(\$1, \$2, \$3, \$4, \$5, \$6, \$7, NOW\(\)\)`).
		WithArgs(
			"actor-id",
			"actor@example.com",
			"selector",
			services.AssetGroupHistoryActionCreateSelector,
			8,
			pgxmock.AnyArg(),
			pgxmock.AnyArg(),
		)

	if queryErr != nil {
		expectation.WillReturnError(queryErr)
	} else {
		expectation.WillReturnResult(pgxmock.NewResult("INSERT", 1))
	}
}

func TestStore_CreateSelectorWithSeedsAndHistory(t *testing.T) {
	t.Parallel()

	var (
		ctx          = context.Background()
		createdAt    = time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
		databaseErr  = errors.New("db unavailable")
		actor        = services.Actor{ActorID: "actor-id", Email: "actor@example.com"}
		selectorData = services.AssetGroupTagSelector{
			AssetGroupTagId: 8,
			Name:            "selector",
			Description:     "description",
			AutoCertify:     services.SelectorAutoCertifyMethodSeedsOnly,
			IsDefault:       true,
			Seeds: []services.SelectorSeed{{
				Type:  services.SelectorTypeObjectId,
				Value: "seed-value",
			}},
		}
	)

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		expectCreateAssetGroupTagSelector(pool, createdAt)
		expectInsertSelectorSeed(pool, nil)
		expectInsertSelectorHistory(pool, nil)
		pool.ExpectCommit()

		selector, err := store.CreateSelectorWithSeedsAndHistory(ctx, actor, selectorData)

		require.NoError(t, err)
		assert.Equal(t, services.AssetGroupTagSelector{
			ID:              15,
			AssetGroupTagId: 8,
			CreatedAt:       createdAt,
			CreatedBy:       "actor-id",
			UpdatedAt:       createdAt,
			UpdatedBy:       "actor-id",
			Name:            "selector",
			Description:     "description",
			AutoCertify:     services.SelectorAutoCertifyMethodSeedsOnly,
			IsDefault:       true,
			Seeds: []services.SelectorSeed{{
				Type:  services.SelectorTypeObjectId,
				Value: "seed-value",
			}},
		}, selector)
	})

	t.Run("begin failure", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)
		pool.ExpectBegin().WillReturnError(databaseErr)

		_, err := store.CreateSelectorWithSeedsAndHistory(ctx, actor, selectorData)

		assert.ErrorIs(t, err, databaseErr)
	})

	t.Run("selector insert failure rolls back", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)
		pool.ExpectBegin()
		pool.ExpectQuery(createAssetGroupTagSelectorQuery).
			WithArgs(
				pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
				pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
				pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			).
			WillReturnError(databaseErr)
		pool.ExpectRollback()

		_, err := store.CreateSelectorWithSeedsAndHistory(ctx, actor, selectorData)

		assert.ErrorIs(t, err, databaseErr)
	})

	t.Run("seed insert failure rolls back", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)
		pool.ExpectBegin()
		expectCreateAssetGroupTagSelector(pool, createdAt)
		expectInsertSelectorSeed(pool, databaseErr)
		pool.ExpectRollback()

		_, err := store.CreateSelectorWithSeedsAndHistory(ctx, actor, selectorData)

		assert.ErrorIs(t, err, databaseErr)
	})

	t.Run("history insert failure rolls back", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)
		pool.ExpectBegin()
		expectCreateAssetGroupTagSelector(pool, createdAt)
		expectInsertSelectorSeed(pool, nil)
		expectInsertSelectorHistory(pool, databaseErr)
		pool.ExpectRollback()

		_, err := store.CreateSelectorWithSeedsAndHistory(ctx, actor, selectorData)

		assert.ErrorIs(t, err, databaseErr)
	})

	t.Run("commit failure rolls back", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)
		pool.ExpectBegin()
		expectCreateAssetGroupTagSelector(pool, createdAt)
		expectInsertSelectorSeed(pool, nil)
		expectInsertSelectorHistory(pool, nil)
		pool.ExpectCommit().WillReturnError(databaseErr)
		pool.ExpectRollback()

		_, err := store.CreateSelectorWithSeedsAndHistory(ctx, actor, selectorData)

		assert.ErrorIs(t, err, databaseErr)
	})
}

const updateOpenGraphAssetGroupTagSelectorQuery = `UPDATE asset_group_tag_selectors SET updated_at = NOW\(\), updated_by = \$1, name = \$2, description = \$3, disabled_at = \$4, disabled_by = \$5, auto_certify = \$6, is_default = \$7, allow_disable = \$8 WHERE rule_key = \$9 AND extension_id = \$10 RETURNING id, asset_group_tag_id, created_at, created_by, updated_at, updated_by, disabled_at, disabled_by, name, description, is_default, allow_disable, auto_certify, rule_key, extension_id`

func expectOpenGraphAssetGroupTagSelectorUpdate(pool pgxmock.PgxPoolIface, createdAt, updatedAt time.Time) {
	pool.ExpectQuery(updateOpenGraphAssetGroupTagSelectorQuery).
		WithArgs(
			pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
			pgxmock.AnyArg(), pgxmock.AnyArg(),
		).
		WillReturnRows(pool.NewRows([]string{
			"id", "asset_group_tag_id", "created_at", "created_by", "updated_at", "updated_by",
			"disabled_at", "disabled_by", "name", "description", "is_default", "allow_disable",
			"auto_certify", "rule_key", "extension_id",
		}).AddRow(
			15, 8, createdAt, "creator", updatedAt, services.OpengraphActor.ActorID,
			nil, nil, "updated selector", "updated description", true, false,
			2, "rule.key", int32(73),
		))
}

func expectDeleteSelectorSeeds(pool pgxmock.PgxPoolIface, queryErr error) {
	expectation := pool.ExpectExec(`DELETE FROM asset_group_tag_selector_seeds WHERE selector_id = \$1`).
		WithArgs(15)

	if queryErr != nil {
		expectation.WillReturnError(queryErr)
	} else {
		expectation.WillReturnResult(pgxmock.NewResult("DELETE", 1))
	}
}

func expectOpenGraphSelectorHistory(pool pgxmock.PgxPoolIface, queryErr error) {
	expectation := pool.ExpectExec(`INSERT INTO asset_group_history \(actor, email, target, action, asset_group_tag_id, environment_id, note, created_at\) VALUES \(\$1, \$2, \$3, \$4, \$5, \$6, \$7, NOW\(\)\)`).
		WithArgs(
			services.OpengraphActor.ActorID,
			"",
			"updated selector",
			services.AssetGroupHistoryActionUpdateSelector,
			8,
			pgxmock.AnyArg(),
			pgxmock.AnyArg(),
		)

	if queryErr != nil {
		expectation.WillReturnError(queryErr)
	} else {
		expectation.WillReturnResult(pgxmock.NewResult("INSERT", 1))
	}
}

func TestStore_UpdateOpenGraphSelectorWithSeedsAndHistory(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		createdAt   = time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
		updatedAt   = createdAt.Add(time.Hour)
		databaseErr = errors.New("db unavailable")
		input       = services.AssetGroupTagSelector{
			Name:         "updated selector",
			Description:  "updated description",
			AutoCertify:  services.SelectorAutoCertifyMethodSeedsOnly,
			IsDefault:    true,
			AllowDisable: false,
			RuleKey:      null.StringFrom(" rule.key "),
			Seeds: []services.SelectorSeed{{
				Type:  services.SelectorTypeObjectId,
				Value: "new-seed",
			}},
		}
	)

	t.Run("success replaces seeds and records OpenGraph actor", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		expectOpenGraphAssetGroupTagSelectorUpdate(pool, createdAt, updatedAt)
		expectDeleteSelectorSeeds(pool, nil)
		pool.ExpectExec(`INSERT INTO asset_group_tag_selector_seeds \(selector_id, type, value\) VALUES \(\$1, \$2, \$3\)`).
			WithArgs(15, services.SelectorTypeObjectId, "new-seed").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		expectOpenGraphSelectorHistory(pool, nil)
		pool.ExpectCommit()

		selector, err := store.UpdateOpengraphSelectorWithSeedsAndHistory(ctx, 73, input)

		require.NoError(t, err)
		assert.Equal(t, services.AssetGroupTagSelector{
			ID:              15,
			AssetGroupTagId: 8,
			CreatedAt:       createdAt,
			CreatedBy:       "creator",
			UpdatedAt:       updatedAt,
			UpdatedBy:       services.OpengraphActor.ActorID,
			Name:            "updated selector",
			Description:     "updated description",
			AutoCertify:     services.SelectorAutoCertifyMethodSeedsOnly,
			IsDefault:       true,
			RuleKey:         null.StringFrom("rule.key"),
			ExtensionId:     null.Int32From(73),
			Seeds: []services.SelectorSeed{{
				Type:  services.SelectorTypeObjectId,
				Value: "new-seed",
			}},
		}, selector)
	})

	t.Run("nil seeds leave existing seeds untouched", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		expectOpenGraphAssetGroupTagSelectorUpdate(pool, createdAt, updatedAt)
		expectOpenGraphSelectorHistory(pool, nil)
		pool.ExpectCommit()

		inputWithoutSeeds := input
		inputWithoutSeeds.Seeds = nil
		selector, err := store.UpdateOpengraphSelectorWithSeedsAndHistory(ctx, 73, inputWithoutSeeds)

		require.NoError(t, err)
		assert.Nil(t, selector.Seeds)
	})

	t.Run("missing selector rolls back", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		pool.ExpectQuery(updateOpenGraphAssetGroupTagSelectorQuery).
			WithArgs(
				pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
				pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(),
				pgxmock.AnyArg(), pgxmock.AnyArg(),
			).
			WillReturnRows(pool.NewRows([]string{
				"id", "asset_group_tag_id", "created_at", "created_by", "updated_at", "updated_by",
				"disabled_at", "disabled_by", "name", "description", "is_default", "allow_disable",
				"auto_certify", "rule_key", "extension_id",
			}))
		pool.ExpectRollback()

		_, err := store.UpdateOpengraphSelectorWithSeedsAndHistory(ctx, 73, input)

		assert.ErrorIs(t, err, services.ErrAssetGroupTagSelectorNotFound)
	})

	t.Run("seed deletion failure rolls back", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		expectOpenGraphAssetGroupTagSelectorUpdate(pool, createdAt, updatedAt)
		expectDeleteSelectorSeeds(pool, databaseErr)
		pool.ExpectRollback()

		_, err := store.UpdateOpengraphSelectorWithSeedsAndHistory(ctx, 73, input)

		assert.ErrorIs(t, err, databaseErr)
	})

	t.Run("history failure rolls back", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		expectOpenGraphAssetGroupTagSelectorUpdate(pool, createdAt, updatedAt)
		expectDeleteSelectorSeeds(pool, nil)
		pool.ExpectExec(`INSERT INTO asset_group_tag_selector_seeds \(selector_id, type, value\) VALUES \(\$1, \$2, \$3\)`).
			WithArgs(15, services.SelectorTypeObjectId, "new-seed").
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		expectOpenGraphSelectorHistory(pool, databaseErr)
		pool.ExpectRollback()

		_, err := store.UpdateOpengraphSelectorWithSeedsAndHistory(ctx, 73, input)

		assert.ErrorIs(t, err, databaseErr)
	})
}

func TestStore_DeleteSelectorWithSeedsAndHistory(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		actor       = services.Actor{ActorID: "actor-id", Email: "actor@example.com"}
		selector    = services.AssetGroupTagSelector{ID: 15, AssetGroupTagId: 99, Name: "stale selector"}
		deletedName = "deleted selector"
		deletedTag  = 8
		databaseErr = errors.New("db unavailable")
	)

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		pool.ExpectQuery(`DELETE FROM asset_group_tag_selectors WHERE id = \$1 RETURNING name, asset_group_tag_id`).
			WithArgs(selector.ID).
			WillReturnRows(pool.NewRows([]string{"name", "asset_group_tag_id"}).AddRow(deletedName, deletedTag))
		pool.ExpectExec(`INSERT INTO asset_group_history \(actor, email, target, action, asset_group_tag_id, environment_id, note, created_at\) VALUES \(\$1, \$2, \$3, \$4, \$5, \$6, \$7, NOW\(\)\)`).
			WithArgs(
				actor.ActorID,
				actor.Email,
				deletedName,
				services.AssetGroupHistoryActionDeleteSelector,
				deletedTag,
				pgxmock.AnyArg(),
				pgxmock.AnyArg(),
			).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		pool.ExpectCommit()

		err := store.DeleteSelectorWithSeedsAndHistory(ctx, actor, selector.ID)

		require.NoError(t, err)
	})

	t.Run("delete error", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		pool.ExpectQuery(`DELETE FROM asset_group_tag_selectors WHERE id = \$1 RETURNING name, asset_group_tag_id`).
			WithArgs(selector.ID).
			WillReturnError(databaseErr)
		pool.ExpectRollback()

		err := store.DeleteSelectorWithSeedsAndHistory(ctx, actor, selector.ID)

		assert.ErrorIs(t, err, databaseErr)
	})

	t.Run("missing selector returns not found", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		pool.ExpectQuery(`DELETE FROM asset_group_tag_selectors WHERE id = \$1 RETURNING name, asset_group_tag_id`).
			WithArgs(selector.ID).
			WillReturnRows(pool.NewRows([]string{"name", "asset_group_tag_id"}))
		pool.ExpectRollback()

		err := store.DeleteSelectorWithSeedsAndHistory(ctx, actor, selector.ID)

		assert.ErrorIs(t, err, services.ErrAssetGroupTagSelectorNotFound)
	})

	t.Run("history error rolls back deletion", func(t *testing.T) {
		t.Parallel()
		store, pool := newTestStore(t)

		pool.ExpectBegin()
		pool.ExpectQuery(`DELETE FROM asset_group_tag_selectors WHERE id = \$1 RETURNING name, asset_group_tag_id`).
			WithArgs(selector.ID).
			WillReturnRows(pool.NewRows([]string{"name", "asset_group_tag_id"}).AddRow(deletedName, deletedTag))
		pool.ExpectExec(`INSERT INTO asset_group_history \(actor, email, target, action, asset_group_tag_id, environment_id, note, created_at\) VALUES \(\$1, \$2, \$3, \$4, \$5, \$6, \$7, NOW\(\)\)`).
			WithArgs(
				actor.ActorID,
				actor.Email,
				deletedName,
				services.AssetGroupHistoryActionDeleteSelector,
				deletedTag,
				pgxmock.AnyArg(),
				pgxmock.AnyArg(),
			).
			WillReturnError(databaseErr)
		pool.ExpectRollback()

		err := store.DeleteSelectorWithSeedsAndHistory(ctx, actor, selector.ID)

		assert.ErrorIs(t, err, databaseErr)
	})
}
