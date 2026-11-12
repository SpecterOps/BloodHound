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
	"time"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/cmd/api/src/database/types"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	"github.com/specterops/bloodhound/server/appcfg/internal/services"
)

const tableParameters = "parameters"

type ParameterRow struct {
	ID          int32             `db:"id"`
	Key         string            `db:"key"`
	Name        string            `db:"name"`
	Description string            `db:"description"`
	Value       types.JSONBObject `db:"value"`

	CreatedAt null.Time `db:"created_at"`
	UpdatedAt null.Time `db:"updated_at"`
	// DeletedAt is not actually stored in the DB
}

func toParameter(row ParameterRow) services.Parameter {
	return services.Parameter{
		ID:          row.ID,
		Key:         services.ParameterKey(row.Key),
		Name:        row.Name,
		Description: row.Description,
		Value:       row.Value,
		CreatedAt:   row.CreatedAt.ValueOrZero(),
		UpdatedAt:   row.UpdatedAt.ValueOrZero(),
	}
}

func (s *Store) GetConfigurationParameter(ctx context.Context, parameterKey services.ParameterKey) (services.Parameter, error) {
	var (
		row  ParameterRow
		rows pgx.Rows
		err  error
	)

	selectBuilder := sqlbuilder.PostgreSQL.NewSelectBuilder()
	selectBuilder.Select(
		"id",
		"key",
		"name",
		"description",
		"value",
		"created_at",
		"updated_at",
	)
	selectBuilder.From(tableParameters)
	selectBuilder.Where(selectBuilder.Equal("key", string(parameterKey)))
	selectBuilder.Limit(1)

	sqlQuery, args := selectBuilder.Build()

	rows, err = s.db.Query(ctx, sqlQuery, args...)
	if err != nil {
		return services.Parameter{}, err
	}

	row, err = pgx.CollectOneRow(rows, pgx.RowToStructByName[ParameterRow])
	if errors.Is(err, pgx.ErrNoRows) {
		return services.Parameter{}, services.ErrNotFound
	}
	if err != nil {
		return services.Parameter{}, fmt.Errorf("reading rows: %w", err)
	}

	parameter := toParameter(row)
	if s.parameterSource != nil {
		key := appcfg.ParameterKey(parameterKey)
		values, err := s.parameterSource(ctx, []appcfg.ParameterKey{key})
		if err != nil {
			return services.Parameter{}, err
		}
		if value, ok := values[key]; ok {
			parameter.Value = value
		}
	}
	return parameter, nil
}

func (s *Store) GetAllConfigurationParameters(ctx context.Context) (services.Parameters, error) {
	var (
		parameterRows []ParameterRow
		rows          pgx.Rows
		err           error
	)

	selectBuilder := sqlbuilder.PostgreSQL.NewSelectBuilder()
	selectBuilder.Select(
		"id",
		"key",
		"name",
		"description",
		"value",
		"created_at",
		"updated_at",
	)
	selectBuilder.From(tableParameters)

	sqlQuery, args := selectBuilder.Build()

	rows, err = s.db.Query(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	} else if parameterRows, err = pgx.CollectRows(rows, pgx.RowToStructByName[ParameterRow]); err != nil {
		return nil, fmt.Errorf("reading rows: %w", err)
	}

	returnParameters := []services.Parameter{}

	for _, row := range parameterRows {
		returnParameters = append(returnParameters, toParameter(row))
	}

	if s.parameterSource != nil {
		keys := make([]appcfg.ParameterKey, 0, len(returnParameters))
		for _, parameter := range returnParameters {
			keys = append(keys, appcfg.ParameterKey(parameter.Key))
		}
		values, err := s.parameterSource(ctx, keys)
		if err != nil {
			return nil, err
		}
		for index, key := range keys {
			if value, ok := values[key]; ok {
				returnParameters[index].Value = value
			}
		}
	}
	return returnParameters, nil
}

func (s *Store) UpsertConfigurationParameter(ctx context.Context, parameterKey services.ParameterKey, value types.JSONBObject) error {
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer func() {
		// Rollback is a no-op once the transaction has been committed.
		_ = tx.Rollback(ctx)
	}()

	now := time.Now().UTC()

	insertBuilder := sqlbuilder.PostgreSQL.NewInsertBuilder()
	insertBuilder.InsertInto(tableParameters)
	insertBuilder.Cols("key", "value", "name", "description", "created_at", "updated_at")
	insertBuilder.Values(parameterKey, value, "", "", now, now)
	insertBuilder.SQL(`
		ON CONFLICT (key) DO UPDATE SET
        value = EXCLUDED.value,
        updated_at = EXCLUDED.updated_at
	`)

	sqlQuery, args := insertBuilder.Build()
	if _, err = tx.Exec(ctx, sqlQuery, args...); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
