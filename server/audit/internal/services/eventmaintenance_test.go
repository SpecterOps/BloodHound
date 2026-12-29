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

package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/specterops/bloodhound/server/audit/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeEventMaintenanceDatabase records the calls event maintenance makes and returns the configured results.
type fakeEventMaintenanceDatabase struct {
	// createdMonths holds the month passed to each CreateAuditEventPartition call.
	createdMonths []time.Time

	// createErrs maps a month to the error CreateAuditEventPartition returns for it.
	createErrs map[time.Time]error

	// partitionMonths is what ListAuditEventPartitions returns.
	partitionMonths []time.Time

	// listErr is the error ListAuditEventPartitions returns.
	listErr error

	// droppedMonths holds the month passed to each DropAuditEventPartition call.
	droppedMonths []time.Time

	// dropErr is the error DropAuditEventPartition returns.
	dropErr error

	// defaultCutoffs holds the cutoff passed to each DeleteDefaultAuditEventsBefore call.
	defaultCutoffs []time.Time

	// deleteDefaultErr is the error DeleteDefaultAuditEventsBefore returns.
	deleteDefaultErr error

	// incompleteCutoffs holds the cutoff passed to each MarkStartedAuditEventsIncomplete call.
	incompleteCutoffs []time.Time

	// markedCount is the count MarkStartedAuditEventsIncomplete returns.
	markedCount int64

	// markErr is the error MarkStartedAuditEventsIncomplete returns.
	markErr error
}

// CreateAuditEventPartition records month and returns its configured error.
func (s *fakeEventMaintenanceDatabase) CreateAuditEventPartition(_ context.Context, month time.Time) error {
	s.createdMonths = append(s.createdMonths, month)
	return s.createErrs[month]
}

// ListAuditEventPartitions returns the configured partition months.
func (s *fakeEventMaintenanceDatabase) ListAuditEventPartitions(context.Context) ([]time.Time, error) {
	return s.partitionMonths, s.listErr
}

// DropAuditEventPartition records month and returns the configured error.
func (s *fakeEventMaintenanceDatabase) DropAuditEventPartition(_ context.Context, month time.Time) error {
	s.droppedMonths = append(s.droppedMonths, month)
	return s.dropErr
}

// DeleteDefaultAuditEventsBefore records cutoff and returns the configured error.
func (s *fakeEventMaintenanceDatabase) DeleteDefaultAuditEventsBefore(_ context.Context, cutoff time.Time) (int64, error) {
	s.defaultCutoffs = append(s.defaultCutoffs, cutoff)
	return 0, s.deleteDefaultErr
}

// MarkStartedAuditEventsIncomplete records cutoff and returns the configured count and error.
func (s *fakeEventMaintenanceDatabase) MarkStartedAuditEventsIncomplete(_ context.Context, cutoff time.Time) (int64, error) {
	s.incompleteCutoffs = append(s.incompleteCutoffs, cutoff)
	return s.markedCount, s.markErr
}

// month returns midnight UTC on the first day of the given year and month.
func month(year int, monthOfYear time.Month) time.Time {
	return time.Date(year, monthOfYear, 1, 0, 0, 0, 0, time.UTC)
}

func TestNewEventMaintenance_NilDatabasePanics(t *testing.T) {
	t.Parallel()

	assert.PanicsWithValue(t, "audit: event maintenance requires a non-nil EventMaintenanceDatabase", func() {
		services.NewEventMaintenance(nil)
	})
}

func TestAuditEventRetentionCutoff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		now      time.Time
		expected time.Time
	}{
		{
			name:     "Mid-month keeps the current month and the three before it",
			now:      time.Date(2026, time.December, 28, 15, 0, 0, 0, time.UTC),
			expected: month(2026, time.September),
		},
		{
			name:     "Cutoff crosses a year boundary",
			now:      time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC),
			expected: month(2026, time.November),
		},
		{
			name:     "Non-UTC time uses its UTC month",
			now:      time.Date(2027, time.January, 31, 20, 0, 0, 0, time.FixedZone("UTC-5", -5*60*60)),
			expected: month(2026, time.November),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, testCase.expected, services.AuditEventRetentionCutoff(testCase.now))
		})
	}
}

