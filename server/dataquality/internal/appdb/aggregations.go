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
	"sort"
	"strconv"
	"time"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
)

const tableAggregations = "data_quality_aggregations"

const (
	aggregationColumnID                      = "id"
	aggregationColumnRunID                   = "run_id"
	aggregationColumnSchemaExtensionID       = "schema_extension_id"
	aggregationColumnSchemaEnvironmentKindID = "schema_environment_kind_id"
	aggregationColumnMetricType              = "metric_type"
	aggregationColumnMetricName              = "metric_name"
	aggregationColumnMetricValue             = "metric_value"
	aggregationColumnKindID                  = "kind_id"
	aggregationColumnCreatedAt               = "created_at"
	aggregationColumnUpdatedAt               = "updated_at"
	aggregationColumnDeletedAt               = "deleted_at"
)

var aggregationColumns = []string{
	aggregationColumnID,
	aggregationColumnRunID,
	aggregationColumnSchemaExtensionID,
	aggregationColumnSchemaEnvironmentKindID,
	aggregationColumnMetricType,
	aggregationColumnMetricName,
	aggregationColumnMetricValue,
	aggregationColumnKindID,
	aggregationColumnCreatedAt,
	aggregationColumnUpdatedAt,
}

type aggregationRow struct {
	ID                      int32     `db:"id"`
	RunID                   string    `db:"run_id"`
	SchemaExtensionID       int32     `db:"schema_extension_id"`
	SchemaEnvironmentKindID int32     `db:"schema_environment_kind_id"`
	MetricType              string    `db:"metric_type"`
	MetricName              string    `db:"metric_name"`
	MetricValue             float64   `db:"metric_value"`
	KindID                  *int32    `db:"kind_id"`
	CreatedAt               time.Time `db:"created_at"`
	UpdatedAt               time.Time `db:"updated_at"`
}

