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
	"context"
	"maps"
	"strconv"
	"testing"
	"time"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/dataquality/internal/appdb"
	"github.com/specterops/bloodhound/server/dataquality/internal/services"
	"github.com/specterops/bloodhound/server/internal/servertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_ListAggregations_Integration(t *testing.T) {
	type metric struct {
		runID  string
		name   string
		value  float64
		kindID *int32
	}
	var (
		ctx               = context.Background()
		database          = servertest.NewDatabase(t)
		pool              = database.Pool()
		store             = appdb.NewStore(pool)
		timestamp         = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		kindID            int32
		otherKindID       int32
		user              = metric{"current", "User", 1.25, nil}
		group             = metric{"current", "Group", 1.25, &kindID}
		computer          = metric{"current", "Computer", 2.5, nil}
		groupTotal        = metric{"current", "Group", 12.25, &kindID}
		computerTotal     = metric{"current", "Computer", 12.25, nil}
		previous          = metric{"previous", "User", 8, nil}
		previousSecondRow = metric{"previous", "User", 0.5, nil}
		previousTotal     = metric{"previous", "User", 8.5, nil}
		relation          = metric{"current", "Group", 9, nil}
		other             = metric{"current", "Computer", 10, nil}
		byValue           = params.SortItems{{Field: "metric_value", Direction: params.Descending}}
		currentNodes      = params.Filters{
			"run_id":      {{Field: "run_id", Operator: params.Equals, Value: "current"}},
			"metric_type": {{Field: "metric_type", Operator: params.Equals, Value: "node"}},
		}
	)
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ('AggregationEnvironment') RETURNING id`).Scan(&kindID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ('OtherAggregationEnvironment') RETURNING id`).Scan(&otherKindID))
	// There is no slice write endpoint: seed the persistence-only inputs directly.
	_, err := pool.Exec(ctx, `INSERT INTO data_quality_aggregations (run_id, schema_extension_id, schema_environment_kind_id, metric_type, metric_name, metric_value, kind_id, created_at, updated_at, deleted_at) VALUES
 ('current',42,$1,'node','User',1.25,NULL,$3,$3,NULL),
 ('current',42,$1,'node','Group',1.25,$1,$3,$3,NULL),
 ('current',42,$1,'node','Computer',2.5,NULL,$3,$3,NULL),
 ('previous',42,$1,'node','User',8,NULL,$3,$3,NULL),
 ('previous',42,$1,'node','User',0.5,NULL,$3,$3 + interval '1 second',NULL),
 ('current',42,$1,'relationship','Group',9,NULL,$3,$3,NULL),
 ('current',43,$1,'node','Computer',10,NULL,$3,$3,NULL),
 ('current',42,$2,'node','Group',11,$1,$3,$3,NULL),
 ('current',42,$2,'node','Computer',9.75,NULL,$3,$3,NULL),
 ('older',42,$1,'count','nodes',5,NULL,$3 - interval '1 second',$3,NULL),
 ('newer',42,$1,'count','nodes',6,NULL,$3 + interval '1 second',$3,NULL),
 ('deleted',42,$1,'count','nodes',7,NULL,$3,$3,$3)`, kindID, otherKindID, timestamp)
	require.NoError(t, err)
	extensionID := int32(42)
	namedNodes := maps.Clone(currentNodes)
	namedNodes["metric_name"] = []params.Filter{
		{Field: "metric_name", Operator: params.Equals, Value: "User", SetOperator: params.FilterOr},
		{Field: "metric_name", Operator: params.Equals, Value: "Group", SetOperator: params.FilterOr},
	}
	testCases := []struct {
		name              string
		extensionID       *int32
		environmentKindID *int32
		filters           params.Filters
		sort              params.SortItems
		skip              int
		limit             int
		expected          []metric
		count             int
	}{
		{name: "inclusive bounds exclude deleted and other kinds", environmentKindID: &kindID, expected: []metric{user, group, computer, previous, previousSecondRow, relation, other}, count: 7},
		{name: "extension filter and stable tied timestamps", environmentKindID: &kindID, extensionID: &extensionID, limit: 1, skip: 1, expected: []metric{group}, count: 6},
		{name: "offset without limit", environmentKindID: &kindID, extensionID: &extensionID, skip: 1, expected: []metric{group, computer, previous, previousSecondRow, relation}, count: 6},
		{name: "page beyond end retains total count", environmentKindID: &kindID, limit: 1, skip: 99, count: 7},
		{name: "updated at sorting keeps id tiebreaker", environmentKindID: &kindID, extensionID: &extensionID, sort: params.SortItems{{Field: "updated_at", Direction: params.Ascending}}, expected: []metric{user, group, computer, previous, relation, previousSecondRow}, count: 6},
		{name: "node counts sorted by value then id", environmentKindID: &kindID, extensionID: &extensionID, filters: currentNodes, sort: byValue, limit: 2, expected: []metric{computer, user}, count: 3},
		{name: "next page resumes within tied values", environmentKindID: &kindID, extensionID: &extensionID, filters: currentNodes, sort: byValue, skip: 2, limit: 2, expected: []metric{group}, count: 3},
		{name: "either metric name within the selected run type and extension", environmentKindID: &kindID, extensionID: &extensionID, filters: namedNodes, sort: byValue, expected: []metric{user, group}, count: 2},
		{name: "page beyond matching names retains filtered count", environmentKindID: &kindID, extensionID: &extensionID, filters: namedNodes, sort: byValue, skip: 2, limit: 1, count: 2},
		{name: "groups across kinds within each run extension type and name", sort: byValue, expected: []metric{computerTotal, groupTotal, other, relation, previousTotal, user}, count: 6},
		{name: "pages tied totals by metric identity", extensionID: &extensionID, filters: currentNodes, sort: byValue, skip: 1, limit: 1, expected: []metric{groupTotal}, count: 3},
		{name: "empty page retains matching group count", extensionID: &extensionID, filters: namedNodes, sort: byValue, skip: 2, limit: 1, count: 2},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			queryFilters := params.Filters{
				"created_at": {{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: timestamp.Format(time.RFC3339Nano)}, {Field: "created_at", Operator: params.LessThanOrEquals, Value: timestamp.Format(time.RFC3339Nano)}},
			}
			maps.Copy(queryFilters, testCase.filters)
			if testCase.extensionID != nil {
				queryFilters["schema_extension_id"] = []params.Filter{{Field: "schema_extension_id", Operator: params.Equals, Value: strconv.FormatInt(int64(*testCase.extensionID), 10)}}
			}
			records, count, err := store.ListAggregations(ctx, testCase.environmentKindID, queryFilters, testCase.sort, testCase.skip, testCase.limit)
			require.NoError(t, err)
			assert.Equal(t, testCase.count, count)
			require.Len(t, records, len(testCase.expected))
			for index, record := range records {
				if testCase.environmentKindID == nil {
					assert.Nil(t, record.ID)
					assert.Nil(t, record.SchemaEnvironmentKindID)
				} else {
					assert.NotNil(t, record.ID)
					assert.Equal(t, &kindID, record.SchemaEnvironmentKindID)
				}
				assert.Equal(t, testCase.expected[index], metric{record.RunID, record.MetricName, record.MetricValue, record.KindID})
			}
		})
	}
}

