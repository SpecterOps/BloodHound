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

package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
	"github.com/specterops/bloodhound/server/dataquality/internal/services/mocks"
	"github.com/specterops/bloodhound/server/users"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_ListDataQualityStatsCounts(t *testing.T) {
	t.Parallel()
	var (
		ctx               = context.Background()
		user              = users.AuthenticatedUser{PrincipalName: "reader"}
		environmentFilter = params.Filters{"environment_id": {{Field: "environment_id", Operator: params.Equals, Value: "tenant-123"}}}
		requested         = []string{"tenant-123"}
		allowed           = []string{"tenant-123", "tenant-456"}
		lookupError       = errors.New("environment access lookup failed")
		sortItems         = params.SortItems{{Field: "created_at", Direction: params.Ascending}}
		counts            = []services.DataQualityStatsCounts{{RunID: "run", MetricName: "users", MetricValue: 10}}
	)
	for _, testCase := range []struct {
		name         string
		queryFilters params.Filters
		setupMock    func(*mocks.MockDatabase, *mocks.MockETACResolver)
		rows         []services.DataQualityStatsCounts
		count        int
		err          error
	}{
		{
			name: "unrestricted access", rows: counts, count: 8,
			setupMock: func(database *mocks.MockDatabase, access *mocks.MockETACResolver) {
				access.EXPECT().FilterEnvironmentsByAccess(ctx, user, []string(nil)).Return(nil, nil).Once()
				database.EXPECT().ListDataQualityStatsCounts(ctx, []string(nil), params.Filters(nil), sortItems, 3, 7).Return(counts, 8, nil).Once()
			},
		},
		{
			name: "defaults to accessible environments", rows: counts, count: 6,
			setupMock: func(database *mocks.MockDatabase, access *mocks.MockETACResolver) {
				access.EXPECT().FilterEnvironmentsByAccess(ctx, user, []string(nil)).Return(allowed, nil).Once()
				database.EXPECT().ListDataQualityStatsCounts(ctx, allowed, params.Filters(nil), sortItems, 3, 7).Return(counts, 6, nil).Once()
			},
		},
		{
			name: "scopes to the requested environment", queryFilters: environmentFilter, rows: counts, count: 4,
			setupMock: func(database *mocks.MockDatabase, access *mocks.MockETACResolver) {
				access.EXPECT().FilterEnvironmentsByAccess(ctx, user, requested).Return(requested, nil).Once()
				database.EXPECT().ListDataQualityStatsCounts(ctx, requested, environmentFilter, sortItems, 3, 7).Return(counts, 4, nil).Once()
			},
		},
		{
			name: "requested environment is outside the caller scope", queryFilters: environmentFilter,
			setupMock: func(_ *mocks.MockDatabase, access *mocks.MockETACResolver) {
				access.EXPECT().FilterEnvironmentsByAccess(ctx, user, requested).Return([]string{""}, nil).Once()
			},
		},
		{
			name: "environment access lookup fails", err: lookupError,
			setupMock: func(_ *mocks.MockDatabase, access *mocks.MockETACResolver) {
				access.EXPECT().FilterEnvironmentsByAccess(ctx, user, []string(nil)).Return(nil, lookupError).Once()
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				database = mocks.NewMockDatabase(t)
				access   = mocks.NewMockETACResolver(t)
				service  = services.NewService(database, mocks.NewMockOpenGraphSchema(t), access)
			)
			testCase.setupMock(database, access)
			rows, count, err := service.ListDataQualityStatsCounts(ctx, user, testCase.queryFilters, sortItems, 3, 7)
			require.ErrorIs(t, err, testCase.err)
			assert.Equal(t, testCase.rows, rows)
			assert.Equal(t, testCase.count, count)
		})
	}
}
