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
	"time"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/params/sql"
	"github.com/specterops/bloodhound/packages/go/pgerrors"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/specterops/dawgs/graph"
)

const (
	tableSchemaFindings               = "schema_findings"
	schemaFindingConstraintUniqueName = "schema_findings_name_key"
)

var findingReturnFields = []string{
	"id",
	"type",
	"schema_extension_id",
	"kind_id",
	"environment_id",
	"name",
	"display_name",
	"pz_display_name",
	"created_at",
}

type findingRow struct {
	ID                int32                `db:"id"`
	Type              services.FindingType `db:"type"`
	SchemaExtensionID int32                `db:"schema_extension_id"`
	KindID            int32                `db:"kind_id"`
	EnvironmentID     int32                `db:"environment_id"`
	Name              string               `db:"name"`
	DisplayName       string               `db:"display_name"`
	PZDisplayName     null.String          `db:"pz_display_name"`
	CreatedAt         time.Time            `db:"created_at"`
}

type findingListRow struct {
	findingRow
	ExtensionID          int32     `db:"extension_id"`
	ExtensionName        string    `db:"extension_name"`
	ExtensionDisplayName string    `db:"extension_display_name"`
	ExtensionVersion     string    `db:"extension_version"`
	ExtensionIsBuiltin   bool      `db:"extension_is_builtin"`
	ExtensionNamespace   string    `db:"extension_namespace"`
	ExtensionCreatedAt   time.Time `db:"extension_created_at"`
	ExtensionUpdatedAt   time.Time `db:"extension_updated_at"`
	KindName             string    `db:"kind_name"`
	Subtypes             []string  `db:"subtypes"`
}

// CreateFinding inserts a schema finding for an existing relationship kind and the named environment kind,
// registering the environment kind if needed (cross-extension findings), and returns its persisted values.
// It returns ErrRelationshipKindNotFound when no kind has the relationship kind name.
func (s *Store) CreateFinding(ctx context.Context, findingType services.FindingType, extensionID int32, relationshipKindName, environmentKindName, name, displayName, pzDisplayName string) (services.Finding, error) {
	var (
		insertBuilder       = sqlbuilder.PostgreSQL.NewInsertBuilder()
		insertSelectBuilder = insertBuilder.Select()
	)

	insertBuilder.InsertInto(tableSchemaFindings)
	insertBuilder.Cols(
		"type",
		"schema_extension_id",
		"kind_id",
		"environment_id",
		"name",
		"display_name",
		"pz_display_name",
		"created_at",
	)
	insertSelectBuilder.SelectMore(
		insertSelectBuilder.Var(findingType),
		insertSelectBuilder.Var(extensionID),
		"rk.id",
		insertSelectBuilder.Var(sqlbuilder.Build("(SELECT id FROM upsert_kind($0))", environmentKindName)),
		insertSelectBuilder.Var(name),
		insertSelectBuilder.Var(displayName),
		insertSelectBuilder.Var(sqlbuilder.Build("NULLIF($0, '')", pzDisplayName)),
		"NOW()",
	)
	insertSelectBuilder.From(insertSelectBuilder.As(tableKind, "rk"))
	insertSelectBuilder.Where(insertSelectBuilder.Equal("rk.name", relationshipKindName))
	insertBuilder.Returning(findingReturnFields...)

	sqlQuery, args := insertBuilder.Build()

	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.Finding{}, checkFindingError(fmt.Errorf("creating schema finding: %w", err), name)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[findingRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.Finding{}, fmt.Errorf("%w: %s", services.ErrRelationshipKindNotFound, relationshipKindName)
	} else if err != nil {
		return services.Finding{}, checkFindingError(fmt.Errorf("creating schema finding: %w", err), name)
	} else {
		return toFinding(row), nil
	}
}

