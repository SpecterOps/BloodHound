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

package appdb

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/packages/go/pgerrors"
	"github.com/specterops/bloodhound/server/savedqueries/internal/services"
)

var savedQueryPermissionColumns = []string{
	"query_id",
	"shared_to_user_id",
	"public",
	"created_at",
	"updated_at",
}

type savedQueryPermissionRow struct {
	QueryID        int64        `db:"query_id"`
	SharedToUserID *string      `db:"shared_to_user_id"`
	Public         bool         `db:"public"`
	CreatedAt      sql.NullTime `db:"created_at"`
	UpdatedAt      sql.NullTime `db:"updated_at"`
}

func toSavedQueryPermission(row savedQueryPermissionRow) services.SavedQueryPermission {
	return services.SavedQueryPermission{
		QueryID:        row.QueryID,
		SharedToUserID: row.SharedToUserID,
		Public:         row.Public,
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
	}
}

// CreateSavedQueryPermissionToPublic makes a saved query readable by every user. In the same
// statement it removes the query's per-user shares, since a public query supersedes them.
// It returns ErrSavedQueryNotFound when no saved query has that ID.
func (s *Store) CreateSavedQueryPermissionToPublic(ctx context.Context, queryID int64) (services.SavedQueryPermission, error) {
	var (
		deleteBuilder = sqlbuilder.PostgreSQL.NewDeleteBuilder()
		insertBuilder = sqlbuilder.PostgreSQL.NewInsertBuilder()
	)

	deleteBuilder.DeleteFrom(tableSavedQueriesPermissions).
		Where(deleteBuilder.Equal("query_id", queryID), deleteBuilder.Equal("public", false))

	insertBuilder.InsertInto(tableSavedQueriesPermissions).
		Cols("query_id", "public").
		Values(queryID, true).
		Returning(savedQueryPermissionColumns...)

	sqlQuery, args := sqlbuilder.WithFlavor(
		sqlbuilder.Buildf("WITH deleted_shares AS (%v) %v", deleteBuilder, insertBuilder),
		sqlbuilder.PostgreSQL,
	).Build()

	rows, err := s.database.Query(ctx, sqlQuery, args...)
	if err != nil {
		return services.SavedQueryPermission{}, mapSavedQueryPermissionWriteError(err, queryID)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[savedQueryPermissionRow])
	if err != nil {
		return services.SavedQueryPermission{}, mapSavedQueryPermissionWriteError(err, queryID)
	}

	return toSavedQueryPermission(row), nil
}

// mapSavedQueryPermissionWriteError turns a missing saved query into the domain sentinel and wraps anything else.
func mapSavedQueryPermissionWriteError(err error, queryID int64) error {
	if pgerrors.IsForeignKeyViolation(err) {
		return services.ErrSavedQueryNotFound
	}

	return fmt.Errorf("making saved query %d public: %w", queryID, err)
}
