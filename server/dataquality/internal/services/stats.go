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

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/users"
)

func (s *Service) ListDataQualityStatsCounts(ctx context.Context, user users.User, queryFilters params.Filters, _ params.SortItems, _, _ int) ([]string, error) {
	var requestedEnvironmentIDs []string
	for _, filter := range queryFilters["environment_id"] {
		requestedEnvironmentIDs = append(requestedEnvironmentIDs, filter.Value)
	}

	if environmentIDs, err := s.etac.FilterEnvironmentsByAccess(ctx, user, requestedEnvironmentIDs); err != nil {
		return nil, err
	} else if len(environmentIDs) == 1 && environmentIDs[0] == "" {
		// A nil scope would allow every environment.
		return []string{}, nil
	} else {
		return environmentIDs, nil
	}
}
