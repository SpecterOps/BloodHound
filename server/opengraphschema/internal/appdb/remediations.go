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
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
)

const (
	tableSchemaRemediations = "schema_remediations"

	remediationContentTypeShortDescription = "short_description"
	remediationContentTypeLongDescription  = "long_description"
	remediationContentTypeShortRemediation = "short_remediation"
	remediationContentTypeLongRemediation  = "long_remediation"
)

var remediationAggregateColumns = []string{
	"finding_id",
	"MAX(content) FILTER (WHERE content_type = 'short_description') AS short_description",
	"MAX(content) FILTER (WHERE content_type = 'long_description') AS long_description",
	"MAX(content) FILTER (WHERE content_type = 'short_remediation') AS short_remediation",
	"MAX(content) FILTER (WHERE content_type = 'long_remediation') AS long_remediation",
}

type remediationRow struct {
	FindingID        int32       `db:"finding_id"`
	ShortDescription null.String `db:"short_description"`
	LongDescription  null.String `db:"long_description"`
	ShortRemediation null.String `db:"short_remediation"`
	LongRemediation  null.String `db:"long_remediation"`
}

type remediationByFindingNameRow struct {
	remediationRow
	DisplayName string `db:"display_name"`
}

func toRemediation(row remediationRow) services.Remediation {
	return services.Remediation{
		FindingID:        row.FindingID,
		ShortDescription: row.ShortDescription.ValueOrZero(),
		LongDescription:  row.LongDescription.ValueOrZero(),
		ShortRemediation: row.ShortRemediation.ValueOrZero(),
		LongRemediation:  row.LongRemediation.ValueOrZero(),
	}
}

// CreateRemediation inserts all remediation content types for a finding.
func (s *Store) CreateRemediation(ctx context.Context, findingID int32, shortDescription, longDescription, shortRemediation, longRemediation string) (services.Remediation, error) {
	var (
		insertBuilder = sqlbuilder.PostgreSQL.NewInsertBuilder()
		selectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
	)

	insertBuilder.InsertInto(tableSchemaRemediations)
	insertBuilder.Cols("finding_id", "content_type", "content")
	insertBuilder.Values(findingID, remediationContentTypeShortDescription, shortDescription)
	insertBuilder.Values(findingID, remediationContentTypeLongDescription, longDescription)
	insertBuilder.Values(findingID, remediationContentTypeShortRemediation, shortRemediation)
	insertBuilder.Values(findingID, remediationContentTypeLongRemediation, longRemediation)
	insertBuilder.Returning("finding_id", "content_type", "content")

	selectBuilder.With(sqlbuilder.With(sqlbuilder.CTEQuery("inserted_remediations").As(insertBuilder)))
	selectBuilder.Select(remediationAggregateColumns...)
	selectBuilder.From("inserted_remediations")
	selectBuilder.GroupBy("finding_id")

	sqlQuery, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.Remediation{}, fmt.Errorf("creating remediation for finding %d: %w", findingID, err)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[remediationRow]); err != nil {
		return services.Remediation{}, fmt.Errorf("reading created remediation for finding %d: %w", findingID, err)
	} else {
		return toRemediation(row), nil
	}
}

// GetRemediationByFindingId returns the remediation for a finding ID.
func (s *Store) GetRemediationByFindingId(ctx context.Context, findingID int32) (services.Remediation, error) {
	selectBuilder := sqlbuilder.PostgreSQL.NewSelectBuilder()
	selectBuilder.Select(remediationAggregateColumns...)
	selectBuilder.From(tableSchemaRemediations)
	selectBuilder.Where(selectBuilder.Equal("finding_id", findingID))
	selectBuilder.GroupBy("finding_id")

	sqlQuery, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.Remediation{}, fmt.Errorf("fetching remediation for finding %d: %w", findingID, err)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[remediationRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.Remediation{}, services.ErrRemediationNotFound
	} else if err != nil {
		return services.Remediation{}, fmt.Errorf("reading remediation for finding %d: %w", findingID, err)
	} else {
		return toRemediation(row), nil
	}
}