// GetFindings retrieves schema findings with Kind, Subtypes, and Extension data populated.
// Applies filters and sorting, and returns the total count before pagination.
func (s *Store) GetFindings(ctx context.Context, filters params.Filters, sort params.SortItems, skip, limit int) ([]services.Finding, int, error) {
	var (
		selectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		countBuilder  = sqlbuilder.PostgreSQL.NewSelectBuilder()
		findingRows   []findingListRow
		findings      = make([]services.Finding, 0)
		totalRowCount int
		columnAliases = map[string]string{
			"extension_id":    "sf.schema_extension_id",
			"extension_name":  "se.name",
			"id":              "sf.id",
			"name":            "sf.name",
			"type":            "sf.type",
			"is_builtin":      "se.is_builtin",
			"kind":            "k.name",
			"display_name":    "sf.display_name",
			"pz_display_name": "sf.pz_display_name",
			"created_at":      "sf.created_at",
			"kind_id":         "sf.kind_id",
			"environment_id":  "sf.environment_id",
			"namespace":       "se.namespace",
		}
	)

	selectBuilder.Select(
		"sf.id",
		"sf.type",
		"sf.schema_extension_id",
		"sf.kind_id",
		"sf.environment_id",
		"sf.name",
		"sf.display_name",
		"sf.pz_display_name",
		"sf.created_at",
		"se.id AS extension_id",
		"se.name AS extension_name",
		"se.display_name AS extension_display_name",
		"se.version AS extension_version",
		"se.is_builtin AS extension_is_builtin",
		"se.namespace AS extension_namespace",
		"se.created_at AS extension_created_at",
		"se.updated_at AS extension_updated_at",
		"k.name AS kind_name",
		"ARRAY(SELECT sfs.subtype FROM schema_findings_subtypes AS sfs WHERE sfs.schema_finding_id = sf.id) AS subtypes",
	)
	selectBuilder.From(selectBuilder.As(tableSchemaFindings, "sf"))
	selectBuilder.Join(selectBuilder.As(tableSchemaExtensions, "se"), "sf.schema_extension_id = se.id")
	selectBuilder.Join(selectBuilder.As(tableKind, "k"), "sf.kind_id = k.id")

	countBuilder.Select("COUNT(*)")
	countBuilder.From(countBuilder.As(tableSchemaFindings, "sf"))
	countBuilder.Join(countBuilder.As(tableSchemaExtensions, "se"), "sf.schema_extension_id = se.id")
	countBuilder.Join(countBuilder.As(tableKind, "k"), "sf.kind_id = k.id")

	// Order by name when the caller requests no sort, so results are deterministic.
	if len(sort) == 0 {
		sort = append(sort, params.SortItem{Field: "name", Direction: params.Ascending})
	}

	if err := sql.BuildParams(
		sql.BuilderInput{
			Filters: filters,
			Sort:    sort,
			Skip:    skip,
			Limit:   limit,
		},
		sql.BuilderOutput{SelectBuilder: selectBuilder, CountBuilder: countBuilder},
		sql.BuilderOptions{ColumnAliases: columnAliases},
	); err != nil {
		return nil, 0, err
	}

	sqlQuery, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return nil, 0, fmt.Errorf("fetching schema findings: %w", err)
	} else if findingRows, err = pgx.CollectRows(rows, pgx.RowToStructByName[findingListRow]); err != nil {
		return nil, 0, fmt.Errorf("reading schema findings: %w", err)
	}

	if limit > 0 || skip > 0 {
		countQuery, countArgs := countBuilder.Build()
		if rows, err := s.db.Query(ctx, countQuery, countArgs...); err != nil {
			return nil, 0, fmt.Errorf("counting schema findings: %w", err)
		} else if totalRowCount, err = pgx.CollectOneRow(rows, pgx.RowTo[int]); err != nil {
			return nil, 0, fmt.Errorf("reading schema finding count: %w", err)
		}
	} else {
		totalRowCount = len(findingRows)
	}

	for _, row := range findingRows {
		findings = append(findings, services.Finding{
			ID:                row.ID,
			Type:              row.Type,
			SchemaExtensionId: row.SchemaExtensionID,
			KindId:            row.KindID,
			EnvironmentId:     row.EnvironmentID,
			Name:              row.Name,
			DisplayName:       row.DisplayName,
			PZDisplayName:     row.PZDisplayName,
			CreatedAt:         row.CreatedAt,
			Kind:              graph.StringKind(row.KindName),
			Subtypes:          row.Subtypes,
			Extension: services.Extension{
				ID:          row.ExtensionID,
				Name:        row.ExtensionName,
				DisplayName: row.ExtensionDisplayName,
				Version:     row.ExtensionVersion,
				IsBuiltin:   row.ExtensionIsBuiltin,
				Namespace:   row.ExtensionNamespace,
				CreatedAt:   row.ExtensionCreatedAt,
				UpdatedAt:   row.ExtensionUpdatedAt,
			},
		})
	}

	return findings, totalRowCount, nil
}

// GetFindingById returns the finding with the given ID, or ErrFindingNotFound if it does not exist.
// Populates Kind, Subtypes, and Extension data.
func (s *Store) GetFindingById(ctx context.Context, findingID int32) (services.Finding, error) {
	findings, _, err := s.GetFindings(ctx, params.Filters{
		"id": {{
			Operator:    params.Equals,
			Value:       fmt.Sprintf("%d", findingID),
			SetOperator: params.FilterAnd,
		}},
	}, params.SortItems{}, 0, 0)
	if err != nil {
		return services.Finding{}, err
	} else if len(findings) == 0 {
		return services.Finding{}, services.ErrFindingNotFound
	}

	return findings[0], nil
}