func TestEventMaintenance_MaintainPartitions(t *testing.T) {
	t.Parallel()

	var (
		now           = time.Date(2026, time.December, 28, 15, 0, 0, 0, time.UTC)
		createFailure = errors.New("create failed")
		listFailure   = errors.New("list failed")
		dropFailure   = errors.New("drop failed")
		deleteFailure = errors.New("delete failed")
	)

	tests := []struct {
		name                  string
		database              *fakeEventMaintenanceDatabase
		expectedDroppedMonths []time.Time
		expectedErrs          []error
	}{
		{
			name: "Success: creates upcoming partitions and drops only expired ones",
			database: &fakeEventMaintenanceDatabase{
				partitionMonths: []time.Time{
					month(2026, time.July),
					month(2026, time.August),
					month(2026, time.September),
					month(2026, time.December),
				},
			},
			expectedDroppedMonths: []time.Time{month(2026, time.July), month(2026, time.August)},
		},
		{
			name:     "Success: nothing to drop",
			database: &fakeEventMaintenanceDatabase{partitionMonths: []time.Time{month(2026, time.December)}},
		},
		{
			name: "Error: a failed create does not stop later creates or the drops",
			database: &fakeEventMaintenanceDatabase{
				createErrs:      map[time.Time]error{month(2026, time.December): createFailure},
				partitionMonths: []time.Time{month(2026, time.August)},
			},
			expectedDroppedMonths: []time.Time{month(2026, time.August)},
			expectedErrs:          []error{createFailure},
		},
		{
			name:         "Error: a failed list skips the drops but still deletes expired default rows",
			database:     &fakeEventMaintenanceDatabase{listErr: listFailure},
			expectedErrs: []error{listFailure},
		},
		{
			name: "Error: drop and delete failures are both returned",
			database: &fakeEventMaintenanceDatabase{
				partitionMonths:  []time.Time{month(2026, time.July), month(2026, time.August)},
				dropErr:          dropFailure,
				deleteDefaultErr: deleteFailure,
			},
			expectedDroppedMonths: []time.Time{month(2026, time.July), month(2026, time.August)},
			expectedErrs:          []error{dropFailure, deleteFailure},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := services.NewEventMaintenance(testCase.database).MaintainPartitions(context.Background(), now)

			if len(testCase.expectedErrs) == 0 {
				require.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, services.ErrAuditLog)
				for _, expectedErr := range testCase.expectedErrs {
					assert.ErrorIs(t, err, expectedErr)
				}
			}

			assert.Equal(t, []time.Time{month(2026, time.December), month(2027, time.January), month(2027, time.February)}, testCase.database.createdMonths)
			assert.Equal(t, testCase.expectedDroppedMonths, testCase.database.droppedMonths)
			assert.Equal(t, []time.Time{month(2026, time.September)}, testCase.database.defaultCutoffs)
		})
	}
}

func TestEventMaintenance_MarkIncompleteEvents(t *testing.T) {
	t.Parallel()

	var (
		now         = time.Date(2026, time.December, 28, 15, 0, 0, 0, time.UTC)
		markFailure = errors.New("mark failed")
	)

	tests := []struct {
		name          string
		database      *fakeEventMaintenanceDatabase
		expectedCount int64
		expectedErr   error
	}{
		{
			name:          "Success: marks rows started more than 15 minutes ago",
			database:      &fakeEventMaintenanceDatabase{markedCount: 4},
			expectedCount: 4,
		},
		{
			name:        "Error: returns the database error wrapped in ErrAuditLog",
			database:    &fakeEventMaintenanceDatabase{markedCount: 4, markErr: markFailure},
			expectedErr: markFailure,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			markedCount, err := services.NewEventMaintenance(testCase.database).MarkIncompleteEvents(context.Background(), now)

			if testCase.expectedErr != nil {
				assert.ErrorIs(t, err, services.ErrAuditLog)
				assert.ErrorIs(t, err, testCase.expectedErr)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, testCase.expectedCount, markedCount)
			assert.Equal(t, []time.Time{now.Add(-15 * time.Minute)}, testCase.database.incompleteCutoffs)
		})
	}
}