func TestStore_ListAggregationCounts_Integration(t *testing.T) {
	var (
		ctx              = context.Background()
		pool             = servertest.NewDatabase(t).Pool()
		store            = appdb.NewStore(pool)
		start            = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
		later            = start.Add(time.Second)
		ascending        = params.SortItems{{Field: "created_at", Direction: params.Ascending}}
		allowed          = []string{"allowed"}
		extensionID      = int32(42)
		otherExtensionID = int32(43)
		kindID           int32
		otherKindID      int32
	)
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO kind (name) VALUES ('CountEnvironment') RETURNING id").Scan(&kindID))
	require.NoError(t, pool.QueryRow(ctx, "INSERT INTO kind (name) VALUES ('OtherCountEnvironment') RETURNING id").Scan(&otherKindID))
	_, err := pool.Exec(ctx, `INSERT INTO data_quality_stats
 (run_id, schema_extension_id, schema_environment_kind_id, environment_id, metric_type, metric_name, metric_value, kind_id, created_at, deleted_at) VALUES
 ('a', 42, $1, 'allowed', 'node', 'users', 1.5, $1, $3, NULL),
 ('a', 42, $2, 'other', 'relationship', 'users', 2, NULL, $4, NULL),
 ('a', 43, $1, 'allowed', 'node', 'users', 3, $1, $3, NULL),
 ('a', 42, $1, 'allowed', 'node', 'users', 4, $1, $3, $3),
 ('b', 42, $1, 'allowed', 'node', 'users', 5, $1, $3, NULL),
 ('b', 42, $1, 'allowed', 'relationship', 'links', 2, NULL, $3, NULL),
 ('b', 42, $2, 'other', 'relationship', 'links', 3, NULL, $3, NULL),
 ('other', 42, $2, 'other', 'node', 'users', 6, $1, $3, NULL),
 ('older', 42, $1, 'allowed', 'node', 'users', 7, $1, $3 - interval '1 second', NULL),
 ('older', 42, $1, 'allowed', 'node', 'users', 8, $1, $3, NULL),
 ('later', 42, $1, 'allowed', 'node', 'users', 9, $1, $4, NULL)`, kindID, otherKindID, start, later)
	require.NoError(t, err)

	metric := func(runID string, createdAt time.Time, extensionID *int32, value float64) services.AggregationCounts {
		return services.AggregationCounts{
			RunID: runID, CreatedAt: createdAt, SchemaExtensionID: extensionID,
			MetricType: "node", MetricName: "users", MetricValue: value, KindID: &kindID,
		}
	}
	for _, testCase := range []struct {
		name         string
		end          time.Time
		environments []string
		extension    string
		sort         params.SortItems
		skip         int
		limit        int
		metrics      []services.AggregationCounts
		count        int
	}{
		{
			name: "page sums across environment kinds and extensions despite metadata differences", end: start, limit: 1, count: 3,
			metrics: []services.AggregationCounts{metric("a", start, &extensionID, 3.5), metric("a", start, &otherExtensionID, 3), metric("a", start, nil, 6.5)},
		},
		{
			name: "filters scope both totals and the run count", end: start, environments: allowed, extension: "42", limit: 1, count: 2,
			metrics: []services.AggregationCounts{metric("a", start, &extensionID, 1.5), metric("a", start, nil, 1.5)},
		},
		{name: "an extension ID with no raw rows returns no runs", end: start, extension: "999", limit: 1},
		{
			name: "offset moves to the next run and metrics without kinds keep null IDs", end: start, skip: 1, limit: 1, count: 3,
			metrics: []services.AggregationCounts{
				{RunID: "b", CreatedAt: start, SchemaExtensionID: &extensionID, MetricType: "relationship", MetricName: "links", MetricValue: 5},
				metric("b", start, &extensionID, 5),
				{RunID: "b", CreatedAt: start, MetricType: "relationship", MetricName: "links", MetricValue: 5},
				metric("b", start, nil, 5),
			},
		},
		{name: "offset past the end keeps the count", end: start, skip: 3, limit: 1, count: 3},
		{
			name: "ascending sort uses the run timestamp", end: later, sort: ascending, skip: 3, limit: 1, count: 4,
			metrics: []services.AggregationCounts{metric("later", later, &extensionID, 9), metric("later", later, nil, 9)},
		},
		{name: "zero limit returns only the count", end: start, limit: 0, count: 3},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			queryFilters := params.Filters{"created_at": {
				{Field: "created_at", Operator: params.GreaterThanOrEquals, Value: start.Format(time.RFC3339Nano)},
				{Field: "created_at", Operator: params.LessThanOrEquals, Value: testCase.end.Format(time.RFC3339Nano)},
			}}
			if testCase.extension != "" {
				queryFilters["schema_extension_id"] = []params.Filter{{Field: "schema_extension_id", Operator: params.Equals, Value: testCase.extension}}
			}
			rows, count, err := store.ListAggregationCounts(ctx, testCase.environments, queryFilters, testCase.sort, testCase.skip, testCase.limit)
			require.NoError(t, err)
			assert.Equal(t, testCase.count, count)
			for index := range rows {
				rows[index].CreatedAt = rows[index].CreatedAt.UTC()
			}
			assert.ElementsMatch(t, testCase.metrics, rows)
		})
	}
}
