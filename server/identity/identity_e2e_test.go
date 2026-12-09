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

package identity_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gofrs/uuid"
	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peterldowns/pgtestdb"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/api/middleware"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/queries"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/cmd/api/src/test/integration/utils"
	"github.com/specterops/bloodhound/packages/go/graphschema/common"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/appcfg"
	"github.com/specterops/bloodhound/server/audit"
	"github.com/specterops/bloodhound/server/identity"
	"github.com/specterops/bloodhound/server/identity/internal/appdb"
	"github.com/specterops/bloodhound/server/identity/internal/handlers"
	"github.com/specterops/bloodhound/server/identity/internal/services"
	"github.com/specterops/bloodhound/server/internal/servertest"
	"github.com/specterops/bloodhound/server/modules"
	"github.com/specterops/dawgs/graph"
	"github.com/specterops/dawgs/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupIdentityDB creates an isolated test database with all migrations applied.
// The database is automatically closed when the test ends.
func setupIdentityDB(t *testing.T) *database.BloodhoundDB {
	t.Helper()

	var (
		ctx      = context.Background()
		connConf = pgtestdb.Custom(t, getIdentityPostgresConfig(t), pgtestdb.NoopMigrator{})
	)

	cfg, err := config.NewDefaultConnectionConfiguration(connConf.URL())
	require.NoError(t, err)

	gormDB, dbPool, err := database.OpenDatabase(cfg.Database)
	require.NoError(t, err)

	db := database.NewBloodhoundDB(gormDB, dbPool, auth.NewIdentityResolver(), cfg)
	require.NoError(t, db.Migrate(ctx))

	t.Cleanup(func() { db.Close(ctx) })

	return db
}

// getIdentityPostgresConfig reads the integration test configuration from the
// environment and returns a pgtestdb.Config for the identity e2e tests.
func getIdentityPostgresConfig(t *testing.T) pgtestdb.Config {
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

// newIdentityHandlers wires the identity store -> service -> handlers chain
// backed by the given database.
func newIdentityHandlers(db *database.BloodhoundDB) *handlers.Handlers {
	var (
		store      = appdb.NewStore(db.Pool())
		svc        = services.NewService(store, appcfg.NewConfigurationReadAdapter(db.Pool()), audit.NewAuditLogAdapter(db.Pool(), auth.NewIdentityResolver()))
		handlerSet = handlers.NewHandlersContainer(svc, auth.NewAuthorizer(nil))
	)
	return handlerSet
}

// permissionResponseEnvelope is the JSON envelope shape returned by the
// GET /api/v2/permissions/{permission_id} handler.
type permissionResponseEnvelope struct {
	Data model.Permission `json:"data"`
}

// roleResponseEnvelope is the JSON envelope shape returned by the
// GET /api/v2/roles/{role_id} handler.
type roleResponseEnvelope struct {
	Data model.Role `json:"data"`
}

// listRolesResponseEnvelope is the JSON envelope shape returned by the
// GET /api/v2/roles handler.
type listRolesResponseEnvelope struct {
	Data struct {
		Roles model.Roles `json:"roles"`
	} `json:"data"`
}

// listPermissionsResponseEnvelope is the JSON envelope shape returned by the
// GET /api/v2/permissions handler.
type listPermissionsResponseEnvelope struct {
	Data struct {
		Permissions model.Permissions `json:"permissions"`
	} `json:"data"`
}

// listUsersResponseEnvelope is the JSON envelope shape returned by the
// GET /api/v2/bloodhound-users handler.
type listUsersResponseEnvelope struct {
	Data struct {
		Users []struct {
			PrincipalName string  `json:"principal_name"`
			EmailAddress  *string `json:"email_address"`
			FirstName     *string `json:"first_name"`
		} `json:"users"`
	} `json:"data"`
}

// listUsersMinimalResponseEnvelope is the JSON envelope shape returned by the
// GET /api/v2/bloodhound-users-minimal handler.
type listUsersMinimalResponseEnvelope struct {
	Data struct {
		Users []struct {
			ID           string `json:"id"`
			EmailAddress string `json:"email_address"`
			FirstName    string `json:"first_name"`
			LastName     string `json:"last_name"`
		} `json:"users"`
	} `json:"data"`
}

// listAuthTokensResponseEnvelope is the JSON envelope shape returned by the
// GET /api/v2/tokens handler.
type listAuthTokensResponseEnvelope struct {
	Data struct {
		Tokens []struct {
			ID     uuid.UUID     `json:"id"`
			UserID uuid.NullUUID `json:"user_id"`
			Name   *string       `json:"name"`
		} `json:"tokens"`
	} `json:"data"`
}

// newListRolesHandler wires the identity slice's ListRoles handler backed by
// the given database, wrapped in the same filter and sort middleware the route
// applies in production (see routes.Register). The middleware parses and
// validates the query parameters into the BloodHound context, so this exercises
// the full request path the handler relies on.
func newListRolesHandler(db *database.BloodhoundDB) http.HandlerFunc {
	var (
		handlerSet = newIdentityHandlers(db)
		roleList   = handlers.RoleListView{}
		handler    = middleware.FilterMiddleware(roleList)(
			middleware.SortMiddleware(roleList)(http.HandlerFunc(handlerSet.ListRoles)),
		)
	)

	return handler.ServeHTTP
}

// newListPermissionsHandler wires the identity slice's ListPermissions handler
// through the production filter and sort middleware.
func newListPermissionsHandler(db *database.BloodhoundDB) http.HandlerFunc {
	var (
		handlerSet     = newIdentityHandlers(db)
		permissionList = handlers.PermissionListView{}
		handler        = middleware.FilterMiddleware(permissionList)(
			middleware.SortMiddleware(permissionList)(http.HandlerFunc(handlerSet.ListPermissions)),
		)
	)

	return handler.ServeHTTP
}

// newListUsersHandler wires the identity slice's ListUsers handler through the
// production sort and filter middleware. Sort is the outer middleware so that an
// invalid sort is rejected before filter validation.
func newListUsersHandler(db *database.BloodhoundDB) http.HandlerFunc {
	var (
		handlerSet = newIdentityHandlers(db)
		userList   = handlers.UserListView{}
		handler    = middleware.SortMiddleware(userList)(
			middleware.FilterMiddleware(userList)(http.HandlerFunc(handlerSet.ListUsers)),
		)
	)

	return handler.ServeHTTP
}

// registerIdentityRoutes registers the identity slice's production routes on the
// harness router.
func registerIdentityRoutes(routerInst *router.Router, db *database.BloodhoundDB) {
	identity.Register(routerInst, db.Pool(), identity.CreateUserDependencies{})
}

// seedUser inserts a user row directly via the pool with every non-defaulted
// column populated so the strict pgx scanners in ListUsers do not encounter
// NULLs. It returns the seeded principal name for convenience.
func seedUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, principalName string, supportAccount bool) string {
	t.Helper()

	_, err := pool.Exec(ctx,
		`INSERT INTO users (id, principal_name, first_name, last_name, email_address, last_login, is_disabled, all_environments, eula_accepted, support_account, created_at, updated_at)
		 VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), false, true, false, $5, now(), now())`,
		principalName, principalName+"-first", principalName+"-last", principalName+"@example.com", supportAccount,
	)
	require.NoError(t, err)

	return principalName
}

