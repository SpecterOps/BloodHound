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

package appcfg_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/api/middleware"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/database/types"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/cmd/api/src/services/graphretention"
	"github.com/specterops/bloodhound/server/internal/servertest"
	"github.com/specterops/bloodhound/server/modules"
	"github.com/specterops/dawgs/graph"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// datapipeStatusResponseEnvelope is the full JSON envelope shape returned by
// the GET /api/v2/datapipe/status handler. All six documented fields are included.
type datapipeStatusResponseEnvelope struct {
	Data model.DatapipeStatusWrapper `json:"data"`
}

func testDogTags() dogtags.Service {
	return dogtags.NewTestService(dogtags.TestOverrides{})
}

func assertDatapipeStatusWireContract(t *testing.T, body []byte, expectedStatus model.DatapipeStatus) {
	t.Helper()

	var envelope struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &envelope))
	require.Len(t, envelope.Data, 6)

	statusJSON, found := envelope.Data["status"]
	require.True(t, found)
	var status model.DatapipeStatus
	require.NoError(t, json.Unmarshal(statusJSON, &status))
	assert.Equal(t, expectedStatus, status)

	for _, field := range []string{"updated_at", "last_complete_analysis_at", "last_analysis_run_at", "last_complete_optimize_at"} {
		timestampJSON, found := envelope.Data[field]
		require.True(t, found, "%s must be present", field)
		require.NotEqual(t, "null", string(timestampJSON), "%s must remain a date-time string", field)

		var timestamp time.Time
		require.NoError(t, json.Unmarshal(timestampJSON, &timestamp), "%s must be a valid date-time", field)
	}

	_, found = envelope.Data["next_scheduled_analysis_at"]
	require.True(t, found, "next_scheduled_analysis_at must be present")
}

func TestGetDatapipeStatus(t *testing.T) {
	var (
		ctx     = context.Background()
		harness = servertest.NewHarness(t, func(routerInst *router.Router, db *database.BloodhoundDB) {
			// Register the appcfg module using the new architecture
			modules.Register(modules.Deps{
				Router:                  routerInst,
				Pool:                    db.Pool(),
				Graph:                   &graph.DatabaseSwitch{},
				DogTags:                 testDogTags(),
				IdentityResolver:        auth.NewIdentityResolver(),
				ConfigUpdateSideEffects: db,
				RateLimitMiddleware: func() mux.MiddlewareFunc {
					return middleware.DefaultRateLimitMiddleware(db)
				},
			})
		})
		db     = harness.DB
		server = harness.Server
	)

	// Create a test user and get a valid JWT token for authentication
	var (
		user = model.User{
			PrincipalName: "test-user@example.com",
			EmailAddress:  null.StringFrom("test-user@example.com"),
		}
		token = servertest.MintJWT(t, ctx, db, harness.Auther, user)
	)

	newGetRequest := func(t *testing.T) *http.Request {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/datapipe/status", nil)
		require.NoError(t, err)
		// Add authentication header
		req.Header.Set("Authorization", "Bearer "+token)
		return req
	}

	// Authentication tests - validate middleware is properly attached
	t.Run("returns 401 Unauthorized when no authentication token is provided", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/datapipe/status", nil)
		require.NoError(t, err)
		// No Authorization header

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("returns 401 Unauthorized when an invalid token is provided", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/datapipe/status", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer invalid-token-that-is-not-valid")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("returns 400 Bad Request when Bearer prefix is missing", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/datapipe/status", nil)
		require.NoError(t, err)
		// Token without "Bearer" prefix
		req.Header.Set("Authorization", token)

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 200 OK with datapipe status in idle state", func(t *testing.T) {
		// Ensure datapipe is in idle state (default after migration)
		err := db.SetDatapipeStatus(ctx, model.DatapipeStatusIdle)
		require.NoError(t, err)

		resp, err := http.DefaultClient.Do(newGetRequest(t))
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assertDatapipeStatusWireContract(t, body, model.DatapipeStatusIdle)
	})

	t.Run("returns 200 OK with datapipe status in ingesting state", func(t *testing.T) {
		// Set datapipe to ingesting state
		err := db.SetDatapipeStatus(ctx, model.DatapipeStatusIngesting)
		require.NoError(t, err)

		resp, err := http.DefaultClient.Do(newGetRequest(t))
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var envelope datapipeStatusResponseEnvelope
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))

		assert.Equal(t, model.DatapipeStatusIngesting, envelope.Data.Status)
	})

	t.Run("returns 200 OK with datapipe status in analyzing state", func(t *testing.T) {
		// Set datapipe to analyzing state
		err := db.SetDatapipeStatus(ctx, model.DatapipeStatusAnalyzing)
		require.NoError(t, err)

		resp, err := http.DefaultClient.Do(newGetRequest(t))
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var envelope datapipeStatusResponseEnvelope
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))

		assert.Equal(t, model.DatapipeStatusAnalyzing, envelope.Data.Status)
	})

	t.Run("returns 200 OK with datapipe status in optimizing state", func(t *testing.T) {
		err := db.SetDatapipeStatus(ctx, model.DatapipeStatusOptimizing)
		require.NoError(t, err)

		resp, err := http.DefaultClient.Do(newGetRequest(t))
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var envelope datapipeStatusResponseEnvelope
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))

		assert.Equal(t, model.DatapipeStatusOptimizing, envelope.Data.Status)
	})

	t.Run("returns 200 OK with updated timestamps after analysis and optimization", func(t *testing.T) {
		// Set analysis start time
		err := db.SetLastAnalysisStartTime(ctx)
		require.NoError(t, err)

		// Complete the analysis
		err = db.UpdateLastAnalysisCompleteTime(ctx)
		require.NoError(t, err)

		// Complete graph storage optimization
		err = db.SetLastGraphOptimizeTime(ctx)
		require.NoError(t, err)

		resp, err := http.DefaultClient.Do(newGetRequest(t))
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var envelope datapipeStatusResponseEnvelope
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))

		// Timestamps should be non-zero after setting them
		assert.False(t, envelope.Data.LastAnalysisRunAt.IsZero(), "last_analysis_run_at should be set")
		assert.False(t, envelope.Data.LastCompleteAnalysisAt.IsZero(), "last_complete_analysis_at should be set")
		assert.False(t, envelope.Data.LastCompleteOptimizeAt.IsZero(), "last_complete_optimize_at should be set")
	})
}

