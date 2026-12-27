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
	"time"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/packages/go/dbutil"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/pgerrors"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
)

const tableSchemaEnvironments = "schema_environments"
const tableSchemaEnvironmentPrincipalKinds = "schema_environments_principal_kinds"

const (
	environmentConstraintUniqueKindID    = "schema_environments_environment_kind_id_key"
	environmentConstraintExtensionIDFKey = "schema_environments_schema_extension_id_fkey"
	environmentConstraintKindIDFKey      = "schema_environments_environment_kind_id_fkey"
	environmentConstraintSourceIDFKey    = "schema_environments_source_kind_id_fkey"
)

type environmentRow struct {
	ID                         int32        `db:"id"`
	SchemaExtensionID          int32        `db:"schema_extension_id"`
	SchemaExtensionDisplayName string       `db:"schema_extension_display_name"`
	EnvironmentKindID          int32        `db:"environment_kind_id"`
	EnvironmentKindName        string       `db:"environment_kind_name"`
	EnvironmentKindDisplayName string       `db:"environment_kind_display_name"`
	SourceKindID               int32        `db:"source_kind_id"`
	CreatedAt                  time.Time    `db:"created_at"`
	UpdatedAt                  time.Time    `db:"updated_at"`
	DeletedAt                  sql.NullTime `db:"deleted_at"`
}

// toEnvironment maps an environment row to the service model.
func toEnvironment(row environmentRow) services.Environment {
	var deletedAt *time.Time
	if row.DeletedAt.Valid {
		deletedAt = &row.DeletedAt.Time
	}
	return services.Environment{
		ID:                         row.ID,
		SchemaExtensionID:          row.SchemaExtensionID,
		SchemaExtensionDisplayName: row.SchemaExtensionDisplayName,
		EnvironmentKindID:          row.EnvironmentKindID,
		EnvironmentKindName:        row.EnvironmentKindName,
		EnvironmentKindDisplayName: row.EnvironmentKindDisplayName,
		SourceKindID:               row.SourceKindID,
		CreatedAt:                  row.CreatedAt,
		UpdatedAt:                  row.UpdatedAt,
		DeletedAt:                  deletedAt,
	}
}

// ListEnvironments returns matching schema environments and their filtered total.
func (s *Store) ListEnvironments(ctx context.Context, filters params.Filters, sort params.SortItems, skip, limit int) ([]services.Environment, int, error) {
	var (
		selectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		environments  = []services.Environment{}
		rows          []environmentRow
		aliases       = map[string]string{
			"id":                  "se.id",
			"schema_extension_id": "se.schema_extension_id",
			"display_name":        "ext.display_name",
			"is_builtin":          "ext.is_builtin",
			"name":                "k.name",
			"environment_kind_id": "se.environment_kind_id",
			"source_kind":         "se.source_kind_id",
			"created_at":          "se.created_at",
			"updated_at":          "se.updated_at",
			"deleted_at":          "se.deleted_at",
		}
	)
	selectBuilder.Select("se.id", "se.schema_extension_id", "ext.display_name AS schema_extension_display_name",
		"se.environment_kind_id", "k.name AS environment_kind_name", selectBuilder.As("COALESCE(sn.display_name, '')", "environment_kind_display_name"),
		"se.source_kind_id", "se.created_at", "se.updated_at", "se.deleted_at")
	selectBuilder.From(selectBuilder.As(tableSchemaEnvironments, "se"))
	selectBuilder.Join(selectBuilder.As(tableKind, "k"), "se.environment_kind_id = k.id")
	selectBuilder.Join(selectBuilder.As(tableSchemaExtensions, "ext"), "se.schema_extension_id = ext.id")
	selectBuilder.JoinWithOption(sqlbuilder.LeftJoin, selectBuilder.As(tableSchemaNodeKinds, "sn"), "se.environment_kind_id = sn.kind_id")
	countBuilder := selectBuilder.Clone().Select("COUNT(*)")
	if err := dbutil.EntityListerApplyFilterSortPagination(ctx, selectBuilder, countBuilder,
		dbutil.FilterSortSetup{ColumnAliases: aliases, DefaultSortField: "se.id"},
		dbutil.FilterSortPaginationInput{Filters: filters, Sort: sort, Skip: skip, Limit: limit}); err != nil {
		return nil, 0, err
	}

	sqlQuery, args := selectBuilder.Build()
	if resultRows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return nil, 0, fmt.Errorf("listing schema environments: %w", err)
	} else if rows, err = pgx.CollectRows(resultRows, pgx.RowToStructByName[environmentRow]); err != nil {
		return nil, 0, fmt.Errorf("reading schema environments: %w", err)
	}
	total := len(rows)
	if skip > 0 || limit > 0 {
		countQuery, countArgs := countBuilder.Build()
		if countRows, err := s.db.Query(ctx, countQuery, countArgs...); err != nil {
			return nil, 0, fmt.Errorf("counting schema environments: %w", err)
		} else if total, err = pgx.CollectOneRow(countRows, pgx.RowTo[int]); err != nil {
			return nil, 0, fmt.Errorf("reading schema environment count: %w", err)
		}
	}
	for _, row := range rows {
		environments = append(environments, toEnvironment(row))
	}
	return environments, total, nil
}

