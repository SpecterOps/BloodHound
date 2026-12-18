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

package opengraphschema

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	"github.com/specterops/dawgs/graph"
)

// UpsertOpenGraphExtension - validates the incoming graph schema, passes it to the DB layer for upserting and if successful
// updates the in memory kinds map.
func (s *OpenGraphSchemaService) UpsertOpenGraphExtension(ctx context.Context, openGraphExtension model.GraphExtensionInput) (bool, error) {
	var (
		err    error
		result model.GraphExtensionUpsertResult
	)

	if openGraphExtension.PZRulesInput != nil {
		if tierManagementEnabled, featureFlagErr := s.featureFlag.IsEnabled(ctx, appcfg.FeatureTierManagement); featureFlagErr != nil {
			return false, fmt.Errorf("%w: %w", model.ErrFeatureFlag, featureFlagErr)
		} else if !tierManagementEnabled {
			slog.WarnContext(ctx, "Skipping extension privilege zone rules because tier management is disabled",
				slog.String("extension_name", openGraphExtension.ExtensionInput.Name),
			)
			openGraphExtension.PZRulesInput = nil
		}
	}

	if err = openGraphExtension.Validate(); err != nil {
		return false, fmt.Errorf("%w: %w", model.ErrGraphExtensionValidation, err)
	}

	// Separated due to markdown needing a stateful and long lived validation object.
	for _, nodeKind := range openGraphExtension.NodeKindsInput {
		if err = s.validateKindInfoMarkdown(nodeKind.Info); err != nil {
			return false, fmt.Errorf("%w: %w", model.ErrGraphExtensionValidation, err)
		}
	}
	for _, relationshipKind := range openGraphExtension.RelationshipKindsInput {
		if err = s.validateKindInfoMarkdown(relationshipKind.Info); err != nil {
			return false, fmt.Errorf("%w: %w", model.ErrGraphExtensionValidation, err)
		}
	}
	for _, finding := range openGraphExtension.RelationshipFindingsInput {
		if err = s.validateRemediationMarkdown(finding.RemediationInput); err != nil {
			return false, fmt.Errorf("%w: %w", model.ErrGraphExtensionValidation, err)
		}
	}

	slog.InfoContext(ctx,
		"Validated OpenGraph extension",
		slog.String("extension_name", openGraphExtension.ExtensionInput.Name),
		slog.String("extension_version", openGraphExtension.ExtensionInput.Version),
	)

	if result, err = s.openGraphSchemaRepository.UpsertOpenGraphExtension(ctx, openGraphExtension); err != nil {
		// An equal-precedence upload may be a retry after the write committed but its kind refresh failed.
		// Reload only persisted kinds; the rejected payload must never be reconciled.
		if errors.Is(err, model.ErrGraphExtensionSamePrecedence) {
			if refreshErr := s.graphDBKindRepository.RefreshKinds(ctx); refreshErr != nil {
				slog.WarnContext(ctx, "Kind refresh failed on same-precedence extension upload", slog.Any("error", refreshErr))
			}
			return false, err
		}
		// Translate database-level errors to validation errors for consistent API responses
		if model.ErrIsGraphSchemaDuplicateError(err) {
			return false, fmt.Errorf("%w: %w", model.ErrGraphExtensionValidation, err)
		}
		// Translate kind info database errors to validation errors
		if errors.Is(err, model.ErrKindInfoKindNotFound) ||
			errors.Is(err, model.ErrKindInfoDuplicatePosition) ||
			errors.Is(err, model.ErrKindInfoDuplicateInfoKey) {
			return false, fmt.Errorf("%w: %w", model.ErrGraphExtensionValidation, err)
		}
		return false, fmt.Errorf("graph schema upsert error: %w", err)
	} else if err = s.refreshKindsAfterCommit(ctx); err != nil {
		return result.ExtensionExisted, fmt.Errorf("extension upsert committed: %w", err)
	}

	logExtensionUpsertCompletion(ctx, result)
	return result.ExtensionExisted, nil
}

func (s *OpenGraphSchemaService) refreshKinds(ctx context.Context) error {
	if err := s.graphDBKindRepository.RefreshKinds(ctx); err != nil {
		return fmt.Errorf("%w: %w", model.ErrGraphDBRefreshKinds, err)
	}
	return nil
}

