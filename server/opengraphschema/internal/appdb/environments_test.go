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

package appdb_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const expectedGetEnvironmentsSQL = `SELECT
 se.id, se.schema_extension_id, ext.display_name AS schema_extension_display_name,
 se.environment_kind_id, k.name AS environment_kind_name,
 COALESCE(sn.display_name, '') AS environment_kind_display_name,
 se.source_kind_id, se.created_at, se.updated_at, se.deleted_at
 FROM schema_environments AS se
 JOIN kind AS k ON se.environment_kind_id = k.id
 JOIN schema_extensions AS ext ON se.schema_extension_id = ext.id
 LEFT JOIN schema_node_kinds AS sn ON se.environment_kind_id = sn.kind_id`

const expectedCountEnvironmentsSQL = `SELECT COUNT(*) FROM schema_environments AS se
 JOIN kind AS k ON se.environment_kind_id = k.id
 JOIN schema_extensions AS ext ON se.schema_extension_id = ext.id
 LEFT JOIN schema_node_kinds AS sn ON se.environment_kind_id = sn.kind_id`

// TestStore_ListEnvironments verifies filter binding, returned rows, and query errors.
func TestStore_ListEnvironments(t *testing.T) {
	t.Parallel()

	columns := []string{
		"id", "schema_extension_id", "schema_extension_display_name",
		"environment_kind_id", "environment_kind_name", "environment_kind_display_name",
		"source_kind_id", "created_at", "updated_at", "deleted_at",
	}

	var (
		unexpectedErr    = errors.New("db unavailable")
		timestamp        = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
		firstEnvironment = services.Environment{
			ID: 1, SchemaExtensionID: 10, SchemaExtensionDisplayName: "Ext A",
			EnvironmentKindID: 100, EnvironmentKindName: "AZBase", EnvironmentKindDisplayName: "Azure Base",
			SourceKindID: 200, CreatedAt: timestamp, UpdatedAt: timestamp,
		}
		secondEnvironment = services.Environment{
			ID: 2, SchemaExtensionID: 11, SchemaExtensionDisplayName: "Ext B",
			EnvironmentKindID: 101, EnvironmentKindName: "Base",
			SourceKindID: 201, CreatedAt: timestamp, UpdatedAt: timestamp, DeletedAt: &timestamp,
		}
	)

	setupPage := func(pool pgxmock.PgxPoolIface) {
		pool.ExpectQuery(expectedGetEnvironmentsSQL + " ORDER BY se.id ASC LIMIT $1").
			WithArgs(1).
			WillReturnRows(pool.NewRows(columns).AddRow(
				int32(1), int32(10), "Ext A", int32(100), "AZBase", "Azure Base", int32(200), timestamp, timestamp, nil,
			)).RowsWillBeClosed()
	}

	tests := []struct {
		name             string
		filters          params.Filters
		limit            int
		setupMock        func(pool pgxmock.PgxPoolIface)
		wantEnvironments []services.Environment
		wantErr          string
	}{
		{
			name: "Success: returns all environments",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetEnvironmentsSQL + " ORDER BY se.id ASC").
					WillReturnRows(pool.NewRows(columns).
						AddRow(int32(1), int32(10), "Ext A", int32(100), "AZBase", "Azure Base", int32(200), timestamp, timestamp, nil).
						AddRow(int32(2), int32(11), "Ext B", int32(101), "Base", "", int32(201), timestamp, timestamp, timestamp))
			},
			wantEnvironments: []services.Environment{firstEnvironment, secondEnvironment},
		},
		{
			name:    "Success: applies builtin filter",
			filters: params.Filters{"is_builtin": {{Operator: params.Equals, Value: "true"}}},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetEnvironmentsSQL + " WHERE (ext.is_builtin = $1) ORDER BY se.id ASC").
					WithArgs("true").
					WillReturnRows(pool.NewRows(columns).
						AddRow(int32(1), int32(10), "Ext A", int32(100), "AZBase", "Azure Base", int32(200), timestamp, timestamp, nil))
			},
			wantEnvironments: []services.Environment{firstEnvironment},
		},
		{
			name: "Error: wraps query error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetEnvironmentsSQL + " ORDER BY se.id ASC").
					WillReturnError(unexpectedErr)
			},
			wantErr: "listing schema environments: " + unexpectedErr.Error(),
		},
		{
			name: "Success: returns initialized empty environments",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetEnvironmentsSQL + " ORDER BY se.id ASC").WillReturnRows(pool.NewRows(columns))
			},
			wantEnvironments: []services.Environment{},
		},
		{
			name: "Error: wraps row errors",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetEnvironmentsSQL + " ORDER BY se.id ASC").
					WillReturnRows(pool.NewRows(columns).
						AddRow(int32(1), int32(10), "Ext A", int32(100), "AZBase", "Azure Base", int32(200), timestamp, timestamp, nil).
						RowError(0, unexpectedErr))
			},
			wantErr: "reading schema environments: " + unexpectedErr.Error(),
		},
		{
			name:  "Error: wraps count query error",
			limit: 1,
			setupMock: func(pool pgxmock.PgxPoolIface) {
				setupPage(pool)
				pool.ExpectQuery(expectedCountEnvironmentsSQL).WillReturnError(unexpectedErr)
			},
			wantErr: "counting schema environments: " + unexpectedErr.Error(),
		},
		{
			name:  "Error: wraps count row error",
			limit: 1,
			setupMock: func(pool pgxmock.PgxPoolIface) {
				setupPage(pool)
				pool.ExpectQuery(expectedCountEnvironmentsSQL).
					WillReturnRows(pool.NewRows([]string{"count"}).AddRow(1).RowError(0, unexpectedErr)).RowsWillBeClosed()
			},
			wantErr: "reading schema environment count: " + unexpectedErr.Error(),
		},
		{
			name:      "Error: rejects an unknown filter before querying",
			filters:   params.Filters{"unknown": {{Operator: params.Equals, Value: "10"}}},
			setupMock: func(pgxmock.PgxPoolIface) {},
			wantErr:   `filter references unknown field "unknown"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)

			environments, total, err := store.ListEnvironments(context.Background(), test.filters, nil, 0, test.limit)
			require.NoError(t, pool.ExpectationsWereMet())
			if test.wantErr == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, test.wantErr)
			}

			assert.Equal(t, test.wantEnvironments, environments)
			assert.Equal(t, len(test.wantEnvironments), total)
		})
	}
}

const expectedCreateEnvironmentSQL = `WITH environment_kind (id, name) AS (SELECT id, name FROM upsert_kind($1)), ` +
	`source_kind (id, name) AS (SELECT id, name FROM upsert_kind($2)), ` +
	`inserted_environment AS (INSERT INTO schema_environments (environment_kind_id, source_kind_id, schema_extension_id) ` +
	`SELECT ek.id, sk.id, $3 FROM environment_kind AS ek, source_kind AS sk ` +
	`RETURNING id, schema_extension_id, environment_kind_id, source_kind_id, created_at, updated_at, deleted_at) ` +
	`SELECT ie.id, ie.schema_extension_id, ext.display_name AS schema_extension_display_name, ie.environment_kind_id, ` +
	`ek.name AS environment_kind_name, COALESCE(sn.display_name, '') AS environment_kind_display_name, ie.source_kind_id, ` +
	`ie.created_at, ie.updated_at, ie.deleted_at FROM inserted_environment AS ie JOIN environment_kind AS ek ON ie.environment_kind_id = ek.id ` +
	`JOIN schema_extensions AS ext ON ie.schema_extension_id = ext.id LEFT JOIN schema_node_kinds AS sn ON ie.environment_kind_id = sn.kind_id`

// TestStore_CreateEnvironment verifies persistence mapping and database errors.
func TestStore_CreateEnvironment(t *testing.T) {
	t.Parallel()

	var (
		extensionID         = int32(7)
		environmentKindID   = int32(99)
		environmentKindName = "TestEnvironment"
		sourceKindID        = int32(101)
		sourceKindName      = "TestSource"
		createdAt           = time.Date(2026, 11, 2, 3, 4, 5, 0, time.UTC)
		updatedAt           = time.Date(2026, 11, 3, 4, 5, 6, 0, time.UTC)
	)
	wantEnvironment := services.Environment{
		ID: 42, SchemaExtensionID: extensionID, SchemaExtensionDisplayName: "Test Extension",
		EnvironmentKindID:          environmentKindID,
		EnvironmentKindName:        "TestEnvironment",
		EnvironmentKindDisplayName: "Test Environment",
		SourceKindID:               sourceKindID,
		CreatedAt:                  createdAt,
		UpdatedAt:                  updatedAt,
	}
	columns := []string{
		"id", "schema_extension_id", "schema_extension_display_name", "environment_kind_id", "environment_kind_name",
		"environment_kind_display_name", "source_kind_id", "created_at", "updated_at", "deleted_at",
	}
	row := func(pool pgxmock.PgxPoolIface) *pgxmock.Rows {
		return pool.NewRows(columns).AddRow(wantEnvironment.ID, wantEnvironment.SchemaExtensionID,
			wantEnvironment.SchemaExtensionDisplayName, wantEnvironment.EnvironmentKindID, wantEnvironment.EnvironmentKindName,
			wantEnvironment.EnvironmentKindDisplayName, wantEnvironment.SourceKindID, createdAt, updatedAt, nil)
	}
	databaseError := errors.New("database unavailable")
	tests := []struct {
		name        string
		setupMock   func(pgxmock.PgxPoolIface)
		want        services.Environment
		wantErr     error
		wantMessage string
	}{
		{
			name: "success_-_maps_all_fields",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateEnvironmentSQL).
					WithArgs(environmentKindName, sourceKindName, extensionID).
					WillReturnRows(row(pool)).RowsWillBeClosed()
			},
			want: wantEnvironment,
		},
		{
			name: "error_-_preserves_database_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateEnvironmentSQL).
					WithArgs(environmentKindName, sourceKindName, extensionID).
					WillReturnError(databaseError)
			},
			wantErr: databaseError,
		},
		{
			name: "error_-_preserves_row_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateEnvironmentSQL).
					WithArgs(environmentKindName, sourceKindName, extensionID).
					WillReturnRows(row(pool).RowError(0, databaseError)).RowsWillBeClosed()
			},
			wantErr: databaseError,
		},
		{
			name: "error_-_duplicate",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateEnvironmentSQL).
					WithArgs(environmentKindName, sourceKindName, extensionID).
					WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "schema_environments_environment_kind_id_key"})
			},
			wantErr:     services.ErrDuplicateSchemaEnvironment,
			wantMessage: "duplicate schema environment: TestEnvironment",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)
			created, err := store.CreateEnvironment(context.Background(), extensionID, environmentKindName, sourceKindName)
			assert.Equal(t, test.want, created)
			if test.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, test.wantErr)
			}
			if test.wantMessage != "" {
				assert.EqualError(t, err, test.wantMessage)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

const expectedUpdateEnvironmentSQL = `WITH source_kind (id, name) AS (SELECT id, name FROM upsert_kind($1)), ` +
	`updated_environment AS (UPDATE schema_environments SET source_kind_id = (SELECT id FROM source_kind), updated_at = NOW() WHERE id = $2 ` +
	`RETURNING id, schema_extension_id, environment_kind_id, source_kind_id, created_at, updated_at, deleted_at) ` +
	`SELECT ue.id, ue.schema_extension_id, ext.display_name AS schema_extension_display_name, ue.environment_kind_id, ` +
	`k.name AS environment_kind_name, COALESCE(sn.display_name, '') AS environment_kind_display_name, ue.source_kind_id, ` +
	`ue.created_at, ue.updated_at, ue.deleted_at FROM updated_environment AS ue JOIN kind AS k ON ue.environment_kind_id = k.id ` +
	`JOIN schema_extensions AS ext ON ue.schema_extension_id = ext.id LEFT JOIN schema_node_kinds AS sn ON ue.environment_kind_id = sn.kind_id`

// TestStore_UpdateEnvironment verifies returned fields and write-error handling.
func TestStore_UpdateEnvironment(t *testing.T) {
	t.Parallel()

	var (
		environmentID   = int32(42)
		sourceKindID    = int32(101)
		sourceKindName  = "TestSource"
		createdAt       = time.Date(2026, 11, 2, 3, 4, 5, 0, time.UTC)
		updatedAt       = time.Date(2026, 11, 3, 4, 5, 6, 0, time.UTC)
		wantEnvironment = services.Environment{
			ID: environmentID, SchemaExtensionID: 7, SchemaExtensionDisplayName: "Test Extension",
			EnvironmentKindID:          99,
			EnvironmentKindName:        "TestEnvironment",
			EnvironmentKindDisplayName: "Test Environment",
			SourceKindID:               sourceKindID,
			CreatedAt:                  createdAt,
			UpdatedAt:                  updatedAt,
		}
		columns = []string{
			"id", "schema_extension_id", "schema_extension_display_name", "environment_kind_id", "environment_kind_name",
			"environment_kind_display_name", "source_kind_id", "created_at", "updated_at", "deleted_at",
		}
		databaseError = errors.New("database unavailable")
	)
	row := func(pool pgxmock.PgxPoolIface) *pgxmock.Rows {
		return pool.NewRows(columns).AddRow(wantEnvironment.ID, wantEnvironment.SchemaExtensionID,
			wantEnvironment.SchemaExtensionDisplayName, wantEnvironment.EnvironmentKindID, wantEnvironment.EnvironmentKindName,
			wantEnvironment.EnvironmentKindDisplayName, wantEnvironment.SourceKindID, createdAt, updatedAt, nil)
	}
	tests := []struct {
		name      string
		setupMock func(pgxmock.PgxPoolIface)
		want      services.Environment
		wantErr   error
	}{
		{
			name: "success_-_maps_all_fields",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedUpdateEnvironmentSQL).
					WithArgs(sourceKindName, environmentID).
					WillReturnRows(row(pool)).RowsWillBeClosed()
			},
			want: wantEnvironment,
		},
		{
			name: "error_-_environment_not_found",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedUpdateEnvironmentSQL).
					WithArgs(sourceKindName, environmentID).
					WillReturnRows(pool.NewRows(columns)).RowsWillBeClosed()
			},
			wantErr: services.ErrEnvironmentNotFound,
		},
		{
			name: "error_-_preserves_query_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedUpdateEnvironmentSQL).
					WithArgs(sourceKindName, environmentID).
					WillReturnError(databaseError)
			},
			wantErr: databaseError,
		},
		{
			name: "error_-_preserves_row_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedUpdateEnvironmentSQL).
					WithArgs(sourceKindName, environmentID).
					WillReturnRows(row(pool).RowError(0, databaseError)).RowsWillBeClosed()
			},
			wantErr: databaseError,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)
			updated, err := store.UpdateEnvironment(context.Background(), environmentID, sourceKindName)
			assert.Equal(t, test.want, updated)
			if test.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, test.wantErr)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

const expectedDeleteEnvironmentSQL = `DELETE FROM schema_environments WHERE id = $1`

// TestStore_DeleteEnvironment verifies deletion and missing-row handling.
func TestStore_DeleteEnvironment(t *testing.T) {
	t.Parallel()

	environmentID := int32(42)
	databaseError := errors.New("database unavailable")
	tests := []struct {
		name      string
		setupMock func(pgxmock.PgxPoolIface)
		wantErr   error
	}{
		{
			name: "success_-_deletes_environment",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeleteEnvironmentSQL).
					WithArgs(environmentID).
					WillReturnResult(pgxmock.NewResult("DELETE", 1))
			},
		},
		{
			name: "error_-_environment_not_found",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeleteEnvironmentSQL).
					WithArgs(environmentID).
					WillReturnResult(pgxmock.NewResult("DELETE", 0))
			},
			wantErr: services.ErrEnvironmentNotFound,
		},
		{
			name: "error_-_preserves_database_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeleteEnvironmentSQL).
					WithArgs(environmentID).
					WillReturnError(databaseError)
			},
			wantErr: databaseError,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)
			err := store.DeleteEnvironment(context.Background(), environmentID)
			if test.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, test.wantErr)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

const expectedCreatePrincipalKindSQL = `WITH principal_kind (id, name) AS (SELECT id, name FROM kind WHERE name = $1), ` +
	`inserted_principal_kind AS (INSERT INTO schema_environments_principal_kinds (principal_kind, environment_id) ` +
	`SELECT pk.id, $2 FROM principal_kind AS pk RETURNING environment_id, principal_kind, created_at) ` +
	`SELECT ipk.environment_id, ipk.principal_kind, pk.name AS principal_kind_name, ipk.created_at ` +
	`FROM inserted_principal_kind AS ipk JOIN principal_kind AS pk ON ipk.principal_kind = pk.id`

// TestStore_CreatePrincipalKind verifies environment principal kind creation and row mapping.
func TestStore_CreatePrincipalKind(t *testing.T) {
	t.Parallel()

	var (
		environmentID     = int32(42)
		principalKindID   = int32(99)
		principalKindName = "TestPrincipal"
		createdAt         = time.Date(2026, 11, 4, 5, 6, 7, 0, time.UTC)
		want              = services.EnvironmentPrincipalKind{
			EnvironmentID:     environmentID,
			PrincipalKindID:   principalKindID,
			PrincipalKindName: principalKindName,
			CreatedAt:         createdAt,
		}
		databaseError = errors.New("database unavailable")
	)
	columns := []string{"environment_id", "principal_kind", "principal_kind_name", "created_at"}
	row := func(pool pgxmock.PgxPoolIface) *pgxmock.Rows {
		return pool.NewRows(columns).AddRow(environmentID, principalKindID, principalKindName, createdAt)
	}
	tests := []struct {
		name        string
		setupMock   func(pgxmock.PgxPoolIface)
		want        services.EnvironmentPrincipalKind
		wantErr     error
		wantMessage string
	}{
		{
			name: "success_-_maps_all_fields",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreatePrincipalKindSQL).
					WithArgs(principalKindName, environmentID).
					WillReturnRows(row(pool)).RowsWillBeClosed()
			},
			want: want,
		},
		{
			name: "error_-_principal_kind_not_found",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreatePrincipalKindSQL).
					WithArgs(principalKindName, environmentID).
					WillReturnRows(pool.NewRows(columns)).RowsWillBeClosed()
			},
			wantErr: services.ErrPrincipalKindNotFound,
		},
		{
			name: "error_-_preserves_query_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreatePrincipalKindSQL).
					WithArgs(principalKindName, environmentID).
					WillReturnError(databaseError)
			},
			wantErr: databaseError,
		},
		{
			name: "error_-_preserves_row_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreatePrincipalKindSQL).
					WithArgs(principalKindName, environmentID).
					WillReturnRows(row(pool).RowError(0, databaseError)).RowsWillBeClosed()
			},
			wantErr: databaseError,
		},
		{
			name: "error_-_duplicate",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreatePrincipalKindSQL).
					WithArgs(principalKindName, environmentID).
					WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "schema_environments_principal_kinds_pkey"})
			},
			wantErr:     services.ErrDuplicatePrincipalKind,
			wantMessage: "duplicate principal kind: TestPrincipal",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)
			created, err := store.CreatePrincipalKind(context.Background(), environmentID, principalKindName)
			assert.Equal(t, test.want, created)
			if test.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, test.wantErr)
			}
			if test.wantMessage != "" {
				assert.EqualError(t, err, test.wantMessage)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

const expectedGetPrincipalKindsByEnvironmentIDSQL = `SELECT epk.environment_id, epk.principal_kind, k.name AS principal_kind_name, ` +
	`epk.created_at FROM schema_environments_principal_kinds AS epk JOIN kind AS k ON epk.principal_kind = k.id ` +
	`WHERE epk.environment_id = $1`

// TestStore_GetPrincipalKindsByEnvironmentID verifies environment principal kind mapping and empty results.
func TestStore_GetPrincipalKindsByEnvironmentID(t *testing.T) {
	t.Parallel()

	environmentID := int32(42)
	createdAt := time.Date(2026, 11, 5, 6, 7, 8, 0, time.UTC)
	secondCreatedAt := createdAt.Add(time.Minute)
	columns := []string{"environment_id", "principal_kind", "principal_kind_name", "created_at"}
	databaseError := errors.New("database unavailable")
	expectRows := func(pool pgxmock.PgxPoolIface, rows *pgxmock.Rows) {
		pool.ExpectQuery(expectedGetPrincipalKindsByEnvironmentIDSQL).
			WithArgs(environmentID).WillReturnRows(rows).RowsWillBeClosed()
	}
	tests := []struct {
		name      string
		setupMock func(pgxmock.PgxPoolIface)
		want      []services.EnvironmentPrincipalKind
		wantErr   error
	}{
		{
			name: "success_-_maps_all_fields",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				rows := pool.NewRows(columns).AddRow(environmentID, int32(99), "PrincipalA", createdAt).
					AddRow(environmentID, int32(100), "PrincipalB", secondCreatedAt)
				expectRows(pool, rows)
			},
			want: []services.EnvironmentPrincipalKind{
				{EnvironmentID: environmentID, PrincipalKindID: 99, PrincipalKindName: "PrincipalA", CreatedAt: createdAt},
				{EnvironmentID: environmentID, PrincipalKindID: 100, PrincipalKindName: "PrincipalB", CreatedAt: secondCreatedAt},
			},
		},
		{
			name: "success_-_returns_initialized_empty_slice",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				expectRows(pool, pool.NewRows(columns))
			},
			want: []services.EnvironmentPrincipalKind{},
		},
		{
			name: "error_-_preserves_query_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetPrincipalKindsByEnvironmentIDSQL).
					WithArgs(environmentID).WillReturnError(databaseError)
			},
			wantErr: databaseError,
		},
		{
			name: "error_-_preserves_row_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				rows := pool.NewRows(columns).AddRow(environmentID, int32(99), "PrincipalA", createdAt).
					RowError(0, databaseError)
				expectRows(pool, rows)
			},
			wantErr: databaseError,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)
			principalKinds, err := store.GetPrincipalKindsByEnvironmentID(context.Background(), environmentID)
			assert.Equal(t, test.want, principalKinds)
			if test.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, test.wantErr)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

const expectedDeletePrincipalKindSQL = `DELETE FROM schema_environments_principal_kinds WHERE environment_id = $1 AND principal_kind = $2`

// TestStore_DeletePrincipalKind verifies environment principal kind deletion and missing-row handling.
func TestStore_DeletePrincipalKind(t *testing.T) {
	t.Parallel()

	var (
		environmentID   = int32(42)
		principalKindID = int32(99)
		databaseError   = errors.New("database unavailable")
	)
	tests := []struct {
		name      string
		setupMock func(pgxmock.PgxPoolIface)
		wantErr   error
	}{
		{
			name: "success_-_deletes_environment_principal_kind",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeletePrincipalKindSQL).
					WithArgs(environmentID, principalKindID).
					WillReturnResult(pgxmock.NewResult("DELETE", 1))
			},
		},
		{
			name: "error_-_environment_principal_kind_not_found",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeletePrincipalKindSQL).
					WithArgs(environmentID, principalKindID).
					WillReturnResult(pgxmock.NewResult("DELETE", 0))
			},
			wantErr: services.ErrEnvironmentPrincipalKindNotFound,
		},
		{
			name: "error_-_preserves_database_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeletePrincipalKindSQL).
					WithArgs(environmentID, principalKindID).
					WillReturnError(databaseError)
			},
			wantErr: databaseError,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			store, pool := newTestStore(t)
			test.setupMock(pool)
			err := store.DeletePrincipalKind(context.Background(), environmentID, principalKindID)
			if test.wantErr == nil {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, test.wantErr)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}
