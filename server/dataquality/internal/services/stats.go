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

package services

import (
	"context"
	"time"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/users"
)

type DataQualityStatsCounts struct {
	RunID                   string
	CreatedAt               time.Time
	EnvironmentID           *string // Nil identifies a run-wide total.
	SchemaExtensionID       *int32
	SchemaEnvironmentKindID *int32
	MetricType              string
	MetricName              string
	MetricValue             float64
	KindID                  *int32
}

func (s *Service) ListDataQualityStatsCounts(ctx context.Context, user users.User, queryFilters params.Filters, sortItems params.SortItems, skip, limit int) ([]DataQualityStatsCounts, int, error) {
	var requestedEnvironmentIDs []string
	for _, filter := range queryFilters["environment_id"] {
		requestedEnvironmentIDs = append(requestedEnvironmentIDs, filter.Value)
	}

	if environmentIDs, err := s.etac.FilterEnvironmentsByAccess(ctx, user, requestedEnvironmentIDs); err != nil {
		return nil, 0, err
	} else if environmentIDs != nil && (len(environmentIDs) == 0 || len(environmentIDs) == 1 && environmentIDs[0] == "") {
		return nil, 0, nil
	} else {
		return s.database.ListDataQualityStatsCounts(ctx, environmentIDs, queryFilters, sortItems, skip, limit)
	}
}
