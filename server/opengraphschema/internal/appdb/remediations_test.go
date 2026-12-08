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

package appdb_test

import (
	"context"
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v6"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/require"
)

const (
	expectedCreateRemediationSQL           = `WITH inserted_remediations AS (INSERT INTO schema_remediations (finding_id, content_type, content) VALUES ($1, $2, $3), ($4, $5, $6), ($7, $8, $9), ($10, $11, $12) RETURNING finding_id, content_type, content) SELECT finding_id, MAX(content) FILTER (WHERE content_type = 'short_description') AS short_description, MAX(content) FILTER (WHERE content_type = 'long_description') AS long_description, MAX(content) FILTER (WHERE content_type = 'short_remediation') AS short_remediation, MAX(content) FILTER (WHERE content_type = 'long_remediation') AS long_remediation FROM inserted_remediations GROUP BY finding_id`
	expectedGetRemediationByFindingIDSQL   = `SELECT finding_id, MAX(content) FILTER (WHERE content_type = 'short_description') AS short_description, MAX(content) FILTER (WHERE content_type = 'long_description') AS long_description, MAX(content) FILTER (WHERE content_type = 'short_remediation') AS short_remediation, MAX(content) FILTER (WHERE content_type = 'long_remediation') AS long_remediation FROM schema_remediations WHERE finding_id = $1 GROUP BY finding_id`
	expectedGetRemediationByFindingNameSQL = `SELECT sr.finding_id, MAX(sr.content) FILTER (WHERE sr.content_type = 'short_description') AS short_description, MAX(sr.content) FILTER (WHERE sr.content_type = 'long_description') AS long_description, MAX(sr.content) FILTER (WHERE sr.content_type = 'short_remediation') AS short_remediation, MAX(sr.content) FILTER (WHERE sr.content_type = 'long_remediation') AS long_remediation FROM schema_remediations AS sr JOIN schema_findings AS sf ON sr.finding_id = sf.id WHERE sf.name = $1 GROUP BY sr.finding_id, sf.display_name`
	expectedUpdateRemediationSQL           = `WITH upserted_remediations AS (INSERT INTO schema_remediations (finding_id, content_type, content) VALUES ($1, $2, $3), ($4, $5, $6), ($7, $8, $9), ($10, $11, $12) ON CONFLICT (finding_id, content_type) DO UPDATE SET content = EXCLUDED.content RETURNING finding_id, content_type, content) SELECT finding_id, MAX(content) FILTER (WHERE content_type = 'short_description') AS short_description, MAX(content) FILTER (WHERE content_type = 'long_description') AS long_description, MAX(content) FILTER (WHERE content_type = 'short_remediation') AS short_remediation, MAX(content) FILTER (WHERE content_type = 'long_remediation') AS long_remediation FROM upserted_remediations GROUP BY finding_id`
	expectedDeleteRemediationSQL           = `DELETE FROM schema_remediations WHERE finding_id = $1`
)

func remediationResultColumns() []string {
	return []string{
		"finding_id", "short_description", "long_description", "short_remediation", "long_remediation",
	}
}

func TestStore_CreateRemediation_Success(t *testing.T) {
	t.Parallel()

	var (
		ctx              = context.Background()
		findingID        = int32(7)
		shortDescription = "short description"
		longDescription  = "long description"
		shortRemediation = "short remediation"
		longRemediation  = "long remediation"
	)
	store, pool := newTestStore(t)
	pool.ExpectQuery(expectedCreateRemediationSQL).
		WithArgs(
			findingID, "short_description", shortDescription,
			findingID, "long_description", longDescription,
			findingID, "short_remediation", shortRemediation,
			findingID, "long_remediation", longRemediation,
		).
		WillReturnRows(pool.NewRows(remediationResultColumns()).
			AddRow(findingID, shortDescription, longDescription, shortRemediation, longRemediation)).
		RowsWillBeClosed()

	remediation, err := store.CreateRemediation(ctx, findingID, shortDescription, longDescription, shortRemediation, longRemediation)
	require.NoError(t, err)
	require.Equal(t, services.Remediation{
		FindingID:        findingID,
		ShortDescription: shortDescription,
		LongDescription:  longDescription,
		ShortRemediation: shortRemediation,
		LongRemediation:  longRemediation,
	}, remediation)
	require.NoError(t, pool.ExpectationsWereMet())
}

