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
	"log/slog"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/daemons/ha"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
)

// AuditEventMaintainer keeps the audit_events table in shape. The audit slice's EventMaintenanceAdapter satisfies it.
type AuditEventMaintainer interface {
	// MaintainPartitions creates upcoming audit_events partitions and removes expired ones as of now.
	MaintainPartitions(ctx context.Context, now time.Time) error

	// MarkIncompleteEvents marks audit_events rows that stayed started for too long as incomplete, and returns how
	// many it marked.
	MarkIncompleteEvents(ctx context.Context, now time.Time) (int64, error)
}

// Daemon holds data relevant to the data daemon
type Daemon struct {
	// exitC carries the stop signal, and is closed once the daemon has stopped.
	exitC chan struct{}

	// db runs the legacy sweeps.
	db database.Database

	// auditEventMaintainer maintains the audit_events table. When nil, audit event maintenance is skipped.
	auditEventMaintainer AuditEventMaintainer

	// haMutex limits audit event maintenance to the primary instance. When nil, audit event maintenance is skipped.
	haMutex ha.HAMutex
}

// NewDataPruningDaemon creates a new data pruning daemon. auditEventMaintainer and haMutex may be nil, in which case
// the daemon skips audit event maintenance.
func NewDataPruningDaemon(db database.Database, auditEventMaintainer AuditEventMaintainer, haMutex ha.HAMutex) *Daemon {
	return &Daemon{
		exitC:                make(chan struct{}),
		db:                   db,
		auditEventMaintainer: auditEventMaintainer,
		haMutex:              haMutex,
	}
}

// Name returns the name of the daemon
func (s *Daemon) Name() string {
	return "Data Pruning Daemon"
}

// Start begins the daemon and waits for a stop signal in the exit channel
func (s *Daemon) Start(ctx context.Context) {
	ticker := time.NewTicker(24 * time.Hour)

	defer close(s.exitC)
	defer ticker.Stop()

	// prune sessions and collections once when the daemon starts up
	s.db.SweepSessions(ctx)
	s.db.SweepAssetGroupCollections(ctx)
	runSAMLConsumedIdentifiersSweep(ctx, s.db)
	s.maintainAuditEvents(ctx)

	// thereafter, prune conditionally once a day
	for {
		select {
		case <-ticker.C:
			s.db.SweepSessions(ctx)
			s.db.SweepAssetGroupCollections(ctx)
			runSAMLConsumedIdentifiersSweep(ctx, s.db)
			s.maintainAuditEvents(ctx)

		case <-s.exitC:
			return
		}
	}
}

// maintainAuditEvents creates and drops audit_events partitions and marks stale started rows as incomplete. It runs
// only on the primary instance, so that two instances never create or drop the same partition at once. Failures are
// logged and do not stop the other sweeps.
func (s *Daemon) maintainAuditEvents(ctx context.Context) {
	if s.auditEventMaintainer == nil || s.haMutex == nil {
		return
	}

	lockResult, err := s.haMutex.TryLock()
	if err != nil {
		slog.ErrorContext(ctx, "Failed to check HA primary for audit event maintenance", attr.Error(err))
		return
	} else if !lockResult.IsPrimary {
		return
	}

	var now = time.Now().UTC()

	if err := s.auditEventMaintainer.MaintainPartitions(lockResult.Context, now); err != nil {
		slog.ErrorContext(ctx, "Failed to maintain audit event partitions", attr.Error(err))
	}

	if markedCount, err := s.auditEventMaintainer.MarkIncompleteEvents(lockResult.Context, now); err != nil {
		slog.ErrorContext(ctx, "Failed to mark incomplete audit events", attr.Error(err))
	} else if markedCount > 0 {
		slog.InfoContext(ctx, "Marked incomplete audit events", slog.Int64("count", markedCount))
	}
}

// Stop passes in a stop signal to the exit channel, thereby killing the daemon
func (s *Daemon) Stop(ctx context.Context) error {
	s.exitC <- struct{}{}

	select {
	case <-s.exitC:
	case <-ctx.Done():
		return ctx.Err()
	}

	return nil
}

func runSAMLConsumedIdentifiersSweep(ctx context.Context, db database.Database) {
	err := db.SweepSAMLConsumedIdentifiers(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to remove expired SAML consumed identifiers", attr.Error(err))
	}
}
