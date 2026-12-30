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

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peterldowns/pgtestdb"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/test/integration/utils"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/appdb"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// getPostgresConfig reads the integration test connection details from the
// configured environment and returns a pgtestdb.Config suitable for spinning
// up isolated databases. Supports both TCP and unix-socket host values.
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

// setupStore spins up an isolated postgres database via pgtestdb, applies the
// relational migrations and populates the built-in extension data, then returns a
// Store backed by the resulting pgx pool.
func setupStore(t *testing.T) (*appdb.Store, *pgxpool.Pool) {
	t.Helper()

	var (
		ctx      = context.Background()
		connConf = pgtestdb.Custom(t, getPostgresConfig(t), pgtestdb.NoopMigrator{})
	)

	cfg, err := config.NewDefaultConnectionConfiguration(connConf.URL())
	require.NoError(t, err)

	gormDB, dbPool, err := database.OpenDatabase(cfg.Database)
	require.NoError(t, err)

	bhDB := database.NewBloodhoundDB(gormDB, dbPool, auth.NewIdentityResolver(), cfg)
	require.NoError(t, bhDB.Migrate(ctx))
	require.NoError(t, bhDB.PopulateExtensionData(ctx))
	t.Cleanup(func() { bhDB.Close(ctx) })

	return appdb.NewStore(dbPool), dbPool
}

func TestStore_GetNodeKind_Integration(t *testing.T) {
	type testCase struct {
		name    string
		setup   func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData
		wantErr error
		assert  func(t *testing.T, nodeKind services.NodeKind, data testSetupData)
	}

	tests := []testCase{
		{
			name:  "success_-_returns_node_kind_fields",
			setup: seedNodeKind,
			assert: func(t *testing.T, nodeKind services.NodeKind, data testSetupData) {
				assert.Equal(t, data.nodeKindID, nodeKind.ID)
				assert.Equal(t, data.kindID, nodeKind.KindID)
				assert.Equal(t, "TestNodeKind", nodeKind.Name)
				assert.Equal(t, "Test Node Kind", nodeKind.DisplayName)
				assert.Equal(t, "a test node kind", nodeKind.Description)
				assert.True(t, nodeKind.IsDisplayKind)
				assert.Equal(t, "user", nodeKind.Icon)
				assert.Equal(t, "#fff", nodeKind.Color)
			},
		},
		{
			name: "error_-_returns_ErrNodeKindNotFound",
			setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
				return testSetupData{nodeKindID: int32(999999999)}
			},
			wantErr: services.ErrNodeKindNotFound,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var (
				store, pool = setupStore(t)
				ctx         = context.Background()
				data        = testCase.setup(t, ctx, pool)
			)

			nodeKind, err := store.GetNodeKind(ctx, data.nodeKindID)
			if testCase.wantErr != nil {
				assert.ErrorIs(t, err, testCase.wantErr)
				return
			}
			require.NoError(t, err)
			testCase.assert(t, nodeKind, data)
		})
	}
}

