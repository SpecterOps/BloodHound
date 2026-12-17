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

	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/specterops/bloodhound/server/savedqueries/internal/services"
	"github.com/specterops/bloodhound/server/savedqueries/internal/services/mocks"
	"github.com/stretchr/testify/assert"
)

func TestService_ReconcileExtensionSavedQueries(t *testing.T) {
	t.Parallel()

	type mock struct {
		database *mocks.MockDatabase
	}

	type expected struct {
		result reconcile.Result[services.SavedQuery]
		err    error
	}

	type testData struct {
		name       string
		inputs     services.SavedQueriesInput
		setupMocks func(mock)
		expected   expected
	}

	var (
		ctx           = context.Background()
		extensionID   = int32(7)
		ownerID       = "00000000-0000-0000-0000-000000000000"
		unexpectedErr = errors.New("database unavailable")
		keyA          = "ext_a"
		keyC          = "ext_c"
		storedA       = services.SavedQuery{ID: 1, Name: "Old A", QueryKey: &keyA}
		storedNoKey   = services.SavedQuery{ID: 2, Name: "Keyless"}
		inputA        = services.SavedQueryInput{QueryKey: keyA, Name: "New A", Query: "MATCH (a) RETURN a", Description: "A", Category: "Cat A"}
		inputC        = services.SavedQueryInput{QueryKey: keyC, Name: "New C", Query: "MATCH (c) RETURN c", Description: "C", Category: "Cat C"}
		updatedA      = services.SavedQuery{ID: 1, Name: inputA.Name, Query: inputA.Query, Description: inputA.Description, Category: inputA.Category, QueryKey: &keyA}
		createdC      = services.SavedQuery{ID: 3, Name: inputC.Name, Query: inputC.Query, Description: inputC.Description, Category: inputC.Category, QueryKey: &keyC}
	)

	tt := []testData{
		{
			name:   "success_-_deletes_updates_and_creates_by_query_key",
			inputs: services.SavedQueriesInput{inputA, inputC},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSavedQueriesByExtensionID(ctx, extensionID).Return([]services.SavedQuery{storedA, storedNoKey}, nil)
				mock.database.EXPECT().DeleteSavedQuery(ctx, storedNoKey.ID).Return(nil)
				mock.database.EXPECT().UpdateSavedQuery(ctx, storedA.ID, inputA.Name, inputA.Query, inputA.Description, inputA.Category).Return(updatedA, nil)
				mock.database.EXPECT().CreateSavedQuery(ctx, ownerID, inputC.Name, inputC.Query, inputC.Description, &extensionID, &keyC, inputC.Category).Return(createdC, nil)
				mock.database.EXPECT().CreateSavedQueryPermissionToPublic(ctx, createdC.ID).Return(services.SavedQueryPermission{QueryID: createdC.ID, Public: true}, nil)
			},
			expected: expected{result: reconcile.Result[services.SavedQuery]{
				Created: []services.SavedQuery{createdC},
				Updated: []services.SavedQuery{updatedA},
				Deleted: []services.SavedQuery{storedNoKey},
			}},
		},
		{
			name:   "error_-_fetching_existing_queries",
			inputs: services.SavedQueriesInput{inputA},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSavedQueriesByExtensionID(ctx, extensionID).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:   "error_-_creating_query",
			inputs: services.SavedQueriesInput{inputC},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSavedQueriesByExtensionID(ctx, extensionID).Return(nil, nil)
				mock.database.EXPECT().CreateSavedQuery(ctx, ownerID, inputC.Name, inputC.Query, inputC.Description, &extensionID, &keyC, inputC.Category).Return(services.SavedQuery{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:   "error_-_making_query_public",
			inputs: services.SavedQueriesInput{inputC},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSavedQueriesByExtensionID(ctx, extensionID).Return(nil, nil)
				mock.database.EXPECT().CreateSavedQuery(ctx, ownerID, inputC.Name, inputC.Query, inputC.Description, &extensionID, &keyC, inputC.Category).Return(createdC, nil)
				mock.database.EXPECT().CreateSavedQueryPermissionToPublic(ctx, createdC.ID).Return(services.SavedQueryPermission{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:   "error_-_updating_query",
			inputs: services.SavedQueriesInput{inputA},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSavedQueriesByExtensionID(ctx, extensionID).Return([]services.SavedQuery{storedA}, nil)
				mock.database.EXPECT().UpdateSavedQuery(ctx, storedA.ID, inputA.Name, inputA.Query, inputA.Description, inputA.Category).Return(services.SavedQuery{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:   "error_-_deleting_query",
			inputs: services.SavedQueriesInput{},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetSavedQueriesByExtensionID(ctx, extensionID).Return([]services.SavedQuery{storedA}, nil)
				mock.database.EXPECT().DeleteSavedQuery(ctx, storedA.ID).Return(unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = mocks.NewMockDatabase(t)
				service      = services.NewService(databaseMock)
			)

			testCase.setupMocks(mock{database: databaseMock})
			actual, err := service.ReconcileExtensionSavedQueries(ctx, extensionID, testCase.inputs)

			assert.Equal(t, testCase.expected.result, actual)
			assert.ErrorIs(t, err, testCase.expected.err)
		})
	}
}
