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
package appdb

import (
	"context"
	"errors"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/params/sql"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
)

const (
	tableSchemaRelationshipKinds                         = "schema_relationship_kinds"
	graphSchemaRelationshipKindConstraintUniqueKindID    = "schema_edge_kinds_kind_id_key"
	graphSchemaRelationshipKindConstraintExtensionIDFKey = "schema_edge_kinds_schema_extension_id_fkey"
)

// todo: read and join on schema_extension_id to pull in extension fields?
type relationshipKindRow struct {
	ID            int32     `db:"id"`
	KindID        int32     `db:"kind_id"`
	Name          string    `db:"name"`
	Description   string    `db:"description"`
	IsTraversable bool      `db:"is_traversable"`
	CreatedAt     null.Time `db:"created_at"`
	UpdatedAt     null.Time `db:"updated_at"`

	SchemaExtensionID int32 `db:"schema_extension_id"`
}

// toRelationshipKind maps the persisted relationship fields to the service model.
func toRelationshipKind(row relationshipKindRow) services.RelationshipKind {
	return services.RelationshipKind{
		ID:                row.ID,
		SchemaExtensionID: row.SchemaExtensionID,
		KindID:            row.KindID,
		Name:              row.Name,
		Description:       row.Description,
		IsTraversable:     row.IsTraversable,
		CreatedAt:         row.CreatedAt.ValueOrZero(),
		UpdatedAt:         row.UpdatedAt.ValueOrZero(),
	}
}

// GetRelationshipKind reads one row from schema_relationship_kinds
func (s *Store) GetRelationshipKind(ctx context.Context, id int32) (services.RelationshipKind, error) {
	selectBuilder := sqlbuilder.PostgreSQL.NewSelectBuilder()

	query, args := selectBuilder.Select(
		"rk.id",
		"rk.schema_extension_id",
		"rk.kind_id",
		"k.name",
		"rk.description",
		"rk.is_traversable",
		"rk.created_at",
		"rk.updated_at",
	).
		From(selectBuilder.As(tableSchemaRelationshipKinds, "rk")).
		Join(selectBuilder.As(tableKind, "k"), "rk.kind_id = k.id").
		Where(selectBuilder.Equal("rk.id", id)).
		Build()

	if rows, err := s.db.Query(ctx, query, args...); err != nil {
		return services.RelationshipKind{}, fmt.Errorf("fetching relationship kind: %w", err)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[relationshipKindRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.RelationshipKind{}, services.ErrRelationshipKindNotFound
	} else if err != nil {
		return services.RelationshipKind{}, fmt.Errorf("reading rows: %w", err)
	} else {
		return toRelationshipKind(row), nil
	}
}

// checkRelationshipKindError translates recognized relationship kind constraints.
func checkRelationshipKindError(err error, name string) error {
	var postgresError *pgconn.PgError

	if errors.As(err, &postgresError) {
		switch {
		case postgresError.Code == PostgresUniqueViolationCode && postgresError.ConstraintName == graphSchemaRelationshipKindConstraintUniqueKindID:
			return fmt.Errorf("%w: %s", services.ErrDuplicateSchemaRelationshipKindName, name)
		case postgresError.Code == PostgresForeignKeyViolationCode && postgresError.ConstraintName == graphSchemaRelationshipKindConstraintExtensionIDFKey:
			return fmt.Errorf("%w: %w", services.ErrExtensionNotFound, err)
		}
	}

	return err
}

// CreateGraphSchemaRelationshipKind creates a relationship kind and its DAWGS kind if needed.
// Callers must refresh the DAWGS kind map after creating a kind.
func (s *Store) CreateGraphSchemaRelationshipKind(ctx context.Context, extensionID int32, relationshipKind services.RelationshipKindInput) (services.RelationshipKind, error) {
	var (
		kindSelectBuilder   = sqlbuilder.PostgreSQL.NewSelectBuilder()
		insertBuilder       = sqlbuilder.PostgreSQL.NewInsertBuilder()
		insertSelectBuilder = insertBuilder.Select("dk.id")
		selectBuilder       = sqlbuilder.PostgreSQL.NewSelectBuilder()
	)

	kindSelectBuilder.Select("id", "name")
	kindSelectBuilder.From("upsert_kind(" + kindSelectBuilder.Var(relationshipKind.Name) + ")")

	insertBuilder.InsertInto(tableSchemaRelationshipKinds)
	insertBuilder.Cols("kind_id", "schema_extension_id", "description", "is_traversable")
	insertSelectBuilder.SelectMore(
		insertSelectBuilder.Var(extensionID),
		insertSelectBuilder.Var(relationshipKind.Description),
		insertSelectBuilder.Var(relationshipKind.IsTraversable),
	)
	insertSelectBuilder.From(insertSelectBuilder.As("dawgs_kind", "dk"))
	insertBuilder.Returning(
		"id", "kind_id", "schema_extension_id", "description", "is_traversable",
		"created_at", "updated_at",
	)

	selectBuilder.With(sqlbuilder.PostgreSQL.NewCTEBuilder().With(
		sqlbuilder.PostgreSQL.NewCTEQueryBuilder().Table("dawgs_kind", "id", "name").As(kindSelectBuilder),
		sqlbuilder.PostgreSQL.NewCTEQueryBuilder().Table("inserted_relationship_kind").As(insertBuilder),
	))
	selectBuilder.Select(
		"irk.id", "irk.kind_id", "dk.name", "irk.description", "irk.is_traversable",
		"irk.created_at", "irk.updated_at", "irk.schema_extension_id",
	)
	selectBuilder.From(selectBuilder.As("inserted_relationship_kind", "irk"))
	selectBuilder.Join(selectBuilder.As("dawgs_kind", "dk"), "irk.kind_id = dk.id")

	sqlQuery, args := selectBuilder.Build()

	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.RelationshipKind{}, checkRelationshipKindError(fmt.Errorf("creating relationship kind: %w", err), relationshipKind.Name)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[relationshipKindRow]); err != nil {
		return services.RelationshipKind{}, checkRelationshipKindError(fmt.Errorf("creating relationship kind: %w", err), relationshipKind.Name)
	} else {
		return toRelationshipKind(row), nil
	}
}

