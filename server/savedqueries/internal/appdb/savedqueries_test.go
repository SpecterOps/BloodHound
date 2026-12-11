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

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"
	"github.com/specterops/bloodhound/server/savedqueries/internal/appdb"
	"github.com/specterops/bloodhound/server/savedqueries/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	savedQuerySelectColumnsSQL = `sq.id, sq.user_id, sq.name, sq.query, sq.description, sq.category, sq.schema_extension_id, sq.query_key, sq.created_at, sq.updated_at`
	savedQueryReturningSQL     = `RETURNING id, user_id, name, query, description, category, schema_extension_id, query_key, created_at, updated_at`

	expectedGetSavedQuerySQL                = `SELECT ` + savedQuerySelectColumnsSQL + `, EXISTS (SELECT 1 FROM saved_queries_permissions sqp WHERE sqp.query_id = sq.id AND (sqp.public = TRUE OR sqp.shared_to_user_id = $1)) AS public_or_shared FROM saved_queries sq WHERE sq.id = $2 LIMIT $3`
	expectedGetSavedQueriesByExtensionIDSQL = `SELECT id, user_id, name, query, description, category, schema_extension_id, query_key, created_at, updated_at FROM saved_queries WHERE schema_extension_id = $1 ORDER BY id`
	expectedCreateSavedQuerySQL             = `INSERT INTO saved_queries (user_id, name, query, description, category, schema_extension_id, query_key, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, NOW(), NOW()) ` + savedQueryReturningSQL
	expectedUpdateSavedQuerySQL             = `UPDATE saved_queries SET name = $1, query = $2, description = $3, category = $4, updated_at = NOW() WHERE id = $5 ` + savedQueryReturningSQL
	expectedDeleteSavedQuerySQL             = `DELETE FROM saved_queries WHERE id = $1`
)

var (
	savedQueryColumnNames  = []string{"id", "user_id", "name", "query", "description", "category", "schema_extension_id", "query_key", "created_at", "updated_at"}
	errDatabaseUnavailable = errors.New("database unavailable")
)

func newTestStore(t *testing.T) (*appdb.Store, pgxmock.PgxPoolIface) {
	t.Helper()

	pool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return appdb.NewStore(pool), pool
}

func savedQueryRowValues(savedQuery services.SavedQuery) []any {
	return []any{
		savedQuery.ID,
		savedQuery.UserID,
		savedQuery.Name,
		savedQuery.Query,
		savedQuery.Description,
		savedQuery.Category,
		savedQuery.SchemaExtensionID,
		savedQuery.QueryKey,
		savedQuery.CreatedAt,
		savedQuery.UpdatedAt,
	}
}

func assertError(t *testing.T, err error, expectedErr error, expectedErrContains string) {
	t.Helper()

	switch {
	case expectedErr != nil:
		assert.ErrorIs(t, err, expectedErr)
	case expectedErrContains != "":
		assert.ErrorContains(t, err, expectedErrContains)
	default:
		assert.NoError(t, err)
	}
}

type savedQueryFixtures struct {
	userQuery      services.SavedQuery
	extensionQuery services.SavedQuery
}

func newSavedQueryFixtures() savedQueryFixtures {
	var (
		schemaExtensionID = int32(7)
		queryKey          = "extension-query"
		createdAt         = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
		updatedAt         = time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	)

	return savedQueryFixtures{
		userQuery: services.SavedQuery{
			ID:          41,
			UserID:      "11111111-1111-1111-1111-111111111111",
			Name:        "User query",
			Query:       "MATCH (n:User) RETURN n",
			Description: "Written by a user",
			CreatedAt:   createdAt,
			UpdatedAt:   updatedAt,
		},
		extensionQuery: services.SavedQuery{
			ID:                42,
			UserID:            "00000000-0000-0000-0000-000000000000",
			Name:              "Extension query",
			Query:             "MATCH (n) RETURN n",
			Description:       "Provided by an extension",
			Category:          "extension",
			SchemaExtensionID: &schemaExtensionID,
			QueryKey:          &queryKey,
			CreatedAt:         createdAt,
			UpdatedAt:         updatedAt,
		},
	}
}

