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
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peterldowns/pgtestdb"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/test/integration/utils"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/audit"
	"github.com/specterops/bloodhound/server/identity/internal/appdb"
	"github.com/specterops/bloodhound/server/identity/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupStoreAndPool spins up an isolated postgres database via pgtestdb, applies all
// migrations, and returns an identity Store backed by the resulting pgx pool along
// with the pool itself so callers can read seeded rows directly.
func setupStoreAndPool(t *testing.T) (*appdb.Store, *pgxpool.Pool) {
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

	t.Cleanup(func() { bhDB.Close(ctx) })

	store := appdb.NewStore(dbPool)
	store.ConfigureAudit(audit.NewAuditLogAdapter(dbPool, auth.NewIdentityResolver()), false)
	return store, dbPool
}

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

// seededPermission reads a single permission seeded by the migrations directly
// from the pool so tests have a known-good id to look up via the Store.
func seededPermission(t *testing.T, ctx context.Context, pool *pgxpool.Pool) services.Permission {
	t.Helper()

	var found services.Permission
	err := pool.QueryRow(ctx, "SELECT id, authority, name FROM permissions ORDER BY id LIMIT 1").
		Scan(&found.ID, &found.Authority, &found.Name)
	require.NoError(t, err)

	return found
}

// seededRole reads a single role seeded by the migrations directly from the pool.
func seededRole(t *testing.T, ctx context.Context, pool *pgxpool.Pool) services.Role {
	t.Helper()

	var found services.Role
	err := pool.QueryRow(ctx, "SELECT id, name FROM roles ORDER BY id LIMIT 1").
		Scan(&found.ID, &found.Name)
	require.NoError(t, err)

	return found
}

func TestStore_GetPermission_Integration(t *testing.T) {
	type mock struct {
		store *appdb.Store
		pool  *pgxpool.Pool
	}

	type expected struct {
		assertResponse func(t *testing.T, mock mock, permission services.Permission, err error)
	}

	type testData struct {
		name              string
		buildPermissionID func(t *testing.T, mock mock) int
		expected          expected
	}

	tt := []testData{
		{name: "Success: seeded permission is returned", buildPermissionID: func(t *testing.T, mock mock) int {
			return int(seededPermission(t, context.Background(), mock.pool).ID)
		}, expected: expected{assertResponse: func(t *testing.T, mock mock, retrieved services.Permission, err error) {
			expectedPermission := seededPermission(t, context.Background(), mock.pool)
			require.NoError(t, err)
			assert.Equal(t, expectedPermission.ID, retrieved.ID)
			assert.Equal(t, expectedPermission.Authority, retrieved.Authority)
			assert.Equal(t, expectedPermission.Name, retrieved.Name)
		}}},
		{name: "Error: permission does not exist", buildPermissionID: func(_ *testing.T, _ mock) int { return 99999999 }, expected: expected{assertResponse: func(t *testing.T, _ mock, _ services.Permission, err error) {
			assert.ErrorIs(t, err, services.ErrNoPermissionFound)
		}}},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			var (
				ctx         = context.Background()
				store, pool = setupStoreAndPool(t)
				mock        = mock{store: store, pool: pool}
			)

			permission, err := mock.store.GetPermission(ctx, testCase.buildPermissionID(t, mock))
			testCase.expected.assertResponse(t, mock, permission, err)
		})
	}
}

func TestStore_GetRole_Integration(t *testing.T) {
	type mock struct {
		store *appdb.Store
		pool  *pgxpool.Pool
	}

	type expected struct {
		assertResponse func(t *testing.T, mock mock, role services.Role, err error)
	}

	type testData struct {
		name        string
		buildRoleID func(t *testing.T, mock mock) int32
		expected    expected
	}

	tt := []testData{
		{name: "Success: seeded role with permissions is returned", buildRoleID: func(t *testing.T, mock mock) int32 {
			return seededRole(t, context.Background(), mock.pool).ID
		}, expected: expected{assertResponse: func(t *testing.T, mock mock, retrieved services.Role, err error) {
			expectedRole := seededRole(t, context.Background(), mock.pool)
			require.NoError(t, err)
			assert.Equal(t, expectedRole.ID, retrieved.ID)
			assert.Equal(t, expectedRole.Name, retrieved.Name)
			assert.NotEmpty(t, retrieved.Permissions, "expected the seeded role to have at least one permission")
		}}},
		{name: "Error: role does not exist", buildRoleID: func(_ *testing.T, _ mock) int32 { return 99999999 }, expected: expected{assertResponse: func(t *testing.T, _ mock, _ services.Role, err error) {
			assert.ErrorIs(t, err, services.ErrNoRoleFound)
		}}},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			var (
				ctx         = context.Background()
				store, pool = setupStoreAndPool(t)
				mock        = mock{store: store, pool: pool}
			)

			role, err := mock.store.GetRole(ctx, testCase.buildRoleID(t, mock))
			testCase.expected.assertResponse(t, mock, role, err)
		})
	}
}

// seededRoleCount reads the number of roles seeded by the migrations directly
// from the pool so tests can assert against the full set.
func seededRoleCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()

	var count int
	err := pool.QueryRow(ctx, "SELECT count(*) FROM roles").Scan(&count)
	require.NoError(t, err)

	return count
}

func seededPermissionCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()

	var count int
	err := pool.QueryRow(ctx, "SELECT count(*) FROM permissions").Scan(&count)
	require.NoError(t, err)

	return count
}

