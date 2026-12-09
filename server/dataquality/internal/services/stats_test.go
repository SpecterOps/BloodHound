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
		user              = users.AuthenticatedUser{PrincipalName: "reader"}
		environmentFilter = params.Filters{"environment_id": {{Field: "environment_id", Operator: params.Equals, Value: "tenant-123"}}}
		requested         = []string{"tenant-123"}
		allowed           = []string{"tenant-123", "tenant-456"}
		lookupError       = errors.New("environment access lookup failed")
	)
	for _, testCase := range []struct {
		name         string
		queryFilters params.Filters
		requestedIDs []string
		resolvedIDs  []string
		expectedIDs  []string
		err          error
	}{
		{name: "unrestricted access"},
		{name: "defaults to accessible environments", resolvedIDs: allowed, expectedIDs: allowed},
		{name: "scopes to the requested environment", queryFilters: environmentFilter, requestedIDs: requested, resolvedIDs: requested, expectedIDs: requested},
		{name: "requested environment is outside the caller scope", queryFilters: environmentFilter, requestedIDs: requested, resolvedIDs: []string{""}, expectedIDs: []string{}},
		{name: "environment access lookup fails", err: lookupError},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				ctx     = t.Context()
				access  = mocks.NewMockETACResolver(t)
				service = services.NewService(mocks.NewMockDatabase(t), mocks.NewMockOpenGraphSchema(t), access)
			)
			access.EXPECT().FilterEnvironmentsByAccess(ctx, user, testCase.requestedIDs).Return(testCase.resolvedIDs, testCase.err).Once()
			environmentIDs, err := service.ListDataQualityStatsCounts(ctx, user, testCase.queryFilters, nil, 0, 1000)
			require.ErrorIs(t, err, testCase.err)
			assert.Equal(t, testCase.expectedIDs, environmentIDs)
		})
	}
}
