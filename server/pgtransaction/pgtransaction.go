// Package pgtransaction defines the PostgreSQL connection and transaction handles that feature
// slices pass across adapter boundaries so their writes commit or roll back together.
package pgtransaction

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Conn is a PostgreSQL connection a store runs on: the pool, or an open transaction. Store and
// adapter constructors accept it, so a composition root builds the same dependency graph on the
// pool at startup and on a transaction when a service needs one.
//
// Its methods must stay a superset of every store's package-local pgx interface; passing a Conn to
// a store's NewStore enforces that at compile time. Begin on a transaction opens a savepoint, so a
// store that guards its own multi-statement writes with Begin nests inside the caller's transaction.
type Conn interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Transaction is an open PostgreSQL transaction owned by a service, which commits or rolls it back
// once. Services depend on this type rather than pgx directly; pgx.Tx is the production
// implementation.
type Transaction interface {
	Conn
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// Fail the build if the pool or pgx.Tx stop satisfying these interfaces.
var (
	_ Conn        = (*pgxpool.Pool)(nil)
	_ Transaction = pgx.Tx(nil)
)
