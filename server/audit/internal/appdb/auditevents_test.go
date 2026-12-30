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

package appdb_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v6"
	"github.com/specterops/bloodhound/server/audit/internal/appdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// expectedPartitionExistsSQL checks whether a partition table exists.
	expectedPartitionExistsSQL = `SELECT to_regclass($1) IS NOT NULL`

	// expectedCreatePartitionSQL creates the December 2026 partition as a plain table.
	expectedCreatePartitionSQL = `CREATE TABLE "audit_events_2026_12" (LIKE "audit_events" INCLUDING DEFAULTS)`

	// expectedMovePartitionRowsSQL moves December 2026 rows out of the default partition.
	expectedMovePartitionRowsSQL = `WITH moved AS (DELETE FROM "audit_events_default" WHERE created_at >= $1 AND created_at < $2 RETURNING *) INSERT INTO "audit_events_2026_12" SELECT * FROM moved`

	// expectedAttachPartitionSQL attaches the December 2026 partition.
	expectedAttachPartitionSQL = `ALTER TABLE "audit_events" ATTACH PARTITION "audit_events_2026_12" FOR VALUES FROM ('2026-12-01') TO ('2027-01-01')`

	// expectedListPartitionsSQL lists the partitions of audit_events.
	expectedListPartitionsSQL = `SELECT child.relname::text FROM pg_inherits JOIN pg_class parent ON pg_inherits.inhparent = parent.oid JOIN pg_class child ON pg_inherits.inhrelid = child.oid WHERE parent.relname = $1 ORDER BY child.relname`

	// expectedDropPartitionSQL drops the December 2026 partition.
	expectedDropPartitionSQL = `DROP TABLE IF EXISTS "audit_events_2026_12"`

	// expectedDeleteDefaultSQL deletes expired rows from the default partition.
	expectedDeleteDefaultSQL = `DELETE FROM "audit_events_default" WHERE created_at < $1`

	// expectedMarkIncompleteSQL marks stale started rows as incomplete.
	expectedMarkIncompleteSQL = `UPDATE audit_events SET status = $1 WHERE status = $2 AND created_at < $3`
)

// newMockPool returns a pgxmock pool that matches SQL exactly and is closed when the test ends.
func newMockPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()

	pool, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return pool
}

func TestAuditEventPartitionName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "audit_events_2026_12", appdb.AuditEventPartitionName(time.Date(2026, time.December, 28, 15, 0, 0, 0, time.UTC)))
	assert.Equal(t, "audit_events_2027_01", appdb.AuditEventPartitionName(time.Date(2026, time.December, 31, 20, 0, 0, 0, time.FixedZone("UTC-5", -5*60*60))))
}

