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

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/stretchr/testify/assert"
)

// TestTransactionService_reconcileFindings covers matching findings by name, along with their remediations.
func TestTransactionService_reconcileFindings(t *testing.T) {
	t.Parallel()

	type mock struct {
		database *mockDatabase
	}

	type expected struct {
		result  reconcile.Result[Finding]
		err     error
		message string
	}

	type testData struct {
		name       string
		inputs     []RelationshipFindingInput
		setupMocks func(mock)
		expected   expected
	}

	var (
		ctx              = context.Background()
		extensionID      = int32(5)
		unexpectedErr    = errors.New("database unavailable")
		keptFinding      = Finding{ID: 1, Name: "EXT_Kept"}
		removedFinding   = Finding{ID: 2, Name: "EXT_Removed"}
		remediationInput = RemediationInput{ShortDescription: "short", LongDescription: "long", ShortRemediation: "fix", LongRemediation: "fix it"}
		keptInput        = RelationshipFindingInput{Name: "EXT_Kept", DisplayName: "Kept", PZDisplayName: "Kept PZ", RelationshipKindName: "EXT_Edge", EnvironmentKindName: "EXT_Env", RemediationInput: remediationInput}
		newInput         = RelationshipFindingInput{Name: "EXT_New", DisplayName: "New", RelationshipKindName: "EXT_Edge", EnvironmentKindName: "EXT_Env", RemediationInput: remediationInput}
		keptFindingInput = FindingInput{Type: FindingTypeRelationship, EnvironmentKindName: "EXT_Env", RelationshipKindName: "EXT_Edge", DisplayName: "Kept", PZDisplayName: null.StringFrom("Kept PZ")}
		updatedFinding   = Finding{ID: 1, Name: "EXT_Kept", DisplayName: "Kept"}
		createdFinding   = Finding{ID: 3, Name: "EXT_New", DisplayName: "New"}
	)

	tt := []testData{
		{
			name:   "success_-_deletes_updates_and_creates_by_name",
			inputs: []RelationshipFindingInput{keptInput, newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetFindingsByExtensionId(ctx, extensionID).Return([]Finding{keptFinding, removedFinding}, nil)
				mock.database.EXPECT().DeleteFinding(ctx, removedFinding.ID).Return(nil)
				mock.database.EXPECT().UpdateFinding(ctx, keptFinding.ID, keptFindingInput).Return(updatedFinding, nil)
				mock.database.EXPECT().UpdateRemediation(ctx, updatedFinding.ID, "short", "long", "fix", "fix it").Return(Remediation{FindingID: 1}, nil)
				mock.database.EXPECT().CreateFinding(ctx, FindingTypeRelationship, extensionID, "EXT_Edge", "EXT_Env", "EXT_New", "New", "").Return(createdFinding, nil)
				mock.database.EXPECT().CreateRemediation(ctx, createdFinding.ID, "short", "long", "fix", "fix it").Return(Remediation{FindingID: 3}, nil)
			},
			expected: expected{result: reconcile.Result[Finding]{
				Created: []Finding{createdFinding},
				Updated: []Finding{updatedFinding},
				Deleted: []Finding{removedFinding},
			}},
		},
		{
			name: "error_-_fetching_findings",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetFindingsByExtensionId(ctx, extensionID).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "fetching findings: database unavailable"},
		},
		{
			name:   "error_-_creating_finding",
			inputs: []RelationshipFindingInput{newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetFindingsByExtensionId(ctx, extensionID).Return([]Finding{}, nil)
				mock.database.EXPECT().CreateFinding(ctx, FindingTypeRelationship, extensionID, "EXT_Edge", "EXT_Env", "EXT_New", "New", "").Return(Finding{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "error creating finding: database unavailable"},
		},
		{
			name:   "error_-_creating_remediation",
			inputs: []RelationshipFindingInput{newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetFindingsByExtensionId(ctx, extensionID).Return([]Finding{}, nil)
				mock.database.EXPECT().CreateFinding(ctx, FindingTypeRelationship, extensionID, "EXT_Edge", "EXT_Env", "EXT_New", "New", "").Return(createdFinding, nil)
				mock.database.EXPECT().CreateRemediation(ctx, createdFinding.ID, "short", "long", "fix", "fix it").Return(Remediation{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `creating remediation for finding "EXT_New": database unavailable`},
		},
		{
			name:   "error_-_updating_finding",
			inputs: []RelationshipFindingInput{keptInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetFindingsByExtensionId(ctx, extensionID).Return([]Finding{keptFinding}, nil)
				mock.database.EXPECT().UpdateFinding(ctx, keptFinding.ID, keptFindingInput).Return(Finding{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "error updating finding: database unavailable"},
		},
		{
			name:   "error_-_updating_remediation",
			inputs: []RelationshipFindingInput{keptInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetFindingsByExtensionId(ctx, extensionID).Return([]Finding{keptFinding}, nil)
				mock.database.EXPECT().UpdateFinding(ctx, keptFinding.ID, keptFindingInput).Return(updatedFinding, nil)
				mock.database.EXPECT().UpdateRemediation(ctx, updatedFinding.ID, "short", "long", "fix", "fix it").Return(Remediation{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `updating remediation for finding "EXT_Kept": database unavailable`},
		},
		{
			name: "error_-_deleting_finding",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetFindingsByExtensionId(ctx, extensionID).Return([]Finding{removedFinding}, nil)
				mock.database.EXPECT().DeleteFinding(ctx, removedFinding.ID).Return(unexpectedErr)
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
			actual, err := service.reconcileFindings(ctx, extensionID, testCase.inputs)

			assert.Equal(t, testCase.expected.result, actual)
			assert.ErrorIs(t, err, testCase.expected.err)
			if testCase.expected.message != "" {
				assert.EqualError(t, err, testCase.expected.message)
			}
		})
	}
}