func TestStore_ListRoles_Integration(t *testing.T) {
	type mock struct {
		store *appdb.Store
		pool  *pgxpool.Pool
	}

	type expected struct {
		assertResponse func(t *testing.T, mock mock, roles []services.Role, err error)
	}

	type testData struct {
		name       string
		buildQuery func(t *testing.T, mock mock) (params.Filters, params.SortItems)
		expected   expected
	}

	const epoch = "2000-01-01T00:00:00Z"

	tt := []testData{
		{name: "Success: every seeded role with permissions is returned", buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
			return params.Filters{}, params.SortItems{}
		}, expected: expected{assertResponse: func(t *testing.T, mock mock, roles []services.Role, err error) {
			expectedCount := seededRoleCount(t, context.Background(), mock.pool)
			require.NotZero(t, expectedCount, "expected migrations to seed at least one role")
			require.NoError(t, err)
			assert.Len(t, roles, expectedCount)
			for _, role := range roles {
				if len(role.Permissions) > 0 {
					return
				}
			}
			t.Fatal("expected at least one role to preload its permissions")
		}}},
		{name: "Success: roles are sorted by name", buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
			return params.Filters{}, params.SortItems{{Field: "name", Direction: params.Ascending}}
		}, expected: expected{assertResponse: func(t *testing.T, mock mock, roles []services.Role, err error) {
			require.NoError(t, err)
			require.Len(t, roles, seededRoleCount(t, context.Background(), mock.pool))
			for i := 1; i < len(roles); i++ {
				assert.LessOrEqual(t, roles[i-1].Name, roles[i].Name, "roles should be sorted by name ascending")
			}
		}}},
		{name: "Success: roles are filtered by name", buildQuery: func(t *testing.T, mock mock) (params.Filters, params.SortItems) {
			target := seededRole(t, context.Background(), mock.pool)
			return params.Filters{"name": {{Field: "name", Operator: params.Equals, Value: target.Name, SetOperator: params.FilterAnd}}}, params.SortItems{}
		}, expected: expected{assertResponse: func(t *testing.T, mock mock, roles []services.Role, err error) {
			target := seededRole(t, context.Background(), mock.pool)
			require.NoError(t, err)
			require.Len(t, roles, 1)
			assert.Equal(t, target.Name, roles[0].Name)
		}}},
		{name: "Success: no roles match", buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
			return params.Filters{"name": {{Field: "name", Operator: params.Equals, Value: "does-not-exist", SetOperator: params.FilterAnd}}}, params.SortItems{}
		}, expected: expected{assertResponse: func(t *testing.T, _ mock, roles []services.Role, err error) {
			require.NoError(t, err)
			assert.Empty(t, roles)
		}}},
		{name: "Success: roles created after the epoch are returned", buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
			return params.Filters{"created_at": {{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: epoch, SetOperator: params.FilterAnd}}}, params.SortItems{}
		}, expected: expected{assertResponse: func(t *testing.T, mock mock, roles []services.Role, err error) {
			require.NoError(t, err)
			assert.Len(t, roles, seededRoleCount(t, context.Background(), mock.pool))
		}}},
		{name: "Success: no roles were created before the epoch", buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
			return params.Filters{"created_at": {{Field: "created_at", Operator: params.LessThan, Value: epoch, SetOperator: params.FilterAnd}}}, params.SortItems{}
		}, expected: expected{assertResponse: func(t *testing.T, _ mock, roles []services.Role, err error) {
			require.NoError(t, err)
			assert.Empty(t, roles)
		}}},
		{name: "Success: roles updated after the epoch are returned", buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
			return params.Filters{"updated_at": {{Field: "updated_at", Operator: params.GreaterThanOrEquals, Value: epoch, SetOperator: params.FilterAnd}}}, params.SortItems{}
		}, expected: expected{assertResponse: func(t *testing.T, mock mock, roles []services.Role, err error) {
			require.NoError(t, err)
			assert.Len(t, roles, seededRoleCount(t, context.Background(), mock.pool))
		}}},
		{name: "Success: no roles were updated before the epoch", buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
			return params.Filters{"updated_at": {{Field: "updated_at", Operator: params.LessThan, Value: epoch, SetOperator: params.FilterAnd}}}, params.SortItems{}
		}, expected: expected{assertResponse: func(t *testing.T, _ mock, roles []services.Role, err error) {
			require.NoError(t, err)
			assert.Empty(t, roles)
		}}},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			var (
				ctx         = context.Background()
				store, pool = setupStoreAndPool(t)
				mock        = mock{store: store, pool: pool}
			)

			filters, sortItems := testCase.buildQuery(t, mock)
			roles, err := mock.store.ListRoles(ctx, filters, sortItems)
			testCase.expected.assertResponse(t, mock, roles, err)
		})
	}
}

func TestStore_ListPermissions_Integration(t *testing.T) {
	type mock struct {
		store *appdb.Store
		pool  *pgxpool.Pool
	}

	type expected struct {
		assertResponse func(t *testing.T, mock mock, permissions []services.Permission)
	}

	type testData struct {
		name       string
		buildQuery func(t *testing.T, mock mock) (params.Filters, params.SortItems)
		expected   expected
	}

	const epoch = "2000-01-01T00:00:00Z"

	tt := []testData{
		{
			name: "Success: all seeded permissions are returned",
			buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
				return params.Filters{}, params.SortItems{}
			},
			expected: expected{assertResponse: func(t *testing.T, mock mock, permissions []services.Permission) {
				expectedCount := seededPermissionCount(t, context.Background(), mock.pool)
				require.NotZero(t, expectedCount, "expected migrations to seed at least one permission")
				assert.Len(t, permissions, expectedCount)
			}},
		},
		{
			name: "Success: permissions are sorted by name",
			buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
				return params.Filters{}, params.SortItems{{Field: "name", Direction: params.Ascending}}
			},
			expected: expected{assertResponse: func(t *testing.T, mock mock, permissions []services.Permission) {
				expectedCount := seededPermissionCount(t, context.Background(), mock.pool)
				require.Len(t, permissions, expectedCount)
				for i := 1; i < len(permissions); i++ {
					assert.LessOrEqual(t, permissions[i-1].Name, permissions[i].Name, "permissions should be sorted by name ascending")
				}
			}},
		},
		{
			name: "Success: permissions are filtered by authority",
			buildQuery: func(t *testing.T, mock mock) (params.Filters, params.SortItems) {
				target := seededPermission(t, context.Background(), mock.pool)
				return params.Filters{"authority": {{Field: "authority", Operator: params.Equals, Value: target.Authority, SetOperator: params.FilterAnd}}}, params.SortItems{}
			},
			expected: expected{assertResponse: func(t *testing.T, mock mock, permissions []services.Permission) {
				target := seededPermission(t, context.Background(), mock.pool)
				require.NotEmpty(t, permissions)
				for _, permission := range permissions {
					assert.Equal(t, target.Authority, permission.Authority)
				}
			}},
		},
		{
			name: "Success: no permissions match",
			buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
				return params.Filters{"name": {{Field: "name", Operator: params.Equals, Value: "does-not-exist", SetOperator: params.FilterAnd}}}, params.SortItems{}
			},
			expected: expected{assertResponse: func(t *testing.T, _ mock, permissions []services.Permission) {
				assert.Empty(t, permissions)
			}},
		},
		{
			name: "Success: created_at supports date comparisons after the epoch",
			buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
				return params.Filters{"created_at": {{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: epoch, SetOperator: params.FilterAnd}}}, params.SortItems{}
			},
			expected: expected{assertResponse: func(t *testing.T, mock mock, permissions []services.Permission) {
				assert.Len(t, permissions, seededPermissionCount(t, context.Background(), mock.pool))
			}},
		},
		{
			name: "Success: created_at supports date comparisons before the epoch",
			buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
				return params.Filters{"created_at": {{Field: "created_at", Operator: params.LessThan, Value: epoch, SetOperator: params.FilterAnd}}}, params.SortItems{}
			},
			expected: expected{assertResponse: func(t *testing.T, _ mock, permissions []services.Permission) {
				assert.Empty(t, permissions)
			}},
		},
		{
			name: "Success: updated_at supports date comparisons after the epoch",
			buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
				return params.Filters{"updated_at": {{Field: "updated_at", Operator: params.GreaterThanOrEquals, Value: epoch, SetOperator: params.FilterAnd}}}, params.SortItems{}
			},
			expected: expected{assertResponse: func(t *testing.T, mock mock, permissions []services.Permission) {
				assert.Len(t, permissions, seededPermissionCount(t, context.Background(), mock.pool))
			}},
		},
		{
			name: "Success: updated_at supports date comparisons before the epoch",
			buildQuery: func(_ *testing.T, _ mock) (params.Filters, params.SortItems) {
				return params.Filters{"updated_at": {{Field: "updated_at", Operator: params.LessThan, Value: epoch, SetOperator: params.FilterAnd}}}, params.SortItems{}
			},
			expected: expected{assertResponse: func(t *testing.T, _ mock, permissions []services.Permission) {
				assert.Empty(t, permissions)
			}},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			var (
				ctx         = context.Background()
				store, pool = setupStoreAndPool(t)
				mock        = mock{store: store, pool: pool}
			)

			filters, sortItems := testCase.buildQuery(t, mock)
			permissions, err := mock.store.ListPermissions(ctx, filters, sortItems)
			require.NoError(t, err)
			testCase.expected.assertResponse(t, mock, permissions)
		})
	}
}