func TestStore_GetRemediationByFindingId_Success(t *testing.T) {
	t.Parallel()

	var (
		ctx       = context.Background()
		findingID = int32(7)
	)
	store, pool := newTestStore(t)
	pool.ExpectQuery(expectedGetRemediationByFindingIDSQL).
		WithArgs(findingID).
		WillReturnRows(pool.NewRows(remediationResultColumns()).
			AddRow(findingID, "short description", "long description", "short remediation", "long remediation")).
		RowsWillBeClosed()

	remediation, err := store.GetRemediationByFindingId(ctx, findingID)
	require.NoError(t, err)
	require.Equal(t, services.Remediation{
		FindingID:        findingID,
		ShortDescription: "short description",
		LongDescription:  "long description",
		ShortRemediation: "short remediation",
		LongRemediation:  "long remediation",
	}, remediation)
	require.NoError(t, pool.ExpectationsWereMet())
}

func TestStore_GetRemediationByFindingName_Success(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		findingID   = int32(7)
		findingName = "finding"
	)
	store, pool := newTestStore(t)
	pool.ExpectQuery(expectedGetRemediationByFindingNameSQL).
		WithArgs(findingName).
		WillReturnRows(pool.NewRows(remediationResultColumns()).
			AddRow(findingID, "short description", "long description", "short remediation", "long remediation")).
		RowsWillBeClosed()

	remediation, err := store.GetRemediationByFindingName(ctx, findingName)
	require.NoError(t, err)
	require.Equal(t, services.Remediation{
		FindingID:        findingID,
		ShortDescription: "short description",
		LongDescription:  "long description",
		ShortRemediation: "short remediation",
		LongRemediation:  "long remediation",
	}, remediation)
	require.NoError(t, pool.ExpectationsWereMet())
}

func TestStore_UpdateRemediation_Success(t *testing.T) {
	t.Parallel()

	var (
		ctx              = context.Background()
		findingID        = int32(7)
		shortDescription = "short description"
		longDescription  = "long description"
		shortRemediation = "short remediation"
		longRemediation  = "long remediation"
	)
	store, pool := newTestStore(t)
	pool.ExpectQuery(expectedUpdateRemediationSQL).
		WithArgs(
			findingID, "short_description", shortDescription,
			findingID, "long_description", longDescription,
			findingID, "short_remediation", shortRemediation,
			findingID, "long_remediation", longRemediation,
		).
		WillReturnRows(pool.NewRows(remediationResultColumns()).
			AddRow(findingID, shortDescription, longDescription, shortRemediation, longRemediation)).
		RowsWillBeClosed()

	remediation, err := store.UpdateRemediation(ctx, findingID, shortDescription, longDescription, shortRemediation, longRemediation)
	require.NoError(t, err)
	require.Equal(t, services.Remediation{
		FindingID:        findingID,
		ShortDescription: shortDescription,
		LongDescription:  longDescription,
		ShortRemediation: shortRemediation,
		LongRemediation:  longRemediation,
	}, remediation)
	require.NoError(t, pool.ExpectationsWereMet())
}

func TestStore_DeleteRemediation_Success(t *testing.T) {
	t.Parallel()

	store, pool := newTestStore(t)
	pool.ExpectExec(expectedDeleteRemediationSQL).
		WithArgs(int32(7)).
		WillReturnResult(pgxmock.NewResult("DELETE", 4))

	require.NoError(t, store.DeleteRemediation(context.Background(), 7))
	require.NoError(t, pool.ExpectationsWereMet())
}

