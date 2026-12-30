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
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/server/audit/internal/appdb"
	"github.com/specterops/bloodhound/server/audit/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// currentMonth returns midnight UTC on the first day of the current month.
func currentMonth() time.Time {
	var now = time.Now().UTC()

	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// insertAuditEvent inserts an audit event created at createdAt with status, and returns its id.
func insertAuditEvent(t *testing.T, pool *pgxpool.Pool, createdAt time.Time, status string) int64 {
	t.Helper()

	var id int64

	require.NoError(t, pool.QueryRow(context.Background(), `
		INSERT INTO audit_events (created_at, method, route_template, action, status)
		VALUES ($1, 'GET', '/api/v2/self', 'GetSelf', $2)
		RETURNING id
	`, createdAt, status).Scan(&id))

	return id
}

// auditEventPartitionOf returns the name of the partition that holds the audit event with id.
func auditEventPartitionOf(t *testing.T, pool *pgxpool.Pool, id int64) string {
	t.Helper()

	var partitionName string

	require.NoError(t, pool.QueryRow(context.Background(), `SELECT tableoid::regclass::text FROM audit_events WHERE id = $1`, id).Scan(&partitionName))

	return partitionName
}

// countAuditEvents returns how many audit events have id.
func countAuditEvents(t *testing.T, pool *pgxpool.Pool, id int64) int {
	t.Helper()

	var count int

	require.NoError(t, pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE id = $1`, id).Scan(&count))

	return count
}

func TestAuditEventsMigration_Integration(t *testing.T) {
	var (
		ctx         = context.Background()
		store, pool = setupStore(t)
		thisMonth   = currentMonth()
	)

	months, err := store.ListAuditEventPartitions(ctx)
	require.NoError(t, err)
	assert.Equal(t, []time.Time{thisMonth, thisMonth.AddDate(0, 1, 0), thisMonth.AddDate(0, 2, 0)}, months)

	var (
		id     = insertAuditEvent(t, pool, time.Now().UTC(), "started")
		column struct {
			status     string
			statusCode *int
			fields     string
			actorID    string
		}
	)

	require.NoError(t, pool.QueryRow(ctx, `SELECT status, status_code, fields::text, actor_id FROM audit_events WHERE id = $1`, id).Scan(
		&column.status,
		&column.statusCode,
		&column.fields,
		&column.actorID,
	))
	assert.Equal(t, "started", column.status)
	assert.Nil(t, column.statusCode)
	assert.Equal(t, "{}", column.fields)
	assert.Equal(t, "", column.actorID)
	assert.Equal(t, appdb.AuditEventPartitionName(thisMonth), auditEventPartitionOf(t, pool, id))

	unpartitionedID := insertAuditEvent(t, pool, thisMonth.AddDate(1, 0, 0), "started")
	assert.Equal(t, "audit_events_default", auditEventPartitionOf(t, pool, unpartitionedID))
}

func TestStore_CreateAuditEventPartition_Integration(t *testing.T) {
	var (
		ctx         = context.Background()
		store, pool = setupStore(t)
		futureMonth = currentMonth().AddDate(0, 6, 0)
		strayID     = insertAuditEvent(t, pool, futureMonth.Add(36*time.Hour), "started")
		otherID     = insertAuditEvent(t, pool, futureMonth.AddDate(0, 1, 0), "started")
	)

	require.Equal(t, "audit_events_default", auditEventPartitionOf(t, pool, strayID))

	require.NoError(t, store.CreateAuditEventPartition(ctx, futureMonth))

	assert.Equal(t, appdb.AuditEventPartitionName(futureMonth), auditEventPartitionOf(t, pool, strayID), "rows in the new month move out of the default partition")
	assert.Equal(t, "audit_events_default", auditEventPartitionOf(t, pool, otherID), "rows in other months stay in the default partition")

	require.NoError(t, store.CreateAuditEventPartition(ctx, futureMonth), "creating an existing partition is a no-op")

	newID := insertAuditEvent(t, pool, futureMonth.Add(48*time.Hour), "started")
	assert.Equal(t, appdb.AuditEventPartitionName(futureMonth), auditEventPartitionOf(t, pool, newID))

	months, err := store.ListAuditEventPartitions(ctx)
	require.NoError(t, err)
	assert.Contains(t, months, futureMonth)
}

func TestStore_DropAuditEventPartition_Integration(t *testing.T) {
	var (
		ctx         = context.Background()
		store, pool = setupStore(t)
		oldMonth    = currentMonth().AddDate(0, -5, 0)
	)

	require.NoError(t, store.CreateAuditEventPartition(ctx, oldMonth))
	id := insertAuditEvent(t, pool, oldMonth.Add(time.Hour), "success")
	require.Equal(t, appdb.AuditEventPartitionName(oldMonth), auditEventPartitionOf(t, pool, id))

	require.NoError(t, store.DropAuditEventPartition(ctx, oldMonth))

	assert.Zero(t, countAuditEvents(t, pool, id))
	months, err := store.ListAuditEventPartitions(ctx)
	require.NoError(t, err)
	assert.NotContains(t, months, oldMonth)

	require.NoError(t, store.DropAuditEventPartition(ctx, oldMonth), "dropping a missing partition is a no-op")
}

func TestStore_DeleteDefaultAuditEventsBefore_Integration(t *testing.T) {
	var (
		ctx         = context.Background()
		store, pool = setupStore(t)
		cutoff      = currentMonth().AddDate(0, -3, 0)
		expiredID   = insertAuditEvent(t, pool, cutoff.Add(-time.Hour), "success")
		keptID      = insertAuditEvent(t, pool, currentMonth().AddDate(1, 0, 0), "success")
	)

	deletedCount, err := store.DeleteDefaultAuditEventsBefore(ctx, cutoff)

	require.NoError(t, err)
	assert.Equal(t, int64(1), deletedCount)
	assert.Zero(t, countAuditEvents(t, pool, expiredID))
	assert.Equal(t, 1, countAuditEvents(t, pool, keptID))
}

func TestStore_MarkStartedAuditEventsIncomplete_Integration(t *testing.T) {
	var (
		ctx         = context.Background()
		store, pool = setupStore(t)
		now         = time.Now().UTC()
		staleID     = insertAuditEvent(t, pool, now.Add(-25*time.Hour), "started")
		recentID    = insertAuditEvent(t, pool, now.Add(-3*time.Hour), "started")
		finishedID  = insertAuditEvent(t, pool, now.Add(-25*time.Hour), "success")
	)

	markedCount, err := store.MarkStartedAuditEventsIncomplete(ctx, now.Add(-24*time.Hour))

	require.NoError(t, err)
	assert.Equal(t, int64(1), markedCount)

	for id, expectedStatus := range map[int64]string{staleID: "incomplete", recentID: "started", finishedID: "success"} {
		var status string

		require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM audit_events WHERE id = $1`, id).Scan(&status))
		assert.Equal(t, expectedStatus, status, "audit event %d", id)
	}
}