// CreateEnvironment persists an environment for the named environment and source kinds, registering either
// kind if needed, and returns its resolved display names.
func (s *Store) CreateEnvironment(ctx context.Context, extensionID int32, environmentKindName, sourceKindName string) (services.Environment, error) {
	var (
		environmentKindBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		sourceKindBuilder      = sqlbuilder.PostgreSQL.NewSelectBuilder()
		insertBuilder          = sqlbuilder.PostgreSQL.NewInsertBuilder()
		insertSelectBuilder    = insertBuilder.Select("ek.id", "sk.id")
		selectBuilder          = sqlbuilder.PostgreSQL.NewSelectBuilder()
	)

	environmentKindBuilder.Select("id", "name")
	environmentKindBuilder.From("upsert_kind(" + environmentKindBuilder.Var(environmentKindName) + ")")
	sourceKindBuilder.Select("id", "name")
	sourceKindBuilder.From("upsert_kind(" + sourceKindBuilder.Var(sourceKindName) + ")")
	insertBuilder.InsertInto(tableSchemaEnvironments)
	insertBuilder.Cols("environment_kind_id", "source_kind_id", "schema_extension_id")
	insertSelectBuilder.SelectMore(insertSelectBuilder.Var(extensionID))
	insertSelectBuilder.From(insertSelectBuilder.As("environment_kind", "ek"), insertSelectBuilder.As("source_kind", "sk"))
	insertBuilder.Returning("id", "schema_extension_id", "environment_kind_id", "source_kind_id", "created_at", "updated_at", "deleted_at")
	selectBuilder.With(sqlbuilder.PostgreSQL.NewCTEBuilder().With(
		sqlbuilder.PostgreSQL.NewCTEQueryBuilder().Table("environment_kind", "id", "name").As(environmentKindBuilder),
		sqlbuilder.PostgreSQL.NewCTEQueryBuilder().Table("source_kind", "id", "name").As(sourceKindBuilder),
		sqlbuilder.PostgreSQL.NewCTEQueryBuilder().Table("inserted_environment").As(insertBuilder)))
	selectBuilder.Select("ie.id", "ie.schema_extension_id", "ext.display_name AS schema_extension_display_name",
		"ie.environment_kind_id", "ek.name AS environment_kind_name", "COALESCE(sn.display_name, '') AS environment_kind_display_name",
		"ie.source_kind_id", "ie.created_at", "ie.updated_at", "ie.deleted_at")
	selectBuilder.From(selectBuilder.As("inserted_environment", "ie"))
	selectBuilder.Join(selectBuilder.As("environment_kind", "ek"), "ie.environment_kind_id = ek.id")
	selectBuilder.Join(selectBuilder.As(tableSchemaExtensions, "ext"), "ie.schema_extension_id = ext.id")
	selectBuilder.JoinWithOption(sqlbuilder.LeftJoin, selectBuilder.As(tableSchemaNodeKinds, "sn"), "ie.environment_kind_id = sn.kind_id")
	sqlQuery, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.Environment{}, checkEnvironmentWriteError(fmt.Errorf("creating environment: %w", err), environmentKindName)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[environmentRow]); err != nil {
		return services.Environment{}, checkEnvironmentWriteError(fmt.Errorf("reading created environment: %w", err), environmentKindName)
	} else {
		return toEnvironment(row), nil
	}
}

