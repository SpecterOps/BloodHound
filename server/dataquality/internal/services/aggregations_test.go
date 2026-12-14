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
	etacmocks "github.com/specterops/bloodhound/server/etac/mocks"
	"github.com/specterops/bloodhound/server/opengraphschema"
	"github.com/specterops/bloodhound/server/users"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServices_ListAggregations(t *testing.T) {
	t.Parallel()
	var (
		ctx             = context.Background()
		extensionID     = int32(42)
		query           = params.Filters{"schema_extension_id": {{Field: "schema_extension_id", Operator: params.Equals, Value: "42"}}}
		records         = []services.Aggregation{{ID: new(int32(1)), SchemaExtensionID: extensionID}}
		unexpectedError = errors.New("extension lookup failed")
	)
	testCases := []struct {
		name      string
		setupMock func(*mocks.MockDatabase, *mocks.MockExtensions)
		expected  []services.Aggregation
		count     int
		err       error
	}{
		{name: "existing extension", setupMock: func(database *mocks.MockDatabase, extensions *mocks.MockExtensions) {
			extensions.EXPECT().GetExtension(ctx, extensionID).Return(opengraphschema.Extension{ID: extensionID}, nil).Once()
			database.EXPECT().ListAggregations(ctx, (*int32)(nil), query, params.SortItems(nil), 0, 1000).Return(records, 7, nil).Once()
		}, expected: records, count: 7},
		{name: "missing extension", setupMock: func(database *mocks.MockDatabase, extensions *mocks.MockExtensions) {
			extensions.EXPECT().GetExtension(ctx, extensionID).Return(opengraphschema.Extension{}, opengraphschema.ErrExtensionNotFound).Once()
		}, err: services.ErrExtensionNotFound},
		{name: "extension lookup fails", setupMock: func(database *mocks.MockDatabase, extensions *mocks.MockExtensions) {
			extensions.EXPECT().GetExtension(ctx, extensionID).Return(opengraphschema.Extension{}, unexpectedError).Once()
		}, err: unexpectedError},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				database   = mocks.NewMockDatabase(t)
				extensions = mocks.NewMockExtensions(t)
				service    = services.NewService(database, extensions, etacmocks.NewMockService(t))
			)
			testCase.setupMock(database, extensions)
			actual, count, err := service.ListAggregations(ctx, nil, query, params.SortItems(nil), 0, 1000)
			require.ErrorIs(t, err, testCase.err)
			assert.Equal(t, testCase.expected, actual)
			assert.Equal(t, testCase.count, count)
		})
	}
}

func TestServices_ListAggregations_WithoutExtension(t *testing.T) {
	t.Parallel()
	var (
		ctx               = context.Background()
		database          = mocks.NewMockDatabase(t)
		extensions        = mocks.NewMockExtensions(t)
		environmentKindID = new(int32(10))
		expected          = []services.Aggregation{{ID: new(int32(1))}}
	)
	database.EXPECT().ListAggregations(ctx, environmentKindID, params.Filters(nil), params.SortItems(nil), 0, 1000).Return(expected, 1, nil).Once()
	records, count, err := services.NewService(database, extensions, etacmocks.NewMockService(t)).ListAggregations(ctx, environmentKindID, params.Filters(nil), params.SortItems(nil), 0, 1000)
	require.NoError(t, err)
	assert.Equal(t, expected, records)
	assert.Equal(t, 1, count)
}

func TestListAggregationsRejectsInvalidExtensionFilters(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		name   string
		filter params.Filter
	}{
		{name: "invalid ID", filter: params.Filter{Field: "schema_extension_id", Operator: params.Equals, Value: "bad"}},
		{name: "ID overflow", filter: params.Filter{Field: "schema_extension_id", Operator: params.Equals, Value: "2147483648"}},
		{name: "unsupported operator", filter: params.Filter{Field: "schema_extension_id", Operator: params.NotEquals, Value: "42"}},
		{name: "OR filter", filter: params.Filter{Field: "schema_extension_id", Operator: params.Equals, Value: "42", SetOperator: params.FilterOr}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				database   = mocks.NewMockDatabase(t)
				extensions = mocks.NewMockExtensions(t)
				service    = services.NewService(database, extensions, etacmocks.NewMockService(t))
			)
			records, count, err := service.ListAggregations(context.Background(), nil, params.Filters{"schema_extension_id": {testCase.filter}}, nil, 0, 1000)
			require.ErrorIs(t, err, services.ErrInvalidQuery)
			assert.Nil(t, records)
			assert.Zero(t, count)
		})
	}
}

