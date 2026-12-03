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

package appdb_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v6"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/specterops/dawgs/graph"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	expectedGetSchemaFindingsSQL   = `SELECT sf.id, sf.type, sf.schema_extension_id, sf.kind_id, sf.environment_id, sf.name, sf.display_name, sf.pz_display_name, sf.created_at, se.id AS extension_id, se.name AS extension_name, se.display_name AS extension_display_name, se.version AS extension_version, se.is_builtin AS extension_is_builtin, se.namespace AS extension_namespace, se.created_at AS extension_created_at, se.updated_at AS extension_updated_at, k.name AS kind_name, ARRAY(SELECT sfs.subtype FROM schema_findings_subtypes AS sfs WHERE sfs.schema_finding_id = sf.id) AS subtypes FROM schema_findings AS sf JOIN schema_extensions AS se ON sf.schema_extension_id = se.id JOIN kind AS k ON sf.kind_id = k.id`
	expectedCountSchemaFindingsSQL = `SELECT COUNT(*) FROM schema_findings AS sf JOIN schema_extensions AS se ON sf.schema_extension_id = se.id JOIN kind AS k ON sf.kind_id = k.id`
	expectedDeleteFindingSQL       = `DELETE FROM schema_findings WHERE id = $1`
	expectedUpdateFindingSQL       = `UPDATE schema_findings SET type = $1, display_name = $2, pz_display_name = $3, kind_id = $4, environment_id = $5 WHERE id = $6 RETURNING id, type, schema_extension_id, kind_id, environment_id, name, display_name, pz_display_name, created_at`
)

func schemaFindingColumns() []string {
	return []string{
		"id", "type", "schema_extension_id", "kind_id", "environment_id", "name", "display_name",
		"pz_display_name", "created_at", "extension_id", "extension_name", "extension_display_name",
		"extension_version", "extension_is_builtin", "extension_namespace", "extension_created_at",
		"extension_updated_at", "kind_name", "subtypes",
	}
}

func TestStore_GetSchemaFindings(t *testing.T) {
	t.Parallel()

	var (
		ctx              = context.Background()
		createdAt        = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		extensionCreated = time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
		extensionUpdated = time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)
		finding          = services.Finding{
			ID:                17,
			Type:              services.FindingTypeRelationship,
			SchemaExtensionId: 7,
			KindId:            9,
			EnvironmentId:     11,
			Name:              "T0WriteOwner",
			DisplayName:       "Write Owner",
			PZDisplayName:     null.StringFrom("Write Owner in PZ"),
			CreatedAt:         createdAt,
			Kind:              graph.StringKind("User"),
			Subtypes:          []string{"subtype-a"},
			Extension: services.Extension{
				ID:          7,
				Name:        "test-extension",
				DisplayName: "Test Extension",
				Version:     "1.0.0",
				IsBuiltin:   true,
				Namespace:   "TST",
				CreatedAt:   extensionCreated,
				UpdatedAt:   extensionUpdated,
			},
		}
	)

	t.Run("success - returns finding with related fields", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetSchemaFindingsSQL + " ORDER BY sf.name ASC").
			WillReturnRows(pool.NewRows(schemaFindingColumns()).AddRow(
				finding.ID,
				finding.Type,
				finding.SchemaExtensionId,
				finding.KindId,
				finding.EnvironmentId,
				finding.Name,
				finding.DisplayName,
				finding.PZDisplayName,
				finding.CreatedAt,
				finding.Extension.ID,
				finding.Extension.Name,
				finding.Extension.DisplayName,
				finding.Extension.Version,
				finding.Extension.IsBuiltin,
				finding.Extension.Namespace,
				finding.Extension.CreatedAt,
				finding.Extension.UpdatedAt,
				finding.Kind.String(),
				finding.Subtypes,
			)).RowsWillBeClosed()

		findings, count, err := store.GetFindings(ctx, nil, nil, 0, 0)
		require.NoError(t, err)
		assert.Equal(t, []services.Finding{finding}, findings)
		assert.Equal(t, 1, count)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("success - filters, sorts, and counts before pagination", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetSchemaFindingsSQL+" WHERE (sf.name ILIKE $1) ORDER BY se.name DESC LIMIT $2 OFFSET $3").
			WithArgs("%Write%", 1, 2).
			WillReturnRows(pool.NewRows(schemaFindingColumns())).RowsWillBeClosed()
		pool.ExpectQuery(expectedCountSchemaFindingsSQL + " WHERE (sf.name ILIKE $1)").
			WithArgs("%Write%").
			WillReturnRows(pool.NewRows([]string{"count"}).AddRow(4)).RowsWillBeClosed()

		findings, count, err := store.GetFindings(
			ctx,
			params.Filters{"name": {{Operator: params.ApproximatelyEquals, Value: "Write"}}},
			params.SortItems{{Field: "extension_name", Direction: params.Descending}},
			2,
			1,
		)
		require.NoError(t, err)
		assert.Empty(t, findings)
		assert.Equal(t, 4, count)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}