// addDeprecatedDeletedAtColumn simulates the shape of an upgraded/GORM-era database by
// adding a deleted_at column that the current migrations do not create and that the
// Go structs do not model. Reading from such a table with SELECT * would return an
// extra column the strict pgx.RowToStructByName mapper cannot place, reproducing the
// original "struct doesn't have corresponding row field deleted_at" failure.
func addDeprecatedDeletedAtColumn(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) {
	t.Helper()

	_, err := pool.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN deleted_at timestamp with time zone", table))
	require.NoError(t, err)
}

// TestStore_SchemaDrift_DeletedAt_Integration is a regression test for the case where
// the physical roles/permissions tables carry a stray deleted_at column (as on
// databases upgraded from the GORM era) that the Go structs do not model. The reads
// must remain resilient to that schema drift by selecting explicit columns rather than
// SELECT *. This test fails against the old SELECT * queries and passes against the
// explicit-column queries.
func TestStore_SchemaDrift_DeletedAt_Integration(t *testing.T) {
	type mock struct {
		store *appdb.Store
		pool  *pgxpool.Pool
	}

	type expected struct {
		assertResponse func(t *testing.T, ctx context.Context, mock mock)
	}

	type testData struct {
		name     string
		table    string
		expected expected
	}

	tt := []testData{
		{
			name:  "Success: GetRole handles a stray deleted_at column",
			table: "roles",
			expected: expected{assertResponse: func(t *testing.T, ctx context.Context, mock mock) {
				expectedRole := seededRole(t, ctx, mock.pool)
				retrieved, err := mock.store.GetRole(ctx, expectedRole.ID)
				require.NoError(t, err)
				assert.Equal(t, expectedRole.ID, retrieved.ID)
				assert.Equal(t, expectedRole.Name, retrieved.Name)
			}},
		},
		{
			name:  "Success: ListRoles handles a stray deleted_at column",
			table: "roles",
			expected: expected{assertResponse: func(t *testing.T, ctx context.Context, mock mock) {
				expectedCount := seededRoleCount(t, ctx, mock.pool)
				require.NotZero(t, expectedCount, "expected migrations to seed at least one role")
				roles, err := mock.store.ListRoles(ctx, params.Filters{}, params.SortItems{})
				require.NoError(t, err)
				assert.Len(t, roles, expectedCount)
			}},
		},
		{
			name:  "Success: GetPermission handles a stray deleted_at column",
			table: "permissions",
			expected: expected{assertResponse: func(t *testing.T, ctx context.Context, mock mock) {
				expectedPermission := seededPermission(t, ctx, mock.pool)
				retrieved, err := mock.store.GetPermission(ctx, int(expectedPermission.ID))
				require.NoError(t, err)
				assert.Equal(t, expectedPermission.ID, retrieved.ID)
				assert.Equal(t, expectedPermission.Authority, retrieved.Authority)
				assert.Equal(t, expectedPermission.Name, retrieved.Name)
			}},
		},
		{
			name:  "Success: ListPermissions handles a stray deleted_at column",
			table: "permissions",
			expected: expected{assertResponse: func(t *testing.T, ctx context.Context, mock mock) {
				expectedCount := seededPermissionCount(t, ctx, mock.pool)
				permissions, err := mock.store.ListPermissions(ctx, params.Filters{}, params.SortItems{})
				require.NoError(t, err)
				assert.Len(t, permissions, expectedCount)
			}},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			var (
				ctx         = context.Background()
				store, pool = setupStoreAndPool(t)
				mock        = mock{store: store, pool: pool}
			)

			addDeprecatedDeletedAtColumn(t, ctx, mock.pool, testCase.table)
			testCase.expected.assertResponse(t, ctx, mock)
		})
	}
}

// seedUser inserts a user row directly via the pool with every non-defaulted
// column populated, and returns its generated id.
func seedUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, principalName string, supportAccount bool) uuid.UUID {
	t.Helper()

	id, err := uuid.NewV4()
	require.NoError(t, err)

	_, err = pool.Exec(ctx,
		`INSERT INTO users (id, principal_name, first_name, last_name, email_address, last_login, is_disabled, all_environments, eula_accepted, support_account, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, now(), false, true, false, $6, now(), now())`,
		id.String(), principalName, principalName+"-first", principalName+"-last", principalName+"@example.com", supportAccount,
	)
	require.NoError(t, err)

	return id
}

// seedUserWithNullLastLogin inserts a user row whose last_login is left NULL,
// exercising the nullable-timestamp scan path in ListUsers, and returns its id.
func seedUserWithNullLastLogin(t *testing.T, ctx context.Context, pool *pgxpool.Pool, principalName string) uuid.UUID {
	t.Helper()

	id, err := uuid.NewV4()
	require.NoError(t, err)

	_, err = pool.Exec(ctx,
		`INSERT INTO users (id, principal_name, first_name, last_name, email_address, last_login, is_disabled, all_environments, eula_accepted, support_account, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, NULL, false, true, false, false, now(), now())`,
		id.String(), principalName, principalName+"-first", principalName+"-last", principalName+"@example.com",
	)
	require.NoError(t, err)

	return id
}

// seedUserRole associates a seeded user with an existing role via the join table.
func seedUserRole(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, roleID int32) {
	t.Helper()

	_, err := pool.Exec(ctx, `INSERT INTO users_roles (user_id, role_id) VALUES ($1, $2)`, userID.String(), roleID)
	require.NoError(t, err)
}

// seedETAC inserts an environment-targeted access control row for a user. It
// intentionally omits updated_at so the nullable-timestamp scan path is covered.
func seedETAC(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, environmentID string) {
	t.Helper()

	_, err := pool.Exec(ctx,
		`INSERT INTO environment_targeted_access_control (user_id, environment_id, created_at) VALUES ($1, $2, now())`,
		userID.String(), environmentID,
	)
	require.NoError(t, err)
}

// seedAuthSecret inserts an auth secret for a user, letting the id sequence default.
func seedAuthSecret(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID) {
	t.Helper()

	_, err := pool.Exec(ctx,
		`INSERT INTO auth_secrets (user_id, digest, digest_method, expires_at, totp_secret, totp_activated, created_at, updated_at)
		 VALUES ($1, 'digest', 'argon2', now(), '', false, now(), now())`,
		userID.String(),
	)
	require.NoError(t, err)
}

