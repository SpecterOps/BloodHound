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
	transactionmocks "github.com/specterops/bloodhound/packages/go/pgtransaction/mocks"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/specterops/bloodhound/server/assetgrouptags"
	assetgrouptagsmocks "github.com/specterops/bloodhound/server/assetgrouptags/mocks"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services/mocks"
	"github.com/specterops/bloodhound/server/savedqueries"
	savedqueriesmocks "github.com/specterops/bloodhound/server/savedqueries/mocks"
	"github.com/stretchr/testify/assert"
)

// TestService_UpsertExtension covers creating and updating an extension, and checks that nothing is
// committed when a step fails.
func TestService_UpsertExtension(t *testing.T) {
	t.Parallel()

	type mock struct {
		database                     *mocks.MockDatabase
		transactionStore             *mocks.MockDatabase
		transaction                  *transactionmocks.MockTransaction
		savedQueriesAdapterGenerator *savedqueriesmocks.MockExtensionSavedQueriesAdapterGenerator
		savedQueriesAdapter          *savedqueriesmocks.MockExtensionSavedQueriesAdapter
		pzRulesAdapterGenerator      *assetgrouptagsmocks.MockExtensionPZRulesAdapterGenerator
		pzRulesAdapter               *assetgrouptagsmocks.MockExtensionPZRulesAdapter
	}

	type expected struct {
		result services.GraphExtensionUpsertResult
		err    error
	}

	type testData struct {
		name       string
		input      services.GraphExtensionInput
		setupMocks func(mock)
		expected   expected
	}

	var (
		ctx                 = context.Background()
		unexpectedErr       = errors.New("database unavailable")
		extensionInput      = services.ExtensionInput{Name: "ext", DisplayName: "Extension", Version: "1.0.0", Namespace: "EXT"}
		graphExtensionInput = services.GraphExtensionInput{ExtensionInput: extensionInput}
		nameFilter          = params.Filters{"name": []params.Filter{{Operator: params.Equals, Value: "ext", SetOperator: params.FilterAnd, IsStringData: true}}}
		extensionFilter     = params.Filters{"schema_extension_id": {{Operator: params.Equals, Value: "5", SetOperator: params.FilterAnd}}}
		newExtension        = services.Extension{Name: "ext", DisplayName: "Extension", Version: "1.0.0", Namespace: "EXT"}
		createdExtension    = services.Extension{ID: 5, Name: "ext", DisplayName: "Extension", Version: "1.0.0", Namespace: "EXT"}
		storedExtension     = services.Extension{ID: 5, Name: "ext", DisplayName: "Old", Version: "0.9.0", Namespace: "OLD"}
		updatedExtension    = services.Extension{ID: 5, Name: "ext", DisplayName: "Extension", Version: "1.0.0", Namespace: "EXT"}
		builtinExtension    = services.Extension{ID: 1, Name: "ext", IsBuiltin: true}
		beginTransaction    = func(mock mock) {
			mock.database.EXPECT().BeginTransaction(ctx).Return(mock.transaction, nil)
			mock.database.EXPECT().NewTransactionStore(mock.transaction).Return(mock.transactionStore)
			mock.savedQueriesAdapterGenerator.EXPECT().NewTransactionAdapter(mock.transaction).Return(mock.savedQueriesAdapter)
			mock.pzRulesAdapterGenerator.EXPECT().NewTransactionAdapter(mock.transaction).Return(mock.pzRulesAdapter)
			mock.transaction.EXPECT().Rollback(ctx).Return(nil)
		}
		createExtension = func(mock mock) {
			beginTransaction(mock)
			mock.transactionStore.EXPECT().ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1).Return([]services.Extension{}, 0, nil)
			mock.transactionStore.EXPECT().CreateExtension(ctx, newExtension).Return(createdExtension, nil)
		}
		fetchEmptyExtensionSchema = func(mock mock) {
			mock.transactionStore.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, int32(5)).Return([]services.NodeKind{}, nil)
			mock.transactionStore.EXPECT().GetCustomNodeKinds(ctx).Return([]services.CustomNodeKind{}, nil)
			mock.transactionStore.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, int32(5)).Return([]services.RelationshipKind{}, nil)
			mock.transactionStore.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]services.Environment{}, 0, nil)
			mock.transactionStore.EXPECT().GetFindingsByExtensionId(ctx, int32(5)).Return([]services.Finding{}, nil)
		}
		reconcileEmptyAdapterInputs = func(mock mock) {
			mock.savedQueriesAdapter.EXPECT().ReconcileExtensionSavedQueries(ctx, int32(5), savedqueries.SavedQueriesInput{}).Return(reconcile.Result[savedqueries.SavedQuery]{}, nil)
			mock.pzRulesAdapter.EXPECT().ReconcileExtensionPZRules(ctx, int32(5), assetgrouptags.PZRulesInput{}).Return(reconcile.Result[assetgrouptags.AssetGroupTagSelector]{}, nil)
		}
		infoInput         = services.KindInfoInput{InfoKey: "overview", Title: "Overview"}
		nodeInput         = services.NodeInput{Name: "EXT_Node", IsDisplayKind: true, Icon: "user", IconColor: "#FFFFFF", Info: services.KindInfoInputs{infoInput}}
		relationshipInput = services.RelationshipKindInput{Name: "EXT_Edge", Info: services.KindInfoInputs{infoInput}}
		environmentInput  = services.EnvironmentInput{EnvironmentKindName: "EXT_Env", SourceKindName: "EXT_Source"}
		findingInput      = services.RelationshipFindingInput{Name: "EXT_Finding", RelationshipKindName: "EXT_Edge", EnvironmentKindName: "EXT_Env"}
		savedQueryInput   = services.SavedQueryInput{QueryKey: "ext-query", Name: "Query", Query: "MATCH (n) RETURN n"}
		pzRuleInput       = services.PZRuleInput{ExtensionRuleId: "ext-rule", Name: "Rule", Seeds: []services.SelectorSeedInput{{Type: services.SelectorTypeCypher, Value: "MATCH (n) RETURN n"}}, Enabled: true}
		schemaInput       = services.GraphExtensionInput{ExtensionInput: extensionInput, NodeKindsInput: services.NodesInput{nodeInput}, RelationshipKindsInput: []services.RelationshipKindInput{relationshipInput}, EnvironmentsInput: services.EnvironmentsInput{environmentInput}, RelationshipFindingsInput: []services.RelationshipFindingInput{findingInput}, SavedQueriesInput: services.SavedQueriesInput{savedQueryInput}, PZRulesInput: services.PZRulesInput{pzRuleInput}}
		nodeKind          = services.NodeKind{ID: 1, KindID: 11, Name: "EXT_Node", IsDisplayKind: true, Icon: "user", Color: "#FFFFFF"}
		relationshipKind  = services.RelationshipKind{ID: 2, KindID: 12, Name: "EXT_Edge"}
		nodeInfo          = services.KindInfo{ID: 100, KindID: 11, NodeKindID: &nodeKind.ID, InfoKey: "overview", Title: "Overview"}
		relationshipInfo  = services.KindInfo{ID: 101, KindID: 12, RelationshipKindID: &relationshipKind.ID, InfoKey: "overview", Title: "Overview"}
		nodeIcon          = services.CustomNodeKind{KindName: "EXT_Node", SchemaNodeKindId: &nodeKind.ID, Config: services.CustomNodeKindConfig{Icon: services.DisplayNodeIcon{Type: services.DisplayNodeTypeFontAwesome, Name: "user", Color: "#FFFFFF"}}}
		environment       = services.Environment{ID: 3, EnvironmentKindName: "EXT_Env"}
		finding           = services.Finding{ID: 4, Name: "EXT_Finding"}
		savedQuery        = savedqueries.SavedQuery{ID: 6, Name: "Query"}
		selector          = assetgrouptags.AssetGroupTagSelector{ID: 7, Name: "Rule"}
	)

	tt := []testData{
		{
			name:  "success_-_creates_extension",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				beginTransaction(mock)
				mock.transactionStore.EXPECT().ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1).Return([]services.Extension{}, 0, nil)
				mock.transactionStore.EXPECT().CreateExtension(ctx, newExtension).Return(createdExtension, nil)
				fetchEmptyExtensionSchema(mock)
				reconcileEmptyAdapterInputs(mock)
				mock.transaction.EXPECT().Commit(ctx).Return(nil)
			},
			expected: expected{result: services.GraphExtensionUpsertResult{ExtensionExisted: false, Extension: createdExtension}},
		},
		{
			name:  "success_-_updates_extension",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				beginTransaction(mock)
				mock.transactionStore.EXPECT().ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1).Return([]services.Extension{storedExtension}, 1, nil)
				mock.transactionStore.EXPECT().UpdateExtension(ctx, updatedExtension).Return(updatedExtension, nil)
				fetchEmptyExtensionSchema(mock)
				reconcileEmptyAdapterInputs(mock)
				mock.transaction.EXPECT().Commit(ctx).Return(nil)
			},
			expected: expected{result: services.GraphExtensionUpsertResult{ExtensionExisted: true, Extension: updatedExtension}},
		},
		{
			name:  "error_-_beginning_transaction",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				mock.database.EXPECT().BeginTransaction(ctx).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_finding_extension",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				beginTransaction(mock)
				mock.transactionStore.EXPECT().ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1).Return(nil, 0, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_creating_extension",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				beginTransaction(mock)
				mock.transactionStore.EXPECT().ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1).Return([]services.Extension{}, 0, nil)
				mock.transactionStore.EXPECT().CreateExtension(ctx, newExtension).Return(services.Extension{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_updating_extension",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				beginTransaction(mock)
				mock.transactionStore.EXPECT().ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1).Return([]services.Extension{storedExtension}, 1, nil)
				mock.transactionStore.EXPECT().UpdateExtension(ctx, updatedExtension).Return(services.Extension{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_rejects_builtin_extension",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				beginTransaction(mock)
				mock.transactionStore.EXPECT().ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1).Return([]services.Extension{builtinExtension}, 1, nil)
			},
			expected: expected{err: services.ErrGraphExtensionBuiltIn},
		},
		{
			name:  "error_-_committing_transaction",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				beginTransaction(mock)
				mock.transactionStore.EXPECT().ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1).Return([]services.Extension{}, 0, nil)
				mock.transactionStore.EXPECT().CreateExtension(ctx, newExtension).Return(createdExtension, nil)
				fetchEmptyExtensionSchema(mock)
				reconcileEmptyAdapterInputs(mock)
				mock.transaction.EXPECT().Commit(ctx).Return(unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "success_-_returns_schema_results",
			input: schemaInput,
			setupMocks: func(mock mock) {
				createExtension(mock)
				mock.transactionStore.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, int32(5)).Return([]services.NodeKind{}, nil)
				mock.transactionStore.EXPECT().CreateGraphSchemaNodeKind(ctx, int32(5), nodeInput).Return(nodeKind, nil)
				mock.transactionStore.EXPECT().CreateKindInfo(ctx, int32(11), &nodeKind.ID, (*int32)(nil), infoInput).Return(nodeInfo, nil)
				mock.transactionStore.EXPECT().GetCustomNodeKinds(ctx).Return([]services.CustomNodeKind{}, nil)
				mock.transactionStore.EXPECT().CreateCustomNodeKinds(ctx, []services.CustomNodeKind{nodeIcon}).Return([]services.CustomNodeKind{nodeIcon}, nil)
				mock.transactionStore.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, int32(5)).Return([]services.RelationshipKind{}, nil)
				mock.transactionStore.EXPECT().CreateGraphSchemaRelationshipKind(ctx, int32(5), relationshipInput).Return(relationshipKind, nil)
				mock.transactionStore.EXPECT().CreateKindInfo(ctx, int32(12), (*int32)(nil), &relationshipKind.ID, infoInput).Return(relationshipInfo, nil)
				mock.transactionStore.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]services.Environment{}, 0, nil)
				mock.transactionStore.EXPECT().CreateEnvironment(ctx, int32(5), "EXT_Env", "EXT_Source").Return(environment, nil)
				mock.transactionStore.EXPECT().GetFindingsByExtensionId(ctx, int32(5)).Return([]services.Finding{}, nil)
				mock.transactionStore.EXPECT().CreateFinding(ctx, services.FindingTypeRelationship, int32(5), "EXT_Edge", "EXT_Env", "EXT_Finding", "", "").Return(finding, nil)
				mock.transactionStore.EXPECT().CreateRemediation(ctx, int32(4), "", "", "", "").Return(services.Remediation{}, nil)
				mock.savedQueriesAdapter.EXPECT().ReconcileExtensionSavedQueries(ctx, int32(5), savedqueries.SavedQueriesInput{{QueryKey: "ext-query", Name: "Query", Query: "MATCH (n) RETURN n"}}).Return(reconcile.Result[savedqueries.SavedQuery]{Created: []savedqueries.SavedQuery{savedQuery}}, nil)
				// The seed type is written as its number (2, Cypher) because assetgrouptags does not export its constants.
				mock.pzRulesAdapter.EXPECT().ReconcileExtensionPZRules(ctx, int32(5), assetgrouptags.PZRulesInput{{ExtensionRuleId: "ext-rule", Name: "Rule", Seeds: []assetgrouptags.SelectorSeed{{Type: 2, Value: "MATCH (n) RETURN n"}}, Enabled: true}}).Return(reconcile.Result[assetgrouptags.AssetGroupTagSelector]{Created: []assetgrouptags.AssetGroupTagSelector{selector}}, nil)
				mock.transaction.EXPECT().Commit(ctx).Return(nil)
			},
			expected: expected{result: services.GraphExtensionUpsertResult{
				Extension:                  createdExtension,
				NodeKindsResult:            reconcile.Result[services.NodeKind]{Created: []services.NodeKind{nodeKind}},
				RelationshipKindsResult:    reconcile.Result[services.RelationshipKind]{Created: []services.RelationshipKind{relationshipKind}},
				KindInfosResult:            reconcile.Result[services.KindInfo]{Created: []services.KindInfo{nodeInfo, relationshipInfo}},
				EnvironmentsResult:         reconcile.Result[services.Environment]{Created: []services.Environment{environment}},
				RelationshipFindingsResult: reconcile.Result[services.Finding]{Created: []services.Finding{finding}},
				SavedQueriesResult:         reconcile.Result[savedqueries.SavedQuery]{Created: []savedqueries.SavedQuery{savedQuery}},
				PZRulesResult:              reconcile.Result[assetgrouptags.AssetGroupTagSelector]{Created: []assetgrouptags.AssetGroupTagSelector{selector}},
			}},
		},
		{
			name:  "error_-_reconciling_node_kinds",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				createExtension(mock)
				mock.transactionStore.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, int32(5)).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_upserting_custom_icons",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				createExtension(mock)
				mock.transactionStore.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, int32(5)).Return([]services.NodeKind{}, nil)
				mock.transactionStore.EXPECT().GetCustomNodeKinds(ctx).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_reconciling_relationship_kinds",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				createExtension(mock)
				mock.transactionStore.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, int32(5)).Return([]services.NodeKind{}, nil)
				mock.transactionStore.EXPECT().GetCustomNodeKinds(ctx).Return([]services.CustomNodeKind{}, nil)
				mock.transactionStore.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, int32(5)).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_reconciling_environments",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				createExtension(mock)
				mock.transactionStore.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, int32(5)).Return([]services.NodeKind{}, nil)
				mock.transactionStore.EXPECT().GetCustomNodeKinds(ctx).Return([]services.CustomNodeKind{}, nil)
				mock.transactionStore.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, int32(5)).Return([]services.RelationshipKind{}, nil)
				mock.transactionStore.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return(nil, 0, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_reconciling_findings",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				createExtension(mock)
				mock.transactionStore.EXPECT().GetGraphSchemaNodeKindsByExtensionId(ctx, int32(5)).Return([]services.NodeKind{}, nil)
				mock.transactionStore.EXPECT().GetCustomNodeKinds(ctx).Return([]services.CustomNodeKind{}, nil)
				mock.transactionStore.EXPECT().GetGraphSchemaRelationshipKindsByExtensionId(ctx, int32(5)).Return([]services.RelationshipKind{}, nil)
				mock.transactionStore.EXPECT().ListEnvironments(ctx, extensionFilter, params.SortItems(nil), 0, 0).Return([]services.Environment{}, 0, nil)
				mock.transactionStore.EXPECT().GetFindingsByExtensionId(ctx, int32(5)).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_reconciling_saved_queries",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				createExtension(mock)
				fetchEmptyExtensionSchema(mock)
				mock.savedQueriesAdapter.EXPECT().ReconcileExtensionSavedQueries(ctx, int32(5), savedqueries.SavedQueriesInput{}).Return(reconcile.Result[savedqueries.SavedQuery]{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:  "error_-_reconciling_pz_rules",
			input: graphExtensionInput,
			setupMocks: func(mock mock) {
				createExtension(mock)
				fetchEmptyExtensionSchema(mock)
				mock.savedQueriesAdapter.EXPECT().ReconcileExtensionSavedQueries(ctx, int32(5), savedqueries.SavedQueriesInput{}).Return(reconcile.Result[savedqueries.SavedQuery]{}, nil)
				mock.pzRulesAdapter.EXPECT().ReconcileExtensionPZRules(ctx, int32(5), assetgrouptags.PZRulesInput{}).Return(reconcile.Result[assetgrouptags.AssetGroupTagSelector]{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock                     = mocks.NewMockDatabase(t)
				savedQueriesAdapterGeneratorMock = savedqueriesmocks.NewMockExtensionSavedQueriesAdapterGenerator(t)
				pzRulesAdapterGeneratorMock      = assetgrouptagsmocks.NewMockExtensionPZRulesAdapterGenerator(t)
				service                          = services.NewService(databaseMock, savedQueriesAdapterGeneratorMock, pzRulesAdapterGeneratorMock)
			)

			testCase.setupMocks(mock{
				database:                     databaseMock,
				transactionStore:             mocks.NewMockDatabase(t),
				transaction:                  transactionmocks.NewMockTransaction(t),
				savedQueriesAdapterGenerator: savedQueriesAdapterGeneratorMock,
				savedQueriesAdapter:          savedqueriesmocks.NewMockExtensionSavedQueriesAdapter(t),
				pzRulesAdapterGenerator:      pzRulesAdapterGeneratorMock,
				pzRulesAdapter:               assetgrouptagsmocks.NewMockExtensionPZRulesAdapter(t),
			})
			actual, err := service.UpsertExtension(ctx, testCase.input)

			assert.Equal(t, testCase.expected.result, actual)
			assert.ErrorIs(t, err, testCase.expected.err)
		})
	}
}