func TestService_ListAggregationCounts(t *testing.T) {
	t.Parallel()
	var (
		ctx             = context.Background()
		user            = users.AuthenticatedUser{PrincipalName: "reader"}
		extensionID     = int32(42)
		extensionFilter = params.Filters{"schema_extension_id": {{Field: "schema_extension_id", Operator: params.Equals, Value: "42", SetOperator: params.FilterOr}}}
		invalidFilter   = params.Filters{"schema_extension_id": {{Field: "schema_extension_id", Operator: params.Equals, Value: "invalid"}}}
		allowed         = []string{"environment-1", "environment-2"}
		sortItems       = params.SortItems{{Field: "created_at", Direction: params.Ascending}}
		counts          = []services.AggregationCounts{{RunID: "run", SchemaExtensionID: &extensionID}}
		unexpectedError = errors.New("lookup failed")
		testCases       = []struct {
			name         string
			queryFilters params.Filters
			setupMock    func(*mocks.MockDatabase, *mocks.MockOpenGraphSchema, *etacmocks.MockService)
			rows         []services.AggregationCounts
			count        int
			err          error
		}{
			{
				name: "unrestricted access",
				setupMock: func(database *mocks.MockDatabase, _ *mocks.MockOpenGraphSchema, access *etacmocks.MockService) {
					access.EXPECT().FilterEnvironmentsByAccess(ctx, user, []string(nil)).Return(nil, nil).Once()
					database.EXPECT().ListAggregationCounts(ctx, []string(nil), params.Filters(nil), sortItems, 3, 7).Return(counts, 8, nil).Once()
				},
				rows:  counts,
				count: 8,
			},
			{
				name:         "extension filter and restricted environments",
				queryFilters: extensionFilter,
				setupMock: func(database *mocks.MockDatabase, extensions *mocks.MockOpenGraphSchema, access *etacmocks.MockService) {
					extensions.EXPECT().GetExtension(ctx, extensionID).Return(opengraphschema.Extension{ID: extensionID}, nil).Once()
					access.EXPECT().FilterEnvironmentsByAccess(ctx, user, []string(nil)).Return(allowed, nil).Once()
					database.EXPECT().ListAggregationCounts(ctx, allowed, extensionFilter, sortItems, 3, 7).Return(counts, 6, nil).Once()
				},
				rows:  counts,
				count: 6,
			},
			{
				name: "no allowed environments",
				setupMock: func(_ *mocks.MockDatabase, _ *mocks.MockOpenGraphSchema, access *etacmocks.MockService) {
					access.EXPECT().FilterEnvironmentsByAccess(ctx, user, []string(nil)).Return([]string{""}, nil).Once()
				},
			},
			{
				name:         "existing extension matches no raw stats",
				queryFilters: extensionFilter,
				setupMock: func(database *mocks.MockDatabase, extensions *mocks.MockOpenGraphSchema, access *etacmocks.MockService) {
					extensions.EXPECT().GetExtension(ctx, extensionID).Return(opengraphschema.Extension{ID: extensionID}, nil).Once()
					access.EXPECT().FilterEnvironmentsByAccess(ctx, user, []string(nil)).Return(nil, nil).Once()
					database.EXPECT().ListAggregationCounts(ctx, []string(nil), extensionFilter, sortItems, 3, 7).Return(nil, 0, nil).Once()
				},
			},
			{
				name:         "extension does not exist",
				queryFilters: extensionFilter,
				err:          services.ErrExtensionNotFound,
				setupMock: func(_ *mocks.MockDatabase, extensions *mocks.MockOpenGraphSchema, _ *etacmocks.MockService) {
					extensions.EXPECT().GetExtension(ctx, extensionID).Return(opengraphschema.Extension{}, opengraphschema.ErrExtensionNotFound).Once()
				},
			},
			{name: "invalid extension ID", queryFilters: invalidFilter, err: services.ErrInvalidQuery},
			{
				name: "environment access lookup fails",
				err:  unexpectedError,
				setupMock: func(_ *mocks.MockDatabase, _ *mocks.MockOpenGraphSchema, access *etacmocks.MockService) {
					access.EXPECT().FilterEnvironmentsByAccess(ctx, user, []string(nil)).Return(nil, unexpectedError).Once()
				},
			},
		}
	)
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			var (
				database   = mocks.NewMockDatabase(t)
				extensions = mocks.NewMockOpenGraphSchema(t)
				access     = etacmocks.NewMockService(t)
				service    = services.NewService(database, extensions, access)
			)
			if testCase.setupMock != nil {
				testCase.setupMock(database, extensions, access)
			}
			rows, count, err := service.ListAggregationCounts(ctx, user, testCase.queryFilters, sortItems, 3, 7)
			require.ErrorIs(t, err, testCase.err)
			assert.Equal(t, testCase.rows, rows)
			assert.Equal(t, testCase.count, count)
		})
	}
}