func TestStore_GetSavedQuery(t *testing.T) {
	type expected struct {
		savedQuery  services.SavedQuery
		access      services.SavedQueryAccess
		err         error
		errContains string
	}

	type testData struct {
		name       string
		setupMocks func(pool pgxmock.PgxPoolIface)
		expected   expected
	}

	var (
		ctx         = context.Background()
		actorUserID = "11111111-1111-1111-1111-111111111111"
		savedQuery  = newSavedQueryFixtures().extensionQuery
		rowColumns  = append(append([]string{}, savedQueryColumnNames...), "public_or_shared")
		rowValues   = append(savedQueryRowValues(savedQuery), true)
	)

	tt := []testData{
		{
			name: "Success: query and actor-relative access are returned - 200",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetSavedQuerySQL).WithArgs(actorUserID, savedQuery.ID, 1).WillReturnRows(
					pool.NewRows(rowColumns).AddRow(rowValues...),
				)
			},
			expected: expected{savedQuery: savedQuery, access: services.SavedQueryAccess{PublicOrShared: true}},
		},
		{
			name: "Error: missing query maps to domain sentinel - 404",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetSavedQuerySQL).WithArgs(actorUserID, savedQuery.ID, 1).WillReturnRows(pool.NewRows(rowColumns))
			},
			expected: expected{err: services.ErrSavedQueryNotFound},
		},
		{
			name: "Error: database query failure is wrapped - 500",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetSavedQuerySQL).WithArgs(actorUserID, savedQuery.ID, 1).WillReturnError(errDatabaseUnavailable)
			},
			expected: expected{errContains: "querying saved query: database unavailable"},
		},
		{
			name: "Error: row collection failure is wrapped - 500",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetSavedQuerySQL).WithArgs(actorUserID, savedQuery.ID, 1).WillReturnRows(
					pool.NewRows(rowColumns).AddRow(rowValues...).RowError(0, errDatabaseUnavailable),
				)
			},
			expected: expected{errContains: "collecting saved query: database unavailable"},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			store, pool := newTestStore(t)
			testCase.setupMocks(pool)

			actualSavedQuery, actualAccess, err := store.GetSavedQuery(ctx, savedQuery.ID, actorUserID)

			assert.Equal(t, testCase.expected.savedQuery, actualSavedQuery)
			assert.Equal(t, testCase.expected.access, actualAccess)
			assertError(t, err, testCase.expected.err, testCase.expected.errContains)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_GetSavedQueriesByExtensionID(t *testing.T) {
	type expected struct {
		savedQueries []services.SavedQuery
		errContains  string
	}

	type testData struct {
		name       string
		setupMocks func(pool pgxmock.PgxPoolIface)
		expected   expected
	}

	var (
		ctx               = context.Background()
		extensionQuery    = newSavedQueryFixtures().extensionQuery
		schemaExtensionID = *extensionQuery.SchemaExtensionID
	)

	tt := []testData{
		{
			name: "Success: every query for the extension is returned",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetSavedQueriesByExtensionIDSQL).WithArgs(schemaExtensionID).WillReturnRows(
					pool.NewRows(savedQueryColumnNames).AddRow(savedQueryRowValues(extensionQuery)...),
				)
			},
			expected: expected{savedQueries: []services.SavedQuery{extensionQuery}},
		},
		{
			name: "Success: extension without queries returns an empty list",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetSavedQueriesByExtensionIDSQL).WithArgs(schemaExtensionID).WillReturnRows(
					pool.NewRows(savedQueryColumnNames),
				)
			},
			expected: expected{savedQueries: []services.SavedQuery{}},
		},
		{
			name: "Error: database query failure is wrapped",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetSavedQueriesByExtensionIDSQL).WithArgs(schemaExtensionID).WillReturnError(errDatabaseUnavailable)
			},
			expected: expected{errContains: "querying saved queries for extension 7: database unavailable"},
		},
		{
			name: "Error: row collection failure is wrapped",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedGetSavedQueriesByExtensionIDSQL).WithArgs(schemaExtensionID).WillReturnRows(
					pool.NewRows(savedQueryColumnNames).AddRow(savedQueryRowValues(extensionQuery)...).RowError(0, errDatabaseUnavailable),
				)
			},
			expected: expected{errContains: "collecting saved queries for extension 7: database unavailable"},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			store, pool := newTestStore(t)
			testCase.setupMocks(pool)

			savedQueries, err := store.GetSavedQueriesByExtensionID(ctx, schemaExtensionID)

			assert.Equal(t, testCase.expected.savedQueries, savedQueries)
			assertError(t, err, nil, testCase.expected.errContains)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_CreateSavedQuery(t *testing.T) {
	type expected struct {
		savedQuery  services.SavedQuery
		err         error
		errContains string
	}

	type testData struct {
		name       string
		setupMocks func(pool pgxmock.PgxPoolIface)
		expected   expected
	}

	var (
		ctx            = context.Background()
		extensionQuery = newSavedQueryFixtures().extensionQuery
		insertArgs     = []any{
			extensionQuery.UserID,
			extensionQuery.Name,
			extensionQuery.Query,
			extensionQuery.Description,
			extensionQuery.Category,
			extensionQuery.SchemaExtensionID,
			extensionQuery.QueryKey,
		}
	)

	tt := []testData{
		{
			name: "Success: created query is returned",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateSavedQuerySQL).WithArgs(insertArgs...).WillReturnRows(
					pool.NewRows(savedQueryColumnNames).AddRow(savedQueryRowValues(extensionQuery)...),
				)
			},
			expected: expected{savedQuery: extensionQuery},
		},
		{
			name: "Error: unique violation maps to domain sentinel",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateSavedQuerySQL).WithArgs(insertArgs...).WillReturnError(&pgconn.PgError{Code: "23505"})
			},
			expected: expected{err: services.ErrSavedQueryAlreadyExists},
		},
		{
			name: "Error: database query failure is wrapped",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateSavedQuerySQL).WithArgs(insertArgs...).WillReturnError(errDatabaseUnavailable)
			},
			expected: expected{errContains: "creating saved query: database unavailable"},
		},
		{
			name: "Error: row collection failure is wrapped",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateSavedQuerySQL).WithArgs(insertArgs...).WillReturnRows(
					pool.NewRows(savedQueryColumnNames).AddRow(savedQueryRowValues(extensionQuery)...).RowError(0, errDatabaseUnavailable),
				)
			},
			expected: expected{errContains: "collecting created saved query: database unavailable"},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			store, pool := newTestStore(t)
			testCase.setupMocks(pool)

			savedQuery, err := store.CreateSavedQuery(
				ctx,
				extensionQuery.UserID,
				extensionQuery.Name,
				extensionQuery.Query,
				extensionQuery.Description,
				extensionQuery.SchemaExtensionID,
				extensionQuery.QueryKey,
				extensionQuery.Category,
			)

			assert.Equal(t, testCase.expected.savedQuery, savedQuery)
			assertError(t, err, testCase.expected.err, testCase.expected.errContains)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_UpdateSavedQuery(t *testing.T) {
	type expected struct {
		savedQuery  services.SavedQuery
		err         error
		errContains string
	}

	type testData struct {
		name       string
		setupMocks func(pool pgxmock.PgxPoolIface)
		expected   expected
	}

	var (
		ctx        = context.Background()
		userQuery  = newSavedQueryFixtures().userQuery
		updateArgs = []any{
			userQuery.Name,
			userQuery.Query,
			userQuery.Description,
			userQuery.Category,
			userQuery.ID,
		}
	)

	tt := []testData{
		{
			name: "Success: updated query is returned",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedUpdateSavedQuerySQL).WithArgs(updateArgs...).WillReturnRows(
					pool.NewRows(savedQueryColumnNames).AddRow(savedQueryRowValues(userQuery)...),
				)
			},
			expected: expected{savedQuery: userQuery},
		},
		{
			name: "Error: missing query maps to domain sentinel",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedUpdateSavedQuerySQL).WithArgs(updateArgs...).WillReturnRows(pool.NewRows(savedQueryColumnNames))
			},
			expected: expected{err: services.ErrSavedQueryNotFound},
		},
		{
			name: "Error: unique violation maps to domain sentinel",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedUpdateSavedQuerySQL).WithArgs(updateArgs...).WillReturnError(&pgconn.PgError{Code: "23505"})
			},
			expected: expected{err: services.ErrSavedQueryAlreadyExists},
		},
		{
			name: "Error: database query failure is wrapped",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedUpdateSavedQuerySQL).WithArgs(updateArgs...).WillReturnError(errDatabaseUnavailable)
			},
			expected: expected{errContains: "updating saved query: database unavailable"},
		},
		{
			name: "Error: row collection failure is wrapped",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedUpdateSavedQuerySQL).WithArgs(updateArgs...).WillReturnRows(
					pool.NewRows(savedQueryColumnNames).AddRow(savedQueryRowValues(userQuery)...).RowError(0, errDatabaseUnavailable),
				)
			},
			expected: expected{errContains: "collecting updated saved query: database unavailable"},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			store, pool := newTestStore(t)
			testCase.setupMocks(pool)

			savedQuery, err := store.UpdateSavedQuery(ctx, userQuery.ID, userQuery.Name, userQuery.Query, userQuery.Description, userQuery.Category)

			assert.Equal(t, testCase.expected.savedQuery, savedQuery)
			assertError(t, err, testCase.expected.err, testCase.expected.errContains)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_DeleteSavedQuery(t *testing.T) {
	type expected struct {
		err         error
		errContains string
	}

	type testData struct {
		name       string
		setupMocks func(pool pgxmock.PgxPoolIface)
		expected   expected
	}

	var (
		ctx          = context.Background()
		savedQueryID = int64(41)
	)

	tt := []testData{
		{
			name: "Success: query is deleted",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeleteSavedQuerySQL).WithArgs(savedQueryID).WillReturnResult(pgxmock.NewResult("DELETE", 1))
			},
		},
		{
			name: "Error: missing query maps to domain sentinel",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeleteSavedQuerySQL).WithArgs(savedQueryID).WillReturnResult(pgxmock.NewResult("DELETE", 0))
			},
			expected: expected{err: services.ErrSavedQueryNotFound},
		},
		{
			name: "Error: database exec failure is wrapped",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeleteSavedQuerySQL).WithArgs(savedQueryID).WillReturnError(errDatabaseUnavailable)
			},
			expected: expected{errContains: "deleting saved query 41: database unavailable"},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			store, pool := newTestStore(t)
			testCase.setupMocks(pool)

			err := store.DeleteSavedQuery(ctx, savedQueryID)

			assertError(t, err, testCase.expected.err, testCase.expected.errContains)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}
