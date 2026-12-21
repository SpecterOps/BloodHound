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
	"errors"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/assetgroups/internal/services"
)

const (
	tableAssetGroups                 = "asset_groups"
	tableAssetGroupSelectors         = "asset_group_selectors"
	tableAssetGroupCollections       = "asset_group_collections"
	tableAssetGroupCollectionEntries = "asset_group_collection_entries"
)

// pgxQuerier lists only the pgx methods this package calls.
type pgxQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type assetGroup struct {
	ID          int32     `db:"id"`
	Name        string    `db:"name"`
	Tag         string    `db:"tag"`
	SystemGroup null.Bool `db:"system_group"`
	CreatedAt   null.Time `db:"created_at"`
	UpdatedAt   null.Time `db:"updated_at"`
}

type assetGroupSelector struct {
	ID             int32       `db:"id"`
	AssetGroupID   null.Int32  `db:"asset_group_id"`
	Name           null.String `db:"name"`
	Selector       null.String `db:"selector"`
	SystemSelector null.Bool   `db:"system_selector"`
	CreatedAt      null.Time   `db:"created_at"`
	UpdatedAt      null.Time   `db:"updated_at"`
}

type assetGroupCollection struct {
	ID           int64      `db:"id"`
	AssetGroupID null.Int32 `db:"asset_group_id"`
	CreatedAt    null.Time  `db:"created_at"`
	UpdatedAt    null.Time  `db:"updated_at"`
}

type assetGroupCollectionEntry struct {
	ID                     int64       `db:"id"`
	AssetGroupCollectionID null.Int64  `db:"asset_group_collection_id"`
	ObjectID               null.String `db:"object_id"`
	NodeLabel              null.String `db:"node_label"`
	Properties             []byte      `db:"properties"`
	CreatedAt              null.Time   `db:"created_at"`
	UpdatedAt              null.Time   `db:"updated_at"`
}

func toAssetGroupSelector(row assetGroupSelector) services.AssetGroupSelector {
	return services.AssetGroupSelector{
		ID:             row.ID,
		AssetGroupID:   row.AssetGroupID.ValueOrZero(),
		Name:           row.Name.ValueOrZero(),
		Selector:       row.Selector.ValueOrZero(),
		SystemSelector: row.SystemSelector.ValueOrZero(),
		CreatedAt:      row.CreatedAt.ValueOrZero(),
		UpdatedAt:      row.UpdatedAt.ValueOrZero(),
	}
}

func toAssetGroup(row assetGroup, selectorRows []assetGroupSelector, memberCount int) services.AssetGroup {
	selectors := make([]services.AssetGroupSelector, 0, len(selectorRows))
	for _, selectorRow := range selectorRows {
		selectors = append(selectors, toAssetGroupSelector(selectorRow))
	}

	return services.AssetGroup{
		ID:          row.ID,
		Name:        row.Name,
		Tag:         row.Tag,
		SystemGroup: row.SystemGroup.ValueOrZero(),
		Selectors:   selectors,
		MemberCount: memberCount,
		CreatedAt:   row.CreatedAt.ValueOrZero(),
		UpdatedAt:   row.UpdatedAt.ValueOrZero(),
	}
}

// Store performs asset group persistence operations directly against a PostgreSQL
// connection. Callers receive services-layer sentinels rather than raw driver errors.
type Store struct {
	db pgxQuerier
}

// NewStore returns a Store backed by the provided pgx connection pool.
func NewStore(db pgxQuerier) *Store {
	return &Store{db: db}
}

