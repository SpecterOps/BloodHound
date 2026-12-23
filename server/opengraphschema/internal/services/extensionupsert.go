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
	"fmt"
	"log/slog"
	"slices"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/pgtransaction"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/specterops/bloodhound/server/assetgrouptags"
	"github.com/specterops/bloodhound/server/featureflags"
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

// UpsertExtension creates or updates an extension along with all of its schema. Before the transaction opens, PZ
// rules are dropped if tier management is disabled, then the input is validated. The save is a single transaction,
// so a failed save leaves the database as it was. Graph kinds are refreshed after the commit; if that fails, the
// error is returned but the saved data stays.
func (s *Service) UpsertExtension(ctx context.Context, graphExtensionInput GraphExtensionInput) (GraphExtensionUpsertResult, error) {
	var (
		result GraphExtensionUpsertResult
		err    error

		filteredInput = graphExtensionInput
	)

	// PZ rules only have an effect when tier management is on, so drop them when it is off.
	if filteredInput.PZRulesInput != nil {
		if tierManagementEnabled, featureFlagErr := s.featureFlags.IsEnabled(ctx, featureflags.FeatureTierManagement); featureFlagErr != nil {
			return GraphExtensionUpsertResult{}, fmt.Errorf("checking tier management feature flag: %w", featureFlagErr)
		} else if !tierManagementEnabled {
			slog.WarnContext(ctx, "Skipping extension privilege zone rules because tier management is disabled",
				slog.String("extension_name", filteredInput.ExtensionInput.Name),
			)
			filteredInput.PZRulesInput = nil
		}
	}

	if err = s.ValidateExtension(filteredInput); err != nil {
		return GraphExtensionUpsertResult{}, err
	}

	slog.InfoContext(ctx, "Validated OpenGraph extension",
		slog.String("extension_name", filteredInput.ExtensionInput.Name),
		slog.String("extension_version", filteredInput.ExtensionInput.Version),
	)

	if result, err = s.upsertExtension(ctx, filteredInput); err != nil {
		// Translate database-level errors to validation errors for consistent API responses
		if isGraphSchemaDuplicateError(err) || errors.Is(err, ErrKindInfoKindNotFound) {
			return GraphExtensionUpsertResult{}, fmt.Errorf("%w: %w", ErrGraphExtensionValidation, err)
		}
		return GraphExtensionUpsertResult{}, err
	} else if err = s.kindRefresher.RefreshKinds(ctx); err != nil {
		return GraphExtensionUpsertResult{}, fmt.Errorf("refreshing graph kinds: %w", err)
	}

	logExtensionUpsertCompletion(ctx, result)
	return result, nil
}

// logExtensionUpsertCompletion records the persisted reconciliation counts for a successful extension upsert.
func logExtensionUpsertCompletion(ctx context.Context, result GraphExtensionUpsertResult) {
	var extensionOperation string

	if result.ExtensionExisted {
		extensionOperation = "updated"
	} else {
		extensionOperation = "created"
	}

	slog.InfoContext(ctx,
		"Completed OpenGraph extension upsert",
		slog.Int64("extension_id", int64(result.Extension.ID)),
		slog.String("extension_name", result.Extension.Name),
		slog.String("extension_version", result.Extension.Version),
		slog.String("extension_operation", extensionOperation),
		slog.Group("node_kinds",
			slog.Int("count_created", len(result.NodeKindsResult.Created)),
			slog.Int("count_updated", len(result.NodeKindsResult.Updated)),
			slog.Int("count_deleted", len(result.NodeKindsResult.Deleted)),
		),
		slog.Group("relationship_kinds",
			slog.Int("count_created", len(result.RelationshipKindsResult.Created)),
			slog.Int("count_updated", len(result.RelationshipKindsResult.Updated)),
			slog.Int("count_deleted", len(result.RelationshipKindsResult.Deleted)),
		),
		slog.Group("kind_info",
			slog.Int("count_created", len(result.KindInfosResult.Created)),
			slog.Int("count_updated", len(result.KindInfosResult.Updated)),
			slog.Int("count_deleted", len(result.KindInfosResult.Deleted)),
		),
		slog.Group("environments",
			slog.Int("count_created", len(result.EnvironmentsResult.Created)),
			slog.Int("count_updated", len(result.EnvironmentsResult.Updated)),
			slog.Int("count_deleted", len(result.EnvironmentsResult.Deleted)),
		),
		slog.Group("relationship_findings",
			slog.Int("count_created", len(result.RelationshipFindingsResult.Created)),
			slog.Int("count_updated", len(result.RelationshipFindingsResult.Updated)),
			slog.Int("count_deleted", len(result.RelationshipFindingsResult.Deleted)),
		),
		slog.Group("saved_queries",
			slog.Int("count_created", len(result.SavedQueriesResult.Created)),
			slog.Int("count_updated", len(result.SavedQueriesResult.Updated)),
			slog.Int("count_deleted", len(result.SavedQueriesResult.Deleted)),
		),
		slog.Group("pz_rules",
			slog.Int("count_created", len(result.PZRulesResult.Created)),
			slog.Int("count_updated", len(result.PZRulesResult.Updated)),
			slog.Int("count_deleted", len(result.PZRulesResult.Deleted)),
		),
	)
}

// isGraphSchemaDuplicateError reports whether err means the upload collides with a name, namespace, key or position
// that is already taken.
func isGraphSchemaDuplicateError(err error) bool {
	switch {
	case errors.Is(err, ErrDuplicateExtensionName),
		errors.Is(err, ErrDuplicateExtensionNamespace),
		errors.Is(err, ErrDuplicateSchemaNodeKindName),
		errors.Is(err, ErrDuplicateSchemaRelationshipKindName),
		errors.Is(err, ErrDuplicateSchemaEnvironment),
		errors.Is(err, ErrDuplicateSchemaFindingName),
		errors.Is(err, ErrDuplicatePrincipalKind),
		errors.Is(err, ErrKindInfoDuplicatePosition),
		errors.Is(err, ErrKindInfoDuplicateInfoKey):
		return true
	default:
		return false
	}
}

// upsertExtension saves the extension in one transaction, which is rolled back unless it commits.
func (s *Service) upsertExtension(ctx context.Context, graphExtensionInput GraphExtensionInput) (GraphExtensionUpsertResult, error) {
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
