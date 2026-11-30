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
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/appdb"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type relationshipKindTestData struct {
	extensionID        int32
	kindID             int32
	relationshipKindID int32
	description        string
	isTraversable      bool
	createdAt          time.Time
	updatedAt          time.Time
}

func seedRelationshipKind(t *testing.T, ctx context.Context, pool *pgxpool.Pool) relationshipKindTestData {
	t.Helper()

	var extensionID int32
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO schema_extensions (name, display_name, version, is_builtin, namespace)
		VALUES ('TestRelationshipExtension', 'Test Relationship Extension', '1.0.0', false, 'TRK')
		RETURNING id`).Scan(&extensionID))

	var kindID int32
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO kind (name) VALUES ('TestRelationshipKind') RETURNING id`).Scan(&kindID))

	var relationshipKindID int32
	const (
		description   = "a test relationship kind"
		isTraversable = true
	)

	var createdAt, updatedAt time.Time
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO schema_relationship_kinds (schema_extension_id, kind_id, description, is_traversable)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at`, extensionID, kindID, description, isTraversable).
		Scan(&relationshipKindID, &createdAt, &updatedAt))

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM schema_extensions WHERE name = 'TestRelationshipExtension'`)
		_, _ = pool.Exec(ctx, `DELETE FROM kind WHERE name = 'TestRelationshipKind'`)
	})

	return relationshipKindTestData{
		extensionID:        extensionID,
		kindID:             kindID,
		relationshipKindID: relationshipKindID,
		description:        description,
		isTraversable:      isTraversable,
		createdAt:          createdAt,
		updatedAt:          updatedAt,
	}
}

func TestStore_GetRelationshipKind_Integration(t *testing.T) {
	t.Run("returns all relationship kind fields", func(t *testing.T) {
		var (
			store, pool = setupStore(t)
			ctx         = context.Background()
			data        = seedRelationshipKind(t, ctx, pool)
		)

		relationshipKind, err := store.GetRelationshipKind(ctx, data.relationshipKindID)

		require.NoError(t, err)
		assert.Equal(t, data.relationshipKindID, relationshipKind.ID)
		assert.Equal(t, int(data.extensionID), int(relationshipKind.Extension.ID))
		assert.Equal(t, data.kindID, relationshipKind.KindID)
		assert.Equal(t, "TestRelationshipKind", relationshipKind.Name)
		assert.Equal(t, data.description, relationshipKind.Description)
		assert.Equal(t, data.isTraversable, relationshipKind.IsTraversable)
		assert.Equal(t, data.createdAt, relationshipKind.CreatedAt)
		assert.Equal(t, data.updatedAt, relationshipKind.UpdatedAt)
	})

	t.Run("returns relationship kind not found for an unknown ID", func(t *testing.T) {
		var (
			store, _ = setupStore(t)
			ctx      = context.Background()
		)

		relationshipKind, err := store.GetRelationshipKind(ctx, int32(9999))

		assert.Equal(t, services.RelationshipKind{}, relationshipKind)
		assert.ErrorIs(t, err, services.ErrRelationshipKindNotFound)
	})
}