func (s *Store) GetAssetGroup(ctx context.Context, id int32) (services.AssetGroup, error) {
	var (
		groupSelectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		groupRows          pgx.Rows
		groupRow           assetGroup
		selectors          []assetGroupSelector
		memberCount        int
		err                error
	)

	groupSelectBuilder.Select(
		"id",
		"name",
		"tag",
		"system_group",
		"created_at",
		"updated_at",
	)
	groupSelectBuilder.From(tableAssetGroups)
	groupSelectBuilder.Where(groupSelectBuilder.Equal("id", id))
	groupSelectBuilder.Limit(1)
	groupQuery, groupArgs := groupSelectBuilder.Build()

	groupRows, err = s.db.Query(ctx, groupQuery, groupArgs...)
	if err != nil {
		return services.AssetGroup{}, err
	}
	groupRow, err = pgx.CollectOneRow(groupRows, pgx.RowToStructByName[assetGroup])
	if errors.Is(err, pgx.ErrNoRows) {
		return services.AssetGroup{}, services.ErrNotFound
	}
	if err != nil {
		return services.AssetGroup{}, fmt.Errorf("finding asset group: %w", err)
	}

	selectors, err = s.getSelectors(ctx, groupRow.ID)
	if err != nil {
		return services.AssetGroup{}, err
	}

	memberCount, err = s.getLatestCollectionMemberCount(ctx, groupRow.ID)
	if err != nil {
		return services.AssetGroup{}, err
	}

	return toAssetGroup(groupRow, selectors, memberCount), nil
}

func (s *Store) getSelectors(ctx context.Context, assetGroupID int32) ([]assetGroupSelector, error) {
	var (
		selectorSelectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		selectorRows          pgx.Rows
		selectors             []assetGroupSelector
		err                   error
	)

	selectorSelectBuilder.Select(
		"id",
		"asset_group_id",
		"name",
		"selector",
		"system_selector",
		"created_at",
		"updated_at",
	)
	selectorSelectBuilder.From(tableAssetGroupSelectors)
	selectorSelectBuilder.Where(selectorSelectBuilder.Equal("asset_group_id", assetGroupID))
	selectorQuery, selectorArgs := selectorSelectBuilder.Build()

	selectorRows, err = s.db.Query(ctx, selectorQuery, selectorArgs...)
	if err != nil {
		return nil, err
	}
	selectors, err = pgx.CollectRows(selectorRows, pgx.RowToStructByName[assetGroupSelector])
	if err != nil {
		return nil, fmt.Errorf("reading asset group selectors: %w", err)
	}
	return selectors, nil
}

// getLatestCollectionMemberCount loads the entries of the newest collection and counts them, or
// returns 0 when the group has no collection. Both mirror legacy: GORM's First appended the primary
// key, so ties on created_at go to the lowest id, and every entry is loaded.
func (s *Store) getLatestCollectionMemberCount(ctx context.Context, assetGroupID int32) (int, error) {
	var (
		collectionSelectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		entrySelectBuilder      = sqlbuilder.PostgreSQL.NewSelectBuilder()
		collectionRows          pgx.Rows
		collectionRow           assetGroupCollection
		entryRows               pgx.Rows
		entries                 []assetGroupCollectionEntry
		err                     error
	)

	collectionSelectBuilder.Select(
		"id",
		"asset_group_id",
		"created_at",
		"updated_at",
	)
	collectionSelectBuilder.From(tableAssetGroupCollections)
	collectionSelectBuilder.Where(collectionSelectBuilder.Equal("asset_group_id", assetGroupID))
	collectionSelectBuilder.OrderBy("created_at DESC", "id")
	collectionSelectBuilder.Limit(1)
	collectionQuery, collectionArgs := collectionSelectBuilder.Build()

	collectionRows, err = s.db.Query(ctx, collectionQuery, collectionArgs...)
	if err != nil {
		return 0, err
	}
	collectionRow, err = pgx.CollectOneRow(collectionRows, pgx.RowToStructByName[assetGroupCollection])
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("finding latest asset group collection: %w", err)
	}

	entrySelectBuilder.Select(
		"id",
		"asset_group_collection_id",
		"object_id",
		"node_label",
		"properties",
		"created_at",
		"updated_at",
	)
	entrySelectBuilder.From(tableAssetGroupCollectionEntries)
	entrySelectBuilder.Where(entrySelectBuilder.Equal("asset_group_collection_id", collectionRow.ID))
	entryQuery, entryArgs := entrySelectBuilder.Build()

	entryRows, err = s.db.Query(ctx, entryQuery, entryArgs...)
	if err != nil {
		return 0, err
	}
	entries, err = pgx.CollectRows(entryRows, pgx.RowToStructByName[assetGroupCollectionEntry])
	if err != nil {
		return 0, fmt.Errorf("reading asset group collection entries: %w", err)
	}
	return len(entries), nil
}
