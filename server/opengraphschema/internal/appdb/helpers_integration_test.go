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

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/require"
)

// testSetupData carries the ids produced by seedNodeKind so table-driven cases can
// reference the seeded node kind (and its kind and owning extension) without re-querying.
type testSetupData struct {
	kindID      int32
	nodeKindID  int32
	extensionID int32
}

func seedExtension(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int32 {
	t.Helper()

	var extensionID int32
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO schema_extensions (name, display_name, version, is_builtin, namespace)
		VALUES ('TestExtension', 'Test Extension', '1.0.0', false, 'TST')
		RETURNING id`).Scan(&extensionID))
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM schema_extensions WHERE id = $1`, extensionID)
		require.NoError(t, err)
	})

	return extensionID
}

// seedNodeKind inserts a kind and a schema_node_kinds row for a seeded extension.
func seedNodeKind(t *testing.T, ctx context.Context, pool *pgxpool.Pool) testSetupData {
	t.Helper()

	extensionID := seedExtension(t, ctx, pool)

	var kindID int32
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO kind (name) VALUES ('TestNodeKind') RETURNING id`).Scan(&kindID))
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM kind WHERE id = $1`, kindID)
		require.NoError(t, err)
	})

	var nodeKindID int32
	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO schema_node_kinds (schema_extension_id, kind_id, display_name, description, is_display_kind, icon, icon_color)
		VALUES ($1, $2, 'Test Node Kind', 'a test node kind', true, 'user', '#fff')
		RETURNING id`, extensionID, kindID).Scan(&nodeKindID))

	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM schema_node_kinds WHERE id = $1`, nodeKindID)
		require.NoError(t, err)
	})

	return testSetupData{kindID: kindID, nodeKindID: nodeKindID, extensionID: extensionID}
}

// seedEnvironment inserts an environment and returns its expected list projection.
func seedEnvironment(t *testing.T, pool *pgxpool.Pool, extName, kindName string, isBuiltin bool) services.Environment {
	t.Helper()
	ctx := context.Background()
	environment := services.Environment{
		SchemaExtensionDisplayName: extName + " Display",
		EnvironmentKindName:        kindName,
	}

	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO schema_extensions (name, namespace, display_name, version, is_builtin)
		VALUES ($1, $2, $3, '1.0.0', $4) RETURNING id
	`, extName, extName, environment.SchemaExtensionDisplayName, isBuiltin).Scan(&environment.SchemaExtensionID))

	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ($1) RETURNING id`, kindName).Scan(&environment.EnvironmentKindID))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO kind (name) VALUES ($1) RETURNING id`, kindName+"_source").Scan(&environment.SourceKindID))

	require.NoError(t, pool.QueryRow(ctx, `
		INSERT INTO schema_environments (schema_extension_id, environment_kind_id, source_kind_id)
		VALUES ($1, $2, $3) RETURNING id, created_at, updated_at`,
		environment.SchemaExtensionID, environment.EnvironmentKindID, environment.SourceKindID).
		Scan(&environment.ID, &environment.CreatedAt, &environment.UpdatedAt))

	return environment
}
