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

//go:build integration

package appdb_test

import (
	"context"
	"testing"

	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_E2ERemediations_Integration(t *testing.T) {
	var (
		ctx         = context.Background()
		store, pool = setupStore(t)
		data        = seedNodeKind(t, ctx, pool)
	)

	var environmentID int32
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO kind (name) VALUES ('RemediationsE2EEnvironment') RETURNING id
	`).Scan(&environmentID))
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM kind WHERE id = $1`, environmentID)
		require.NoError(t, err)
	})

	findingA, err := store.CreateFinding(
		ctx,
		services.FindingTypeRelationship,
		data.extensionID,
		data.kindID,
		environmentID,
		"RemediationsE2E-A",
		"Remediation Finding A",
		"",
	)
	require.NoError(t, err)
	findingB, err := store.CreateFinding(
		ctx,
		services.FindingTypeRelationship,
		data.extensionID,
		data.kindID,
		environmentID,
		"RemediationsE2E-B",
		"Remediation Finding B",
		"",
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM schema_findings WHERE id IN ($1, $2)`, findingA.ID, findingB.ID)
		require.NoError(t, err)
	})

	t.Run("CreateRemediation/success", func(t *testing.T) {
		remediation, err := store.CreateRemediation(ctx, findingA.ID, "short description", "long description", "short remediation", "long remediation")
		require.NoError(t, err)
		assert.Equal(t, findingA.ID, remediation.FindingID)
		assert.Equal(t, "short description", remediation.ShortDescription)
		assert.Equal(t, "long description", remediation.LongDescription)
		assert.Equal(t, "short remediation", remediation.ShortRemediation)
		assert.Equal(t, "long remediation", remediation.LongRemediation)
	})

	t.Run("CreateRemediation/duplicate_content", func(t *testing.T) {
		_, err := store.CreateRemediation(ctx, findingA.ID, "duplicate", "duplicate", "duplicate", "duplicate")
		require.Error(t, err)
	})

	t.Run("CreateRemediation/finding_not_found", func(t *testing.T) {
		_, err := store.CreateRemediation(ctx, 2147483647, "short", "long", "short fix", "long fix")
		require.Error(t, err)
	})

	t.Run("GetRemediationByFindingId/success", func(t *testing.T) {
		remediation, err := store.GetRemediationByFindingId(ctx, findingA.ID)
		require.NoError(t, err)
		assert.Equal(t, findingA.ID, remediation.FindingID)
		assert.Equal(t, "short description", remediation.ShortDescription)
		assert.Equal(t, "long description", remediation.LongDescription)
		assert.Equal(t, "short remediation", remediation.ShortRemediation)
		assert.Equal(t, "long remediation", remediation.LongRemediation)
	})

	t.Run("GetRemediationByFindingId/not_found", func(t *testing.T) {
		_, err := store.GetRemediationByFindingId(ctx, findingB.ID)
		require.ErrorIs(t, err, services.ErrRemediationNotFound)
	})

	t.Run("GetRemediationByFindingName/success", func(t *testing.T) {
		remediation, err := store.GetRemediationByFindingName(ctx, findingA.Name)
		require.NoError(t, err)
		assert.Equal(t, findingA.ID, remediation.FindingID)
		assert.Equal(t, findingA.DisplayName, remediation.DisplayName)
		assert.Equal(t, "short description", remediation.ShortDescription)
		assert.Equal(t, "long remediation", remediation.LongRemediation)
	})

	t.Run("GetRemediationByFindingName/not_found", func(t *testing.T) {
		_, err := store.GetRemediationByFindingName(ctx, findingB.Name)
		require.ErrorIs(t, err, services.ErrRemediationNotFound)
	})

	t.Run("UpdateRemediation/updates_existing", func(t *testing.T) {
		remediation, err := store.UpdateRemediation(ctx, findingA.ID, "updated short description", "updated long description", "updated short remediation", "updated long remediation")
		require.NoError(t, err)
		assert.Equal(t, findingA.ID, remediation.FindingID)
		assert.Equal(t, "updated short description", remediation.ShortDescription)
		assert.Equal(t, "updated long description", remediation.LongDescription)
		assert.Equal(t, "updated short remediation", remediation.ShortRemediation)
		assert.Equal(t, "updated long remediation", remediation.LongRemediation)
	})

	t.Run("UpdateRemediation/upserts_missing_content", func(t *testing.T) {
		remediation, err := store.UpdateRemediation(ctx, findingB.ID, "B short description", "B long description", "B short remediation", "B long remediation")
		require.NoError(t, err)
		assert.Equal(t, findingB.ID, remediation.FindingID)
		assert.Equal(t, "B short description", remediation.ShortDescription)
		assert.Equal(t, "B long description", remediation.LongDescription)
		assert.Equal(t, "B short remediation", remediation.ShortRemediation)
		assert.Equal(t, "B long remediation", remediation.LongRemediation)
	})

	t.Run("UpdateRemediation/finding_not_found", func(t *testing.T) {
		_, err := store.UpdateRemediation(ctx, 2147483647, "short", "long", "short fix", "long fix")
		require.Error(t, err)
	})

	t.Run("DeleteRemediation/success", func(t *testing.T) {
		require.NoError(t, store.DeleteRemediation(ctx, findingB.ID))
		_, err := store.GetRemediationByFindingId(ctx, findingB.ID)
		require.ErrorIs(t, err, services.ErrRemediationNotFound)
	})

	t.Run("DeleteRemediation/not_found", func(t *testing.T) {
		require.ErrorIs(t, store.DeleteRemediation(ctx, findingB.ID), services.ErrRemediationNotFound)
	})
}