// TestStore_CreateGraphSchemaRelationshipKind_Integration verifies create results against persisted relationship kinds.
func TestStore_CreateGraphSchemaRelationshipKind_Integration(t *testing.T) {
	type testSetupData struct {
		extensionID    int32
		existingKindID int32
	}

	type testCase struct {
		name   string
		setup  func(t *testing.T, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, store *appdb.Store, data testSetupData, created services.RelationshipKind, err error)
	}

	var (
		ctx   = context.Background()
		input = services.RelationshipKindInput{
			Name:          "CreateIntegrationRelationshipKind",
			Description:   "a traversable relationship kind",
			IsTraversable: true,
		}
	)

	assertCreated := func(t *testing.T, store *appdb.Store, data testSetupData, created services.RelationshipKind, err error) {
		t.Helper()
		require.NoError(t, err)
		assert.Positive(t, created.ID)
		assert.Positive(t, created.KindID)
		assert.False(t, created.CreatedAt.IsZero())
		assert.False(t, created.UpdatedAt.IsZero())

		expectedKindID := created.KindID
		if data.existingKindID != 0 {
			expectedKindID = data.existingKindID
		}

		expected := services.RelationshipKind{
			ID:                created.ID,
			KindID:            expectedKindID,
			Name:              "CreateIntegrationRelationshipKind",
			Description:       "a traversable relationship kind",
			IsTraversable:     true,
			CreatedAt:         created.CreatedAt,
			UpdatedAt:         created.UpdatedAt,
			SchemaExtensionID: data.extensionID,
		}
		assert.Equal(t, expected, created)

		persisted, err := store.GetGraphSchemaRelationshipKindsByExtensionId(ctx, data.extensionID)
		require.NoError(t, err)
		assert.Equal(t, []services.RelationshipKind{expected}, persisted)
	}

	tests := []testCase{
		{
			name: "success_-_creates_relationship_kind_and_dawgs_kind",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				t.Helper()
				return testSetupData{extensionID: seedExtension(t, ctx, pool)}
			},
			assert: assertCreated,
		},
		{
			name: "success_-_reuses_existing_dawgs_kind",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				t.Helper()
				extensionID := seedExtension(t, ctx, pool)
				var kindID int32
				err := pool.QueryRow(ctx, "INSERT INTO kind (name) VALUES ($1) RETURNING id", input.Name).Scan(&kindID)
				require.NoError(t, err)
				return testSetupData{extensionID: extensionID, existingKindID: kindID}
			},
			assert: assertCreated,
		},
		{
			name: "error_-_returns_extension_not_found",
			setup: func(*testing.T, *pgxpool.Pool) testSetupData {
				return testSetupData{extensionID: 999999}
			},
			assert: func(t *testing.T, _ *appdb.Store, _ testSetupData, created services.RelationshipKind, err error) {
				assert.ErrorIs(t, err, services.ErrExtensionNotFound)
				assert.Equal(t, services.RelationshipKind{}, created)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, pool)
			t.Cleanup(func() {
				_, err := pool.Exec(ctx, "DELETE FROM kind WHERE name = $1", input.Name)
				require.NoError(t, err)
			})

			created, err := store.CreateGraphSchemaRelationshipKind(ctx, data.extensionID, input)
			test.assert(t, store, data, created, err)
		})
	}
}

// TestStore_GetGraphSchemaRelationshipKinds_Integration verifies list filtering and extension wrappers.
func TestStore_GetGraphSchemaRelationshipKinds_Integration(t *testing.T) {
	type testSetupData struct {
		extensionID    int32
		traversable    services.RelationshipKind
		nonTraversable services.RelationshipKind
	}
	type testCase struct {
		name   string
		setup  func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, ctx context.Context, store *appdb.Store, data testSetupData)
	}

	var (
		ctx          = context.Background()
		setupFixture = func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
			t.Helper()
			seeded := seedRelationshipKind(t, ctx, pool)

			var nonTraversableKindID int32
			require.NoError(t, pool.QueryRow(ctx, `
				INSERT INTO kind (name) VALUES ('TestNonTraversableRelationshipKind') RETURNING id`).Scan(&nonTraversableKindID))
			t.Cleanup(func() {
				_, err := pool.Exec(ctx, `DELETE FROM kind WHERE id = $1`, nonTraversableKindID)
				require.NoError(t, err)
			})

			var (
				nonTraversableID      int32
				nonTraversableCreated time.Time
				nonTraversableUpdated time.Time
			)
			const nonTraversableDescription = "a nontraversable test relationship kind"
			require.NoError(t, pool.QueryRow(ctx, `
				INSERT INTO schema_relationship_kinds (schema_extension_id, kind_id, description, is_traversable)
				VALUES ($1, $2, $3, false) RETURNING id, created_at, updated_at`,
				seeded.extensionID, nonTraversableKindID, nonTraversableDescription).
				Scan(&nonTraversableID, &nonTraversableCreated, &nonTraversableUpdated))
			t.Cleanup(func() {
				_, err := pool.Exec(ctx, `DELETE FROM schema_relationship_kinds WHERE id = $1`, nonTraversableID)
				require.NoError(t, err)
			})

			return testSetupData{
				extensionID: seeded.extensionID,
				traversable: services.RelationshipKind{
					ID: seeded.relationshipKindID, KindID: seeded.kindID, Name: "TestRelationshipKind",
					Description: seeded.description, IsTraversable: true, CreatedAt: seeded.createdAt,
					UpdatedAt: seeded.updatedAt, SchemaExtensionID: seeded.extensionID,
				},
				nonTraversable: services.RelationshipKind{
					ID: nonTraversableID, KindID: nonTraversableKindID, Name: "TestNonTraversableRelationshipKind",
					Description: nonTraversableDescription, IsTraversable: false, CreatedAt: nonTraversableCreated,
					UpdatedAt: nonTraversableUpdated, SchemaExtensionID: seeded.extensionID,
				},
			}
		}
		fixtureFilter = func(extensionID int32) params.Filters {
			return params.Filters{"schema_extension_id": {{
				Operator: params.Equals, Value: strconv.FormatInt(int64(extensionID), 10), SetOperator: params.FilterAnd,
			}}}
		}
		tests = []testCase{
			{
				name:  "success_-_filters_and_paginates_by_extension",
				setup: setupFixture,
				assert: func(t *testing.T, ctx context.Context, store *appdb.Store, data testSetupData) {
					kinds, total, err := store.GetGraphSchemaRelationshipKinds(ctx, fixtureFilter(data.extensionID),
						params.SortItems{{Field: "id", Direction: params.Ascending}}, 1, 1)
					require.NoError(t, err)
					assert.Equal(t, []services.RelationshipKind{data.nonTraversable}, kinds)
					assert.Equal(t, 2, total)
				},
			},
			{
				name:  "success_-_empty_page_keeps_filtered_total",
				setup: setupFixture,
				assert: func(t *testing.T, ctx context.Context, store *appdb.Store, data testSetupData) {
					kinds, total, err := store.GetGraphSchemaRelationshipKinds(ctx, fixtureFilter(data.extensionID),
						params.SortItems{{Field: "id", Direction: params.Ascending}}, 2, 1)
					require.NoError(t, err)
					assert.Equal(t, []services.RelationshipKind{}, kinds)
					assert.Equal(t, 2, total)
				},
			},
			{
				name:  "success_-_lists_relationship_kinds_by_extension",
				setup: setupFixture,
				assert: func(t *testing.T, ctx context.Context, store *appdb.Store, data testSetupData) {
					kinds, err := store.GetGraphSchemaRelationshipKindsByExtensionId(ctx, data.extensionID)
					require.NoError(t, err)
					assert.ElementsMatch(t, []services.RelationshipKind{data.traversable, data.nonTraversable}, kinds)
				},
			},
			{
				name:  "success_-_lists_only_traversable_relationship_kinds",
				setup: setupFixture,
				assert: func(t *testing.T, ctx context.Context, store *appdb.Store, data testSetupData) {
					kinds, err := store.GetTraversableRelationshipKindsByExtensionID(ctx, data.extensionID)
					require.NoError(t, err)
					assert.ElementsMatch(t, []services.RelationshipKind{data.traversable}, kinds)
				},
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, ctx, pool)
			test.assert(t, ctx, store, data)
		})
	}
}

