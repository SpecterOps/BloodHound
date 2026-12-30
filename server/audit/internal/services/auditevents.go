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
	AuditEventRetentionMonths      = 3
	AuditEventPartitionMonthsAhead = 2
	AuditEventIncompleteAfter      = 24 * time.Hour
)

type EventMaintenanceDatabase interface {
	CreateAuditEventPartition(ctx context.Context, month time.Time) error
	ListAuditEventPartitions(ctx context.Context) ([]time.Time, error)
	DropAuditEventPartition(ctx context.Context, month time.Time) error
	DeleteDefaultAuditEventsBefore(ctx context.Context, cutoff time.Time) (int64, error)
	MarkStartedAuditEventsIncomplete(ctx context.Context, cutoff time.Time) (int64, error)
}

type EventMaintenance struct {
	database EventMaintenanceDatabase
}

func NewEventMaintenance(databaseInterface EventMaintenanceDatabase) *EventMaintenance {
	if databaseInterface == nil {
		panic("audit: event maintenance requires a non-nil EventMaintenanceDatabase")
	}

	return &EventMaintenance{database: databaseInterface}
}

func firstOfMonth(value time.Time) time.Time {
	var utcValue = value.UTC()

	return time.Date(utcValue.Year(), utcValue.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func AuditEventRetentionCutoff(now time.Time) time.Time {
	return firstOfMonth(now).AddDate(0, -AuditEventRetentionMonths, 0)
}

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

func (s *EventMaintenance) MarkIncompleteEvents(ctx context.Context, now time.Time) (int64, error) {
	if markedCount, err := s.database.MarkStartedAuditEventsIncomplete(ctx, now.Add(-AuditEventIncompleteAfter)); err != nil {
		return 0, fmt.Errorf("%w: marking incomplete audit events: %w", ErrAuditLog, err)
	} else {
		return markedCount, nil
	}
}
