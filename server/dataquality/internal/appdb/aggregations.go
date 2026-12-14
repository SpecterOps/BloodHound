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

type aggregationRow struct {
	ID                      *int32    `db:"id"`
	RunID                   string    `db:"run_id"`
	SchemaExtensionID       int32     `db:"schema_extension_id"`
	SchemaEnvironmentKindID *int32    `db:"schema_environment_kind_id"`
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

func (s *Store) ListAggregations(ctx context.Context, environmentKindID *int32, queryFilters params.Filters, sortItems params.SortItems, skip, limit int) ([]services.Aggregation, int, error) {
	var (
		builder      = sqlbuilder.PostgreSQL.NewSelectBuilder()
		countBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder().Select("COUNT(*)")

		aggregations []services.Aggregation

		scopedRowID = "CASE WHEN scope.environment_kind_id IS NOT NULL THEN id END"
	)

	whereClause, err := buildAggregationFilter(queryFilters)
	if err != nil {
		return nil, 0, err
	}
	order, err := buildAggregationSort(sortItems)
	if err != nil {
		return nil, 0, err
	}

	// A supplied environment kind keeps each stored row in its own group. With no kind,
	// the row ID drops out of the grouping key and each metric is summed across kinds.
	//
	// SELECT CASE WHEN scope.environment_kind_id IS NOT NULL THEN id END AS id, ..., SUM(metric_value)
	// FROM data_quality_aggregations, (VALUES ($1::integer)) AS scope(environment_kind_id)
	// WHERE (scope.environment_kind_id IS NULL OR schema_environment_kind_id = scope.environment_kind_id) AND ...
	// GROUP BY CASE WHEN scope.environment_kind_id IS NOT NULL THEN id END, scope.environment_kind_id,
	//          run_id, schema_extension_id, metric_type, metric_name
	// ORDER BY ... LIMIT ... OFFSET ...
	//
	// SELECT COUNT(*) FROM (SELECT 1 FROM ... WHERE ... GROUP BY ...) AS metric_groups
	builder.Select(
		scopedRowID+" AS id",
		aggregationColumnRunID,
		aggregationColumnSchemaExtensionID,
		"scope.environment_kind_id AS schema_environment_kind_id",
		aggregationColumnMetricType,
		aggregationColumnMetricName,
		"SUM(metric_value) AS metric_value",
		"MIN(kind_id) AS kind_id",
		"MIN(created_at) AS created_at",
		"MAX(updated_at) AS updated_at",
	).From(tableAggregations, "(VALUES ("+builder.Var(environmentKindID)+"::integer)) AS scope(environment_kind_id)").
		Where("(scope.environment_kind_id IS NULL OR "+aggregationColumnSchemaEnvironmentKindID+" = scope.environment_kind_id)").
		AddWhereClause(whereClause).
		GroupBy(scopedRowID, "scope.environment_kind_id", aggregationColumnRunID, aggregationColumnSchemaExtensionID, aggregationColumnMetricType, aggregationColumnMetricName)
	countBuilder.From(countBuilder.BuilderAs(builder.Clone().Select("1"), "metric_groups"))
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

func buildAggregationFilter(queryFilters params.Filters) (*sqlbuilder.WhereClause, error) {
	var (
		condition   = sqlbuilder.NewCond()
		whereClause = sqlbuilder.NewWhereClause()
		fields      = make([]string, 0, len(queryFilters))
	)

	for field := range queryFilters {
		fields = append(fields, field)
	}
	sort.Strings(fields)

	whereClause.AddWhereExpr(condition.Args, condition.IsNull(aggregationColumnDeletedAt))
	for _, field := range fields {
		var (
			andClauses []string
			orClauses  []string
		)
		for _, filter := range queryFilters[field] {
			var clause string
			switch field {
			case aggregationColumnMetricName, aggregationColumnMetricType, aggregationColumnRunID:
				clause = condition.Equal(field, filter.Value)
			case aggregationColumnSchemaExtensionID:
				id, err := strconv.ParseInt(filter.Value, 10, 32)
				if err != nil {
					return nil, fmt.Errorf("%w: %s: %s", services.ErrInvalidQuery, field, err)
				}
				clause = condition.Equal(field, int32(id))
			case aggregationColumnCreatedAt:
				timestamp, err := time.Parse(time.RFC3339Nano, filter.Value)
				if err != nil {
					return nil, fmt.Errorf("%w: %s: %s", services.ErrInvalidQuery, field, err)
				}
				switch filter.Operator {
				case params.GreaterThanOrEquals:
					clause = condition.GreaterEqualThan(field, timestamp)
				case params.LessThanOrEquals:
					clause = condition.LessEqualThan(field, timestamp)
				default:
					return nil, services.ErrInvalidQuery
				}
			default:
				return nil, services.ErrInvalidQuery
			}
			if filter.SetOperator == params.FilterOr {
				orClauses = append(orClauses, clause)
			} else {
				andClauses = append(andClauses, clause)
			}
		}
		if len(andClauses) > 0 {
			whereClause.AddWhereExpr(condition.Args, andClauses...)
		}
		if len(orClauses) > 0 {
			whereClause.AddWhereExpr(condition.Args, condition.Or(orClauses...))
		}
	}
	return whereClause, nil
}

func buildAggregationSort(sortItems params.SortItems) ([]string, error) {
	var (
		order = make([]string, 0, len(sortItems)+1)
		hasID bool
	)
	if len(sortItems) == 0 {
		order = append(order, aggregationColumnCreatedAt+" desc")
	}
	for _, item := range sortItems {
		if item.Direction != params.Ascending && item.Direction != params.Descending {
			return nil, services.ErrInvalidQuery
		}
		switch item.Field {
		case aggregationColumnID:
			hasID = true
		case aggregationColumnCreatedAt, aggregationColumnUpdatedAt, aggregationColumnMetricValue:
		default:
			return nil, services.ErrInvalidQuery
		}
		order = append(order, item.Field+" "+string(item.Direction))
	}
	if !hasID {
		order = append(order, aggregationColumnID+" asc")
	}
	return append(order, aggregationColumnRunID, aggregationColumnSchemaExtensionID, aggregationColumnMetricType, aggregationColumnMetricName), nil
}

func toAggregationCounts(row dataQualityCountsRow) services.AggregationCounts {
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
	var results []services.AggregationCounts

	if records, count, err := s.listDataQualityCounts(ctx, environmentIDs, queryFilters, sortItems, skip, limit, dataQualityStatsColumnSchemaExtensionID); err != nil || len(records) == 0 {
		return nil, count, err
	} else {
		for _, record := range records {
			results = append(results, toAggregationCounts(record))
		}
		return results, count, nil
	}
}