// UpdateEnvironment sets an environment's source kind by name, registering the kind if needed, and returns
// its resolved fields.
func (s *Store) UpdateEnvironment(ctx context.Context, environmentID int32, sourceKindName string) (services.Environment, error) {
	var (
		sourceKindBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		updateBuilder     = sqlbuilder.PostgreSQL.NewUpdateBuilder()
		selectBuilder     = sqlbuilder.PostgreSQL.NewSelectBuilder()
	)

	sourceKindBuilder.Select("id", "name")
	sourceKindBuilder.From("upsert_kind(" + sourceKindBuilder.Var(sourceKindName) + ")")
	updateBuilder.Update(tableSchemaEnvironments)
	updateBuilder.Set(
		updateBuilder.Assign("source_kind_id", sqlbuilder.Raw("(SELECT id FROM source_kind)")),
		updateBuilder.Assign("updated_at", sqlbuilder.Raw("NOW()")),
	)
	updateBuilder.Where(updateBuilder.Equal("id", environmentID))
	updateBuilder.Returning("id", "schema_extension_id", "environment_kind_id", "source_kind_id", "created_at", "updated_at", "deleted_at")
	selectBuilder.With(sqlbuilder.PostgreSQL.NewCTEBuilder().With(
		sqlbuilder.PostgreSQL.NewCTEQueryBuilder().Table("source_kind", "id", "name").As(sourceKindBuilder),
		sqlbuilder.PostgreSQL.NewCTEQueryBuilder().Table("updated_environment").As(updateBuilder)))
	selectBuilder.Select("ue.id", "ue.schema_extension_id", "ext.display_name AS schema_extension_display_name",
		"ue.environment_kind_id", "k.name AS environment_kind_name", "COALESCE(sn.display_name, '') AS environment_kind_display_name",
		"ue.source_kind_id", "ue.created_at", "ue.updated_at", "ue.deleted_at")
	selectBuilder.From(selectBuilder.As("updated_environment", "ue"))
	selectBuilder.Join(selectBuilder.As(tableKind, "k"), "ue.environment_kind_id = k.id")
	selectBuilder.Join(selectBuilder.As(tableSchemaExtensions, "ext"), "ue.schema_extension_id = ext.id")
	selectBuilder.JoinWithOption(sqlbuilder.LeftJoin, selectBuilder.As(tableSchemaNodeKinds, "sn"), "ue.environment_kind_id = sn.kind_id")
	sqlQuery, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.Environment{}, checkEnvironmentWriteError(fmt.Errorf("updating environment: %w", err), "")
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[environmentRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.Environment{}, services.ErrEnvironmentNotFound
	} else if err != nil {
		return services.Environment{}, checkEnvironmentWriteError(fmt.Errorf("reading updated environment: %w", err), "")
	} else {
		return toEnvironment(row), nil
	}
}