func TestStore_ListUsers_Integration(t *testing.T) {
	t.Run("returns non-support users with preloaded associations", func(t *testing.T) {
		var (
			ctx         = context.Background()
			store, pool = setupStoreAndPool(t)
			role        = seededRole(t, ctx, pool)
		)

		secretUserID := seedUser(t, ctx, pool, "list-users-secret", false)
		seedUserRole(t, ctx, pool, secretUserID, role.ID)
		seedETAC(t, ctx, pool, secretUserID, "env-list-users")
		seedAuthSecret(t, ctx, pool, secretUserID)

		ssoUserID := seedUser(t, ctx, pool, "list-users-sso", false)
		supportUserID := seedUser(t, ctx, pool, "list-users-support", true)

		users, err := store.ListUsers(ctx, params.Filters{}, params.SortItems{})
		require.NoError(t, err)

		byID := make(map[uuid.UUID]services.User, len(users))
		for _, user := range users {
			byID[user.ID] = user
		}

		_, hasSupport := byID[supportUserID]
		assert.False(t, hasSupport, "support accounts must be excluded from the list")

		secretUser, ok := byID[secretUserID]
		require.True(t, ok, "expected the seeded secret user to be returned")
		require.NotEmpty(t, secretUser.Roles, "expected the seeded user to preload its role")
		assert.NotEmpty(t, secretUser.Roles[0].Permissions, "expected the preloaded role to carry its permissions")
		require.Len(t, secretUser.EnvironmentTargetedAccessControl, 1)
		assert.Equal(t, "env-list-users", secretUser.EnvironmentTargetedAccessControl[0].EnvironmentID)
		require.NotNil(t, secretUser.AuthSecret, "expected the seeded user to preload its auth secret")
		assert.Equal(t, "argon2", secretUser.AuthSecret.DigestMethod)

		ssoUser, ok := byID[ssoUserID]
		require.True(t, ok, "expected the seeded sso user to be returned")
		assert.Nil(t, ssoUser.AuthSecret, "expected the user without a secret to have a nil AuthSecret")
		assert.Empty(t, ssoUser.Roles)
		assert.Empty(t, ssoUser.EnvironmentTargetedAccessControl)
	})

	t.Run("returns users filtered by principal_name", func(t *testing.T) {
		var (
			ctx         = context.Background()
			store, pool = setupStoreAndPool(t)
			principal   = "filter-target-user"
		)

		seedUser(t, ctx, pool, principal, false)
		seedUser(t, ctx, pool, "filter-other-user", false)

		users, err := store.ListUsers(ctx, params.Filters{
			"principal_name": {{Field: "principal_name", Operator: params.Equals, Value: principal, SetOperator: params.FilterAnd}},
		}, params.SortItems{})
		require.NoError(t, err)
		require.Len(t, users, 1)
		assert.Equal(t, principal, users[0].PrincipalName)
	})

	t.Run("returns a user with a NULL last_login as a zero-value timestamp", func(t *testing.T) {
		var (
			ctx         = context.Background()
			store, pool = setupStoreAndPool(t)
		)

		userID := seedUserWithNullLastLogin(t, ctx, pool, "null-last-login-user")

		// The eq:null filter selects exactly the NULL rows, exercising the strict
		// pgx scan path that previously failed on a NULL last_login.
		users, err := store.ListUsers(ctx, params.Filters{
			"last_login": {{Field: "last_login", Operator: params.Equals, Value: "null", SetOperator: params.FilterAnd}},
		}, params.SortItems{})
		require.NoError(t, err)

		byID := make(map[uuid.UUID]services.User, len(users))
		for _, user := range users {
			byID[user.ID] = user
		}

		user, ok := byID[userID]
		require.True(t, ok, "expected the user with a NULL last_login to be returned")
		assert.True(t, user.LastLogin.IsZero(), "a NULL last_login should scan to the zero-value time")
	})

	t.Run("returns users sorted by principal_name ascending", func(t *testing.T) {
		var (
			ctx         = context.Background()
			store, pool = setupStoreAndPool(t)
		)

		seedUser(t, ctx, pool, "zzz-sort-user", false)
		seedUser(t, ctx, pool, "aaa-sort-user", false)

		users, err := store.ListUsers(ctx, params.Filters{}, params.SortItems{{Field: "principal_name", Direction: params.Ascending}})
		require.NoError(t, err)
		require.GreaterOrEqual(t, len(users), 2)

		for i := 1; i < len(users); i++ {
			assert.LessOrEqual(t, users[i-1].PrincipalName, users[i].PrincipalName, "users should be sorted by principal_name ascending")
		}
	})
}

// seedDisabledUser inserts an enabled-looking user row with is_disabled set and
// returns its id.
func seedDisabledUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, principalName string) uuid.UUID {
	t.Helper()

	id, err := uuid.NewV4()
	require.NoError(t, err)

	_, err = pool.Exec(ctx,
		`INSERT INTO users (id, principal_name, first_name, last_name, email_address, last_login, is_disabled, all_environments, eula_accepted, support_account, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, now(), true, true, false, false, now(), now())`,
		id.String(), principalName, principalName+"-first", principalName+"-last", principalName+"@example.com",
	)
	require.NoError(t, err)

	return id
}

// seedAuthToken inserts an auth token owned by the supplied user and returns its id.
func seedAuthToken(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, name string) uuid.UUID {
	t.Helper()

	id, err := uuid.NewV4()
	require.NoError(t, err)

	_, err = pool.Exec(ctx,
		`INSERT INTO auth_tokens (id, user_id, name, key, hmac_method, last_access, created_by, created_at, updated_at)
		 VALUES ($1, $2, $3, 'secret-key', 'hmac-sha2-256', now(), $2, now(), now())`,
		id.String(), userID.String(), name,
	)
	require.NoError(t, err)

	return id
}

