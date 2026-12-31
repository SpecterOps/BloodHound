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

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/appdb"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/require"
)

const (
	expectedCreateFindingSQL = `INSERT INTO schema_findings (type, schema_extension_id, kind_id, environment_id, name, display_name, pz_display_name, created_at) SELECT $1, $2, rk.id, (SELECT id FROM upsert_kind($3)), $4, $5, NULLIF($6, ''), NOW() FROM kind AS rk WHERE rk.name = $7 RETURNING id, type, schema_extension_id, kind_id, environment_id, name, display_name, pz_display_name, created_at`
	expectedGetFindingsSQL   = `SELECT sf.id, sf.type, sf.schema_extension_id, sf.kind_id, sf.environment_id, sf.name, sf.display_name, sf.pz_display_name, sf.created_at, se.id AS extension_id, se.name AS extension_name, se.display_name AS extension_display_name, se.version AS extension_version, se.is_builtin AS extension_is_builtin, se.namespace AS extension_namespace, se.created_at AS extension_created_at, se.updated_at AS extension_updated_at, k.name AS kind_name, ARRAY(SELECT sfs.subtype FROM schema_findings_subtypes AS sfs WHERE sfs.schema_finding_id = sf.id) AS subtypes FROM schema_findings AS sf JOIN schema_extensions AS se ON sf.schema_extension_id = se.id JOIN kind AS k ON sf.kind_id = k.id`
	expectedCountFindingsSQL = `SELECT COUNT(*) FROM schema_findings AS sf JOIN schema_extensions AS se ON sf.schema_extension_id = se.id JOIN kind AS k ON sf.kind_id = k.id`
	expectedDeleteFindingSQL = `DELETE FROM schema_findings WHERE id = $1`
	expectedUpdateFindingSQL = `UPDATE schema_findings SET type = $1, display_name = $2, pz_display_name = $3, kind_id = (SELECT id FROM kind WHERE name = $4), environment_id = (SELECT id FROM upsert_kind($5)) WHERE id = $6 RETURNING id, type, schema_extension_id, kind_id, environment_id, name, display_name, pz_display_name, created_at`
)

func findingResultColumns() []string {
	return []string{
		"id", "type", "schema_extension_id", "kind_id", "environment_id",
		"name", "display_name", "pz_display_name", "created_at",
	}
}

func findingListColumns() []string {
	return []string{
		"id", "type", "schema_extension_id", "kind_id", "environment_id", "name", "display_name",
		"pz_display_name", "created_at", "extension_id", "extension_name", "extension_display_name",
		"extension_version", "extension_is_builtin", "extension_namespace", "extension_created_at",
		"extension_updated_at", "kind_name", "subtypes",
	}
}

func TestStore_CreateFinding_DBFailures(t *testing.T) {
	t.Parallel()

	var (
		ctx                  = context.Background()
		databaseErr          = errors.New("database error")
		findingType          = services.FindingTypeRelationship
		extensionID          = int32(7)
		kindID               = int32(9)
		relationshipKindName = "TestRelationship"
		environmentID        = int32(11)
		environmentKindName  = "TestEnvironment"
		name                 = "TestFinding"
		displayName          = "Test Finding"
		pzName               = "PZ Test Finding"
	)

	t.Run("query error", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedCreateFindingSQL).
			WithArgs(findingType, extensionID, environmentKindName, name, displayName, pzName, relationshipKindName).
			WillReturnError(databaseErr)

		_, err := store.CreateFinding(ctx, findingType, extensionID, relationshipKindName, environmentKindName, name, displayName, pzName)
		require.ErrorIs(t, err, databaseErr)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error_-_duplicate_name", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedCreateFindingSQL).
			WithArgs(findingType, extensionID, environmentKindName, name, displayName, pzName, relationshipKindName).
			WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "schema_findings_name_key"})

		_, err := store.CreateFinding(ctx, findingType, extensionID, relationshipKindName, environmentKindName, name, displayName, pzName)
		require.EqualError(t, err, "duplicate schema finding name: TestFinding")
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error_-_relationship_kind_not_found", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedCreateFindingSQL).
			WithArgs(findingType, extensionID, environmentKindName, name, displayName, pzName, relationshipKindName).
			WillReturnRows(pool.NewRows(findingResultColumns())).RowsWillBeClosed()

		_, err := store.CreateFinding(ctx, findingType, extensionID, relationshipKindName, environmentKindName, name, displayName, pzName)
		require.ErrorIs(t, err, services.ErrRelationshipKindNotFound)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error collecting returned row", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedCreateFindingSQL).
			WithArgs(findingType, extensionID, environmentKindName, name, displayName, pzName, relationshipKindName).
			WillReturnRows(pool.NewRows(findingResultColumns()).AddRow(
				"invalid-id",
				findingType,
				extensionID,
				kindID,
				environmentID,
				name,
				displayName,
				pzName,
				nil,
			)).RowsWillBeClosed()

		_, err := store.CreateFinding(ctx, findingType, extensionID, relationshipKindName, environmentKindName, name, displayName, pzName)
		require.Error(t, err)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}

