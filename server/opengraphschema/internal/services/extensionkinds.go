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
	"errors"
	"fmt"

	"github.com/specterops/bloodhound/packages/go/reconcile"
)

// kindReconcileResult pairs a kind reconcile with the kind infos it changed, since kind infos are
// reconciled per kind but reported together for the whole extension.
type kindReconcileResult[T any] struct {
	Kinds     reconcile.Result[T]
	KindInfos reconcile.Result[KindInfo]
}

// reconcileNodeKinds makes the extension's node kinds match the upload, by name, along with each
// kind's entity panels.
func (s *transactionService) reconcileNodeKinds(ctx context.Context, extensionID int32, nodesInput NodesInput) (kindReconcileResult[NodeKind], error) {
	var (
		result            kindReconcileResult[NodeKind]
		existingNodeKinds []NodeKind
		existingKindInfos = map[string][]KindInfo{}
		err               error
		config            = reconcile.Config[NodeInput, NodeKind, string]{
			InputKey:    func(input NodeInput) string { return input.Name },
			ExistingKey: func(existing NodeKind) string { return existing.Name },
			Create: func(ctx context.Context, input NodeInput) (NodeKind, error) {
				if created, err := s.db.CreateGraphSchemaNodeKind(ctx, extensionID, input); err != nil {
					return NodeKind{}, fmt.Errorf("creating node kind %q: %w", input.Name, err)
				} else if kindInfos, err := reconcile.Reconcile(ctx, input.Info, nil, s.kindInfoReconcileConfig(created.KindID, &created.ID, nil)); err != nil {
					return NodeKind{}, fmt.Errorf("creating kind infos for node kind %q: %w", input.Name, err)
				} else {
					result.KindInfos = reconcile.Merge(result.KindInfos, kindInfos)
					return created, nil
				}
			},
			Update: func(ctx context.Context, existing NodeKind, input NodeInput) (NodeKind, error) {
				existing.DisplayName = input.DisplayName
				existing.Description = input.Description
				existing.IsDisplayKind = input.IsDisplayKind
				existing.Icon = input.Icon
				existing.Color = input.IconColor

				if updated, err := s.db.UpdateGraphSchemaNodeKind(ctx, existing); err != nil {
					return NodeKind{}, fmt.Errorf("updating node kind %q: %w", input.Name, err)
				} else if kindInfos, err := reconcile.Reconcile(ctx, input.Info, existingKindInfos[existing.Name], s.kindInfoReconcileConfig(updated.KindID, &updated.ID, nil)); err != nil {
					return NodeKind{}, fmt.Errorf("updating kind infos for node kind %q: %w", input.Name, err)
				} else {
					result.KindInfos = reconcile.Merge(result.KindInfos, kindInfos)
					return updated, nil
				}
			},
			Delete: func(ctx context.Context, existing NodeKind) error {
				if !existing.IsDisplayKind {
					// Before deleting the schema_node_kind, create a stub in custom_node_kinds for non-display node kinds. Non-display kinds are
					// not tracked in custom_node_kinds while the schema is active. It is possible that a schemaless node kind of the same name
					// existed before this extension upserted it to a non-display node kind, which removes it from the custom node table.
					// Because of this edge case, inserting a stub here for the non-display node kind ensures that node kind will
					// remain tracked even after the schema_node_kind is gone, in the event any nodes of those kinds remain in the graph.
					// Ignore ErrDuplicateCustomNodeKindName. This indicates the kind is already tracked, nothing to do.
					if _, err := s.db.CreateCustomNodeKinds(ctx, []CustomNodeKind{{KindName: existing.Name, Config: CustomNodeKindStubConfig}}); err != nil && !errors.Is(err, ErrDuplicateCustomNodeKindName) {
						return fmt.Errorf("stubbing node kind %q: %w", existing.Name, err)
					}
				}

				// Deleting from schema_node_kinds automatically nulls the schema_node_kind_id FK
				// in custom_node_kinds via ON DELETE SET NULL.
				if err := s.db.DeleteGraphSchemaNodeKind(ctx, existing.ID); err != nil {
					return fmt.Errorf("deleting node kind %q: %w", existing.Name, err)
				}

				result.KindInfos = reconcile.Merge(result.KindInfos, reconcile.Result[KindInfo]{Deleted: existingKindInfos[existing.Name]})
				return nil
			},
		}
	)

	if existingNodeKinds, err = s.db.GetGraphSchemaNodeKindsByExtensionId(ctx, extensionID); err != nil {
		return kindReconcileResult[NodeKind]{}, fmt.Errorf("fetching node kinds: %w", err)
	}

	for _, existingNodeKind := range existingNodeKinds {
		if existingKindInfos[existingNodeKind.Name], err = s.db.GetKindInfos(ctx, existingNodeKind.Name); err != nil {
			return kindReconcileResult[NodeKind]{}, fmt.Errorf("fetching kind infos for node kind %q: %w", existingNodeKind.Name, err)
		}
	}

	if result.Kinds, err = reconcile.Reconcile(ctx, nodesInput, existingNodeKinds, config); err != nil {
		return kindReconcileResult[NodeKind]{}, err
	}

	return result, nil
}

