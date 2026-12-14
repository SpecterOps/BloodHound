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
	"errors"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/packages/go/pgerrors"
	"github.com/specterops/bloodhound/server/savedqueries/internal/services"
)

const savedQueryAlias = "sq"

// savedQueryColumns are the saved_queries columns read into a savedQueryRow, in select order.
var savedQueryColumns = []string{
	"id",
	"user_id",
	"name",
	"query",
	"description",
	"category",
	"schema_extension_id",
	"query_key",
	"created_at",
	"updated_at",
}

type savedQueryRow struct {
	ID                int64          `db:"id"`
	UserID            sql.NullString `db:"user_id"`
	Name              sql.NullString `db:"name"`
	Query             sql.NullString `db:"query"`
	Description       sql.NullString `db:"description"`
	Category          sql.NullString `db:"category"`
	SchemaExtensionID *int32         `db:"schema_extension_id"`
	QueryKey          *string        `db:"query_key"`
	CreatedAt         sql.NullTime   `db:"created_at"`
	UpdatedAt         sql.NullTime   `db:"updated_at"`
}

type savedQueryAccessRow struct {
	savedQueryRow
	PublicOrShared bool `db:"public_or_shared"`
}

func toSavedQuery(row savedQueryRow) services.SavedQuery {
	return services.SavedQuery{
		ID:                row.ID,
		UserID:            row.UserID.String,
		Name:              row.Name.String,
		Query:             row.Query.String,
		Description:       row.Description.String,
		Category:          row.Category.String,
		SchemaExtensionID: row.SchemaExtensionID,
		QueryKey:          row.QueryKey,
		CreatedAt:         row.CreatedAt.Time,
		UpdatedAt:         row.UpdatedAt.Time,
	}
}

// qualifiedSavedQueryColumns returns savedQueryColumns prefixed with the saved_queries alias.
func qualifiedSavedQueryColumns() []string {
	var columns = make([]string, 0, len(savedQueryColumns))

	for _, column := range savedQueryColumns {
		columns = append(columns, savedQueryAlias+"."+column)
	}

	return columns
}

// mapSavedQueryWriteError turns a unique violation into the domain sentinel and wraps anything else.
func mapSavedQueryWriteError(err error, action string) error {
	if pgerrors.IsUniqueViolation(err) {
		return fmt.Errorf("%s: %w", action, services.ErrSavedQueryAlreadyExists)
	}

	return fmt.Errorf("%s: %w", action, err)
}

func (s *Store) GetSavedQuery(ctx context.Context, savedQueryID int64, actorUserID string) (services.SavedQuery, services.SavedQueryAccess, error) {
	var (
		queryBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		rows         pgx.Rows
		row          savedQueryAccessRow
		err          error
	)

	publicOrSharedExpression := fmt.Sprintf(
		"EXISTS (SELECT 1 FROM %s sqp WHERE sqp.query_id = sq.id AND (sqp.public = TRUE OR sqp.shared_to_user_id = %s)) AS public_or_shared",
		tableSavedQueriesPermissions,
		queryBuilder.Var(actorUserID),
	)
	queryBuilder.Select(append(qualifiedSavedQueryColumns(), publicOrSharedExpression)...).
		From(tableSavedQueries + " " + savedQueryAlias).
		Where(queryBuilder.Equal("sq.id", savedQueryID)).
		Limit(1)

	query, args := queryBuilder.Build()
	rows, err = s.database.Query(ctx, query, args...)
	if err != nil {
		return services.SavedQuery{}, services.SavedQueryAccess{}, fmt.Errorf("querying saved query: %w", err)
	}

	row, err = pgx.CollectOneRow(rows, pgx.RowToStructByName[savedQueryAccessRow])
	if errors.Is(err, pgx.ErrNoRows) {
		return services.SavedQuery{}, services.SavedQueryAccess{}, services.ErrSavedQueryNotFound
	}
	if err != nil {
		return services.SavedQuery{}, services.SavedQueryAccess{}, fmt.Errorf("collecting saved query: %w", err)
	}

	return toSavedQuery(row.savedQueryRow), services.SavedQueryAccess{PublicOrShared: row.PublicOrShared}, nil
}

