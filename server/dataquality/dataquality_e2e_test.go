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

package dataquality_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/cmd/api/src/api/middleware"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/server/featureflags"
	"github.com/specterops/bloodhound/server/internal/servertest"
	"github.com/specterops/bloodhound/server/modules"
	"github.com/specterops/dawgs/graph"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestE2E_GetDataQualityAggregations(t *testing.T) {
	var (
		ctx     = context.Background()
		harness = servertest.NewHarness(t, func(routerInst *router.Router, databaseInstance *database.BloodhoundDB) {
			modules.Register(modules.Deps{
				Router: routerInst, Pool: databaseInstance.Pool(), Graph: &graph.DatabaseSwitch{},
				DogTags: dogtags.NewTestService(dogtags.TestOverrides{}), ConfigUpdateSideEffects: databaseInstance,
				IdentityResolver:    auth.NewIdentityResolver(),
				RateLimitMiddleware: func() mux.MiddlewareFunc { return middleware.DefaultRateLimitMiddleware(databaseInstance) },
			})
		})
		databaseInstance = harness.DB
		pool             = databaseInstance.Pool()
		createdAt        = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		kindID           int32
		otherKindID      int32
		extensionID      int32
	)
	flag, err := databaseInstance.GetFlagByKey(ctx, appcfg.FeatureOpenGraphExtensionManagement)
	require.NoError(t, err)
	flag.Enabled = true
	require.NoError(t, databaseInstance.SetFlag(ctx, flag))
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO kind (name) VALUES ('AggregationTestEnvironment') RETURNING id").Scan(&kindID))
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO kind (name) VALUES ('SecondAggregationTestEnvironment') RETURNING id").Scan(&otherKindID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO schema_extensions (name, display_name, version, is_builtin, namespace) VALUES ('AggregationTest', 'Aggregation Test', '1.0.0', false, 'AGT') RETURNING id`).Scan(&extensionID))
	for index := range 3 {
		_, err = pool.Exec(ctx, `INSERT INTO data_quality_aggregations (run_id, schema_extension_id, schema_environment_kind_id, metric_type, metric_name, metric_value, kind_id, created_at, updated_at) VALUES ($1, $2, $3, 'count', 'nodes', $4, $5, $6, $6)`, fmt.Sprintf("run-%d", index), extensionID, kindID, index+10, kindID, createdAt.Add(time.Duration(index)*time.Hour))
		require.NoError(t, err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO data_quality_aggregations (run_id, schema_extension_id, schema_environment_kind_id, metric_type, metric_name, created_at, deleted_at) VALUES ('deleted', $1, $2, 'count', 'nodes', $3, $3)`, extensionID, kindID, createdAt)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO data_quality_aggregations (run_id, schema_extension_id, schema_environment_kind_id, metric_type, metric_name, metric_value, kind_id, created_at, updated_at) VALUES ('run-0', $1, $2, 'count', 'nodes', 9, $3, $4, $4)`, extensionID, otherKindID, kindID, createdAt.Add(time.Hour))
	require.NoError(t, err)
	token := servertest.MintJWT(t, ctx, databaseInstance, harness.Auther, model.User{
		PrincipalName: "aggregation-admin@example.com", EULAAccepted: true,
		EmailAddress: null.StringFrom("aggregation-admin@example.com"), Roles: model.Roles{servertest.AdminRole(t, ctx, databaseInstance)},
	})
	noPermissionToken := servertest.MintJWT(t, ctx, databaseInstance, harness.Auther, model.User{PrincipalName: "aggregation-no-role@example.com", EULAAccepted: true})
	baseQuery := fmt.Sprintf("?schema_environment_kind_id=%d&start=2026-01-02T00:00:00Z&end=2026-01-02T02:00:00Z", kindID)
	testCases := []struct {
		name   string
		query  string
		token  string
		status int
		runs   []string
		count  int
		limit  int
		skip   int
	}{
		{name: "unauthenticated", query: baseQuery, status: 401},
		{name: "missing permission", query: baseQuery, token: noPermissionToken, status: 403},
		{name: "omitted kind pages grouped values", query: fmt.Sprintf("?schema_extension_id=%d&start=2026-01-02T00:00:00Z&end=2026-01-02T02:00:00Z&limit=1&sort_by=-metric_value", extensionID), token: token, status: 200, runs: []string{"run-0"}, count: 3, limit: 1},
		{name: "invalid kind", query: "?schema_environment_kind_id=abc", token: token, status: 400},
		{name: "kind overflow", query: "?schema_environment_kind_id=2147483648", token: token, status: 400},
		{name: "invalid extension", query: baseQuery + "&schema_extension_id=abc", token: token, status: 400},
		{name: "missing extension", query: baseQuery + "&schema_extension_id=2147483647", token: token, status: 404},
		{name: "invalid sort", query: baseQuery + "&sort_by=metric_name", token: token, status: 400},
		{name: "empty sort", query: baseQuery + "&sort_by=", token: token, status: 400},
		{name: "negative skip", query: baseQuery + "&skip=-1", token: token, status: 400},
		{name: "invalid skip", query: baseQuery + "&skip=abc", token: token, status: 400},
		{name: "negative limit", query: baseQuery + "&limit=-1", token: token, status: 400},
		{name: "invalid limit", query: baseQuery + "&limit=abc", token: token, status: 400},
		{name: "invalid start", query: fmt.Sprintf("?schema_environment_kind_id=%d&start=bad", kindID), token: token, status: 400},
		{name: "invalid end", query: fmt.Sprintf("?schema_environment_kind_id=%d&end=bad", kindID), token: token, status: 400},
		{name: "inclusive window and default sorting", query: baseQuery, token: token, status: 200, runs: []string{"run-2", "run-1", "run-0"}, count: 3, limit: 1000},
		{name: "extension filter and pagination", query: baseQuery + fmt.Sprintf("&schema_extension_id=%d&limit=1&skip=1&sort_by=created_at", extensionID), token: token, status: 200, runs: []string{"run-1"}, count: 3, limit: 1, skip: 1},
		{name: "zero limit is unlimited", query: baseQuery + "&limit=0&sort_by=-updated_at", token: token, status: 200, runs: []string{"run-2", "run-1", "run-0"}, count: 3},
		{name: "unknown kind returns null", query: "?schema_environment_kind_id=2147483647", token: token, status: 200, runs: []string{}, limit: 1000},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, harness.Server.URL+"/api/v2/data-quality-stats-aggregations"+testCase.query, nil)
			require.NoError(t, err)
			if testCase.token != "" {
				request.Header.Set("Authorization", "Bearer "+testCase.token)
			}
			response, err := http.DefaultClient.Do(request)
			require.NoError(t, err)
			defer response.Body.Close()
			require.Equal(t, testCase.status, response.StatusCode)
			if testCase.status != http.StatusOK {
				return
			}
			var body struct {
				Data  []map[string]any `json:"data"`
				Start time.Time        `json:"start"`
				End   time.Time        `json:"end"`
				Count int              `json:"count"`
				Limit int              `json:"limit"`
				Skip  int              `json:"skip"`
			}
			require.NoError(t, json.NewDecoder(response.Body).Decode(&body))
			if len(testCase.runs) == 0 {
				assert.Nil(t, body.Data)
			} else {
				require.NotNil(t, body.Data)
			}
			assert.Equal(t, testCase.count, body.Count)
			assert.Equal(t, testCase.limit, body.Limit)
			assert.Equal(t, testCase.skip, body.Skip)
			require.Len(t, body.Data, len(testCase.runs))
			for index, run := range testCase.runs {
				row := body.Data[index]
				assert.Equal(t, run, row["run_id"])
				assert.Equal(t, float64(extensionID), row["extension_id"])
				if request.URL.Query().Has("schema_environment_kind_id") {
					assert.Equal(t, float64(kindID), row["environment_kind_id"])
					assert.NotNil(t, row["id"])
				} else {
					assert.Contains(t, row, "environment_kind_id")
					assert.Nil(t, row["environment_kind_id"])
					assert.Nil(t, row["id"])
					assert.Equal(t, 19.0, row["metric_value"])
					firstCreated, err := time.Parse(time.RFC3339Nano, row["created_at"].(string))
					require.NoError(t, err)
					lastUpdated, err := time.Parse(time.RFC3339Nano, row["updated_at"].(string))
					require.NoError(t, err)
					assert.True(t, firstCreated.Equal(createdAt))
					assert.True(t, lastUpdated.Equal(createdAt.Add(time.Hour)))
				}
				assert.Equal(t, "nodes", row["metric_name"])
				assert.Equal(t, "count", row["metric_type"])
				assert.Equal(t, float64(kindID), row["kind_id"])
				assert.Contains(t, row, "id")
				assert.Contains(t, row, "metric_value")
				assert.Contains(t, row, "created_at")
				assert.Contains(t, row, "updated_at")
				assert.Equal(t, map[string]any{"Time": "0001-01-01T00:00:00Z", "Valid": false}, row["deleted_at"])
			}
			if len(testCase.runs) > 0 {
				assert.Equal(t, createdAt, body.Start)
				assert.Equal(t, createdAt.Add(2*time.Hour), body.End)
			} else {
				assert.InDelta(t, (30 * 24 * time.Hour).Seconds(), body.End.Sub(body.Start).Seconds(), 1)
			}
		})
	}
	t.Run("compares a page of current node counts with a previous run", func(t *testing.T) {
		type metric struct {
			RunID       string  `json:"run_id"`
			ExtensionID int32   `json:"extension_id"`
			Type        string  `json:"metric_type"`
			Name        string  `json:"metric_name"`
			Value       float64 `json:"metric_value"`
		}
		type page struct {
			Count int      `json:"count"`
			Data  []metric `json:"data"`
		}
		var (
			currentTime      = time.Now().UTC().Add(-time.Hour)
			comparisonTime   = currentTime.Add(-24 * time.Hour)
			otherExtensionID int32
			query            = url.Values{
				"schema_extension_id": {fmt.Sprint(extensionID)},
				"metric_type":         {"eq:node"},
				"run_id":              {"eq:current"},
				"sort_by":             {"-metric_value"},
				"limit":               {"3"},
			}
		)
		require.NoError(t, pool.QueryRow(ctx, `INSERT INTO schema_extensions (name, display_name, version, is_builtin, namespace)
			VALUES ('ComparisonTest', 'Comparison Test', '1.0.0', false, 'CMP') RETURNING id`).Scan(&otherExtensionID))
		_, err := pool.Exec(ctx, `INSERT INTO data_quality_aggregations
			(run_id, schema_extension_id, schema_environment_kind_id, metric_type, metric_name, metric_value, created_at) VALUES
			('current',  @extensionID, @kindID, 'node', 'User', 6, @currentTime),
			('current',  @extensionID, @otherKindID, 'node', 'User', 8, @currentTime),
			('current',  @extensionID, @kindID, 'node', 'Computer', 12, @currentTime),
			('current',  @extensionID, @kindID, 'node', 'Site', 7, @currentTime),
			('current',  @extensionID, @kindID, 'node', 'Group', 7, @currentTime),
			('current',  @extensionID, @kindID, 'relationship', 'MemberOf', 99, @currentTime),
			('current',  @otherExtensionID, @kindID, 'node', 'Group', 90, @currentTime),
			('previous', @extensionID, @kindID, 'node', 'User', 10, @comparisonTime),
			('previous', @extensionID, @otherKindID, 'node', 'User', 6, @comparisonTime),
			('previous', @extensionID, @kindID, 'node', 'Computer', 0, @comparisonTime),
			('previous', @extensionID, @kindID, 'node', 'Site', 50, @comparisonTime),
			('previous', @extensionID, @kindID, 'relationship', 'Group', 80, @comparisonTime),
			('previous', @otherExtensionID, @kindID, 'node', 'Group', 90, @comparisonTime)`, pgx.NamedArgs{
			"extensionID":      extensionID,
			"otherExtensionID": otherExtensionID,
			"kindID":           kindID,
			"otherKindID":      otherKindID,
			"currentTime":      currentTime,
			"comparisonTime":   comparisonTime,
		})
		require.NoError(t, err)

		fetch := func(query url.Values) page {
			t.Helper()
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.Server.URL+"/api/v2/data-quality-stats-aggregations?"+query.Encode(), nil)
			require.NoError(t, err)
			request.Header.Set("Authorization", "Bearer "+token)
			response, err := harness.Server.Client().Do(request)
			require.NoError(t, err)
			defer response.Body.Close()
			var result page
			require.Equal(t, http.StatusOK, response.StatusCode)
			require.NoError(t, json.NewDecoder(response.Body).Decode(&result))
			return result
		}

		current := fetch(query)
		require.Equal(t, 4, current.Count)
		require.Equal(t, []metric{
			{"current", extensionID, "node", "User", 14},
			{"current", extensionID, "node", "Computer", 12},
			{"current", extensionID, "node", "Group", 7},
		}, current.Data)

		query.Set("run_id", "eq:previous")
		query.Set("limit", "0")
		query.Del("sort_by")
		for _, row := range current.Data {
			query.Add("metric_name", "eq:"+row.Name)
		}
		previous := fetch(query)
		require.Equal(t, 2, previous.Count)
		require.ElementsMatch(t, []metric{
			{"previous", extensionID, "node", "Computer", 0},
			{"previous", extensionID, "node", "User", 16},
		}, previous.Data)

		historicalValues := make(map[string]float64)
		for _, row := range previous.Data {
			historicalValues[row.Name] = row.Value
		}
		differences := make(map[string]float64)
		for _, row := range current.Data {
			if historical, found := historicalValues[row.Name]; found {
				differences[row.Name] = row.Value - historical
			}
		}
		assert.Equal(t, map[string]float64{"User": -2, "Computer": 12}, differences)
	})
	t.Run("disabled feature flag", func(t *testing.T) {
		flag.Enabled = false
		require.NoError(t, databaseInstance.SetFlag(ctx, flag))
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, harness.Server.URL+"/api/v2/data-quality-stats-aggregations"+baseQuery, nil)
		require.NoError(t, err)
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		assert.Equal(t, http.StatusNotFound, response.StatusCode)
	})
}

