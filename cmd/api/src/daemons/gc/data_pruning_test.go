// Copyright 2023 Specter Ops, Inc.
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

package gc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/daemons/ha"
	"github.com/specterops/bloodhound/cmd/api/src/database/mocks"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestGC_NewDataPruningDaemon(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()

	daemon := NewDataPruningDaemon(mocks.NewMockDatabase(mockCtrl), nil, nil)
	require.NotNil(t, daemon)
}

func TestGC_Name(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()

	daemon := NewDataPruningDaemon(mocks.NewMockDatabase(mockCtrl), nil, nil)
	require.NotNil(t, daemon)

	result := daemon.Name()
	require.Equal(t, "Data Pruning Daemon", result)
}

func TestGC_Start(t *testing.T) {
	mockCtrl := gomock.NewController(t)
	defer mockCtrl.Finish()

	mockDB := mocks.NewMockDatabase(mockCtrl)

	mockDB.EXPECT().SweepSessions(gomock.Any()).Do(func(ctx context.Context) {
		// simulate some work being done
		time.Sleep(1 * time.Millisecond)
	})
	mockDB.EXPECT().SweepAssetGroupCollections(gomock.Any()).Do(func(ctx context.Context) {
		time.Sleep(1 * time.Millisecond)
	})
	mockDB.EXPECT().SweepSAMLConsumedIdentifiers(gomock.Any()).Do(func(ctx context.Context) {
		time.Sleep(1 * time.Millisecond)
	}).Return(nil)

	daemon := NewDataPruningDaemon(mockDB, nil, nil)
	require.NotNil(t, daemon)

	go func() {
		// simulate the daemon running for 1 second and then quitting
		time.Sleep(1 * time.Second)
		daemon.exitC <- struct{}{}
	}()

	daemon.Start(context.Background())
}

// fakeAuditEventMaintainer counts the maintenance calls it receives and returns the configured results.
type fakeAuditEventMaintainer struct {
	// maintainCalls counts MaintainPartitions calls.
	maintainCalls int

	// markCalls counts MarkIncompleteEvents calls.
	markCalls int

	// maintainErr is the error MaintainPartitions returns.
	maintainErr error

	// markErr is the error MarkIncompleteEvents returns.
	markErr error
}

// MaintainPartitions counts the call and returns the configured error.
func (s *fakeAuditEventMaintainer) MaintainPartitions(context.Context, time.Time) error {
	s.maintainCalls++
	return s.maintainErr
}

// MarkIncompleteEvents counts the call and returns the configured error.
func (s *fakeAuditEventMaintainer) MarkIncompleteEvents(context.Context, time.Time) (int64, error) {
	s.markCalls++
	return 1, s.markErr
}

// fakeHAMutex counts TryLock calls and returns the configured lock result.
type fakeHAMutex struct {
	// result is what TryLock returns.
	result ha.LockResult

	// err is the error TryLock returns.
	err error

	// calls counts TryLock calls.
	calls int
}

// TryLock counts the call and returns the configured result and error.
func (s *fakeHAMutex) TryLock() (ha.LockResult, error) {
	s.calls++
	return s.result, s.err
}

func TestDaemon_MaintainAuditEvents(t *testing.T) {
	tests := []struct {
		name                  string
		maintainer            *fakeAuditEventMaintainer
		haMutex               *fakeHAMutex
		expectedLockCalls     int
		expectedMaintainCalls int
		expectedMarkCalls     int
	}{
		{
			name:                  "Primary runs partition maintenance and the incomplete sweep",
			maintainer:            &fakeAuditEventMaintainer{},
			haMutex:               &fakeHAMutex{result: ha.LockResult{Context: context.Background(), IsPrimary: true}},
			expectedLockCalls:     1,
			expectedMaintainCalls: 1,
			expectedMarkCalls:     1,
		},
		{
			name:                  "Failed partition maintenance still runs the incomplete sweep",
			maintainer:            &fakeAuditEventMaintainer{maintainErr: errors.New("maintain failed"), markErr: errors.New("mark failed")},
			haMutex:               &fakeHAMutex{result: ha.LockResult{Context: context.Background(), IsPrimary: true}},
			expectedLockCalls:     1,
			expectedMaintainCalls: 1,
			expectedMarkCalls:     1,
		},
		{
			name:              "Non-primary skips maintenance",
			maintainer:        &fakeAuditEventMaintainer{},
			haMutex:           &fakeHAMutex{result: ha.LockResult{Context: context.Background()}},
			expectedLockCalls: 1,
		},
		{
			name:              "Lock error skips maintenance",
			maintainer:        &fakeAuditEventMaintainer{},
			haMutex:           &fakeHAMutex{err: errors.New("lock failed")},
			expectedLockCalls: 1,
		},
		{
			name:    "Missing maintainer skips maintenance",
			haMutex: &fakeHAMutex{},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var maintainer AuditEventMaintainer

			if testCase.maintainer != nil {
				maintainer = testCase.maintainer
			}

			NewDataPruningDaemon(nil, maintainer, testCase.haMutex).maintainAuditEvents(context.Background())

			require.Equal(t, testCase.expectedLockCalls, testCase.haMutex.calls)
			if testCase.maintainer != nil {
				require.Equal(t, testCase.expectedMaintainCalls, testCase.maintainer.maintainCalls)
				require.Equal(t, testCase.expectedMarkCalls, testCase.maintainer.markCalls)
			}
		})
	}
}