// reconcileRelationshipKinds makes the extension's relationship kinds match the upload, by name, along
// with each kind's entity panels.
func (s *transactionService) reconcileRelationshipKinds(ctx context.Context, extensionID int32, relationshipKindsInput []RelationshipKindInput) (kindReconcileResult[RelationshipKind], error) {
	var (
		result                    kindReconcileResult[RelationshipKind]
		existingRelationshipKinds []RelationshipKind
		existingKindInfos         = map[string][]KindInfo{}
		err                       error
		config                    = reconcile.Config[RelationshipKindInput, RelationshipKind, string]{
			InputKey:    func(input RelationshipKindInput) string { return input.Name },
			ExistingKey: func(existing RelationshipKind) string { return existing.Name },
			Create: func(ctx context.Context, input RelationshipKindInput) (RelationshipKind, error) {
				if created, err := s.db.CreateGraphSchemaRelationshipKind(ctx, extensionID, input); err != nil {
					return RelationshipKind{}, fmt.Errorf("creating relationship kind %q: %w", input.Name, err)
				} else if kindInfos, err := reconcile.Reconcile(ctx, input.Info, nil, s.kindInfoReconcileConfig(created.KindID, nil, &created.ID)); err != nil {
					return RelationshipKind{}, fmt.Errorf("creating kind infos for relationship kind %q: %w", input.Name, err)
				} else {
					result.KindInfos = reconcile.Merge(result.KindInfos, kindInfos)
					return created, nil
				}
			},
			Update: func(ctx context.Context, existing RelationshipKind, input RelationshipKindInput) (RelationshipKind, error) {
				existing.Description = input.Description
				existing.IsTraversable = input.IsTraversable

				if updated, err := s.db.UpdateGraphSchemaRelationshipKind(ctx, existing); err != nil {
					return RelationshipKind{}, fmt.Errorf("updating relationship kind %q: %w", input.Name, err)
				} else if kindInfos, err := reconcile.Reconcile(ctx, input.Info, existingKindInfos[existing.Name], s.kindInfoReconcileConfig(updated.KindID, nil, &updated.ID)); err != nil {
					return RelationshipKind{}, fmt.Errorf("updating kind infos for relationship kind %q: %w", input.Name, err)
				} else {
					result.KindInfos = reconcile.Merge(result.KindInfos, kindInfos)
					return updated, nil
				}
			},
			Delete: func(ctx context.Context, existing RelationshipKind) error {
				if err := s.db.DeleteGraphSchemaRelationshipKind(ctx, existing.ID); err != nil {
					return fmt.Errorf("deleting relationship kind %q: %w", existing.Name, err)
				}

				result.KindInfos = reconcile.Merge(result.KindInfos, reconcile.Result[KindInfo]{Deleted: existingKindInfos[existing.Name]})
				return nil
			},
		}
	)

	if existingRelationshipKinds, err = s.db.GetGraphSchemaRelationshipKindsByExtensionId(ctx, extensionID); err != nil {
		return kindReconcileResult[RelationshipKind]{}, fmt.Errorf("fetching relationship kinds: %w", err)
	}

	for _, existingRelationshipKind := range existingRelationshipKinds {
		if existingKindInfos[existingRelationshipKind.Name], err = s.db.GetKindInfos(ctx, existingRelationshipKind.Name); err != nil {
			return kindReconcileResult[RelationshipKind]{}, fmt.Errorf("fetching kind infos for relationship kind %q: %w", existingRelationshipKind.Name, err)
		}
	}

	if result.Kinds, err = reconcile.Reconcile(ctx, relationshipKindsInput, existingRelationshipKinds, config); err != nil {
		return kindReconcileResult[RelationshipKind]{}, err
	}

	return result, nil
}