func TestE2E_GetDataQualityAggregationCounts(t *testing.T) {
	const (
		path         = "/api/v2/data-quality-stats-aggregations/counts"
		olderRunID   = "03e1fcd8-274e-4fb5-9dda-d759a012ecd2"
		visibleRunID = "fa3c57ae-d0fc-4b0a-b621-c55c92ea01aa"
		hiddenRunID  = "f2cc5399-d132-437a-a4e5-f49c6172f7f9"
	)
	type countMetric struct {
		MetricType  string  `json:"metric_type"`
		MetricName  string  `json:"metric_name"`
		MetricValue float64 `json:"metric_value"`
		KindID      *int32  `json:"kind_id"`
	}
	type countExtension struct {
		ExtensionID int32                  `json:"extension_id"`
		Metrics     map[string]countMetric `json:"metrics"`
	}
	type countRun struct {
		RunID      string                   `json:"run_id"`
		CreatedAt  time.Time                `json:"created_at"`
		Metrics    map[string]countMetric   `json:"metrics"`
		Extensions map[int32]countExtension `json:"extensions"`
	}
	var (
		ctx     = t.Context()
		harness = servertest.NewHarness(t, func(routerInst *router.Router, databaseInstance *database.BloodhoundDB) {
			modules.Register(modules.Deps{
				Router: routerInst, Pool: databaseInstance.Pool(), Graph: &graph.DatabaseSwitch{},
				DogTags:                 dogtags.NewTestService(dogtags.TestOverrides{Bools: map[dogtags.BoolDogTag]bool{dogtags.ETAC_ENABLED: true}}),
				ConfigUpdateSideEffects: databaseInstance,
				IdentityResolver:        auth.NewIdentityResolver(),
				RateLimitMiddleware:     func() mux.MiddlewareFunc { return middleware.DefaultRateLimitMiddleware(databaseInstance) },
			})
		})
		databaseInstance = harness.DB
		pool             = databaseInstance.Pool()
		olderCreatedAt   = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		visibleCreatedAt = olderCreatedAt.Add(time.Hour)
		hiddenCreatedAt  = visibleCreatedAt.Add(time.Hour)
		baseQuery        = fmt.Sprintf("?start=%s&end=%s", olderCreatedAt.Format(time.RFC3339), hiddenCreatedAt.Format(time.RFC3339))
		kindID           int32
		extensionID      int32
		otherExtensionID int32
	)
	collectorHealth, err := databaseInstance.GetFlagByKey(ctx, featureflags.FeatureCollectorHealth)
	require.NoError(t, err)
	collectorHealth.Enabled = true
	require.NoError(t, databaseInstance.SetFlag(ctx, collectorHealth))
	extensionManagement, err := databaseInstance.GetFlagByKey(ctx, appcfg.FeatureOpenGraphExtensionManagement)
	require.NoError(t, err)
	extensionManagement.Enabled = false
	require.NoError(t, databaseInstance.SetFlag(ctx, extensionManagement))

	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ('AggregationCountsEnvironment') RETURNING id`).Scan(&kindID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO schema_extensions (name, display_name, version, is_builtin, namespace) VALUES ('CountsPrimary', 'Counts Primary', '1.0.0', false, 'CPR') RETURNING id`).Scan(&extensionID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO schema_extensions (name, display_name, version, is_builtin, namespace) VALUES ('CountsSecondary', 'Counts Secondary', '1.0.0', false, 'CSC') RETURNING id`).Scan(&otherExtensionID))
	_, err = pool.Exec(ctx, `INSERT INTO data_quality_stats
		(run_id, schema_extension_id, schema_environment_kind_id, environment_id, metric_type, metric_name, metric_value, created_at) VALUES
		($1, $4, $6, 'visible', 'count', 'nodes', 2, $7),
		($2, $4, $6, 'visible', 'count', 'nodes', 7, $8),
		($2, $5, $6, 'visible', 'count', 'nodes', 5, $8),
		($2, $4, $6, 'hidden', 'count', 'nodes', 50, $8),
		($3, $4, $6, 'hidden', 'count', 'nodes', 100, $9)`,
		olderRunID, visibleRunID, hiddenRunID, extensionID, otherExtensionID, kindID,
		olderCreatedAt, visibleCreatedAt, hiddenCreatedAt)
	require.NoError(t, err)

	roles, err := databaseInstance.GetAllRoles(ctx, "", model.SQLFilter{})
	require.NoError(t, err)
	readRole, found := roles.FindByName(auth.RoleUser)
	require.True(t, found)
	readerToken := servertest.MintJWT(t, ctx, databaseInstance, harness.Auther, model.User{
		PrincipalName: "aggregation-counts-reader", EULAAccepted: true, Roles: model.Roles{readRole},
		EnvironmentTargetedAccessControl: []model.EnvironmentTargetedAccessControl{{EnvironmentID: "visible"}},
	})
	noPermissionToken := servertest.MintJWT(t, ctx, databaseInstance, harness.Auther, model.User{
		PrincipalName: "aggregation-counts-no-role", EULAAccepted: true,
	})
	visibleExtension := countExtension{ExtensionID: extensionID, Metrics: map[string]countMetric{
		"nodes": {MetricType: "count", MetricName: "nodes", MetricValue: 7},
	}}
	visibleRun := countRun{
		RunID: visibleRunID, CreatedAt: visibleCreatedAt,
		Metrics: map[string]countMetric{"nodes": {MetricType: "count", MetricName: "nodes", MetricValue: 12}},
		Extensions: map[int32]countExtension{
			extensionID: visibleExtension,
			otherExtensionID: {ExtensionID: otherExtensionID, Metrics: map[string]countMetric{
				"nodes": {MetricType: "count", MetricName: "nodes", MetricValue: 5},
			}},
		},
	}

	for _, testCase := range []struct {
		name        string
		query       string
		token       string
		setup       func(*testing.T)
		status      int
		count       int
		skip        int
		expectedRun *countRun
	}{
		{name: "unauthenticated", status: http.StatusUnauthorized},
		{name: "missing graph read permission", token: noPermissionToken, status: http.StatusForbidden},
		{
			name: "one requested extension does not exist", token: readerToken, status: http.StatusNotFound,
			query: fmt.Sprintf("&schema_extension_id=eq:%d&schema_extension_id=eq:2147483647", extensionID),
		},
		{
			name: "Collector Health is disabled", token: readerToken, status: http.StatusNotFound,
			setup: func(t *testing.T) {
				disabledFlag := collectorHealth
				disabledFlag.Enabled = false
				require.NoError(t, databaseInstance.SetFlag(ctx, disabledFlag))
				t.Cleanup(func() { require.NoError(t, databaseInstance.SetFlag(ctx, collectorHealth)) })
			},
		},
		{
			name: "scopes metrics and run count to accessible environments before paging", token: readerToken,
			query: "&limit=1", status: http.StatusOK, count: 2, expectedRun: &visibleRun,
		},
		{
			name: "matches any requested extension within the ETAC scope", token: readerToken, status: http.StatusOK, count: 2,
			query:       fmt.Sprintf("&schema_extension_id=eq:%d&schema_extension_id=eq:%d&limit=1", extensionID, otherExtensionID),
			expectedRun: &visibleRun,
		},
		{
			name: "filters by extension and pages by ascending run timestamp", token: readerToken,
			query: fmt.Sprintf("&schema_extension_id=eq:%d&sort_by=created_at&skip=1&limit=1", extensionID), status: http.StatusOK, count: 2, skip: 1,
			expectedRun: &countRun{
				RunID: visibleRunID, CreatedAt: visibleCreatedAt,
				Metrics:    visibleExtension.Metrics,
				Extensions: map[int32]countExtension{extensionID: visibleExtension},
			},
		},
		{
			name: "filters by run ID before counting", token: readerToken, status: http.StatusOK, count: 1,
			query: "&run_id=eq:" + visibleRunID + "&limit=1", expectedRun: &visibleRun,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.setup != nil {
				testCase.setup(t)
			}
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.Server.URL+path+baseQuery+testCase.query, nil)
			require.NoError(t, err)
			if testCase.token != "" {
				request.Header.Set("Authorization", "Bearer "+testCase.token)
			}
			response, err := harness.Server.Client().Do(request)
			require.NoError(t, err)
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, testCase.status, response.StatusCode, string(body))
			if testCase.expectedRun == nil {
				return
			}
			var envelope struct {
				Start time.Time `json:"start"`
				End   time.Time `json:"end"`
				Count int       `json:"count"`
				Limit int       `json:"limit"`
				Skip  int       `json:"skip"`
				Data  struct {
					Runs []countRun `json:"runs"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(body, &envelope))
			assert.Equal(t, olderCreatedAt, envelope.Start.UTC())
			assert.Equal(t, hiddenCreatedAt, envelope.End.UTC())
			assert.Equal(t, testCase.count, envelope.Count)
			assert.Equal(t, 1, envelope.Limit)
			assert.Equal(t, testCase.skip, envelope.Skip)
			require.Len(t, envelope.Data.Runs, 1)
			run := envelope.Data.Runs[0]
			run.CreatedAt = run.CreatedAt.UTC()
			assert.Equal(t, *testCase.expectedRun, run)
		})
	}
}

