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
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
)

const tableDataQualityStats = "data_quality_stats"

const (
	dataQualityStatsColumnRunID                   = "run_id"
	dataQualityStatsColumnEnvironmentID           = "environment_id"
	dataQualityStatsColumnSchemaExtensionID       = "schema_extension_id"
	dataQualityStatsColumnSchemaEnvironmentKindID = "schema_environment_kind_id"
	dataQualityStatsColumnMetricType              = "metric_type"
	dataQualityStatsColumnMetricName              = "metric_name"
	dataQualityStatsColumnMetricValue             = "metric_value"
	dataQualityStatsColumnKindID                  = "kind_id"
	dataQualityStatsColumnCreatedAt               = "created_at"
	dataQualityStatsColumnDeletedAt               = "deleted_at"
)

type dataQualityCountsRow struct {
	Count                   int        `db:"count"`
	RunID                   *string    `db:"run_id"`
	CreatedAt               *time.Time `db:"created_at"`
	EnvironmentID           *string    `db:"environment_id"`
	SchemaExtensionID       *int32     `db:"schema_extension_id"`
	SchemaEnvironmentKindID *int32     `db:"schema_environment_kind_id"`
	MetricType              *string    `db:"metric_type"`
	MetricName              *string    `db:"metric_name"`
	MetricValue             *float64   `db:"metric_value"`
	KindID                  *int32     `db:"kind_id"`
}

func toDataQualityStatsCounts(row dataQualityCountsRow) services.DataQualityStatsCounts {
	return services.DataQualityStatsCounts{
		RunID:                   *row.RunID,
		CreatedAt:               *row.CreatedAt,
		EnvironmentID:           row.EnvironmentID,
		SchemaExtensionID:       row.SchemaExtensionID,
		SchemaEnvironmentKindID: row.SchemaEnvironmentKindID,
		MetricType:              *row.MetricType,
		MetricName:              *row.MetricName,
		MetricValue:             *row.MetricValue,
		KindID:                  row.KindID,
	}
}

func (s *Store) ListDataQualityStatsCounts(ctx context.Context, environmentIDs []string, queryFilters params.Filters, sortItems params.SortItems, skip, limit int) ([]services.DataQualityStatsCounts, int, error) {
	var results []services.DataQualityStatsCounts

	if records, count, err := s.listDataQualityCounts(ctx, environmentIDs, queryFilters, sortItems, skip, limit,
		dataQualityStatsColumnEnvironmentID, dataQualityStatsColumnSchemaExtensionID, dataQualityStatsColumnSchemaEnvironmentKindID,
	); err != nil || len(records) == 0 {
		return nil, count, err
	} else {
		for _, record := range records {
			results = append(results, toDataQualityStatsCounts(record))
		}
		return results, count, nil
	}
}

