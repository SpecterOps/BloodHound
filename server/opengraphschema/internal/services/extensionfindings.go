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

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/packages/go/reconcile"
)

// reconcileFindings makes the extension's findings match the upload, by name, along with each finding's
// remediation.
func (s *transactionService) reconcileFindings(ctx context.Context, extensionID int32, findingsInput []RelationshipFindingInput) (reconcile.Result[Finding], error) {
	if existingFindings, err := s.db.GetFindingsByExtensionId(ctx, extensionID); err != nil {
		return reconcile.Result[Finding]{}, fmt.Errorf("fetching findings: %w", err)
	} else {
		return reconcile.Reconcile(ctx, findingsInput, existingFindings, s.findingReconcileConfig(extensionID))
	}
}

// findingReconcileConfig returns the reconcile config for findings, keyed by name.
// The create/update callbacks handle the paired remediation create/update internally.
func (s *transactionService) findingReconcileConfig(extensionID int32) reconcile.Config[RelationshipFindingInput, Finding, string] {
	return reconcile.Config[RelationshipFindingInput, Finding, string]{
		InputKey:    func(input RelationshipFindingInput) string { return input.Name },
		ExistingKey: func(existing Finding) string { return existing.Name },
		Create: func(ctx context.Context, input RelationshipFindingInput) (Finding, error) {
			return s.createFindingWithRemediation(ctx, extensionID, input)
		},
		Update: func(ctx context.Context, existing Finding, input RelationshipFindingInput) (Finding, error) {
			return s.updateFindingWithRemediation(ctx, existing, input)
		},
		Delete: func(ctx context.Context, existing Finding) error {
			return s.db.DeleteFinding(ctx, existing.ID)
		},
	}
}

// createFindingWithRemediation creates the finding and its 1:1 remediation.
func (s *transactionService) createFindingWithRemediation(ctx context.Context, extensionID int32, input RelationshipFindingInput) (Finding, error) {
	if finding, err := s.db.CreateFinding(ctx, FindingTypeRelationship, extensionID, input.RelationshipKindName,
		input.EnvironmentKindName, input.Name, input.DisplayName, input.PZDisplayName); err != nil {
		return Finding{}, fmt.Errorf("creating finding %q: %w", input.Name, err)
	} else if _, err := s.db.CreateRemediation(ctx, finding.ID,
		input.RemediationInput.ShortDescription, input.RemediationInput.LongDescription,
		input.RemediationInput.ShortRemediation, input.RemediationInput.LongRemediation); err != nil {
		return Finding{}, fmt.Errorf("creating remediation for finding %q: %w", input.Name, err)
	} else {
		return finding, nil
	}
}

// updateFindingWithRemediation updates the finding and its 1:1 remediation.
func (s *transactionService) updateFindingWithRemediation(ctx context.Context, existing Finding, input RelationshipFindingInput) (Finding, error) {
	var findingInput = FindingInput{
		Type:                 FindingTypeRelationship,
		EnvironmentKindName:  input.EnvironmentKindName,
		RelationshipKindName: input.RelationshipKindName,
		DisplayName:          input.DisplayName,
		PZDisplayName:        null.NewString(input.PZDisplayName, input.PZDisplayName != ""),
	}

	if updated, err := s.db.UpdateFinding(ctx, existing.ID, findingInput); err != nil {
		return Finding{}, fmt.Errorf("updating finding %q: %w", input.Name, err)
	} else if _, err := s.db.UpdateRemediation(ctx, updated.ID,
		input.RemediationInput.ShortDescription, input.RemediationInput.LongDescription,
		input.RemediationInput.ShortRemediation, input.RemediationInput.LongRemediation); err != nil {
		return Finding{}, fmt.Errorf("updating remediation for finding %q: %w", input.Name, err)
	} else {
		return updated, nil
	}
}