func TestStore_ListAuthTokens_Integration(t *testing.T) {
	t.Run("returns tokens filtered by user_id", func(t *testing.T) {
		var (
			ctx         = context.Background()
			store, pool = setupStoreAndPool(t)
			ownerID     = seedUser(t, ctx, pool, "list-tokens-owner", false)
			otherID     = seedUser(t, ctx, pool, "list-tokens-other", false)
			tokenID     = seedAuthToken(t, ctx, pool, ownerID, "owner-token")
		)

		seedAuthToken(t, ctx, pool, otherID, "other-token")

		authTokens, err := store.ListAuthTokens(ctx, params.Filters{
			"user_id": {{Field: "user_id", Operator: params.Equals, Value: ownerID.String(), SetOperator: params.FilterAnd}},
		}, params.SortItems{})
		require.NoError(t, err)
		require.Len(t, authTokens, 1)
		assert.Equal(t, tokenID, authTokens[0].ID)
		assert.Equal(t, uuid.NullUUID{UUID: ownerID, Valid: true}, authTokens[0].UserID)
		assert.Equal(t, uuid.NullUUID{UUID: ownerID, Valid: true}, authTokens[0].CreatedBy)
		assert.Equal(t, "owner-token", authTokens[0].Name.String)
		assert.Equal(t, "hmac-sha2-256", authTokens[0].HmacMethod)
		assert.False(t, authTokens[0].ExpiresAt.Valid)
	})

	t.Run("returns tokens filtered by a timestamp range", func(t *testing.T) {
		var (
			ctx         = context.Background()
			store, pool = setupStoreAndPool(t)
			ownerID     = seedUser(t, ctx, pool, "list-tokens-range", false)
		)

		seedAuthToken(t, ctx, pool, ownerID, "range-token")

		authTokens, err := store.ListAuthTokens(ctx, params.Filters{
			"created_at": {{Field: "created_at", Operator: params.GreaterThan, Value: "2000-01-01T00:00:00Z", SetOperator: params.FilterAnd}},
		}, params.SortItems{})
		require.NoError(t, err)
		require.Len(t, authTokens, 1)
		assert.Equal(t, "range-token", authTokens[0].Name.String)
	})

	t.Run("returns tokens sorted by name descending", func(t *testing.T) {
		var (
			ctx         = context.Background()
			store, pool = setupStoreAndPool(t)
			ownerID     = seedUser(t, ctx, pool, "list-tokens-sort", false)
		)

		seedAuthToken(t, ctx, pool, ownerID, "aaa-token")
		seedAuthToken(t, ctx, pool, ownerID, "zzz-token")
		seedAuthToken(t, ctx, pool, ownerID, "eee-token")

		authTokens, err := store.ListAuthTokens(ctx, params.Filters{}, params.SortItems{{Field: "name", Direction: params.Descending}})
		require.NoError(t, err)
		require.Len(t, authTokens, 3)
		assert.Equal(t, "zzz-token", authTokens[0].Name.String)
		assert.Equal(t, "eee-token", authTokens[1].Name.String)
		assert.Equal(t, "aaa-token", authTokens[2].Name.String)
	})
}

// seedUserWithNullDetails inserts a user row whose first_name, last_name and
// email_address are left NULL and returns its id.
func seedUserWithNullDetails(t *testing.T, ctx context.Context, pool *pgxpool.Pool, principalName string) uuid.UUID {
	t.Helper()

	id, err := uuid.NewV4()
	require.NoError(t, err)

	_, err = pool.Exec(ctx,
		`INSERT INTO users (id, principal_name, last_login, is_disabled, all_environments, eula_accepted, support_account, created_at, updated_at)
		 VALUES ($1, $2, now(), false, true, false, false, now(), now())`,
		id.String(), principalName,
	)
	require.NoError(t, err)

	return id
}

// seedUserWithNullIsDisabled inserts a user row whose is_disabled is left NULL
// and returns its id.
func seedUserWithNullIsDisabled(t *testing.T, ctx context.Context, pool *pgxpool.Pool, principalName string) uuid.UUID {
	t.Helper()

	id, err := uuid.NewV4()
	require.NoError(t, err)

	_, err = pool.Exec(ctx,
		`INSERT INTO users (id, principal_name, first_name, last_name, email_address, last_login, is_disabled, all_environments, eula_accepted, support_account, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, now(), NULL, true, false, false, now(), now())`,
		id.String(), principalName, principalName+"-first", principalName+"-last", principalName+"@example.com",
	)
	require.NoError(t, err)

	return id
}

func TestStore_ListActiveUsersMinimal_Integration(t *testing.T) {
	type expected struct {
		userIDs []uuid.UUID
	}

	type testData struct {
		name      string
		filters   params.Filters
		sortItems params.SortItems
		expected  expected
	}

	var (
		ctx            = context.Background()
		store, pool    = setupStoreAndPool(t)
		aliceID        = seedUser(t, ctx, pool, "alice", false)
		bobID          = seedUser(t, ctx, pool, "bob", false)
		nullDetailsID  = seedUserWithNullDetails(t, ctx, pool, "null-details")
		nullDisabledID = seedUserWithNullIsDisabled(t, ctx, pool, "dana")
	)

	seedDisabledUser(t, ctx, pool, "carol")
	seedUser(t, ctx, pool, "support", true)

	tt := []testData{
		{
			name:      "Success: disabled users and support accounts are excluded",
			sortItems: params.SortItems{{Field: "email_address", Direction: params.Ascending}},
			expected:  expected{userIDs: []uuid.UUID{aliceID, bobID, nullDisabledID, nullDetailsID}},
		},
		{
			name: "Success: users with a NULL is_disabled are treated as active",
			filters: params.Filters{
				"id": {{Field: "id", Operator: params.Equals, Value: nullDisabledID.String(), SetOperator: params.FilterAnd}},
			},
			expected: expected{userIDs: []uuid.UUID{nullDisabledID}},
		},
		{
			name:      "Success: users are sorted by first_name descending",
			sortItems: params.SortItems{{Field: "first_name", Direction: params.Descending}},
			expected:  expected{userIDs: []uuid.UUID{nullDetailsID, nullDisabledID, bobID, aliceID}},
		},
		{
			name: "Success: approximate equality matches case-insensitively",
			filters: params.Filters{
				"first_name": {{Field: "first_name", Operator: params.ApproximatelyEquals, Value: "LIC", SetOperator: params.FilterAnd}},
			},
			expected: expected{userIDs: []uuid.UUID{aliceID}},
		},
		{
			name: "Success: approximate equality with null matches nothing",
			filters: params.Filters{
				"first_name": {{Field: "first_name", Operator: params.ApproximatelyEquals, Value: "null", SetOperator: params.FilterAnd}},
			},
			expected: expected{userIDs: []uuid.UUID{}},
		},
		{
			name: "Success: inequality excludes NULL email addresses",
			filters: params.Filters{
				"email_address": {{Field: "email_address", Operator: params.NotEquals, Value: "alice@example.com", SetOperator: params.FilterAnd}},
			},
			expected: expected{userIDs: []uuid.UUID{bobID, nullDisabledID}},
		},
		{
			name: "Success: filtering on a disabled user returns no users",
			filters: params.Filters{
				"email_address": {{Field: "email_address", Operator: params.Equals, Value: "carol@example.com", SetOperator: params.FilterAnd}},
			},
			expected: expected{userIDs: []uuid.UUID{}},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			users, err := store.ListActiveUsersMinimal(ctx, testCase.filters, testCase.sortItems)
			require.NoError(t, err)

			actualIDs := make([]uuid.UUID, 0, len(users))
			for _, user := range users {
				actualIDs = append(actualIDs, user.ID)
			}
			assert.Equal(t, testCase.expected.userIDs, actualIDs)
		})
	}

	t.Run("Success: NULL columns are returned as invalid NullStrings", func(t *testing.T) {
		users, err := store.ListActiveUsersMinimal(ctx, params.Filters{
			"id": {{Field: "id", Operator: params.Equals, Value: nullDetailsID.String(), SetOperator: params.FilterAnd}},
		}, params.SortItems{})
		require.NoError(t, err)
		assert.Equal(t, []services.UserMinimal{{ID: nullDetailsID}}, users)
	})
}

