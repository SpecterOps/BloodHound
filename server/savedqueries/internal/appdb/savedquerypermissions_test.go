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
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"
	"github.com/specterops/bloodhound/server/savedqueries/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const expectedCreateSavedQueryPermissionToPublicSQL = `WITH deleted_shares AS (DELETE FROM saved_queries_permissions WHERE query_id = $1 AND public = $2) INSERT INTO saved_queries_permissions (query_id, public) VALUES ($3, $4) RETURNING query_id, shared_to_user_id, public, created_at, updated_at`

func TestStore_CreateSavedQueryPermissionToPublic(t *testing.T) {
	type expected struct {
		permission  services.SavedQueryPermission
		err         error
		errContains string
	}

	type testData struct {
		name       string
		setupMocks func(pool pgxmock.PgxPoolIface)
		expected   expected
	}

	var (
		ctx               = context.Background()
		savedQueryID      = int64(42)
		createdAt         = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
		permissionColumns = []string{"query_id", "shared_to_user_id", "public", "created_at", "updated_at"}
		permissionArgs    = []any{savedQueryID, false, savedQueryID, true}
		permission        = services.SavedQueryPermission{
			QueryID:   savedQueryID,
			Public:    true,
			CreatedAt: createdAt,
			UpdatedAt: createdAt,
		}
		permissionRow = []any{permission.QueryID, nil, permission.Public, permission.CreatedAt, permission.UpdatedAt}
	)

	tt := []testData{
		{
			name: "Success: public permission is returned",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateSavedQueryPermissionToPublicSQL).WithArgs(permissionArgs...).WillReturnRows(
					pool.NewRows(permissionColumns).AddRow(permissionRow...),
				)
			},
			expected: expected{permission: permission},
		},
		{
			name: "Error: missing saved query maps to domain sentinel",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateSavedQueryPermissionToPublicSQL).WithArgs(permissionArgs...).WillReturnError(&pgconn.PgError{Code: "23503"})
			},
			expected: expected{err: services.ErrSavedQueryNotFound},
		},
		{
			name: "Error: database query failure is wrapped",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateSavedQueryPermissionToPublicSQL).WithArgs(permissionArgs...).WillReturnError(errDatabaseUnavailable)
			},
			expected: expected{errContains: "making saved query 42 public: database unavailable"},
		},
		{
			name: "Error: row collection failure is wrapped",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedCreateSavedQueryPermissionToPublicSQL).WithArgs(permissionArgs...).WillReturnRows(
					pool.NewRows(permissionColumns).AddRow(permissionRow...).RowError(0, errDatabaseUnavailable),
				)
			},
			expected: expected{errContains: "making saved query 42 public: database unavailable"},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			store, pool := newTestStore(t)
			testCase.setupMocks(pool)

			actualPermission, err := store.CreateSavedQueryPermissionToPublic(ctx, savedQueryID)

			assert.Equal(t, testCase.expected.permission, actualPermission)
			assertError(t, err, testCase.expected.err, testCase.expected.errContains)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}
