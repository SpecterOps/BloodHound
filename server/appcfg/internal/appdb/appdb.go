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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
)

// pgxQuerier lists only the pgx methods this package actually calls.
type pgxQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}

// Store implements persistence for application configuration features.
type Store struct {
	db              pgxQuerier
	parameterSource appcfg.ParameterValueSource
}

// NewStore returns a new Store backed by the given pgx connection pool.
func NewStore(databaseInterface pgxQuerier, sources ...appcfg.ParameterValueSource) *Store {
	var store = &Store{db: databaseInterface}
	if len(sources) > 0 {
		store.parameterSource = sources[0]
	}
	return store
}
