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
)

// reconcileEnvironments makes the extension's environments match the upload, by environment kind name,
// along with each environment's principal kinds.
func (s *transactionService) reconcileEnvironments(ctx context.Context, extensionID int32, environmentsInput EnvironmentsInput) (reconcile.Result[Environment], error) {
	var extensionFilter = params.Filters{"schema_extension_id": {{Operator: params.Equals, Value: fmt.Sprintf("%d", extensionID), SetOperator: params.FilterAnd}}}

	if existingEnvironments, _, err := s.db.ListEnvironments(ctx, extensionFilter, nil, 0, 0); err != nil {
		return reconcile.Result[Environment]{}, fmt.Errorf("fetching environments: %w", err)
	} else {
		return reconcile.Reconcile(ctx, environmentsInput, existingEnvironments, s.environmentReconcileConfig(extensionID))
	}
}

// environmentReconcileConfig returns the reconcile config for environments.
// The create/update callbacks handle principal kind reconciliation internally.
func (s *transactionService) environmentReconcileConfig(extensionID int32) reconcile.Config[EnvironmentInput, Environment, string] {
	return reconcile.Config[EnvironmentInput, Environment, string]{
		InputKey:    func(input EnvironmentInput) string { return input.EnvironmentKindName },
		ExistingKey: func(existing Environment) string { return existing.EnvironmentKindName },
		Create: func(ctx context.Context, input EnvironmentInput) (Environment, error) {
			return s.createEnvironmentWithPrincipalKinds(ctx, extensionID, input)
		},
		Update: func(ctx context.Context, existing Environment, input EnvironmentInput) (Environment, error) {
			return s.updateEnvironmentWithPrincipalKinds(ctx, existing, input)
		},
		Delete: func(ctx context.Context, existing Environment) error {
			return s.db.DeleteEnvironment(ctx, existing.ID)
		},
	}
}

// createEnvironmentWithPrincipalKinds creates the environment row and reconciles its principal kinds.
func (s *transactionService) createEnvironmentWithPrincipalKinds(ctx context.Context, extensionID int32, input EnvironmentInput) (Environment, error) {
	if created, err := s.db.CreateEnvironment(ctx, extensionID, input.EnvironmentKindName, input.SourceKindName); err != nil {
		return Environment{}, fmt.Errorf("creating environment %q: %w", input.EnvironmentKindName, err)
	} else if _, err := reconcile.Reconcile(ctx, input.PrincipalKinds, nil, s.principalKindReconcileConfig(created.ID)); err != nil {
		return Environment{}, fmt.Errorf("reconciling principal kinds for environment %q: %w", input.EnvironmentKindName, err)
	} else {
		return created, nil
	}
}

// updateEnvironmentWithPrincipalKinds updates the environment's source kind and reconciles its principal kinds.
func (s *transactionService) updateEnvironmentWithPrincipalKinds(ctx context.Context, existing Environment, input EnvironmentInput) (Environment, error) {
	var (
		updated                Environment
		existingPrincipalKinds []EnvironmentPrincipalKind
		err                    error
	)

	if updated, err = s.db.UpdateEnvironment(ctx, existing.ID, input.SourceKindName); err != nil {
		return Environment{}, fmt.Errorf("updating environment %q: %w", input.EnvironmentKindName, err)
	}

	// Always reconcile principal kinds against the (possibly updated) environment.
	if existingPrincipalKinds, err = s.db.GetPrincipalKindsByEnvironmentID(ctx, updated.ID); err != nil {
		return Environment{}, fmt.Errorf("fetching principal kinds for environment %q: %w", input.EnvironmentKindName, err)
	} else if _, err = reconcile.Reconcile(ctx, input.PrincipalKinds, existingPrincipalKinds, s.principalKindReconcileConfig(updated.ID)); err != nil {
		return Environment{}, fmt.Errorf("reconciling principal kinds for environment %q: %w", input.EnvironmentKindName, err)
	}

	return updated, nil
}

// principalKindReconcileConfig returns the reconcile config for principal kinds, matched by kind name.
func (s *transactionService) principalKindReconcileConfig(environmentID int32) reconcile.Config[string, EnvironmentPrincipalKind, string] {
	return reconcile.Config[string, EnvironmentPrincipalKind, string]{
		InputKey:    func(principalKindName string) string { return principalKindName },
		ExistingKey: func(existing EnvironmentPrincipalKind) string { return existing.PrincipalKindName },
		Create: func(ctx context.Context, principalKindName string) (EnvironmentPrincipalKind, error) {
			return s.db.CreatePrincipalKind(ctx, environmentID, principalKindName)
		},
		// no-op
		Update: func(_ context.Context, existing EnvironmentPrincipalKind, _ string) (EnvironmentPrincipalKind, error) {
			return existing, nil
		},
		Delete: func(ctx context.Context, existing EnvironmentPrincipalKind) error {
			return s.db.DeletePrincipalKind(ctx, existing.EnvironmentID, existing.PrincipalKindID)
		},
	}
}
