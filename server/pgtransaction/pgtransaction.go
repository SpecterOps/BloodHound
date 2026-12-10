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
// Package pgtransaction defines the PostgreSQL transaction handle that feature slices pass
// across adapter boundaries so their writes commit or roll back together.
package pgtransaction

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Transaction is an open PostgreSQL transaction owned by a service. The service builds
// transaction-bound stores and adapters from it, then commits or rolls back once. Begin on a
// Transaction opens a savepoint, so a store that guards its own multi-statement writes with Begin
// nests inside the caller's transaction instead of committing independently.
//
// Services name this type in their transaction-binding contracts because they cannot see a store's
// package-local pgx interface. Its statement methods must stay a superset of those interfaces,
// which a store's NewTransactionStore enforces at compile time by passing it to NewStore.
//
// Services depend on this type rather than pgx directly; pgx.Tx is the production implementation.
type Transaction interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// Fail the build if pgx.Tx stops satisfying Transaction.
var _ Transaction = pgx.Tx(nil)