func (s *Store) listDataQualityCounts(ctx context.Context, environmentIDs []string, queryFilters params.Filters, sortItems params.SortItems, skip, limit int, scopeColumns ...string) ([]dataQualityCountsRow, int, error) {
	const (
		CTETableMatchingRuns = "matching_runs"
		CTETablePagedRuns    = "paged_runs"
		CTETableRunCount     = "run_count"
		CTETableMetricCounts = "metric_counts"

		countColumn  = "count"
		runCreatedAt = "MIN(" + dataQualityStatsColumnCreatedAt + ")"
	)
	var (
		statsBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder().From(tableDataQualityStats)
		pageBuilder  = sqlbuilder.PostgreSQL.NewSelectBuilder().From(CTETableMatchingRuns)
		countBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder().Select("COUNT(*) AS " + countColumn).From(CTETableMatchingRuns)
		runOrder     = buildDataQualityCountsSort(sortItems)
	)

	// Use the same scope for run selection and the two levels of metric totals.
	whereClause, err := buildDataQualityStatsCountsFilter(queryFilters, environmentIDs)
	if err != nil {
		return nil, 0, err
	}
	statsBuilder.AddWhereClause(whereClause)

	// The earliest scoped row dates the run so the time window keeps its metrics together.
	runsBuilder := statsBuilder.Clone().Select(dataQualityStatsColumnRunID, runCreatedAt+" AS "+dataQualityStatsColumnCreatedAt).GroupBy(dataQualityStatsColumnRunID)
	for _, filter := range queryFilters[dataQualityStatsColumnCreatedAt] {
		timestamp, err := time.Parse(time.RFC3339Nano, filter.Value)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: %s: %s", services.ErrInvalidQuery, dataQualityStatsColumnCreatedAt, err)
		}
		switch filter.Operator {
		case params.GreaterThanOrEquals:
			runsBuilder.Having(runsBuilder.GreaterEqualThan(runCreatedAt, timestamp))
		case params.LessThanOrEquals:
			runsBuilder.Having(runsBuilder.LessEqualThan(runCreatedAt, timestamp))
		default:
			return nil, 0, services.ErrInvalidQuery
		}
	}

	// Page run IDs before joining metrics so every run occupies one slot.
	pageBuilder.Select(dataQualityStatsColumnRunID, dataQualityStatsColumnCreatedAt).
		OrderBy(runOrder...).Limit(limit)
	if skip > 0 {
		pageBuilder.Offset(skip)
	}

	// Metric type and kind are expected to agree across rows with the same metric name in a group.
	metricColumns := []string{
		qualify(CTETablePagedRuns, dataQualityStatsColumnRunID),
		qualify(CTETablePagedRuns, dataQualityStatsColumnCreatedAt),
		"MIN(" + dataQualityStatsColumnMetricType + ") AS " + dataQualityStatsColumnMetricType,
		dataQualityStatsColumnMetricName,
		"SUM(" + dataQualityStatsColumnMetricValue + ") AS " + dataQualityStatsColumnMetricValue,
		"MIN(" + dataQualityStatsColumnKindID + ") AS " + dataQualityStatsColumnKindID,
	}
	metricColumns = append(metricColumns, scopeColumns...)

	// Keep scope columns together so environment metadata stays paired. The empty grouping produces run-wide totals.
	statsBuilder.Select(metricColumns...).
		Join(CTETablePagedRuns, qualify(tableDataQualityStats, dataQualityStatsColumnRunID)+" = "+qualify(CTETablePagedRuns, dataQualityStatsColumnRunID)).
		GroupBy(
			qualify(CTETablePagedRuns, dataQualityStatsColumnRunID),
			qualify(CTETablePagedRuns, dataQualityStatsColumnCreatedAt),
			dataQualityStatsColumnMetricName,
			"GROUPING SETS (("+strings.Join(scopeColumns, ", ")+"), ())",
		)

	// Count and page the same matching runs in one database snapshot.
	//
	// WITH matching_runs AS (SELECT ... FROM data_quality_stats WHERE ... GROUP BY run_id HAVING ...),
	//      paged_runs AS (SELECT ... FROM matching_runs ORDER BY ... LIMIT ... OFFSET ...),
	//      run_count AS (SELECT COUNT(*) AS count FROM matching_runs),
	//      metric_counts AS (SELECT ..., SUM(metric_value) AS metric_value FROM data_quality_stats
	//                        JOIN paged_runs ON ... WHERE ... GROUP BY ..., metric_name,
	//                        GROUPING SETS ((schema_extension_id), ()))
	// SELECT run_count.count, metric_counts.* FROM run_count LEFT JOIN metric_counts ON TRUE
	queryBuilder := sqlbuilder.PostgreSQL.NewSelectBuilder().With(sqlbuilder.PostgreSQL.NewCTEBuilder().With(
		sqlbuilder.CTEQuery(CTETableMatchingRuns).As(runsBuilder),
		sqlbuilder.CTEQuery(CTETablePagedRuns).As(pageBuilder),
		sqlbuilder.CTEQuery(CTETableRunCount).As(countBuilder),
		sqlbuilder.CTEQuery(CTETableMetricCounts).As(statsBuilder),
	))
	// Retain the total for pages that contain no runs.
	queryBuilder.Select(qualify(CTETableRunCount, countColumn), qualify(CTETableMetricCounts, "*")).From(CTETableRunCount).
		JoinWithOption(sqlbuilder.LeftJoin, CTETableMetricCounts, "TRUE").
		OrderBy(runOrder...).
		OrderBy(scopeColumns...).
		OrderBy(dataQualityStatsColumnMetricName)
	query, arguments := queryBuilder.Build()
	rows, err := s.db.Query(ctx, query, arguments...)
	if err != nil {
		return nil, 0, fmt.Errorf("listing data quality counts: %s", err)
	}
	// Extension rollups omit the environment ID and kind columns.
	records, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[dataQualityCountsRow])
	if err != nil {
		return nil, 0, fmt.Errorf("reading data quality counts: %s", err)
	}
	if len(records) == 0 {
		return nil, 0, nil
	}
	if records[0].RunID == nil {
		return nil, records[0].Count, nil
	}
	return records, records[0].Count, nil
}

func buildDataQualityStatsCountsFilter(queryFilters params.Filters, etacAllowedEnvironmentIds []string) (*sqlbuilder.WhereClause, error) {
	var (
		condition   = sqlbuilder.NewCond()
		whereClause = sqlbuilder.NewWhereClause()
	)

	whereClause.AddWhereExpr(condition.Args, condition.IsNull(dataQualityStatsColumnDeletedAt))

	if etacAllowedEnvironmentIds != nil {
		whereClause.AddWhereExpr(condition.Args, dataQualityStatsColumnEnvironmentID+" = ANY("+condition.Var(etacAllowedEnvironmentIds)+")")
	}

	var environmentPredicates []string
	for _, filter := range queryFilters[dataQualityStatsColumnEnvironmentID] {
		environmentPredicates = append(environmentPredicates, condition.Equal(dataQualityStatsColumnEnvironmentID, filter.Value))
	}
	whereClause.AddWhereExpr(condition.Args, condition.Or(environmentPredicates...))

	var extensionPredicates []string
	for _, filter := range queryFilters[dataQualityStatsColumnSchemaExtensionID] {
		extensionID, err := strconv.ParseInt(filter.Value, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %s", services.ErrInvalidQuery, dataQualityStatsColumnSchemaExtensionID, err)
		}
		extensionPredicates = append(extensionPredicates, condition.Equal(dataQualityStatsColumnSchemaExtensionID, int32(extensionID)))
	}
	whereClause.AddWhereExpr(condition.Args, condition.Or(extensionPredicates...))

	var runIDPredicates []string
	for _, filter := range queryFilters[dataQualityStatsColumnRunID] {
		runIDPredicates = append(runIDPredicates, condition.Equal(qualify(tableDataQualityStats, dataQualityStatsColumnRunID), filter.Value))
	}
	whereClause.AddWhereExpr(condition.Args, condition.Or(runIDPredicates...))

	return whereClause, nil
}

func buildDataQualityCountsSort(sortItems params.SortItems) []string {
	var sortDirection = params.Descending
	if len(sortItems) > 0 && sortItems[0].Direction == params.Ascending {
		sortDirection = params.Ascending
	}
	return []string{dataQualityStatsColumnCreatedAt + " " + string(sortDirection), dataQualityStatsColumnRunID + " asc"}
}
