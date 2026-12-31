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
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/responses"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
)

type DataQualityStatsCountsView struct {
	Runs []DataQualityStatsCountRunView `json:"runs"`
}

type DataQualityStatsCountRunView struct {
	RunID        string                                          `json:"run_id"`
	CreatedAt    time.Time                                       `json:"created_at"`
	Metrics      map[string]DataQualityCountMetricView           `json:"metrics"`
	Environments map[string]DataQualityStatsCountEnvironmentView `json:"environments"`
}

type DataQualityStatsCountEnvironmentView struct {
	EnvironmentID     string                                `json:"environment_id"`
	ExtensionID       int32                                 `json:"extension_id"`
	EnvironmentKindID int32                                 `json:"environment_kind_id"`
	Metrics           map[string]DataQualityCountMetricView `json:"metrics"`
}

type DataQualityCountMetricView struct {
	MetricType  string  `json:"metric_type"`
	MetricName  string  `json:"metric_name"`
	MetricValue float64 `json:"metric_value"`
	KindID      *int32  `json:"kind_id"`
}

func (s DataQualityStatsCountsView) ValidFilters() map[string]params.FilterableField {
	return map[string]params.FilterableField{
		api.QueryParameterEnvironmentId: {Operators: []params.FilterOperator{params.Equals}, SetOperator: params.FilterOr, IsStringData: true},
		filterRunID:                     {Operators: []params.FilterOperator{params.Equals}, SetOperator: params.FilterOr, IsStringData: true},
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
		if stats, count, err := s.service.ListDataQualityStatsCounts(ctx, &user, bhCtx.Filters, bhCtx.Sort, bhCtx.Skip, bhCtx.Limit); errors.Is(err, services.ErrInvalidQuery) {
			responses.WriteError(ctx, http.StatusBadRequest, "invalid data quality stats counts query", response)
		} else if err != nil {
			responses.WriteInternalServerError(ctx, err, response)
		} else {
			api.WriteResponseWrapperWithTimeWindowAndPagination(ctx, buildDataQualityStatsCountsView(stats), start, end, bhCtx.Limit, bhCtx.Skip, count, http.StatusOK, response)
		}
	}
}

func buildDataQualityStatsCountsView(stats []services.DataQualityStatsCounts) DataQualityStatsCountsView {
	var (
		result          = DataQualityStatsCountsView{Runs: []DataQualityStatsCountRunView{}}
		runIndexByRunID = make(map[string]int)
	)

	for _, stat := range stats {
		runIndex, exists := runIndexByRunID[stat.RunID]
		if !exists {
			runIndex = len(result.Runs)
			runIndexByRunID[stat.RunID] = runIndex
			result.Runs = append(result.Runs, DataQualityStatsCountRunView{
				RunID:        stat.RunID,
				CreatedAt:    stat.CreatedAt,
				Metrics:      make(map[string]DataQualityCountMetricView),
				Environments: make(map[string]DataQualityStatsCountEnvironmentView),
			})
		}

		run := &result.Runs[runIndex]
		metrics := run.Metrics // Run-wide rows use this map by default.
		if stat.EnvironmentID != nil {
			environmentID := *stat.EnvironmentID
			environment, exists := run.Environments[environmentID]
			if !exists {
				environment = DataQualityStatsCountEnvironmentView{
					EnvironmentID:     environmentID,
					ExtensionID:       *stat.SchemaExtensionID,
					EnvironmentKindID: *stat.SchemaEnvironmentKindID,
					Metrics:           make(map[string]DataQualityCountMetricView),
				}
				run.Environments[environmentID] = environment
			}
			metrics = environment.Metrics // Redirect the shared write below to this environment's map.
		}

		// SQL keeps distinct extension and kind pairs. The response totals by environment ID and keeps the pair of
		// whichever row arrives first.
		if metric, exists := metrics[stat.MetricName]; exists {
			metric.MetricValue += stat.MetricValue
			metrics[stat.MetricName] = metric
		} else {
			metrics[stat.MetricName] = DataQualityCountMetricView{
				MetricType:  stat.MetricType,
				MetricName:  stat.MetricName,
				MetricValue: stat.MetricValue,
				KindID:      stat.KindID,
			}
		}
	}
	return result
}