func TestStore_CreateGraphSchemaNodeKind_Integration(t *testing.T) {
	type testSetupData struct {
		extensionID int32
		input       services.NodeInput
		wantErr     error
	}

	type testCase struct {
		name     string
		setup    func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData
		assert   func(t *testing.T, data testSetupData, created services.NodeKind, err error)
		teardown func(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data testSetupData)
	}

	var (
		ctx   = context.Background()
		input = services.NodeInput{
			Name:          "Test_Kind_1",
			DisplayName:   "Test_Kind_1",
			Description:   "A test kind",
			IsDisplayKind: false,
			Icon:          "test_icon",
			IconColor:     "blue",
		}
		teardown = func(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data testSetupData) {
			t.Helper()
			_, err := pool.Exec(ctx, `DELETE FROM kind WHERE name = $1`, data.input.Name)
			require.NoError(t, err)
		}
	)

	tests := []testCase{
		{
			name: "success_-_creates_node_kind",
			setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
				t.Helper()
				seeded := seedNodeKind(t, ctx, pool)
				return testSetupData{extensionID: seeded.extensionID, input: input}
			},
			assert: func(t *testing.T, data testSetupData, created services.NodeKind, err error) {
				t.Helper()
				assert.NoError(t, err)
				assert.Positive(t, created.ID)
				assert.Positive(t, created.KindID)
				assert.Equal(t, data.extensionID, created.SchemaExtensionID)
				assert.Equal(t, data.input.Name, created.Name)
				assert.Equal(t, data.input.DisplayName, created.DisplayName)
				assert.Equal(t, data.input.Description, created.Description)
				assert.Equal(t, data.input.IsDisplayKind, created.IsDisplayKind)
				assert.Equal(t, data.input.Icon, created.Icon)
				assert.Equal(t, data.input.IconColor, created.Color)
				assert.False(t, created.CreatedAt.IsZero())
				assert.False(t, created.UpdatedAt.IsZero())
				assert.Nil(t, created.DeletedAt)
			},
			teardown: teardown,
		},
		{
			name: "error_-_duplicate_node_kind_name",
			setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
				t.Helper()
				seeded := seedNodeKind(t, ctx, pool)
				duplicateInput := input
				duplicateInput.Name = "TestNodeKind"
				return testSetupData{
					extensionID: seeded.extensionID,
					input:       duplicateInput,
					wantErr:     services.ErrDuplicateSchemaNodeKindName,
				}
			},
			assert: func(t *testing.T, data testSetupData, created services.NodeKind, err error) {
				t.Helper()
				assert.ErrorIs(t, err, data.wantErr)
				assert.Equal(t, services.NodeKind{}, created)
			},
			teardown: teardown,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var (
				store, pool = setupStore(t)
				data        = test.setup(t, ctx, pool)
			)

			t.Cleanup(func() {
				test.teardown(t, ctx, pool, data)
			})

			created, err := store.CreateGraphSchemaNodeKind(ctx, data.extensionID, data.input)
			test.assert(t, data, created, err)
		})
	}
}

