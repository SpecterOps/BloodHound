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
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStore_ListEnvironments_Integration verifies filtering with real environment rows.
func TestStore_ListEnvironments_Integration(t *testing.T) {
	type testSetupData struct {
		filters          params.Filters
		skip, limit      int
		fixtureIDs       []int32
		wantEnvironments []services.Environment
		wantTotal        int
	}
	type testCase struct {
		name              string
		setup             func(t *testing.T, pool *pgxpool.Pool) testSetupData
		assert            func(t *testing.T, data testSetupData, environments []services.Environment, total int)
		wantPostgresError bool
	}

	ctx := context.Background()
	baselineCount := func(t *testing.T, pool *pgxpool.Pool, onlyBuiltin bool) int {
		t.Helper()
		var count int
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM schema_environments AS environment
			JOIN schema_extensions AS extension ON environment.schema_extension_id = extension.id
			WHERE NOT $1 OR extension.is_builtin`, onlyBuiltin).Scan(&count))
		return count
	}
	assertUnpaged := func(t *testing.T, data testSetupData, environments []services.Environment, total int) {
		t.Helper()
		assert.Equal(t, data.wantTotal, total)
		fixtures := slices.DeleteFunc(environments, func(row services.Environment) bool {
			return !slices.Contains(data.fixtureIDs, row.ID)
		})
		assert.ElementsMatch(t, data.wantEnvironments, fixtures)
	}
	assertEmptyPage := func(t *testing.T, data testSetupData, environments []services.Environment, total int) {
		t.Helper()
		assert.Equal(t, []services.Environment{}, environments)
		assert.Equal(t, data.wantTotal, total)
	}

	tests := []testCase{
		{
			name: "success_-_returns_all_environments",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				t.Helper()
				baseline := baselineCount(t, pool, false)
				builtin := seedEnvironment(t, pool, "BuiltinExt", "IntgBuiltinEnv", true)
				custom := seedEnvironment(t, pool, "CustomExt", "IntgCustomEnv", false)
				const kindDisplayName = "Custom Environment"
				_, err := pool.Exec(ctx, `
					INSERT INTO schema_node_kinds (schema_extension_id, kind_id, display_name, description, icon, icon_color)
					VALUES ($1, $2, $3, 'integration fixture', 'user', '#fff')`,
					custom.SchemaExtensionID, custom.EnvironmentKindID, kindDisplayName)
				require.NoError(t, err)
				custom.EnvironmentKindDisplayName = kindDisplayName
				return testSetupData{
					fixtureIDs:       []int32{builtin.ID, custom.ID},
					wantEnvironments: []services.Environment{builtin, custom},
					wantTotal:        baseline + 2,
				}
			},
			assert: assertUnpaged,
		},
		{
			name: "success_-_returns_only_builtin_environments",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				t.Helper()
				baseline := baselineCount(t, pool, true)
				builtin := seedEnvironment(t, pool, "BuiltinExt", "IntgBuiltinEnv", true)
				custom := seedEnvironment(t, pool, "CustomExt", "IntgCustomEnv", false)
				return testSetupData{
					filters:          params.Filters{"is_builtin": {{Operator: params.Equals, Value: "true"}}},
					fixtureIDs:       []int32{builtin.ID, custom.ID},
					wantEnvironments: []services.Environment{builtin},
					wantTotal:        baseline + 1,
				}
			},
			assert: assertUnpaged,
		},
		{
			name: "success_-_skip_past_matching_environment",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				t.Helper()
				environment := seedEnvironment(t, pool, "CustomExt", "IntgCustomEnv", false)
				return testSetupData{
					filters: params.Filters{"schema_extension_id": {{Operator: params.Equals, Value: fmt.Sprintf("%d", environment.SchemaExtensionID)}}},
					skip:    1, limit: 1, wantTotal: 1,
				}
			},
			assert: assertEmptyPage,
		},
		{
			name: "success_-_no_matching_environment",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				t.Helper()
				return testSetupData{
					filters:   params.Filters{"schema_extension_id": {{Operator: params.Equals, Value: "-1"}}},
					limit:     1,
					wantTotal: 0,
				}
			},
			assert: assertEmptyPage,
		},
		{
			name: "error_-_invalid_id_filter",
			setup: func(t *testing.T, _ *pgxpool.Pool) testSetupData {
				return testSetupData{filters: params.Filters{"id": {{Operator: params.Equals, Value: "not-an-integer"}}}}
			},
			wantPostgresError: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, pool)
			environments, total, err := store.ListEnvironments(ctx, data.filters, nil, data.skip, data.limit)
			if test.wantPostgresError {
				var postgresError *pgconn.PgError
				require.ErrorAs(t, err, &postgresError)
				assert.Nil(t, environments)
				assert.Zero(t, total)
				return
			}
			require.NoError(t, err)
			test.assert(t, data, environments, total)
		})
	}
}

// TestStore_CreateEnvironment_Integration verifies persisted environment creation and constraint mapping.
func TestStore_CreateEnvironment_Integration(t *testing.T) {
	type testSetupData struct {
		extensionID, environmentKindID, sourceKindID int32
		environmentKindName, sourceKindName          string
		wantErr                                      error
		wantRows                                     int
		existingSourceKindID                         int32
	}
	type testCase struct {
		name   string
		setup  func(t *testing.T, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, pool *pgxpool.Pool, data testSetupData, created services.Environment, err error)
	}
	ctx := context.Background()
	seedKind := func(t *testing.T, pool *pgxpool.Pool, name string) int32 {
		t.Helper()
		var kindID int32
		require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ($1) RETURNING id`, name).Scan(&kindID))
		t.Cleanup(func() {
			_, err := pool.Exec(ctx, `DELETE FROM kind WHERE id = $1`, kindID)
			require.NoError(t, err)
		})
		return kindID
	}
	seedReferences := func(t *testing.T, pool *pgxpool.Pool) testSetupData {
		return testSetupData{
			extensionID:         seedExtension(t, ctx, pool),
			environmentKindID:   seedKind(t, pool, "EnvironmentCreateKind"),
			sourceKindID:        seedKind(t, pool, "EnvironmentCreateSource"),
			environmentKindName: "EnvironmentCreateKind",
			sourceKindName:      "EnvironmentCreateSource",
		}
	}
	assertRejected := func(t *testing.T, pool *pgxpool.Pool, data testSetupData, created services.Environment, err error) {
		t.Helper()
		assert.ErrorIs(t, err, data.wantErr)
		assert.Equal(t, services.Environment{}, created)
		var (
			count        int
			sourceKindID int32
		)
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT COUNT(*), COALESCE(MIN(source_kind_id), 0) FROM schema_environments
			WHERE environment_kind_id = $1`, data.environmentKindID).Scan(&count, &sourceKindID))
		assert.Equal(t, data.wantRows, count)
		assert.Equal(t, data.existingSourceKindID, sourceKindID)
	}
	tests := []testCase{
		{
			name:  "success_-_creates_and_persists_environment",
			setup: seedReferences,
			assert: func(t *testing.T, pool *pgxpool.Pool, data testSetupData, created services.Environment, err error) {
				require.NoError(t, err)
				want := services.Environment{
					SchemaExtensionID: data.extensionID, SchemaExtensionDisplayName: "Test Extension",
					EnvironmentKindID: data.environmentKindID, EnvironmentKindName: "EnvironmentCreateKind",
					EnvironmentKindDisplayName: "", SourceKindID: data.sourceKindID,
				}
				persisted := want
				require.NoError(t, pool.QueryRow(ctx, `
					SELECT id, schema_extension_id, environment_kind_id, source_kind_id, created_at, updated_at, deleted_at
					FROM schema_environments WHERE environment_kind_id = $1`, data.environmentKindID).Scan(
					&persisted.ID, &persisted.SchemaExtensionID, &persisted.EnvironmentKindID,
					&persisted.SourceKindID, &persisted.CreatedAt, &persisted.UpdatedAt, &persisted.DeletedAt))
				want.ID, want.CreatedAt, want.UpdatedAt = persisted.ID, persisted.CreatedAt, persisted.UpdatedAt
				assert.NotZero(t, want.ID)
				assert.NotZero(t, want.CreatedAt)
				assert.NotZero(t, want.UpdatedAt)
				assert.Equal(t, want, created)
				assert.Equal(t, want, persisted)
			},
		},
		{
			name: "error_-_rejects_duplicate_environment_kind_with_different_source",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				data := seedReferences(t, pool)
				data.existingSourceKindID = data.sourceKindID
				data.sourceKindName = "EnvironmentCreateOtherSource"
				_, err := pool.Exec(ctx, `
					INSERT INTO schema_environments (schema_extension_id, environment_kind_id, source_kind_id)
					VALUES ($1, $2, $3)`, data.extensionID, data.environmentKindID, data.existingSourceKindID)
				require.NoError(t, err)
				data.wantErr = services.ErrDuplicateSchemaEnvironment
				data.wantRows = 1
				return data
			},
			assert: assertRejected,
		},
		{
			name: "error_-_rejects_missing_extension",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				data := seedReferences(t, pool)
				data.extensionID = -1
				data.wantErr = services.ErrExtensionNotFound
				return data
			},
			assert: assertRejected,
		},
		{
			name: "success_-_registers_missing_kinds",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				return testSetupData{
					extensionID:         seedExtension(t, ctx, pool),
					environmentKindName: "EnvironmentCreateNewKind",
					sourceKindName:      "EnvironmentCreateNewSource",
				}
			},
			assert: func(t *testing.T, pool *pgxpool.Pool, data testSetupData, created services.Environment, err error) {
				require.NoError(t, err)
				var environmentKindID, sourceKindID int32
				require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT id FROM kind WHERE name = $1), (SELECT id FROM kind WHERE name = $2)`,
					data.environmentKindName, data.sourceKindName).Scan(&environmentKindID, &sourceKindID))
				assert.Equal(t, environmentKindID, created.EnvironmentKindID)
				assert.Equal(t, data.environmentKindName, created.EnvironmentKindName)
				assert.Equal(t, sourceKindID, created.SourceKindID)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, pool)
			t.Cleanup(func() {
				_, err := pool.Exec(ctx, `DELETE FROM schema_environments WHERE environment_kind_id = (SELECT id FROM kind WHERE name = $1)`, data.environmentKindName)
				require.NoError(t, err)
			})
			created, err := store.CreateEnvironment(ctx, data.extensionID, data.environmentKindName, data.sourceKindName)
			test.assert(t, pool, data, created, err)
		})
	}
}

