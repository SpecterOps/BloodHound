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

package handlers_test

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/api/middleware"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/handlers"
	"github.com/specterops/bloodhound/server/dataquality/internal/handlers/mocks"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestBuildAggregationsViewOmitsZeroTimeBounds(t *testing.T) {
	t.Parallel()
	view := handlers.BuildAggregationsView(nil, time.Time{}, time.Time{}, 0, 0, 1000)
	encoded, err := view.JSONView()
	require.NoError(t, err)
	assert.JSONEq(t, `{"count":0,"limit":1000,"skip":0,"data":null}`, string(encoded))
}

func TestHandlers_ListAggregations(t *testing.T) {
	t.Parallel()
	var (
		start             = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		end               = start.Add(time.Hour)
		environmentKindID = new(int32(10))
		sortItems         = params.SortItems{{Field: "updated_at", Direction: params.Descending}}
		query             = params.Filters{
			"schema_extension_id": {{Field: "schema_extension_id", Operator: params.Equals, Value: "42"}},
			"created_at": {
				{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: start.Format(time.RFC3339Nano)},
				{Field: "created_at", Operator: params.LessThanOrEquals, Value: end.Format(time.RFC3339Nano)},
			},
		}
		scopedURL = "/api/v2/data-quality-stats-aggregations?schema_environment_kind_id=10&schema_extension_id=42&start=2026-01-01T00:00:00Z&end=2026-01-01T01:00:00Z"
		baseURL   = scopedURL + "&sort_by=-updated_at"
	)
	testCases := []struct {
		name      string
		url       string
		setupMock func(*mocks.MockDataQuality, *http.Request)
		status    int
	}{
		{name: "forwards query and builds envelope", url: baseURL, status: 200, setupMock: func(service *mocks.MockDataQuality, request *http.Request) {
			service.EXPECT().ListAggregations(request.Context(), environmentKindID, query, sortItems, 3, 7).Return([]services.Aggregation{{ID: new(int32(1)), RunID: "run", SchemaExtensionID: 42, SchemaEnvironmentKindID: new(int32(10)), MetricType: "count", MetricName: "nodes", MetricValue: 1.5, CreatedAt: start, UpdatedAt: end}}, 42, nil).Once()
		}},
		{name: "filters node metrics by run and either name", url: scopedURL + "&run_id=eq:run&metric_type=eq:node&metric_name=eq:User&metric_name=eq:Computer&sort_by=-metric_value", status: 200, setupMock: func(service *mocks.MockDataQuality, request *http.Request) {
			filters := maps.Clone(query)
			filters["run_id"] = []params.Filter{{Field: "run_id", Operator: params.Equals, Value: "run", SetOperator: params.FilterAnd, IsStringData: true}}
			filters["metric_type"] = []params.Filter{{Field: "metric_type", Operator: params.Equals, Value: "node", SetOperator: params.FilterAnd, IsStringData: true}}
			filters["metric_name"] = []params.Filter{
				{Field: "metric_name", Operator: params.Equals, Value: "User", SetOperator: params.FilterOr, IsStringData: true},
				{Field: "metric_name", Operator: params.Equals, Value: "Computer", SetOperator: params.FilterOr, IsStringData: true},
			}
			service.EXPECT().ListAggregations(request.Context(), environmentKindID, filters, params.SortItems{{Field: "metric_value", Direction: params.Descending}}, 3, 7).
				Return([]services.Aggregation{{RunID: "run", MetricType: "node", MetricName: "User", MetricValue: 1.5}}, 42, nil).Once()
		}},
		{name: "rejects unsupported metric name operator", url: baseURL + "&metric_name=neq:User", status: 400},
		{name: "rejects unknown filter field", url: baseURL + "&unknown=eq:User", status: 400},
		{name: "missing extension", url: baseURL, status: 404, setupMock: func(service *mocks.MockDataQuality, request *http.Request) {
			service.EXPECT().ListAggregations(request.Context(), environmentKindID, query, sortItems, 3, 7).Return(nil, 0, services.ErrExtensionNotFound).Once()
		}},
		{name: "database fails", url: baseURL, status: 500, setupMock: func(service *mocks.MockDataQuality, request *http.Request) {
			service.EXPECT().ListAggregations(request.Context(), environmentKindID, query, sortItems, 3, 7).Return(nil, 0, errors.New("private database failure")).Once()
		}},
		{name: "invalid query", url: baseURL, status: 400, setupMock: func(service *mocks.MockDataQuality, request *http.Request) {
			service.EXPECT().ListAggregations(request.Context(), environmentKindID, query, sortItems, 3, 7).Return(nil, 0, services.ErrInvalidQuery).Once()
		}},
		{name: "omitted kind requests cross-kind totals", url: "/?schema_extension_id=42&start=2026-01-01T00:00:00Z&end=2026-01-01T01:00:00Z&sort_by=-updated_at", status: 200, setupMock: func(service *mocks.MockDataQuality, request *http.Request) {
			service.EXPECT().ListAggregations(request.Context(), (*int32)(nil), query, sortItems, 3, 7).
				Return([]services.Aggregation{{RunID: "run", SchemaExtensionID: 42, MetricType: "node", MetricName: "User", MetricValue: 1.5}}, 42, nil).Once()
		}},
		{name: "empty kind", url: "/?schema_environment_kind_id=", status: 400},
		{name: "invalid kind", url: "/?schema_environment_kind_id=abc", status: 400},
		{name: "kind overflow", url: "/?schema_environment_kind_id=2147483648", status: 400},
		{name: "extension overflow", url: "/?schema_environment_kind_id=10&schema_extension_id=2147483648", status: 400},
		{name: "invalid start", url: "/?schema_environment_kind_id=10&start=bad", status: 400},
		{name: "invalid end", url: "/?schema_environment_kind_id=10&end=bad", status: 400},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				service           = mocks.NewMockDataQuality(t)
				request           = httptest.NewRequest(http.MethodGet, testCase.url, nil)
				bloodhoundContext = &bhctx.Context{Skip: 3, Limit: 7}
				recorder          = httptest.NewRecorder()
			)
			request = request.WithContext(bhctx.Set(request.Context(), bloodhoundContext))
			if testCase.setupMock != nil {
				testCase.setupMock(service, request)
			}
			view := handlers.AggregationsView{}
			handler := middleware.FilterMiddleware(view, params.QueryParameterStart, params.QueryParameterEnd)(http.HandlerFunc(handlers.NewHandlers(service).ListAggregations))
			middleware.SortMiddleware(view)(handler).ServeHTTP(recorder, request)
			require.Equal(t, testCase.status, recorder.Code)
			if testCase.status == 200 {
				var view handlers.AggregationsView
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &view))
				require.NotNil(t, view.Start)
				assert.Equal(t, start, *view.Start)
				require.NotNil(t, view.End)
				assert.Equal(t, end, *view.End)
				assert.Equal(t, 42, view.Count)
				assert.Equal(t, 7, view.Limit)
				assert.Equal(t, 3, view.Skip)
				require.Len(t, view.Data, 1)
				assert.Equal(t, 1.5, view.Data[0].MetricValue)
				assert.Nil(t, view.Data[0].KindID)
			} else {
				assert.Contains(t, recorder.Body.String(), `"http_status":`)
				assert.NotContains(t, recorder.Body.String(), "private database failure")
			}
		})
	}
}