// GetSavedQueriesByExtensionID returns every saved query provided by the given schema extension,
// ordered by id, regardless of owner or permissions.
func (s *Store) GetSavedQueriesByExtensionID(ctx context.Context, schemaExtensionID int32) ([]services.SavedQuery, error) {
	var (
		selectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		savedQueries  []services.SavedQuery
	)

	selectBuilder.Select(savedQueryColumns...).
		From(tableSavedQueries).
		Where(selectBuilder.Equal("schema_extension_id", schemaExtensionID)).
		OrderBy("id")

	sqlQuery, args := selectBuilder.Build()
	rows, err := s.database.Query(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("querying saved queries for extension %d: %w", schemaExtensionID, err)
	}

	savedQueryRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[savedQueryRow])
	if err != nil {
		return nil, fmt.Errorf("collecting saved queries for extension %d: %w", schemaExtensionID, err)
	}

	savedQueries = make([]services.SavedQuery, 0, len(savedQueryRows))
	for _, row := range savedQueryRows {
		savedQueries = append(savedQueries, toSavedQuery(row))
	}

	return savedQueries, nil
}

// CreateSavedQuery inserts a saved query. Extension-provided queries pass the nil UUID as userID
// along with their schemaExtensionID and queryKey; user queries pass nil for both.
func (s *Store) CreateSavedQuery(ctx context.Context, userID string, name string, query string, description string, schemaExtensionID *int32, queryKey *string, category string) (services.SavedQuery, error) {
	var insertBuilder = sqlbuilder.PostgreSQL.NewInsertBuilder()

	insertBuilder.InsertInto(tableSavedQueries).
		Cols("user_id", "name", "query", "description", "category", "schema_extension_id", "query_key", "created_at", "updated_at").
		Values(userID, name, query, description, category, schemaExtensionID, queryKey, sqlbuilder.Raw("NOW()"), sqlbuilder.Raw("NOW()")).
		Returning(savedQueryColumns...)

	sqlQuery, args := insertBuilder.Build()
	rows, err := s.database.Query(ctx, sqlQuery, args...)
	if err != nil {
		return services.SavedQuery{}, mapSavedQueryWriteError(err, "creating saved query")
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[savedQueryRow])
	if err != nil {
		return services.SavedQuery{}, mapSavedQueryWriteError(err, "collecting created saved query")
	}

	return toSavedQuery(row), nil
}

// UpdateSavedQuery sets the name, query, description and category of an existing saved query and
// sets updated_at to now. The owner, extension, query key and created_at are left unchanged.
// It returns ErrSavedQueryNotFound when no saved query has that ID.
func (s *Store) UpdateSavedQuery(ctx context.Context, savedQueryID int64, name string, query string, description string, category string) (services.SavedQuery, error) {
	var updateBuilder = sqlbuilder.PostgreSQL.NewUpdateBuilder()

	updateBuilder.Update(tableSavedQueries).
		Set(
			updateBuilder.Assign("name", name),
			updateBuilder.Assign("query", query),
			updateBuilder.Assign("description", description),
			updateBuilder.Assign("category", category),
			"updated_at = NOW()",
		).
		Where(updateBuilder.Equal("id", savedQueryID)).
		Returning(savedQueryColumns...)

	sqlQuery, args := updateBuilder.Build()
	rows, err := s.database.Query(ctx, sqlQuery, args...)
	if err != nil {
		return services.SavedQuery{}, mapSavedQueryWriteError(err, "updating saved query")
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[savedQueryRow])
	if errors.Is(err, pgx.ErrNoRows) {
		return services.SavedQuery{}, services.ErrSavedQueryNotFound
	}
	if err != nil {
		return services.SavedQuery{}, mapSavedQueryWriteError(err, "collecting updated saved query")
	}

	return toSavedQuery(row), nil
}

// DeleteSavedQuery deletes a saved query; its permissions are removed by the foreign key cascade.
// It returns ErrSavedQueryNotFound when no saved query has that ID.
func (s *Store) DeleteSavedQuery(ctx context.Context, savedQueryID int64) error {
	var deleteBuilder = sqlbuilder.PostgreSQL.NewDeleteBuilder()

	deleteBuilder.DeleteFrom(tableSavedQueries).Where(deleteBuilder.Equal("id", savedQueryID))

	sqlQuery, args := deleteBuilder.Build()
	commandTag, err := s.database.Exec(ctx, sqlQuery, args...)
	if err != nil {
		return fmt.Errorf("deleting saved query %d: %w", savedQueryID, err)
	}

	if commandTag.RowsAffected() == 0 {
		return services.ErrSavedQueryNotFound
	}

	return nil
}
