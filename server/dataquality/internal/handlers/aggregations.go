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
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/responses"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
)

const (
	queryParamSchemaEnvironmentKindID = "schema_environment_kind_id"
	queryParamSchemaExtensionID       = "schema_extension_id"
	errorInvalidRFC3339               = "invalid RFC-3339 datetime format: %v"
)

type AggregationView struct {
	RunID             string    `json:"run_id"`
	ExtensionID       int32     `json:"extension_id"`
	EnvironmentKindID int32     `json:"environment_kind_id"`
	MetricType        string    `json:"metric_type"`
	MetricName        string    `json:"metric_name"`
	MetricValue       float64   `json:"metric_value"`
	KindID            *int32    `json:"kind_id"`
	ID                int32     `json:"id"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	// The legacy Serial model exposes sql.NullTime even though deleted rows are excluded.
	DeletedAt sql.NullTime `json:"deleted_at"`
}

// AggregationsView owns the complete time-windowed, paginated response envelope.
type AggregationsView struct {
	Start *time.Time        `json:"start,omitempty"`
	End   *time.Time        `json:"end,omitempty"`
	Count int               `json:"count"`
	Limit int               `json:"limit"`
	Skip  int               `json:"skip"`
	Data  []AggregationView `json:"data"`
}

func BuildAggregationsView(aggregations []services.Aggregation, start, end time.Time, count, skip, limit int) AggregationsView {
	var view = AggregationsView{Count: count, Limit: limit, Skip: skip}
	if !start.IsZero() {
		view.Start = &start
	}
	if !end.IsZero() {
		view.End = &end
	}
	for _, aggregation := range aggregations {
		view.Data = append(view.Data, AggregationView{
			ID: aggregation.ID, RunID: aggregation.RunID, ExtensionID: aggregation.SchemaExtensionID,
			EnvironmentKindID: aggregation.SchemaEnvironmentKindID, MetricType: aggregation.MetricType,
			MetricName: aggregation.MetricName, MetricValue: aggregation.MetricValue, KindID: aggregation.KindID,
			CreatedAt: aggregation.CreatedAt, UpdatedAt: aggregation.UpdatedAt,
		})
	}
	return view
}

func (s AggregationsView) ValidFilters() map[string]params.FilterableField {
	return map[string]params.FilterableField{
		filterRunID:   {Operators: []params.FilterOperator{params.Equals}, IsStringData: true},
		"metric_type": {Operators: []params.FilterOperator{params.Equals}, IsStringData: true},
		"metric_name": {Operators: []params.FilterOperator{params.Equals}, SetOperator: params.FilterOr, IsStringData: true},
	}
}

func (s AggregationsView) IsSortable(field string) bool {
	switch field {
	case filterCreatedAt, "updated_at", "metric_value":
		return true
	default:
		return false
	}
}

func (s AggregationsView) JSONView() ([]byte, error) { return json.Marshal(s) }

type AggregationCountsView struct {
	Runs []AggregationCountRunView `json:"runs"`
}

type AggregationCountRunView struct {
	RunID      string                                  `json:"run_id"`
	CreatedAt  time.Time                               `json:"created_at"`
	Metrics    map[string]DataQualityCountMetricView   `json:"metrics"`
	Extensions map[int32]AggregationCountExtensionView `json:"extensions"`
}

type AggregationCountExtensionView struct {
	ExtensionID int32                                 `json:"extension_id"`
	Metrics     map[string]DataQualityCountMetricView `json:"metrics"`
}

func buildAggregationCountsView(aggregations []services.AggregationCounts) AggregationCountsView {
	var (
		result          = AggregationCountsView{Runs: []AggregationCountRunView{}}
		runIndexByRunID = make(map[string]int)
	)

	for _, aggregation := range aggregations {
		runIndex, exists := runIndexByRunID[aggregation.RunID]
		if !exists {
			runIndex = len(result.Runs)
			runIndexByRunID[aggregation.RunID] = runIndex
			result.Runs = append(result.Runs, AggregationCountRunView{
				RunID:      aggregation.RunID,
				CreatedAt:  aggregation.CreatedAt,
				Metrics:    make(map[string]DataQualityCountMetricView),
				Extensions: make(map[int32]AggregationCountExtensionView),
			})
		}

		run := &result.Runs[runIndex]
		metrics := run.Metrics // Run-wide rows use this map by default.
		if aggregation.SchemaExtensionID != nil {
			extensionID := *aggregation.SchemaExtensionID
			extension, exists := run.Extensions[extensionID]
			if !exists {
				extension = AggregationCountExtensionView{
					ExtensionID: extensionID,
					Metrics:     make(map[string]DataQualityCountMetricView),
				}
				run.Extensions[extensionID] = extension
			}
			metrics = extension.Metrics // Redirect the shared write below to this extension's map.
		}

		metrics[aggregation.MetricName] = DataQualityCountMetricView{
			MetricType:  aggregation.MetricType,
			MetricName:  aggregation.MetricName,
			MetricValue: aggregation.MetricValue,
			KindID:      aggregation.KindID,
		}
	}
	return result
}

func (s AggregationCountsView) ValidFilters() map[string]params.FilterableField {
	return map[string]params.FilterableField{
		queryParamSchemaExtensionID: {Operators: []params.FilterOperator{params.Equals}, SetOperator: params.FilterOr},
		filterRunID:                 {Operators: []params.FilterOperator{params.Equals}, SetOperator: params.FilterOr, IsStringData: true},
	}
}

func (s AggregationCountsView) IsSortable(field string) bool {
	return field == filterCreatedAt
}

func (s *Handlers) ListAggregations(response http.ResponseWriter, request *http.Request) {
	var (
		ctx                        = request.Context()
		queryParams                = request.URL.Query()
		bhCtx                      = bhctx.Get(ctx)
		defaultEnd, defaultStart   = params.DefaultTimeRange()
		queryFilters               = bhCtx.Filters
		start, end                 time.Time
		rawSchemaEnvironmentKindID string
		schemaEnvironmentKindID    int64
		err                        error
	)
	if rawSchemaEnvironmentKindID = queryParams.Get(queryParamSchemaEnvironmentKindID); rawSchemaEnvironmentKindID == "" {
		responses.WriteError(ctx, http.StatusBadRequest, "missing required query parameter: schema_environment_kind_id", response)
		return
	}
	if schemaEnvironmentKindID, err = strconv.ParseInt(rawSchemaEnvironmentKindID, 10, 32); err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, "query parameter must be an integer: schema_environment_kind_id", response)
		return
	}

	queryFilters[queryParamSchemaEnvironmentKindID] = []params.Filter{{Field: queryParamSchemaEnvironmentKindID, Operator: params.Equals, Value: strconv.FormatInt(schemaEnvironmentKindID, 10)}}

	if start, err = params.ParseTimeQueryParameter(queryParams, params.QueryParameterStart, defaultStart); err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, fmt.Sprintf(errorInvalidRFC3339, queryParams[params.QueryParameterStart]), response)
		return
	}

	if end, err = params.ParseTimeQueryParameter(queryParams, params.QueryParameterEnd, defaultEnd); err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, fmt.Sprintf(errorInvalidRFC3339, queryParams[params.QueryParameterEnd]), response)
		return
	}

	if rawExtensionID := queryParams.Get(queryParamSchemaExtensionID); rawExtensionID != "" {
		var extensionID int64
		if extensionID, err = strconv.ParseInt(rawExtensionID, 10, 32); err != nil {
			responses.WriteError(ctx, http.StatusBadRequest, "query parameter must be an integer: schema_extension_id", response)
			return
		}
		queryFilters[queryParamSchemaExtensionID] = []params.Filter{{Field: queryParamSchemaExtensionID, Operator: params.Equals, Value: strconv.FormatInt(extensionID, 10)}}
	}

	queryFilters[filterCreatedAt] = applyCreatedAtFilter(start, end)
	aggregations, count, err := s.service.ListAggregations(ctx, queryFilters, bhCtx.Sort, bhCtx.Skip, bhCtx.Limit)
	if err != nil {
		handleAggregationError(ctx, err, response)
		return
	}
	responses.WriteJSON(ctx, BuildAggregationsView(aggregations, start, end, count, bhCtx.Skip, bhCtx.Limit), http.StatusOK, response)
}

func (s *Handlers) ListAggregationCounts(response http.ResponseWriter, request *http.Request) {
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
		if aggregations, count, err := s.service.ListAggregationCounts(ctx, &user, bhCtx.Filters, bhCtx.Sort, bhCtx.Skip, bhCtx.Limit); err != nil {
			handleAggregationError(ctx, err, response)
		} else {
			api.WriteResponseWrapperWithTimeWindowAndPagination(ctx, buildAggregationCountsView(aggregations), start, end, bhCtx.Limit, bhCtx.Skip, count, http.StatusOK, response)
		}
	}
}

func handleAggregationError(ctx context.Context, err error, response http.ResponseWriter) {
	switch {
	case errors.Is(err, services.ErrExtensionNotFound):
		responses.WriteError(ctx, http.StatusNotFound, "resource not found", response)
	case errors.Is(err, services.ErrInvalidQuery):
		responses.WriteError(ctx, http.StatusBadRequest, "invalid aggregation query", response)
	default:
		responses.WriteInternalServerError(ctx, err, response)
	}
}
