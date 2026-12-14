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

package routes

import (
	"context"

	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/handlers"
	"github.com/specterops/bloodhound/server/featureflags"
)

type FeatureFlags interface {
	IsEnabled(ctx context.Context, key string) (bool, error)
}

func Register(routerInst *router.Router, handler *handlers.Handlers, featureFlags FeatureFlags) {
	var (
		aggregationsView           handlers.AggregationsView
		aggregationCountsView      handlers.AggregationCountsView
		dataQualityStatsCountsView handlers.DataQualityStatsCountsView
	)

	routerInst.GET("/api/v2/data-quality-stats-aggregations", handler.ListAggregations).
		RequirePermissions(auth.Permissions().GraphDBRead).
		CheckFeatureFlag(featureFlags, appcfg.FeatureOpenGraphExtensionManagement).
		WithFilters(aggregationsView, params.QueryParameterStart, params.QueryParameterEnd).
		WithSort(aggregationsView).
		WithPaging(params.PagingConfig{DefaultLimit: 1000})

	routerInst.GET("/api/v2/data-quality-stats-aggregations/counts", handler.ListAggregationCounts).
		RequirePermissions(auth.Permissions().GraphDBRead).
		CheckFeatureFlag(featureFlags, featureflags.FeatureCollectorHealth).
		WithFilters(aggregationCountsView, params.QueryParameterStart, params.QueryParameterEnd).
		WithSort(aggregationCountsView).
		WithPaging(params.PagingConfig{DefaultLimit: 1000})

	routerInst.GET("/api/v2/data-quality-stats/counts", handler.ListDataQualityStatsCounts).
		RequirePermissions(auth.Permissions().GraphDBRead).
		CheckFeatureFlag(featureFlags, featureflags.FeatureCollectorHealth).
		WithFilters(dataQualityStatsCountsView, params.QueryParameterStart, params.QueryParameterEnd).
		WithSort(dataQualityStatsCountsView).
		WithPaging(params.PagingConfig{DefaultLimit: 1000})
}
