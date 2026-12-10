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

package handlers

import (
	"fmt"
	"net/http"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/responses"
)

type DataQualityStatsCountsView struct{}

func (s DataQualityStatsCountsView) ValidFilters() map[string]params.FilterableField {
	return map[string]params.FilterableField{
		api.QueryParameterEnvironmentId: {Operators: []params.FilterOperator{params.Equals}, IsStringData: true},
	}
}

func (s DataQualityStatsCountsView) IsSortable(field string) bool {
	return field == filterCreatedAt
}

func (s *Handlers) ListDataQualityStatsCounts(response http.ResponseWriter, request *http.Request) {
	var (
		ctx                      = request.Context()
		bhCtx                    = bhctx.Get(ctx)
		queryParams              = request.URL.Query()
		defaultEnd, defaultStart = params.DefaultTimeRange()
	)

	if user, found := auth.GetUserFromAuthCtx(bhCtx.AuthCtx); !found {
		responses.WriteError(ctx, http.StatusUnauthorized, "not authenticated", response)
	} else if start, err := params.ParseTimeQueryParameter(queryParams, params.QueryParameterStart, defaultStart); err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, fmt.Sprintf(errorInvalidRFC3339, queryParams[params.QueryParameterStart]), response)
	} else if end, err := params.ParseTimeQueryParameter(queryParams, params.QueryParameterEnd, defaultEnd); err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, fmt.Sprintf(errorInvalidRFC3339, queryParams[params.QueryParameterEnd]), response)
	} else {
		bhCtx.Filters[filterCreatedAt] = applyCreatedAtFilter(start, end)
		if _, _, err := s.service.ListDataQualityStatsCounts(ctx, &user, bhCtx.Filters, bhCtx.Sort, bhCtx.Skip, bhCtx.Limit); err != nil {
			responses.WriteInternalServerError(ctx, err, response)
		} else {
			responses.WriteError(ctx, http.StatusNotImplemented, http.StatusText(http.StatusNotImplemented), response)
		}
	}
}
