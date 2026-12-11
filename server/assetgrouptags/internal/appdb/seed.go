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

package appdb

import (
	"context"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services"
)

const tableAssetGroupTagSelectorSeeds = "asset_group_tag_selector_seeds"

func (s *Store) insertSelectorSeeds(ctx context.Context, selectorID int, seeds []services.SelectorSeed) ([]services.SelectorSeed, error) {
	if len(seeds) == 0 {
		return seeds, nil
	}

	insertBuilder := sqlbuilder.PostgreSQL.NewInsertBuilder()
	insertBuilder.InsertInto(tableAssetGroupTagSelectorSeeds)
	insertBuilder.Cols("selector_id", "type", "value")

	for _, seed := range seeds {
		insertBuilder.Values(selectorID, seed.Type, seed.Value)
	}

	sqlQuery, queryArgs := insertBuilder.Build()

	if _, err := s.db.Exec(ctx, sqlQuery, queryArgs...); err != nil {
		return nil, fmt.Errorf("inserting asset group tag selector seeds: %w", err)
	}

	return seeds, nil
}

func (s *Store) deleteSelectorSeeds(ctx context.Context, selectorID int) error {
	deleteBuilder := sqlbuilder.PostgreSQL.NewDeleteBuilder()
	deleteBuilder.DeleteFrom(tableAssetGroupTagSelectorSeeds)
	deleteBuilder.Where(deleteBuilder.Equal("selector_id", selectorID))

	sqlQuery, queryArgs := deleteBuilder.Build()

	if _, err := s.db.Exec(ctx, sqlQuery, queryArgs...); err != nil {
		return fmt.Errorf("deleting asset group tag selector seeds: %w", err)
	}

	return nil
}
