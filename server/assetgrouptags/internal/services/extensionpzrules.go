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
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/packages/go/reconcile"
)

// PZRulesInput is the privilege zone rules an OpenGraph extension declares.
type PZRulesInput []PZRuleInput

// PZRuleInput is a privilege zone rule an OpenGraph extension declares. ExtensionRuleId identifies it
// across upserts of the same extension.
type PZRuleInput struct {
	ExtensionRuleId string
	Name            string
	Description     string
	Seeds           []SelectorSeed
	Enabled         bool
	AllowDisable    bool
}

// ReconcileExtensionPZRules makes an extension's selectors match pzRulesInput, matching on rule key so
// re-uploaded rules keep their selector IDs and history.
func (s *Service) ReconcileExtensionPZRules(ctx context.Context, extensionID int32, pzRulesInput PZRulesInput) (reconcile.Result[AssetGroupTagSelector], error) {
	if existingSelectors, err := s.db.GetSelectorsByExtensionId(ctx, extensionID); err != nil {
		return reconcile.Result[AssetGroupTagSelector]{}, fmt.Errorf("fetching selectors for extension %d: %w", extensionID, err)
	} else if tierZeroTag, err := s.db.GetTierZeroTag(ctx); err != nil {
		return reconcile.Result[AssetGroupTagSelector]{}, fmt.Errorf("fetching tier zero tag: %w", err)
	} else {
		return reconcile.Reconcile(ctx, pzRulesInput, existingSelectors, s.extensionPZRuleReconcileConfig(extensionID, tierZeroTag.ID))
	}
}

// extensionPZRuleReconcileConfig matches selectors by rule key and writes every change as the
// OpenGraph actor, so history shows the extension made it.
func (s *Service) extensionPZRuleReconcileConfig(extensionID int32, tierZeroTagID int) reconcile.Config[PZRuleInput, AssetGroupTagSelector, string] {
	return reconcile.Config[PZRuleInput, AssetGroupTagSelector, string]{
		InputKey:    func(input PZRuleInput) string { return input.ExtensionRuleId },
		ExistingKey: func(existing AssetGroupTagSelector) string { return existing.RuleKey.ValueOrZero() },
		Create: func(ctx context.Context, input PZRuleInput) (AssetGroupTagSelector, error) {
			if created, err := s.db.CreateSelectorWithSeedsAndHistory(ctx, OpengraphActor, extensionPZRuleSelector(extensionID, tierZeroTagID, input)); err != nil {
				if errors.Is(err, ErrDuplicateAssetGroupTagSelectorName) {
					return AssetGroupTagSelector{}, fmt.Errorf("%w: %s", ErrDuplicateAssetGroupTagSelectorName, input.Name)
				}

				return AssetGroupTagSelector{}, fmt.Errorf("creating extension privilege zone rule %q: %w", input.ExtensionRuleId, err)
			} else {
				return created, nil
			}
		},
		Update: func(ctx context.Context, existing AssetGroupTagSelector, input PZRuleInput) (AssetGroupTagSelector, error) {
			var selector = extensionPZRuleSelector(extensionID, tierZeroTagID, input)

			// Keep the current enabled state unless the rule must always be enabled.
			if input.AllowDisable {
				selector.DisabledAt, selector.DisabledBy = existing.DisabledAt, existing.DisabledBy
			} else {
				selector.DisabledAt, selector.DisabledBy = null.Time{}, null.String{}
			}

			if updated, err := s.db.UpdateOpengraphSelectorWithSeedsAndHistory(ctx, extensionID, selector); err != nil {
				if errors.Is(err, ErrDuplicateAssetGroupTagSelectorName) {
					return AssetGroupTagSelector{}, fmt.Errorf("%w: %s", ErrDuplicateAssetGroupTagSelectorName, input.Name)
				}

				return AssetGroupTagSelector{}, fmt.Errorf("updating extension privilege zone rule %q: %w", input.ExtensionRuleId, err)
			} else {
				return updated, nil
			}
		},
		Delete: func(ctx context.Context, existing AssetGroupTagSelector) error {
			if err := s.db.DeleteSelectorWithSeedsAndHistory(ctx, OpengraphActor, existing.ID); err != nil {
				return fmt.Errorf("deleting extension privilege zone rule %d: %w", existing.ID, err)
			}
			return nil
		},
	}
}

// extensionPZRuleSelector builds the tier zero default selector a rule describes.
func extensionPZRuleSelector(extensionID int32, tierZeroTagID int, input PZRuleInput) AssetGroupTagSelector {
	var selector = AssetGroupTagSelector{
		AssetGroupTagId: tierZeroTagID,
		Name:            input.Name,
		Description:     input.Description,
		AutoCertify:     SelectorAutoCertifyMethodDisabled,
		IsDefault:       true,
		AllowDisable:    input.AllowDisable,
		RuleKey:         null.StringFrom(input.ExtensionRuleId),
		ExtensionId:     null.Int32From(extensionID),
		// A non-nil slice makes an update replace stored seeds even when the rule declares none.
		Seeds: append(make([]SelectorSeed, 0, len(input.Seeds)), input.Seeds...),
	}

	if !input.Enabled {
		selector.DisabledAt = null.TimeFrom(time.Now())
		selector.DisabledBy = null.StringFrom(OpengraphActor.ActorID)
	}

	return selector
}