// # Application Configuration Tests

type getConfigsResponseEnvelope struct {
	Data []appcfg.Parameter `json:"data"`
}

func TestGetAppConfigs(t *testing.T) {
	var (
		ctx     = context.Background()
		harness = servertest.NewHarness(t, func(routerInst *router.Router, db *database.BloodhoundDB) {
			// Register the appcfg module using the new architecture
			modules.Register(modules.Deps{
				Router:                  routerInst,
				Pool:                    db.Pool(),
				Graph:                   &graph.DatabaseSwitch{},
				DogTags:                 testDogTags(),
				IdentityResolver:        auth.NewIdentityResolver(),
				ConfigUpdateSideEffects: db,
				GraphRetentionManager:   graphretention.GraphRetentionAdapter{},
				RateLimitMiddleware: func() mux.MiddlewareFunc {
					return middleware.DefaultRateLimitMiddleware(db)
				},
			})
		})
		db     = harness.DB
		server = harness.Server
	)

	// Create a test user and get a valid JWT token for authentication
	var (
		user = model.User{
			PrincipalName: "test-admin@example.com",
			EmailAddress:  null.StringFrom("test-admin@example.com"),
			EULAAccepted:  true, // Required for permission checks to work
			Roles:         model.Roles{servertest.AdminRole(t, ctx, db)},
		}
		token                  = servertest.MintJWT(t, ctx, db, harness.Auther, user)
		lackingPermissionsUser = model.User{
			PrincipalName: "test-user@example.com",
			EmailAddress:  null.StringFrom("test-user@example.com"),
		}
		lackingPermissionsToken = servertest.MintJWT(t, ctx, db, harness.Auther, lackingPermissionsUser)
	)

	t.Run("returns 200 OK with all seeded configs", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/config", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var envelope getConfigsResponseEnvelope
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))

		// Minimal assertions to avoid live data changes breaking tests
		found := false
		for _, item := range envelope.Data {
			if item.Key == "auth.password_expiration_window" {
				found = true
				assert.Equal(t, "Local Auth Password Expiry Window", item.Name)
				assert.NotEmpty(t, item.ID)
				assert.NotEmpty(t, item.CreatedAt)
				assert.Empty(t, item.DeletedAt)
				assert.NotEmpty(t, item.UpdatedAt)
				assert.NotEmpty(t, item.Value)
			}
		}
		assert.True(t, found)
	})

	t.Run("get specific config returns OK", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/config?parameter=eq%3Aauth.password_expiration_window", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var envelope getConfigsResponseEnvelope
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))

		// Minimal assertions to avoid live data changes breaking tests
		assert.Len(t, envelope.Data, 1)
		assert.Equal(t, "auth.password_expiration_window", string(envelope.Data[0].Key))
		assert.Equal(t, "Local Auth Password Expiry Window", envelope.Data[0].Name)
		assert.NotEmpty(t, envelope.Data[0].ID)
		assert.NotEmpty(t, envelope.Data[0].CreatedAt)
		assert.Empty(t, envelope.Data[0].DeletedAt)
		assert.NotEmpty(t, envelope.Data[0].UpdatedAt)
		assert.NotEmpty(t, envelope.Data[0].Value)
	})

	t.Run("returns 401 Unauthorized when an invalid token is provided", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/config", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer invalid-token-that-is-not-valid")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

		var envelope api.ErrorWrapper
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
		assert.Equal(t, http.StatusUnauthorized, envelope.HTTPStatus)
		assert.NotEmpty(t, envelope.Errors)
	})

	t.Run("returns 401 Unauthorized when no auth token is provided", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/config", nil)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

		var envelope api.ErrorWrapper
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
		assert.Equal(t, http.StatusUnauthorized, envelope.HTTPStatus)
		assert.NotEmpty(t, envelope.Errors)
	})

	t.Run("returns 403 Unauthorized when user hasn't sufficient permissions", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/config", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+lackingPermissionsToken)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusForbidden, resp.StatusCode)

		var envelope api.ErrorWrapper
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
		assert.Equal(t, http.StatusForbidden, envelope.HTTPStatus)
		assert.NotEmpty(t, envelope.Errors)
	})

	for _, query := range []string{
		"/api/v2/config?parameter=notacomparator%3Ahelloworld",
		"/api/v2/config?parameter=neq%3Aauth.password_expiration_window",
		"/api/v2/config?blah=eq%3Aauth.password_expiration_window",
		"/api/v2/config?parameter=eq%3Ainvalid_key",
		"/api/v2/config?parameter=eq%3Aeula.custom_text",
	} {
		t.Run(fmt.Sprintf("returns 400 bad request with bad search - %s", query), func(t *testing.T) {

			req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+query, nil)
			require.NoError(t, err)
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)

			assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

			var envelope api.ErrorWrapper
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
			assert.Equal(t, http.StatusBadRequest, envelope.HTTPStatus)
			assert.NotEmpty(t, envelope.Errors)
		})
	}
}

