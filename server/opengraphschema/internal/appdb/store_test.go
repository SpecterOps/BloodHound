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
