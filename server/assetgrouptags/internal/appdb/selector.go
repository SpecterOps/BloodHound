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
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/packages/go/pgerrors"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services"
)

const tableAssetGroupTagSelectors = "asset_group_tag_selectors"

const (
	selectorUniqueNameConstraint    = "asset_group_tag_selectors_unique_name_asset_group_tag"
	selectorUniqueRuleKeyConstraint = "idx_asset_group_tag_selectors_rule_key"
)

var selectorColumns = []string{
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

func checkSelectorMutationError(err error) error {
	if err == nil {
		return nil
	}

	if pgerrors.IsUniqueViolation(err, selectorUniqueNameConstraint) {
		return fmt.Errorf("%w: %w", services.ErrDuplicateAssetGroupTagSelectorName, err)
	}
	if pgerrors.IsUniqueViolation(err, selectorUniqueRuleKeyConstraint) {
		return fmt.Errorf("%w: %w", services.ErrDuplicateAssetGroupTagSelectorRuleKey, err)
	}

	if strings.Contains(err.Error(), `duplicate key value violates unique constraint "`+selectorUniqueNameConstraint+`"`) {
		return fmt.Errorf("%w: %w", services.ErrDuplicateAssetGroupTagSelectorName, err)
	} else if strings.Contains(err.Error(), `duplicate key value violates unique constraint "`+selectorUniqueRuleKeyConstraint+`"`) {
		return fmt.Errorf("%w: %w", services.ErrDuplicateAssetGroupTagSelectorRuleKey, err)
	}

	return err
}

type selectorRow struct {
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

func toAssetGroupTagSelector(row selectorRow) services.AssetGroupTagSelector {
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

func (s *Store) getSelectors(ctx context.Context, whereClause *sqlbuilder.WhereClause) ([]services.AssetGroupTagSelector, error) {
	var (
		selectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()
		sqlQuery      string
		queryArgs     []any
		rows          pgx.Rows
		selectorRows  []selectorRow
		err           error
	)

	selectBuilder.Select(selectorColumns...)
	selectBuilder.From(tableAssetGroupTagSelectors)
	selectBuilder.AddWhereClause(whereClause)
	selectBuilder.OrderBy("name ASC", "asset_group_tag_id ASC", "id ASC")

	sqlQuery, queryArgs = selectBuilder.Build()

	if rows, err = s.db.Query(ctx, sqlQuery, queryArgs...); err != nil {
		return nil, fmt.Errorf("querying asset group tag selectors: %w", err)
	} else if selectorRows, err = pgx.CollectRows(rows, pgx.RowToStructByName[selectorRow]); err != nil {
		return nil, fmt.Errorf("reading asset group tag selectors: %w", err)
	}

	selectors := make([]services.AssetGroupTagSelector, 0, len(selectorRows))
	for _, row := range selectorRows {
		selectors = append(selectors, toAssetGroupTagSelector(row))
	}

	return selectors, nil
}

// GetSelectorsByExtensionId returns the selectors associated with an extension.
func (s *Store) GetSelectorsByExtensionId(ctx context.Context, extensionId int32) ([]services.AssetGroupTagSelector, error) {
	var (
		condition   = sqlbuilder.NewCond()
		whereClause = sqlbuilder.NewWhereClause()
	)

	whereClause.AddWhereExpr(condition.Args, condition.Equal("extension_id", extensionId))

	return s.getSelectors(ctx, whereClause)
}

// CreateSelectorWithSeedsAndHistory inserts a selector, its seeds, and its creation history record.
func (s *Store) CreateSelectorWithSeedsAndHistory(
	ctx context.Context,
	actor services.Actor,
	selector services.AssetGroupTagSelector,
) (services.AssetGroupTagSelector, error) {
	var (
		insertBuilder      = sqlbuilder.PostgreSQL.NewInsertBuilder()
		sqlQuery           string
		queryArgs          []any
		rows               pgx.Rows
		createdSelectorRow selectorRow
		seeds              = selector.Seeds
		err                error
	)

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return services.AssetGroupTagSelector{}, fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	insertBuilder.InsertInto(tableAssetGroupTagSelectors)
	insertBuilder.Cols(
		"asset_group_tag_id",
		"extension_id",
		"rule_key",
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
	)
	insertBuilder.Values(
		selector.AssetGroupTagId,
		selector.ExtensionId,
		selector.RuleKey,
		sqlbuilder.Raw("NOW()"),
		actor.ActorID,
		sqlbuilder.Raw("NOW()"),
		actor.ActorID,
		selector.DisabledAt,
		selector.DisabledBy,
		selector.Name,
		selector.Description,
		selector.IsDefault,
		selector.AllowDisable,
		selector.AutoCertify,
	)
	insertBuilder.Returning(selectorColumns...)

	sqlQuery, queryArgs = insertBuilder.Build()

	// TODO: audit logs
	if rows, err = tx.Query(ctx, sqlQuery, queryArgs...); err != nil {
		return services.AssetGroupTagSelector{}, fmt.Errorf("creating asset group tag selector: %w", checkSelectorMutationError(err))
	} else if createdSelectorRow, err = pgx.CollectOneRow(rows, pgx.RowToStructByName[selectorRow]); err != nil {
		return services.AssetGroupTagSelector{}, fmt.Errorf("reading created asset group tag selector: %w", checkSelectorMutationError(err))
	}
	// create a substore to run methods within our transaction
	txStore := NewStore(tx)

	selector = toAssetGroupTagSelector(createdSelectorRow)

	if selector.Seeds, err = txStore.insertSelectorSeeds(ctx, selector.ID, seeds); err != nil {
		return services.AssetGroupTagSelector{}, err
	} else if err = txStore.CreateAssetGroupHistoryRecord(
		ctx,
		actor,
		selector.Name,
		services.AssetGroupHistoryActionCreateSelector,
		selector.AssetGroupTagId,
		null.String{},
		null.String{},
	); err != nil {
		return services.AssetGroupTagSelector{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return services.AssetGroupTagSelector{}, fmt.Errorf("committing asset group tag selector creation: %w", err)
	}

	return selector, nil
}

// UpdateOpengraphSelectorWithSeedsAndHistory updates an extension-owned selector,
// optionally replaces its seeds, and writes to history.
func (s *Store) UpdateOpengraphSelectorWithSeedsAndHistory(
	ctx context.Context,
	extensionID int32,
	input services.AssetGroupTagSelector,
) (services.AssetGroupTagSelector, error) {
	var (
		selector           services.AssetGroupTagSelector
		updateBuilder      = sqlbuilder.PostgreSQL.NewUpdateBuilder()
		sqlQuery           string
		queryArgs          []any
		rows               pgx.Rows
		updatedSelectorRow selectorRow
		err                error
	)

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return services.AssetGroupTagSelector{}, fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	updateBuilder.Update(tableAssetGroupTagSelectors)
	updateBuilder.Set(
		updateBuilder.Assign("updated_at", sqlbuilder.Raw("NOW()")),
		updateBuilder.Assign("updated_by", services.OpengraphActor.ActorID),
		updateBuilder.Assign("name", input.Name),
		updateBuilder.Assign("description", input.Description),
		updateBuilder.Assign("disabled_at", input.DisabledAt),
		updateBuilder.Assign("disabled_by", input.DisabledBy),
		updateBuilder.Assign("auto_certify", input.AutoCertify),
		updateBuilder.Assign("is_default", input.IsDefault),
		updateBuilder.Assign("allow_disable", input.AllowDisable),
	)
	updateBuilder.Where(
		updateBuilder.Equal("rule_key", input.RuleKey),
		updateBuilder.Equal("extension_id", extensionID),
	)
	updateBuilder.Returning(selectorColumns...)

	sqlQuery, queryArgs = updateBuilder.Build()

	// TODO: audit logs
	if rows, err = tx.Query(ctx, sqlQuery, queryArgs...); err != nil {
		return services.AssetGroupTagSelector{}, fmt.Errorf("updating OpenGraph asset group tag selector: %w", checkSelectorMutationError(err))
	} else if updatedSelectorRow, err = pgx.CollectOneRow(rows, pgx.RowToStructByName[selectorRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.AssetGroupTagSelector{}, services.ErrAssetGroupTagSelectorNotFound
	} else if err != nil {
		return services.AssetGroupTagSelector{}, fmt.Errorf("reading updated OpenGraph asset group tag selector: %w", checkSelectorMutationError(err))
	}

	txStore := NewStore(tx)
	selector = toAssetGroupTagSelector(updatedSelectorRow)

	if input.Seeds != nil {
		if err = txStore.deleteSelectorSeeds(ctx, selector.ID); err != nil {
			return services.AssetGroupTagSelector{}, err
		} else if selector.Seeds, err = txStore.insertSelectorSeeds(ctx, selector.ID, input.Seeds); err != nil {
			return services.AssetGroupTagSelector{}, err
		}
	}

	if err = txStore.CreateAssetGroupHistoryRecord(
		ctx,
		services.OpengraphActor,
		selector.Name,
		services.AssetGroupHistoryActionUpdateSelector,
		selector.AssetGroupTagId,
		null.String{},
		null.String{},
	); err != nil {
		return services.AssetGroupTagSelector{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return services.AssetGroupTagSelector{}, fmt.Errorf("committing OpenGraph asset group tag selector update: %w", err)
	}

	return selector, nil
}

// DeleteSelectorWithSeedsAndHistory removes a selector and its dependent rows.
func (s *Store) DeleteSelectorWithSeedsAndHistory(
	ctx context.Context,
	actor services.Actor,
	selectorID int,
) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning selector deletion transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	deleteBuilder := sqlbuilder.PostgreSQL.NewDeleteBuilder()
	deleteBuilder.DeleteFrom(tableAssetGroupTagSelectors)
	deleteBuilder.Where(deleteBuilder.Equal("id", selectorID))
	deleteBuilder.Returning("name", "asset_group_tag_id")

	sqlQuery, queryArgs := deleteBuilder.Build()

	type deletedSelectorRow struct {
		AssetGroupTagId int    `db:"asset_group_tag_id"`
		Name            string `db:"name"`
	}

	// TODO: Add audit logging.
	if rows, err := tx.Query(ctx, sqlQuery, queryArgs...); err != nil {
		return fmt.Errorf("deleting asset group tag selector: %w", err)
	} else if deletedSelector, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[deletedSelectorRow]); errors.Is(err, pgx.ErrNoRows) {
		return services.ErrAssetGroupTagSelectorNotFound
	} else if err != nil {
		return fmt.Errorf("reading deleted asset group tag selector %d: %w", selectorID, err)
	} else if err := NewStore(tx).CreateAssetGroupHistoryRecord(
		ctx,
		actor,
		deletedSelector.Name,
		services.AssetGroupHistoryActionDeleteSelector,
		deletedSelector.AssetGroupTagId,
		null.String{},
		null.String{},
	); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing asset group tag selector deletion: %w", err)
	}

	return nil
}
