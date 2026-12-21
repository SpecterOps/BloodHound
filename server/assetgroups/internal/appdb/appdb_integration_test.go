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

//go:build integration

package appdb_test

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peterldowns/pgtestdb"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/test/integration/utils"
	"github.com/specterops/bloodhound/server/assetgroups/internal/appdb"
	"github.com/specterops/bloodhound/server/assetgroups/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupStoreAndPool spins up an isolated postgres database via pgtestdb, applies all
// migrations, and returns a Store backed by the resulting pgx pool along with the pool
// so tests can seed rows directly.
func setupStoreAndPool(t *testing.T) (*appdb.Store, *pgxpool.Pool) {
	t.Helper()

	var (
		ctx      = t.Context()
		connConf = pgtestdb.Custom(t, getPostgresConfig(t), pgtestdb.NoopMigrator{})
	)

	cfg, err := config.NewDefaultConnectionConfiguration(connConf.URL())
	require.NoError(t, err)

	gormDB, dbPool, err := database.OpenDatabase(cfg.Database)
	require.NoError(t, err)

	bhDB := database.NewBloodhoundDB(gormDB, dbPool, auth.NewIdentityResolver(), cfg)
	require.NoError(t, bhDB.Migrate(ctx))

	t.Cleanup(func() { bhDB.Close(context.Background()) })

	return appdb.NewStore(dbPool), dbPool
}

// getPostgresConfig reads the integration test connection details and returns a
// pgtestdb.Config for spinning up isolated databases. Supports TCP and unix-socket hosts.
func getPostgresConfig(t *testing.T) pgtestdb.Config {
	t.Helper()

	cfg, err := utils.LoadIntegrationTestConfig()
	require.NoError(t, err)

	environmentMap := make(map[string]string)
	for entry := range strings.FieldsSeq(cfg.Database.Connection) {
		if parts := strings.SplitN(entry, "=", 2); len(parts) == 2 {
			environmentMap[parts[0]] = parts[1]
		}
	}

	if strings.HasPrefix(environmentMap["host"], "/") {
		return pgtestdb.Config{
			DriverName: "pgx",
			User:       environmentMap["user"],
			Password:   environmentMap["password"],
			Database:   environmentMap["dbname"],
			Options:    fmt.Sprintf("host=%s", url.PathEscape(environmentMap["host"])),
			TestRole: &pgtestdb.Role{
				Username:     environmentMap["user"],
				Password:     environmentMap["password"],
				Capabilities: "NOSUPERUSER NOCREATEROLE",
			},
		}
	}

	return pgtestdb.Config{
		DriverName:                "pgx",
		Host:                      environmentMap["host"],
		Port:                      environmentMap["port"],
		User:                      environmentMap["user"],
		Password:                  environmentMap["password"],
		Database:                  environmentMap["dbname"],
		Options:                   "sslmode=disable",
		ForceTerminateConnections: true,
	}
}

func seedAssetGroup(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) int32 {
	t.Helper()

	var id int32
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO asset_groups (name, tag, system_group, created_at, updated_at) VALUES ($1, $2, false, now(), now()) RETURNING id`,
		name, strings.ReplaceAll(strings.ToLower(name), " ", "_"),
	).Scan(&id))
	return id
}

func seedSelector(t *testing.T, ctx context.Context, pool *pgxpool.Pool, assetGroupID int32, name string, systemSelector bool) int32 {
	t.Helper()

	var id int32
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO asset_group_selectors (asset_group_id, name, selector, system_selector, created_at, updated_at) VALUES ($1, $2, $3, $4, now(), now()) RETURNING id`,
		assetGroupID, name, "S-1-5-21-"+name, systemSelector,
	).Scan(&id))
	return id
}

