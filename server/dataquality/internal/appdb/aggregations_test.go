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

package appdb_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/appdb"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	aggregationProjection = "SELECT CASE WHEN scope.environment_kind_id IS NOT NULL THEN id END AS id, run_id, schema_extension_id, scope.environment_kind_id AS schema_environment_kind_id, metric_type, metric_name, SUM(metric_value) AS metric_value, MIN(kind_id) AS kind_id, MIN(created_at) AS created_at, MAX(updated_at) AS updated_at"
	aggregationSource     = " FROM data_quality_aggregations, (VALUES ($1::integer)) AS scope(environment_kind_id) WHERE (scope.environment_kind_id IS NULL OR schema_environment_kind_id = scope.environment_kind_id) AND deleted_at IS NULL"
	metricIdentity        = "run_id, schema_extension_id, metric_type, metric_name"
	aggregationGroupBy    = " GROUP BY CASE WHEN scope.environment_kind_id IS NOT NULL THEN id END, scope.environment_kind_id, " + metricIdentity
	timeWindowGroups      = aggregationSource + " AND created_at >= $2 AND created_at <= $3" + aggregationGroupBy
	listSQL               = aggregationProjection + timeWindowGroups + " ORDER BY created_at desc, id asc, " + metricIdentity + " LIMIT $4 OFFSET $5"
	countSQL              = "SELECT COUNT(*) FROM (SELECT 1" + timeWindowGroups + ") AS metric_groups"
)