// GetRemediationByFindingName returns remediation for a finding name, including its display name.
func (s *Store) GetRemediationByFindingName(ctx context.Context, findingName string) (services.Remediation, error) {
	selectBuilder := sqlbuilder.PostgreSQL.NewSelectBuilder()
	selectBuilder.Select(
		"sr.finding_id",
		"sf.display_name AS display_name",
		"MAX(sr.content) FILTER (WHERE sr.content_type = 'short_description') AS short_description",
		"MAX(sr.content) FILTER (WHERE sr.content_type = 'long_description') AS long_description",
		"MAX(sr.content) FILTER (WHERE sr.content_type = 'short_remediation') AS short_remediation",
		"MAX(sr.content) FILTER (WHERE sr.content_type = 'long_remediation') AS long_remediation",
	)
	selectBuilder.From(selectBuilder.As(tableSchemaRemediations, "sr"))
	selectBuilder.Join(selectBuilder.As(tableSchemaFindings, "sf"), "sr.finding_id = sf.id")
	selectBuilder.Where(selectBuilder.Equal("sf.name", findingName))
	selectBuilder.GroupBy("sr.finding_id", "sf.display_name")

	sqlQuery, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.Remediation{}, fmt.Errorf("fetching remediation for finding %q: %w", findingName, err)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[remediationByFindingNameRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.Remediation{}, services.ErrRemediationNotFound
	} else if err != nil {
		return services.Remediation{}, fmt.Errorf("reading remediation for finding %q: %w", findingName, err)
	} else {
		remediation := toRemediation(row.remediationRow)
		remediation.DisplayName = row.DisplayName
		return remediation, nil
	}
}

// UpdateRemediation upserts all remediation content types for a finding.
func (s *Store) UpdateRemediation(ctx context.Context, findingID int32, shortDescription, longDescription, shortRemediation, longRemediation string) (services.Remediation, error) {
	var (
		insertBuilder = sqlbuilder.PostgreSQL.NewInsertBuilder()
		selectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
	)

	insertBuilder.InsertInto(tableSchemaRemediations)
	insertBuilder.Cols("finding_id", "content_type", "content")
	insertBuilder.Values(findingID, remediationContentTypeShortDescription, shortDescription)
	insertBuilder.Values(findingID, remediationContentTypeLongDescription, longDescription)
	insertBuilder.Values(findingID, remediationContentTypeShortRemediation, shortRemediation)
	insertBuilder.Values(findingID, remediationContentTypeLongRemediation, longRemediation)
	insertBuilder.SQL(" ON CONFLICT (finding_id, content_type) DO UPDATE SET content = EXCLUDED.content")
	insertBuilder.Returning("finding_id", "content_type", "content")

	selectBuilder.With(sqlbuilder.With(sqlbuilder.CTEQuery("upserted_remediations").As(insertBuilder)))
	selectBuilder.Select(remediationAggregateColumns...)
	selectBuilder.From("upserted_remediations")
	selectBuilder.GroupBy("finding_id")

	sqlQuery, args := selectBuilder.Build()
	if rows, err := s.db.Query(ctx, sqlQuery, args...); err != nil {
		return services.Remediation{}, fmt.Errorf("updating remediation for finding %d: %w", findingID, err)
	} else if row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[remediationRow]); err != nil {
		return services.Remediation{}, fmt.Errorf("reading updated remediation for finding %d: %w", findingID, err)
	} else {
		return toRemediation(row), nil
	}
}

// DeleteRemediation deletes all remediation content for a finding ID.
func (s *Store) DeleteRemediation(ctx context.Context, findingID int32) error {
	deleteBuilder := sqlbuilder.PostgreSQL.NewDeleteBuilder()
	deleteBuilder.DeleteFrom(tableSchemaRemediations)
	deleteBuilder.Where(deleteBuilder.Equal("finding_id", findingID))

	sqlQuery, args := deleteBuilder.Build()
	if commandTag, err := s.db.Exec(ctx, sqlQuery, args...); err != nil {
		return fmt.Errorf("deleting remediation for finding %d: %w", findingID, err)
	} else if commandTag.RowsAffected() == 0 {
		return services.ErrRemediationNotFound
	}

	return nil
}
