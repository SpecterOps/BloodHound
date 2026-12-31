// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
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
	"errors"
	"testing"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/stretchr/testify/assert"
)

// TestTransactionService_reconcileEnvironments covers matching environments by environment kind name, along
// with their principal kinds.
func TestTransactionService_reconcileEnvironments(t *testing.T) {
	t.Parallel()

	type mock struct {
		database *mockDatabase
	}

	type expected struct {
		result  reconcile.Result[Environment]
		err     error
		message string
	}

	type testData struct {
		name       string
		inputs     EnvironmentsInput
		setupMocks func(mock)
		expected   expected
	}

	var (
		ctx                = context.Background()
		extensionID        = int32(5)
		unexpectedErr      = errors.New("database unavailable")
		extensionFilter    = params.Filters{"schema_extension_id": {{Operator: params.Equals, Value: "5", SetOperator: params.FilterAnd}}}
		keptEnvironment    = Environment{ID: 1, EnvironmentKindName: "EXT_Kept"}
		removedEnvironment = Environment{ID: 2, EnvironmentKindName: "EXT_Removed"}
		keptInput          = EnvironmentInput{EnvironmentKindName: "EXT_Kept", SourceKindName: "EXT_Source", PrincipalKinds: []string{"EXT_User", "EXT_Group"}}
		newInput           = EnvironmentInput{EnvironmentKindName: "EXT_New", SourceKindName: "EXT_Source", PrincipalKinds: []string{"EXT_User"}}
		updatedEnvironment = Environment{ID: 1, EnvironmentKindName: "EXT_Kept", SourceKindID: 21}
		createdEnvironment = Environment{ID: 3, EnvironmentKindName: "EXT_New", SourceKindID: 21}
		userPrincipalKind  = EnvironmentPrincipalKind{EnvironmentID: 1, PrincipalKindID: 31, PrincipalKindName: "EXT_User"}
		stalePrincipalKind = EnvironmentPrincipalKind{EnvironmentID: 1, PrincipalKindID: 32, PrincipalKindName: "EXT_Stale"}
		bareInput          = EnvironmentInput{EnvironmentKindName: "EXT_New", SourceKindName: "EXT_Source"}
	)

	tt := []testData{
		{
			name:   "success_-_deletes_updates_and_creates_by_kind_name",
			inputs: EnvironmentsInput{keptInput, newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]Environment{keptEnvironment, removedEnvironment}, 2, nil)
				mock.database.EXPECT().DeleteEnvironment(ctx, removedEnvironment.ID).Return(nil)
				mock.database.EXPECT().UpdateEnvironment(ctx, keptEnvironment.ID, "EXT_Source").Return(updatedEnvironment, nil)
				mock.database.EXPECT().GetPrincipalKindsByEnvironmentID(ctx, updatedEnvironment.ID).Return([]EnvironmentPrincipalKind{userPrincipalKind, stalePrincipalKind}, nil)
				mock.database.EXPECT().DeletePrincipalKind(ctx, int32(1), stalePrincipalKind.PrincipalKindID).Return(nil)
				mock.database.EXPECT().CreatePrincipalKind(ctx, int32(1), "EXT_Group").Return(EnvironmentPrincipalKind{EnvironmentID: 1, PrincipalKindID: 33, PrincipalKindName: "EXT_Group"}, nil)
				mock.database.EXPECT().CreateEnvironment(ctx, extensionID, "EXT_New", "EXT_Source").Return(createdEnvironment, nil)
				mock.database.EXPECT().CreatePrincipalKind(ctx, int32(3), "EXT_User").Return(EnvironmentPrincipalKind{EnvironmentID: 3, PrincipalKindID: 31, PrincipalKindName: "EXT_User"}, nil)
			},
			expected: expected{result: reconcile.Result[Environment]{
				Created: []Environment{createdEnvironment},
				Updated: []Environment{updatedEnvironment},
				Deleted: []Environment{removedEnvironment},
			}},
		},
		{
			name:   "success_-_creates_environment_without_principal_kinds",
			inputs: EnvironmentsInput{bareInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return(nil, 0, nil)
				mock.database.EXPECT().CreateEnvironment(ctx, extensionID, "EXT_New", "EXT_Source").Return(createdEnvironment, nil)
			},
			expected: expected{result: reconcile.Result[Environment]{Created: []Environment{createdEnvironment}}},
		},
		{
			name: "error_-_fetching_environments",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return(nil, 0, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "fetching environments: database unavailable"},
		},
		{
			name:   "error_-_creating_environment",
			inputs: EnvironmentsInput{newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]Environment{}, 0, nil)
				mock.database.EXPECT().CreateEnvironment(ctx, extensionID, "EXT_New", "EXT_Source").Return(Environment{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "error creating environment: database unavailable"},
		},
		{
			name:   "error_-_creating_principal_kind",
			inputs: EnvironmentsInput{newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]Environment{}, 0, nil)
				mock.database.EXPECT().CreateEnvironment(ctx, extensionID, "EXT_New", "EXT_Source").Return(createdEnvironment, nil)
				mock.database.EXPECT().CreatePrincipalKind(ctx, int32(3), "EXT_User").Return(EnvironmentPrincipalKind{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "error reconciling principal kinds: database unavailable"},
		},
		{
			name:   "error_-_updating_environment",
			inputs: EnvironmentsInput{keptInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]Environment{keptEnvironment}, 1, nil)
				mock.database.EXPECT().UpdateEnvironment(ctx, keptEnvironment.ID, "EXT_Source").Return(Environment{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "error updating environment: database unavailable"},
		},
		{
			name:   "error_-_fetching_principal_kinds",
			inputs: EnvironmentsInput{keptInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]Environment{keptEnvironment}, 1, nil)
				mock.database.EXPECT().UpdateEnvironment(ctx, keptEnvironment.ID, "EXT_Source").Return(updatedEnvironment, nil)
				mock.database.EXPECT().GetPrincipalKindsByEnvironmentID(ctx, updatedEnvironment.ID).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `fetching principal kinds for environment "EXT_Kept": database unavailable`},
		},
		{
			name:   "error_-_deleting_principal_kind",
			inputs: EnvironmentsInput{keptInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]Environment{keptEnvironment}, 1, nil)
				mock.database.EXPECT().UpdateEnvironment(ctx, keptEnvironment.ID, "EXT_Source").Return(updatedEnvironment, nil)
				mock.database.EXPECT().GetPrincipalKindsByEnvironmentID(ctx, updatedEnvironment.ID).Return([]EnvironmentPrincipalKind{stalePrincipalKind}, nil)
				mock.database.EXPECT().DeletePrincipalKind(ctx, int32(1), stalePrincipalKind.PrincipalKindID).Return(unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "error reconciling principal kinds: database unavailable"},
		},
		{
			name: "error_-_deleting_environment",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]Environment{removedEnvironment}, 1, nil)
				mock.database.EXPECT().DeleteEnvironment(ctx, removedEnvironment.ID).Return(unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "database unavailable"},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = newMockDatabase(t)
				service      = &transactionService{db: databaseMock}
			)

			testCase.setupMocks(mock{database: databaseMock})
			actual, err := service.reconcileEnvironments(ctx, extensionID, testCase.inputs)

			assert.Equal(t, testCase.expected.result, actual)
			assert.ErrorIs(t, err, testCase.expected.err)
			if testCase.expected.message != "" {
				assert.EqualError(t, err, testCase.expected.message)
			}
		})
	}
}