func TestEventMaintenance_MaintainPartitions_Integration(t *testing.T) {
	var (
		ctx         = context.Background()
		store, pool = setupStore(t)
		thisMonth   = currentMonth()
		expiredID   int64
		keptID      int64
	)

	require.NoError(t, store.CreateAuditEventPartition(ctx, thisMonth.AddDate(0, -4, 0)))
	require.NoError(t, store.CreateAuditEventPartition(ctx, thisMonth.AddDate(0, -3, 0)))
	expiredID = insertAuditEvent(t, pool, thisMonth.AddDate(0, -4, 0), "success")
	keptID = insertAuditEvent(t, pool, thisMonth.AddDate(0, -3, 0), "success")

	require.NoError(t, services.NewEventMaintenance(store).MaintainPartitions(ctx, time.Now().UTC()))

	months, err := store.ListAuditEventPartitions(ctx)
	require.NoError(t, err)
	assert.Equal(t, []time.Time{
		thisMonth.AddDate(0, -3, 0),
		thisMonth,
		thisMonth.AddDate(0, 1, 0),
		thisMonth.AddDate(0, 2, 0),
	}, months)
	assert.Zero(t, countAuditEvents(t, pool, expiredID))
	assert.Equal(t, 1, countAuditEvents(t, pool, keptID))
}
