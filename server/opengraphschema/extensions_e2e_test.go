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

package opengraphschema_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gofrs/uuid"
	"github.com/peterldowns/pgtestdb"
	"github.com/specterops/bloodhound/cmd/api/src/api/dbpool"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/migrations"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/packages/go/graphschema"
	"github.com/specterops/bloodhound/packages/go/responses"
	"github.com/specterops/bloodhound/server/featureflags"
	"github.com/specterops/bloodhound/server/opengraphschema"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/handlers"
	"github.com/specterops/dawgs"
	"github.com/specterops/dawgs/drivers/pg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cancelOnRead cancels a request's context once its body is read, so the route checks pass and the upload's
// database work fails.
type cancelOnRead struct {
	// Reader is the request body.
	io.Reader

	// cancel ends the request's context.
	cancel context.CancelFunc
}

// Read cancels the request's context before reading on.
func (s cancelOnRead) Read(buffer []byte) (int, error) {
	s.cancel()
	return s.Reader.Read(buffer)
}

// TestUpsertExtension uploads extensions through the production route, against a real database and graph.
func TestUpsertExtension(t *testing.T) {
	var (
		ctx                               = context.Background()
		connection                        = pgtestdb.Custom(t, getPostgresConfig(t), pgtestdb.NoopMigrator{})
		configuration, configurationError = config.NewDefaultConnectionConfiguration(connection.URL())
	)
	require.NoError(t, configurationError)

	dawgsPool, err := dbpool.NewDawgsPool(configuration.Database)
	require.NoError(t, err)
	gormDatabase, pool, err := database.OpenDatabase(configuration.Database)
	require.NoError(t, err)

	var databaseInterface = database.NewBloodhoundDB(gormDatabase, pool, auth.NewIdentityResolver(), configuration)
	t.Cleanup(func() { databaseInterface.Close(ctx) })
	require.NoError(t, databaseInterface.Migrate(ctx))
	require.NoError(t, databaseInterface.PopulateExtensionData(ctx))

	graphDatabase, err := dawgs.Open(ctx, pg.DriverName, dawgs.Config{
		GraphQueryMemoryLimit: 1024 * 1024 * 1024 * 2,
		ConnectionString:      connection.URL(),
		Pool:                  dawgsPool,
	})
	require.NoError(t, err)
	t.Cleanup(func() { graphDatabase.Close(ctx) })
	require.NoError(t, migrations.NewGraphMigrator(graphDatabase).Migrate(ctx))
	require.NoError(t, graphDatabase.AssertSchema(ctx, graphschema.DefaultGraphSchema()))

	fixture, err := os.ReadFile("testdata/extension.json")
	require.NoError(t, err)
	updatedFixture, err := os.ReadFile("testdata/extension_updated.json")
	require.NoError(t, err)
	storedCreated, err := os.ReadFile("testdata/stored_created.json")
	require.NoError(t, err)
	storedUpdated, err := os.ReadFile("testdata/stored_updated.json")
	require.NoError(t, err)
	storedStateQuery, err := os.ReadFile("testdata/stored_state.sql")
	require.NoError(t, err)

	var (
		routerInst       = router.NewRouter(configuration, auth.NewAuthorizer(databaseInterface), "")
		writePermissions = model.Permissions{auth.Permissions().OpenGraphWrite}
		startup          = func(t *testing.T, featureEnabled bool) {
			t.Helper()
			_, err := pool.Exec(ctx, "DELETE FROM schema_extensions WHERE NOT is_builtin")
			require.NoError(t, err)
			_, err = pool.Exec(ctx, "UPDATE feature_flags SET enabled = $1 WHERE key = $2", featureEnabled, featureflags.FeatureOpenGraphExtensionManagement)
			require.NoError(t, err)
		}
	)

	opengraphschema.Register(&routerInst, pool, featureflags.NewFeatureFlagRequestAdapter(pool), graphDatabase)

	tests := []struct {
		name            string
		permissions     model.Permissions
		featureDisabled bool
		cancelled       bool
		seeds           [][]byte
		body            []byte
		wantStatus      int
		wantMessage     string
		wantStored      []byte
	}{
		{
			name:        "success_-_creates_extension",
			permissions: writePermissions,
			body:        fixture,
			wantStatus:  http.StatusCreated,
			wantStored:  storedCreated,
		},
		{
			name:        "success_-_updates_extension",
			permissions: writePermissions,
			seeds:       [][]byte{fixture},
			body:        updatedFixture,
			wantStatus:  http.StatusOK,
			wantStored:  storedUpdated,
		},
		{
			name:        "error_-_invalid_extension",
			permissions: writePermissions,
			body:        []byte(`{"schema":{"name":"Empty","display_name":"Empty","version":"v1.0.0","namespace":"EMP"},"node_kinds":[]}`),
			wantStatus:  http.StatusBadRequest,
			wantMessage: "graph schema validation error: graph schema node kinds are required",
			wantStored:  []byte(`[]`),
		},
		{
			name:        "error_-_rule_name_taken",
			permissions: writePermissions,
			seeds:       [][]byte{fixture},
			body:        []byte(strings.NewReplacer(`"TestExtension"`, `"OtherExtension"`, `"TST"`, `"OTH"`, "TST_", "OTH_").Replace(string(fixture))),
			wantStatus:  http.StatusBadRequest,
			wantMessage: "graph schema validation error: failed to reconcile PZ rules: duplicate asset group tag selector name: Test Extension Rule",
			wantStored:  storedCreated,
		},
		{
			name:        "error_-_builtin_extension",
			permissions: writePermissions,
			body:        []byte(`{"schema":{"name":"AD","display_name":"Active Directory","version":"v1.0.0","namespace":"AD"},"node_kinds":[{"name":"AD_Custom"}]}`),
			wantStatus:  http.StatusBadRequest,
			wantMessage: "graph schema upsert error: failed to find or create opengraph extension: cannot modify a built-in graph extension",
			wantStored:  []byte(`[]`),
		},
		{
			name:        "error_-_context_cancelled",
			permissions: writePermissions,
			cancelled:   true,
			body:        fixture,
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "an internal error has occurred that is preventing the service from servicing this request",
			wantStored:  []byte(`[]`),
		},
		{
			name:        "error_-_permission_denied",
			permissions: model.Permissions{auth.Permissions().OpenGraphRead},
			body:        fixture,
			wantStatus:  http.StatusForbidden,
			wantMessage: "not authorized",
			wantStored:  []byte(`[]`),
		},
		{
			name:            "error_-_feature_disabled",
			permissions:     writePermissions,
			featureDisabled: true,
			body:            fixture,
			wantStatus:      http.StatusNotFound,
			wantMessage:     "resource not found",
			wantStored:      []byte(`[]`),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			startup(t, !testCase.featureDisabled)

			var (
				user = model.User{
					Unique: model.Unique{ID: uuid.FromStringOrNil("11111111-1111-1111-1111-111111111111")},
					Roles:  model.Roles{{Permissions: testCase.permissions}},
				}
				recorder *httptest.ResponseRecorder
				stored   string
			)

			// Seeds are uploaded first; the assertions are about the last response.
			for _, body := range append(testCase.seeds, testCase.body) {
				requestContext, cancel := context.WithCancel(t.Context())
				defer cancel()

				var reader io.Reader = bytes.NewReader(body)
				if testCase.cancelled {
					reader = cancelOnRead{Reader: reader, cancel: cancel}
				}

				request := httptest.NewRequestWithContext(requestContext, http.MethodPut, "/api/v2/extensions", reader)
				request.Header.Set("Content-Type", "application/json")
				recorder = httptest.NewRecorder()
				routerInst.Handler().ServeHTTP(recorder, bhctx.SetRequestContext(request, &bhctx.Context{AuthCtx: auth.Context{Owner: user}}))
			}

			assert.Equal(t, testCase.wantStatus, recorder.Code)
			if testCase.wantMessage == "" {
				assert.Empty(t, recorder.Body.String())
			} else {
				var response responses.ErrorWrapper

				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
				assert.Equal(t, []responses.ErrorDetails{{Message: testCase.wantMessage}}, response.Errors)
			}

			require.NoError(t, pool.QueryRow(ctx, string(storedStateQuery)).Scan(&stored))
			assert.JSONEq(t, string(testCase.wantStored), stored)
		})
	}
}