func TestStore_E2ECustomNodeKinds_Integration(t *testing.T) {
	var (
		ctx             = context.Background()
		store, pool     = setupStore(t)
		seeded          = seedNodeKind(t, ctx, pool)
		customNodeKinds = []services.CustomNodeKind{
			{
				KindName:         "TestCustomNodeKindA",
				SchemaNodeKindId: &seeded.nodeKindID,
				Config: services.CustomNodeKindConfig{
					Icon: services.DisplayNodeIcon{
						Type:  services.DisplayNodeTypeFontAwesome,
						Name:  "user",
						Color: "#fff",
					},
				},
			},
			{
				KindName: "TestCustomNodeKindB",
				Config: services.CustomNodeKindConfig{
					Icon: services.DisplayNodeIcon{
						Type:  services.DisplayNodeTypeFontAwesome,
						Name:  "star",
						Color: "#000",
					},
				},
			},
		}
	)

	t.Cleanup(func() {
		for _, customNodeKind := range customNodeKinds {
			_, err := pool.Exec(ctx, `
				DELETE FROM custom_node_kinds
				WHERE kind_id = (SELECT id FROM kind WHERE name = $1)`, customNodeKind.KindName)
			require.NoError(t, err)
			_, err = pool.Exec(ctx, `DELETE FROM kind WHERE name = $1`, customNodeKind.KindName)
			require.NoError(t, err)
		}
	})

	// B already exists in kind; A does not, so the batch exercises both upsert paths.
	var preexistingKindID int32
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO kind (name) VALUES ($1) RETURNING id`, customNodeKinds[1].KindName).Scan(&preexistingKindID))

	var created []services.CustomNodeKind
	if !t.Run("creates a missing kind and reuses an existing kind", func(t *testing.T) {
		var err error

		created, err = store.CreateCustomNodeKinds(ctx, customNodeKinds)
		require.NoError(t, err)
		require.Len(t, created, len(customNodeKinds))

		for i, customNodeKind := range customNodeKinds {
			assert.Positive(t, created[i].ID)
			assert.Positive(t, created[i].KindID)
			assert.Equal(t, customNodeKind.KindName, created[i].KindName)
			assert.Equal(t, customNodeKind.SchemaNodeKindId, created[i].SchemaNodeKindId)
			assert.Equal(t, customNodeKind.Config, created[i].Config)
		}
		assert.Equal(t, preexistingKindID, created[1].KindID)

		// A should be created exactly once; B should retain its pre-existing kind ID.
		var createdKindCount int
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT count(*) FROM kind WHERE name = $1`, customNodeKinds[0].KindName).Scan(&createdKindCount))
		assert.Equal(t, 1, createdKindCount)
	}) {
		// do not attempt later tests if the first was unsuccessful
		return
	}

	t.Run("lists the created custom node kinds", func(t *testing.T) {
		readCustomNodeKinds, err := store.GetCustomNodeKinds(ctx)
		require.NoError(t, err)
		for _, createdCustomNodeKind := range created {
			assert.Contains(t, readCustomNodeKinds, createdCustomNodeKind)
		}
	})

	t.Run("gets a custom node kind by name", func(t *testing.T) {
		readCustomNodeKind, err := store.GetCustomNodeKind(ctx, customNodeKinds[0].KindName)
		require.NoError(t, err)
		assert.Equal(t, created[0], readCustomNodeKind)
	})

	t.Run("updates the config while preserving an omitted schema association", func(t *testing.T) {
		nodeKindToUpdate := created[0]
		nodeKindToUpdate.SchemaNodeKindId = nil
		nodeKindToUpdate.Config.Icon.Name = "star"

		updated, err := store.UpdateCustomNodeKind(ctx, nodeKindToUpdate)
		require.NoError(t, err)
		assert.Equal(t, created[0].ID, updated.ID)
		assert.Equal(t, created[0].KindName, updated.KindName)
		assert.Equal(t, created[0].KindID, updated.KindID)
		require.NotNil(t, updated.SchemaNodeKindId)
		assert.Equal(t, seeded.nodeKindID, *updated.SchemaNodeKindId)
		assert.Equal(t, nodeKindToUpdate.Config, updated.Config)

		var updatedSchemaIcon, updatedSchemaIconColor string
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT icon, icon_color FROM schema_node_kinds WHERE id = $1`, seeded.nodeKindID).Scan(
			&updatedSchemaIcon, &updatedSchemaIconColor,
		))
		assert.Equal(t, nodeKindToUpdate.Config.Icon.Name, updatedSchemaIcon)
		assert.Equal(t, nodeKindToUpdate.Config.Icon.Color, updatedSchemaIconColor)
	})

	t.Run("rejects a duplicate custom node kind", func(t *testing.T) {
		_, err := store.CreateCustomNodeKinds(ctx, customNodeKinds[:1])
		assert.ErrorIs(t, err, services.ErrDuplicateCustomNodeKindName)
	})

	t.Run("deletes the custom node kind and preserves the kind registry entry", func(t *testing.T) {
		err := store.DeleteCustomNodeKind(ctx, customNodeKinds[0].KindName)
		require.NoError(t, err)

		var customNodeKindCount, kindCount int
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT count(*) FROM custom_node_kinds AS cnk
			JOIN kind AS k ON k.id = cnk.kind_id
			WHERE k.name = $1`, customNodeKinds[0].KindName).Scan(&customNodeKindCount))
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT count(*) FROM kind WHERE name = $1`, customNodeKinds[0].KindName).Scan(&kindCount))
		assert.Zero(t, customNodeKindCount)
		assert.Equal(t, 1, kindCount)
	})
}

func TestStore_GetGraphSchemaNodeKinds_Integration(t *testing.T) {
	type testSetupData struct {
		filters      params.Filters
		sort         params.SortItems
		skip         int
		limit        int
		wantNodeKind services.NodeKind
		wantCount    int
	}

	type testCase struct {
		name   string
		setup  func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, data testSetupData, nodeKinds []services.NodeKind, count int, err error)
	}

	var (
		ctx   = context.Background()
		tests = []testCase{
			{
				name: "success_-_filters_sorts_and_paginates_node_kinds",
				setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
					t.Helper()
					seeded := seedNodeKind(t, ctx, pool)
					_, err := pool.Exec(ctx, `
						WITH inserted_kind AS (INSERT INTO kind (name) VALUES ('TestNodeKind_Z') RETURNING id)
						INSERT INTO schema_node_kinds (schema_extension_id, kind_id, display_name, description, is_display_kind, icon, icon_color)
						SELECT $1, id, 'Test Node Kind Z', 'a test node kind Z', true, 'user', '#fff' FROM inserted_kind`, seeded.extensionID)
					require.NoError(t, err)
					t.Cleanup(func() {
						_, err := pool.Exec(ctx, `DELETE FROM kind WHERE name = $1`, "TestNodeKind_Z")
						require.NoError(t, err)
					})
					return testSetupData{
						filters: params.Filters{
							"schema_extension_id": {
								{Operator: params.Equals, Value: fmt.Sprint(seeded.extensionID)},
							},
						},
						sort: params.SortItems{
							{Field: "name", Direction: params.Descending},
						},
						skip:         1,
						limit:        1,
						wantNodeKind: services.NodeKind{ID: seeded.nodeKindID, Name: "TestNodeKind"},
						wantCount:    2,
					}
				},
				assert: func(t *testing.T, data testSetupData, nodeKinds []services.NodeKind, count int, err error) {
					t.Helper()
					assert.NoError(t, err)
					require.Len(t, nodeKinds, 1)
					assert.Equal(t, data.wantNodeKind.ID, nodeKinds[0].ID)
					assert.Equal(t, data.wantNodeKind.Name, nodeKinds[0].Name)
					assert.Equal(t, data.wantCount, count)
				},
			},
			{
				name: "error_-_invalid_node_kind_id",
				setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
					t.Helper()
					return testSetupData{
						filters: params.Filters{
							"id": {
								{Operator: params.Equals, Value: "invalid"},
							},
						},
					}
				},
				assert: func(t *testing.T, data testSetupData, nodeKinds []services.NodeKind, count int, err error) {
					var postgresError *pgconn.PgError

					t.Helper()
					if assert.ErrorAs(t, err, &postgresError) {
						assert.Equal(t, "22P02", postgresError.Code)
					}
					assert.Nil(t, nodeKinds)
					assert.Zero(t, count)
				},
			},
			{
				name: "success_-_returns_all_node_kinds_without_filters_or_pagination",
				setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
					t.Helper()
					// Built-in extensions add node kinds, so remove them to isolate this test.
					_, err := pool.Exec(ctx, "DELETE FROM schema_extensions WHERE is_builtin = true")
					require.NoError(t, err)
					seeded := seedNodeKind(t, ctx, pool)
					return testSetupData{wantNodeKind: services.NodeKind{ID: seeded.nodeKindID, Name: "TestNodeKind"}, wantCount: 1}
				},
				assert: func(t *testing.T, data testSetupData, nodeKinds []services.NodeKind, count int, err error) {
					t.Helper()
					assert.NoError(t, err)
					require.Len(t, nodeKinds, data.wantCount)
					assert.Equal(t, data.wantCount, count)
					assert.Equal(t, data.wantNodeKind.ID, nodeKinds[0].ID)
					assert.Equal(t, data.wantNodeKind.Name, nodeKinds[0].Name)
				},
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var (
				store, pool = setupStore(t)
				data        = test.setup(t, ctx, pool)
			)

			nodeKinds, count, err := store.GetGraphSchemaNodeKinds(
				ctx, data.filters, data.sort, data.skip, data.limit,
			)
			test.assert(t, data, nodeKinds, count, err)
		})
	}
}

func TestStore_UpdateGraphSchemaNodeKind_Integration(t *testing.T) {
	type testSetupData struct {
		nodeKind     services.NodeKind
		wantNodeKind services.NodeKind
		wantErr      error
	}

	type testCase struct {
		name   string
		setup  func(t *testing.T, ctx context.Context, store *appdb.Store, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, data testSetupData, updated services.NodeKind, err error)
	}

	var (
		ctx   = context.Background()
		tests = []testCase{
			{
				name: "error_-_returns_node_kind_not_found",
				setup: func(t *testing.T, ctx context.Context, store *appdb.Store, pool *pgxpool.Pool) testSetupData {
					t.Helper()
					return testSetupData{
						nodeKind:     services.NodeKind{ID: -1},
						wantNodeKind: services.NodeKind{},
						wantErr:      services.ErrNodeKindNotFound,
					}
				},
				assert: func(t *testing.T, data testSetupData, updated services.NodeKind, err error) {
					t.Helper()
					assert.Equal(t, data.wantNodeKind, updated)
					assert.ErrorIs(t, err, data.wantErr)
				},
			},
			{
				name: "success_-_updates_node_kind_fields",
				setup: func(t *testing.T, ctx context.Context, store *appdb.Store, pool *pgxpool.Pool) testSetupData {
					t.Helper()
					seeded := seedNodeKind(t, ctx, pool)
					nodeKind, err := store.GetNodeKind(ctx, seeded.nodeKindID)
					require.NoError(t, err)
					nodeKind.DisplayName = "Updated Node Kind"
					nodeKind.Description = "updated description"
					nodeKind.IsDisplayKind = false
					nodeKind.Icon = "updated_icon"
					nodeKind.Color = "blue"
					return testSetupData{
						nodeKind:     nodeKind,
						wantNodeKind: nodeKind,
					}
				},
				assert: func(t *testing.T, data testSetupData, updated services.NodeKind, err error) {
					t.Helper()
					assert.NoError(t, err)
					assert.Equal(t, data.wantNodeKind.ID, updated.ID)
					assert.Equal(t, data.wantNodeKind.SchemaExtensionID, updated.SchemaExtensionID)
					assert.Equal(t, data.wantNodeKind.KindID, updated.KindID)
					assert.Equal(t, data.wantNodeKind.Name, updated.Name)
					assert.Equal(t, data.wantNodeKind.DisplayName, updated.DisplayName)
					assert.Equal(t, data.wantNodeKind.Description, updated.Description)
					assert.Equal(t, data.wantNodeKind.IsDisplayKind, updated.IsDisplayKind)
					assert.Equal(t, data.wantNodeKind.Icon, updated.Icon)
					assert.Equal(t, data.wantNodeKind.Color, updated.Color)
					assert.Equal(t, data.wantNodeKind.CreatedAt, updated.CreatedAt)
					assert.False(t, updated.UpdatedAt.IsZero())
					assert.Equal(t, data.wantNodeKind.DeletedAt, updated.DeletedAt)
				},
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var (
				store, pool = setupStore(t)
				data        = test.setup(t, ctx, store, pool)
			)

			updated, err := store.UpdateGraphSchemaNodeKind(ctx, data.nodeKind)
			test.assert(t, data, updated, err)
		})
	}
}

func TestStore_DeleteGraphSchemaNodeKind_Integration(t *testing.T) {
	type testSetupData struct {
		nodeKindID       int32
		storedNodeKindID int32
		wantCount        int
		wantErr          error
		customKindID     int32
	}

	type testCase struct {
		name   string
		setup  func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data testSetupData, err error)
	}

	var (
		ctx   = context.Background()
		tests = []testCase{
			{
				name: "success_-_deletes_node_kind",
				setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
					t.Helper()
					seeded := seedNodeKind(t, ctx, pool)
					return testSetupData{
						nodeKindID:       seeded.nodeKindID,
						storedNodeKindID: seeded.nodeKindID,
					}
				},
				assert: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data testSetupData, err error) {
					var rowCount int

					t.Helper()
					assert.ErrorIs(t, err, data.wantErr)
					require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM schema_node_kinds WHERE id = $1`, data.storedNodeKindID).Scan(&rowCount))
					assert.Equal(t, data.wantCount, rowCount)
				},
			},
			{
				name: "success_-_unlinks_custom_node_kind",
				setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
					t.Helper()
					seeded := seedNodeKind(t, ctx, pool)

					_, err := pool.Exec(ctx, `
						INSERT INTO custom_node_kinds (config, schema_node_kind_id, kind_id)
						VALUES ('{}'::jsonb, $1, $2)`, seeded.nodeKindID, seeded.kindID)
					require.NoError(t, err)
					t.Cleanup(func() {
						_, err := pool.Exec(ctx, `DELETE FROM custom_node_kinds WHERE kind_id = $1`, seeded.kindID)
						require.NoError(t, err)
					})

					return testSetupData{
						nodeKindID:       seeded.nodeKindID,
						storedNodeKindID: seeded.nodeKindID,
						customKindID:     seeded.kindID,
					}
				},
				assert: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data testSetupData, err error) {
					var schemaNodeKindID *int32

					t.Helper()
					require.NoError(t, err)
					require.NoError(t, pool.QueryRow(ctx, `SELECT schema_node_kind_id FROM custom_node_kinds WHERE kind_id = $1`, data.customKindID).Scan(&schemaNodeKindID))
					assert.Nil(t, schemaNodeKindID)
				},
			},
			{
				name: "error_-_node_kind_not_found",
				setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
					t.Helper()
					seeded := seedNodeKind(t, ctx, pool)
					return testSetupData{
						nodeKindID:       -1,
						storedNodeKindID: seeded.nodeKindID,
						wantCount:        1,
						wantErr:          services.ErrNodeKindNotFound,
					}
				},
				assert: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data testSetupData, err error) {
					var rowCount int

					t.Helper()
					assert.ErrorIs(t, err, data.wantErr)
					require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM schema_node_kinds WHERE id = $1`, data.storedNodeKindID).Scan(&rowCount))
					assert.Equal(t, data.wantCount, rowCount)
				},
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var (
				store, pool = setupStore(t)
				data        = test.setup(t, ctx, pool)
			)

			err := store.DeleteGraphSchemaNodeKind(ctx, data.nodeKindID)
			test.assert(t, ctx, pool, data, err)
		})
	}
}