func seedCollection(t *testing.T, ctx context.Context, pool *pgxpool.Pool, assetGroupID int32, createdAt time.Time, entryCount int) {
	t.Helper()

	var collectionID int64
	require.NoError(t, pool.QueryRow(ctx,
		`INSERT INTO asset_group_collections (asset_group_id, created_at, updated_at) VALUES ($1, $2, $2) RETURNING id`,
		assetGroupID, createdAt,
	).Scan(&collectionID))

	for entry := range entryCount {
		_, err := pool.Exec(ctx,
			`INSERT INTO asset_group_collection_entries (asset_group_collection_id, object_id, node_label, properties, created_at, updated_at) VALUES ($1, $2, 'User', '{}', now(), now())`,
			collectionID, fmt.Sprintf("S-1-5-21-%d", entry),
		)
		require.NoError(t, err)
	}
}

func TestStore_GetAssetGroup_Integration(t *testing.T) {
	type testCase struct {
		name    string
		setup   func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int32
		id      int32
		wantErr error
		assert  func(t *testing.T, assetGroupID int32, assetGroup services.AssetGroup)
	}

	tests := []testCase{
		{
			name: "Success: returns selectors and the member count of the latest collection",
			setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int32 {
				t.Helper()
				var (
					groupID = seedAssetGroup(t, ctx, pool, "Integration Group")
					now     = time.Now().UTC()
				)
				seedSelector(t, ctx, pool, groupID, "first", true)
				seedSelector(t, ctx, pool, groupID, "second", false)
				seedCollection(t, ctx, pool, groupID, now.Add(-time.Hour), 1)
				seedCollection(t, ctx, pool, groupID, now, 3)
				return groupID
			},
			assert: func(t *testing.T, assetGroupID int32, assetGroup services.AssetGroup) {
				t.Helper()
				assert.Equal(t, assetGroupID, assetGroup.ID)
				assert.Equal(t, "Integration Group", assetGroup.Name)
				assert.Equal(t, "integration_group", assetGroup.Tag)
				assert.False(t, assetGroup.SystemGroup)
				assert.Equal(t, 3, assetGroup.MemberCount)
				require.Len(t, assetGroup.Selectors, 2)
				selectorsByName := make(map[string]services.AssetGroupSelector, len(assetGroup.Selectors))
				for _, selector := range assetGroup.Selectors {
					selectorsByName[selector.Name] = selector
				}
				assert.True(t, selectorsByName["first"].SystemSelector)
				assert.False(t, selectorsByName["second"].SystemSelector)
				assert.Equal(t, assetGroupID, selectorsByName["second"].AssetGroupID)
				assert.False(t, assetGroup.CreatedAt.IsZero())
			},
		},
		{
			name: "Success: collections tied on created_at resolve to the lowest id",
			setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int32 {
				t.Helper()
				var (
					groupID = seedAssetGroup(t, ctx, pool, "Tied Group")
					now     = time.Now().UTC()
				)
				seedCollection(t, ctx, pool, groupID, now, 2)
				seedCollection(t, ctx, pool, groupID, now, 5)
				return groupID
			},
			assert: func(t *testing.T, _ int32, assetGroup services.AssetGroup) {
				t.Helper()
				assert.Equal(t, 2, assetGroup.MemberCount)
			},
		},
		{
			name: "Success: group with no collection has member count 0 and no selectors",
			setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int32 {
				t.Helper()
				return seedAssetGroup(t, ctx, pool, "Empty Group")
			},
			assert: func(t *testing.T, assetGroupID int32, assetGroup services.AssetGroup) {
				t.Helper()
				assert.Equal(t, assetGroupID, assetGroup.ID)
				assert.Equal(t, 0, assetGroup.MemberCount)
				assert.Empty(t, assetGroup.Selectors)
			},
		},
		{
			name:    "Error: returns ErrNotFound for an unknown id",
			id:      99999999,
			wantErr: services.ErrNotFound,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var (
				store, pool  = setupStoreAndPool(t)
				ctx          = context.Background()
				assetGroupID = testCase.id
			)

			if testCase.setup != nil {
				assetGroupID = testCase.setup(t, ctx, pool)
			}

			assetGroup, err := store.GetAssetGroup(ctx, assetGroupID)
			if testCase.wantErr != nil {
				assert.ErrorIs(t, err, testCase.wantErr)
			} else {
				require.NoError(t, err)
				testCase.assert(t, assetGroupID, assetGroup)
			}
		})
	}
}