func (s *OpenGraphSchemaService) refreshKindsAfterCommit(ctx context.Context) error {
	if err := s.refreshKinds(ctx); err != nil {
		slog.WarnContext(ctx, "Kind refresh failed after extension commit; retrying refresh only", slog.Any("error", err))
		// The write is durable even if the request was canceled. Give recovery its own bounded lifetime.
		recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return s.refreshKinds(recoveryCtx)
	}
	return nil
}

// logExtensionUpsertCompletion records the persisted reconciliation counts for a successful extension upsert.
func logExtensionUpsertCompletion(ctx context.Context, result model.GraphExtensionUpsertResult) {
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

// validateKindInfoMarkdown runs markdown safety validation over each kind-info entry's content.
func (s *OpenGraphSchemaService) validateKindInfoMarkdown(info model.KindInfoInputs) error {
	for _, infoEntry := range info {
		if content, err := infoEntry.MarkdownContent(); err != nil {
			return err
		} else if err := s.markdownValidator.validate(content); err != nil {
			return err
		}
	}
	return nil
}

// validateRemediationMarkdown runs markdown safety validation over a finding's remediation fields.
func (s *OpenGraphSchemaService) validateRemediationMarkdown(remediation model.RemediationInput) error {
	for _, field := range []string{remediation.ShortDescription, remediation.LongDescription, remediation.ShortRemediation, remediation.LongRemediation} {
		if err := s.markdownValidator.validate(field); err != nil {
			return err
		}
	}
	return nil
}

// GetGraphSchemaExtensions retrieves extensions from the repository with filtering, sorting, and pagination
func (s *OpenGraphSchemaService) GetGraphSchemaExtensions(ctx context.Context, filters model.Filters, sort model.Sort, skip, limit int) (model.GraphSchemaExtensions, int, error) {
	return s.openGraphSchemaRepository.GetGraphSchemaExtensions(ctx, filters, sort, skip, limit)
}

func (s *OpenGraphSchemaService) DeleteExtension(ctx context.Context, extensionID int32) error {
	if err := s.openGraphSchemaRepository.DeleteGraphSchemaExtension(ctx, extensionID); err != nil {
		return fmt.Errorf("error deleting graph extension: %w", err)
	} else if err := s.graphDBKindRepository.RefreshKinds(ctx); err != nil {
		return fmt.Errorf("%w: %w", model.ErrGraphDBRefreshKinds, err)
	}

	return nil
}

// GetEnvironmentKindsAndSchemaEnvironmentData - returns all environment kinds as graph.Kinds and a map of
// their schema environments. If the findings feature flag is not enabled, it will only return builtin environment kinds.
// TODO: Remove the onlyBuiltin parameter once the appcfg.FeatureOpenGraphFindings feature flag is removed.
func (s *OpenGraphSchemaService) GetEnvironmentKindsAndSchemaEnvironmentData(ctx context.Context, onlyBuiltin bool) (graph.Kinds, model.EnvironmentKindsToEnvironment, error) {
	var filters = make(model.Filters)
	if onlyBuiltin {
		filters = model.Filters{"is_builtin": []model.Filter{{Operator: model.Equals, Value: "true", SetOperator: model.FilterAnd}}}
	}
	if environments, err := s.openGraphSchemaRepository.GetEnvironmentsFiltered(ctx, filters); err != nil {
		return nil, nil, err
	} else {
		// Build environment kind mappings
		environmentKinds := make([]graph.Kind, 0)
		envKindToEnvironment := make(model.EnvironmentKindsToEnvironment, len(environments))
		for _, env := range environments {
			environmentKinds = append(environmentKinds, graph.StringKind(env.EnvironmentKindName))
			envKindToEnvironment[env.EnvironmentKindName] = env
		}
		return environmentKinds, envKindToEnvironment, nil
	}
}

// GetSchemaFindings - returns all schema findings filtered and sorted by the given criteria.
func (s *OpenGraphSchemaService) GetSchemaFindings(ctx context.Context, filters model.Filters, sort model.Sort, skip, limit int) ([]model.SchemaFinding, int, error) {
	return s.openGraphSchemaRepository.GetSchemaFindings(ctx, filters, sort, skip, limit)
}
