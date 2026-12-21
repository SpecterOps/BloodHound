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
	"github.com/specterops/bloodhound/server/assetgroups/internal/appdb"
	"github.com/specterops/bloodhound/server/assetgroups/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// SQL strings are compared via pgxmock.QueryMatcherEqual, which whitespace-normalises
// both sides, so column order, table name, WHERE, ORDER BY and parameter shape are load-bearing.
func newTestStore(t *testing.T) (*appdb.Store, pgxmock.PgxPoolIface) {
	t.Helper()
	pool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return appdb.NewStore(pool), pool
}

func assetGroupRowColumns() []string {
	return []string{"id", "name", "tag", "system_group", "created_at", "updated_at"}
}

func assetGroupSelectorRowColumns() []string {
	return []string{"id", "asset_group_id", "name", "selector", "system_selector", "created_at", "updated_at"}
}

func collectionRowColumns() []string {
	return []string{"id", "asset_group_id", "created_at", "updated_at"}
}

func collectionEntryRowColumns() []string {
	return []string{"id", "asset_group_collection_id", "object_id", "node_label", "properties", "created_at", "updated_at"}
}

func TestStore_GetAssetGroup(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx context.Context
		id  int32
	}
	type want struct {
		assetGroup  services.AssetGroup
		err         error
		errContains string
	}

	var (
		dbErr        = errors.New("connection refused")
		createdAt    = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		updatedAt    = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		expectedBase = services.AssetGroup{
			ID:          3,
			Name:        "Tier Zero",
			Tag:         "admin_tier_0",
			SystemGroup: true,
			Selectors:   []services.AssetGroupSelector{},
			CreatedAt:   createdAt,
			UpdatedAt:   updatedAt,
		}
		expectedFull = services.AssetGroup{
			ID:          3,
			Name:        "Tier Zero",
			Tag:         "admin_tier_0",
			SystemGroup: true,
			MemberCount: 2,
			CreatedAt:   createdAt,
			UpdatedAt:   updatedAt,
			Selectors: []services.AssetGroupSelector{
				{ID: 11, AssetGroupID: 3, Name: "domain admins", Selector: "S-1-5-21-1-512", SystemSelector: true, CreatedAt: createdAt, UpdatedAt: updatedAt},
				{ID: 12, AssetGroupID: 3, Name: "custom", Selector: "S-1-5-21-1-1100", SystemSelector: false, CreatedAt: createdAt, UpdatedAt: updatedAt},
			},
		}
	)

	tests := []struct {
		name      string
		args      args
		setupMock func(pool pgxmock.PgxPoolIface)
		want      want
	}{
		{
			name: "Success: group with selectors and members is returned",
			args: args{ctx: context.Background(), id: 3},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(`SELECT id, name, tag, system_group, created_at, updated_at FROM asset_groups WHERE id = $1 LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(assetGroupRowColumns()).AddRow(int32(3), "Tier Zero", "admin_tier_0", true, createdAt, updatedAt),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, name, selector, system_selector, created_at, updated_at FROM asset_group_selectors WHERE asset_group_id = $1`).WithArgs(int32(3)).WillReturnRows(
					pool.NewRows(assetGroupSelectorRowColumns()).
						AddRow(int32(11), int32(3), "domain admins", "S-1-5-21-1-512", true, createdAt, updatedAt).
						AddRow(int32(12), int32(3), "custom", "S-1-5-21-1-1100", false, createdAt, updatedAt),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, created_at, updated_at FROM asset_group_collections WHERE asset_group_id = $1 ORDER BY created_at DESC, id LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(collectionRowColumns()).AddRow(int64(40), int32(3), createdAt, updatedAt),
				)
				pool.ExpectQuery(`SELECT id, asset_group_collection_id, object_id, node_label, properties, created_at, updated_at FROM asset_group_collection_entries WHERE asset_group_collection_id = $1`).WithArgs(int64(40)).WillReturnRows(
					pool.NewRows(collectionEntryRowColumns()).
						AddRow(int64(1), int64(40), "S-1-5-21-1-1", "User", []byte(`{"a":1}`), createdAt, updatedAt).
						AddRow(int64(2), int64(40), "S-1-5-21-1-2", "Group", nil, createdAt, updatedAt),
				)
			},
			want: want{assetGroup: expectedFull},
		},
		{
			name: "Success: group without a collection has member count 0",
			args: args{ctx: context.Background(), id: 3},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(`SELECT id, name, tag, system_group, created_at, updated_at FROM asset_groups WHERE id = $1 LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(assetGroupRowColumns()).AddRow(int32(3), "Tier Zero", "admin_tier_0", true, createdAt, updatedAt),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, name, selector, system_selector, created_at, updated_at FROM asset_group_selectors WHERE asset_group_id = $1`).WithArgs(int32(3)).WillReturnRows(
					pool.NewRows(assetGroupSelectorRowColumns()),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, created_at, updated_at FROM asset_group_collections WHERE asset_group_id = $1 ORDER BY created_at DESC, id LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(collectionRowColumns()),
				)
			},
			want: want{assetGroup: expectedBase},
		},
		{
			name: "Success: NULL columns map to zero values",
			args: args{ctx: context.Background(), id: 3},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(`SELECT id, name, tag, system_group, created_at, updated_at FROM asset_groups WHERE id = $1 LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(assetGroupRowColumns()).AddRow(int32(3), "Tier Zero", "admin_tier_0", nil, nil, nil),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, name, selector, system_selector, created_at, updated_at FROM asset_group_selectors WHERE asset_group_id = $1`).WithArgs(int32(3)).WillReturnRows(
					pool.NewRows(assetGroupSelectorRowColumns()).AddRow(int32(11), nil, nil, nil, nil, nil, nil),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, created_at, updated_at FROM asset_group_collections WHERE asset_group_id = $1 ORDER BY created_at DESC, id LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(collectionRowColumns()),
				)
			},
			want: want{assetGroup: services.AssetGroup{
				ID: 3, Name: "Tier Zero", Tag: "admin_tier_0",
				Selectors: []services.AssetGroupSelector{{ID: 11}},
			}},
		},
		{
			name: "Error: maps zero rows to ErrNotFound",
			args: args{ctx: context.Background(), id: 3},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(`SELECT id, name, tag, system_group, created_at, updated_at FROM asset_groups WHERE id = $1 LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(assetGroupRowColumns()),
				)
			},
			want: want{err: services.ErrNotFound},
		},
		{
			name: "Error: propagates group query errors",
			args: args{ctx: context.Background(), id: 3},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(`SELECT id, name, tag, system_group, created_at, updated_at FROM asset_groups WHERE id = $1 LIMIT $2`).WithArgs(int32(3), 1).WillReturnError(dbErr)
			},
			want: want{err: dbErr},
		},
		{
			name: "Error: propagates selectors query errors",
			args: args{ctx: context.Background(), id: 3},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(`SELECT id, name, tag, system_group, created_at, updated_at FROM asset_groups WHERE id = $1 LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(assetGroupRowColumns()).AddRow(int32(3), "Tier Zero", "admin_tier_0", true, createdAt, updatedAt),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, name, selector, system_selector, created_at, updated_at FROM asset_group_selectors WHERE asset_group_id = $1`).WithArgs(int32(3)).WillReturnError(dbErr)
			},
			want: want{err: dbErr},
		},
		{
			name: "Error: propagates collection query errors",
			args: args{ctx: context.Background(), id: 3},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(`SELECT id, name, tag, system_group, created_at, updated_at FROM asset_groups WHERE id = $1 LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(assetGroupRowColumns()).AddRow(int32(3), "Tier Zero", "admin_tier_0", true, createdAt, updatedAt),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, name, selector, system_selector, created_at, updated_at FROM asset_group_selectors WHERE asset_group_id = $1`).WithArgs(int32(3)).WillReturnRows(
					pool.NewRows(assetGroupSelectorRowColumns()),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, created_at, updated_at FROM asset_group_collections WHERE asset_group_id = $1 ORDER BY created_at DESC, id LIMIT $2`).WithArgs(int32(3), 1).WillReturnError(dbErr)
			},
			want: want{err: dbErr},
		},
		{
			name: "Error: propagates entries query errors",
			args: args{ctx: context.Background(), id: 3},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(`SELECT id, name, tag, system_group, created_at, updated_at FROM asset_groups WHERE id = $1 LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(assetGroupRowColumns()).AddRow(int32(3), "Tier Zero", "admin_tier_0", true, createdAt, updatedAt),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, name, selector, system_selector, created_at, updated_at FROM asset_group_selectors WHERE asset_group_id = $1`).WithArgs(int32(3)).WillReturnRows(
					pool.NewRows(assetGroupSelectorRowColumns()),
				)
				pool.ExpectQuery(`SELECT id, asset_group_id, created_at, updated_at FROM asset_group_collections WHERE asset_group_id = $1 ORDER BY created_at DESC, id LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(collectionRowColumns()).AddRow(int64(40), int32(3), createdAt, updatedAt),
				)
				pool.ExpectQuery(`SELECT id, asset_group_collection_id, object_id, node_label, properties, created_at, updated_at FROM asset_group_collection_entries WHERE asset_group_collection_id = $1`).WithArgs(int64(40)).WillReturnError(dbErr)
			},
			want: want{err: dbErr},
		},
		{
			name: "Error: wraps a malformed group row",
			args: args{ctx: context.Background(), id: 3},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(`SELECT id, name, tag, system_group, created_at, updated_at FROM asset_groups WHERE id = $1 LIMIT $2`).WithArgs(int32(3), 1).WillReturnRows(
					pool.NewRows(assetGroupRowColumns()).AddRow("not-an-int", "Tier Zero", "admin_tier_0", true, createdAt, updatedAt),
				)
			},
			want: want{errContains: "finding asset group:"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			if tt.setupMock != nil {
				tt.setupMock(pool)
			}

			got, err := store.GetAssetGroup(tt.args.ctx, tt.args.id)
			switch {
			case tt.want.err != nil:
				assert.ErrorIs(t, err, tt.want.err)
			case tt.want.errContains != "":
				assert.ErrorContains(t, err, tt.want.errContains)
			default:
				require.NoError(t, err)
				assert.Equal(t, tt.want.assetGroup, got)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}