func toAggregation(row aggregationRow) services.Aggregation {
	return services.Aggregation{
		ID: row.ID, RunID: row.RunID, SchemaExtensionID: row.SchemaExtensionID,
		SchemaEnvironmentKindID: row.SchemaEnvironmentKindID, MetricType: row.MetricType,
		MetricName: row.MetricName, MetricValue: row.MetricValue, KindID: row.KindID,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func (s *Store) ListAggregations(ctx context.Context, queryFilters params.Filters, sortItems params.SortItems, skip, limit int) ([]services.Aggregation, int, error) {
	var (
		builder      = sqlbuilder.PostgreSQL.NewSelectBuilder()
		order        = make([]string, 0, len(sortItems)+1)
		aggregations []services.Aggregation
	)

	builder.Select(aggregationColumns...).From(tableAggregations)
	builder.Where(builder.IsNull(aggregationColumnDeletedAt))
	if err := applyAggregationFilters(builder, queryFilters); err != nil {
		return nil, 0, err
	}

	sortItems = applyDeterministicDataQualitySort(sortItems)

	for _, item := range sortItems {
		if (item.Field != aggregationColumnCreatedAt && item.Field != aggregationColumnUpdatedAt && item.Field != aggregationColumnID) ||
			(item.Direction != params.Ascending && item.Direction != params.Descending) {
			return nil, 0, services.ErrInvalidQuery
		}
		order = append(order, item.Field+" "+string(item.Direction))
	}

	countBuilder := builder.Clone().Select("COUNT(*)")
	builder.OrderBy(order...)
	if skip > 0 {
		builder.Offset(skip)
	}
	// Legacy limit=0 requests every matching row.
	if limit > 0 {
		builder.Limit(limit)
	}
	sqlQuery, arguments := builder.Build()
	rows, err := s.db.Query(ctx, sqlQuery, arguments...)
	if err != nil {
		return nil, 0, fmt.Errorf("listing data quality aggregations: %s", err)
	}
	records, err := pgx.CollectRows(rows, pgx.RowToStructByName[aggregationRow])
	if err != nil {
		return nil, 0, fmt.Errorf("reading data quality aggregations: %s", err)
	}
	// Keep nil for an empty result to preserve the legacy JSON null.
	for _, record := range records {
		aggregations = append(aggregations, toAggregation(record))
	}
	if skip == 0 && limit == 0 {
		return aggregations, len(aggregations), nil
	}
	sqlQuery, arguments = countBuilder.Build()
	rows, err = s.db.Query(ctx, sqlQuery, arguments...)
	if err != nil {
		return nil, 0, fmt.Errorf("counting data quality aggregations: %s", err)
	}
	count, err := pgx.CollectOneRow(rows, pgx.RowTo[int])
	if err != nil {
		return nil, 0, fmt.Errorf("reading data quality aggregation count: %s", err)
	}
	return aggregations, count, nil
}

func applyAggregationFilters(builder *sqlbuilder.SelectBuilder, queryFilters params.Filters) error {
	var fields = make([]string, 0, len(queryFilters))

	for field := range queryFilters {
		fields = append(fields, field)
	}
	sort.Strings(fields)

	for _, field := range fields {
		for _, filter := range queryFilters[field] {
			var (
				value  any
				err    error
				clause string
			)

			if filter.Field != field || (filter.SetOperator != "" && filter.SetOperator != params.FilterAnd) {
				return services.ErrInvalidQuery
			}

			switch field {
			case aggregationColumnSchemaEnvironmentKindID, aggregationColumnSchemaExtensionID:
				var id int64
				id, err = strconv.ParseInt(filter.Value, 10, 32)
				value = int32(id)
				if filter.Operator != params.Equals {
					return services.ErrInvalidQuery
				}
			case aggregationColumnCreatedAt:
				value, err = time.Parse(time.RFC3339Nano, filter.Value)
				if filter.Operator != params.GreaterThanOrEquals && filter.Operator != params.LessThanOrEquals {
					return services.ErrInvalidQuery
				}
			default:
				return services.ErrInvalidQuery
			}
			if err != nil {
				return fmt.Errorf("%w: %s: %s", services.ErrInvalidQuery, field, err)
			}

			switch filter.Operator {
			case params.Equals:
				clause = builder.Equal(field, value)
			case params.GreaterThanOrEquals:
				clause = builder.GreaterEqualThan(field, value)
			case params.LessThanOrEquals:
				clause = builder.LessEqualThan(field, value)
			default:
				return services.ErrInvalidQuery
			}
			builder.Where(clause)
		}
	}
	return nil
}

// applyDeterministicDataQualitySort defaults to created_at DESC when no sort is provided, and appends id ASC as a tiebreaker
// so pagination stays deterministic when created_at or updated_at values are not unique
func applyDeterministicDataQualitySort(sortItems params.SortItems) params.SortItems {

	if len(sortItems) == 0 {
		sortItems = params.SortItems{{Field: aggregationColumnCreatedAt, Direction: params.Descending}}
	}
	// only apply the ID tiebreaker if sort doesn't already have it
	sortContainsIDColumn := false
	for _, item := range sortItems {
		if item.Field == aggregationColumnID {
			sortContainsIDColumn = true
			break
		}
	}
	if !sortContainsIDColumn {
		sortItems = append(sortItems, params.SortItem{Field: aggregationColumnID, Direction: params.Ascending})
	}
	return sortItems
}

const (
	tableDataQualityStats = "data_quality_stats"

	dataQualityStatsColumnEnvironmentID = "environment_id"
)

type aggregationCountsRow struct {
	Count             int        `db:"count"`
	RunID             *string    `db:"run_id"`
	CreatedAt         *time.Time `db:"created_at"`
	SchemaExtensionID *int32     `db:"schema_extension_id"`
	MetricType        *string    `db:"metric_type"`
	MetricName        *string    `db:"metric_name"`
	MetricValue       *float64   `db:"metric_value"`
	KindID            *int32     `db:"kind_id"`
}

func toAggregationCounts(row aggregationCountsRow) services.AggregationCounts {
	return services.AggregationCounts{
		RunID:             *row.RunID,
		CreatedAt:         *row.CreatedAt,
		SchemaExtensionID: row.SchemaExtensionID,
		MetricType:        *row.MetricType,
		MetricName:        *row.MetricName,
		MetricValue:       *row.MetricValue,
		KindID:            row.KindID,
	}
}

func (s *Store) ListAggregationCounts(ctx context.Context, environmentIDs []string, queryFilters params.Filters, sortItems params.SortItems, skip, limit int) ([]services.AggregationCounts, int, error) {
	const (
		CTETableMatchingRuns = "matching_runs"
		CTETablePagedRuns    = "paged_runs"
		CTETableRunCount     = "run_count"
		CTETableMetricCounts = "metric_counts"

		countColumn  = "count"
		runCreatedAt = "MIN(" + aggregationColumnCreatedAt + ")"
	)
	var (
		statsBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder().From(tableDataQualityStats)
		pageBuilder  = sqlbuilder.PostgreSQL.NewSelectBuilder().From(CTETableMatchingRuns)
		countBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder().Select("COUNT(*) AS " + countColumn).From(CTETableMatchingRuns)

		runOrder = buildAggregationCountsSort(sortItems)

		results []services.AggregationCounts
		count   int
	)

	// Apply the same raw-row scope to run selection and metric totals.
	whereClause, err := buildAggregationCountsFilter(queryFilters, environmentIDs)
	if err != nil {
		return nil, 0, err
	}
	statsBuilder.AddWhereClause(whereClause)

	// The earliest scoped row dates the run so the time window keeps its metrics together.
	runsBuilder := statsBuilder.Clone().Select(aggregationColumnRunID, runCreatedAt+" AS "+aggregationColumnCreatedAt).GroupBy(aggregationColumnRunID)
	for _, filter := range queryFilters[aggregationColumnCreatedAt] {
		timestamp, err := time.Parse(time.RFC3339Nano, filter.Value)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: %s: %s", services.ErrInvalidQuery, aggregationColumnCreatedAt, err)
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
	pageBuilder.Select(aggregationColumnRunID, aggregationColumnCreatedAt).
		OrderBy(runOrder...).Limit(limit)
	if skip > 0 {
		pageBuilder.Offset(skip)
	}

	// The empty extension grouping produces the run-wide totals alongside the extension totals.
	// A metric name is expected to have the same type and kind across the rows being summed.
	statsBuilder.Select(
		qualify(CTETablePagedRuns, aggregationColumnRunID),
		qualify(CTETablePagedRuns, aggregationColumnCreatedAt),
		aggregationColumnSchemaExtensionID,
		"MIN("+aggregationColumnMetricType+") AS "+aggregationColumnMetricType,
		aggregationColumnMetricName,
		"SUM("+aggregationColumnMetricValue+") AS "+aggregationColumnMetricValue,
		"MIN("+aggregationColumnKindID+") AS "+aggregationColumnKindID,
	).Join(CTETablePagedRuns, qualify(tableDataQualityStats, aggregationColumnRunID)+" = "+qualify(CTETablePagedRuns, aggregationColumnRunID)).
		GroupBy(
			qualify(CTETablePagedRuns, aggregationColumnRunID),
			qualify(CTETablePagedRuns, aggregationColumnCreatedAt),
			aggregationColumnMetricName,
			"GROUPING SETS (("+aggregationColumnSchemaExtensionID+"), ())",
		)

	// Count and page the same matching runs in one database snapshot.
	//
	// WITH matching_runs AS (SELECT ... FROM data_quality_stats WHERE ... GROUP BY run_id HAVING ...),
	//      paged_runs AS (SELECT ... FROM matching_runs ORDER BY ... LIMIT ... OFFSET ...),
	//      run_count AS (SELECT COUNT(*) AS count FROM matching_runs),
	//      metric_counts AS (SELECT ..., MIN(metric_type) AS metric_type, SUM(metric_value) AS metric_value, MIN(kind_id) AS kind_id
	//                        FROM data_quality_stats JOIN paged_runs ON ... WHERE ...
	//                        GROUP BY ..., metric_name, GROUPING SETS ((schema_extension_id), ()))
	// SELECT run_count.count, metric_counts.* FROM run_count LEFT JOIN metric_counts ON TRUE
	queryBuilder := sqlbuilder.PostgreSQL.NewSelectBuilder().With(sqlbuilder.PostgreSQL.NewCTEBuilder().With(
		sqlbuilder.CTEQuery(CTETableMatchingRuns).As(runsBuilder),
		sqlbuilder.CTEQuery(CTETablePagedRuns).As(pageBuilder),
		sqlbuilder.CTEQuery(CTETableRunCount).As(countBuilder),
		sqlbuilder.CTEQuery(CTETableMetricCounts).As(statsBuilder),
	))
	// The count row survives even when the requested page has no metrics.
	queryBuilder.Select(qualify(CTETableRunCount, countColumn), qualify(CTETableMetricCounts, "*")).From(CTETableRunCount).
		JoinWithOption(sqlbuilder.LeftJoin, CTETableMetricCounts, "TRUE").
		OrderBy(runOrder...).
		OrderBy(aggregationColumnSchemaExtensionID, aggregationColumnMetricName)
	query, arguments := queryBuilder.Build()
	rows, err := s.db.Query(ctx, query, arguments...)
	if err != nil {
		return nil, 0, fmt.Errorf("listing data quality counts: %s", err)
	}
	records, err := pgx.CollectRows(rows, pgx.RowToStructByName[aggregationCountsRow])
	if err != nil {
		return nil, 0, fmt.Errorf("reading data quality counts: %s", err)
	}
	for _, record := range records {
		count = record.Count
		if record.RunID != nil {
			results = append(results, toAggregationCounts(record))
		}
	}
	return results, count, nil
}

func buildAggregationCountsFilter(queryFilters params.Filters, environmentIDs []string) (*sqlbuilder.WhereClause, error) {
	var (
		condition   = sqlbuilder.NewCond()
		whereClause = sqlbuilder.NewWhereClause()
	)

	whereClause.AddWhereExpr(condition.Args, condition.IsNull(aggregationColumnDeletedAt))
	if environmentIDs != nil {
		whereClause.AddWhereExpr(condition.Args, dataQualityStatsColumnEnvironmentID+" = ANY("+condition.Var(environmentIDs)+")")
	}
	for _, filter := range queryFilters[aggregationColumnSchemaExtensionID] {
		extensionID, err := strconv.ParseInt(filter.Value, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %s", services.ErrInvalidQuery, aggregationColumnSchemaExtensionID, err)
		}
		whereClause.AddWhereExpr(condition.Args, condition.Equal(aggregationColumnSchemaExtensionID, int32(extensionID)))
	}
	return whereClause, nil
}

func buildAggregationCountsSort(sortItems params.SortItems) []string {
	var sortDirection = params.Descending
	if len(sortItems) > 0 && sortItems[0].Direction == params.Ascending {
		sortDirection = params.Ascending
	}
	return []string{aggregationColumnCreatedAt + " " + string(sortDirection), aggregationColumnRunID + " asc"}
}