// DeleteEnvironment removes an environment and cascades to its environment principal kinds.
func (s *Store) DeleteEnvironment(ctx context.Context, environmentID int32) error {
	deleteBuilder := sqlbuilder.PostgreSQL.NewDeleteBuilder()
	deleteBuilder.DeleteFrom(tableSchemaEnvironments)
	deleteBuilder.Where(deleteBuilder.Equal("id", environmentID))
	sqlQuery, args := deleteBuilder.Build()
	if commandTag, err := s.db.Exec(ctx, sqlQuery, args...); err != nil {
		return fmt.Errorf("deleting environment: %w", err)
	} else if commandTag.RowsAffected() == 0 {
		return services.ErrEnvironmentNotFound
	}
	return nil
}

type environmentPrincipalKindRow struct {
	EnvironmentID     int32     `db:"environment_id"`
	PrincipalKindID   int32     `db:"principal_kind"`
	PrincipalKindName string    `db:"principal_kind_name"`
	CreatedAt         time.Time `db:"created_at"`
}

// toEnvironmentPrincipalKind maps a principal-kind database row to the service model.
func toEnvironmentPrincipalKind(row environmentPrincipalKindRow) services.EnvironmentPrincipalKind {
	return services.EnvironmentPrincipalKind{
		EnvironmentID:     row.EnvironmentID,
		PrincipalKindID:   row.PrincipalKindID,
		PrincipalKindName: row.PrincipalKindName,
		CreatedAt:         row.CreatedAt,
	}
}

// CreatePrincipalKind sets an existing kind, by name, as a principal so analysis can identify principal nodes in the
// environment. It returns ErrPrincipalKindNotFound when no kind has that name.
func (s *Store) CreatePrincipalKind(ctx context.Context, environmentID int32, principalKindName string) (services.EnvironmentPrincipalKind, error) {
	var (
		principalKindBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		insertBuilder        = sqlbuilder.PostgreSQL.NewInsertBuilder()
		insertSelectBuilder  = insertBuilder.Select("pk.id")
		selectBuilder        = sqlbuilder.PostgreSQL.NewSelectBuilder()
	)

	principalKindBuilder.Select("id", "name")
	principalKindBuilder.From(tableKind)
	principalKindBuilder.Where(principalKindBuilder.Equal("name", principalKindName))
	insertBuilder.InsertInto(tableSchemaEnvironmentPrincipalKinds)
	insertBuilder.Cols("principal_kind", "environment_id")
	insertSelectBuilder.SelectMore(insertSelectBuilder.Var(environmentID))
	insertSelectBuilder.From(insertSelectBuilder.As("principal_kind", "pk"))
	insertBuilder.Returning("environment_id", "principal_kind", "created_at")
	selectBuilder.With(sqlbuilder.PostgreSQL.NewCTEBuilder().With(
		sqlbuilder.PostgreSQL.NewCTEQueryBuilder().Table("principal_kind", "id", "name").As(principalKindBuilder),
		sqlbuilder.PostgreSQL.NewCTEQueryBuilder().Table("inserted_principal_kind").As(insertBuilder)))
	selectBuilder.Select("ipk.environment_id", "ipk.principal_kind", "pk.name AS principal_kind_name", "ipk.created_at")
	selectBuilder.From(selectBuilder.As("inserted_principal_kind", "ipk"))
	selectBuilder.Join(selectBuilder.As("principal_kind", "pk"), "ipk.principal_kind = pk.id")
	sqlQuery, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.EnvironmentPrincipalKind{}, checkPrincipalKindWriteError(fmt.Errorf("creating environment principal kind: %w", err), principalKindName)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[environmentPrincipalKindRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.EnvironmentPrincipalKind{}, fmt.Errorf("%w: %s", services.ErrPrincipalKindNotFound, principalKindName)
	} else if err != nil {
		return services.EnvironmentPrincipalKind{}, checkPrincipalKindWriteError(fmt.Errorf("reading created environment principal kind: %w", err), principalKindName)
	} else {
		return toEnvironmentPrincipalKind(row), nil
	}
}

