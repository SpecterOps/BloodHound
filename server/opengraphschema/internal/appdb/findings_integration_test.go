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

//go:build integration

package appdb_test

import (
	"context"
	"testing"

	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_CreateSchemaFinding_Integration(t *testing.T) {
	var (
		ctx         = context.Background()
		store, pool = setupStore(t)
		data        = seedNodeKind(t, ctx, pool)
	)

	var environmentID int32
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO kind (name) VALUES ('TestFindingEnvironment') RETURNING id
	`).Scan(&environmentID))
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM kind WHERE id = $1`, environmentID)
		require.NoError(t, err)
	})

	const (
		findingName   = "TestFinding"
		displayName   = "Test Finding"
		pzDisplayName = "Test Finding in PZ"
	)

	finding, err := store.CreateFinding(
		ctx,
		services.FindingTypeRelationship,
		data.extensionID,
		data.kindID,
		environmentID,
		findingName,
		displayName,
		pzDisplayName,
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM schema_findings WHERE id = $1`, finding.ID)
		require.NoError(t, err)
	})

	assert.NotZero(t, finding.ID)
	assert.Equal(t, services.FindingTypeRelationship, finding.Type)
	assert.Equal(t, data.extensionID, finding.SchemaExtensionId)
	assert.Equal(t, data.kindID, finding.KindId)
	assert.Equal(t, environmentID, finding.EnvironmentId)
	assert.Equal(t, findingName, finding.Name)
	assert.Equal(t, displayName, finding.DisplayName)
	assert.Equal(t, pzDisplayName, finding.PZDisplayName.ValueOrZero())
	assert.True(t, finding.PZDisplayName.Valid)
	assert.False(t, finding.CreatedAt.IsZero())

	t.Run("unique constraint violation", func(t *testing.T) {
		_, err := store.CreateFinding(
			ctx,
			services.FindingTypeRelationship,
			data.extensionID,
			data.kindID,
			environmentID,
			findingName,
			displayName,
			pzDisplayName,
		)
		require.ErrorIs(t, err, services.ErrDuplicateSchemaFindingName)
	})
}