func TestStore_ListAggregations(t *testing.T) {
	t.Parallel()
	var (
		ctx               = context.Background()
		start             = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		end               = start.Add(time.Hour)
		environmentKindID = new(int32(10))
		driverError       = &pgconn.PgError{Code: "08006", Message: "connection failed"}
		columns           = []string{"id", "run_id", "schema_extension_id", "schema_environment_kind_id", "metric_type", "metric_name", "metric_value", "kind_id", "created_at", "updated_at"}
		record            = services.Aggregation{ID: new(int32(1)), RunID: "run", SchemaExtensionID: 42, SchemaEnvironmentKindID: new(int32(10)), MetricType: "count", MetricName: "nodes", MetricValue: 1.5, CreatedAt: start, UpdatedAt: end}
		query             = params.Filters{
			"created_at": {{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: start.Format(time.RFC3339Nano)}, {Field: "created_at", Operator: params.LessThanOrEquals, Value: end.Format(time.RFC3339Nano)}},
		}
	)
	testCases := []struct {
		name              string
		environmentKindID *int32
		query             params.Filters
		sort              params.SortItems
		setupMock         func(pgxmock.PgxPoolIface)
		expected          []services.Aggregation
		count             int
		expectedErr       error
		errText           string
	}{
		{name: "default sort and total count", environmentKindID: environmentKindID, query: query, setupMock: func(pool pgxmock.PgxPoolIface) {
			pool.ExpectQuery(listSQL).WithArgs(new(int32(10)), start, end, 7, 3).WillReturnRows(pool.NewRows(columns).AddRow(int32(1), "run", int32(42), int32(10), "count", "nodes", 1.5, nil, start, end))
			pool.ExpectQuery(countSQL).WithArgs(new(int32(10)), start, end).WillReturnRows(pool.NewRows([]string{"count"}).AddRow(42))
		}, expected: []services.Aggregation{record}, count: 42},
		{name: "empty results stay nil", environmentKindID: environmentKindID, query: query, setupMock: func(pool pgxmock.PgxPoolIface) {
			pool.ExpectQuery(listSQL).WithArgs(new(int32(10)), start, end, 7, 3).WillReturnRows(pool.NewRows(columns))
			pool.ExpectQuery(countSQL).WithArgs(new(int32(10)), start, end).WillReturnRows(pool.NewRows([]string{"count"}).AddRow(0))
		}},
		{name: "query error is opaque", environmentKindID: environmentKindID, query: query, setupMock: func(pool pgxmock.PgxPoolIface) {
			pool.ExpectQuery(listSQL).WithArgs(new(int32(10)), start, end, 7, 3).WillReturnError(driverError)
		}, errText: "listing data quality aggregations"},
		{name: "scan error is opaque", environmentKindID: environmentKindID, query: query, setupMock: func(pool pgxmock.PgxPoolIface) {
			pool.ExpectQuery(listSQL).WithArgs(new(int32(10)), start, end, 7, 3).WillReturnRows(pool.NewRows(columns).AddRow(int32(1), "run", int32(42), int32(10), "count", "nodes", 1.5, nil, start, end).RowError(0, driverError))
		}, errText: "reading data quality aggregations"},
		{name: "count error is opaque", environmentKindID: environmentKindID, query: query, setupMock: func(pool pgxmock.PgxPoolIface) {
			pool.ExpectQuery(listSQL).WithArgs(new(int32(10)), start, end, 7, 3).WillReturnRows(pool.NewRows(columns))
			pool.ExpectQuery(countSQL).WithArgs(new(int32(10)), start, end).WillReturnError(driverError)
		}, errText: "counting data quality aggregations"},
		{name: "count scan error is opaque", environmentKindID: environmentKindID, query: query, setupMock: func(pool pgxmock.PgxPoolIface) {
			pool.ExpectQuery(listSQL).WithArgs(new(int32(10)), start, end, 7, 3).WillReturnRows(pool.NewRows(columns))
			pool.ExpectQuery(countSQL).WithArgs(new(int32(10)), start, end).WillReturnRows(pool.NewRows([]string{"count"}).AddRow(0).RowError(0, driverError))
		}, errText: "reading data quality aggregation count"},
		{
			name:              "pages metrics by value and counts all matching names",
			environmentKindID: environmentKindID,
			query: params.Filters{
				"metric_name": {
					{Field: "metric_name", Operator: params.Equals, Value: "User", SetOperator: params.FilterOr},
					{Field: "metric_name", Operator: params.Equals, Value: "Computer", SetOperator: params.FilterOr},
				},
				"metric_type": {{Field: "metric_type", Operator: params.Equals, Value: "node"}},
				"run_id":      {{Field: "run_id", Operator: params.Equals, Value: "run"}},
			},
			sort: params.SortItems{{Field: "metric_value", Direction: params.Descending}},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				const groups = aggregationSource + " AND (metric_name = $2 OR metric_name = $3) AND metric_type = $4 AND run_id = $5" + aggregationGroupBy
				pool.ExpectQuery(aggregationProjection+groups+" ORDER BY metric_value desc, id asc, "+metricIdentity+" LIMIT $6 OFFSET $7").
					WithArgs(new(int32(10)), "User", "Computer", "node", "run", 7, 3).WillReturnRows(pool.NewRows(columns))
				pool.ExpectQuery("SELECT COUNT(*) FROM (SELECT 1"+groups+") AS metric_groups").WithArgs(new(int32(10)), "User", "Computer", "node", "run").
					WillReturnRows(pool.NewRows([]string{"count"}).AddRow(2))
			},
			count: 2,
		},
		{
			name: "groups predicates using the supplied set operators",
			query: params.Filters{
				"metric_name": {{Field: "metric_name", Operator: params.Equals, Value: "User", SetOperator: params.FilterAnd}},
				"run_id": {
					{Field: "run_id", Operator: params.Equals, Value: "first", SetOperator: params.FilterOr},
					{Field: "run_id", Operator: params.Equals, Value: "second", SetOperator: params.FilterOr},
				},
			},
			setupMock: func(pool pgxmock.PgxPoolIface) {
				const groups = aggregationSource + " AND metric_name = $2 AND (run_id = $3 OR run_id = $4)" + aggregationGroupBy
				pool.ExpectQuery(aggregationProjection+groups+" ORDER BY created_at desc, id asc, "+metricIdentity+" LIMIT $5 OFFSET $6").
					WithArgs((*int32)(nil), "User", "first", "second", 7, 3).WillReturnRows(pool.NewRows(columns))
				pool.ExpectQuery("SELECT COUNT(*) FROM (SELECT 1"+groups+") AS metric_groups").WithArgs((*int32)(nil), "User", "first", "second").
					WillReturnRows(pool.NewRows([]string{"count"}).AddRow(0))
			},
		},
		{name: "rejects unknown filter field", query: params.Filters{"unknown": {{Field: "unknown", Operator: params.Equals, Value: "value"}}}, expectedErr: services.ErrInvalidQuery},
		{name: "rejects invalid extension ID", query: params.Filters{"schema_extension_id": {{Field: "schema_extension_id", Operator: params.Equals, Value: "bad"}}}, expectedErr: services.ErrInvalidQuery},
		{name: "rejects ID overflow", query: params.Filters{"schema_extension_id": {{Field: "schema_extension_id", Operator: params.Equals, Value: "2147483648"}}}, expectedErr: services.ErrInvalidQuery},
		{name: "rejects invalid timestamp", query: params.Filters{"created_at": {{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: "bad"}}}, expectedErr: services.ErrInvalidQuery},
		{name: "rejects unsupported timestamp operator", query: params.Filters{"created_at": {{Field: "created_at", Operator: params.Equals, Value: start.Format(time.RFC3339Nano)}}}, expectedErr: services.ErrInvalidQuery},
		{name: "rejects unsafe sort field", sort: params.SortItems{{Field: "created_at; DROP TABLE data_quality_aggregations", Direction: params.Ascending}}, expectedErr: services.ErrInvalidQuery},
		{name: "rejects unsafe sort direction", sort: params.SortItems{{Field: "created_at", Direction: "desc; DROP TABLE data_quality_aggregations"}}, expectedErr: services.ErrInvalidQuery},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			pool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
			require.NoError(t, err)
			defer pool.Close()
			if testCase.setupMock != nil {
				testCase.setupMock(pool)
			}
			records, count, err := appdb.NewStore(pool).ListAggregations(ctx, testCase.environmentKindID, testCase.query, testCase.sort, 3, 7)
			if testCase.expectedErr != nil {
				require.ErrorIs(t, err, testCase.expectedErr)
			} else if testCase.errText != "" {
				require.ErrorContains(t, err, testCase.errText)
				assert.NotErrorIs(t, err, driverError)
				var postgresError *pgconn.PgError
				assert.False(t, errors.As(err, &postgresError))
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, testCase.expected, records)
			assert.Equal(t, testCase.count, count)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_ListAggregationCounts(t *testing.T) {
	t.Parallel()
	const (
		scopedRuns = "SELECT run_id, MIN(created_at) AS created_at FROM data_quality_stats WHERE deleted_at IS NULL AND environment_id = ANY($1) AND (schema_extension_id = $2) GROUP BY run_id HAVING MIN(created_at) >= $3 AND MIN(created_at) <= $4"
		listCounts = "WITH matching_runs AS (" + scopedRuns + "), " +
			"paged_runs AS (SELECT run_id, created_at FROM matching_runs ORDER BY created_at desc, run_id asc LIMIT $5 OFFSET $6), " +
			"run_count AS (SELECT COUNT(*) AS count FROM matching_runs), " +
			"metric_counts AS (SELECT paged_runs.run_id, paged_runs.created_at, MIN(metric_type) AS metric_type, metric_name, SUM(metric_value) AS metric_value, MIN(kind_id) AS kind_id, schema_extension_id " +
			"FROM data_quality_stats JOIN paged_runs ON data_quality_stats.run_id = paged_runs.run_id WHERE deleted_at IS NULL AND environment_id = ANY($7) AND (schema_extension_id = $8) " +
			"GROUP BY paged_runs.run_id, paged_runs.created_at, metric_name, GROUPING SETS ((schema_extension_id), ())) " +
			"SELECT run_count.count, metric_counts.* FROM run_count LEFT JOIN metric_counts ON TRUE " +
			"ORDER BY created_at desc, run_id asc, schema_extension_id, metric_name"
	)
	var (
		ctx          = context.Background()
		start        = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		end          = start.Add(time.Hour)
		extensionID  = int32(42)
		allowed      = []string{"environment-1"}
		columns      = []string{"count", "run_id", "created_at", "metric_type", "metric_name", "metric_value", "kind_id", "schema_extension_id"}
		runID        = "run"
		metricType   = "node"
		metricName   = "users"
		metricValue  = 5.0
		driverError  = &pgconn.PgError{Code: "08006", Message: "connection failed"}
		queryFilters = params.Filters{
			"schema_extension_id": {{Field: "schema_extension_id", Operator: params.Equals, Value: "42"}},
			"created_at": {
				{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: start.Format(time.RFC3339Nano)},
				{Field: "created_at", Operator: params.LessThanOrEquals, Value: end.Format(time.RFC3339Nano)},
			},
		}
		testCases = []struct {
			name      string
			limit     int
			setupMock func(pgxmock.PgxPoolIface)
			rows      []services.AggregationCounts
			count     int
			errText   string
		}{
			{
				name:  "applies the same scope to the run page and its metrics",
				limit: 1,
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(listCounts).WithArgs(allowed, extensionID, start, end, 1, 1, allowed, extensionID).
						WillReturnRows(pool.NewRows(columns).
							AddRow(4, &runID, &start, &metricType, &metricName, &metricValue, nil, &extensionID).
							AddRow(4, &runID, &start, &metricType, &metricName, &metricValue, nil, nil))
				},
				rows: []services.AggregationCounts{
					{RunID: runID, CreatedAt: start, SchemaExtensionID: &extensionID, MetricType: metricType, MetricName: metricName, MetricValue: metricValue},
					{RunID: runID, CreatedAt: start, MetricType: metricType, MetricName: metricName, MetricValue: metricValue},
				},
				count: 4,
			},
			{
				name: "zero limit returns only the count",
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(listCounts).WithArgs(allowed, extensionID, start, end, 0, 1, allowed, extensionID).
						WillReturnRows(pool.NewRows(columns).AddRow(4, nil, nil, nil, nil, nil, nil, nil))
				},
				count: 4,
			},
			{
				name:  "query failure is opaque",
				limit: 1,
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(listCounts).WithArgs(allowed, extensionID, start, end, 1, 1, allowed, extensionID).WillReturnError(driverError)
				},
				errText: "listing data quality counts",
			},
			{
				name:  "metric scan failure is opaque",
				limit: 1,
				setupMock: func(pool pgxmock.PgxPoolIface) {
					pool.ExpectQuery(listCounts).WithArgs(allowed, extensionID, start, end, 1, 1, allowed, extensionID).
						WillReturnRows(pool.NewRows(columns).AddRow(4, &runID, &start, &metricType, &metricName, &metricValue, nil, nil).RowError(0, driverError))
				},
				errText: "reading data quality counts",
			},
		}
	)

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			pool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
			require.NoError(t, err)
			defer pool.Close()
			testCase.setupMock(pool)
			rows, count, err := appdb.NewStore(pool).ListAggregationCounts(ctx, allowed, queryFilters, nil, 1, testCase.limit)
			if testCase.errText != "" {
				var postgresError *pgconn.PgError
				require.ErrorContains(t, err, testCase.errText)
				assert.NotErrorIs(t, err, driverError)
				assert.NotErrorAs(t, err, &postgresError)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, testCase.rows, rows)
			assert.Equal(t, testCase.count, count)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}