// TestStore_UpdateEnvironment_Integration verifies updated and rejected environment writes.
func TestStore_UpdateEnvironment_Integration(t *testing.T) {
	type testSetupData struct {
		environment    services.Environment
		sourceKindName string
		wantErr        error
	}
	type testCase struct {
		name   string
		setup  func(t *testing.T, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, pool *pgxpool.Pool, data testSetupData, updated services.Environment, err error)
	}
	ctx := context.Background()
	readEnvironment := func(t *testing.T, pool *pgxpool.Pool, want services.Environment) services.Environment {
		t.Helper()
		persisted := want
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT id, schema_extension_id, environment_kind_id, source_kind_id, created_at, updated_at, deleted_at
			FROM schema_environments WHERE id = $1`, want.ID).Scan(
			&persisted.ID, &persisted.SchemaExtensionID, &persisted.EnvironmentKindID,
			&persisted.SourceKindID, &persisted.CreatedAt, &persisted.UpdatedAt, &persisted.DeletedAt))
		return persisted
	}
	tests := []testCase{
		{
			name: "success_-_updates_source_kind_and_refreshes_projection",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				environment := seedEnvironment(t, pool, "UpdateExt", "IntgUpdateEnv", false)
				require.NoError(t, pool.QueryRow(ctx, `
					UPDATE schema_environments SET updated_at = TIMESTAMPTZ '2000-01-01 00:00:00+00' WHERE id = $1
					RETURNING updated_at`, environment.ID).Scan(&environment.UpdatedAt))
				require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ('IntgUpdateSource') RETURNING id`).Scan(&environment.SourceKindID))
				return testSetupData{environment: environment, sourceKindName: "IntgUpdateSource"}
			},
			assert: func(t *testing.T, pool *pgxpool.Pool, data testSetupData, updated services.Environment, err error) {
				require.NoError(t, err)
				want := data.environment
				persisted := readEnvironment(t, pool, want)
				want.UpdatedAt = persisted.UpdatedAt
				assert.True(t, persisted.UpdatedAt.After(data.environment.UpdatedAt))
				assert.Equal(t, want, updated)
				assert.Equal(t, want, persisted)
			},
		},
		{
			name: "error_-_missing_environment_returns_sentinel",
			setup: func(_ *testing.T, _ *pgxpool.Pool) testSetupData {
				return testSetupData{environment: services.Environment{ID: -1}, sourceKindName: "IntgMissingEnvironmentSource", wantErr: services.ErrEnvironmentNotFound}
			},
			assert: func(t *testing.T, _ *pgxpool.Pool, data testSetupData, updated services.Environment, err error) {
				assert.ErrorIs(t, err, data.wantErr)
				assert.Equal(t, services.Environment{}, updated)
			},
		},
		{
			name: "success_-_registers_new_source_kind",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				environment := seedEnvironment(t, pool, "UpdateNewSourceExt", "IntgUpdateNewSourceEnv", false)
				return testSetupData{environment: environment, sourceKindName: "IntgUpdateNewSource"}
			},
			assert: func(t *testing.T, pool *pgxpool.Pool, data testSetupData, updated services.Environment, err error) {
				require.NoError(t, err)
				var sourceKindID int32
				require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM kind WHERE name = $1`, data.sourceKindName).Scan(&sourceKindID))
				assert.Equal(t, sourceKindID, updated.SourceKindID)
				assert.Equal(t, sourceKindID, readEnvironment(t, pool, data.environment).SourceKindID)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, pool)
			updated, err := store.UpdateEnvironment(ctx, data.environment.ID, data.sourceKindName)
			test.assert(t, pool, data, updated, err)
		})
	}
}

// TestStore_DeleteEnvironment_Integration verifies an environment is deleted.
func TestStore_DeleteEnvironment_Integration(t *testing.T) {
	type testSetupData struct {
		environmentID int32
		wantErr       error
	}
	type testCase struct {
		name   string
		setup  func(t *testing.T, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, pool *pgxpool.Pool, data testSetupData, err error)
	}
	ctx := context.Background()
	tests := []testCase{
		{
			name: "success_-_deletes_environment",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				environment := seedEnvironment(t, pool, "DeleteEnvironmentExt", "IntgDeleteEnv", false)
				return testSetupData{environmentID: environment.ID}
			},
			assert: func(t *testing.T, pool *pgxpool.Pool, data testSetupData, err error) {
				require.NoError(t, err)
				var environmentExists bool
				require.NoError(t,
					pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_environments WHERE id = $1)`, data.environmentID).Scan(&environmentExists))
				assert.False(t, environmentExists)
			},
		},
		{
			name: "error_-_environment_not_found",
			setup: func(t *testing.T, _ *pgxpool.Pool) testSetupData {
				return testSetupData{environmentID: -1, wantErr: services.ErrEnvironmentNotFound}
			},
			assert: func(t *testing.T, _ *pgxpool.Pool, data testSetupData, err error) {
				assert.ErrorIs(t, err, data.wantErr)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, pool)
			err := store.DeleteEnvironment(ctx, data.environmentID)
			test.assert(t, pool, data, err)
		})
	}
}

