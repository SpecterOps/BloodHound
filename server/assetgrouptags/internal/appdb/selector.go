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
	"time"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services"
)

const tableAssetGroupTagSelectors = "asset_group_tag_selectors"

var assetGroupTagSelectorColumns = []string{
	"id",
	"asset_group_tag_id",
	"created_at",
	"created_by",
	"updated_at",
	"updated_by",
	"disabled_at",
	"disabled_by",
	"name",
	"description",
	"is_default",
	"allow_disable",
	"auto_certify",
	"rule_key",
	"extension_id",
}

type assetGroupTagSelectorRow struct {
	ID              int                                `db:"id"`
	AssetGroupTagId int                                `db:"asset_group_tag_id"`
	CreatedAt       time.Time                          `db:"created_at"`
	CreatedBy       string                             `db:"created_by"`
	UpdatedAt       time.Time                          `db:"updated_at"`
	UpdatedBy       string                             `db:"updated_by"`
	DisabledAt      null.Time                          `db:"disabled_at"`
	DisabledBy      null.String                        `db:"disabled_by"`
	Name            string                             `db:"name"`
	Description     string                             `db:"description"`
	AutoCertify     services.SelectorAutoCertifyMethod `db:"auto_certify"`
	IsDefault       bool                               `db:"is_default"`
	AllowDisable    bool                               `db:"allow_disable"`
	RuleKey         null.String                        `db:"rule_key"`
	ExtensionId     null.Int32                         `db:"extension_id"`
}

func toAssetGroupTagSelector(row assetGroupTagSelectorRow) services.AssetGroupTagSelector {
	return services.AssetGroupTagSelector{
		ID:              row.ID,
		AssetGroupTagId: row.AssetGroupTagId,
		CreatedAt:       row.CreatedAt,
		CreatedBy:       row.CreatedBy,
		UpdatedAt:       row.UpdatedAt,
		UpdatedBy:       row.UpdatedBy,
		DisabledAt:      row.DisabledAt,
		DisabledBy:      row.DisabledBy,
		Name:            row.Name,
		Description:     row.Description,
		AutoCertify:     row.AutoCertify,
		IsDefault:       row.IsDefault,
		AllowDisable:    row.AllowDisable,
		RuleKey:         row.RuleKey,
		ExtensionId:     row.ExtensionId,
	}
}

func (s *Store) getAssetGroupTagSelectors(ctx context.Context, whereClause *sqlbuilder.WhereClause) ([]services.AssetGroupTagSelector, error) {
	var (
		selectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		sqlQuery      string
		queryArgs     []any
		rows          pgx.Rows
		selectorRows  []assetGroupTagSelectorRow
		err           error
	)

	selectBuilder.Select(assetGroupTagSelectorColumns...)
	selectBuilder.From(tableAssetGroupTagSelectors)
	selectBuilder.AddWhereClause(whereClause)
	selectBuilder.OrderBy("name ASC", "asset_group_tag_id ASC", "id ASC")

	sqlQuery, queryArgs = selectBuilder.Build()

	if rows, err = s.db.Query(ctx, sqlQuery, queryArgs...); err != nil {
		return nil, fmt.Errorf("querying asset group tag selectors: %w", err)
	} else if selectorRows, err = pgx.CollectRows(rows, pgx.RowToStructByName[assetGroupTagSelectorRow]); err != nil {
		return nil, fmt.Errorf("reading asset group tag selectors: %w", err)
	}

	selectors := make([]services.AssetGroupTagSelector, 0, len(selectorRows))
	for _, row := range selectorRows {
		selectors = append(selectors, toAssetGroupTagSelector(row))
	}

	return selectors, nil
}

// GetAssetGroupTagSelectorsByExtensionId returns the selectors associated with an extension.
func (s *Store) GetAssetGroupTagSelectorsByExtensionId(ctx context.Context, extensionId int32) ([]services.AssetGroupTagSelector, error) {
	var (
		condition   = sqlbuilder.NewCond()
		whereClause = sqlbuilder.NewWhereClause()
	)

	whereClause.AddWhereExpr(condition.Args, condition.Equal("extension_id", extensionId))

	return s.getAssetGroupTagSelectors(ctx, whereClause)
}
