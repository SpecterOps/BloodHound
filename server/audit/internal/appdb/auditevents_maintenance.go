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
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// tableAuditEvents is the partitioned parent table that holds one row per audited request.
	tableAuditEvents = "audit_events"

	// tableAuditEventsDefault is the default partition. It catches rows for any month whose partition does not exist.
	tableAuditEventsDefault = "audit_events_default"

	// auditEventPartitionPrefix starts the name of every monthly audit_events partition.
	auditEventPartitionPrefix = "audit_events_"

	// auditEventPartitionNameFormat is the time layout of a monthly partition's name suffix, for example 2026_12.
	auditEventPartitionNameFormat = "2006_01"

	// auditEventPartitionBoundFormat is the time layout of a partition's range bounds.
	auditEventPartitionBoundFormat = "2006-01-02"

	// auditEventStatusStarted is the status of a row whose outcome has not been written yet.
	auditEventStatusStarted = "started"

	// auditEventStatusIncomplete is the status of a row whose outcome was never written.
	auditEventStatusIncomplete = "incomplete"
)

// AuditEventPartitionName returns the name of the audit_events partition that holds month.
func AuditEventPartitionName(month time.Time) string {
	return auditEventPartitionPrefix + firstOfMonth(month).Format(auditEventPartitionNameFormat)
}

// firstOfMonth returns midnight UTC on the first day of value's month.
func firstOfMonth(value time.Time) time.Time {
	var utcValue = value.UTC()

	return time.Date(utcValue.Year(), utcValue.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// CreateAuditEventPartition creates the audit_events partition for month if it does not exist. Rows for that month
// that already landed in the default partition are moved into the new partition in the same transaction, because
// Postgres refuses to attach a partition while the default partition holds rows in its range.
func (s *Store) CreateAuditEventPartition(ctx context.Context, month time.Time) error {
	var (
		partitionExists bool

		partitionName  = AuditEventPartitionName(month)
		partitionStart = firstOfMonth(month)
		partitionEnd   = partitionStart.AddDate(0, 1, 0)

		partitionIdent = pgx.Identifier{partitionName}.Sanitize()
		parentIdent    = pgx.Identifier{tableAuditEvents}.Sanitize()
		defaultIdent   = pgx.Identifier{tableAuditEventsDefault}.Sanitize()

		partitionExistsSQL = `SELECT to_regclass($1) IS NOT NULL`
		createTableSQL     = fmt.Sprintf(`CREATE TABLE %s (LIKE %s INCLUDING DEFAULTS)`, partitionIdent, parentIdent)
		moveRowsSQL        = fmt.Sprintf(`WITH moved AS (DELETE FROM %s WHERE created_at >= $1 AND created_at < $2 RETURNING *) INSERT INTO %s SELECT * FROM moved`, defaultIdent, partitionIdent)
		attachSQL          = fmt.Sprintf(`ALTER TABLE %s ATTACH PARTITION %s FOR VALUES FROM ('%s') TO ('%s')`, parentIdent, partitionIdent, partitionStart.Format(auditEventPartitionBoundFormat), partitionEnd.Format(auditEventPartitionBoundFormat))
	)

	if rows, err := s.db.Query(ctx, partitionExistsSQL, partitionName); err != nil {
		return fmt.Errorf("checking audit event partition %s: %w", partitionName, err)
	} else if partitionExists, err = pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool]); err != nil {
		return fmt.Errorf("checking audit event partition %s: %w", partitionName, err)
	} else if partitionExists {
		return nil
	}

	transaction, err := s.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("creating audit event partition %s: %w", partitionName, err)
	}
	defer func() { _ = transaction.Rollback(ctx) }()

	if _, err := transaction.Exec(ctx, createTableSQL); err != nil {
		return fmt.Errorf("creating audit event partition %s: %w", partitionName, err)
	} else if _, err := transaction.Exec(ctx, moveRowsSQL, partitionStart, partitionEnd); err != nil {
		return fmt.Errorf("moving default audit events into partition %s: %w", partitionName, err)
	} else if _, err := transaction.Exec(ctx, attachSQL); err != nil {
		return fmt.Errorf("attaching audit event partition %s: %w", partitionName, err)
	} else if err := transaction.Commit(ctx); err != nil {
		return fmt.Errorf("committing audit event partition %s: %w", partitionName, err)
	}

	return nil
}

// ListAuditEventPartitions returns the month of every monthly audit_events partition. The default partition, and any
// partition whose name does not follow the audit_events_YYYY_MM form, is left out.
func (s *Store) ListAuditEventPartitions(ctx context.Context) ([]time.Time, error) {
	const listPartitionsSQL = `SELECT child.relname::text FROM pg_inherits JOIN pg_class parent ON pg_inherits.inhparent = parent.oid JOIN pg_class child ON pg_inherits.inhrelid = child.oid WHERE parent.relname = $1 ORDER BY child.relname`

	var months = []time.Time{}

	if rows, err := s.db.Query(ctx, listPartitionsSQL, tableAuditEvents); err != nil {
		return nil, fmt.Errorf("listing audit event partitions: %w", err)
	} else if partitionNames, err := pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, fmt.Errorf("listing audit event partitions: %w", err)
	} else {
		for _, partitionName := range partitionNames {
			if suffix, found := strings.CutPrefix(partitionName, auditEventPartitionPrefix); !found {
				continue
			} else if month, err := time.Parse(auditEventPartitionNameFormat, suffix); err == nil {
				months = append(months, month)
			}
		}
	}

	return months, nil
}

// DropAuditEventPartition drops the audit_events partition for month, and every row in it, if it exists.
func (s *Store) DropAuditEventPartition(ctx context.Context, month time.Time) error {
	var (
		partitionName = AuditEventPartitionName(month)
		dropSQL       = fmt.Sprintf(`DROP TABLE IF EXISTS %s`, pgx.Identifier{partitionName}.Sanitize())
	)

	if _, err := s.db.Exec(ctx, dropSQL); err != nil {
		return fmt.Errorf("dropping audit event partition %s: %w", partitionName, err)
	}

	return nil
}

// DeleteDefaultAuditEventsBefore deletes rows older than cutoff from the default partition, which partition drops
// never reach, and returns how many rows it deleted.
func (s *Store) DeleteDefaultAuditEventsBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	var deleteSQL = fmt.Sprintf(`DELETE FROM %s WHERE created_at < $1`, pgx.Identifier{tableAuditEventsDefault}.Sanitize())

	if commandTag, err := s.db.Exec(ctx, deleteSQL, cutoff); err != nil {
		return 0, fmt.Errorf("deleting expired default audit events: %w", err)
	} else {
		return commandTag.RowsAffected(), nil
	}
}

// MarkStartedAuditEventsIncomplete sets status to incomplete on started rows created before cutoff, whose outcome
// was never written, and returns how many rows it updated.
func (s *Store) MarkStartedAuditEventsIncomplete(ctx context.Context, cutoff time.Time) (int64, error) {
	const markIncompleteSQL = `UPDATE audit_events SET status = $1 WHERE status = $2 AND created_at < $3`

	if commandTag, err := s.db.Exec(ctx, markIncompleteSQL, auditEventStatusIncomplete, auditEventStatusStarted, cutoff); err != nil {
		return 0, fmt.Errorf("marking started audit events incomplete: %w", err)
	} else {
		return commandTag.RowsAffected(), nil
	}
}
