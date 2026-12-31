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

//go:build integration

package appdb_test

import (
	"testing"
	"time"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/appdb"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
	"github.com/specterops/bloodhound/server/internal/servertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_ListDataQualityStatsCounts_Integration(t *testing.T) {
	var (
		ctx              = t.Context()
		pool             = servertest.NewDatabase(t).Pool()
		store            = appdb.NewStore(pool)
		start            = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		allowed          = "allowed"
		other            = "other"
		extensionID      = int32(42)
		otherExtensionID = int32(43)
		kindID           int32
		otherKindID      int32
	)
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO kind (name) VALUES ('StatsCountsEnvironment') RETURNING id").Scan(&kindID))
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO kind (name) VALUES ('OtherStatsCountsEnvironment') RETURNING id").Scan(&otherKindID))
	_, err := pool.Exec(ctx, `INSERT INTO data_quality_stats
		(run_id, schema_extension_id, schema_environment_kind_id, environment_id, metric_type, metric_name, metric_value, created_at, deleted_at) VALUES
		('a', 42, $1, 'allowed', 'node', 'users', 1.5, $3, NULL),
		('a', 42, $1, 'allowed', 'node', 'users', 2.5, $3 + interval '1 second', NULL),
		('a', 43, $2, 'other', 'node', 'users', 5, $3, NULL),
		('a', 42, $1, 'allowed', 'node', 'users', 100, $3, $3),
		('b', 42, $1, 'allowed', 'node', 'users', 10, $3, NULL),
		('c', 43, $2, 'other', 'node', 'users', 20, $3, NULL),
		('older', 42, $1, 'allowed', 'node', 'users', 8, $3 - interval '1 second', NULL),
		('older', 42, $1, 'allowed', 'node', 'users', 7, $3, NULL)`, kindID, otherKindID, start)
	require.NoError(t, err)

	metric := func(runID string, environmentID *string, extensionID, environmentKindID *int32, value float64) services.DataQualityStatsCounts {
		return services.DataQualityStatsCounts{
			RunID: runID, CreatedAt: start, EnvironmentID: environmentID, SchemaExtensionID: extensionID, SchemaEnvironmentKindID: environmentKindID,
			MetricType: "node", MetricName: "users", MetricValue: value,
		}
	}
	for _, testCase := range []struct {
		name         string
		environments []string
		environment  string
		skip         int
		metrics      []services.DataQualityStatsCounts
		count        int
	}{
		{
			name: "pages complete runs and includes metrics after the run timestamp", count: 3,
			metrics: []services.DataQualityStatsCounts{
				metric("a", &allowed, &extensionID, &kindID, 4),
				metric("a", &other, &otherExtensionID, &otherKindID, 5),
				metric("a", nil, nil, nil, 9),
			},
		},
		{
			name: "ETAC scopes both totals and the run count", environments: []string{allowed}, count: 2,
			metrics: []services.DataQualityStatsCounts{metric("a", &allowed, &extensionID, &kindID, 4), metric("a", nil, nil, nil, 4)},
		},
		{
			name: "an explicit environment narrows the ETAC scope", environments: []string{allowed, other}, environment: other, count: 2,
			metrics: []services.DataQualityStatsCounts{metric("a", &other, &otherExtensionID, &otherKindID, 5), metric("a", nil, nil, nil, 5)},
		},
		{name: "only runs visible through ETAC can appear on later pages", environments: []string{allowed}, skip: 2, count: 2},
		{name: "empty scope matches no runs", environments: []string{}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			queryFilters := params.Filters{"created_at": {
				{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: start.Format(time.RFC3339Nano)},
				{Field: "created_at", Operator: params.LessThanOrEquals, Value: start.Format(time.RFC3339Nano)},
			}}
			if testCase.environment != "" {
				queryFilters["environment_id"] = []params.Filter{{Field: "environment_id", Operator: params.Equals, Value: testCase.environment}}
			}
			rows, count, err := store.ListDataQualityStatsCounts(ctx, testCase.environments, queryFilters, nil, testCase.skip, 1)
			require.NoError(t, err)
			assert.Equal(t, testCase.count, count)
			for index := range rows {
				rows[index].CreatedAt = rows[index].CreatedAt.UTC()
			}
			assert.ElementsMatch(t, testCase.metrics, rows)
		})
	}
}
