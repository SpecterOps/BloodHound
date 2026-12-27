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

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/appdb"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/assert"
)

const expectedCreateRelationshipKindSQL = `WITH dawgs_kind (id, name) AS (SELECT id, name FROM upsert_kind($1)), inserted_relationship_kind AS (INSERT INTO schema_relationship_kinds (kind_id, schema_extension_id, description, is_traversable) SELECT dk.id, $2, $3, $4 FROM dawgs_kind AS dk RETURNING id, kind_id, schema_extension_id, description, is_traversable, created_at, updated_at) SELECT irk.id, irk.kind_id, dk.name, irk.description, irk.is_traversable, irk.created_at, irk.updated_at, irk.schema_extension_id FROM inserted_relationship_kind AS irk JOIN dawgs_kind AS dk ON irk.kind_id = dk.id`

// TestStore_CreateGraphSchemaRelationshipKind verifies create SQL arguments and row mapping.
func TestStore_CreateGraphSchemaRelationshipKind(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		extensionID = int32(7)
		createdAt   = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		updatedAt   = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
		input       = services.RelationshipKindInput{Name: "MemberOf", Description: "membership", IsTraversable: true}
	)

	type testCase struct {
		name      string
		setupMock func(pgxmock.PgxPoolIface)
		want      services.RelationshipKind
		wantErr   string
	}

	var (
		duplicateError = &pgconn.PgError{Code: "23505", ConstraintName: "schema_edge_kinds_kind_id_key"}
		extensionError = &pgconn.PgError{Severity: "ERROR", Message: "extension missing", Code: "23503", ConstraintName: "schema_edge_kinds_schema_extension_id_fkey"}
		databaseError  = errors.New("database unavailable")
	)

	tests := []testCase{
		{
			name: "success_-_maps_all_columns",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateRelationshipKindSQL).
					WithArgs(input.Name, extensionID, input.Description, input.IsTraversable).
					WillReturnRows(pool.NewRows([]string{
						"id", "kind_id", "name", "description", "is_traversable",
						"created_at", "updated_at", "schema_extension_id",
					}).AddRow(int32(42), int32(99), "MemberOf", "membership", true,
						createdAt, updatedAt, extensionID)).RowsWillBeClosed()
			},
			want: services.RelationshipKind{
				ID: 42, KindID: 99, Name: "MemberOf", Description: "membership",
				IsTraversable: true, CreatedAt: createdAt, UpdatedAt: updatedAt,
				SchemaExtensionID: extensionID,
			},
		},
		{
			name: "error_-_translates_duplicate_kind_query_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateRelationshipKindSQL).
					WithArgs(input.Name, extensionID, input.Description, input.IsTraversable).
					WillReturnError(duplicateError)
			},
			wantErr: "duplicate schema relationship kind name: MemberOf",
		},
		{
			name: "error_-_translates_missing_extension_query_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateRelationshipKindSQL).
					WithArgs(input.Name, extensionID, input.Description, input.IsTraversable).
					WillReturnError(extensionError)
			},
			wantErr: "extension not found: creating relationship kind: ERROR: extension missing (SQLSTATE 23503)",
		},
		{
			name: "error_-_preserves_unknown_query_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateRelationshipKindSQL).
					WithArgs(input.Name, extensionID, input.Description, input.IsTraversable).
					WillReturnError(databaseError)
			},
			wantErr: "creating relationship kind: database unavailable",
		},
		{
			name: "error_-_translates_missing_extension_collection_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateRelationshipKindSQL).
					WithArgs(input.Name, extensionID, input.Description, input.IsTraversable).
					WillReturnRows(pool.NewRows([]string{
						"id", "kind_id", "name", "description", "is_traversable",
						"created_at", "updated_at", "schema_extension_id",
					}).CloseError(extensionError)).RowsWillBeClosed()
			},
			wantErr: "extension not found: creating relationship kind: ERROR: extension missing (SQLSTATE 23503)",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)

			created, err := store.CreateGraphSchemaRelationshipKind(ctx, extensionID, input)
			if test.wantErr == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, test.wantErr)
			}
			assert.Equal(t, test.want, created)
			assert.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