// seedNullPermission inserts a permission whose nullable columns are all NULL
// and returns its generated id.
func seedNullPermission(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int32 {
	t.Helper()

	var permissionID int32
	err := pool.QueryRow(ctx, `INSERT INTO permissions DEFAULT VALUES RETURNING id`).Scan(&permissionID)
	require.NoError(t, err)

	return permissionID
}

// seedNullRole inserts a role whose nullable columns are all NULL, grants it the
// supplied permission, and returns its generated id.
func seedNullRole(t *testing.T, ctx context.Context, pool *pgxpool.Pool, permissionID int32) int32 {
	t.Helper()

	var roleID int32
	err := pool.QueryRow(ctx, `INSERT INTO roles DEFAULT VALUES RETURNING id`).Scan(&roleID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `INSERT INTO roles_permissions (role_id, permission_id) VALUES ($1, $2)`, roleID, permissionID)
	require.NoError(t, err)

	return roleID
}

// seedNullUser inserts a non-support user whose nullable columns are all NULL,
// along with an environment access control entry and an auth secret that also
// carry NULL columns, and assigns it the supplied role. It returns the user id.
func seedNullUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, roleID int32) uuid.UUID {
	t.Helper()

	id, err := uuid.NewV4()
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `INSERT INTO users (id, all_environments, support_account) VALUES ($1, NULL, false)`, id.String())
	require.NoError(t, err)

	seedUserRole(t, ctx, pool, id, roleID)

	_, err = pool.Exec(ctx,
		`INSERT INTO environment_targeted_access_control (user_id, environment_id, created_at) VALUES ($1, $2, NULL)`,
		id.String(), "env-null-columns",
	)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `INSERT INTO auth_secrets (user_id) VALUES ($1)`, id.String())
	require.NoError(t, err)

	return id
}

// TestStore_NullColumns_Integration checks that NULL columns scan to zero values.
func TestStore_NullColumns_Integration(t *testing.T) {
	type mock struct {
		store *appdb.Store
		pool  *pgxpool.Pool
	}

	type seeded struct {
		permissionID int32
		roleID       int32
		userID       uuid.UUID
	}

	type expected struct {
		assertResponse func(t *testing.T, ctx context.Context, mock mock, seeded seeded)
	}

	type testData struct {
		name     string
		expected expected
	}

	tt := []testData{
		{
			name: "Success: ListUsers returns a user with NULL columns and NULL association columns",
			expected: expected{assertResponse: func(t *testing.T, ctx context.Context, mock mock, seeded seeded) {
				users, err := mock.store.ListUsers(ctx, params.Filters{}, params.SortItems{})
				require.NoError(t, err)

				byID := make(map[uuid.UUID]services.User, len(users))
				for _, user := range users {
					byID[user.ID] = user
				}

				user, ok := byID[seeded.userID]
				require.True(t, ok, "expected the user with NULL columns to be returned")
				assert.Empty(t, user.PrincipalName)
				assert.False(t, user.IsDisabled)
				assert.False(t, user.AllEnvironments)
				assert.False(t, user.EULAAccepted)
				assert.True(t, user.CreatedAt.IsZero())
				assert.True(t, user.UpdatedAt.IsZero())

				require.Len(t, user.Roles, 1)
				assert.Equal(t, seeded.roleID, user.Roles[0].ID)
				assert.Empty(t, user.Roles[0].Name)
				require.Len(t, user.Roles[0].Permissions, 1)
				assert.Equal(t, seeded.permissionID, user.Roles[0].Permissions[0].ID)
				assert.Empty(t, user.Roles[0].Permissions[0].Authority)

				require.Len(t, user.EnvironmentTargetedAccessControl, 1)
				assert.True(t, user.EnvironmentTargetedAccessControl[0].CreatedAt.IsZero())

				require.NotNil(t, user.AuthSecret)
				assert.Empty(t, user.AuthSecret.DigestMethod)
				assert.False(t, user.AuthSecret.TOTPActivated)
				assert.True(t, user.AuthSecret.CreatedAt.IsZero())
			}},
		},
		{
			name: "Success: GetRole returns a role with NULL columns and NULL permission columns",
			expected: expected{assertResponse: func(t *testing.T, ctx context.Context, mock mock, seeded seeded) {
				role, err := mock.store.GetRole(ctx, seeded.roleID)
				require.NoError(t, err)
				assert.Equal(t, seeded.roleID, role.ID)
				assert.Empty(t, role.Name)
				assert.Empty(t, role.Description)
				assert.True(t, role.CreatedAt.IsZero())
				require.Len(t, role.Permissions, 1)
				assert.Equal(t, seeded.permissionID, role.Permissions[0].ID)
				assert.Empty(t, role.Permissions[0].Name)
			}},
		},
		{
			name: "Success: ListRoles returns a role with NULL columns",
			expected: expected{assertResponse: func(t *testing.T, ctx context.Context, mock mock, seeded seeded) {
				roles, err := mock.store.ListRoles(ctx, params.Filters{}, params.SortItems{})
				require.NoError(t, err)

				var found *services.Role
				for i := range roles {
					if roles[i].ID == seeded.roleID {
						found = &roles[i]
					}
				}
				require.NotNil(t, found, "expected the role with NULL columns to be returned")
				assert.Empty(t, found.Name)
				require.Len(t, found.Permissions, 1)
				assert.Equal(t, seeded.permissionID, found.Permissions[0].ID)
			}},
		},
		{
			name: "Success: GetPermission returns a permission with NULL columns",
			expected: expected{assertResponse: func(t *testing.T, ctx context.Context, mock mock, seeded seeded) {
				permission, err := mock.store.GetPermission(ctx, int(seeded.permissionID))
				require.NoError(t, err)
				assert.Equal(t, seeded.permissionID, permission.ID)
				assert.Empty(t, permission.Authority)
				assert.Empty(t, permission.Name)
				assert.True(t, permission.CreatedAt.IsZero())
			}},
		},
		{
			name: "Success: ListPermissions returns a permission with NULL columns",
			expected: expected{assertResponse: func(t *testing.T, ctx context.Context, mock mock, seeded seeded) {
				permissions, err := mock.store.ListPermissions(ctx, params.Filters{}, params.SortItems{})
				require.NoError(t, err)

				var found bool
				for _, permission := range permissions {
					if permission.ID == seeded.permissionID {
						found = true
						assert.Empty(t, permission.Authority)
						assert.Empty(t, permission.Name)
					}
				}
				assert.True(t, found, "expected the permission with NULL columns to be returned")
			}},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			var (
				ctx          = context.Background()
				store, pool  = setupStoreAndPool(t)
				mock         = mock{store: store, pool: pool}
				permissionID = seedNullPermission(t, ctx, pool)
				roleID       = seedNullRole(t, ctx, pool, permissionID)
				userID       = seedNullUser(t, ctx, pool, roleID)
			)

			testCase.expected.assertResponse(t, ctx, mock, seeded{permissionID: permissionID, roleID: roleID, userID: userID})
		})
	}
}