type setConfigsResponseEnvelope struct {
	Data appcfg.Parameter `json:"data"`
}

func TestSetAppConfigs(t *testing.T) {
	var (
		ctx     = context.Background()
		harness = servertest.NewHarness(t, func(routerInst *router.Router, db *database.BloodhoundDB) {
			// Register the appcfg module using the new architecture
			modules.Register(modules.Deps{
				Router:                  routerInst,
				Pool:                    db.Pool(),
				Graph:                   &graph.DatabaseSwitch{},
				DogTags:                 testDogTags(),
				IdentityResolver:        auth.NewIdentityResolver(),
				ConfigUpdateSideEffects: db,
				RateLimitMiddleware: func() mux.MiddlewareFunc {
					return middleware.DefaultRateLimitMiddleware(db)
				},
			})
		})
		db     = harness.DB
		server = harness.Server
	)

	// Create a test user and get a valid JWT token for authentication
	var (
		user = model.User{
			PrincipalName: "test-admin@example.com",
			EmailAddress:  null.StringFrom("test-admin@example.com"),
			EULAAccepted:  true, // Required for permission checks to work
			Roles:         model.Roles{servertest.AdminRole(t, ctx, db)},
		}
		token                  = servertest.MintJWT(t, ctx, db, harness.Auther, user)
		lackingPermissionsUser = model.User{
			PrincipalName: "test-user@example.com",
			EULAAccepted:  true,
			EmailAddress:  null.StringFrom("test-user@example.com"),
		}
		lackingPermissionsToken = servertest.MintJWT(t, ctx, db, harness.Auther, lackingPermissionsUser)
	)

	var testBody = `{
			"key":"auth.password_expiration_window",
			"value":{"duration":"P45D"}
		}`

	t.Run("ingest runtime updates round trip and reject invalid values", func(t *testing.T) {
		var requestBody = `{"key":"pipeline.ingest_runtime","value":{"download_workers":3,"download_window":8,"archive_ready_entries":4,"cleanup_workers":2,"cleanup_queue_size":128}}`
		for _, test := range []struct {
			name, body, authToken string
			expectedStatus        int
		}{
			{name: "valid", body: requestBody, authToken: token, expectedStatus: http.StatusOK},
			{name: "invalid range", body: strings.Replace(requestBody, `"cleanup_workers":2`, `"cleanup_workers":0`, 1), authToken: token, expectedStatus: http.StatusBadRequest},
			{name: "invalid relationship", body: strings.Replace(requestBody, `"download_window":8`, `"download_window":1`, 1), authToken: token, expectedStatus: http.StatusBadRequest},
			{name: "requires configuration permission", body: requestBody, authToken: lackingPermissionsToken, expectedStatus: http.StatusForbidden},
		} {
			t.Run(test.name, func(t *testing.T) {
				request, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(test.body))
				require.NoError(t, err)
				request.Header.Set("Authorization", "Bearer "+test.authToken)
				response, err := http.DefaultClient.Do(request)
				require.NoError(t, err)
				defer response.Body.Close()
				require.Equal(t, test.expectedStatus, response.StatusCode)
			})
		}
		// Rejected writes must not change the previously saved valid configuration.
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/config?parameter=eq:pipeline.ingest_runtime", nil)
		require.NoError(t, err)
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		require.Equal(t, http.StatusOK, response.StatusCode)
		var envelope getConfigsResponseEnvelope
		require.NoError(t, json.NewDecoder(response.Body).Decode(&envelope))
		require.Len(t, envelope.Data, 1)
		var actual appcfg.IngestRuntimeParameter
		require.NoError(t, envelope.Data[0].Map(&actual))
		require.Equal(t, appcfg.IngestRuntimeParameter{DownloadWorkers: 3, DownloadWindow: 8, ArchiveReadyEntries: 4, CleanupWorkers: 2, CleanupQueueSize: 128}, actual)
	})

	t.Run("analysis readiness updates round trip and reject invalid values", func(t *testing.T) {
		var requestBody = `{"key":"pipeline.analysis_readiness","value":{"recheck_enabled":true,"recheck_max_passes":2,"recheck_max_seconds":600,"recheck_analysis_ratio":0.5,"settle_enabled":false,"settle_max_seconds":120,"settle_analysis_ratio":0.1}}`
		for _, test := range []struct {
			name, body, authToken string
			expectedStatus        int
		}{
			{name: "valid", body: requestBody, authToken: token, expectedStatus: http.StatusOK},
			{name: "settle cap above hard limit", body: strings.Replace(requestBody, `"settle_max_seconds":120`, `"settle_max_seconds":601`, 1), authToken: token, expectedStatus: http.StatusBadRequest},
			{name: "negative recheck budget", body: strings.Replace(requestBody, `"recheck_max_seconds":600`, `"recheck_max_seconds":-1`, 1), authToken: token, expectedStatus: http.StatusBadRequest},
			{name: "ratio above one", body: strings.Replace(requestBody, `"recheck_analysis_ratio":0.5`, `"recheck_analysis_ratio":1.5`, 1), authToken: token, expectedStatus: http.StatusBadRequest},
			{name: "requires configuration permission", body: requestBody, authToken: lackingPermissionsToken, expectedStatus: http.StatusForbidden},
		} {
			t.Run(test.name, func(t *testing.T) {
				request, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(test.body))
				require.NoError(t, err)
				request.Header.Set("Authorization", "Bearer "+test.authToken)
				response, err := http.DefaultClient.Do(request)
				require.NoError(t, err)
				defer response.Body.Close()
				require.Equal(t, test.expectedStatus, response.StatusCode)
			})
		}
		// Rejected writes must not change the previously saved valid configuration.
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v2/config?parameter=eq:pipeline.analysis_readiness", nil)
		require.NoError(t, err)
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		require.Equal(t, http.StatusOK, response.StatusCode)
		var envelope getConfigsResponseEnvelope
		require.NoError(t, json.NewDecoder(response.Body).Decode(&envelope))
		require.Len(t, envelope.Data, 1)
		var actual appcfg.AnalysisReadinessParameter
		require.NoError(t, envelope.Data[0].Map(&actual))
		require.Equal(t, appcfg.AnalysisReadinessParameter{
			RecheckEnabled:       true,
			RecheckMaxPasses:     2,
			RecheckMaxSeconds:    600,
			RecheckAnalysisRatio: 0.5,
			SettleEnabled:        false,
			SettleMaxSeconds:     120,
			SettleAnalysisRatio:  0.1,
		}, actual)
	})

	t.Run("returns 200 OK updating a config", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(testBody))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		require.Equal(t, http.StatusOK, resp.StatusCode)

		var envelope setConfigsResponseEnvelope
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))

		// Minimal assertions to avoid live data changes breaking tests
		assert.Equal(t, "auth.password_expiration_window", string(envelope.Data.Key))
		expectedval, err := types.NewJSONBObject(map[string]any{"duration": "P45D"})
		require.NoError(t, err)
		assert.Equal(t, expectedval.Object,
			envelope.Data.Value.Object)
	})

	t.Run("returns 401 Unauthorized when an invalid token is provided", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(testBody))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer invalid-token-that-is-not-valid")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

		var envelope api.ErrorWrapper
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
		assert.Equal(t, http.StatusUnauthorized, envelope.HTTPStatus)
		assert.NotEmpty(t, envelope.Errors)
	})

	t.Run("returns 401 Unauthorized when no auth token is provided", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(testBody))
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

		var envelope api.ErrorWrapper
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
		assert.Equal(t, http.StatusUnauthorized, envelope.HTTPStatus)
		assert.NotEmpty(t, envelope.Errors)
	})

	t.Run("returns 403 Unauthorized when user hasn't sufficient permissions", func(t *testing.T) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(testBody))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+lackingPermissionsToken)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusForbidden, resp.StatusCode)

		var envelope api.ErrorWrapper
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
		assert.Equal(t, http.StatusForbidden, envelope.HTTPStatus)
		assert.NotEmpty(t, envelope.Errors)
	})

	t.Run("returns 400 on bad json", func(t *testing.T) {
		testBodyInvalid := `{
			blahblah
		}`
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(testBodyInvalid))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("Fails if key doesn't exist", func(t *testing.T) {
		testBodyNoKey := `{
			"key":"nonexistant",
			"value":{"duration":"P45D"}
		}`

		req, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(testBodyNoKey))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

		var envelope api.ErrorWrapper
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
		assert.Equal(t, http.StatusBadRequest, envelope.HTTPStatus)
		assert.NotEmpty(t, envelope.Errors)
	})

	t.Run("cannot update not allowed key", func(t *testing.T) {
		testBodyProtectedKey := `{
			"key":"http.trusted_proxies",
			"value":{"trusted_proxies": 2}
		}`

		req, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(testBodyProtectedKey))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

		var envelope api.ErrorWrapper
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
		assert.Equal(t, http.StatusBadRequest, envelope.HTTPStatus)
		assert.NotEmpty(t, envelope.Errors)
	})

	t.Run("Fails type validation", func(t *testing.T) {
		testBodyBadValue := `{
			"key":"auth.password_expiration_window",
			"value":{"duration":"P15D", "wololo":"P45D"}
		}`

		req, err := http.NewRequestWithContext(ctx, http.MethodPut, server.URL+"/api/v2/config", strings.NewReader(testBodyBadValue))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

		var envelope api.ErrorWrapper
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&envelope))
		assert.Equal(t, http.StatusBadRequest, envelope.HTTPStatus)
		assert.NotEmpty(t, envelope.Errors)
	})
}