func TestStore_CreateRemediation_DBFailures(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		findingID   = int32(7)
		short       = "short description"
		long        = "long description"
		shortFix    = "short remediation"
		longFix     = "long remediation"
		databaseErr = errors.New("database error")
		args        = []any{
			findingID, "short_description", short,
			findingID, "long_description", long,
			findingID, "short_remediation", shortFix,
			findingID, "long_remediation", longFix,
		}
	)

	t.Run("query error", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedCreateRemediationSQL).WithArgs(args...).WillReturnError(databaseErr)

		_, err := store.CreateRemediation(ctx, findingID, short, long, shortFix, longFix)
		require.ErrorIs(t, err, databaseErr)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error collecting returned row", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedCreateRemediationSQL).
			WithArgs(args...).
			WillReturnRows(pool.NewRows(remediationResultColumns()).AddRow("invalid-id", short, long, shortFix, longFix)).
			RowsWillBeClosed()

		_, err := store.CreateRemediation(ctx, findingID, short, long, shortFix, longFix)
		require.Error(t, err)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}

func TestStore_GetRemediationByFindingId_DBFailures(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		findingID   = int32(7)
		databaseErr = errors.New("database error")
	)

	t.Run("query error", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetRemediationByFindingIDSQL).
			WithArgs(findingID).
			WillReturnError(databaseErr)

		_, err := store.GetRemediationByFindingId(ctx, findingID)
		require.ErrorIs(t, err, databaseErr)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error collecting returned row", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetRemediationByFindingIDSQL).
			WithArgs(findingID).
			WillReturnRows(pool.NewRows(remediationResultColumns()).AddRow("invalid-id", "short", "long", "short fix", "long fix")).
			RowsWillBeClosed()

		_, err := store.GetRemediationByFindingId(ctx, findingID)
		require.Error(t, err)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}

func TestStore_GetRemediationByFindingName_DBFailures(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		findingName = "finding"
		databaseErr = errors.New("database error")
	)

	t.Run("query error", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetRemediationByFindingNameSQL).
			WithArgs(findingName).
			WillReturnError(databaseErr)

		_, err := store.GetRemediationByFindingName(ctx, findingName)
		require.ErrorIs(t, err, databaseErr)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error collecting returned row", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedGetRemediationByFindingNameSQL).
			WithArgs(findingName).
			WillReturnRows(pool.NewRows(remediationResultColumns()).AddRow(
				"invalid-id", "short", "long", "short fix", "long fix",
			)).RowsWillBeClosed()

		_, err := store.GetRemediationByFindingName(ctx, findingName)
		require.Error(t, err)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}

func TestStore_UpdateRemediation_DBFailures(t *testing.T) {
	t.Parallel()

	var (
		ctx         = context.Background()
		findingID   = int32(7)
		short       = "short description"
		long        = "long description"
		shortFix    = "short remediation"
		longFix     = "long remediation"
		databaseErr = errors.New("database error")
		args        = []any{
			findingID, "short_description", short,
			findingID, "long_description", long,
			findingID, "short_remediation", shortFix,
			findingID, "long_remediation", longFix,
		}
	)

	t.Run("query error", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedUpdateRemediationSQL).WithArgs(args...).WillReturnError(databaseErr)

		_, err := store.UpdateRemediation(ctx, findingID, short, long, shortFix, longFix)
		require.ErrorIs(t, err, databaseErr)
		require.NoError(t, pool.ExpectationsWereMet())
	})

	t.Run("error collecting returned row", func(t *testing.T) {
		t.Parallel()

		store, pool := newTestStore(t)
		pool.ExpectQuery(expectedUpdateRemediationSQL).
			WithArgs(args...).
			WillReturnRows(pool.NewRows(remediationResultColumns()).AddRow("invalid-id", short, long, shortFix, longFix)).
			RowsWillBeClosed()

		_, err := store.UpdateRemediation(ctx, findingID, short, long, shortFix, longFix)
		require.Error(t, err)
		require.NoError(t, pool.ExpectationsWereMet())
	})
}

func TestStore_DeleteRemediation_DBFailure(t *testing.T) {
	t.Parallel()

	databaseErr := errors.New("database error")
	store, pool := newTestStore(t)
	pool.ExpectExec(expectedDeleteRemediationSQL).
		WithArgs(int32(7)).
		WillReturnError(databaseErr)

	require.ErrorIs(t, store.DeleteRemediation(context.Background(), 7), databaseErr)
	require.NoError(t, pool.ExpectationsWereMet())
}