const (
	expectedGetRelationshipKindsSQL   = `SELECT rk.id, rk.kind_id, k.name, rk.schema_extension_id, rk.description, rk.is_traversable, rk.created_at, rk.updated_at FROM schema_relationship_kinds AS rk JOIN kind AS k ON rk.kind_id = k.id ORDER BY rk.id ASC`
	expectedPageRelationshipKindsSQL  = expectedGetRelationshipKindsSQL + ` LIMIT $1 OFFSET $2`
	expectedCountRelationshipKindsSQL = `SELECT COUNT(*) FROM schema_relationship_kinds AS rk JOIN kind AS k ON rk.kind_id = k.id`
)

// TestStore_GetGraphSchemaRelationshipKinds verifies pagination, row mapping, and query errors.
func TestStore_GetGraphSchemaRelationshipKinds(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name      string
		limit     int
		skip      int
		setupMock func(pgxmock.PgxPoolIface)
		want      []services.RelationshipKind
		wantCount int
		wantErr   error
	}

	var (
		ctx              = context.Background()
		listError        = errors.New("relationship kind query failed")
		extensionID      = int32(7)
		createdAt        = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		updatedAt        = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
		columns          = []string{"id", "kind_id", "name", "schema_extension_id", "description", "is_traversable", "created_at", "updated_at"}
		relationshipKind = services.RelationshipKind{
			ID: 42, KindID: 99, Name: "MemberOf", Description: "membership",
			IsTraversable: true, CreatedAt: createdAt, UpdatedAt: updatedAt,
			SchemaExtensionID: extensionID,
		}
		tests = []testCase{
			{
				name: "success_-_lists_relationship_kinds_without_pagination",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(expectedGetRelationshipKindsSQL).
						WillReturnRows(pool.NewRows(columns).AddRow(
							relationshipKind.ID, relationshipKind.KindID, relationshipKind.Name, extensionID,
							relationshipKind.Description, relationshipKind.IsTraversable, createdAt, updatedAt,
						)).RowsWillBeClosed()
				},
				want: []services.RelationshipKind{relationshipKind}, wantCount: 1,
			},
			{
				name:  "success_-_returns_paginated_relationship_kind_and_total",
				limit: 1, skip: 2,
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(expectedPageRelationshipKindsSQL).
						WithArgs(1, 2).
						WillReturnRows(pool.NewRows(columns).AddRow(
							relationshipKind.ID, relationshipKind.KindID, relationshipKind.Name, extensionID,
							relationshipKind.Description, relationshipKind.IsTraversable, createdAt, updatedAt,
						)).RowsWillBeClosed()
					pool.ExpectQuery(expectedCountRelationshipKindsSQL).
						WillReturnRows(pool.NewRows([]string{"count"}).AddRow(3)).RowsWillBeClosed()
				},
				want: []services.RelationshipKind{relationshipKind}, wantCount: 3,
			},
			{
				name: "error_-_preserves_select_error",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(expectedGetRelationshipKindsSQL).WillReturnError(listError)
				},
				want:    []services.RelationshipKind{},
				wantErr: listError,
			},
			{
				name:  "error_-_preserves_count_error",
				limit: 1, skip: 2,
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(expectedPageRelationshipKindsSQL).WithArgs(1, 2).
						WillReturnRows(pool.NewRows(columns)).RowsWillBeClosed()
					pool.ExpectQuery(expectedCountRelationshipKindsSQL).WillReturnError(listError)
				},
				want:    []services.RelationshipKind{},
				wantErr: listError,
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)
			relationshipKinds, count, err := store.GetGraphSchemaRelationshipKinds(ctx, nil, nil, test.skip, test.limit)
			if test.wantErr != nil {
				assert.ErrorIs(t, err, test.wantErr)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, test.want, relationshipKinds)
			assert.Equal(t, test.wantCount, count)
			assert.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

