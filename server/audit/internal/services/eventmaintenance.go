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

package services

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	// AuditEventRetentionMonths is how many whole months of audit events are kept before the current month.
	AuditEventRetentionMonths = 3

	// AuditEventPartitionMonthsAhead is how many months after the current month get a partition in advance.
	AuditEventPartitionMonthsAhead = 2

	// AuditEventIncompleteAfter is how long a row may stay started before it is marked incomplete.
	AuditEventIncompleteAfter = 15 * time.Minute
)

// EventMaintenanceDatabase lists the audit_events storage operations that event maintenance needs.
type EventMaintenanceDatabase interface {
	// CreateAuditEventPartition creates the partition for month if it does not exist.
	CreateAuditEventPartition(ctx context.Context, month time.Time) error

	// ListAuditEventPartitions returns the month of every monthly partition.
	ListAuditEventPartitions(ctx context.Context) ([]time.Time, error)

	// DropAuditEventPartition drops the partition for month.
	DropAuditEventPartition(ctx context.Context, month time.Time) error

	// DeleteDefaultAuditEventsBefore deletes default-partition rows older than cutoff.
	DeleteDefaultAuditEventsBefore(ctx context.Context, cutoff time.Time) (int64, error)

	// MarkStartedAuditEventsIncomplete marks started rows older than cutoff as incomplete.
	MarkStartedAuditEventsIncomplete(ctx context.Context, cutoff time.Time) (int64, error)
}

// EventMaintenance keeps the audit_events table in shape: it creates upcoming monthly partitions, removes expired
// ones, and marks rows whose outcome was never written as incomplete.
type EventMaintenance struct {
	// database stores and maintains audit events.
	database EventMaintenanceDatabase
}

// NewEventMaintenance returns an EventMaintenance backed by databaseInterface. It panics if databaseInterface is nil
// so that mis-wiring fails at startup.
func NewEventMaintenance(databaseInterface EventMaintenanceDatabase) *EventMaintenance {
	if databaseInterface == nil {
		panic("audit: event maintenance requires a non-nil EventMaintenanceDatabase")
	}

	return &EventMaintenance{database: databaseInterface}
}

// firstOfMonth returns midnight UTC on the first day of value's month.
func firstOfMonth(value time.Time) time.Time {
	var utcValue = value.UTC()

	return time.Date(utcValue.Year(), utcValue.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// AuditEventRetentionCutoff returns the start of the oldest month still kept as of now. Rows and partitions before it
// are expired.
func AuditEventRetentionCutoff(now time.Time) time.Time {
	return firstOfMonth(now).AddDate(0, -AuditEventRetentionMonths, 0)
}

// MaintainPartitions creates the partitions for the current month and the next AuditEventPartitionMonthsAhead
// months, then drops partitions and default-partition rows older than the retention cutoff. It attempts every step
// and returns the errors joined, so one failed step does not stop the others.
func (s *EventMaintenance) MaintainPartitions(ctx context.Context, now time.Time) error {
	var (
		errs         []error
		currentMonth = firstOfMonth(now)
		cutoff       = AuditEventRetentionCutoff(now)
	)

	for monthOffset := 0; monthOffset <= AuditEventPartitionMonthsAhead; monthOffset++ {
		if err := s.database.CreateAuditEventPartition(ctx, currentMonth.AddDate(0, monthOffset, 0)); err != nil {
			errs = append(errs, err)
		}
	}

	if partitionMonths, err := s.database.ListAuditEventPartitions(ctx); err != nil {
		errs = append(errs, err)
	} else {
		for _, partitionMonth := range partitionMonths {
			if !partitionMonth.Before(cutoff) {
				continue
			}

			if err := s.database.DropAuditEventPartition(ctx, partitionMonth); err != nil {
				errs = append(errs, err)
			}
		}
	}

	if _, err := s.database.DeleteDefaultAuditEventsBefore(ctx, cutoff); err != nil {
		errs = append(errs, err)
	}

	if joinedErr := errors.Join(errs...); joinedErr != nil {
		return fmt.Errorf("%w: maintaining audit event partitions: %w", ErrAuditLog, joinedErr)
	}

	return nil
}

// MarkIncompleteEvents marks rows that are still started AuditEventIncompleteAfter after they were created as
// incomplete: the request is known to have started, but its outcome is unknown. It returns how many rows it marked.
func (s *EventMaintenance) MarkIncompleteEvents(ctx context.Context, now time.Time) (int64, error) {
	if markedCount, err := s.database.MarkStartedAuditEventsIncomplete(ctx, now.Add(-AuditEventIncompleteAfter)); err != nil {
		return 0, fmt.Errorf("%w: marking incomplete audit events: %w", ErrAuditLog, err)
	} else {
		return markedCount, nil
	}
}