// TestStore_UpdateGraphSchemaRelationshipKind_Integration verifies updates against persisted rows.
func TestStore_UpdateGraphSchemaRelationshipKind_Integration(t *testing.T) {
	type testSetupData struct {
		sourceExtensionID int32
		targetExtensionID int32
		oldUpdatedAt      time.Time
		input             services.RelationshipKind
		expected          services.RelationshipKind
	}
	type testCase struct {
		name   string
		setup  func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, ctx context.Context, store *appdb.Store, data testSetupData, updated services.RelationshipKind, err error)
	}

	var (
		ctx                = context.Background()
		oldUpdatedAt       = time.Date(2020, time.January, 2, 3, 4, 5, 0, time.UTC)
		updatedDescription = "updated relationship kind description"
		successSetup       = func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
			t.Helper()
			seeded := seedRelationshipKind(t, ctx, pool)
			targetExtensionID := seedExtension(t, ctx, pool)
			_, err := pool.Exec(ctx, `UPDATE schema_relationship_kinds SET updated_at = $1 WHERE id = $2`, oldUpdatedAt, seeded.relationshipKindID)
			require.NoError(t, err)

			return testSetupData{
				sourceExtensionID: seeded.extensionID,
				targetExtensionID: targetExtensionID,
				oldUpdatedAt:      oldUpdatedAt,
				input: services.RelationshipKind{
					ID: seeded.relationshipKindID, SchemaExtensionID: targetExtensionID,
					KindID: -1, Name: "IgnoredRelationshipKind",
					Description: updatedDescription, IsTraversable: false,
				},
				expected: services.RelationshipKind{
					ID: seeded.relationshipKindID, SchemaExtensionID: targetExtensionID,
					KindID: seeded.kindID, Name: "TestRelationshipKind",
					Description: updatedDescription, IsTraversable: false,
					CreatedAt: seeded.createdAt, UpdatedAt: oldUpdatedAt,
				},
			}
		}
		tests = []testCase{
			{
				name:  "success_-_updates_mutable_fields_and_owner",
				setup: successSetup,
				assert: func(t *testing.T, ctx context.Context, store *appdb.Store, data testSetupData, updated services.RelationshipKind, err error) {
					require.NoError(t, err)
					assert.True(t, updated.UpdatedAt.After(data.oldUpdatedAt))
					expected := data.expected
					expected.UpdatedAt = updated.UpdatedAt
					assert.Equal(t, expected, updated)

					persisted, err := store.GetGraphSchemaRelationshipKindsByExtensionId(ctx, data.targetExtensionID)
					require.NoError(t, err)
					assert.Equal(t, []services.RelationshipKind{expected}, persisted)
					persisted, err = store.GetGraphSchemaRelationshipKindsByExtensionId(ctx, data.sourceExtensionID)
					require.NoError(t, err)
					assert.Equal(t, []services.RelationshipKind{}, persisted)
				},
			},
			{
				name: "error_-_returns_relationship_kind_not_found",
				setup: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
					return testSetupData{input: services.RelationshipKind{ID: 999999}}
				},
				assert: func(t *testing.T, _ context.Context, _ *appdb.Store, _ testSetupData, updated services.RelationshipKind, err error) {
					assert.ErrorIs(t, err, services.ErrRelationshipKindNotFound)
					assert.Equal(t, services.RelationshipKind{}, updated)
				},
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, ctx, pool)
			updated, err := store.UpdateGraphSchemaRelationshipKind(ctx, data.input)
			test.assert(t, ctx, store, data, updated, err)
		})
	}
}