// GetGraphSchemaRelationshipKinds returns matching relationship kinds and their total count.
func (s *Store) GetGraphSchemaRelationshipKinds(ctx context.Context, filters params.Filters, sort params.SortItems, skip, limit int) ([]services.RelationshipKind, int, error) {
	var (
		selectBuilder     = sqlbuilder.PostgreSQL.NewSelectBuilder()
		countBuilder      = sqlbuilder.PostgreSQL.NewSelectBuilder()
		kindRows          []relationshipKindRow
		relationshipKinds = make([]services.RelationshipKind, 0)
		totalRowCount     int
		columnAliases     = map[string]string{
			"schema_extension_id": "rk.schema_extension_id",
			"id":                  "rk.id",
			"kind_id":             "rk.kind_id",
			"name":                "k.name",
			"description":         "rk.description",
			"is_traversable":      "rk.is_traversable",
			"created_at":          "rk.created_at",
			"updated_at":          "rk.updated_at",
		}
	)

	selectBuilder.Select(
		"rk.id", "rk.kind_id", "k.name", "rk.schema_extension_id", "rk.description",
		"rk.is_traversable", "rk.created_at", "rk.updated_at",
	)
	selectBuilder.From(selectBuilder.As(tableSchemaRelationshipKinds, "rk"))
	selectBuilder.Join(selectBuilder.As(tableKind, "k"), "rk.kind_id = k.id")

	countBuilder.Select("COUNT(*)")
	countBuilder.From(countBuilder.As(tableSchemaRelationshipKinds, "rk"))
	countBuilder.Join(countBuilder.As(tableKind, "k"), "rk.kind_id = k.id")

	// Order by id when the caller requests no sort, so results are deterministic.
	if len(sort) == 0 {
		sort = append(sort, params.SortItem{Field: "id", Direction: params.Ascending})
	}

	if err := sql.BuildParams(
		sql.BuilderInput{Filters: filters, Sort: sort, Skip: skip, Limit: limit},
		sql.BuilderOutput{SelectBuilder: selectBuilder, CountBuilder: countBuilder},
		sql.BuilderOptions{ColumnAliases: columnAliases},
	); err != nil {
		return relationshipKinds, 0, err
	}

	query, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, query, args...); err != nil {
		return relationshipKinds, 0, fmt.Errorf("fetching relationship kinds: %w", err)
	} else if kindRows, err = pgx.CollectRows(rows, pgx.RowToStructByName[relationshipKindRow]); err != nil {
		return relationshipKinds, 0, fmt.Errorf("reading relationship kinds: %w", err)
	}

	if limit > 0 || skip > 0 {
		countQuery, countArgs := countBuilder.Build()
		if rows, err := s.db.Query(ctx, countQuery, countArgs...); err != nil {
			return relationshipKinds, 0, fmt.Errorf("counting relationship kinds: %w", err)
		} else if totalRowCount, err = pgx.CollectOneRow(rows, pgx.RowTo[int]); err != nil {
			return relationshipKinds, 0, fmt.Errorf("reading relationship kind count: %w", err)
		}
	} else {
		totalRowCount = len(kindRows)
	}

	for _, row := range kindRows {
		relationshipKinds = append(relationshipKinds, toRelationshipKind(row))
	}

	return relationshipKinds, totalRowCount, nil
}