const (
	expectedRelationshipKindsByExtensionSQL = `SELECT rk.id, rk.kind_id, k.name, rk.schema_extension_id, rk.description, rk.is_traversable, rk.created_at, rk.updated_at FROM schema_relationship_kinds AS rk JOIN kind AS k ON rk.kind_id = k.id WHERE (rk.schema_extension_id = $1) ORDER BY rk.id ASC`
	expectedTraversableRelationshipKindsSQL = `SELECT rk.id, rk.kind_id, k.name, rk.schema_extension_id, rk.description, rk.is_traversable, rk.created_at, rk.updated_at FROM schema_relationship_kinds AS rk JOIN kind AS k ON rk.kind_id = k.id WHERE (rk.is_traversable = $1) AND (rk.schema_extension_id = $2) ORDER BY rk.id ASC`
)

// TestStore_GetRelationshipKindsByExtension verifies extension-scoped list projections.
func TestStore_GetRelationshipKindsByExtension(t *testing.T) {
	t.Parallel()

	type listOperation func(*appdb.Store, context.Context, int32) ([]services.RelationshipKind, error)
	type testCase struct {
		name  string
		query string
		args  []any
		list  listOperation
		want  []services.RelationshipKind
	}

	var (
		ctx         = context.Background()
		extensionID = int32(7)
		createdAt   = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		updatedAt   = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
		columns     = []string{"id", "kind_id", "name", "schema_extension_id", "description", "is_traversable", "created_at", "updated_at"}
		tests       = []testCase{
			{
				name:  "lists_relationship_kinds_for_extension",
				query: expectedRelationshipKindsByExtensionSQL, args: []any{"7"},
				list: (*appdb.Store).GetGraphSchemaRelationshipKindsByExtensionId,
				want: []services.RelationshipKind{{
					ID: 42, KindID: 99, Name: "MemberOf", Description: "membership", IsTraversable: true,
					CreatedAt: createdAt, UpdatedAt: updatedAt, SchemaExtensionID: extensionID,
				}},
			},
			{
				name:  "lists_traversable_relationship_kinds_for_extension",
				query: expectedTraversableRelationshipKindsSQL, args: []any{"true", "7"},
				list: (*appdb.Store).GetTraversableRelationshipKindsByExtensionID,
				want: []services.RelationshipKind{{
					ID: 42, KindID: 99, Name: "MemberOf", Description: "membership", IsTraversable: true,
					CreatedAt: createdAt, UpdatedAt: updatedAt, SchemaExtensionID: extensionID,
				}},
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			pool.ExpectQuery(test.query).WithArgs(test.args...).WillReturnRows(pool.NewRows(columns).AddRow(
				int32(42), int32(99), "MemberOf", extensionID, "membership", true, createdAt, updatedAt,
			)).RowsWillBeClosed()
			relationshipKinds, err := test.list(store, ctx, extensionID)
			assert.NoError(t, err)
			assert.Equal(t, test.want, relationshipKinds)
			assert.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

const expectedUpdateGraphSchemaRelationshipKindSQL = `UPDATE schema_relationship_kinds AS rk SET schema_extension_id = $1, description = $2, is_traversable = $3, updated_at = NOW() FROM kind AS k WHERE rk.id = $4 AND rk.kind_id = k.id RETURNING rk.id, rk.kind_id, k.name, rk.schema_extension_id, rk.description, rk.is_traversable, rk.created_at, rk.updated_at`

// TestStore_UpdateGraphSchemaRelationshipKind verifies update mapping and errors.
func TestStore_UpdateGraphSchemaRelationshipKind(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name      string
		setupMock func(pgxmock.PgxPoolIface)
		want      services.RelationshipKind
		wantErr   error
	}

	var (
		ctx              = context.Background()
		createdAt        = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		updatedAt        = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
		relationshipKind = services.RelationshipKind{
			ID: 42, SchemaExtensionID: 7, KindID: 123, Name: "RequestedName",
			Description: "updated description", IsTraversable: true,
		}
		columns        = []string{"id", "kind_id", "name", "schema_extension_id", "description", "is_traversable", "created_at", "updated_at"}
		databaseError  = errors.New("database unavailable")
		extensionError = &pgconn.PgError{Code: "23503", ConstraintName: "schema_edge_kinds_schema_extension_id_fkey"}
		tests          = []testCase{
			{
				name: "success_-_maps_database_kind_and_timestamps",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(expectedUpdateGraphSchemaRelationshipKindSQL).
						WithArgs(relationshipKind.SchemaExtensionID, relationshipKind.Description, relationshipKind.IsTraversable, relationshipKind.ID).
						WillReturnRows(pool.NewRows(columns).AddRow(
							int32(42), int32(99), "MemberOf", int32(7), "updated description",
							true, createdAt, updatedAt,
						)).RowsWillBeClosed()
				},
				want: services.RelationshipKind{
					ID: 42, KindID: 99, Name: "MemberOf", SchemaExtensionID: 7,
					Description: "updated description", IsTraversable: true, CreatedAt: createdAt, UpdatedAt: updatedAt,
				},
			},
			{
				name: "error_-_relationship_kind_not_found",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(expectedUpdateGraphSchemaRelationshipKindSQL).
						WithArgs(relationshipKind.SchemaExtensionID, relationshipKind.Description, relationshipKind.IsTraversable, relationshipKind.ID).
						WillReturnRows(pool.NewRows(columns)).RowsWillBeClosed()
				},
				wantErr: services.ErrRelationshipKindNotFound,
			},
			{
				name: "error_-_preserves_unknown_query_error",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(expectedUpdateGraphSchemaRelationshipKindSQL).
						WithArgs(relationshipKind.SchemaExtensionID, relationshipKind.Description, relationshipKind.IsTraversable, relationshipKind.ID).
						WillReturnError(databaseError)
				},
				wantErr: databaseError,
			},
			{
				name: "error_-_translates_missing_extension_from_row_collection",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(expectedUpdateGraphSchemaRelationshipKindSQL).
						WithArgs(relationshipKind.SchemaExtensionID, relationshipKind.Description, relationshipKind.IsTraversable, relationshipKind.ID).
						WillReturnRows(pool.NewRows(columns).CloseError(extensionError)).RowsWillBeClosed()
				},
				wantErr: services.ErrExtensionNotFound,
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)
			updated, err := store.UpdateGraphSchemaRelationshipKind(ctx, relationshipKind)
			if test.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, test.wantErr)
			}
			assert.Equal(t, test.want, updated)
			assert.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

