// Package pgtransaction defines the PostgreSQL transaction handle that slices pass across adapter
// boundaries so their writes commit or roll back together.
package pgtransaction

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Transaction is an open PostgreSQL transaction owned by one service, which builds transaction-bound stores
// and adapters from it and then commits or rolls back once. Begin opens a savepoint, so a store's own
// Begin-guarded writes nest inside the caller's transaction. The statement methods are a superset of each
// slice's package-local pgxQuerier, so NewTransactionStore(tx) can pass it to NewStore. pgx.Tx implements it.
type Transaction interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}