// GetGraphSchemaRelationshipKindsByExtensionId returns relationship kinds owned by an extension.
func (s *Store) GetGraphSchemaRelationshipKindsByExtensionId(ctx context.Context, extensionID int32) ([]services.RelationshipKind, error) {
	relationshipKinds, _, err := s.GetGraphSchemaRelationshipKinds(ctx, params.Filters{
		"schema_extension_id": {{Operator: params.Equals, Value: fmt.Sprintf("%d", extensionID), SetOperator: params.FilterAnd}},
	}, params.SortItems{}, 0, 0)
	return relationshipKinds, err
}

// GetTraversableRelationshipKindsByExtensionID returns traversable kinds owned by an extension.
func (s *Store) GetTraversableRelationshipKindsByExtensionID(ctx context.Context, extensionID int32) ([]services.RelationshipKind, error) {
	relationshipKinds, _, err := s.GetGraphSchemaRelationshipKinds(ctx, params.Filters{
		"schema_extension_id": {{Operator: params.Equals, Value: fmt.Sprintf("%d", extensionID), SetOperator: params.FilterAnd}},
		"is_traversable":      {{Operator: params.Equals, Value: "true", SetOperator: params.FilterAnd}},
	}, params.SortItems{}, 0, 0)
	return relationshipKinds, err
}

// UpdateGraphSchemaRelationshipKind updates a relationship kind's mutable fields.
func (s *Store) UpdateGraphSchemaRelationshipKind(ctx context.Context, relationshipKind services.RelationshipKind) (services.RelationshipKind, error) {
	updateBuilder := sqlbuilder.PostgreSQL.NewUpdateBuilder()
	updateBuilder.Update(tableSchemaRelationshipKinds + " AS rk")
	updateBuilder.Set(
		updateBuilder.Assign("schema_extension_id", relationshipKind.SchemaExtensionID),
		updateBuilder.Assign("description", relationshipKind.Description),
		updateBuilder.Assign("is_traversable", relationshipKind.IsTraversable),
		updateBuilder.Assign("updated_at", sqlbuilder.Raw("NOW()")),
	)
	updateBuilder.From(tableKind + " AS k")
	updateBuilder.Where(updateBuilder.Equal("rk.id", relationshipKind.ID), "rk.kind_id = k.id")
	updateBuilder.Returning(
		"rk.id", "rk.kind_id", "k.name", "rk.schema_extension_id", "rk.description",
		"rk.is_traversable", "rk.created_at", "rk.updated_at",
	)
	sqlQuery, args := updateBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.RelationshipKind{}, checkRelationshipKindError(err, relationshipKind.Name)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[relationshipKindRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.RelationshipKind{}, services.ErrRelationshipKindNotFound
	} else if err != nil {
		return services.RelationshipKind{}, checkRelationshipKindError(err, relationshipKind.Name)
	} else {
		return toRelationshipKind(row), nil
	}
}

// DeleteGraphSchemaRelationshipKind deletes a relationship kind by ID.
func (s *Store) DeleteGraphSchemaRelationshipKind(ctx context.Context, relationshipKindID int32) error {
	deleteBuilder := sqlbuilder.PostgreSQL.NewDeleteBuilder()
	deleteBuilder.DeleteFrom(tableSchemaRelationshipKinds)
	deleteBuilder.Where(deleteBuilder.Equal("id", relationshipKindID))

	sqlQuery, args := deleteBuilder.Build()
	if commandTag, err := s.db.Exec(ctx, sqlQuery, args...); err != nil {
		return fmt.Errorf("deleting relationship kind: %w", err)
	} else if commandTag.RowsAffected() == 0 {
		return services.ErrRelationshipKindNotFound
	}

	return nil
}
