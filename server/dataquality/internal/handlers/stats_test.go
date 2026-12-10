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

	"github.com/specterops/bloodhound/cmd/api/src/api/middleware"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/handlers"
	"github.com/specterops/bloodhound/server/dataquality/internal/handlers/mocks"
	"github.com/stretchr/testify/assert"
)

func TestHandlers_ListDataQualityStatsCounts(t *testing.T) {
	t.Parallel()
	var (
		service     = mocks.NewMockDataQuality(t)
		request     = httptest.NewRequest(http.MethodGet, "/api/v2/data-quality-stats/counts?environment_id=eq:tenant-123&start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z", nil)
		recorder    = httptest.NewRecorder()
		user        = model.User{PrincipalName: "reader"}
		sortItems   = params.SortItems{{Field: "created_at", Direction: params.Ascending}}
		lookupError = errors.New("environment access lookup failed")
		filters     = params.Filters{
			"environment_id": {{Field: "environment_id", Operator: params.Equals, Value: "tenant-123", SetOperator: params.FilterAnd, IsStringData: true}},
			"created_at": {
				{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: "2026-01-01T00:00:00Z"},
				{Field: "created_at", Operator: params.LessThanOrEquals, Value: "2026-01-02T00:00:00Z"},
			},
		}
	)
	request = bhctx.SetRequestContext(request, &bhctx.Context{AuthCtx: auth.Context{Owner: user}, Sort: sortItems, Skip: 3, Limit: 7})
	service.EXPECT().ListDataQualityStatsCounts(request.Context(), &user, filters, sortItems, 3, 7).Return(nil, 0, lookupError).Once()
	handler := handlers.NewHandlers(service)
	middleware.FilterMiddleware(handlers.DataQualityStatsCountsView{}, params.QueryParameterStart, params.QueryParameterEnd)(http.HandlerFunc(handler.ListDataQualityStatsCounts)).ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusInternalServerError, recorder.Code)
}
