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
	"encoding/json"
	"errors"
	"testing"

	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/stretchr/testify/assert"
)

// TestTransactionService_reconcileNodeKinds covers matching node kinds by name, along with their entity
// panels and the stub left for a deleted non-display kind.
func TestTransactionService_reconcileNodeKinds(t *testing.T) {
	t.Parallel()

	type mock struct {
		database *mockDatabase
	}

	type expected struct {
		result  kindReconcileResult[NodeKind]
		err     error
		message string
	}

	type testData struct {
		name       string
		inputs     NodesInput
		setupMocks func(mock)
		expected   expected
	}

	var (
		ctx                = context.Background()
		extensionID        = int32(5)
		unexpectedErr      = errors.New("database unavailable")
		keptKind           = NodeKind{ID: 1, KindID: 11, Name: "EXT_Kept"}
		removedKind        = NodeKind{ID: 2, KindID: 12, Name: "EXT_Removed"}
		removedDisplayKind = NodeKind{ID: 3, KindID: 13, Name: "EXT_RemovedDisplay", IsDisplayKind: true}
		keptInfo           = KindInfo{ID: 100, KindID: 11, NodeKindID: &keptKind.ID, InfoKey: "overview", Title: "Old"}
		staleInfo          = KindInfo{ID: 101, KindID: 11, NodeKindID: &keptKind.ID, InfoKey: "stale"}
		removedInfo        = KindInfo{ID: 102, KindID: 12, NodeKindID: &removedKind.ID, InfoKey: "details"}
		overviewInput      = KindInfoInput{InfoKey: "overview", Title: "Overview", Position: 1, Content: json.RawMessage(`{"text":"overview"}`)}
		summaryInput       = KindInfoInput{InfoKey: "summary", Title: "Summary"}
		keptInput          = NodeInput{Name: "EXT_Kept", DisplayName: "Kept", Description: "Kept kind", Icon: "user", IconColor: "#FFFFFF", Info: KindInfoInputs{overviewInput}}
		newInput           = NodeInput{Name: "EXT_New", Info: KindInfoInputs{summaryInput}}
		updatedKind        = NodeKind{ID: 1, KindID: 11, Name: "EXT_Kept", DisplayName: "Kept", Description: "Kept kind", Icon: "user", Color: "#FFFFFF"}
		createdKind        = NodeKind{ID: 4, KindID: 14, Name: "EXT_New"}
		updatedInfo        = KindInfo{ID: 100, KindID: 11, NodeKindID: &keptKind.ID, InfoKey: "overview", Title: "Overview", Position: 1, Content: overviewInput.Content}
		createdInfo        = KindInfo{ID: 103, KindID: 14, NodeKindID: &createdKind.ID, InfoKey: "summary", Title: "Summary"}
		stub               = []CustomNodeKind{{KindName: "EXT_Removed", Config: CustomNodeKindStubConfig}}
	)

	tt := []testData{
		{
			name:   "success_-_deletes_updates_and_creates_by_name",
			inputs: NodesInput{keptInput, newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return([]NodeKind{keptKind, removedKind, removedDisplayKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Kept").Return([]KindInfo{keptInfo, staleInfo}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Removed").Return([]KindInfo{removedInfo}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_RemovedDisplay").Return([]KindInfo{}, nil)
				mock.database.EXPECT().CreateCustomNodeKinds(ctx, stub).Return(stub, nil)
				mock.database.EXPECT().DeleteGraphSchemaNodeKind(ctx, removedKind.ID).Return(nil)
				mock.database.EXPECT().DeleteGraphSchemaNodeKind(ctx, removedDisplayKind.ID).Return(nil)
				mock.database.EXPECT().UpdateGraphSchemaNodeKind(ctx, updatedKind).Return(updatedKind, nil)
				mock.database.EXPECT().DeleteKindInfo(ctx, staleInfo.ID).Return(nil)
				mock.database.EXPECT().UpdateKindInfo(ctx, updatedInfo).Return(updatedInfo, nil)
				mock.database.EXPECT().CreateGraphSchemaNodeKind(ctx, extensionID, newInput).Return(createdKind, nil)
				mock.database.EXPECT().CreateKindInfo(ctx, createdKind.KindID, &createdKind.ID, (*int32)(nil), summaryInput).Return(createdInfo, nil)
			},
			expected: expected{result: kindReconcileResult[NodeKind]{
				Kinds: reconcile.Result[NodeKind]{
					Created: []NodeKind{createdKind},
					Updated: []NodeKind{updatedKind},
					Deleted: []NodeKind{removedKind, removedDisplayKind},
				},
				KindInfos: reconcile.Result[KindInfo]{
					Created: []KindInfo{createdInfo},
					Updated: []KindInfo{updatedInfo},
					Deleted: []KindInfo{removedInfo, staleInfo},
				},
			}},
		},
		{
			name: "success_-_ignores_kind_already_stubbed",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return([]NodeKind{removedKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Removed").Return([]KindInfo{removedInfo}, nil)
				mock.database.EXPECT().CreateCustomNodeKinds(ctx, stub).Return(nil, ErrDuplicateCustomNodeKindName)
				mock.database.EXPECT().DeleteGraphSchemaNodeKind(ctx, removedKind.ID).Return(nil)
			},
			expected: expected{result: kindReconcileResult[NodeKind]{
				Kinds:     reconcile.Result[NodeKind]{Deleted: []NodeKind{removedKind}},
				KindInfos: reconcile.Result[KindInfo]{Deleted: []KindInfo{removedInfo}},
			}},
		},
		{
			name: "error_-_fetching_node_kinds",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "fetching node kinds: database unavailable"},
		},
		{
			name: "error_-_fetching_kind_infos",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return([]NodeKind{keptKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Kept").Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `fetching kind infos for node kind "EXT_Kept": database unavailable`},
		},
		{
			name:   "error_-_creating_node_kind",
			inputs: NodesInput{newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return([]NodeKind{}, nil)
				mock.database.EXPECT().CreateGraphSchemaNodeKind(ctx, extensionID, newInput).Return(NodeKind{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "database unavailable"},
		},
		{
			name:   "error_-_creating_kind_infos",
			inputs: NodesInput{newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return([]NodeKind{}, nil)
				mock.database.EXPECT().CreateGraphSchemaNodeKind(ctx, extensionID, newInput).Return(createdKind, nil)
				mock.database.EXPECT().CreateKindInfo(ctx, createdKind.KindID, &createdKind.ID, (*int32)(nil), summaryInput).Return(KindInfo{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "failed to create node kind info: database unavailable"},
		},
		{
			name:   "error_-_updating_node_kind",
			inputs: NodesInput{keptInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return([]NodeKind{keptKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Kept").Return([]KindInfo{}, nil)
				mock.database.EXPECT().UpdateGraphSchemaNodeKind(ctx, updatedKind).Return(NodeKind{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "database unavailable"},
		},
		{
			name:   "error_-_updating_kind_infos",
			inputs: NodesInput{keptInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return([]NodeKind{keptKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Kept").Return([]KindInfo{keptInfo}, nil)
				mock.database.EXPECT().UpdateGraphSchemaNodeKind(ctx, updatedKind).Return(updatedKind, nil)
				mock.database.EXPECT().UpdateKindInfo(ctx, updatedInfo).Return(KindInfo{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "failed to reconcile node kind info: database unavailable"},
		},
		{
			name: "error_-_stubbing_node_kind",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return([]NodeKind{removedKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Removed").Return([]KindInfo{}, nil)
				mock.database.EXPECT().CreateCustomNodeKinds(ctx, stub).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `stubbing node kind "EXT_Removed": database unavailable`},
		},
		{
			name: "error_-_deleting_node_kind",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID).Return([]NodeKind{removedDisplayKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_RemovedDisplay").Return([]KindInfo{}, nil)
				mock.database.EXPECT().DeleteGraphSchemaNodeKind(ctx, removedDisplayKind.ID).Return(unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `deleting node kind "EXT_RemovedDisplay": database unavailable`},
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
			actual, err := service.reconcileNodeKinds(ctx, extensionID, testCase.inputs)

			assert.Equal(t, testCase.expected.result, actual)
			assert.ErrorIs(t, err, testCase.expected.err)
			if testCase.expected.message != "" {
				assert.EqualError(t, err, testCase.expected.message)
			}
		})
	}
}

// TestTransactionService_upsertCustomIcons covers giving display kinds an icon and dropping the icon of
// kinds that are no longer display kinds.
func TestTransactionService_upsertCustomIcons(t *testing.T) {
	t.Parallel()

	type mock struct {
		database *mockDatabase
	}

	type expected struct {
		err     error
		message string
	}

	type testData struct {
		name       string
		nodeKinds  []NodeKind
		setupMocks func(mock)
		expected   expected
	}

	var (
		ctx              = context.Background()
		unexpectedErr    = errors.New("database unavailable")
		newDisplayKind   = NodeKind{ID: 1, Name: "EXT_New", IsDisplayKind: true, Icon: "user", Color: "#FFFFFF"}
		savedDisplayKind = NodeKind{ID: 2, Name: "EXT_Saved", IsDisplayKind: true, Color: "#000000"}
		demotedKind      = NodeKind{ID: 3, Name: "EXT_Demoted"}
		plainKind        = NodeKind{ID: 4, Name: "EXT_Plain"}
		savedIcon        = CustomNodeKind{KindName: "EXT_Saved", Config: CustomNodeKindConfig{Icon: DisplayNodeIcon{Type: DisplayNodeTypeFontAwesome, Name: "house", Color: "#FF0000"}}}
		demotedIcon      = CustomNodeKind{KindName: "EXT_Demoted", Config: CustomNodeKindConfig{Icon: DisplayNodeIcon{Type: DisplayNodeTypeFontAwesome, Name: "user", Color: "#FFFFFF"}}}
		newIcon          = CustomNodeKind{KindName: "EXT_New", SchemaNodeKindId: &newDisplayKind.ID, Config: CustomNodeKindConfig{Icon: DisplayNodeIcon{Type: DisplayNodeTypeFontAwesome, Name: "user", Color: "#FFFFFF"}}}
		updatedSavedIcon = CustomNodeKind{KindName: "EXT_Saved", SchemaNodeKindId: &savedDisplayKind.ID, Config: CustomNodeKindConfig{Icon: DisplayNodeIcon{Type: DisplayNodeTypeFontAwesome, Name: "house", Color: "#000000"}}}
		blankIconKind    = NodeKind{ID: 5, Name: "EXT_Saved", IsDisplayKind: true}
		keptIcon         = CustomNodeKind{KindName: "EXT_Saved", SchemaNodeKindId: &blankIconKind.ID, Config: savedIcon.Config}
	)

	tt := []testData{
		{
			name:      "success_-_creates_updates_and_deletes_icons",
			nodeKinds: []NodeKind{newDisplayKind, savedDisplayKind, demotedKind, plainKind},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetCustomNodeKinds(ctx).Return([]CustomNodeKind{savedIcon, demotedIcon}, nil)
				mock.database.EXPECT().CreateCustomNodeKinds(ctx, []CustomNodeKind{newIcon}).Return([]CustomNodeKind{newIcon}, nil)
				mock.database.EXPECT().UpdateCustomNodeKind(ctx, updatedSavedIcon).Return(updatedSavedIcon, nil)
				mock.database.EXPECT().DeleteCustomNodeKind(ctx, "EXT_Demoted").Return(nil)
			},
		},
		{
			name:      "success_-_keeps_saved_icon_when_blank",
			nodeKinds: []NodeKind{blankIconKind},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetCustomNodeKinds(ctx).Return([]CustomNodeKind{savedIcon}, nil)
				mock.database.EXPECT().UpdateCustomNodeKind(ctx, keptIcon).Return(keptIcon, nil)
			},
		},
		{
			name:      "success_-_skips_create_without_new_icons",
			nodeKinds: []NodeKind{plainKind},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetCustomNodeKinds(ctx).Return([]CustomNodeKind{}, nil)
			},
		},
		{
			name: "error_-_fetching_custom_node_kinds",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetCustomNodeKinds(ctx).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "fetching custom node kinds: database unavailable"},
		},
		{
			name:      "error_-_creating_custom_icons",
			nodeKinds: []NodeKind{newDisplayKind},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetCustomNodeKinds(ctx).Return([]CustomNodeKind{}, nil)
				mock.database.EXPECT().CreateCustomNodeKinds(ctx, []CustomNodeKind{newIcon}).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "creating custom icons: database unavailable"},
		},
		{
			name:      "error_-_updating_custom_icon",
			nodeKinds: []NodeKind{savedDisplayKind},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetCustomNodeKinds(ctx).Return([]CustomNodeKind{savedIcon}, nil)
				mock.database.EXPECT().UpdateCustomNodeKind(ctx, updatedSavedIcon).Return(CustomNodeKind{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `updating custom icon for node kind "EXT_Saved": database unavailable`},
		},
		{
			name:      "error_-_deleting_custom_icon",
			nodeKinds: []NodeKind{demotedKind},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetCustomNodeKinds(ctx).Return([]CustomNodeKind{demotedIcon}, nil)
				mock.database.EXPECT().DeleteCustomNodeKind(ctx, "EXT_Demoted").Return(unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `deleting custom icon for node kind "EXT_Demoted": database unavailable`},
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
			err := service.upsertCustomIcons(ctx, testCase.nodeKinds)

			assert.ErrorIs(t, err, testCase.expected.err)
			if testCase.expected.message != "" {
				assert.EqualError(t, err, testCase.expected.message)
			}
		})
	}
}

// TestTransactionService_reconcileRelationshipKinds covers matching relationship kinds by name, along with
// their entity panels.
func TestTransactionService_reconcileRelationshipKinds(t *testing.T) {
	t.Parallel()

	type mock struct {
		database *mockDatabase
	}

	type expected struct {
		result  kindReconcileResult[RelationshipKind]
		err     error
		message string
	}

	type testData struct {
		name       string
		inputs     []RelationshipKindInput
		setupMocks func(mock)
		expected   expected
	}

	var (
		ctx           = context.Background()
		extensionID   = int32(5)
		unexpectedErr = errors.New("database unavailable")
		keptKind      = RelationshipKind{ID: 1, KindID: 11, Name: "EXT_Kept"}
		removedKind   = RelationshipKind{ID: 2, KindID: 12, Name: "EXT_Removed"}
		keptInfo      = KindInfo{ID: 100, KindID: 11, RelationshipKindID: &keptKind.ID, InfoKey: "overview", Title: "Old"}
		staleInfo     = KindInfo{ID: 101, KindID: 11, RelationshipKindID: &keptKind.ID, InfoKey: "stale"}
		removedInfo   = KindInfo{ID: 102, KindID: 12, RelationshipKindID: &removedKind.ID, InfoKey: "details"}
		overviewInput = KindInfoInput{InfoKey: "overview", Title: "Overview", Position: 1, Content: json.RawMessage(`{"text":"overview"}`)}
		summaryInput  = KindInfoInput{InfoKey: "summary", Title: "Summary"}
		keptInput     = RelationshipKindInput{Name: "EXT_Kept", Description: "Kept kind", IsTraversable: true, Info: KindInfoInputs{overviewInput}}
		newInput      = RelationshipKindInput{Name: "EXT_New", Info: KindInfoInputs{summaryInput}}
		updatedKind   = RelationshipKind{ID: 1, KindID: 11, Name: "EXT_Kept", Description: "Kept kind", IsTraversable: true}
		createdKind   = RelationshipKind{ID: 3, KindID: 13, Name: "EXT_New"}
		updatedInfo   = KindInfo{ID: 100, KindID: 11, RelationshipKindID: &keptKind.ID, InfoKey: "overview", Title: "Overview", Position: 1, Content: overviewInput.Content}
		createdInfo   = KindInfo{ID: 103, KindID: 13, RelationshipKindID: &createdKind.ID, InfoKey: "summary", Title: "Summary"}
	)

	tt := []testData{
		{
			name:   "success_-_deletes_updates_and_creates_by_name",
			inputs: []RelationshipKindInput{keptInput, newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, extensionID).Return([]RelationshipKind{keptKind, removedKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Kept").Return([]KindInfo{keptInfo, staleInfo}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Removed").Return([]KindInfo{removedInfo}, nil)
				mock.database.EXPECT().DeleteGraphSchemaRelationshipKind(ctx, removedKind.ID).Return(nil)
				mock.database.EXPECT().UpdateGraphSchemaRelationshipKind(ctx, updatedKind).Return(updatedKind, nil)
				mock.database.EXPECT().DeleteKindInfo(ctx, staleInfo.ID).Return(nil)
				mock.database.EXPECT().UpdateKindInfo(ctx, updatedInfo).Return(updatedInfo, nil)
				mock.database.EXPECT().CreateGraphSchemaRelationshipKind(ctx, extensionID, newInput).Return(createdKind, nil)
				mock.database.EXPECT().CreateKindInfo(ctx, createdKind.KindID, (*int32)(nil), &createdKind.ID, summaryInput).Return(createdInfo, nil)
			},
			expected: expected{result: kindReconcileResult[RelationshipKind]{
				Kinds: reconcile.Result[RelationshipKind]{
					Created: []RelationshipKind{createdKind},
					Updated: []RelationshipKind{updatedKind},
					Deleted: []RelationshipKind{removedKind},
				},
				KindInfos: reconcile.Result[KindInfo]{
					Created: []KindInfo{createdInfo},
					Updated: []KindInfo{updatedInfo},
					Deleted: []KindInfo{removedInfo, staleInfo},
				},
			}},
		},
		{
			name: "error_-_fetching_relationship_kinds",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, extensionID).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "fetching relationship kinds: database unavailable"},
		},
		{
			name: "error_-_fetching_kind_infos",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, extensionID).Return([]RelationshipKind{keptKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Kept").Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `fetching kind infos for relationship kind "EXT_Kept": database unavailable`},
		},
		{
			name:   "error_-_creating_relationship_kind",
			inputs: []RelationshipKindInput{newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, extensionID).Return([]RelationshipKind{}, nil)
				mock.database.EXPECT().CreateGraphSchemaRelationshipKind(ctx, extensionID, newInput).Return(RelationshipKind{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "database unavailable"},
		},
		{
			name:   "error_-_creating_kind_infos",
			inputs: []RelationshipKindInput{newInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, extensionID).Return([]RelationshipKind{}, nil)
				mock.database.EXPECT().CreateGraphSchemaRelationshipKind(ctx, extensionID, newInput).Return(createdKind, nil)
				mock.database.EXPECT().CreateKindInfo(ctx, createdKind.KindID, (*int32)(nil), &createdKind.ID, summaryInput).Return(KindInfo{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "failed to create relationship kind info: database unavailable"},
		},
		{
			name:   "error_-_updating_relationship_kind",
			inputs: []RelationshipKindInput{keptInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, extensionID).Return([]RelationshipKind{keptKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Kept").Return([]KindInfo{}, nil)
				mock.database.EXPECT().UpdateGraphSchemaRelationshipKind(ctx, updatedKind).Return(RelationshipKind{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "database unavailable"},
		},
		{
			name:   "error_-_updating_kind_infos",
			inputs: []RelationshipKindInput{keptInput},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, extensionID).Return([]RelationshipKind{keptKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Kept").Return([]KindInfo{keptInfo}, nil)
				mock.database.EXPECT().UpdateGraphSchemaRelationshipKind(ctx, updatedKind).Return(updatedKind, nil)
				mock.database.EXPECT().UpdateKindInfo(ctx, updatedInfo).Return(KindInfo{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: "failed to reconcile relationship kind info: database unavailable"},
		},
		{
			name: "error_-_deleting_relationship_kind",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, extensionID).Return([]RelationshipKind{removedKind}, nil)
				mock.database.EXPECT().GetKindInfos(ctx, "EXT_Removed").Return([]KindInfo{}, nil)
				mock.database.EXPECT().DeleteGraphSchemaRelationshipKind(ctx, removedKind.ID).Return(unexpectedErr)
			},
			expected: expected{err: unexpectedErr, message: `deleting relationship kind "EXT_Removed": database unavailable`},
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
			actual, err := service.reconcileRelationshipKinds(ctx, extensionID, testCase.inputs)

			assert.Equal(t, testCase.expected.result, actual)
			assert.ErrorIs(t, err, testCase.expected.err)
			if testCase.expected.message != "" {
				assert.EqualError(t, err, testCase.expected.message)
			}
		})
	}
}