func TestStore_CreateUserProviderAndRoleLookups_Integration(t *testing.T) {

	var (
		ctx         = context.Background()
		store, pool = setupStoreAndPool(t)
	)

	roles, err := store.GetRolesByID(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, roles)

	var roleID int32
	err = pool.QueryRow(ctx, "SELECT id FROM roles ORDER BY id LIMIT 1").Scan(&roleID)
	require.NoError(t, err)
	roles, err = store.GetRolesByID(ctx, []int32{roleID, -1})
	require.NoError(t, err)
	require.Len(t, roles, 1)
	require.Equal(t, roleID, roles[0].ID)

	var ssoID, samlID int32
	err = pool.QueryRow(ctx, "INSERT INTO sso_providers (name, slug, type) VALUES ($1, $2, $3) RETURNING id", "test-provider", "test-provider", 1).Scan(&ssoID)
	require.NoError(t, err)
	err = pool.QueryRow(ctx, "INSERT INTO saml_providers (name, sso_provider_id) VALUES ($1, $2) RETURNING id", "test-saml", ssoID).Scan(&samlID)
	require.NoError(t, err)
	providerID, err := store.GetSAMLSSOProviderID(ctx, samlID)
	require.NoError(t, err)
	require.True(t, providerID.Valid)
	require.Equal(t, ssoID, providerID.Int32)
	require.NoError(t, store.CheckSSOProvider(ctx, ssoID))
	_, err = store.GetSAMLSSOProviderID(ctx, -1)
	require.ErrorIs(t, err, database.ErrNotFound)
	require.ErrorIs(t, store.CheckSSOProvider(ctx, -1), database.ErrNotFound)
}

func TestStore_CreateUserTransactionAndAudit_Integration(t *testing.T) {

	var (
		ctx         = context.Background()
		store, pool = setupStoreAndPool(t)
	)
	var roleID int32
	require.NoError(t, pool.QueryRow(ctx, "SELECT id FROM roles ORDER BY id LIMIT 1").Scan(&roleID))
	roles, err := store.GetRolesByID(ctx, []int32{roleID})
	require.NoError(t, err)
	user, err := store.CreateUser(ctx, services.User{
		PrincipalName: "identity-test", EmailAddress: sql.NullString{String: "TEST@EXAMPLE.COM", Valid: true},
		FirstName: sql.NullString{String: "Test", Valid: true}, LastName: sql.NullString{String: "User", Valid: true},
		AllEnvironments: true, EULAAccepted: true, Roles: roles,
	})
	require.NoError(t, err)
	require.Equal(t, "test@example.com", user.EmailAddress.String)
	var count int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM users_roles WHERE user_id = $1 AND role_id = $2", user.ID.String(), roleID).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM audit_logs WHERE action = 'CreateUser' AND fields->>'principal_name' = $1 AND status IN ('intent', 'success')", user.PrincipalName).Scan(&count))
	require.Equal(t, 2, count)
	_, err = store.CreateUser(ctx, user)
	require.ErrorIs(t, err, services.ErrDuplicateUserPrincipal)
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM audit_logs WHERE action = 'CreateUser' AND fields->>'principal_name' = $1 AND status = 'failure'", user.PrincipalName).Scan(&count))
	require.Equal(t, 1, count)
	user.PrincipalName = "duplicate-email"
	_, err = store.CreateUser(ctx, user)
	require.ErrorIs(t, err, services.ErrDuplicateEmail)
	var failure string
	require.NoError(t, pool.QueryRow(ctx, "SELECT fields->>'error' FROM audit_logs WHERE action = 'CreateUser' AND fields->>'principal_name' = $1 AND status = 'failure'", user.PrincipalName).Scan(&failure))
	require.Equal(t, "duplicate user email address: <nil>", failure)
}

func TestStore_CreateUserSecretAndEnvironment_Integration(t *testing.T) {

	var (
		ctx         = context.Background()
		store, pool = setupStoreAndPool(t)
		expiration  = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	)
	user, err := store.CreateUser(ctx, services.User{
		PrincipalName: "secret-user", EmailAddress: sql.NullString{String: "UPPER@example.com", Valid: true},
		FirstName: sql.NullString{String: "", Valid: true}, LastName: sql.NullString{String: "", Valid: true},
		EULAAccepted: true, AuthSecret: &services.AuthSecret{Digest: "digest", DigestMethod: "argon2", ExpiresAt: expiration},
		EnvironmentTargetedAccessControl: []services.EnvironmentAccessControl{{EnvironmentID: "example"}},
	})
	require.NoError(t, err)
	require.Equal(t, "UPPER@example.com", user.EmailAddress.String)
	require.NotNil(t, user.AuthSecret)
	require.NotZero(t, user.AuthSecret.ID)
	require.Len(t, user.EnvironmentTargetedAccessControl, 1)
	require.Equal(t, user.ID.String(), user.EnvironmentTargetedAccessControl[0].UserID)
	var digest string
	require.NoError(t, pool.QueryRow(ctx, "SELECT digest FROM auth_secrets WHERE user_id = $1", user.ID.String()).Scan(&digest))
	require.Equal(t, "digest", digest)
	var count int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM environment_targeted_access_control WHERE user_id = $1 AND environment_id = $2", user.ID.String(), "example").Scan(&count))
	require.Equal(t, 1, count)
	require.Equal(t, 90*24*time.Hour, store.GetPasswordExpiration(ctx))
	_, err = pool.Exec(ctx, `UPDATE parameters SET value = '{"duration":"P7D"}' WHERE key = 'auth.password_expiration_window'`)
	require.NoError(t, err)
	require.Equal(t, 7*24*time.Hour, store.GetPasswordExpiration(ctx))
	_, err = store.CreateUser(ctx, services.User{PrincipalName: "rollback-user", EmailAddress: sql.NullString{String: "rollback@example.com", Valid: true}, EnvironmentTargetedAccessControl: []services.EnvironmentAccessControl{{EnvironmentID: "duplicate"}, {EnvironmentID: "duplicate"}}})
	require.Error(t, err)
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE principal_name = 'rollback-user'").Scan(&count))
	require.Zero(t, count)
}