// TestStore_CreatePrincipalKind_Integration verifies environment principal kind persistence and constraint mapping.
func TestStore_CreatePrincipalKind_Integration(t *testing.T) {
	type testSetupData struct {
		environmentID, principalKindID int32
		principalKindName              string
		wantErr                        error
		wantRows                       int
	}
	type testCase struct {
		name   string
		setup  func(t *testing.T, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, pool *pgxpool.Pool, data testSetupData, created services.EnvironmentPrincipalKind, err error)
	}
	ctx := context.Background()
	seedPrincipalKind := func(t *testing.T, pool *pgxpool.Pool, name string) int32 {
		t.Helper()
		var principalKindID int32
		require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ($1) RETURNING id`, name).Scan(&principalKindID))
		return principalKindID
	}
	assertRejected := func(t *testing.T, pool *pgxpool.Pool, data testSetupData, created services.EnvironmentPrincipalKind, err error) {
		t.Helper()
		assert.ErrorIs(t, err, data.wantErr)
		assert.Equal(t, services.EnvironmentPrincipalKind{}, created)
		var rows int
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM schema_environments_principal_kinds
			WHERE environment_id = $1 AND principal_kind = $2`, data.environmentID, data.principalKindID).Scan(&rows))
		assert.Equal(t, data.wantRows, rows)
	}
	tests := []testCase{
		{
			name: "success_-_creates_and_persists_principal_kind",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				environment := seedEnvironment(t, pool, "PrincipalCreateExt", "IntgPrincipalCreateEnv", false)
				return testSetupData{environmentID: environment.ID, principalKindID: seedPrincipalKind(t, pool, "IntgPrincipalCreateKind"), principalKindName: "IntgPrincipalCreateKind"}
			},
			assert: func(t *testing.T, pool *pgxpool.Pool, data testSetupData, created services.EnvironmentPrincipalKind, err error) {
				require.NoError(t, err)
				want := services.EnvironmentPrincipalKind{EnvironmentID: data.environmentID, PrincipalKindID: data.principalKindID, PrincipalKindName: data.principalKindName}
				require.NoError(t, pool.QueryRow(ctx, `
					SELECT created_at
					FROM schema_environments_principal_kinds
					WHERE environment_id = $1 AND principal_kind = $2`, data.environmentID, data.principalKindID).Scan(&want.CreatedAt))
				assert.NotZero(t, want.CreatedAt)
				assert.Equal(t, want, created)
			},
		},
		{
			name: "error_-_duplicate_principal_kind",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				environment := seedEnvironment(t, pool, "PrincipalDuplicateExt", "IntgPrincipalDuplicateEnv", false)
				principalKindID := seedPrincipalKind(t, pool, "IntgPrincipalDuplicateKind")
				_, err := pool.Exec(ctx, `INSERT INTO schema_environments_principal_kinds (environment_id, principal_kind) VALUES ($1, $2)`, environment.ID, principalKindID)
				require.NoError(t, err)
				return testSetupData{environmentID: environment.ID, principalKindID: principalKindID, principalKindName: "IntgPrincipalDuplicateKind", wantErr: services.ErrDuplicatePrincipalKind, wantRows: 1}
			},
			assert: assertRejected,
		},
		{
			name: "error_-_environment_not_found",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				return testSetupData{environmentID: -1, principalKindID: seedPrincipalKind(t, pool, "IntgMissingEnvironmentKind"), principalKindName: "IntgMissingEnvironmentKind", wantErr: services.ErrEnvironmentNotFound}
			},
			assert: assertRejected,
		},
		{
			name: "error_-_principal_kind_not_found",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				environment := seedEnvironment(t, pool, "MissingPrincipalExt", "IntgMissingPrincipalEnv", false)
				return testSetupData{environmentID: environment.ID, principalKindID: -1, principalKindName: "IntgMissingPrincipalKind", wantErr: services.ErrPrincipalKindNotFound}
			},
			assert: assertRejected,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, pool)
			created, err := store.CreatePrincipalKind(ctx, data.environmentID, data.principalKindName)
			test.assert(t, pool, data, created, err)
		})
	}
}