func TestStore_GetFindingById(t *testing.T) {
	t.Parallel()

	store, pool := newTestStore(t)
	pool.ExpectQuery(expectedGetSchemaFindingsSQL + " WHERE (sf.id = $1) ORDER BY sf.name ASC").
		WithArgs("17").
		WillReturnRows(pool.NewRows(schemaFindingColumns())).RowsWillBeClosed()

	finding, err := store.GetFindingById(context.Background(), 17)
	require.ErrorIs(t, err, services.ErrFindingNotFound)
	assert.Equal(t, services.Finding{}, finding)
	require.NoError(t, pool.ExpectationsWereMet())
}

func TestStore_GetFindingByName(t *testing.T) {
	t.Parallel()

	store, pool := newTestStore(t)
	pool.ExpectQuery(expectedGetSchemaFindingsSQL + " WHERE (sf.name = $1) ORDER BY sf.name ASC").
		WithArgs("missing").
		WillReturnRows(pool.NewRows(schemaFindingColumns())).RowsWillBeClosed()

	finding, err := store.GetFindingByName(context.Background(), "missing")
	require.ErrorIs(t, err, services.ErrFindingNotFound)
	assert.Equal(t, services.Finding{}, finding)
	require.NoError(t, pool.ExpectationsWereMet())
}

func TestStore_GetFindingsByExtensionId(t *testing.T) {
	t.Parallel()

	store, pool := newTestStore(t)
	pool.ExpectQuery(expectedGetSchemaFindingsSQL + " WHERE (sf.schema_extension_id = $1) ORDER BY sf.name ASC").
		WithArgs("7").
		WillReturnRows(pool.NewRows(schemaFindingColumns())).RowsWillBeClosed()

	findings, err := store.GetFindingsByExtensionId(context.Background(), 7)
	require.NoError(t, err)
	assert.Empty(t, findings)
	require.NoError(t, pool.ExpectationsWereMet())
}

func TestStore_DeleteFinding(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectExec(expectedDeleteFindingSQL).
			WithArgs(int32(17)).
			WillReturnResult(pgxmock.NewResult("DELETE", 1))

		require.NoError(t, store.DeleteFinding(context.Background(), 17))
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("finding not found", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectExec(expectedDeleteFindingSQL).
			WithArgs(int32(17)).
			WillReturnResult(pgxmock.NewResult("DELETE", 0))

		require.ErrorIs(t, store.DeleteFinding(context.Background(), 17), services.ErrFindingNotFound)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("database error", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		databaseError := errors.New("db error")
		pool.ExpectExec(expectedDeleteFindingSQL).
			WithArgs(int32(17)).
			WillReturnError(databaseError)

		require.ErrorIs(t, store.DeleteFinding(context.Background(), 17), databaseError)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}

func TestStore_UpdateFinding(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		findingID   = int32(17)
		createdAt   = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		displayName = "Updated Display Name"
		pzName      = "Updated PZ Display Name"
		input       = services.FindingInput{
			Type:          services.FindingTypeList,
			EnvironmentId: 11,
			KindId:        9,
			DisplayName:   displayName,
			PZDisplayName: null.StringFrom(pzName),
		}
	)

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedUpdateFindingSQL).
			WithArgs(input.Type, input.DisplayName, input.PZDisplayName.Ptr(), input.KindId, input.EnvironmentId, findingID).
			WillReturnRows(pool.NewRows([]string{
				"id", "type", "schema_extension_id", "kind_id", "environment_id",
				"name", "display_name", "pz_display_name", "created_at",
			}).AddRow(
				findingID,
				input.Type,
				int32(7),
				input.KindId,
				input.EnvironmentId,
				"T0WriteOwner",
				input.DisplayName,
				pzName,
				createdAt,
			)).RowsWillBeClosed()

		updatedFinding, err := store.UpdateFinding(ctx, findingID, input)
		require.NoError(t, err)
		assert.Equal(t, findingID, updatedFinding.ID)
		assert.Equal(t, input.Type, updatedFinding.Type)
		assert.Equal(t, int32(7), updatedFinding.SchemaExtensionId)
		assert.Equal(t, input.KindId, updatedFinding.KindId)
		assert.Equal(t, input.EnvironmentId, updatedFinding.EnvironmentId)
		assert.Equal(t, "T0WriteOwner", updatedFinding.Name)
		assert.Equal(t, input.DisplayName, updatedFinding.DisplayName)
		assert.Equal(t, pzName, updatedFinding.PZDisplayName.ValueOrZero())
		assert.Equal(t, createdAt, updatedFinding.CreatedAt)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("finding not found", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedUpdateFindingSQL).
			WithArgs(input.Type, input.DisplayName, input.PZDisplayName.Ptr(), input.KindId, input.EnvironmentId, findingID).
			WillReturnRows(pool.NewRows([]string{
				"id", "type", "schema_extension_id", "kind_id", "environment_id",
				"name", "display_name", "pz_display_name", "created_at",
			})).RowsWillBeClosed()

		updatedFinding, err := store.UpdateFinding(ctx, findingID, input)
		require.ErrorIs(t, err, services.ErrFindingNotFound)
		assert.Equal(t, services.Finding{}, updatedFinding)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}