// GetPrincipalKindsByEnvironmentID returns the environment principal kinds, with their kind names, for the given ID.
func (s *Store) GetPrincipalKindsByEnvironmentID(ctx context.Context, environmentID int32) ([]services.EnvironmentPrincipalKind, error) {
	selectBuilder := sqlbuilder.PostgreSQL.NewSelectBuilder()
	selectBuilder.Select("epk.environment_id", "epk.principal_kind", "k.name AS principal_kind_name", "epk.created_at")
	selectBuilder.From(selectBuilder.As(tableSchemaEnvironmentPrincipalKinds, "epk"))
	selectBuilder.Join(selectBuilder.As(tableKind, "k"), "epk.principal_kind = k.id")
	selectBuilder.Where(selectBuilder.Equal("epk.environment_id", environmentID))
	sqlQuery, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return nil, fmt.Errorf("listing environment principal kinds: %w", err)
	} else if principalKindRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[environmentPrincipalKindRow]); err != nil {
		return nil, fmt.Errorf("reading environment principal kinds: %w", err)
	} else {
		principalKinds := make([]services.EnvironmentPrincipalKind, 0, len(principalKindRows))
		for _, row := range principalKindRows {
			principalKinds = append(principalKinds, toEnvironmentPrincipalKind(row))
		}
		return principalKinds, nil
	}
}

// DeletePrincipalKind removes an environment principal kind by environment and principal kind ID.
func (s *Store) DeletePrincipalKind(ctx context.Context, environmentID, principalKindID int32) error {
	deleteBuilder := sqlbuilder.PostgreSQL.NewDeleteBuilder()
	deleteBuilder.DeleteFrom(tableSchemaEnvironmentPrincipalKinds)
	deleteBuilder.Where(deleteBuilder.Equal("environment_id", environmentID), deleteBuilder.Equal("principal_kind", principalKindID))
	sqlQuery, args := deleteBuilder.Build()
	if commandTag, err := s.db.Exec(ctx, sqlQuery, args...); err != nil {
		return fmt.Errorf("deleting environment principal kind: %w", err)
	} else if commandTag.RowsAffected() == 0 {
		return services.ErrEnvironmentPrincipalKindNotFound
	}
	return nil
}

// checkPrincipalKindWriteError maps principal-kind constraints. A duplicate names the principal kind and drops the
// database error because the message reaches the uploader; the other constraints keep it.
func checkPrincipalKindWriteError(err error, principalKindName string) error {
	switch {
	case pgerrors.IsUniqueViolation(err, "schema_environments_principal_kinds_pkey"):
		return fmt.Errorf("%w: %s", services.ErrDuplicatePrincipalKind, principalKindName)
	case pgerrors.IsForeignKeyViolation(err, "schema_environments_principal_kinds_environment_id_fkey"):
		return fmt.Errorf("%w: %w", services.ErrEnvironmentNotFound, err)
	case pgerrors.IsForeignKeyViolation(err, "schema_environments_principal_kinds_principal_kind_fkey"):
		return fmt.Errorf("%w: %w", services.ErrPrincipalKindNotFound, err)
	default:
		return err
	}
}

// checkEnvironmentWriteError translates environment constraints. A duplicate names the environment kind and drops
// the driver error because the message reaches the uploader; the other constraints keep it.
func checkEnvironmentWriteError(err error, environmentKindName string) error {
	switch {
	case pgerrors.IsUniqueViolation(err, environmentConstraintUniqueKindID):
		return fmt.Errorf("%w: %s", services.ErrDuplicateSchemaEnvironment, environmentKindName)
	case pgerrors.IsForeignKeyViolation(err, environmentConstraintExtensionIDFKey):
		return fmt.Errorf("%w: %w", services.ErrExtensionNotFound, err)
	case pgerrors.IsForeignKeyViolation(err, environmentConstraintKindIDFKey):
		return fmt.Errorf("%w: %w", services.ErrEnvironmentKindNotFound, err)
	case pgerrors.IsForeignKeyViolation(err, environmentConstraintSourceIDFKey):
		return fmt.Errorf("%w: %w", services.ErrSourceKindNotFound, err)
	default:
		return err
	}
}