// TestStore_GetPrincipalKindsByEnvironmentID_Integration verifies environment-scoped principal-kind reads.
func TestStore_GetPrincipalKindsByEnvironmentID_Integration(t *testing.T) {
	type testSetupData struct {
		environmentID int32
		want          []services.EnvironmentPrincipalKind
		lookupContext context.Context
	}
	type testCase struct {
		name   string
		setup  func(t *testing.T, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, data testSetupData, principalKinds []services.EnvironmentPrincipalKind, err error)
	}
	ctx := context.Background()
	insertEnvironmentPrincipalKind := func(t *testing.T, pool *pgxpool.Pool, environmentID, principalKindID int32, principalKindName string, createdAt time.Time) services.EnvironmentPrincipalKind {
		t.Helper()
		environmentPrincipalKind := services.EnvironmentPrincipalKind{PrincipalKindName: principalKindName}
		require.NoError(t, pool.QueryRow(ctx, `
			INSERT INTO schema_environments_principal_kinds (environment_id, principal_kind, created_at)
			VALUES ($1, $2, $3) RETURNING environment_id, principal_kind, created_at`, environmentID, principalKindID, createdAt).
			Scan(
				&environmentPrincipalKind.EnvironmentID,
				&environmentPrincipalKind.PrincipalKindID,
				&environmentPrincipalKind.CreatedAt,
			))
		return environmentPrincipalKind
	}
	tests := []testCase{
		{
			name: "success_-_returns_environment_principal_kinds",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				target := seedEnvironment(t, pool, "PrincipalLookupTargetExt", "IntgPrincipalLookupTarget", false)
				baseTime := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
				want := []services.EnvironmentPrincipalKind{
					insertEnvironmentPrincipalKind(t, pool, target.ID, target.EnvironmentKindID, target.EnvironmentKindName, baseTime),
					insertEnvironmentPrincipalKind(t, pool, target.ID, target.SourceKindID, target.EnvironmentKindName+"_source", baseTime.Add(time.Second)),
				}
				return testSetupData{
					environmentID: target.ID,
					want:          want,
					lookupContext: ctx,
				}
			},
			assert: func(t *testing.T, data testSetupData, principalKinds []services.EnvironmentPrincipalKind, err error) {
				require.NoError(t, err)
				assert.ElementsMatch(t, data.want, principalKinds)
			},
		},
		{
			name: "success_-_returns_empty_for_absent_environment",
			setup: func(_ *testing.T, _ *pgxpool.Pool) testSetupData {
				return testSetupData{
					environmentID: -1,
					want:          []services.EnvironmentPrincipalKind{},
					lookupContext: ctx,
				}
			},
			assert: func(t *testing.T, data testSetupData, principalKinds []services.EnvironmentPrincipalKind, err error) {
				require.NoError(t, err)
				assert.Equal(t, data.want, principalKinds)
			},
		},
		{
			name: "error_-_query_context_canceled",
			setup: func(_ *testing.T, _ *pgxpool.Pool) testSetupData {
				lookupContext, cancel := context.WithCancel(ctx)
				cancel()
				return testSetupData{environmentID: -1, lookupContext: lookupContext}
			},
			assert: func(t *testing.T, _ testSetupData, principalKinds []services.EnvironmentPrincipalKind, err error) {
				assert.ErrorIs(t, err, context.Canceled)
				assert.Nil(t, principalKinds)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, pool)
			principalKinds, err := store.GetPrincipalKindsByEnvironmentID(data.lookupContext, data.environmentID)
			test.assert(t, data, principalKinds, err)
		})
	}
}