func TestListExtensions(t *testing.T) {
	var (
		ctx                               = context.Background()
		connection                        = pgtestdb.Custom(t, getPostgresConfig(t), pgtestdb.NoopMigrator{})
		configuration, configurationError = config.NewDefaultConnectionConfiguration(connection.URL())
	)
	require.NoError(t, configurationError)
	gormDatabase, pool, err := database.OpenDatabase(configuration.Database)
	require.NoError(t, err)
	var databaseInterface = database.NewBloodhoundDB(gormDatabase, pool, auth.NewIdentityResolver(), configuration)
	t.Cleanup(func() { databaseInterface.Close(ctx) })
	require.NoError(t, databaseInterface.Migrate(ctx))
	var (
		routerInst = router.NewRouter(configuration, auth.NewAuthorizer(nil), "")
		tests      = []struct {
			name        string
			enabled     bool
			permissions model.Permissions
			setup       func(t *testing.T)
			wantStatus  int
			wantBody    string
		}{
			{name: "orders by name", enabled: true, permissions: model.Permissions{auth.Permissions().OpenGraphRead}, setup: func(t *testing.T) {
				_, err := pool.Exec(ctx, `INSERT INTO schema_extensions (id, name, display_name, version, is_builtin, namespace, created_at, updated_at) VALUES
     (10002, 'zeta', 'Zeta', 'v2', false, 'Z', '2026-01-03T00:00:00Z', '2026-01-04T00:00:00Z'),
     (10001, 'alpha', 'Alpha', 'v1', true, 'A', '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z')`)
				require.NoError(t, err)
			}, wantStatus: http.StatusOK, wantBody: `{"data":{"extensions":[{"id":10001,"name":"Alpha","namespace":"A","version":"v1","is_builtin":true,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-02T00:00:00Z"},{"id":10002,"name":"Zeta","namespace":"Z","version":"v2","is_builtin":false,"created_at":"2026-01-03T00:00:00Z","updated_at":"2026-01-04T00:00:00Z"}]}}`},
			{name: "empty", enabled: true, permissions: model.Permissions{auth.Permissions().OpenGraphRead}, wantStatus: http.StatusOK, wantBody: `{"data":{"extensions":[]}}`},
			{name: "feature disabled", permissions: model.Permissions{auth.Permissions().OpenGraphRead}, wantStatus: http.StatusNotFound},
			{name: "permission denied", enabled: true, permissions: model.Permissions{auth.Permissions().GraphDBRead}, wantStatus: http.StatusForbidden},
		}
	)
	opengraphschema.Register(&routerInst, pool, featureflags.NewFeatureFlagRequestAdapter(pool), nil)
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, "DELETE FROM schema_extensions")
			require.NoError(t, err)
			_, err = pool.Exec(ctx, "UPDATE feature_flags SET enabled = $1 WHERE key = $2", testCase.enabled, featureflags.FeatureOpenGraphExtensionManagement)
			require.NoError(t, err)
			if testCase.setup != nil {
				testCase.setup(t)
			}
			var (
				user = model.User{
					Unique: model.Unique{ID: uuid.FromStringOrNil("11111111-1111-1111-1111-111111111111")},
					Roles:  model.Roles{{Permissions: testCase.permissions}},
				}
				request  = bhctx.SetRequestContext(httptest.NewRequest(http.MethodGet, "/api/v2/extensions", nil), &bhctx.Context{AuthCtx: auth.Context{Owner: user}})
				recorder = httptest.NewRecorder()
			)
			routerInst.Handler().ServeHTTP(recorder, request)
			assert.Equal(t, testCase.wantStatus, recorder.Code)
			if testCase.wantBody != "" {
				var expected, actual struct {
					Data handlers.ExtensionsView `json:"data"`
				}
				require.NoError(t, json.Unmarshal([]byte(testCase.wantBody), &expected))
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &actual))
				require.Len(t, actual.Data.Extensions, len(expected.Data.Extensions))
				assert.NotNil(t, actual.Data.Extensions)
				for index, expectedExtension := range expected.Data.Extensions {
					var actualExtension = actual.Data.Extensions[index]
					assert.Equal(t, expectedExtension.ID, actualExtension.ID)
					assert.Equal(t, expectedExtension.Name, actualExtension.Name)
					assert.Equal(t, expectedExtension.Namespace, actualExtension.Namespace)
					assert.Equal(t, expectedExtension.Version, actualExtension.Version)
					assert.Equal(t, expectedExtension.IsBuiltIn, actualExtension.IsBuiltIn)
					assert.WithinDuration(t, expectedExtension.CreatedAt, actualExtension.CreatedAt, 0)
					assert.WithinDuration(t, expectedExtension.UpdatedAt, actualExtension.UpdatedAt, 0)
				}
			}
		})
	}
}