// GetFindingByName returns the finding with the given name, or ErrFindingNotFound if it does not exist.
// Populates Kind, Subtypes, and Extension data.
func (s *Store) GetFindingByName(ctx context.Context, name string) (services.Finding, error) {
	findings, _, err := s.GetFindings(ctx, params.Filters{
		"name": {{
			Operator:    params.Equals,
			Value:       name,
			SetOperator: params.FilterAnd,
		}},
	}, params.SortItems{}, 0, 0)
	if err != nil {
		return services.Finding{}, err
	} else if len(findings) == 0 {
		return services.Finding{}, services.ErrFindingNotFound
	}

	return findings[0], nil
}

// GetFindingsByExtensionId returns all findings owned by the given extension.
// Populates Kind, Subtypes, and Extension data.
func (s *Store) GetFindingsByExtensionId(ctx context.Context, extensionID int32) ([]services.Finding, error) {
	findings, _, err := s.GetFindings(ctx, params.Filters{
		"extension_id": {{
			Operator:    params.Equals,
			Value:       fmt.Sprintf("%d", extensionID),
			SetOperator: params.FilterAnd,
		}},
	}, params.SortItems{}, 0, 0)
	return findings, err
}

// DeleteFinding deletes a schema finding by ID.
func (s *Store) DeleteFinding(ctx context.Context, findingID int32) error {
	deleteBuilder := sqlbuilder.PostgreSQL.NewDeleteBuilder()
	deleteBuilder.DeleteFrom(tableSchemaFindings)
	deleteBuilder.Where(deleteBuilder.Equal("id", findingID))

	sqlQuery, args := deleteBuilder.Build()
	if commandTag, err := s.db.Exec(ctx, sqlQuery, args...); err != nil {
		return fmt.Errorf("deleting schema finding %d: %w", findingID, err)
	} else if commandTag.RowsAffected() == 0 {
		return services.ErrFindingNotFound
	}

	return nil
}

// UpdateFinding updates the mutable fields of a finding and returns its persisted values. The relationship kind
// must exist (ErrRelationshipKindNotFound); the environment kind is registered if needed.
func (s *Store) UpdateFinding(ctx context.Context, findingID int32, findingInput services.FindingInput) (services.Finding, error) {
	updateBuilder := sqlbuilder.PostgreSQL.NewUpdateBuilder()
	updateBuilder.Update(tableSchemaFindings)
	updateBuilder.Set(
		updateBuilder.Assign("type", findingInput.Type),
		updateBuilder.Assign("display_name", findingInput.DisplayName),
		updateBuilder.Assign("pz_display_name", findingInput.PZDisplayName.Ptr()),
		updateBuilder.Assign("kind_id", sqlbuilder.Build("(SELECT id FROM kind WHERE name = $0)", findingInput.RelationshipKindName)),
		updateBuilder.Assign("environment_id", sqlbuilder.Build("(SELECT id FROM upsert_kind($0))", findingInput.EnvironmentKindName)),
	)
	updateBuilder.Where(updateBuilder.Equal("id", findingID))
	updateBuilder.Returning(findingReturnFields...)

	sqlQuery, args := updateBuilder.Build()
	// A missing relationship kind leaves kind_id NULL, which its NOT NULL constraint rejects.
	if rows, err := s.db.Query(ctx, sqlQuery, args...); pgerrors.IsNotNullViolation(err) {
		return services.Finding{}, fmt.Errorf("%w: %s", services.ErrRelationshipKindNotFound, findingInput.RelationshipKindName)
	} else if err != nil {
		return services.Finding{}, fmt.Errorf("updating schema finding %d: %w", findingID, err)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[findingRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.Finding{}, services.ErrFindingNotFound
	} else if pgerrors.IsNotNullViolation(err) {
		return services.Finding{}, fmt.Errorf("%w: %s", services.ErrRelationshipKindNotFound, findingInput.RelationshipKindName)
	} else if err != nil {
		return services.Finding{}, fmt.Errorf("reading updated schema finding %d: %w", findingID, err)
	} else {
		return toFinding(row), nil
	}
}

func checkFindingError(err error, name string) error {
	var postgresError *pgconn.PgError

	if errors.As(err, &postgresError) &&
		postgresError.Code == PostgresUniqueViolationCode &&
		postgresError.ConstraintName == schemaFindingConstraintUniqueName {
		return fmt.Errorf("%w: %s", services.ErrDuplicateSchemaFindingName, name)
	}

	return err
}

func toFinding(row findingRow) services.Finding {
	return services.Finding{
		ID:                row.ID,
		Type:              row.Type,
		SchemaExtensionId: row.SchemaExtensionID,
		KindId:            row.KindID,
		EnvironmentId:     row.EnvironmentID,
		Name:              row.Name,
		DisplayName:       row.DisplayName,
		PZDisplayName:     row.PZDisplayName,
		CreatedAt:         row.CreatedAt,
	}
}
