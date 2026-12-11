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

func TestStore_ListDataQualityStatsCounts(t *testing.T) {
	t.Parallel()
	const listCounts = `WITH matching_runs AS (SELECT run_id, MIN(created_at) AS created_at FROM data_quality_stats
		WHERE deleted_at IS NULL AND environment_id = ANY($1) AND (environment_id = $2) GROUP BY run_id HAVING MIN(created_at) >= $3),
		paged_runs AS (SELECT run_id, created_at FROM matching_runs ORDER BY created_at desc, run_id asc LIMIT $4 OFFSET $5),
	run_count AS (SELECT COUNT(*) AS count FROM matching_runs),
	metric_counts AS (SELECT paged_runs.run_id, paged_runs.created_at,
		MIN(metric_type) AS metric_type, metric_name, SUM(metric_value) AS metric_value, MIN(kind_id) AS kind_id,
		environment_id, schema_extension_id, schema_environment_kind_id
		FROM data_quality_stats JOIN paged_runs ON data_quality_stats.run_id = paged_runs.run_id
		WHERE deleted_at IS NULL AND environment_id = ANY($6) AND (environment_id = $7)
		GROUP BY paged_runs.run_id, paged_runs.created_at, metric_name, GROUPING SETS ((environment_id, schema_extension_id, schema_environment_kind_id), ()))
	SELECT run_count.count, metric_counts.* FROM run_count LEFT JOIN metric_counts ON TRUE
	ORDER BY created_at desc, run_id asc, environment_id, schema_extension_id, schema_environment_kind_id, metric_name`
	var (
		start             = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		runID             = "run"
		environmentID     = "environment-1"
		extensionID       = int32(42)
		environmentKindID = int32(10)
		metricType        = "node"
		metricName        = "users"
		metricValue       = 5.0
		allowed           = []string{environmentID}
		columns           = []string{"count", "run_id", "created_at", "metric_type", "metric_name", "metric_value", "kind_id", "environment_id", "schema_extension_id", "schema_environment_kind_id"}
		arguments         = []any{allowed, environmentID, start, 1, 1, allowed, environmentID}
		driverError       = &pgconn.PgError{Code: "08006", Message: "connection failed"}
		queryFilters      = params.Filters{
			"environment_id": {{Field: "environment_id", Operator: params.Equals, Value: environmentID}},
			"created_at":     {{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: start.Format(time.RFC3339Nano)}},
		}
	)
	for _, testCase := range []struct {
		name      string
		setupMock func(pgxmock.PgxPoolIface)
		rows      []services.DataQualityStatsCounts
		count     int
		errText   string
	}{
		{
			name: "applies the requested environment and ETAC scope to both rollups",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(listCounts).WithArgs(arguments...).WillReturnRows(pool.NewRows(columns).
					AddRow(4, &runID, &start, &metricType, &metricName, &metricValue, nil, &environmentID, &extensionID, &environmentKindID).
					AddRow(4, &runID, &start, &metricType, &metricName, &metricValue, nil, nil, nil, nil))
			},
			rows: []services.DataQualityStatsCounts{
				{RunID: runID, CreatedAt: start, EnvironmentID: &environmentID, SchemaExtensionID: &extensionID, SchemaEnvironmentKindID: &environmentKindID, MetricType: metricType, MetricName: metricName, MetricValue: metricValue},
				{RunID: runID, CreatedAt: start, MetricType: metricType, MetricName: metricName, MetricValue: metricValue},
			},
			count: 4,
		},
		{
			name: "query failure is opaque", errText: "listing data quality counts",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(listCounts).WithArgs(arguments...).WillReturnError(driverError)
			},
		},
		{
			name: "row failure is opaque", errText: "reading data quality counts",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(listCounts).WithArgs(arguments...).WillReturnRows(pool.NewRows(columns).
					AddRow(4, nil, nil, nil, nil, nil, nil, nil, nil, nil).RowError(0, driverError))
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			pool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
			require.NoError(t, err)
			t.Cleanup(pool.Close)
			testCase.setupMock(pool)

			rows, count, err := appdb.NewStore(pool).ListDataQualityStatsCounts(t.Context(), allowed, queryFilters, nil, 1, 1)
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
