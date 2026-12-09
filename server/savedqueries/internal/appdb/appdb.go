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
	"github.com/specterops/bloodhound/server/pgtransaction"
	"github.com/specterops/bloodhound/server/savedqueries/internal/services"
)

const (
	tableSavedQueries            = "saved_queries"
	tableSavedQueriesPermissions = "saved_queries_permissions"
)

type pgxQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

type Store struct {
	database pgxQuerier
}

func NewStore(databaseInterface pgxQuerier) *Store {
	return &Store{database: databaseInterface}
}

// NewTransactionStore builds a Store whose reads and writes run inside transaction, so they commit
// or roll back with the caller's other work.
func (s *Store) NewTransactionStore(transaction pgtransaction.Transaction) services.Database {
	return NewStore(transaction)
}
