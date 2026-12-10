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

// Package appdb stores asset group data in PostgreSQL. It owns the SQL for this
// package and reads asset group tags directly from the pgx pool, translating
// driver not-found errors into the services-layer sentinels.

package appdb

import (
	"context"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services"
)

const tableAssetGroupHistory = "asset_group_history"

// CreateAssetGroupHistoryRecord inserts an asset group history record.
func (s *Store) CreateAssetGroupHistoryRecord(
	ctx context.Context,
	actorID string,
	emailAddress string,
	target string,
	action services.AssetGroupHistoryAction,
	assetGroupTagID int,
	environmentID null.String,
	note null.String,
) error {
	insertBuilder := sqlbuilder.PostgreSQL.NewInsertBuilder()
	insertBuilder.InsertInto(tableAssetGroupHistory)
	insertBuilder.Cols(
		"actor",
		"email",
		"target",
		"action",
		"asset_group_tag_id",
		"environment_id",
		"note",
		"created_at",
	)
	insertBuilder.Values(
		actorID,
		emailAddress,
		target,
		action,
		assetGroupTagID,
		environmentID,
		note,
		sqlbuilder.Raw("NOW()"),
	)

	sqlQuery, queryArgs := insertBuilder.Build()

	if _, err := s.db.Exec(ctx, sqlQuery, queryArgs...); err != nil {
		return fmt.Errorf("inserting asset group history record: %w", err)
	}

	return nil
}