func TestHandlers_ListAggregationCounts(t *testing.T) {
	t.Parallel()
	const route = "/api/v2/data-quality-stats-aggregations/counts"
	var (
		user           = model.User{PrincipalName: "reader"}
		explicitWindow = "?start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z"
		sortItems      = params.SortItems{{Field: "created_at", Direction: params.Ascending}}
		paging         = params.Paging{Skip: 3, Limit: 7}
		timeFilters    = params.Filters{
			"created_at": {
				{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: "2026-01-01T00:00:00Z"},
				{Field: "created_at", Operator: params.LessThanOrEquals, Value: "2026-01-02T00:00:00Z"},
			},
		}
		queryFilters = params.Filters{
			"schema_extension_id": {{Field: "schema_extension_id", Operator: params.Equals, Value: "42", SetOperator: params.FilterOr}},
			"created_at":          timeFilters["created_at"],
		}
		firstRunID       = "956c52ee-6676-4515-8b76-0974ed066551"
		secondRunID      = "ac1a8569-30cb-415b-8912-4555c02a4dbd"
		firstTimestamp   = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		secondTimestamp  = firstTimestamp.Add(time.Hour)
		extensionID      = int32(42)
		otherExtensionID = int32(43)
		kindID           = int32(10)
		aggregations     = []services.AggregationCounts{
			{RunID: firstRunID, CreatedAt: firstTimestamp, SchemaExtensionID: &extensionID, MetricType: "node", MetricName: "User", MetricValue: 5, KindID: &kindID},
			{RunID: firstRunID, CreatedAt: firstTimestamp, SchemaExtensionID: &otherExtensionID, MetricType: "node", MetricName: "User", MetricValue: 9, KindID: &kindID},
			{RunID: firstRunID, CreatedAt: firstTimestamp, MetricType: "node", MetricName: "User", MetricValue: 14, KindID: &kindID},
			{RunID: secondRunID, CreatedAt: secondTimestamp, SchemaExtensionID: &extensionID, MetricType: "node", MetricName: "User", MetricValue: 4},
			{RunID: secondRunID, CreatedAt: secondTimestamp, MetricType: "node", MetricName: "User", MetricValue: 4},
		}
		testCases = []struct {
			name      string
			query     string
			user      auth.Context
			sort      params.SortItems
			paging    params.Paging
			setupMock func(*mocks.MockDataQuality, *http.Request)
			status    int
			body      string
		}{
			{
				name:   "renders each run and its extension and run-wide metrics",
				query:  explicitWindow,
				user:   auth.Context{Owner: user},
				sort:   sortItems,
				paging: paging,
				status: http.StatusOK,
				setupMock: func(service *mocks.MockDataQuality, request *http.Request) {
					service.EXPECT().ListAggregationCounts(request.Context(), &user, timeFilters, sortItems, paging.Skip, paging.Limit).Return(aggregations, 5, nil).Once()
				},
				body: `{
					"start": "2026-01-01T00:00:00Z", "end": "2026-01-02T00:00:00Z", "count": 5, "limit": 7, "skip": 3,
					"data": {"runs": [
						{
							"run_id": "956c52ee-6676-4515-8b76-0974ed066551", "created_at": "2026-01-01T00:00:00Z",
							"metrics": {"User": {"metric_type": "node", "metric_name": "User", "metric_value": 14, "kind_id": 10}},
							"extensions": {
								"42": {"extension_id": 42, "metrics": {"User": {"metric_type": "node", "metric_name": "User", "metric_value": 5, "kind_id": 10}}},
								"43": {"extension_id": 43, "metrics": {"User": {"metric_type": "node", "metric_name": "User", "metric_value": 9, "kind_id": 10}}}
							}
						},
						{
							"run_id": "ac1a8569-30cb-415b-8912-4555c02a4dbd", "created_at": "2026-01-01T01:00:00Z",
							"metrics": {"User": {"metric_type": "node", "metric_name": "User", "metric_value": 4, "kind_id": null}},
							"extensions": {"42": {"extension_id": 42, "metrics": {"User": {"metric_type": "node", "metric_name": "User", "metric_value": 4, "kind_id": null}}}}
						}
					]}
				}`,
			},
			{
				name:   "forwards extension and preserves the total on an empty page",
				query:  explicitWindow + "&schema_extension_id=eq:42",
				user:   auth.Context{Owner: user},
				sort:   sortItems,
				paging: paging,
				status: http.StatusOK,
				setupMock: func(service *mocks.MockDataQuality, request *http.Request) {
					service.EXPECT().ListAggregationCounts(request.Context(), &user, queryFilters, sortItems, paging.Skip, paging.Limit).Return(nil, 2, nil).Once()
				},
				body: `{"start":"2026-01-01T00:00:00Z","end":"2026-01-02T00:00:00Z","count":2,"limit":7,"skip":3,"data":{"runs":[]}}`,
			},
			{
				name:   "defaults to the last 30 days",
				user:   auth.Context{Owner: user},
				paging: params.Paging{Limit: 1000},
				status: http.StatusOK,
				setupMock: func(service *mocks.MockDataQuality, request *http.Request) {
					before := time.Now()
					service.EXPECT().ListAggregationCounts(request.Context(), &user, mock.MatchedBy(func(filters params.Filters) bool {
						bounds := filters["created_at"]
						if len(filters) != 1 || len(bounds) != 2 {
							return false
						}
						start, startErr := time.Parse(time.RFC3339Nano, bounds[0].Value)
						end, endErr := time.Parse(time.RFC3339Nano, bounds[1].Value)
						return startErr == nil && endErr == nil && !end.Before(before) && !end.After(time.Now()) &&
							start.Sub(end) == params.DefaultTimeRangeDuration
					}), params.SortItems(nil), 0, 1000).Return(nil, 0, nil).Once()
				},
			},
			{name: "unsupported extension predicate", query: "?schema_extension_id=neq:42", user: auth.Context{Owner: user}, status: http.StatusBadRequest},
			{name: "invalid start", query: "?start=bad", user: auth.Context{Owner: user}, status: http.StatusBadRequest},
			{name: "invalid end", query: "?end=bad", user: auth.Context{Owner: user}, status: http.StatusBadRequest},
			{name: "missing caller", status: http.StatusUnauthorized},
		}
	)

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				service  = mocks.NewMockDataQuality(t)
				request  = httptest.NewRequest(http.MethodGet, route+testCase.query, nil)
				recorder = httptest.NewRecorder()
			)
			request = bhctx.SetRequestContext(request, &bhctx.Context{
				AuthCtx: testCase.user,
				Sort:    testCase.sort,
				Skip:    testCase.paging.Skip,
				Limit:   testCase.paging.Limit,
			})
			if testCase.setupMock != nil {
				testCase.setupMock(service, request)
			}
			handler := handlers.NewHandlers(service)
			middleware.FilterMiddleware(handlers.AggregationCountsView{}, params.QueryParameterStart, params.QueryParameterEnd)(http.HandlerFunc(handler.ListAggregationCounts)).ServeHTTP(recorder, request)
			require.Equal(t, testCase.status, recorder.Code)
			if testCase.body != "" {
				assert.JSONEq(t, testCase.body, recorder.Body.String())
			}
		})
	}
}
