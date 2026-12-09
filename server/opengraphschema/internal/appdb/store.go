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
package appdb

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/specterops/bloodhound/server/pgtransaction"
)

// pgxQuerier is the read/write surface shared by both the connection pool and
// an open transaction (pgx.Tx satisfies it), letting a single helper run
// against either without a tx-vs-pool variant.
type pgxQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// pgxDriver is pgxQuerier plus the ability to open a transaction. Both the
// connection pool and an open transaction satisfy it: Begin on the pool starts a
// real transaction, while Begin on a transaction opens a savepoint. Store methods
// must use Begin rather than BeginTx so they nest inside a caller's transaction.
type pgxDriver interface {
	pgxQuerier
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Store reads and writes OpenGraph extension schema data to/from PostgreSQL. Callers receive
// services-layer sentinels rather than raw driver errors.
type Store struct {
	db pgxDriver
}

// NewStore returns a Store backed by the provided pgx connection pool or open transaction.
func NewStore(db pgxDriver) *Store {
	return &Store{db: db}
}

// BeginTransaction opens a transaction so the service can run several store and
// cross-slice adapter writes atomically. On a pool-backed store this is a real
// transaction; on a transaction-bound store it is a savepoint.
func (s *Store) BeginTransaction(ctx context.Context) (pgtransaction.Transaction, error) {
	if transaction, err := s.db.Begin(ctx); err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	} else {
		return transaction, nil
	}
}

// NewTransactionStore builds a Store whose reads and writes run inside transaction, so
// they commit or roll back with everything else the service does in it.
func (s *Store) NewTransactionStore(transaction pgtransaction.Transaction) services.Database {
	return NewStore(transaction)
}
