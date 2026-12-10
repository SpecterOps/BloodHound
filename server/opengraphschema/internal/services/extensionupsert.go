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

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/specterops/bloodhound/server/savedqueries"
)

// GraphExtensionInput is the desired state of an OpenGraph extension, mirroring the legacy
// model.GraphExtensionInput.
//
// POC: covers extension metadata and saved queries only. RelationshipKindsInput, NodeKindsInput,
// EnvironmentsInput, RelationshipFindingsInput and PZRulesInput are added the same way: store-owned
// ones through s.db, slice-owned ones through an adapter field that newTransactionService also rebinds.
type GraphExtensionInput struct {
	ExtensionInput    ExtensionInput
	SavedQueriesInput savedqueries.SavedQueriesInput
}

// ExtensionInput is the extension metadata in a GraphExtensionInput.
type ExtensionInput struct {
	Name        string
	DisplayName string
	Version     string
	Namespace   string // the required extension prefix for node and edge kind names
}

// GetDisplayName returns the display name, falling back to the extension name when none is set.
func (s ExtensionInput) GetDisplayName() string {
	if s.DisplayName != "" {
		return s.DisplayName
	}
	return s.Name
}

// GraphExtensionUpsertResult contains the persisted extension and entity outcomes from an extension
// upsert, mirroring the legacy model.GraphExtensionUpsertResult.
type GraphExtensionUpsertResult struct {
	ExtensionExisted   bool      // indicates whether the extension was created or updated, used when determining appropriate API response
	Extension          Extension // persisted graph schema extension record used for logging
	SavedQueriesResult reconcile.Result[savedqueries.SavedQuery]
}

// UpsertExtension creates or updates an extension and reconciles its child records in one
// transaction. It owns the transaction's lifecycle and runs the work on a transaction-scoped copy
// of the service, so a failure at any step rolls back every earlier step, including writes made
// by the other slices.
func (s *Service) UpsertExtension(ctx context.Context, graphExtensionInput GraphExtensionInput) (GraphExtensionUpsertResult, error) {
	transaction, err := s.db.BeginTransaction(ctx)
	if err != nil {
		return GraphExtensionUpsertResult{}, err
	}
	// Rollback after a successful Commit returns ErrTxClosed and does nothing, so deferring it
	// unconditionally only undoes work when a step below returns early.
	defer func() {
		_ = transaction.Rollback(ctx)
	}()

	transactionService := s.newTransactionService(transaction)

	if result, err := transactionService.upsertExtension(ctx, graphExtensionInput); err != nil {
		return GraphExtensionUpsertResult{}, err
	} else if err = transaction.Commit(ctx); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("committing extension upsert: %w", err)
	} else {
		// Post-commit side effects (graph kind refresh) belong here, after the data is durable.
		return result, nil
	}
}

// upsertExtension performs the extension upsert steps. Called on a transaction-scoped Service, its
// s.db and s.savedQueries calls all join that transaction without being given it.
func (s *TransactionService) upsertExtension(ctx context.Context, graphExtensionInput GraphExtensionInput) (GraphExtensionUpsertResult, error) {
	var (
		result GraphExtensionUpsertResult
		err    error
	)

	if result.Extension, result.ExtensionExisted, err = s.findOrCreateExtension(ctx, graphExtensionInput.ExtensionInput); err != nil {
		return GraphExtensionUpsertResult{}, err
	} else if result.SavedQueriesResult, err = s.savedQueries.ReconcileExtensionSavedQueries(ctx, result.Extension.ID, graphExtensionInput.SavedQueriesInput); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("reconciling saved queries: %w", err)
	}

	return result, nil
}

// findOrCreateExtension updates the extension named in extensionInput in place, preserving its ID,
// or creates it when none exists. It reports whether the extension already existed and refuses to
// modify built-in extensions.
func (s *TransactionService) findOrCreateExtension(ctx context.Context, extensionInput ExtensionInput) (Extension, bool, error) {
	var nameFilter = params.Filters{"name": []params.Filter{{Operator: params.Equals, Value: extensionInput.Name, SetOperator: params.FilterAnd, IsStringData: true}}}

	existingExtensions, _, err := s.db.ListExtensions(ctx, nameFilter, params.SortItems{}, 0, 1)
	if err != nil {
		return Extension{}, false, fmt.Errorf("finding extension %q: %w", extensionInput.Name, err)
	}

	if len(existingExtensions) == 0 {
		if created, err := s.db.CreateExtension(ctx, Extension{Name: extensionInput.Name, DisplayName: extensionInput.GetDisplayName(), Version: extensionInput.Version, Namespace: extensionInput.Namespace}); err != nil {
			return Extension{}, false, fmt.Errorf("creating extension %q: %w", extensionInput.Name, err)
		} else {
			return created, false, nil
		}
	}

	existing := existingExtensions[0]
	if existing.IsBuiltin {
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
