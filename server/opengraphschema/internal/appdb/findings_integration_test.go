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

//go:build integration

package appdb_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_E2EFindings_Integration(t *testing.T) {
	var (
		ctx         = context.Background()
		store, pool = setupStore(t)
		data        = seedNodeKind(t, ctx, pool)
	)

	var (
		environmentID  int32
		otherExtension int32
	)
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ('FindingsE2EEnvironment') RETURNING id`).Scan(&environmentID))
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM kind WHERE id = $1`, environmentID)
		require.NoError(t, err)
	})
	// Registered early so it runs after the findings and extensions that use these kinds are gone.
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM kind WHERE name IN ('FindingsE2ECreatedEnvironment', 'FindingsE2EUpdatedEnvironment', 'FindingsE2EOtherEnvironment', 'FindingsE2EOtherSource')`)
		require.NoError(t, err)
	})

	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO schema_extensions (name, display_name, version, is_builtin, namespace)
		VALUES ('FindingsE2EOtherExtension', 'Other Findings Extension', '1.0.0', false, 'FEO')
		RETURNING id
	`).Scan(&otherExtension))
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM schema_extensions WHERE id = $1`, otherExtension)
		require.NoError(t, err)
	})

	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `
			DELETE FROM schema_findings
			WHERE schema_extension_id IN ($1, $2)
		`, data.extensionID, otherExtension)
		require.NoError(t, err)
	})

	seedFinding := func(name string, extensionID int32) int32 {
		t.Helper()

		var findingID int32
		require.NoError(t, pool.QueryRow(ctx, `
			INSERT INTO schema_findings (
				type, schema_extension_id, kind_id, environment_id, name, display_name
			)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id
		`, services.FindingTypeRelationship, extensionID, data.kindID, environmentID, name, name).Scan(&findingID))
		return findingID
	}

	findingAID := seedFinding("FindingsE2E-A", data.extensionID)
	findingBID := seedFinding("FindingsE2E-B", data.extensionID)
	otherFindingID := seedFinding("FindingsE2E-Other", otherExtension)
	_, err := pool.Exec(ctx, `
		INSERT INTO schema_findings_subtypes (schema_finding_id, subtype)
		VALUES ($1, 'subtype-a')
	`, findingAID)
	require.NoError(t, err)

	t.Run("CreateFinding/success", func(t *testing.T) {
		finding, err := store.CreateFinding(
			ctx,
			services.FindingTypeRelationship,
			data.extensionID,
			"TestNodeKind",
			"FindingsE2EEnvironment",
			"FindingsE2E-Created",
			"Created Finding",
			"",
		)
		require.NoError(t, err)
		assert.NotZero(t, finding.ID)
		assert.Equal(t, services.FindingTypeRelationship, finding.Type)
		assert.Equal(t, data.extensionID, finding.SchemaExtensionId)
		assert.Equal(t, data.kindID, finding.KindId)
		assert.Equal(t, environmentID, finding.EnvironmentId)
		assert.Equal(t, "FindingsE2E-Created", finding.Name)
		assert.Equal(t, "Created Finding", finding.DisplayName)
		assert.False(t, finding.PZDisplayName.Valid)
		assert.False(t, finding.CreatedAt.IsZero())
	})

	t.Run("CreateFinding/duplicate_name", func(t *testing.T) {
		_, err := store.CreateFinding(
			ctx,
			services.FindingTypeRelationship,
			data.extensionID,
			"TestNodeKind",
			"FindingsE2EEnvironment",
			"FindingsE2E-A",
			"Duplicate Finding",
			"",
		)
		require.ErrorIs(t, err, services.ErrDuplicateSchemaFindingName)
	})

	t.Run("CreateFinding/invalid_kind", func(t *testing.T) {
		_, err := store.CreateFinding(
			ctx,
			services.FindingTypeRelationship,
			data.extensionID,
			"FindingsE2EMissingKind",
			"FindingsE2EEnvironment",
			"FindingsE2E-InvalidKind",
			"Invalid Kind",
			"",
		)
		require.ErrorIs(t, err, services.ErrRelationshipKindNotFound)
	})

	t.Run("GetFindings/success_filtered_and_paginated", func(t *testing.T) {
		findings, count, err := store.GetFindings(
			ctx,
			params.Filters{
				"extension_id": {{
					Operator: params.Equals,
					Value:    fmt.Sprintf("%d", data.extensionID),
				}},
			},
			params.SortItems{{Field: "name", Direction: params.Ascending}},
			0,
			1,
		)
		require.NoError(t, err)
		require.Len(t, findings, 1)
		assert.Equal(t, 3, count)
		assert.Equal(t, "FindingsE2E-A", findings[0].Name)
		assert.Equal(t, "TestNodeKind", findings[0].Kind.String())
		assert.Equal(t, data.extensionID, findings[0].Extension.ID)
		assert.Equal(t, []string{"subtype-a"}, findings[0].Subtypes)
	})

	t.Run("GetFindings/success_filtered_by_extension_field", func(t *testing.T) {
		findings, count, err := store.GetFindings(
			ctx,
			params.Filters{
				"namespace": {{
					Operator: params.Equals,
					Value:    "TST",
				}},
			},
			params.SortItems{{Field: "name", Direction: params.Ascending}},
			0,
			0,
		)
		require.NoError(t, err)
		require.Len(t, findings, 3)
		assert.Equal(t, 3, count)
	})

	t.Run("GetFindings/unknown_filter", func(t *testing.T) {
		_, _, err := store.GetFindings(ctx, params.Filters{
			"unsupported": {{Operator: params.Equals, Value: "value"}},
		}, nil, 0, 0)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "filter references unknown field")
	})

	t.Run("GetFindingById/success", func(t *testing.T) {
		finding, err := store.GetFindingById(ctx, findingAID)
		require.NoError(t, err)
		assert.Equal(t, "FindingsE2E-A", finding.Name)
		assert.Equal(t, "TestNodeKind", finding.Kind.String())
		assert.Equal(t, []string{"subtype-a"}, finding.Subtypes)
	})

	t.Run("GetFindingById/not_found", func(t *testing.T) {
		_, err := store.GetFindingById(ctx, 2147483647)
		require.ErrorIs(t, err, services.ErrFindingNotFound)
	})

	t.Run("GetFindingByName/success", func(t *testing.T) {
		finding, err := store.GetFindingByName(ctx, "FindingsE2E-A")
		require.NoError(t, err)
		assert.Equal(t, findingAID, finding.ID)
	})

	t.Run("GetFindingByName/not_found", func(t *testing.T) {
		_, err := store.GetFindingByName(ctx, "FindingsE2E-Missing")
		require.ErrorIs(t, err, services.ErrFindingNotFound)
	})

	t.Run("GetFindingsByExtensionId/success", func(t *testing.T) {
		findings, err := store.GetFindingsByExtensionId(ctx, data.extensionID)
		require.NoError(t, err)
		require.Len(t, findings, 3)
		assert.Equal(t, []string{"FindingsE2E-A", "FindingsE2E-B", "FindingsE2E-Created"}, []string{
			findings[0].Name, findings[1].Name, findings[2].Name,
		})
	})

	t.Run("GetFindingsByExtensionId/no_findings", func(t *testing.T) {
		findings, err := store.GetFindingsByExtensionId(ctx, 2147483647)
		require.NoError(t, err)
		assert.Empty(t, findings)
	})

	t.Run("UpdateFinding/success", func(t *testing.T) {
		input := services.FindingInput{
			Type:                 services.FindingTypeList,
			EnvironmentKindName:  "FindingsE2EEnvironment",
			RelationshipKindName: "TestNodeKind",
			DisplayName:          "Updated Finding A",
			PZDisplayName:        null.String{},
		}
		finding, err := store.UpdateFinding(ctx, findingAID, input)
		require.NoError(t, err)
		assert.Equal(t, services.FindingTypeList, finding.Type)
		assert.Equal(t, input.DisplayName, finding.DisplayName)
		assert.False(t, finding.PZDisplayName.Valid)

		persisted, err := store.GetFindingById(ctx, findingAID)
		require.NoError(t, err)
		assert.Equal(t, input.DisplayName, persisted.DisplayName)
		assert.Equal(t, input.Type, persisted.Type)
		assert.False(t, persisted.PZDisplayName.Valid)
	})

	t.Run("UpdateFinding/not_found", func(t *testing.T) {
		_, err := store.UpdateFinding(ctx, 2147483647, services.FindingInput{
			Type:                 services.FindingTypeRelationship,
			EnvironmentKindName:  "FindingsE2EEnvironment",
			RelationshipKindName: "TestNodeKind",
			DisplayName:          "Missing",
		})
		require.ErrorIs(t, err, services.ErrFindingNotFound)
	})

	t.Run("UpdateFinding/invalid_kind", func(t *testing.T) {
		_, err := store.UpdateFinding(ctx, findingAID, services.FindingInput{
			Type:                 services.FindingTypeRelationship,
			EnvironmentKindName:  "FindingsE2EEnvironment",
			RelationshipKindName: "FindingsE2EMissingKind",
			DisplayName:          "Invalid Kind",
		})
		require.ErrorIs(t, err, services.ErrRelationshipKindNotFound)

		finding, err := store.GetFindingById(ctx, findingAID)
		require.NoError(t, err)
		assert.Equal(t, "Updated Finding A", finding.DisplayName)
	})

	t.Run("DeleteFinding/success", func(t *testing.T) {
		require.NoError(t, store.DeleteFinding(ctx, findingBID))
		_, err := store.GetFindingById(ctx, findingBID)
		require.ErrorIs(t, err, services.ErrFindingNotFound)
	})

	t.Run("DeleteFinding/not_found", func(t *testing.T) {
		require.ErrorIs(t, store.DeleteFinding(ctx, findingBID), services.ErrFindingNotFound)
	})

	t.Run("GetFindingsByExtensionId/other_extension", func(t *testing.T) {
		findings, err := store.GetFindingsByExtensionId(ctx, otherExtension)
		require.NoError(t, err)
		require.Len(t, findings, 1)
		assert.Equal(t, otherFindingID, findings[0].ID)
	})

	// The subtests below add findings, so they follow the ones that count them.
	var kindIDByName = func(t *testing.T, name string) int32 {
		t.Helper()

		var kindID int32
		require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM kind WHERE name = $1`, name).Scan(&kindID))
		return kindID
	}

	t.Run("CreateFinding/success_new_environment_kind", func(t *testing.T) {
		finding, err := store.CreateFinding(ctx, services.FindingTypeRelationship, data.extensionID, "TestNodeKind", "FindingsE2ECreatedEnvironment", "FindingsE2E-NewEnvironment", "New Environment", "")
		require.NoError(t, err)
		assert.Equal(t, kindIDByName(t, "FindingsE2ECreatedEnvironment"), finding.EnvironmentId)
	})

	t.Run("UpdateFinding/success_new_environment_kind", func(t *testing.T) {
		finding, err := store.UpdateFinding(ctx, findingAID, services.FindingInput{
			Type:                 services.FindingTypeRelationship,
			EnvironmentKindName:  "FindingsE2EUpdatedEnvironment",
			RelationshipKindName: "TestNodeKind",
			DisplayName:          "Moved Finding",
		})
		require.NoError(t, err)
		assert.Equal(t, kindIDByName(t, "FindingsE2EUpdatedEnvironment"), finding.EnvironmentId)
	})

	t.Run("CreateFinding/success_environment_kind_of_another_extension", func(t *testing.T) {
		environment, err := store.CreateEnvironment(ctx, otherExtension, "FindingsE2EOtherEnvironment", "FindingsE2EOtherSource")
		require.NoError(t, err)

		finding, err := store.CreateFinding(ctx, services.FindingTypeRelationship, data.extensionID, "TestNodeKind", "FindingsE2EOtherEnvironment", "FindingsE2E-CrossExtension", "Cross Extension", "")
		require.NoError(t, err)
		assert.Equal(t, environment.EnvironmentKindID, finding.EnvironmentId)
	})
}
