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
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/server/audit/internal/appdb"
	"github.com/specterops/bloodhound/server/audit/internal/services"
)

// eventMaintenanceService lists the audit_events maintenance operations the adapter exposes.
type eventMaintenanceService interface {
	// MaintainPartitions creates upcoming partitions and removes expired ones as of now.
	MaintainPartitions(ctx context.Context, now time.Time) error

	// MarkIncompleteEvents marks old started rows as incomplete and returns how many it marked.
	MarkIncompleteEvents(ctx context.Context, now time.Time) (int64, error)
}

// EventMaintenanceAdapter exposes audit_events maintenance to the GC daemon without exposing the audit slice's
// internal service implementation.
type EventMaintenanceAdapter struct {
	// service performs the maintenance.
	service eventMaintenanceService
}

// NewEventMaintenanceAdapter constructs the audit slice's store and event maintenance service. It panics if pool is
// nil so that mis-wiring fails at startup.
func NewEventMaintenanceAdapter(pool *pgxpool.Pool) *EventMaintenanceAdapter {
	if pool == nil {
		panic("audit: NewEventMaintenanceAdapter requires a non-nil Pool")
	}

	return &EventMaintenanceAdapter{service: services.NewEventMaintenance(appdb.NewStore(pool))}
}

// MaintainPartitions creates the audit_events partitions for the current month and the next two, and drops
// partitions and default-partition rows older than the retention period.
func (s *EventMaintenanceAdapter) MaintainPartitions(ctx context.Context, now time.Time) error {
	return s.service.MaintainPartitions(ctx, now)
}

// MarkIncompleteEvents marks audit_events rows that stayed started for too long as incomplete, and returns how many
// rows it marked.
func (s *EventMaintenanceAdapter) MarkIncompleteEvents(ctx context.Context, now time.Time) (int64, error) {
	return s.service.MarkIncompleteEvents(ctx, now)
}