const expectedDeleteGraphSchemaRelationshipKindSQL = `DELETE FROM schema_relationship_kinds WHERE id = $1`

// TestStore_DeleteGraphSchemaRelationshipKind verifies delete results and errors.
func TestStore_DeleteGraphSchemaRelationshipKind(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name      string
		setupMock func(pgxmock.PgxPoolIface)
		wantErr   error
	}

	var (
		ctx                = context.Background()
		relationshipKindID = int32(42)
		databaseError      = errors.New("database unavailable")
		tests              = []testCase{
			{
				name: "success_-_deletes_relationship_kind",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectExec(expectedDeleteGraphSchemaRelationshipKindSQL).
						WithArgs(relationshipKindID).
						WillReturnResult(pgxmock.NewResult("DELETE", 1))
				},
			},
			{
				name: "error_-_relationship_kind_not_found",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectExec(expectedDeleteGraphSchemaRelationshipKindSQL).
						WithArgs(relationshipKindID).
						WillReturnResult(pgxmock.NewResult("DELETE", 0))
				},
				wantErr: services.ErrRelationshipKindNotFound,
			},
			{
				name: "error_-_preserves_database_error",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectExec(expectedDeleteGraphSchemaRelationshipKindSQL).
						WithArgs(relationshipKindID).
						WillReturnError(databaseError)
				},
				wantErr: databaseError,
			},
		}
	)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)
			err := store.DeleteGraphSchemaRelationshipKind(ctx, relationshipKindID)
			if test.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, test.wantErr)
			}
			assert.NoError(t, pool.ExpectationsWereMet())
		})
	}
}
