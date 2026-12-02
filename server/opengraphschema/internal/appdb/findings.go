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
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
)

const (
	tableSchemaFindings               = "schema_findings"
	schemaFindingConstraintUniqueName = "schema_findings_name_key"
)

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

// CreateFinding inserts a schema finding and returns its persisted values.
func (s *Store) CreateFinding(ctx context.Context, findingType services.FindingType, extensionID, kindID, environmentID int32, name, displayName, pzDisplayName string) (services.Finding, error) {
	insertBuilder := sqlbuilder.PostgreSQL.NewInsertBuilder()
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
	insertBuilder.Values(
		findingType,
		extensionID,
		kindID,
		environmentID,
		name,
		displayName,
		sqlbuilder.Build("NULLIF($0, '')", pzDisplayName),
		sqlbuilder.Raw("NOW()"),
	)
	insertBuilder.Returning(
		"id",
		"type",
		"schema_extension_id",
		"kind_id",
		"environment_id",
		"name",
		"display_name",
		"pz_display_name",
		"created_at",
	)

	sqlQuery, args := insertBuilder.Build()

	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.Finding{}, checkSchemaFindingError(fmt.Errorf("creating schema finding: %w", err), name)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[findingRow]); err != nil {
		return services.Finding{}, checkSchemaFindingError(fmt.Errorf("creating schema finding: %w", err), name)
	} else {
		return toFinding(row), nil
	}
}

func checkSchemaFindingError(err error, name string) error {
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
