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
	"fmt"
	"slices"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/pgtransaction"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/specterops/bloodhound/server/assetgrouptags"
	"github.com/specterops/bloodhound/server/savedqueries"
)

// GraphExtensionUpsertResult is returned by UpsertExtension. ExtensionExisted tells the caller whether the
// extension was updated or newly created.
type GraphExtensionUpsertResult struct {
	ExtensionExisted           bool
	Extension                  Extension
	NodeKindsResult            reconcile.Result[NodeKind]
	RelationshipKindsResult    reconcile.Result[RelationshipKind]
	KindInfosResult            reconcile.Result[KindInfo]
	EnvironmentsResult         reconcile.Result[Environment]
	RelationshipFindingsResult reconcile.Result[Finding]
	SavedQueriesResult         reconcile.Result[savedqueries.SavedQuery]
	PZRulesResult              reconcile.Result[assetgrouptags.AssetGroupTagSelector]
}

// UpsertExtension creates or updates an extension along with all of its schema. Everything runs in a
// single transaction, so if any step fails the database is left as it was.
func (s *Service) UpsertExtension(ctx context.Context, graphExtensionInput GraphExtensionInput) (GraphExtensionUpsertResult, error) {
	var (
		transaction pgtransaction.Transaction
		result      GraphExtensionUpsertResult
		err         error
	)

	if transaction, err = s.db.BeginTransaction(ctx); err != nil {
		return GraphExtensionUpsertResult{}, err
	}
	// Rolling back after a successful commit is a no-op, so it is safe to always defer this.
	defer func() {
		_ = transaction.Rollback(ctx)
	}()

	if result, err = s.newTransactionService(transaction).upsertExtension(ctx, graphExtensionInput); err != nil {
		return GraphExtensionUpsertResult{}, err
	} else if err = transaction.Commit(ctx); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("committing extension upsert: %w", err)
	}

	return result, nil
}

type transactionService struct {
	db           Database
	savedQueries savedqueries.ExtensionSavedQueriesAdapter
	pzRules      assetgrouptags.ExtensionPZRulesAdapter
}

func (s *Service) newTransactionService(transaction pgtransaction.Transaction) *transactionService {
	return &transactionService{
		db:           s.db.NewTransactionStore(transaction),
		savedQueries: s.savedQueriesAdapterGenerator.NewTransactionAdapter(transaction),
		pzRules:      s.pzRulesAdapterGenerator.NewTransactionAdapter(transaction),
	}
}

// upsertExtension saves the extension and its child records.
func (s *transactionService) upsertExtension(ctx context.Context, graphExtensionInput GraphExtensionInput) (GraphExtensionUpsertResult, error) {
	var (
		result            GraphExtensionUpsertResult
		nodeKinds         kindReconcileResult[NodeKind]
		relationshipKinds kindReconcileResult[RelationshipKind]
		err               error
	)

	if result.Extension, result.ExtensionExisted, err = s.findOrCreateExtension(ctx, graphExtensionInput.ExtensionInput); err != nil {
		return GraphExtensionUpsertResult{}, err
	} else if nodeKinds, err = s.reconcileNodeKinds(ctx, result.Extension.ID, graphExtensionInput.NodeKindsInput); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("reconciling node kinds: %w", err)
	} else if err = s.upsertCustomIcons(ctx, slices.Concat(nodeKinds.Kinds.Created, nodeKinds.Kinds.Updated)); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("upserting custom icons: %w", err)
	} else if relationshipKinds, err = s.reconcileRelationshipKinds(ctx, result.Extension.ID, graphExtensionInput.RelationshipKindsInput); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("reconciling relationship kinds: %w", err)
	} else if result.EnvironmentsResult, err = s.reconcileEnvironments(ctx, result.Extension.ID, graphExtensionInput.EnvironmentsInput); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("reconciling environments: %w", err)
	} else if result.RelationshipFindingsResult, err = s.reconcileFindings(ctx, result.Extension.ID, graphExtensionInput.RelationshipFindingsInput); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("reconciling findings: %w", err)
	} else if result.SavedQueriesResult, err = s.savedQueries.ReconcileExtensionSavedQueries(ctx, result.Extension.ID, toSavedQueriesAdapterInput(graphExtensionInput.SavedQueriesInput)); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("reconciling saved queries: %w", err)
	} else if result.PZRulesResult, err = s.pzRules.ReconcileExtensionPZRules(ctx, result.Extension.ID, toPZRulesAdapterInput(graphExtensionInput.PZRulesInput)); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("reconciling PZ rules: %w", err)
	}

	result.NodeKindsResult = nodeKinds.Kinds
	result.RelationshipKindsResult = relationshipKinds.Kinds
	result.KindInfosResult = reconcile.Merge(nodeKinds.KindInfos, relationshipKinds.KindInfos)

	return result, nil
}

// findOrCreateExtension updates the extension if one with the same name already exists, keeping its ID,
// and creates it otherwise. Built-in extensions can't be modified.
func (s *transactionService) findOrCreateExtension(ctx context.Context, extensionInput ExtensionInput) (Extension, bool, error) {
	var (
		nameFilter         = params.Filters{"name": []params.Filter{{Operator: params.Equals, Value: extensionInput.Name, SetOperator: params.FilterAnd, IsStringData: true}}}
		existingExtensions []Extension
		existing           Extension
		err                error
	)

	if existingExtensions, _, err = s.db.ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1); err != nil {
		return Extension{}, false, fmt.Errorf("finding extension %q: %w", extensionInput.Name, err)
	} else if len(existingExtensions) == 0 {
		if created, err := s.db.CreateExtension(ctx, Extension{Name: extensionInput.Name, DisplayName: extensionInput.GetDisplayName(), Version: extensionInput.Version, Namespace: extensionInput.Namespace}); err != nil {
			return Extension{}, false, fmt.Errorf("creating extension %q: %w", extensionInput.Name, err)
		} else {
			return created, false, nil
		}
	} else if existing = existingExtensions[0]; existing.IsBuiltin {
		return Extension{}, true, ErrGraphExtensionBuiltIn
	}

	existing.DisplayName = extensionInput.GetDisplayName()
	existing.Version = extensionInput.Version
	existing.Namespace = extensionInput.Namespace

	if updated, err := s.db.UpdateExtension(ctx, existing); err != nil {
		return Extension{}, true, fmt.Errorf("updating extension %q: %w", extensionInput.Name, err)
	} else {
		return updated, true, nil
	}
}
