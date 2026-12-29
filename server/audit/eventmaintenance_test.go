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

package audit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
)

// fakeEventMaintenanceService records the arguments it receives and returns the configured results.
type fakeEventMaintenanceService struct {
	// receivedNow is the time passed to the last call.
	receivedNow time.Time

	// markedCount is what MarkIncompleteEvents returns.
	markedCount int64

	// err is the error every method returns.
	err error
}

// MaintainPartitions records now and returns the configured error.
func (s *fakeEventMaintenanceService) MaintainPartitions(_ context.Context, now time.Time) error {
	s.receivedNow = now
	return s.err
}

// MarkIncompleteEvents records now and returns the configured count and error.
func (s *fakeEventMaintenanceService) MarkIncompleteEvents(_ context.Context, now time.Time) (int64, error) {
	s.receivedNow = now
	return s.markedCount, s.err
}

func TestNewEventMaintenanceAdapter_Dependencies(t *testing.T) {
	t.Parallel()

	assert.NotPanics(t, func() {
		assert.NotNil(t, NewEventMaintenanceAdapter(new(pgxpool.Pool)))
	})
	assert.PanicsWithValue(t, "audit: NewEventMaintenanceAdapter requires a non-nil Pool", func() {
		NewEventMaintenanceAdapter(nil)
	})
}

func TestEventMaintenanceAdapter_Delegates(t *testing.T) {
	t.Parallel()

	var (
		ctx        = context.Background()
		now        = time.Date(2026, time.December, 28, 15, 0, 0, 0, time.UTC)
		serviceErr = errors.New("service failed")
	)

	tests := []struct {
		name string
		err  error
	}{
		{name: "Success: delegates to the service"},
		{name: "Error: returns the service error", err: serviceErr},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				service = &fakeEventMaintenanceService{markedCount: 2, err: testCase.err}
				adapter = &EventMaintenanceAdapter{service: service}
			)

			maintainErr := adapter.MaintainPartitions(ctx, now)
			markedCount, markErr := adapter.MarkIncompleteEvents(ctx, now)

			assert.Equal(t, now, service.receivedNow)
			assert.Equal(t, int64(2), markedCount)
			assert.Equal(t, testCase.err, maintainErr)
			assert.Equal(t, testCase.err, markErr)
		})
	}
}