// kindInfoReconcileConfig matches a kind's entity panels by info key. Node and relationship kinds share
// it; exactly one of nodeKindID and relationshipKindID is set.
func (s *transactionService) kindInfoReconcileConfig(kindID int32, nodeKindID, relationshipKindID *int32) reconcile.Config[KindInfoInput, KindInfo, string] {
	return reconcile.Config[KindInfoInput, KindInfo, string]{
		InputKey:    func(input KindInfoInput) string { return input.InfoKey },
		ExistingKey: func(existing KindInfo) string { return existing.InfoKey },
		Create: func(ctx context.Context, input KindInfoInput) (KindInfo, error) {
			return s.db.CreateKindInfo(ctx, kindID, nodeKindID, relationshipKindID, input)
		},
		Update: func(ctx context.Context, existing KindInfo, input KindInfoInput) (KindInfo, error) {
			existing.Title = input.Title
			existing.Position = input.Position
			existing.Content = input.Content
			return s.db.UpdateKindInfo(ctx, existing)
		},
		Delete: func(ctx context.Context, existing KindInfo) error {
			return s.db.DeleteKindInfo(ctx, existing.ID)
		},
	}
}

// upsertCustomIcons keeps custom_node_kinds in step with the extension's created and updated node kinds:
// display kinds get an icon, and kinds that are no longer display kinds lose theirs.
func (s *transactionService) upsertCustomIcons(ctx context.Context, nodeKinds []NodeKind) error {
	var (
		customNodeKindsToCreate     []CustomNodeKind
		customNodeKindsToUpdate     []CustomNodeKind
		customNodeKindNamesToDelete []string
		existingIconsMap            map[string]CustomNodeKind
		err                         error
	)

	if existingIconsMap, err = s.getExistingIconsMap(ctx); err != nil {
		return err
	}

	for _, nodeKind := range nodeKinds {
		if nodeKind.IsDisplayKind {
			if existingIcon, ok := existingIconsMap[nodeKind.Name]; ok {
				customNodeKindsToUpdate = append(customNodeKindsToUpdate, parseIconDefinitionFromNodeKind(nodeKind, &existingIcon))
			} else {
				customNodeKindsToCreate = append(customNodeKindsToCreate, parseIconDefinitionFromNodeKind(nodeKind, nil))
			}
		} else if _, ok := existingIconsMap[nodeKind.Name]; ok {
			// The kind is no longer a display kind, so drop it from custom_node_kinds to keep
			// custom_node_kinds the source of truth for display node kinds
			customNodeKindNamesToDelete = append(customNodeKindNamesToDelete, nodeKind.Name)
		}
	}

	if len(customNodeKindsToCreate) > 0 {
		if _, err = s.db.CreateCustomNodeKinds(ctx, customNodeKindsToCreate); err != nil {
			return fmt.Errorf("creating custom icons: %w", err)
		}
	}

	for _, customNodeKind := range customNodeKindsToUpdate {
		if _, err = s.db.UpdateCustomNodeKind(ctx, customNodeKind); err != nil {
			return fmt.Errorf("updating custom icon for node kind %q: %w", customNodeKind.KindName, err)
		}
	}

	for _, kindName := range customNodeKindNamesToDelete {
		if err = s.db.DeleteCustomNodeKind(ctx, kindName); err != nil {
			return fmt.Errorf("deleting custom icon for node kind %q: %w", kindName, err)
		}
	}

	return nil
}

// getExistingIconsMap indexes the saved custom node kinds by kind name for quick lookups.
func (s *transactionService) getExistingIconsMap(ctx context.Context) (map[string]CustomNodeKind, error) {
	var (
		existingIconsMap = map[string]CustomNodeKind{}
		existingIcons    []CustomNodeKind
		err              error
	)

	if existingIcons, err = s.db.GetCustomNodeKinds(ctx); err != nil {
		return nil, fmt.Errorf("fetching custom node kinds: %w", err)
	}

	for _, existingIcon := range existingIcons {
		existingIconsMap[existingIcon.KindName] = existingIcon
	}

	return existingIconsMap, nil
}

// parseIconDefinitionFromNodeKind builds a node kind's custom_node_kinds entry. When the kind already has
// an icon, the saved name and color fill in whatever the node kind leaves blank.
func parseIconDefinitionFromNodeKind(nodeKind NodeKind, existingIcon *CustomNodeKind) CustomNodeKind {
	var customNodeKind = CustomNodeKind{
		KindName:         nodeKind.Name,
		SchemaNodeKindId: &nodeKind.ID,
		Config: CustomNodeKindConfig{
			Icon: DisplayNodeIcon{Type: DisplayNodeTypeFontAwesome},
		},
	}

	// fallback to existing icon if provided
	if existingIcon != nil {
		customNodeKind.Config.Icon = existingIcon.Config.Icon
	}

	if nodeKind.Icon != "" {
		customNodeKind.Config.Icon.Name = nodeKind.Icon
	}

	if nodeKind.Color != "" {
		customNodeKind.Config.Icon.Color = nodeKind.Color
	}

	return customNodeKind
}