func TestStore_GetFindings_DBFailures(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		databaseErr = errors.New("database error")
	)

	t.Run("list query error", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetFindingsSQL + " ORDER BY sf.name ASC").WillReturnError(databaseErr)

		_, _, err := store.GetFindings(ctx, nil, nil, 0, 0)
		require.ErrorIs(t, err, databaseErr)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error collecting findings", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetFindingsSQL + " ORDER BY sf.name ASC").
			WillReturnRows(pool.NewRows(findingListColumns()).CloseError(databaseErr)).
			RowsWillBeClosed()

		_, _, err := store.GetFindings(ctx, nil, nil, 0, 0)
		require.ErrorIs(t, err, databaseErr)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("count query error", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetFindingsSQL + " ORDER BY sf.name ASC LIMIT $1").
			WithArgs(1).
			WillReturnRows(pool.NewRows(findingListColumns())).RowsWillBeClosed()
		pool.ExpectQuery(expectedCountFindingsSQL).WillReturnError(databaseErr)

		_, _, err := store.GetFindings(ctx, nil, nil, 0, 1)
		require.ErrorIs(t, err, databaseErr)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error collecting count", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetFindingsSQL + " ORDER BY sf.name ASC LIMIT $1").
			WithArgs(1).
			WillReturnRows(pool.NewRows(findingListColumns())).RowsWillBeClosed()
		pool.ExpectQuery(expectedCountFindingsSQL).
			WillReturnRows(pool.NewRows([]string{"count"}).AddRow("not-a-count")).
			RowsWillBeClosed()

		_, _, err := store.GetFindings(ctx, nil, nil, 0, 1)
		require.Error(t, err)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}

func TestStore_FindingLookup_DBFailures(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		databaseErr = errors.New("database error")
	)

	tests := []struct {
		name   string
		query  string
		args   []any
		invoke func(*appdb.Store) error
	}{
		{
			name:  "by id",
			query: expectedGetFindingsSQL + " WHERE (sf.id = $1) ORDER BY sf.name ASC",
			args:  []any{"17"},
			invoke: func(store *appdb.Store) error {
				_, err := store.GetFindingById(ctx, 17)
				return err
			},
		},
		{
			name:  "by name",
			query: expectedGetFindingsSQL + " WHERE (sf.name = $1) ORDER BY sf.name ASC",
			args:  []any{"missing"},
			invoke: func(store *appdb.Store) error {
				_, err := store.GetFindingByName(ctx, "missing")
				return err
			},
		},
		{
			name:  "by extension id",
			query: expectedGetFindingsSQL + " WHERE (sf.schema_extension_id = $1) ORDER BY sf.name ASC",
			args:  []any{"7"},
			invoke: func(store *appdb.Store) error {
				_, err := store.GetFindingsByExtensionId(ctx, 7)
				return err
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			store, pool := newTestStore(t)
			pool.ExpectQuery(test.query).
				WithArgs(test.args...).
				WillReturnError(databaseErr)

			require.ErrorIs(t, test.invoke(store), databaseErr)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_DeleteFinding_DBFailure(t *testing.T) {
	t.Parallel()

	databaseErr := errors.New("database error")
	store, pool := newTestStore(t)
	pool.ExpectExec(expectedDeleteFindingSQL).
		WithArgs(int32(17)).
		WillReturnError(databaseErr)

	require.ErrorIs(t, store.DeleteFinding(context.Background(), 17), databaseErr)
	require.NoError(t, pool.ExpectationsWereMet())
}

func TestStore_UpdateFinding_DBFailures(t *testing.T) {
	t.Parallel()

	var (
		ctx   = context.Background()
		input = services.FindingInput{
			Type:                 services.FindingTypeList,
			EnvironmentKindName:  "TestEnvironment",
			RelationshipKindName: "TestRelationship",
			DisplayName:          "Updated display name",
			PZDisplayName:        null.StringFrom("Updated PZ display name"),
		}
		findingID   = int32(17)
		databaseErr = errors.New("database error")
	)

	t.Run("query error", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedUpdateFindingSQL).
			WithArgs(input.Type, input.DisplayName, input.PZDisplayName.Ptr(), input.RelationshipKindName, input.EnvironmentKindName, findingID).
			WillReturnError(databaseErr)

		_, err := store.UpdateFinding(ctx, findingID, input)
		require.ErrorIs(t, err, databaseErr)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error_-_relationship_kind_not_found", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedUpdateFindingSQL).
			WithArgs(input.Type, input.DisplayName, input.PZDisplayName.Ptr(), input.RelationshipKindName, input.EnvironmentKindName, findingID).
			WillReturnError(&pgconn.PgError{Code: "23502"})

		_, err := store.UpdateFinding(ctx, findingID, input)
		require.ErrorIs(t, err, services.ErrRelationshipKindNotFound)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error collecting updated finding", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedUpdateFindingSQL).
			WithArgs(input.Type, input.DisplayName, input.PZDisplayName.Ptr(), input.RelationshipKindName, input.EnvironmentKindName, findingID).
			WillReturnRows(pool.NewRows(findingResultColumns()).AddRow(
				"invalid-id",
				input.Type,
				int32(7),
				int32(9),
				int32(11),
				"Finding",
				input.DisplayName,
				input.PZDisplayName.ValueOrZero(),
				nil,
			)).RowsWillBeClosed()

		_, err := store.UpdateFinding(ctx, findingID, input)
		require.Error(t, err)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}