func TestE2E_GetDataQualityStatsCounts(t *testing.T) {
	const (
		path                = "/api/v2/data-quality-stats/counts"
		olderRunID          = "03e1fcd8-274e-4fb5-9dda-d759a012ecd2"
		middleRunID         = "8ab54e3a-38bd-4820-a2f3-01d4844be785"
		visibleRunID        = "fa3c57ae-d0fc-4b0a-b621-c55c92ea01aa"
		hiddenRunID         = "f2cc5399-d132-437a-a4e5-f49c6172f7f9"
		environmentID       = "tenant-1"
		otherEnvironmentID  = "tenant-2"
		hiddenEnvironmentID = "hidden"
		extensionID         = 42
		otherExtensionID    = 43
	)
	type countRun struct {
		RunID        string          `json:"run_id"`
		CreatedAt    time.Time       `json:"created_at"`
		Metrics      json.RawMessage `json:"metrics"`
		Environments json.RawMessage `json:"environments"`
	}
	var (
		ctx     = t.Context()
		harness = servertest.NewHarness(t, func(routerInst *router.Router, databaseInstance *database.BloodhoundDB) {
			modules.Register(modules.Deps{
				Router: routerInst, Pool: databaseInstance.Pool(), Graph: &graph.DatabaseSwitch{},
				DogTags:                 dogtags.NewTestService(dogtags.TestOverrides{Bools: map[dogtags.BoolDogTag]bool{dogtags.ETAC_ENABLED: true}}),
				ConfigUpdateSideEffects: databaseInstance,
				IdentityResolver:        auth.NewIdentityResolver(),
				RateLimitMiddleware:     func() mux.MiddlewareFunc { return middleware.DefaultRateLimitMiddleware(databaseInstance) },
			})
		})
		databaseInstance = harness.DB
		pool             = databaseInstance.Pool()
		start            = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		middleCreatedAt  = start.Add(time.Hour)
		visibleCreatedAt = middleCreatedAt.Add(time.Hour)
		end              = visibleCreatedAt.Add(time.Hour)
		baseQuery        = fmt.Sprintf("?start=%s&end=%s&limit=1", start.Format(time.RFC3339), end.Format(time.RFC3339))
		kindID           int32
		otherKindID      int32
	)
	collectorHealth, err := databaseInstance.GetFlagByKey(ctx, featureflags.FeatureCollectorHealth)
	require.NoError(t, err)
	collectorHealth.Enabled = true
	require.NoError(t, databaseInstance.SetFlag(ctx, collectorHealth))
	extensionManagement, err := databaseInstance.GetFlagByKey(ctx, appcfg.FeatureOpenGraphExtensionManagement)
	require.NoError(t, err)
	extensionManagement.Enabled = false
	require.NoError(t, databaseInstance.SetFlag(ctx, extensionManagement))

	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ('StatsCountsEnvironment') RETURNING id`).Scan(&kindID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ('OtherStatsCountsEnvironment') RETURNING id`).Scan(&otherKindID))
	stat := func(runID, environmentID string, createdAt time.Time, extensionID, kindID int32, value float64) model.DataQualityStat {
		return model.DataQualityStat{
			Serial: model.Serial{Basic: model.Basic{CreatedAt: createdAt}}, RunID: runID, EnvironmentID: environmentID,
			SchemaExtensionID: extensionID, SchemaEnvironmentKindID: kindID,
			MetricType: model.DataQualityMetricTypeNode, MetricName: "users", MetricValue: value,
		}
	}
	_, err = databaseInstance.CreateDataQualityStats(ctx, model.DataQualityStats{
		stat(olderRunID, environmentID, start, extensionID, kindID, 2),
		stat(middleRunID, otherEnvironmentID, middleCreatedAt, otherExtensionID, otherKindID, 3),
		stat(visibleRunID, environmentID, visibleCreatedAt, extensionID, kindID, 7),
		stat(visibleRunID, otherEnvironmentID, visibleCreatedAt, otherExtensionID, otherKindID, 5),
		stat(visibleRunID, hiddenEnvironmentID, visibleCreatedAt, extensionID, kindID, 50),
		stat(hiddenRunID, hiddenEnvironmentID, end, extensionID, kindID, 100),
	})
	require.NoError(t, err)

	roles, err := databaseInstance.GetAllRoles(ctx, "", model.SQLFilter{})
	require.NoError(t, err)
	readRole, found := roles.FindByName(auth.RoleUser)
	require.True(t, found)
	readerToken := servertest.MintJWT(t, ctx, databaseInstance, harness.Auther, model.User{
		PrincipalName: "stats-counts-reader", EULAAccepted: true, Roles: model.Roles{readRole},
		EnvironmentTargetedAccessControl: []model.EnvironmentTargetedAccessControl{{EnvironmentID: environmentID}, {EnvironmentID: otherEnvironmentID}},
	})
	noPermissionToken := servertest.MintJWT(t, ctx, databaseInstance, harness.Auther, model.User{
		PrincipalName: "stats-counts-no-role", EULAAccepted: true,
	})
	visibleEnvironmentJSON := fmt.Sprintf(`{"environment_id":%q,"extension_id":%d,"environment_kind_id":%d,
		"metrics":{"users":{"metric_type":"node","metric_name":"users","metric_value":7,"kind_id":null}}}`, environmentID, extensionID, kindID)
	otherEnvironmentJSON := fmt.Sprintf(`{"environment_id":%q,"extension_id":%d,"environment_kind_id":%d,
		"metrics":{"users":{"metric_type":"node","metric_name":"users","metric_value":5,"kind_id":null}}}`, otherEnvironmentID, otherExtensionID, otherKindID)
	visibleRunMetrics := `{"users":{"metric_type":"node","metric_name":"users","metric_value":12,"kind_id":null}}`
	visibleRunEnvironments := fmt.Sprintf(`{%q:%s,%q:%s}`, environmentID, visibleEnvironmentJSON, otherEnvironmentID, otherEnvironmentJSON)

	for _, testCase := range []struct {
		name         string
		query        string
		token        string
		setup        func(*testing.T)
		status       int
		count        int
		skip         int
		metrics      string
		environments string
	}{
		{name: "unauthenticated", status: http.StatusUnauthorized},
		{name: "missing graph read permission", token: noPermissionToken, status: http.StatusForbidden},
		{
			name: "Collector Health is disabled", token: readerToken, status: http.StatusNotFound,
			setup: func(t *testing.T) {
				disabledFlag := collectorHealth
				disabledFlag.Enabled = false
				require.NoError(t, databaseInstance.SetFlag(ctx, disabledFlag))
				t.Cleanup(func() { require.NoError(t, databaseInstance.SetFlag(ctx, collectorHealth)) })
			},
		},
		{
			name: "scopes totals and pages complete runs", token: readerToken, status: http.StatusOK, count: 3,
			metrics: visibleRunMetrics, environments: visibleRunEnvironments,
		},
		{
			name: "matches any requested environment within the ETAC scope", token: readerToken, status: http.StatusOK, count: 3,
			query:   "&environment_id=eq:" + environmentID + "&environment_id=eq:" + otherEnvironmentID + "&environment_id=eq:" + hiddenEnvironmentID,
			metrics: visibleRunMetrics, environments: visibleRunEnvironments,
		},
		{
			name: "matches any requested run within the ETAC scope", token: readerToken, status: http.StatusOK, count: 2,
			query:   "&run_id=eq:" + olderRunID + "&run_id=eq:" + visibleRunID + "&run_id=eq:" + hiddenRunID,
			metrics: visibleRunMetrics, environments: visibleRunEnvironments,
		},
		{
			name: "filters to one allowed environment before counting and paging", token: readerToken, status: http.StatusOK, count: 2, skip: 1,
			query:        "&environment_id=eq:" + environmentID + "&sort_by=created_at&skip=1",
			metrics:      `{"users":{"metric_type":"node","metric_name":"users","metric_value":7,"kind_id":null}}`,
			environments: fmt.Sprintf(`{%q:%s}`, environmentID, visibleEnvironmentJSON),
		},
		{name: "an environment outside the ETAC scope returns an empty page", token: readerToken, status: http.StatusOK, query: "&environment_id=eq:" + hiddenEnvironmentID},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.setup != nil {
				testCase.setup(t)
			}
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.Server.URL+path+baseQuery+testCase.query, nil)
			require.NoError(t, err)
			if testCase.token != "" {
				request.Header.Set("Authorization", "Bearer "+testCase.token)
			}
			response, err := harness.Server.Client().Do(request)
			require.NoError(t, err)
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, testCase.status, response.StatusCode, string(body))
			if testCase.status != http.StatusOK {
				return
			}
			var envelope struct {
				Start time.Time `json:"start"`
				End   time.Time `json:"end"`
				Count int       `json:"count"`
				Limit int       `json:"limit"`
				Skip  int       `json:"skip"`
				Data  struct {
					Runs []countRun `json:"runs"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(body, &envelope))
			assert.Equal(t, start, envelope.Start.UTC())
			assert.Equal(t, end, envelope.End.UTC())
			assert.Equal(t, testCase.count, envelope.Count)
			assert.Equal(t, 1, envelope.Limit)
			assert.Equal(t, testCase.skip, envelope.Skip)
			if testCase.count == 0 {
				assert.Equal(t, []countRun{}, envelope.Data.Runs)
				return
			}
			require.Len(t, envelope.Data.Runs, 1)
			run := envelope.Data.Runs[0]
			assert.Equal(t, visibleRunID, run.RunID)
			assert.Equal(t, visibleCreatedAt, run.CreatedAt.UTC())
			assert.JSONEq(t, testCase.metrics, string(run.Metrics))
			assert.JSONEq(t, testCase.environments, string(run.Environments))
		})
	}
}