func TestStore_CreateUserAuditStdout_Integration(t *testing.T) {
	var (
		store, pool    = setupStoreAndPool(t)
		output         bytes.Buffer
		previousLogger = slog.Default()
		actor          = model.User{PrincipalName: "audit-admin", EmailAddress: null.StringFrom("audit-admin@example.com")}
	)
	actor.ID = uuid.Must(uuid.NewV4())
	ctx := bhctx.Set(context.Background(), &bhctx.Context{
		RequestID: "create-audit-request", RequestIP: "127.0.0.1",
		AuthCtx: auth.Context{Owner: actor},
	})
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	store.ConfigureAudit(audit.NewAuditLogAdapter(pool, auth.NewIdentityResolver()), true)
	_, err := store.CreateUser(ctx, services.User{PrincipalName: "audit-created", EmailAddress: sql.NullString{String: "audit-created@example.com", Valid: true}})
	require.NoError(t, err)
	_, err = store.CreateUser(ctx, services.User{PrincipalName: "audit-created", EmailAddress: sql.NullString{String: "audit-duplicate@example.com", Valid: true}})
	require.ErrorIs(t, err, services.ErrDuplicateUserPrincipal)
	decoder := json.NewDecoder(&output)
	var commitID any
	for _, status := range []string{"intent", "success", "intent", "failure"} {
		var entry map[string]any
		require.NoError(t, decoder.Decode(&entry))
		if status == "failure" {
			require.Equal(t, "Database error", entry["msg"])
			queryText, ok := entry["query"].(string)
			require.True(t, ok)
			require.Contains(t, queryText, "INSERT INTO users")
			require.NotContains(t, queryText, "audit-created")
			entry = nil
			require.NoError(t, decoder.Decode(&entry))
		}
		require.Equal(t, "audit_log", entry["namespace"])
		require.Equal(t, "CreateUser", entry["action"])
		require.Equal(t, actor.ID.String(), entry["actor_id"])
		require.Equal(t, actor.PrincipalName, entry["actor_name"])
		require.Equal(t, actor.EmailAddress.String, entry["actor_email"])
		require.Equal(t, "create-audit-request", entry["request_id"])
		require.Equal(t, "127.0.0.1", entry["source_ip_address"])
		require.Equal(t, status, entry["status"])
		require.NotEmpty(t, entry["commit_id"])
		if status == "intent" {
			commitID = entry["commit_id"]
		} else {
			require.Equal(t, commitID, entry["commit_id"])
		}
		require.NotContains(t, entry, "audit_log", "audit attributes must remain at the top level")
		var fields map[string]any
		require.NoError(t, json.Unmarshal([]byte(entry["fields"].(string)), &fields))
		require.Equal(t, "audit-created", fields["principal_name"])
		if status == "failure" {
			require.Equal(t, "duplicate user principal name: <nil>", fields["error"])
		}
	}
	var auditCount int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE request_id = 'create-audit-request'`).Scan(&auditCount))
	require.Equal(t, 4, auditCount)
}

func newCreatedAuthToken(t *testing.T, ownerID uuid.UUID, creatorID uuid.UUID, name string) services.CreatedAuthToken {
	t.Helper()

	tokenID, err := uuid.NewV4()
	require.NoError(t, err)

	return services.CreatedAuthToken{
		AuthToken: services.AuthToken{
			ID:         tokenID,
			UserID:     uuid.NullUUID{UUID: ownerID, Valid: true},
			Name:       sql.NullString{String: name, Valid: true},
			HmacMethod: "hmac-sha2-256",
			LastAccess: time.Now().UTC(),
			ExpiresAt:  sql.NullTime{Time: time.Now().UTC().AddDate(0, 0, 30), Valid: true},
			CreatedBy:  uuid.NullUUID{UUID: creatorID, Valid: true},
		},
		Key: "secret-key-" + name,
	}
}

func countRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()

	var count int
	require.NoError(t, pool.QueryRow(ctx, query, args...).Scan(&count))
	return count
}

func TestStore_CreateAuthToken_Integration(t *testing.T) {
	t.Run("inserts the token with its key and one success audit row without the key", func(t *testing.T) {
		var (
			ctx         = context.Background()
			store, pool = setupStoreAndPool(t)
			ownerID     = seedUser(t, ctx, pool, "create-token-owner", false)
			authCtx     = authenticatedContext(ownerID)
			inputToken  = newCreatedAuthToken(t, ownerID, ownerID, "created")
			storedKey   string
			auditName   string
		)

		createdToken, err := store.CreateAuthToken(authCtx, inputToken)
		require.NoError(t, err)

		assert.Equal(t, inputToken.ID, createdToken.ID)
		assert.Equal(t, inputToken.Key, createdToken.Key)
		assert.Equal(t, inputToken.UserID, createdToken.UserID)
		assert.Equal(t, inputToken.CreatedBy, createdToken.CreatedBy)
		assert.Equal(t, "created", createdToken.Name.String)
		assert.Equal(t, "hmac-sha2-256", createdToken.HmacMethod)
		assert.WithinDuration(t, inputToken.ExpiresAt.Time, createdToken.ExpiresAt.Time, time.Millisecond)
		assert.False(t, createdToken.CreatedAt.IsZero())
		assert.Equal(t, createdToken.CreatedAt, createdToken.UpdatedAt)

		require.NoError(t, pool.QueryRow(ctx, `SELECT key FROM auth_tokens WHERE id = $1`, inputToken.ID.String()).Scan(&storedKey))
		assert.Equal(t, inputToken.Key, storedKey)

		require.NoError(t, pool.QueryRow(ctx,
			`SELECT fields->>'name' FROM audit_logs WHERE action = $1 AND status = 'success' AND fields->>'id' = $2 AND actor_id = $3`,
			string(model.AuditLogActionCreateAuthToken), inputToken.ID.String(), ownerID.String(),
		).Scan(&auditName))
		assert.Equal(t, "created", auditName)
		assert.Equal(t, 1, countRows(t, ctx, pool, `SELECT count(*) FROM audit_logs WHERE fields->>'id' = $1`, inputToken.ID.String()))
		assert.Zero(t, countRows(t, ctx, pool, `SELECT count(*) FROM audit_logs WHERE fields->>'id' = $1 AND fields ? 'key'`, inputToken.ID.String()))
	})

	t.Run("unknown owner returns ErrAuthTokenUserNotFound and writes nothing", func(t *testing.T) {
		var (
			ctx          = context.Background()
			store, pool  = setupStoreAndPool(t)
			creatorID    = seedUser(t, ctx, pool, "create-token-admin", false)
			missingOwner = uuid.Must(uuid.NewV4())
			inputToken   = newCreatedAuthToken(t, missingOwner, creatorID, "orphan")
		)

		_, err := store.CreateAuthToken(authenticatedContext(creatorID), inputToken)
		require.ErrorIs(t, err, services.ErrAuthTokenUserNotFound)

		assert.Zero(t, countRows(t, ctx, pool, `SELECT count(*) FROM auth_tokens WHERE id = $1`, inputToken.ID.String()))
		assert.Zero(t, countRows(t, ctx, pool, `SELECT count(*) FROM audit_logs WHERE fields->>'id' = $1`, inputToken.ID.String()))
	})

	t.Run("audit failure rolls back the token insert", func(t *testing.T) {
		var (
			ctx         = context.Background()
			store, pool = setupStoreAndPool(t)
			ownerID     = seedUser(t, ctx, pool, "create-token-rollback", false)
			inputToken  = newCreatedAuthToken(t, ownerID, ownerID, "rolled-back")
		)

		// No authenticated user on the context makes the audit insert fail after the token insert succeeded.
		_, err := store.CreateAuthToken(ctx, inputToken)
		require.ErrorContains(t, err, "no authenticated user on context")

		assert.Zero(t, countRows(t, ctx, pool, `SELECT count(*) FROM auth_tokens WHERE id = $1`, inputToken.ID.String()))
	})
}
