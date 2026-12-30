// Copyright 2023 Specter Ops, Inc.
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

package v2

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/packages/go/params"
)

// AuditLogsResponse holds the data returned to an Audit logs request
type AuditLogsResponse struct {
	Logs model.AuditLogs `json:"logs"`
}

// ListAuditLogs retrieves audit logs
func (s Resources) ListAuditLogs(response http.ResponseWriter, request *http.Request) {
	var (
		order           []string
		auditLogs       model.AuditLogs
		queryParams     = request.URL.Query()
		sortByColumns   = queryParams[api.QueryParameterSortBy]
		equalityFilters = model.QueryParameterFilterMap{}
		skip            int
	)

	const (
		logsBeforeQueryParam = "before"
		logsAfterQueryParam  = "after"
		offsetQueryParam     = "offset"
		limitQueryParam      = "limit"
	)

	for _, column := range sortByColumns {
		var descending bool
		if string(column[0]) == "-" {
			descending = true
			column = column[1:]
		}

		if !auditLogs.IsSortable(column) {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, api.ErrorResponseDetailsNotSortable, request), response)
			return
		}

		if descending {
			order = append(order, column+" desc")
		} else {
			order = append(order, column)
		}

	}

	queryParameterFilterParser := model.NewLiteralQueryParameterFilterParser()
	if queryFilters, err := queryParameterFilterParser.ParseQueryParameterFilters(request); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, api.ErrorResponseDetailsBadQueryParameterFilters, request), response)
		return
	} else {
		// The shared parser skips malformed values, including individual values of a repeated filter.
		for name := range auditLogs.ValidFilters() {
			if len(queryFilters[name]) != len(queryParams[name]) {
				api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("%s: %s", api.ErrorResponseDetailsBadQueryParameterFilters, name), request), response)
				return
			}
		}

		for name, filters := range queryFilters {
			if valid := slices.Contains(auditLogs.GetFilterableColumns(), name); !valid {
				api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("%s: %s", api.ErrorResponseDetailsColumnNotFilterable, name), request), response)
				return
			}

			if validPredicates, err := auditLogs.GetValidFilterPredicatesAsStrings(name); err != nil {
				api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("%s: %s", api.ErrorResponseDetailsColumnNotFilterable, name), request), response)
				return
			} else {
				var remainingFilters model.QueryParameterFilters
				for _, filter := range filters {
					if !slices.Contains(validPredicates, string(filter.Operator)) {
						api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("%s: %s %s", api.ErrorResponseDetailsFilterPredicateNotSupported, filter.Name, filter.Operator), request), response)
						return
					}

					filter.IsStringData = auditLogs.IsString(filter.Name)
					if (name == "action" || name == "status") && filter.Operator == model.Equals {
						if len(equalityFilters[name]) > 0 {
							filter.SetOperator = model.FilterOr
						}
						equalityFilters[name] = append(equalityFilters[name], filter)
					} else {
						remainingFilters = append(remainingFilters, filter)
					}
				}
				if len(remainingFilters) == 0 {
					delete(queryFilters, name)
				} else {
					queryFilters[name] = remainingFilters
				}
			}
		}

		// Note: Handling both 'skip' and 'offset' query parameters to maintain backward compatibility
		if queryParams.Has(model.PaginationQueryParameterSkip) {
			if skip, err = ParseSkipQueryParameter(queryParams, 0); err != nil {
				api.WriteErrorResponse(request.Context(), ErrBadQueryParameter(request, model.PaginationQueryParameterSkip, err), response)
				return
			}
		} else if queryParams.Has(offsetQueryParam) {
			if skip, err = ParseSkipQueryParameterWithKey(queryParams, offsetQueryParam, 0); err != nil {
				api.WriteErrorResponse(request.Context(), ErrBadQueryParameter(request, offsetQueryParam, err), response)
				return
			}
		}

		// Combine the OR'd multi-select equality groups with the remaining AND'd filters
		if sqlFilter, err := buildAuditLogSQLFilter(equalityFilters, queryFilters); err != nil {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, "error building SQL for filter", request), response)
			return
		} else if limit, err := ParseLimitQueryParameter(queryParams, 1000); err != nil {
			api.WriteErrorResponse(request.Context(), ErrBadQueryParameter(request, limitQueryParam, err), response)
		} else if getLogsBefore, err := params.ParseTimeQueryParameter(queryParams, logsBeforeQueryParam, time.Now()); err != nil {
			api.WriteErrorResponse(request.Context(), ErrBadQueryParameter(request, logsBeforeQueryParam, err), response)
		} else if getLogsAfter, err := params.ParseTimeQueryParameter(queryParams, logsAfterQueryParam, getLogsBefore.Add(-time.Hour*24*365)); err != nil {
			api.WriteErrorResponse(request.Context(), ErrBadQueryParameter(request, logsAfterQueryParam, err), response)
		} else if getLogsAfter.After(getLogsBefore) {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("query parameter \"%s\" must not be later than \"%s\"", logsAfterQueryParam, logsBeforeQueryParam), request), response)
		} else if logs, count, err := s.DB.ListAuditLogs(request.Context(), getLogsBefore, getLogsAfter, skip, limit, strings.Join(order, ", "), sqlFilter); err != nil {
			api.HandleDatabaseError(request, response, err)
		} else {
			api.WriteResponseWrapperWithPagination(request.Context(), AuditLogsResponse{Logs: logs}, limit, skip, count, http.StatusOK, response)
		}
	}
}

func buildAuditLogSQLFilter(equalityFilters, otherFilters model.QueryParameterFilterMap) (model.SQLFilter, error) {
	var (
		equalityFilter, equalityErr = equalityFilters.BuildSQLFilter()
		otherFilter, otherErr       = otherFilters.BuildSQLFilter()
	)
	if err := errors.Join(equalityErr, otherErr); err != nil {
		return model.SQLFilter{}, err
	}
	if equalityFilter.SQLString == "" {
		return otherFilter, nil
	}
	if otherFilter.SQLString == "" {
		return equalityFilter, nil
	}
	return model.SQLFilter{
		SQLString: equalityFilter.SQLString + " and " + otherFilter.SQLString,
		Params:    slices.Concat(equalityFilter.Params, otherFilter.Params),
	}, nil
}
