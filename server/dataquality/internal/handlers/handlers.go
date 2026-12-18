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

//go:generate go tool mockery

import (
	"context"
	"time"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
	"github.com/specterops/bloodhound/server/users"
)

const (
	filterCreatedAt = "created_at"
	filterRunID     = "run_id"
)

type DataQuality interface {
	ListAggregations(ctx context.Context, environmentKindID *int32, queryFilters params.Filters, sortItems params.SortItems, skip, limit int) ([]services.Aggregation, int, error)
	ListAggregationCounts(ctx context.Context, user users.User, queryFilters params.Filters, sortItems params.SortItems, skip, limit int) ([]services.AggregationCounts, int, error)
	ListDataQualityStatsCounts(ctx context.Context, user users.User, queryFilters params.Filters, sortItems params.SortItems, skip, limit int) ([]services.DataQualityStatsCounts, int, error)
}

type Handlers struct{ service DataQuality }

func NewHandlers(service DataQuality) *Handlers { return &Handlers{service: service} }

func applyCreatedAtFilter(start, end time.Time) []params.Filter {
	return []params.Filter{
		{Field: filterCreatedAt, Operator: params.GreaterThanOrEquals, Value: start.Format(time.RFC3339Nano)},
		{Field: filterCreatedAt, Operator: params.LessThanOrEquals, Value: end.Format(time.RFC3339Nano)},
	}
}