// lookupUserID returns the id of the user seeded with the given principal name.
func lookupUserID(t *testing.T, ctx context.Context, pool *pgxpool.Pool, principalName string) uuid.UUID {
	t.Helper()
	var (
		rawUserID string
		userID    uuid.UUID
		err       error
	)
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM users WHERE principal_name = $1`, principalName).Scan(&rawUserID))
	userID, err = uuid.FromString(rawUserID)
	require.NoError(t, err)
	return userID
}

// seedAuthToken inserts an auth token owned by the supplied user and returns its id.
func seedAuthToken(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, name string) uuid.UUID {
	t.Helper()
	tokenID, err := uuid.NewV4()
	require.NoError(t, err)
	_, err = pool.Exec(ctx,
		`INSERT INTO auth_tokens (id, user_id, name, key, hmac_method, last_access, created_by, created_at, updated_at)
                 VALUES ($1, $2, $3, 'secret-key', 'hmac-sha2-256', now(), $2, now(), now())`,
		tokenID.String(), userID.String(), name,
	)
	require.NoError(t, err)
	return tokenID
}

// userSeed describes a user row for seedUserRecord. Nil string pointers are
// inserted as NULL.
type userSeed struct {
	principalName  string
	firstName      *string
	lastName       *string
	emailAddress   *string
	isDisabled     bool
	supportAccount bool
}

// seedUserRecord inserts a user row directly via the pool and returns its ID.
func seedUserRecord(t *testing.T, ctx context.Context, pool *pgxpool.Pool, seed userSeed) string {
	t.Helper()

	var userID string

	err := pool.QueryRow(ctx,
		`INSERT INTO users (id, principal_name, first_name, last_name, email_address, last_login, is_disabled, all_environments, eula_accepted, support_account, created_at, updated_at)
		 VALUES (gen_random_uuid(), $1, $2, $3, $4, now(), $5, true, false, $6, now(), now())
		 RETURNING id::text`,
		seed.principalName, seed.firstName, seed.lastName, seed.emailAddress, seed.isDisabled, seed.supportAccount,
	).Scan(&userID)
	require.NoError(t, err)

	return userID
}

func TestIdentity_GetPermission(t *testing.T) {
	type mock struct {
		handler http.Handler
	}

	type expected struct {
		responseCode   int
		responseHeader http.Header
		assertBody     func(t *testing.T, body []byte)
	}

	type testData struct {
		name         string
		buildRequest func() *http.Request
		expected     expected
	}

	var (
		db          = setupIdentityDB(t)
		ctx         = context.Background()
		handlerSet  = newIdentityHandlers(db)
		muxRouter   = mux.NewRouter()
		permissions []services.Permission
		err         error
	)

	permissions, err = appdb.NewStore(db.Pool()).ListPermissions(ctx, params.Filters{}, params.SortItems{})
	require.NoError(t, err)
	require.NotEmpty(t, permissions, "expected migrations to seed at least one permission")
	seededPermission := permissions[0]
	muxRouter.HandleFunc("/api/v2/permissions/{permission_id}", handlerSet.GetPermission).Methods(http.MethodGet)
	testMock := mock{handler: muxRouter}

	tt := []testData{
		{
			name: "Success: seeded permission is returned - 200",
			buildRequest: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/api/v2/permissions/"+fmt.Sprintf("%d", seededPermission.ID), nil)
			},
			expected: expected{responseCode: http.StatusOK, responseHeader: http.Header{"Content-Type": []string{"application/json"}}, assertBody: func(t *testing.T, body []byte) {
				var envelope permissionResponseEnvelope
				require.NoError(t, json.Unmarshal(body, &envelope))
				assert.Equal(t, seededPermission.ID, envelope.Data.ID)
				assert.Equal(t, seededPermission.Authority, envelope.Data.Authority)
				assert.Equal(t, seededPermission.Name, envelope.Data.Name)
				assert.True(t, seededPermission.CreatedAt.Equal(envelope.Data.CreatedAt), "created_at should match the seeded permission")
				assert.True(t, seededPermission.UpdatedAt.Equal(envelope.Data.UpdatedAt), "updated_at should match the seeded permission")
				assert.Equal(t, seededPermission.DeletedAt.Valid, envelope.Data.DeletedAt.Valid, "deleted_at validity should match the seeded permission")
			}},
		},
		{name: "Error: permission does not exist - 404", buildRequest: func() *http.Request { return httptest.NewRequest(http.MethodGet, "/api/v2/permissions/99999999", nil) }, expected: expected{responseCode: http.StatusNotFound, responseHeader: http.Header{"Content-Type": []string{"application/json"}}}},
		{name: "Error: permission ID is malformed - 400", buildRequest: func() *http.Request {
			return httptest.NewRequest(http.MethodGet, "/api/v2/permissions/not-an-int", nil)
		}, expected: expected{responseCode: http.StatusBadRequest, responseHeader: http.Header{"Content-Type": []string{"application/json"}}}},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			recorder := httptest.NewRecorder()
			testMock.handler.ServeHTTP(recorder, testCase.buildRequest())

			assert.Equal(t, testCase.expected.responseCode, recorder.Code)
			assert.Equal(t, testCase.expected.responseHeader, recorder.Result().Header)
			if testCase.expected.assertBody != nil {
				testCase.expected.assertBody(t, recorder.Body.Bytes())
			}
		})
	}
}

func TestIdentity_GetRole(t *testing.T) {
	type mock struct {
		handler http.Handler
	}

	type expected struct {
		responseCode   int
		responseHeader http.Header
		assertBody     func(t *testing.T, body []byte)
	}

	type testData struct {
		name         string
		buildRequest func() *http.Request
		expected     expected
	}

	var (
		db         = setupIdentityDB(t)
		ctx        = context.Background()
		handlerSet = newIdentityHandlers(db)
		muxRouter  = mux.NewRouter()
		roles      model.Roles
		err        error
	)

	roles, err = db.GetAllRoles(ctx, "", model.SQLFilter{})
	require.NoError(t, err)
	require.NotEmpty(t, roles, "expected migrations to seed at least one role")
	seededRole := roles[0]
	muxRouter.HandleFunc("/api/v2/roles/{role_id}", handlerSet.GetRole).Methods(http.MethodGet)
	testMock := mock{handler: muxRouter}

	tt := []testData{
		{
			name: "Success: seeded role is returned - 200",
			buildRequest: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/api/v2/roles/"+fmt.Sprintf("%d", seededRole.ID), nil)
			},
			expected: expected{responseCode: http.StatusOK, responseHeader: http.Header{"Content-Type": []string{"application/json"}}, assertBody: func(t *testing.T, body []byte) {
				var envelope roleResponseEnvelope
				require.NoError(t, json.Unmarshal(body, &envelope))
				assert.Equal(t, seededRole.ID, envelope.Data.ID)
				assert.Equal(t, seededRole.Name, envelope.Data.Name)
				assert.NotEmpty(t, envelope.Data.Permissions, "expected the role to preload its permissions")
				assert.True(t, seededRole.CreatedAt.Equal(envelope.Data.CreatedAt), "created_at should match the seeded role")
				assert.True(t, seededRole.UpdatedAt.Equal(envelope.Data.UpdatedAt), "updated_at should match the seeded role")
				assert.Equal(t, seededRole.DeletedAt.Valid, envelope.Data.DeletedAt.Valid, "deleted_at validity should match the seeded role")
			}},
		},
		{name: "Error: role does not exist - 404", buildRequest: func() *http.Request { return httptest.NewRequest(http.MethodGet, "/api/v2/roles/99999999", nil) }, expected: expected{responseCode: http.StatusNotFound, responseHeader: http.Header{"Content-Type": []string{"application/json"}}}},
		{name: "Error: role ID is malformed - 400", buildRequest: func() *http.Request { return httptest.NewRequest(http.MethodGet, "/api/v2/roles/not-an-int", nil) }, expected: expected{responseCode: http.StatusBadRequest, responseHeader: http.Header{"Content-Type": []string{"application/json"}}}},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			recorder := httptest.NewRecorder()
			testMock.handler.ServeHTTP(recorder, testCase.buildRequest())

			assert.Equal(t, testCase.expected.responseCode, recorder.Code)
			assert.Equal(t, testCase.expected.responseHeader, recorder.Result().Header)
			if testCase.expected.assertBody != nil {
				testCase.expected.assertBody(t, recorder.Body.Bytes())
			}
		})
	}
}

func TestIdentity_ListRoles(t *testing.T) {
	type mock struct {
		handler http.Handler
	}

	type expected struct {
		responseCode   int
		responseHeader http.Header
		assertBody     func(t *testing.T, body []byte)
	}

	type testData struct {
		name         string
		buildRequest func(t *testing.T) *http.Request
		expected     expected
	}

	var (
		db      = setupIdentityDB(t)
		ctx     = context.Background()
		handler = newListRolesHandler(db)
		roles   model.Roles
		err     error
	)

	roles, err = db.GetAllRoles(ctx, "name", model.SQLFilter{})
	require.NoError(t, err)
	require.NotEmpty(t, roles, "expected migrations to seed at least one role")
	seededRole := roles[0]
	testMock := mock{handler: http.HandlerFunc(handler)}

	newRequest := func(t *testing.T, query url.Values) *http.Request {
		t.Helper()
		reqCtx := context.WithValue(ctx, bhctx.ValueKey, &bhctx.Context{})
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "/api/v2/roles", nil)
		require.NoError(t, err)
		req.URL.RawQuery = query.Encode()
		return req
	}

	tt := []testData{
		{name: "Success: all seeded roles are returned - 200", buildRequest: func(t *testing.T) *http.Request { return newRequest(t, url.Values{}) }, expected: expected{responseCode: http.StatusOK, responseHeader: http.Header{"Content-Type": []string{"application/json"}}, assertBody: func(t *testing.T, body []byte) {
			var envelope listRolesResponseEnvelope
			require.NoError(t, json.Unmarshal(body, &envelope))
			require.Len(t, envelope.Data.Roles, len(roles))
			assert.NotEmpty(t, envelope.Data.Roles[0].Permissions, "expected roles to preload their permissions")
		}}},
		{name: "Success: roles are sorted by name - 200", buildRequest: func(t *testing.T) *http.Request { return newRequest(t, url.Values{"sort_by": {"name"}}) }, expected: expected{responseCode: http.StatusOK, responseHeader: http.Header{"Content-Type": []string{"application/json"}}, assertBody: func(t *testing.T, body []byte) {
			var envelope listRolesResponseEnvelope
			require.NoError(t, json.Unmarshal(body, &envelope))
			require.Len(t, envelope.Data.Roles, len(roles))
			for i := 1; i < len(envelope.Data.Roles); i++ {
				assert.LessOrEqual(t, envelope.Data.Roles[i-1].Name, envelope.Data.Roles[i].Name, "roles should be sorted by name ascending")
			}
		}}},
		{name: "Success: roles are filtered by name - 200", buildRequest: func(t *testing.T) *http.Request { return newRequest(t, url.Values{"name": {"eq:" + seededRole.Name}}) }, expected: expected{responseCode: http.StatusOK, responseHeader: http.Header{"Content-Type": []string{"application/json"}}, assertBody: func(t *testing.T, body []byte) {
			var envelope listRolesResponseEnvelope
			require.NoError(t, json.Unmarshal(body, &envelope))
			require.Len(t, envelope.Data.Roles, 1)
			assert.Equal(t, seededRole.Name, envelope.Data.Roles[0].Name)
		}}},
		{name: "Error: sort column is not supported - 400", buildRequest: func(t *testing.T) *http.Request { return newRequest(t, url.Values{"sort_by": {"invalidColumn"}}) }, expected: expected{responseCode: http.StatusBadRequest, responseHeader: http.Header{"Content-Type": []string{"application/json"}}, assertBody: func(t *testing.T, body []byte) { assert.Contains(t, string(body), api.ErrorResponseDetailsNotSortable) }}},
		{name: "Error: filter column is not supported - 400", buildRequest: func(t *testing.T) *http.Request { return newRequest(t, url.Values{"foo": {"eq:bar"}}) }, expected: expected{responseCode: http.StatusBadRequest, responseHeader: http.Header{"Content-Type": []string{"application/json"}}, assertBody: func(t *testing.T, body []byte) {
			assert.Contains(t, string(body), api.ErrorResponseDetailsColumnNotFilterable)
		}}},
		{name: "Error: filter predicate is malformed - 400", buildRequest: func(t *testing.T) *http.Request { return newRequest(t, url.Values{"name": {"invalidPredicate:foo"}}) }, expected: expected{responseCode: http.StatusBadRequest, responseHeader: http.Header{"Content-Type": []string{"application/json"}}, assertBody: func(t *testing.T, body []byte) {
			assert.Contains(t, string(body), api.ErrorResponseDetailsBadQueryParameterFilters)
		}}},
		{name: "Error: filter predicate is not supported - 400", buildRequest: func(t *testing.T) *http.Request { return newRequest(t, url.Values{"name": {"gt:0"}}) }, expected: expected{responseCode: http.StatusBadRequest, responseHeader: http.Header{"Content-Type": []string{"application/json"}}, assertBody: func(t *testing.T, body []byte) {
			assert.Contains(t, string(body), api.ErrorResponseDetailsFilterPredicateNotSupported)
		}}},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			recorder := httptest.NewRecorder()
			testMock.handler.ServeHTTP(recorder, testCase.buildRequest(t))
			assert.Equal(t, testCase.expected.responseCode, recorder.Code)
			assert.Equal(t, testCase.expected.responseHeader, recorder.Result().Header)
			if testCase.expected.assertBody != nil {
				testCase.expected.assertBody(t, recorder.Body.Bytes())
			}
		})
	}
}

func TestIdentity_ListPermissions(t *testing.T) {
	type mock struct {
		handler http.Handler
	}

	type expected struct {
		responseCode   int
		responseHeader http.Header
		assertBody     func(t *testing.T, body []byte)
	}

	type testData struct {
		name         string
		buildRequest func(t *testing.T) *http.Request
		expected     expected
	}

	var (
		db          = setupIdentityDB(t)
		ctx         = context.Background()
		handler     = newListPermissionsHandler(db)
		permissions []services.Permission
		err         error
	)

	permissions, err = appdb.NewStore(db.Pool()).ListPermissions(ctx, params.Filters{}, params.SortItems{{Field: "name", Direction: params.Ascending}})
	require.NoError(t, err)
	require.NotEmpty(t, permissions, "expected migrations to seed at least one permission")
	seededPermission := permissions[0]
	testMock := mock{handler: http.HandlerFunc(handler)}

	newRequest := func(t *testing.T, query url.Values) *http.Request {
		t.Helper()
		reqCtx := context.WithValue(ctx, bhctx.ValueKey, &bhctx.Context{})
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "/api/v2/permissions", nil)
		require.NoError(t, err)
		req.URL.RawQuery = query.Encode()
		return req
	}

	tt := []testData{
		{
			name: "Success: all seeded permissions are returned - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					var envelope listPermissionsResponseEnvelope
					require.NoError(t, json.Unmarshal(body, &envelope))
					assert.Len(t, envelope.Data.Permissions, len(permissions))
				},
			},
		},
		{
			name: "Success: permissions are sorted by name - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"name"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					var envelope listPermissionsResponseEnvelope
					require.NoError(t, json.Unmarshal(body, &envelope))
					require.Len(t, envelope.Data.Permissions, len(permissions))
					for i := 1; i < len(envelope.Data.Permissions); i++ {
						assert.LessOrEqual(t, envelope.Data.Permissions[i-1].Name, envelope.Data.Permissions[i].Name, "permissions should be sorted by name ascending")
					}
				},
			},
		},
		{
			name: "Success: permissions are filtered by authority - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"authority": {"eq:" + seededPermission.Authority}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					var envelope listPermissionsResponseEnvelope
					require.NoError(t, json.Unmarshal(body, &envelope))
					require.NotEmpty(t, envelope.Data.Permissions)
					for _, permission := range envelope.Data.Permissions {
						assert.Equal(t, seededPermission.Authority, permission.Authority)
					}
				},
			},
		},
		{
			name: "Success: no permissions match - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"name": {"eq:does-not-exist"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					var envelope listPermissionsResponseEnvelope
					require.NoError(t, json.Unmarshal(body, &envelope))
					assert.Empty(t, envelope.Data.Permissions)
				},
			},
		},
		{
			name: "Error: sort column is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"invalidColumn"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsNotSortable)
				},
			},
		},
		{
			name: "Error: filter column is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"foo": {"eq:bar"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsColumnNotFilterable)
				},
			},
		},
		{
			name: "Error: filter predicate is malformed - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"name": {"invalidPredicate:foo"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsBadQueryParameterFilters)
				},
			},
		},
		{
			name: "Error: filter predicate is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"authority": {"gt:app"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsFilterPredicateNotSupported)
				},
			},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			recorder := httptest.NewRecorder()
			testMock.handler.ServeHTTP(recorder, testCase.buildRequest(t))

			assert.Equal(t, testCase.expected.responseCode, recorder.Code)
			assert.Equal(t, testCase.expected.responseHeader, recorder.Result().Header)
			if testCase.expected.assertBody != nil {
				testCase.expected.assertBody(t, recorder.Body.Bytes())
			}
		})
	}
}

func TestIdentity_ListUsers(t *testing.T) {
	type mock struct {
		handler http.Handler
	}

	type expected struct {
		responseCode   int
		responseHeader http.Header
		assertBody     func(t *testing.T, body []byte)
	}

	type testData struct {
		name         string
		buildRequest func(t *testing.T) *http.Request
		expected     expected
	}

	var (
		db      = setupIdentityDB(t)
		ctx     = context.Background()
		handler = newListUsersHandler(db)
	)

	userA := seedUser(t, ctx, db.Pool(), "user-a", false)
	userB := seedUser(t, ctx, db.Pool(), "user-b", false)
	supportUser := seedUser(t, ctx, db.Pool(), "support", true)

	testMock := mock{handler: http.HandlerFunc(handler)}

	newRequest := func(t *testing.T, query url.Values) *http.Request {
		t.Helper()
		reqCtx := context.WithValue(ctx, bhctx.ValueKey, &bhctx.Context{})
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "/api/v2/bloodhound-users", nil)
		require.NoError(t, err)
		req.URL.RawQuery = query.Encode()
		return req
	}

	principalsIn := func(envelope listUsersResponseEnvelope) []string {
		names := make([]string, 0, len(envelope.Data.Users))
		for _, user := range envelope.Data.Users {
			names = append(names, user.PrincipalName)
		}
		return names
	}

	tt := []testData{
		{
			name: "Success: regular users are returned and support accounts excluded - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					var envelope listUsersResponseEnvelope
					require.NoError(t, json.Unmarshal(body, &envelope))

					names := principalsIn(envelope)
					assert.Contains(t, names, userA)
					assert.Contains(t, names, userB)
					assert.NotContains(t, names, supportUser, "support accounts must be excluded from the list")
				},
			},
		},
		{
			name: "Success: users are sorted by principal_name - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"principal_name"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					var envelope listUsersResponseEnvelope
					require.NoError(t, json.Unmarshal(body, &envelope))
					for i := 1; i < len(envelope.Data.Users); i++ {
						assert.LessOrEqual(t, envelope.Data.Users[i-1].PrincipalName, envelope.Data.Users[i].PrincipalName, "users should be sorted by principal_name ascending")
					}
				},
			},
		},
		{
			name: "Success: users are filtered by email_address - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"email_address": {"eq:" + userA + "@example.com"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					var envelope listUsersResponseEnvelope
					require.NoError(t, json.Unmarshal(body, &envelope))
					require.Len(t, envelope.Data.Users, 1)
					assert.Equal(t, userA, envelope.Data.Users[0].PrincipalName)
				},
			},
		},
		{
			name: "Error: sort column is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"invalidColumn"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsNotSortable)
				},
			},
		},
		{
			name: "Error: deleted_at sort column is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"deleted_at"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsNotSortable)
				},
			},
		},
		{
			name: "Error: filter column is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"foo": {"eq:bar"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsColumnNotFilterable)
				},
			},
		},
		{
			name: "Error: filter predicate is malformed - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"email_address": {"invalidPredicate:foo"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsBadQueryParameterFilters)
				},
			},
		},
		{
			name: "Error: filter predicate is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"first_name": {"gt:0"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsFilterPredicateNotSupported)
				},
			},
		},
		{
			name: "Error: sort error takes precedence over filter error - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"invalidColumn"}, "foo": {"eq:bar"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsNotSortable)
					assert.NotContains(t, string(body), api.ErrorResponseDetailsColumnNotFilterable)
				},
			},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {

			recorder := httptest.NewRecorder()
			testMock.handler.ServeHTTP(recorder, testCase.buildRequest(t))

			assert.Equal(t, testCase.expected.responseCode, recorder.Code)
			assert.Equal(t, testCase.expected.responseHeader, recorder.Result().Header)
			if testCase.expected.assertBody != nil {
				testCase.expected.assertBody(t, recorder.Body.Bytes())
			}
		})
	}
}

func TestIdentity_ListActiveUsersMinimal(t *testing.T) {
	type expected struct {
		responseCode   int
		responseHeader http.Header
		assertBody     func(t *testing.T, body []byte)
	}

	type testData struct {
		name         string
		buildRequest func(t *testing.T) *http.Request
		expected     expected
	}

	var (
		ctx     = context.Background()
		harness = servertest.NewHarness(t, registerIdentityRoutes)
		db      = harness.DB
		server  = harness.Server
		token   = servertest.MintJWT(t, ctx, db, harness.Auther, model.User{
			PrincipalName: "test-user",
			FirstName:     null.StringFrom("Test"),
			EmailAddress:  null.StringFrom("test-user@example.com"),
			EULAAccepted:  true,
			Roles:         model.Roles{servertest.AdminRole(t, ctx, db)},
		})
		noPermissionsToken = servertest.MintJWT(t, ctx, db, harness.Auther, model.User{
			PrincipalName: "no-permissions",
			FirstName:     null.StringFrom("Nora"),
			EmailAddress:  null.StringFrom("no-permissions@example.com"),
			EULAAccepted:  true,
		})
		testUser          model.User
		noPermissionsUser model.User
		err               error
	)

	testUser, err = db.LookupUser(ctx, "test-user")
	require.NoError(t, err)
	noPermissionsUser, err = db.LookupUser(ctx, "no-permissions")
	require.NoError(t, err)

	// Seed active users, one active user with NULL name and email columns, and
	// a disabled user and a support account that must never be returned.
	var (
		testUserID          = testUser.ID.String()
		noPermissionsUserID = noPermissionsUser.ID.String()
		aliceID             = seedUserRecord(t, ctx, db.Pool(), userSeed{principalName: "alice", firstName: new("Alice"), lastName: new("Anderson"), emailAddress: new("alice@example.com")})
		bobID               = seedUserRecord(t, ctx, db.Pool(), userSeed{principalName: "bob", firstName: new("Bob"), lastName: new("Brown"), emailAddress: new("bob@example.com")})
		carolID             = seedUserRecord(t, ctx, db.Pool(), userSeed{principalName: "carol", firstName: new("Carol"), lastName: new("Clark"), emailAddress: new("carol@example.com")})
		nullDetailsID       = seedUserRecord(t, ctx, db.Pool(), userSeed{principalName: "null-details"})
	)
	seedUserRecord(t, ctx, db.Pool(), userSeed{principalName: "dave", firstName: new("Dave"), lastName: new("Davis"), emailAddress: new("dave@example.com"), isDisabled: true})
	seedUserRecord(t, ctx, db.Pool(), userSeed{principalName: "support", firstName: new("Support"), lastName: new("Account"), emailAddress: new("support@example.com"), supportAccount: true})

	newRequestWithToken := func(t *testing.T, bearerToken string, query url.Values) *http.Request {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/bloodhound-users-minimal", nil)
		require.NoError(t, err)
		req.URL.RawQuery = query.Encode()
		if bearerToken != "" {
			req.Header.Set("Authorization", "Bearer "+bearerToken)
		}
		return req
	}

	newRequest := func(t *testing.T, query url.Values) *http.Request {
		t.Helper()
		return newRequestWithToken(t, token, query)
	}

	assertUserIDs := func(expectedIDs ...string) func(t *testing.T, body []byte) {
		return func(t *testing.T, body []byte) {
			var envelope listUsersMinimalResponseEnvelope
			require.NoError(t, json.Unmarshal(body, &envelope))

			actualIDs := make([]string, 0, len(envelope.Data.Users))
			for _, user := range envelope.Data.Users {
				actualIDs = append(actualIDs, user.ID)
			}
			assert.Equal(t, expectedIDs, actualIDs)
		}
	}

	tt := []testData{
		{
			name: "Error: no authentication token is provided - 401",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequestWithToken(t, "", url.Values{})
			},
			expected: expected{
				responseCode:   http.StatusUnauthorized,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
			},
		},
		{
			name: "Error: an invalid authentication token is provided - 401",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequestWithToken(t, "invalid-token-that-is-not-valid", url.Values{})
			},
			expected: expected{
				responseCode:   http.StatusUnauthorized,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
			},
		},
		{
			name: "Error: user lacks the auth:ReadUsersMinimal permission - 403",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequestWithToken(t, noPermissionsToken, url.Values{})
			},
			expected: expected{
				responseCode:   http.StatusForbidden,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
			},
		},
		{
			name: "Success: active users are returned sorted by email_address with disabled and support accounts excluded - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody:     assertUserIDs(aliceID, bobID, carolID, noPermissionsUserID, testUserID, nullDetailsID),
			},
		},
		{
			name: "Success: users expose only minimal fields and NULL columns render as empty strings - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					var envelope struct {
						Data struct {
							Users []map[string]any `json:"users"`
						} `json:"data"`
					}
					require.NoError(t, json.Unmarshal(body, &envelope))
					require.Len(t, envelope.Data.Users, 6)

					for _, user := range envelope.Data.Users {
						assert.ElementsMatch(t, []string{"id", "email_address", "first_name", "last_name"}, slices.Collect(maps.Keys(user)))
					}

					assert.Equal(t, map[string]any{"id": aliceID, "email_address": "alice@example.com", "first_name": "Alice", "last_name": "Anderson"}, envelope.Data.Users[0])
					assert.Equal(t, map[string]any{"id": nullDetailsID, "email_address": "", "first_name": "", "last_name": ""}, envelope.Data.Users[5])
				},
			},
		},
		{
			name: "Success: users are sorted by first_name descending - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"-first_name"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody:     assertUserIDs(nullDetailsID, testUserID, noPermissionsUserID, carolID, bobID, aliceID),
			},
		},
		{
			name: "Success: users tied on the requested sort column are ordered by email_address - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"last_name"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody:     assertUserIDs(aliceID, bobID, carolID, noPermissionsUserID, testUserID, nullDetailsID),
			},
		},
		{
			name: "Success: users are filtered by email_address eq - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"email_address": {"eq:bob@example.com"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody:     assertUserIDs(bobID),
			},
		},
		{
			name: "Success: users are filtered by email_address neq and NULL emails are excluded - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"email_address": {"neq:alice@example.com"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody:     assertUserIDs(bobID, carolID, noPermissionsUserID, testUserID),
			},
		},
		{
			name: "Success: users are filtered by first_name ~eq case-insensitively - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"first_name": {"~eq:aL"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody:     assertUserIDs(aliceID),
			},
		},
		{
			name: "Success: users are filtered by id - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"id": {"eq:" + carolID}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody:     assertUserIDs(carolID),
			},
		},
		{
			name: "Success: filtering on a disabled user returns an empty list - 200",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"email_address": {"eq:dave@example.com"}})
			},
			expected: expected{
				responseCode:   http.StatusOK,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), `"users":[]`)
				},
			},
		},
		{
			name: "Error: sort column is empty - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {""}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseEmptySortParameter)
				},
			},
		},
		{
			name: "Error: sort column is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"invalidColumn"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsNotSortable+": invalidColumn")
				},
			},
		},
		{
			name: "Error: filter column is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"foo": {"eq:bar"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsColumnNotFilterable)
				},
			},
		},
		{
			name: "Error: filter predicate is malformed - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"email_address": {"invalidPredicate:foo"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsBadQueryParameterFilters)
				},
			},
		},
		{
			name: "Error: filter predicate is not supported - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"id": {"~eq:foo"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsFilterPredicateNotSupported)
				},
			},
		},
		{
			name: "Error: sort error takes precedence over filter error - 400",
			buildRequest: func(t *testing.T) *http.Request {
				return newRequest(t, url.Values{"sort_by": {"invalidColumn"}, "foo": {"eq:bar"}})
			},
			expected: expected{
				responseCode:   http.StatusBadRequest,
				responseHeader: http.Header{"Content-Type": []string{"application/json"}},
				assertBody: func(t *testing.T, body []byte) {
					assert.Contains(t, string(body), api.ErrorResponseDetailsNotSortable)
					assert.NotContains(t, string(body), api.ErrorResponseDetailsColumnNotFilterable)
				},
			},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			resp, err := http.DefaultClient.Do(testCase.buildRequest(t))
			require.NoError(t, err)
			defer resp.Body.Close()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)

			assert.Equal(t, testCase.expected.responseCode, resp.StatusCode)
			for headerName := range testCase.expected.responseHeader {
				assert.Equal(t, testCase.expected.responseHeader.Get(headerName), resp.Header.Get(headerName))
			}
			if testCase.expected.assertBody != nil {
				testCase.expected.assertBody(t, body)
			}
		})
	}
}

type createUserGraph struct {
	queries.Graph
}

func (s createUserGraph) GetFilteredAndSortedNodes(_ query.SortItems, _ graph.Criteria) ([]*graph.Node, error) {
	return []*graph.Node{graph.NewNode(1, graph.AsProperties(map[string]any{common.ObjectID.String(): "test-environment"}))}, nil
}

func TestIdentity_CreateUser(t *testing.T) {

	var (
		ctx     = t.Context()
		cfg     = config.Configuration{Crypto: config.CryptoConfiguration{Argon2: config.Argon2Configuration{MemoryKibibytes: 64, NumIterations: 1, NumThreads: 1}}}
		harness = servertest.NewHarness(t, func(routerInst *router.Router, databaseInterface *database.BloodhoundDB) {
			modules.Register(modules.Deps{
				Router: routerInst, Pool: databaseInterface.Pool(), Graph: &graph.DatabaseSwitch{},
				Config: cfg, GraphQuery: createUserGraph{},
				DogTags:                 dogtags.NewTestService(dogtags.TestOverrides{Bools: map[dogtags.BoolDogTag]bool{dogtags.ETAC_ENABLED: true}}),
				ConfigUpdateSideEffects: databaseInterface,
				IdentityResolver:        auth.NewIdentityResolver(),
				RateLimitMiddleware:     func() mux.MiddlewareFunc { return middleware.DefaultRateLimitMiddleware(databaseInterface) },
			})
		})
		adminRole  = servertest.AdminRole(t, ctx, harness.DB)
		adminToken = servertest.MintJWT(t, ctx, harness.DB, harness.Auther, model.User{
			PrincipalName: "create-admin", EmailAddress: null.StringFrom("create-admin@example.com"), Roles: model.Roles{adminRole}, EULAAccepted: true,
		})
		readerToken = servertest.MintJWT(t, ctx, harness.DB, harness.Auther, model.User{
			PrincipalName: "create-reader", EmailAddress: null.StringFrom("create-reader@example.com"), EULAAccepted: true,
		})
	)

	post := func(t *testing.T, token, body string, status int) []byte {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.Server.URL+"/api/v2/bloodhound-users", strings.NewReader(body))
		require.NoError(t, err)
		request.Header.Set("Content-Type", "application/json")
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response, err := harness.Server.Client().Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		encoded, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		require.Equal(t, status, response.StatusCode, string(encoded))
		return encoded
	}

	for _, testCase := range []struct {
		name, token, body string
		status            int
	}{
		{"Error: unauthenticated - 401", "", `{}`, http.StatusUnauthorized},
		{"Error: invalid token - 401", "invalid-token", `{}`, http.StatusUnauthorized},
		{"Error: insufficient permission - 403", readerToken, `{}`, http.StatusForbidden},
		{"Error: malformed JSON - 400", adminToken, `{`, http.StatusBadRequest},
		{"Error: multiple roles - 400", adminToken, `{"roles":[1,2]}`, http.StatusBadRequest},
		{"Error: weak password - 400", adminToken, `{"secret":"weak"}`, http.StatusBadRequest},
		{"Error: malformed SAML provider - 400", adminToken, `{"saml_provider_id":"invalid"}`, http.StatusBadRequest},
		{"Error: missing SAML provider - 404", adminToken, `{"saml_provider_id":"-1"}`, http.StatusNotFound},
		{"Error: missing SSO provider - 404", adminToken, `{"sso_provider_id":-1}`, http.StatusNotFound},
		{"Error: unknown environment - 400", adminToken, `{"environment_targeted_access_control":{"environments":[{"environment_id":"missing"}]}}`, http.StatusBadRequest},
		{"Error: conflicting ETAC options - 400", adminToken, `{"all_environments":true,"environment_targeted_access_control":{"environments":[{"environment_id":"test-environment"}]}}`, http.StatusBadRequest},
		{"Error: restricted administrator - 400", adminToken, fmt.Sprintf(`{"roles":[%d],"all_environments":false}`, adminRole.ID), http.StatusBadRequest},
	} {
		t.Run(testCase.name, func(t *testing.T) {

			post(t, testCase.token, testCase.body, testCase.status)
		})
	}

	_, err := harness.DB.Pool().Exec(ctx, `UPDATE parameters SET value = '{"duration":"P7D"}' WHERE key = 'auth.password_expiration_window'`)
	require.NoError(t, err)
	for _, reset := range []bool{false, true} {
		t.Run(fmt.Sprintf("Success: password reset=%t - 200", reset), func(t *testing.T) {

			var (
				principal = fmt.Sprintf("password-reset-%t", reset)
				body      = fmt.Sprintf(`{"principal":%q,"email_address":%q,"first_name":"First","last_name":"Last","secret":"ValidPassword123!","needs_password_reset":%t,"roles":[%d],"is_disabled":true}`, principal, principal+"@example.com", reset, adminRole.ID)
				envelope  struct {
					Data struct {
						model.User
						EnvironmentTargetedAccessControl json.RawMessage `json:"environment_targeted_access_control"`
					} `json:"data"`
				}
			)
			require.NoError(t, json.Unmarshal(post(t, adminToken, body, http.StatusOK), &envelope))
			require.JSONEq(t, "[]", string(envelope.Data.EnvironmentTargetedAccessControl))
			stored, err := harness.DB.GetUser(ctx, envelope.Data.ID)
			require.NoError(t, err)
			require.True(t, stored.EULAAccepted)
			require.True(t, stored.AllEnvironments)
			require.False(t, stored.IsDisabled, "creation ignores is_disabled")
			require.Equal(t, "First", stored.FirstName.String)
			require.Len(t, stored.Roles, 1)
			require.Equal(t, adminRole.ID, stored.Roles[0].ID)
			require.NotNil(t, stored.AuthSecret)
			require.NotNil(t, envelope.Data.AuthSecret)
			require.NotZero(t, envelope.Data.AuthSecret.ID)
			digest, err := cfg.Crypto.Argon2.NewDigester().ParseDigest(stored.AuthSecret.Digest)
			require.NoError(t, err)
			require.True(t, digest.Validate("ValidPassword123!"))
			if reset {
				require.True(t, stored.AuthSecret.ExpiresAt.IsZero())
			} else {
				require.WithinDuration(t, time.Now().Add(7*24*time.Hour), stored.AuthSecret.ExpiresAt, time.Minute)
			}
			require.Empty(t, envelope.Data.AuthSecret.Digest)
			post(t, adminToken, body, http.StatusConflict)
			post(t, adminToken, fmt.Sprintf(`{"principal":%q,"email_address":%q}`, principal+"-duplicate-email", principal+"@example.com"), http.StatusConflict)
		})
	}

	t.Run("Success: environment access is persisted - 200", func(t *testing.T) {

		var envelope struct {
			Data model.User `json:"data"`
		}
		require.NoError(t, json.Unmarshal(post(t, adminToken, `{"principal":"etac-user","email_address":"etac@example.com","environment_targeted_access_control":{"environments":[{"environment_id":"test-environment"}]}}`, http.StatusOK), &envelope))
		stored, err := harness.DB.GetUser(ctx, envelope.Data.ID)
		require.NoError(t, err)
		require.False(t, stored.AllEnvironments)
		require.Len(t, stored.EnvironmentTargetedAccessControl, 1)
		require.Equal(t, stored.ID.String(), stored.EnvironmentTargetedAccessControl[0].UserID)
	})

	t.Run("provider lookup", func(t *testing.T) {

		var ssoID, samlID int32
		require.NoError(t, harness.DB.Pool().QueryRow(ctx, `INSERT INTO sso_providers (name, slug, type) VALUES ('create-provider','create-provider',1) RETURNING id`).Scan(&ssoID))
		require.NoError(t, harness.DB.Pool().QueryRow(ctx, `INSERT INTO saml_providers (name, sso_provider_id) VALUES ('create-saml',$1) RETURNING id`, ssoID).Scan(&samlID))
		for _, testCase := range []struct {
			name      string
			principal string
			provider  string
		}{
			{"Success: direct SSO provider - 200", "sso-user", fmt.Sprintf(`"sso_provider_id":%d`, ssoID)},
			{"Success: SAML provider takes precedence - 200", "saml-user", fmt.Sprintf(`"saml_provider_id":"%d","sso_provider_id":-1`, samlID)},
		} {
			t.Run(testCase.name, func(t *testing.T) {

				var envelope struct {
					Data model.User `json:"data"`
				}
				body := fmt.Sprintf(`{"principal":%q,"email_address":%q,%s}`, testCase.principal, strings.ToUpper(testCase.principal)+"@EXAMPLE.COM", testCase.provider)
				require.NoError(t, json.Unmarshal(post(t, adminToken, body, http.StatusOK), &envelope))
				require.True(t, envelope.Data.SSOProviderID.Valid)
				require.Equal(t, ssoID, envelope.Data.SSOProviderID.Int32)
				require.Equal(t, testCase.principal+"@example.com", envelope.Data.EmailAddress.String)
				require.Nil(t, envelope.Data.AuthSecret)
			})
		}
	})
}

func TestIdentity_ListAuthTokens(t *testing.T) {
	type expected struct {
		responseCode int
		assertBody   func(t *testing.T, body []byte)
	}
	type testData struct {
		name     string
		owner    any
		query    url.Values
		expected expected
	}

	var (
		db                = setupIdentityDB(t)
		ctx               = context.Background()
		pool              = db.Pool()
		permissions       = auth.Permissions()
		routerInst        = router.NewRouter(config.Configuration{}, auth.NewAuthorizer(nil), "")
		adminID           = lookupUserID(t, ctx, pool, seedUser(t, ctx, pool, "tokens-admin", false))
		ownerID           = lookupUserID(t, ctx, pool, seedUser(t, ctx, pool, "tokens-owner", false))
		otherID           = lookupUserID(t, ctx, pool, seedUser(t, ctx, pool, "tokens-other", false))
		alphaTokenID      = seedAuthToken(t, ctx, pool, ownerID, "alpha-token")
		zuluTokenID       = seedAuthToken(t, ctx, pool, ownerID, "zulu-token")
		otherTokenID      = seedAuthToken(t, ctx, pool, otherID, "other-token")
		adminUser         = model.User{Unique: model.Unique{ID: adminID}, Roles: model.Roles{{Permissions: model.Permissions{permissions.AuthCreateToken, permissions.AuthManageSelf, permissions.AuthManageUsers}}}}
		ownerUser         = model.User{Unique: model.Unique{ID: ownerID}, Roles: model.Roles{{Permissions: model.Permissions{permissions.AuthCreateToken, permissions.AuthManageSelf}}}}
		noCreateTokenUser = model.User{Unique: model.Unique{ID: ownerID}, Roles: model.Roles{{Permissions: model.Permissions{permissions.AuthManageSelf}}}}
		noManageSelfUser  = model.User{Unique: model.Unique{ID: ownerID}, Roles: model.Roles{{Permissions: model.Permissions{permissions.AuthCreateToken}}}}
	)
	identity.Register(&routerInst, pool, identity.CreateUserDependencies{})
	handler := routerInst.Handler()
	tokenIDsIn := func(t *testing.T, body []byte) []uuid.UUID {
		t.Helper()
		var envelope listAuthTokensResponseEnvelope
		require.NoError(t, json.Unmarshal(body, &envelope))
		tokenIDs := make([]uuid.UUID, 0, len(envelope.Data.Tokens))
		for _, token := range envelope.Data.Tokens {
			tokenIDs = append(tokenIDs, token.ID)
		}
		return tokenIDs
	}
	bodyContains := func(message string) func(t *testing.T, body []byte) {
		return func(t *testing.T, body []byte) { assert.Contains(t, string(body), message) }
	}
	tt := []testData{
		{
			name:  "Success: admin sees every user's tokens - 200",
			owner: adminUser,
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				assert.ElementsMatch(t, []uuid.UUID{alphaTokenID, zuluTokenID, otherTokenID}, tokenIDsIn(t, body))
			}},
		},
		{
			name:  "Success: admin filters by another user's user_id - 200",
			owner: adminUser,
			query: url.Values{"user_id": {"eq:" + otherID.String()}},
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				assert.Equal(t, []uuid.UUID{otherTokenID}, tokenIDsIn(t, body))
			}},
		},
		{
			name:  "Success: non-admin without filters is scoped to their own tokens - 200",
			owner: ownerUser,
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				assert.ElementsMatch(t, []uuid.UUID{alphaTokenID, zuluTokenID}, tokenIDsIn(t, body))
			}},
		},
		{
			name:  "Success: non-admin filters by their own user_id - 200",
			owner: ownerUser,
			query: url.Values{"user_id": {"eq:" + ownerID.String()}},
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				assert.ElementsMatch(t, []uuid.UUID{alphaTokenID, zuluTokenID}, tokenIDsIn(t, body))
			}},
		},
		{
			name:  "Success: tokens are filtered by name - 200",
			owner: ownerUser,
			query: url.Values{"name": {"eq:zulu-token"}},
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				assert.Equal(t, []uuid.UUID{zuluTokenID}, tokenIDsIn(t, body))
			}},
		},
		{
			name:  "Success: tokens are sorted by name descending - 200",
			owner: ownerUser,
			query: url.Values{"sort_by": {"-name"}},
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				assert.Equal(t, []uuid.UUID{zuluTokenID, alphaTokenID}, tokenIDsIn(t, body))
			}},
		},
		{
			name:     "Error: non-admin filters by another user's user_id - 403",
			owner:    ownerUser,
			query:    url.Values{"user_id": {"eq:" + otherID.String()}},
			expected: expected{responseCode: http.StatusForbidden, assertBody: bodyContains(services.ErrAuthTokenUserIDRequiresAdmin.Error())},
		},
		{
			name:     "Error: non-admin filters by their own user_id with neq - 403",
			owner:    ownerUser,
			query:    url.Values{"user_id": {"neq:" + ownerID.String()}},
			expected: expected{responseCode: http.StatusForbidden, assertBody: bodyContains(services.ErrAuthTokenUserIDOperatorNotAllowed.Error())},
		},
		{
			name:     "Error: user_id filter is not a UUID - 400",
			owner:    adminUser,
			query:    url.Values{"user_id": {"eq:not-a-uuid"}},
			expected: expected{responseCode: http.StatusBadRequest, assertBody: bodyContains(services.ErrInvalidAuthTokenUserID.Error())},
		},
		{
			name:     "Error: sort column is not supported - 400",
			owner:    ownerUser,
			query:    url.Values{"sort_by": {"deleted_at"}},
			expected: expected{responseCode: http.StatusBadRequest, assertBody: bodyContains(api.ErrorResponseDetailsNotSortable)},
		},
		{
			name:     "Error: filter column is not supported - 400",
			owner:    ownerUser,
			query:    url.Values{"key": {"eq:secret-key"}},
			expected: expected{responseCode: http.StatusBadRequest, assertBody: bodyContains(api.ErrorResponseDetailsColumnNotFilterable)},
		},
		{
			name:     "Error: filter predicate is not supported - 400",
			owner:    ownerUser,
			query:    url.Values{"name": {"gt:alpha"}},
			expected: expected{responseCode: http.StatusBadRequest, assertBody: bodyContains(api.ErrorResponseDetailsFilterPredicateNotSupported)},
		},
		{
			name:     "Error: unauthenticated request - 401",
			owner:    nil,
			expected: expected{responseCode: http.StatusUnauthorized},
		},
		{
			name:     "Error: user lacks AuthCreateToken permission - 403",
			owner:    noCreateTokenUser,
			expected: expected{responseCode: http.StatusForbidden},
		},
		{
			name:     "Error: user lacks AuthManageSelf permission - 401",
			owner:    noManageSelfUser,
			expected: expected{responseCode: http.StatusUnauthorized},
		},
	}
	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			var (
				recorder = httptest.NewRecorder()
				request  = httptest.NewRequest(http.MethodGet, "/api/v2/tokens", nil)
			)
			request.URL.RawQuery = testCase.query.Encode()
			request = bhctx.SetRequestContext(request, &bhctx.Context{AuthCtx: auth.Context{Owner: testCase.owner}})

			handler.ServeHTTP(recorder, request)
			assert.Equal(t, testCase.expected.responseCode, recorder.Code, recorder.Body.String())
			assert.Equal(t, "application/json", recorder.Header().Get("Content-Type"))
			if testCase.expected.assertBody != nil {
				testCase.expected.assertBody(t, recorder.Body.Bytes())
			}
		})
	}
}

// createAuthTokenResponseEnvelope is the JSON envelope shape returned by the
// POST /api/v2/tokens handler.
type createAuthTokenResponseEnvelope struct {
	Data struct {
		ID         uuid.UUID       `json:"id"`
		UserID     uuid.NullUUID   `json:"user_id"`
		Name       *string         `json:"name"`
		Key        string          `json:"key"`
		HmacMethod string          `json:"hmac_method"`
		CreatedBy  uuid.NullUUID   `json:"created_by"`
		ExpiresAt  json.RawMessage `json:"expires_at"`
	} `json:"data"`
}

// legacyNullTime mirrors the JSON encoding of sql.NullTime, which has no
// custom marshaller and encodes as {"Time": ..., "Valid": ...}.
type legacyNullTime struct {
	Time  time.Time `json:"Time"`
	Valid bool      `json:"Valid"`
}

// setIdentityParameter overwrites a parameter for the calling test and restores it on cleanup.
func setIdentityParameter(t *testing.T, ctx context.Context, pool *pgxpool.Pool, parameterKey string, parameterValue string) {
	t.Helper()

	var (
		originalValue string
		err           error
	)

	require.NoError(t, pool.QueryRow(ctx, `SELECT value::text FROM parameters WHERE key = $1`, parameterKey).Scan(&originalValue))
	_, err = pool.Exec(ctx, `UPDATE parameters SET value = $2::jsonb, updated_at = now() WHERE key = $1`, parameterKey, parameterValue)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, restoreErr := pool.Exec(context.Background(), `UPDATE parameters SET value = $2::jsonb, updated_at = now() WHERE key = $1`, parameterKey, originalValue)
		require.NoError(t, restoreErr)
	})
}

func TestIdentity_CreateAuthToken(t *testing.T) {
	type expected struct {
		responseCode int
		assertBody   func(t *testing.T, body []byte)
	}
	type testData struct {
		name        string
		owner       any
		body        string
		contentType string
		setup       func(t *testing.T)
		expected    expected
	}

	var (
		db          = setupIdentityDB(t)
		ctx         = context.Background()
		pool        = db.Pool()
		permissions = auth.Permissions()
		// Denied non-GET requests write an audit log, so the authorizer needs a real audit logger.
		routerInst        = router.NewRouter(config.Configuration{}, auth.NewAuthorizer(db), "")
		adminID           = lookupUserID(t, ctx, pool, seedUser(t, ctx, pool, "create-tokens-admin", false))
		ownerID           = lookupUserID(t, ctx, pool, seedUser(t, ctx, pool, "create-tokens-owner", false))
		otherID           = lookupUserID(t, ctx, pool, seedUser(t, ctx, pool, "create-tokens-other", false))
		nonexistentUserID = uuid.Must(uuid.NewV4())
		adminUser         = model.User{Unique: model.Unique{ID: adminID}, Roles: model.Roles{{Permissions: model.Permissions{permissions.AuthCreateToken, permissions.AuthManageSelf, permissions.AuthManageUsers}}}}
		ownerUser         = model.User{Unique: model.Unique{ID: ownerID}, Roles: model.Roles{{Permissions: model.Permissions{permissions.AuthCreateToken, permissions.AuthManageSelf}}}}
		noCreateTokenUser = model.User{Unique: model.Unique{ID: ownerID}, Roles: model.Roles{{Permissions: model.Permissions{permissions.AuthManageSelf}}}}
		noManageSelfUser  = model.User{Unique: model.Unique{ID: ownerID}, Roles: model.Roles{{Permissions: model.Permissions{permissions.AuthCreateToken}}}}
		legacyFieldNames  = []string{"id", "user_id", "name", "key", "hmac_method", "last_access", "expires_at", "created_by", "created_at", "updated_at", "deleted_at"}
	)
	identity.Register(&routerInst, pool, identity.CreateUserDependencies{})
	handler := routerInst.Handler()

	// assertAuditStatuses checks the CreateAuthToken audit rows written for the token with
	// the given name: the expected statuses in order, all sharing a single commit id.
	assertAuditStatuses := func(t *testing.T, tokenName string, expectedStatuses []string) {
		t.Helper()
		rows, err := pool.Query(ctx,
			`SELECT status, commit_id FROM audit_logs WHERE action = $1 AND fields->>'name' = $2 ORDER BY created_at`,
			string(model.AuditLogActionCreateAuthToken), tokenName,
		)
		require.NoError(t, err)
		defer rows.Close()

		var (
			statuses  []string
			commitIDs = map[string]struct{}{}
		)
		for rows.Next() {
			var status, commitID string
			require.NoError(t, rows.Scan(&status, &commitID))
			statuses = append(statuses, status)
			commitIDs[commitID] = struct{}{}
		}
		require.NoError(t, rows.Err())
		assert.Equal(t, expectedStatuses, statuses)
		assert.Len(t, commitIDs, 1, "all audit rows for one attempt must share a commit id")
	}
	decodeCreatedToken := func(t *testing.T, body []byte) createAuthTokenResponseEnvelope {
		t.Helper()
		var envelope createAuthTokenResponseEnvelope
		require.NoError(t, json.Unmarshal(body, &envelope))
		return envelope
	}
	decodeExpiresAt := func(t *testing.T, envelope createAuthTokenResponseEnvelope) legacyNullTime {
		t.Helper()
		var expiresAt legacyNullTime
		require.NoError(t, json.Unmarshal(envelope.Data.ExpiresAt, &expiresAt), "expires_at must keep the legacy sql.NullTime object encoding")
		return expiresAt
	}
	assertCreatedToken := func(t *testing.T, body []byte, expectedUserID uuid.UUID, expectedCreatedBy uuid.UUID, expectedName string) createAuthTokenResponseEnvelope {
		t.Helper()
		var (
			envelope    = decodeCreatedToken(t, body)
			rawEnvelope struct {
				Data map[string]json.RawMessage `json:"data"`
			}
		)
		require.NoError(t, json.Unmarshal(body, &rawEnvelope))
		assert.ElementsMatch(t, legacyFieldNames, slices.Collect(maps.Keys(rawEnvelope.Data)))

		assert.NotEqual(t, uuid.Nil, envelope.Data.ID)
		assert.Equal(t, uuid.NullUUID{UUID: expectedUserID, Valid: true}, envelope.Data.UserID)
		assert.Equal(t, uuid.NullUUID{UUID: expectedCreatedBy, Valid: true}, envelope.Data.CreatedBy)
		require.NotNil(t, envelope.Data.Name)
		assert.Equal(t, expectedName, *envelope.Data.Name)
		assert.Equal(t, auth.HMAC_SHA2_256, envelope.Data.HmacMethod)

		decodedKey, err := base64.StdEncoding.DecodeString(envelope.Data.Key)
		require.NoError(t, err)
		assert.Len(t, decodedKey, 40)

		return envelope
	}
	bodyContains := func(message string) func(t *testing.T, body []byte) {
		return func(t *testing.T, body []byte) { assert.Contains(t, string(body), message) }
	}

	tt := []testData{
		{
			name:  "Success: user creates own token without user_id - 200",
			owner: ownerUser,
			body:  `{"token_name":"mine"}`,
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				envelope := assertCreatedToken(t, body, ownerID, ownerID, "mine")
				assert.False(t, decodeExpiresAt(t, envelope).Valid)
			}},
		},
		{
			name:  "Success: user creates own token with explicit user_id - 200",
			owner: ownerUser,
			body:  fmt.Sprintf(`{"token_name":"mine-explicit","user_id":%q}`, ownerID.String()),
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				assertCreatedToken(t, body, ownerID, ownerID, "mine-explicit")
			}},
		},
		{
			name:  "Success: admin creates token for another user - 200",
			owner: adminUser,
			body:  fmt.Sprintf(`{"token_name":"for-other","user_id":%q}`, otherID.String()),
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				assertCreatedToken(t, body, otherID, adminID, "for-other")
			}},
		},
		{
			name:  "Success: expiration enforced sets expires_at - 200",
			owner: ownerUser,
			body:  `{"token_name":"expiring"}`,
			setup: func(t *testing.T) {
				setIdentityParameter(t, ctx, pool, "auth.api_token_expiration", `{"enabled": true, "expiration_period": 30}`)
			},
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				var (
					envelope  = assertCreatedToken(t, body, ownerID, ownerID, "expiring")
					expiresAt = decodeExpiresAt(t, envelope)
				)
				assert.True(t, expiresAt.Valid)
				assert.WithinDuration(t, time.Now().AddDate(0, 0, 30), expiresAt.Time, time.Minute)
			}},
		},
		{
			name:  "Success: token row is persisted with the returned key - 200",
			owner: ownerUser,
			body:  `{"token_name":"persisted"}`,
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				var (
					envelope     = assertCreatedToken(t, body, ownerID, ownerID, "persisted")
					storedKey    string
					storedUserID string
				)
				require.NoError(t, pool.QueryRow(ctx, `SELECT key, user_id FROM auth_tokens WHERE id = $1`, envelope.Data.ID.String()).Scan(&storedKey, &storedUserID))
				assert.Equal(t, envelope.Data.Key, storedKey)
				assert.Equal(t, ownerID.String(), storedUserID)
			}},
		},
		{
			name:  "Success: audit log records intent then success under one commit id without the key - 200",
			owner: ownerUser,
			body:  `{"token_name":"audited"}`,
			expected: expected{responseCode: http.StatusOK, assertBody: func(t *testing.T, body []byte) {
				var (
					envelope    = assertCreatedToken(t, body, ownerID, ownerID, "audited")
					keyRowCount int
				)
				assertAuditStatuses(t, "audited", []string{"intent", "success"})
				require.NoError(t, pool.QueryRow(ctx,
					`SELECT count(*) FROM audit_logs WHERE action = $1 AND fields->>'id' = $2 AND fields ? 'key'`,
					string(model.AuditLogActionCreateAuthToken), envelope.Data.ID.String(),
				).Scan(&keyRowCount))
				assert.Zero(t, keyRowCount)
			}},
		},
		{
			name:  "Error: API tokens are disabled - 403",
			owner: ownerUser,
			body:  `{"token_name":"disabled"}`,
			setup: func(t *testing.T) {
				setIdentityParameter(t, ctx, pool, "auth.api_tokens", `{"enabled": false}`)
			},
			expected: expected{responseCode: http.StatusForbidden, assertBody: bodyContains("API key creation is disabled")},
		},
		{
			name:     "Error: non-admin creates token for another user - 403",
			owner:    ownerUser,
			body:     fmt.Sprintf(`{"token_name":"not-mine","user_id":%q}`, otherID.String()),
			expected: expected{responseCode: http.StatusForbidden, assertBody: bodyContains("missing permission to create tokens for other users")},
		},
		{
			name:  "Error: API tokens are disabled wins over a malformed body - 403",
			owner: ownerUser,
			body:  `{`,
			setup: func(t *testing.T) {
				setIdentityParameter(t, ctx, pool, "auth.api_tokens", `{"enabled": false}`)
			},
			expected: expected{responseCode: http.StatusForbidden, assertBody: bodyContains("API key creation is disabled")},
		},
		{
			name:     "Error: non-admin sends user_id that is not a UUID - 403",
			owner:    ownerUser,
			body:     `{"token_name":"bad-uuid","user_id":"not-a-uuid"}`,
			expected: expected{responseCode: http.StatusForbidden, assertBody: bodyContains("missing permission to create tokens for other users")},
		},
		{
			name:     "Error: non-admin sends own user_id in upper case - 403",
			owner:    ownerUser,
			body:     fmt.Sprintf(`{"token_name":"upper","user_id":%q}`, strings.ToUpper(ownerID.String())),
			expected: expected{responseCode: http.StatusForbidden, assertBody: bodyContains("missing permission to create tokens for other users")},
		},
		{
			name:     "Error: admin sends user_id that is not a UUID - 500",
			owner:    adminUser,
			body:     `{"token_name":"bad-uuid","user_id":"not-a-uuid"}`,
			expected: expected{responseCode: http.StatusInternalServerError, assertBody: bodyContains(api.ErrorResponseDetailsInternalServerError)},
		},
		{
			name:  "Error: user_id does not exist - 500",
			owner: adminUser,
			body:  fmt.Sprintf(`{"token_name":"nobody","user_id":%q}`, nonexistentUserID.String()),
			expected: expected{responseCode: http.StatusInternalServerError, assertBody: func(t *testing.T, body []byte) {
				bodyContains(api.ErrorResponseDetailsInternalServerError)(t, body)
				assertAuditStatuses(t, "nobody", []string{"intent", "failure"})
			}},
		},
		{
			name:     "Error: malformed JSON body - 400",
			owner:    ownerUser,
			body:     `{`,
			expected: expected{responseCode: http.StatusBadRequest, assertBody: bodyContains(api.ErrorResponsePayloadUnmarshalError)},
		},
		{
			name:        "Error: non-JSON Content-Type - 400",
			owner:       ownerUser,
			body:        `{"token_name":"wrong-content-type"}`,
			contentType: "text/plain",
			expected:    expected{responseCode: http.StatusBadRequest, assertBody: bodyContains(api.ErrorResponsePayloadUnmarshalError)},
		},
		{
			name:     "Error: unauthenticated request - 401",
			owner:    nil,
			body:     `{"token_name":"anonymous"}`,
			expected: expected{responseCode: http.StatusUnauthorized},
		},
		{
			name:     "Error: user lacks AuthCreateToken permission - 403",
			owner:    noCreateTokenUser,
			body:     `{"token_name":"no-permission"}`,
			expected: expected{responseCode: http.StatusForbidden},
		},
		{
			name:     "Error: user lacks AuthManageSelf permission - 401",
			owner:    noManageSelfUser,
			body:     `{"token_name":"no-manage-self"}`,
			expected: expected{responseCode: http.StatusUnauthorized},
		},
	}
	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			var (
				recorder    = httptest.NewRecorder()
				request     = httptest.NewRequest(http.MethodPost, "/api/v2/tokens", strings.NewReader(testCase.body))
				contentType = testCase.contentType
			)
			if testCase.setup != nil {
				testCase.setup(t)
			}
			if contentType == "" {
				contentType = "application/json"
			}
			request.Header.Set("Content-Type", contentType)
			request = bhctx.SetRequestContext(request, &bhctx.Context{AuthCtx: auth.Context{Owner: testCase.owner}})

			handler.ServeHTTP(recorder, request)
			assert.Equal(t, testCase.expected.responseCode, recorder.Code, recorder.Body.String())
			assert.Equal(t, "application/json", recorder.Header().Get("Content-Type"))
			if testCase.expected.assertBody != nil {
				testCase.expected.assertBody(t, recorder.Body.Bytes())
			}
		})
	}
}