// TestStore_DeleteGraphSchemaRelationshipKind_Integration verifies deletion and its cascades.
func TestStore_DeleteGraphSchemaRelationshipKind_Integration(t *testing.T) {
	type testSetupData struct {
		relationshipKindID int32
		kindInfoID         int32
		kindID             int32
		kindName           string
		wantErr            error
	}
	type testCase struct {
		name   string
		setup  func(t *testing.T, ctx context.Context, store *appdb.Store, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data testSetupData, err error)
	}

	var (
		ctx           = context.Background()
		kindInfoInput = services.KindInfoInput{
			InfoKey:  "overview",
			Title:    "Overview",
			Position: 0,
			Content:  json.RawMessage(`{"markdown":{"content":"Relationship overview"}}`),
		}
		tests = []testCase{
			{
				name: "success_-_deletes_relationship_and_kind_info_only",
				setup: func(t *testing.T, ctx context.Context, store *appdb.Store, pool *pgxpool.Pool) testSetupData {
					t.Helper()
					seeded := seedRelationshipKind(t, ctx, pool)
					kindInfo, err := store.CreateKindInfo(ctx, seeded.kindID, nil, &seeded.relationshipKindID, kindInfoInput)
					require.NoError(t, err)
					require.Positive(t, kindInfo.ID)
					return testSetupData{
						relationshipKindID: seeded.relationshipKindID,
						kindInfoID:         kindInfo.ID,
						kindID:             seeded.kindID,
						kindName:           "TestRelationshipKind",
					}
				},
				assert: func(t *testing.T, ctx context.Context, pool *pgxpool.Pool, data testSetupData, err error) {
					require.NoError(t, err)

					var relationshipExists, kindInfoExists, kindExists bool
					require.NoError(t, pool.QueryRow(ctx, `
						SELECT EXISTS (SELECT 1 FROM schema_relationship_kinds WHERE id = $1),
						       EXISTS (SELECT 1 FROM schema_kind_info WHERE id = $2),
						       EXISTS (SELECT 1 FROM kind WHERE id = $3 AND name = $4)`,
						data.relationshipKindID, data.kindInfoID, data.kindID, data.kindName).
						Scan(&relationshipExists, &kindInfoExists, &kindExists))
					assert.False(t, relationshipExists)
					assert.False(t, kindInfoExists)
					assert.True(t, kindExists)
				},
			},
			{
				name: "error_-_relationship_kind_not_found",
				setup: func(t *testing.T, ctx context.Context, store *appdb.Store, pool *pgxpool.Pool) testSetupData {
					return testSetupData{relationshipKindID: 999999, wantErr: services.ErrRelationshipKindNotFound}
				},
				assert: func(t *testing.T, _ context.Context, _ *pgxpool.Pool, data testSetupData, err error) {
					assert.ErrorIs(t, err, data.wantErr)
				},
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, ctx, store, pool)
			err := store.DeleteGraphSchemaRelationshipKind(ctx, data.relationshipKindID)
			test.assert(t, ctx, pool, data, err)
		})
	}
}
