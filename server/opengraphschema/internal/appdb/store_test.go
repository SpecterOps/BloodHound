package appdb_test

import (
	"context"
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_BeginTransaction(t *testing.T) {
	t.Parallel()

	var (
		ctx           = context.Background()
		databaseError = errors.New("db error")
	)

	tests := []struct {
		name      string
		setupMock func(pgxmock.PgxPoolIface)
		wantErr   error
		context   string
	}{
		{
			name: "error_-_wraps_begin_error",
			setupMock: func(pool pgxmock.PgxPoolIface) {
				pool.ExpectBegin().WillReturnError(databaseError)
			},
			wantErr: databaseError,
			context: "beginning transaction",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			store, pool := newTestStore(t)
			test.setupMock(pool)

			transaction, err := store.BeginTransaction(ctx)
			assert.ErrorIs(t, err, test.wantErr)
			assert.ErrorContains(t, err, test.context)
			assert.Nil(t, transaction)
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}
