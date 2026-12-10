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
	"errors"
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
	"github.com/stretchr/testify/require"
)

func TestHandlers_ListDataQualityStatsCounts(t *testing.T) {
	t.Parallel()
	const route = "/api/v2/data-quality-stats/counts"
	var (
		user           = model.User{PrincipalName: "reader"}
		sortItems      = params.SortItems{{Field: "created_at", Direction: params.Ascending}}
		explicitWindow = "?start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z"
		timeFilters    = params.Filters{
			"created_at": {
				{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: "2026-01-01T00:00:00Z"},
				{Field: "created_at", Operator: params.LessThanOrEquals, Value: "2026-01-02T00:00:00Z"},
			},
		}
		queryFilters = params.Filters{
			"environment_id": {{Field: "environment_id", Operator: params.Equals, Value: "tenant-123", SetOperator: params.FilterAnd, IsStringData: true}},
			"created_at":     timeFilters["created_at"],
		}
		firstRunID             = "956c52ee-6676-4515-8b76-0974ed066551"
		secondRunID            = "ac1a8569-30cb-415b-8912-4555c02a4dbd"
		firstTimestamp         = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		secondTimestamp        = firstTimestamp.Add(time.Hour)
		environmentID          = "tenant-123"
		otherEnvironmentID     = "tenant-456"
		extensionID            = int32(42)
		otherExtensionID       = int32(43)
		environmentKindID      = int32(10)
		otherEnvironmentKindID = int32(11)
		kindID                 = int32(12)
		stats                  = []services.DataQualityStatsCounts{
			{RunID: firstRunID, CreatedAt: firstTimestamp, EnvironmentID: &environmentID, SchemaExtensionID: &extensionID, SchemaEnvironmentKindID: &environmentKindID, MetricType: "node", MetricName: "User", MetricValue: 5, KindID: &kindID},
			{RunID: firstRunID, CreatedAt: firstTimestamp, EnvironmentID: &environmentID, SchemaExtensionID: &otherExtensionID, SchemaEnvironmentKindID: &otherEnvironmentKindID, MetricType: "node", MetricName: "User", MetricValue: 2, KindID: &kindID},
			{RunID: firstRunID, CreatedAt: firstTimestamp, EnvironmentID: &otherEnvironmentID, SchemaExtensionID: &otherExtensionID, SchemaEnvironmentKindID: &otherEnvironmentKindID, MetricType: "node", MetricName: "User", MetricValue: 7},
			{RunID: firstRunID, CreatedAt: firstTimestamp, MetricType: "node", MetricName: "User", MetricValue: 14, KindID: &kindID},
			{RunID: secondRunID, CreatedAt: secondTimestamp, EnvironmentID: &environmentID, SchemaExtensionID: &extensionID, SchemaEnvironmentKindID: &environmentKindID, MetricType: "node", MetricName: "User", MetricValue: 4},
			{RunID: secondRunID, CreatedAt: secondTimestamp, MetricType: "node", MetricName: "User", MetricValue: 4},
		}
	)
	for _, testCase := range []struct {
		name    string
		query   string
		filters params.Filters
		status  int
		stats   []services.DataQualityStatsCounts
		count   int
		err     error
		body    string
	}{
		{
			name: "renders run totals and combines metrics for the same environment ID", query: explicitWindow, filters: timeFilters,
			status: http.StatusOK, stats: stats, count: 5,
			body: `{
				"start":"2026-01-01T00:00:00Z", "end":"2026-01-02T00:00:00Z", "count":5, "limit":7, "skip":3,
				"data":{"runs":[
					{
						"run_id":"956c52ee-6676-4515-8b76-0974ed066551", "created_at":"2026-01-01T00:00:00Z",
						"metrics":{"User":{"metric_type":"node","metric_name":"User","metric_value":14,"kind_id":12}},
						"environments":{
							"tenant-123":{"environment_id":"tenant-123","extension_id":42,"environment_kind_id":10,"metrics":{"User":{"metric_type":"node","metric_name":"User","metric_value":7,"kind_id":12}}},
							"tenant-456":{"environment_id":"tenant-456","extension_id":43,"environment_kind_id":11,"metrics":{"User":{"metric_type":"node","metric_name":"User","metric_value":7,"kind_id":null}}}
						}
					},
					{
						"run_id":"ac1a8569-30cb-415b-8912-4555c02a4dbd", "created_at":"2026-01-01T01:00:00Z",
						"metrics":{"User":{"metric_type":"node","metric_name":"User","metric_value":4,"kind_id":null}},
						"environments":{"tenant-123":{"environment_id":"tenant-123","extension_id":42,"environment_kind_id":10,"metrics":{"User":{"metric_type":"node","metric_name":"User","metric_value":4,"kind_id":null}}}}
					}
				]}
			}`,
		},
		{
			name: "forwards the environment filter and retains the total on an empty page", query: explicitWindow + "&environment_id=eq:tenant-123", filters: queryFilters,
			status: http.StatusOK, count: 2,
			body: `{"start":"2026-01-01T00:00:00Z","end":"2026-01-02T00:00:00Z","count":2,"limit":7,"skip":3,"data":{"runs":[]}}`,
		},
		{
			name: "ETAC lookup failure", query: explicitWindow + "&environment_id=eq:tenant-123", filters: queryFilters,
			status: http.StatusInternalServerError, err: errors.New("environment access lookup failed"),
		},
		{
			name: "invalid query", query: explicitWindow, filters: timeFilters,
			status: http.StatusBadRequest, err: services.ErrInvalidQuery,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				service  = mocks.NewMockDataQuality(t)
				request  = httptest.NewRequest(http.MethodGet, route+testCase.query, nil)
				recorder = httptest.NewRecorder()
			)
			request = bhctx.SetRequestContext(request, &bhctx.Context{AuthCtx: auth.Context{Owner: user}, Sort: sortItems, Skip: 3, Limit: 7})
			service.EXPECT().ListDataQualityStatsCounts(request.Context(), &user, testCase.filters, sortItems, 3, 7).Return(testCase.stats, testCase.count, testCase.err).Once()
			handler := handlers.NewHandlers(service)
			middleware.FilterMiddleware(handlers.DataQualityStatsCountsView{}, params.QueryParameterStart, params.QueryParameterEnd)(http.HandlerFunc(handler.ListDataQualityStatsCounts)).ServeHTTP(recorder, request)
			require.Equal(t, testCase.status, recorder.Code)
			if testCase.body != "" {
				assert.JSONEq(t, testCase.body, recorder.Body.String())
			}
		})
	}
}