// TestStore_DeletePrincipalKind_Integration verifies deletion of the requested environment principal kind.
func TestStore_DeletePrincipalKind_Integration(t *testing.T) {
	type testSetupData struct {
		environmentID, principalKindID  int32
		otherEnvironmentID, otherKindID int32
		wantErr                         error
	}
	type testCase struct {
		name   string
		setup  func(t *testing.T, pool *pgxpool.Pool) testSetupData
		assert func(t *testing.T, pool *pgxpool.Pool, data testSetupData, err error)
	}
	ctx := context.Background()
	tests := []testCase{
		{
			name: "success_-_deletes_exact_environment_principal_kind",
			setup: func(t *testing.T, pool *pgxpool.Pool) testSetupData {
				environment := seedEnvironment(t, pool, "PrincipalDeleteExt", "IntgPrincipalDeleteEnv", false)
				var otherEnvironmentID int32
				require.NoError(t, pool.QueryRow(ctx, `
					INSERT INTO schema_environments (schema_extension_id, environment_kind_id, source_kind_id)
					VALUES ($1, $2, $3) RETURNING id`,
					environment.SchemaExtensionID, environment.SourceKindID, environment.EnvironmentKindID).Scan(&otherEnvironmentID))
				_, err := pool.Exec(ctx, `
					INSERT INTO schema_environments_principal_kinds (environment_id, principal_kind)
					VALUES ($1, $2), ($1, $3), ($4, $2)`,
					environment.ID, environment.EnvironmentKindID, environment.SourceKindID, otherEnvironmentID)
				require.NoError(t, err)
				return testSetupData{
					environmentID: environment.ID, principalKindID: environment.EnvironmentKindID,
					otherEnvironmentID: otherEnvironmentID, otherKindID: environment.SourceKindID,
				}
			},
			assert: func(t *testing.T, pool *pgxpool.Pool, data testSetupData, err error) {
				require.NoError(t, err)
				var targetExists, otherKindForEnvironmentExists, kindForOtherEnvironmentExists bool
				require.NoError(t, pool.QueryRow(ctx, `
					SELECT
						EXISTS (SELECT 1 FROM schema_environments_principal_kinds WHERE environment_id = $1 AND principal_kind = $2),
						EXISTS (SELECT 1 FROM schema_environments_principal_kinds WHERE environment_id = $1 AND principal_kind = $3),
						EXISTS (SELECT 1 FROM schema_environments_principal_kinds WHERE environment_id = $4 AND principal_kind = $2)`,
					data.environmentID, data.principalKindID, data.otherKindID, data.otherEnvironmentID).
					Scan(&targetExists, &otherKindForEnvironmentExists, &kindForOtherEnvironmentExists))
				assert.False(t, targetExists)
				assert.True(t, otherKindForEnvironmentExists)
				assert.True(t, kindForOtherEnvironmentExists)
			},
		},
		{
			name: "error_-_environment_principal_kind_not_found",
			setup: func(_ *testing.T, _ *pgxpool.Pool) testSetupData {
				return testSetupData{environmentID: -1, principalKindID: -1, wantErr: services.ErrEnvironmentPrincipalKindNotFound}
			},
			assert: func(t *testing.T, _ *pgxpool.Pool, data testSetupData, err error) {
				assert.ErrorIs(t, err, data.wantErr)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store, pool := setupStore(t)
			data := test.setup(t, pool)
			err := store.DeletePrincipalKind(ctx, data.environmentID, data.principalKindID)
			test.assert(t, pool, data, err)
		})
	}
}