func TestStore_CreateAuditEventPartition(t *testing.T) {
	t.Parallel()

	var (
		ctx            = context.Background()
		month          = time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC)
		partitionStart = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
		partitionEnd   = time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
		databaseErr    = errors.New("database unavailable")
	)

	tests := []struct {
		name          string
		setupMocks    func(pool pgxmock.PgxPoolIface)
		expectedError error
	}{
		{
			name: "Success: existing partition is left alone",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedPartitionExistsSQL).WithArgs("audit_events_2026_12").WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
			},
		},
		{
			name: "Success: missing partition is created, filled from the default partition and attached",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedPartitionExistsSQL).WithArgs("audit_events_2026_12").WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
				pool.ExpectBeginTx(pgx.TxOptions{})
				pool.ExpectExec(expectedCreatePartitionSQL).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
				pool.ExpectExec(expectedMovePartitionRowsSQL).WithArgs(partitionStart, partitionEnd).WillReturnResult(pgxmock.NewResult("INSERT", 2))
				pool.ExpectExec(expectedAttachPartitionSQL).WillReturnResult(pgxmock.NewResult("ALTER TABLE", 0))
				pool.ExpectCommit()
				pool.ExpectRollback()
			},
		},
		{
			name: "Error: existence check fails",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedPartitionExistsSQL).WithArgs("audit_events_2026_12").WillReturnError(databaseErr)
			},
			expectedError: databaseErr,
		},
		{
			name: "Error: transaction cannot begin",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedPartitionExistsSQL).WithArgs("audit_events_2026_12").WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
				pool.ExpectBeginTx(pgx.TxOptions{}).WillReturnError(databaseErr)
			},
			expectedError: databaseErr,
		},
		{
			name: "Error: moving default rows fails and the transaction rolls back",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedPartitionExistsSQL).WithArgs("audit_events_2026_12").WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
				pool.ExpectBeginTx(pgx.TxOptions{})
				pool.ExpectExec(expectedCreatePartitionSQL).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
				pool.ExpectExec(expectedMovePartitionRowsSQL).WithArgs(partitionStart, partitionEnd).WillReturnError(databaseErr)
				pool.ExpectRollback()
			},
			expectedError: databaseErr,
		},
		{
			name: "Error: attaching the partition fails and the transaction rolls back",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedPartitionExistsSQL).WithArgs("audit_events_2026_12").WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
				pool.ExpectBeginTx(pgx.TxOptions{})
				pool.ExpectExec(expectedCreatePartitionSQL).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
				pool.ExpectExec(expectedMovePartitionRowsSQL).WithArgs(partitionStart, partitionEnd).WillReturnResult(pgxmock.NewResult("INSERT", 0))
				pool.ExpectExec(expectedAttachPartitionSQL).WillReturnError(databaseErr)
				pool.ExpectRollback()
			},
			expectedError: databaseErr,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			pool := newMockPool(t)
			testCase.setupMocks(pool)

			err := appdb.NewStore(pool).CreateAuditEventPartition(ctx, month)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_ListAuditEventPartitions(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		databaseErr = errors.New("database unavailable")
	)

	tests := []struct {
		name           string
		setupMocks     func(pool pgxmock.PgxPoolIface)
		expectedMonths []time.Time
		expectedError  error
	}{
		{
			name: "Success: returns monthly partitions and skips the default and unrecognized names",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedListPartitionsSQL).WithArgs("audit_events").WillReturnRows(
					pgxmock.NewRows([]string{"relname"}).
						AddRow("audit_events_2026_11").
						AddRow("audit_events_2026_12").
						AddRow("audit_events_default").
						AddRow("audit_events_backup"),
				)
			},
			expectedMonths: []time.Time{
				time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC),
				time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name: "Success: no partitions returns an empty list",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedListPartitionsSQL).WithArgs("audit_events").WillReturnRows(pgxmock.NewRows([]string{"relname"}))
			},
			expectedMonths: []time.Time{},
		},
		{
			name: "Error: query fails",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectQuery(expectedListPartitionsSQL).WithArgs("audit_events").WillReturnError(databaseErr)
			},
			expectedError: databaseErr,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			pool := newMockPool(t)
			testCase.setupMocks(pool)

			months, err := appdb.NewStore(pool).ListAuditEventPartitions(ctx)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
				assert.Nil(t, months)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expectedMonths, months)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_DropAuditEventPartition(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		month       = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
		databaseErr = errors.New("database unavailable")
	)

	tests := []struct {
		name          string
		setupMocks    func(pool pgxmock.PgxPoolIface)
		expectedError error
	}{
		{
			name: "Success: drops the partition",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDropPartitionSQL).WillReturnResult(pgxmock.NewResult("DROP TABLE", 0))
			},
		},
		{
			name: "Error: drop fails",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDropPartitionSQL).WillReturnError(databaseErr)
			},
			expectedError: databaseErr,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			pool := newMockPool(t)
			testCase.setupMocks(pool)

			err := appdb.NewStore(pool).DropAuditEventPartition(ctx, month)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_DeleteDefaultAuditEventsBefore(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		cutoff      = time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)
		databaseErr = errors.New("database unavailable")
	)

	tests := []struct {
		name          string
		setupMocks    func(pool pgxmock.PgxPoolIface)
		expectedCount int64
		expectedError error
	}{
		{
			name: "Success: returns the number of deleted rows",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeleteDefaultSQL).WithArgs(cutoff).WillReturnResult(pgxmock.NewResult("DELETE", 3))
			},
			expectedCount: 3,
		},
		{
			name: "Error: delete fails",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedDeleteDefaultSQL).WithArgs(cutoff).WillReturnError(databaseErr)
			},
			expectedError: databaseErr,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			pool := newMockPool(t)
			testCase.setupMocks(pool)

			deletedCount, err := appdb.NewStore(pool).DeleteDefaultAuditEventsBefore(ctx, cutoff)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, testCase.expectedCount, deletedCount)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestStore_MarkStartedAuditEventsIncomplete(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		cutoff      = time.Date(2026, time.December, 28, 14, 45, 0, 0, time.UTC)
		databaseErr = errors.New("database unavailable")
	)

	tests := []struct {
		name          string
		setupMocks    func(pool pgxmock.PgxPoolIface)
		expectedCount int64
		expectedError error
	}{
		{
			name: "Success: returns the number of marked rows",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedMarkIncompleteSQL).WithArgs("incomplete", "started", cutoff).WillReturnResult(pgxmock.NewResult("UPDATE", 5))
			},
			expectedCount: 5,
		},
		{
			name: "Error: update fails",
			setupMocks: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectExec(expectedMarkIncompleteSQL).WithArgs("incomplete", "started", cutoff).WillReturnError(databaseErr)
			},
			expectedError: databaseErr,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			pool := newMockPool(t)
			testCase.setupMocks(pool)

			markedCount, err := appdb.NewStore(pool).MarkStartedAuditEventsIncomplete(ctx, cutoff)

			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, testCase.expectedCount, markedCount)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}
