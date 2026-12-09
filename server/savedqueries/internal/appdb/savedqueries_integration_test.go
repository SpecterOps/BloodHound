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

	"github.com/gofrs/uuid"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/server/internal/servertest"
	"github.com/specterops/bloodhound/server/savedqueries/internal/appdb"
	"github.com/specterops/bloodhound/server/savedqueries/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_SavedQueries_Integration(t *testing.T) {
	var (
		ctx               = context.Background()
		databaseInterface = servertest.NewDatabase(t)
		pool              = databaseInterface.Pool()
		store             = appdb.NewStore(pool)
		extensionUserID   = uuid.Nil.String()
		publicQueryKey    = "public-extension-query"
		hiddenQueryKey    = "hidden-extension-query"
	)

	owner, err := databaseInterface.CreateUser(ctx, model.User{
		PrincipalName: "saved-query-owner@example.com",
		EmailAddress:  null.StringFrom("saved-query-owner@example.com"),
	})
	require.NoError(t, err)
	reader, err := databaseInterface.CreateUser(ctx, model.User{
		PrincipalName: "saved-query-reader@example.com",
		EmailAddress:  null.StringFrom("saved-query-reader@example.com"),
	})
	require.NoError(t, err)
	extension, err := databaseInterface.CreateGraphSchemaExtension(ctx, "SavedQueryStore", "Saved Query Store", "1.0.0", "saved_query_store")
	require.NoError(t, err)

	var (
		ownerID  = owner.ID.String()
		readerID = reader.ID.String()

		privateQuery         services.SavedQuery
		sharedQuery          services.SavedQuery
		publicQuery          services.SavedQuery
		publicExtensionQuery services.SavedQuery
		hiddenExtensionQuery services.SavedQuery
	)

	t.Run("CreateSavedQuery/user_query", func(t *testing.T) {
		privateQuery, err = store.CreateSavedQuery(ctx, ownerID, "Private query", "MATCH (n) RETURN n", "Only the owner", nil, nil, "")
		require.NoError(t, err)

		assert.NotZero(t, privateQuery.ID)
		assert.Equal(t, ownerID, privateQuery.UserID)
		assert.Equal(t, "Private query", privateQuery.Name)
		assert.Equal(t, "MATCH (n) RETURN n", privateQuery.Query)
		assert.Equal(t, "Only the owner", privateQuery.Description)
		assert.Nil(t, privateQuery.SchemaExtensionID)
		assert.Nil(t, privateQuery.QueryKey)
		assert.False(t, privateQuery.CreatedAt.IsZero())
		assert.False(t, privateQuery.UpdatedAt.IsZero())

		sharedQuery, err = store.CreateSavedQuery(ctx, ownerID, "Shared query", "MATCH (n:User) RETURN n", "Shared with the reader", nil, nil, "")
		require.NoError(t, err)
		publicQuery, err = store.CreateSavedQuery(ctx, ownerID, "Public query", "MATCH (n:Group) RETURN n", "Everyone", nil, nil, "")
		require.NoError(t, err)
	})

	t.Run("CreateSavedQuery/extension_query", func(t *testing.T) {
		publicExtensionQuery, err = store.CreateSavedQuery(ctx, extensionUserID, "Public extension query", "MATCH (n:Computer) RETURN n", "From an extension", &extension.ID, &publicQueryKey, "extension")
		require.NoError(t, err)

		assert.Equal(t, extensionUserID, publicExtensionQuery.UserID)
		require.NotNil(t, publicExtensionQuery.SchemaExtensionID)
		assert.Equal(t, extension.ID, *publicExtensionQuery.SchemaExtensionID)
		require.NotNil(t, publicExtensionQuery.QueryKey)
		assert.Equal(t, publicQueryKey, *publicExtensionQuery.QueryKey)
		assert.Equal(t, "extension", publicExtensionQuery.Category)

		hiddenExtensionQuery, err = store.CreateSavedQuery(ctx, extensionUserID, "Hidden extension query", "MATCH (n:Domain) RETURN n", "Never made public", &extension.ID, &hiddenQueryKey, "extension")
		require.NoError(t, err)
	})

	t.Run("CreateSavedQuery/duplicate_user_query_name", func(t *testing.T) {
		_, err := store.CreateSavedQuery(ctx, ownerID, privateQuery.Name, "MATCH (n) RETURN n LIMIT 1", "", nil, nil, "")
		require.ErrorIs(t, err, services.ErrSavedQueryAlreadyExists)
	})

	t.Run("CreateSavedQuery/same_name_for_different_users", func(t *testing.T) {
		readerQuery, err := store.CreateSavedQuery(ctx, readerID, privateQuery.Name, "MATCH (n) RETURN n", "", nil, nil, "")
		require.NoError(t, err)
		require.NoError(t, store.DeleteSavedQuery(ctx, readerQuery.ID))
	})

	t.Run("CreateSavedQuery/duplicate_extension_query_key", func(t *testing.T) {
		_, err := store.CreateSavedQuery(ctx, extensionUserID, "Another name", "MATCH (n) RETURN n", "", &extension.ID, &publicQueryKey, "extension")
		require.ErrorIs(t, err, services.ErrSavedQueryAlreadyExists)
	})

	t.Run("CreateSavedQuery/query_key_without_extension_violates_shape", func(t *testing.T) {
		_, err := store.CreateSavedQuery(ctx, ownerID, "Malformed query", "MATCH (n) RETURN n", "", nil, &publicQueryKey, "")
		require.Error(t, err)
		assert.NotErrorIs(t, err, services.ErrSavedQueryAlreadyExists)
	})

	t.Run("CreateSavedQuery/missing_extension", func(t *testing.T) {
		missingExtensionID := int32(2147483647)
		_, err := store.CreateSavedQuery(ctx, extensionUserID, "Orphan query", "MATCH (n) RETURN n", "", &missingExtensionID, &publicQueryKey, "extension")
		require.Error(t, err)
	})

	t.Run("CreateSavedQueryPermissionToPublic/replaces_user_shares", func(t *testing.T) {
		var nonPublicPermissions int

		_, err := databaseInterface.CreateSavedQueryPermissionsToUsers(ctx, sharedQuery.ID, reader.ID)
		require.NoError(t, err)
		_, err = databaseInterface.CreateSavedQueryPermissionsToUsers(ctx, publicQuery.ID, reader.ID)
		require.NoError(t, err)

		permission, err := store.CreateSavedQueryPermissionToPublic(ctx, publicQuery.ID)
		require.NoError(t, err)

		assert.Equal(t, publicQuery.ID, permission.QueryID)
		assert.True(t, permission.Public)
		assert.Nil(t, permission.SharedToUserID)

		require.NoError(t, pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM saved_queries_permissions WHERE query_id = $1 AND public = FALSE`, publicQuery.ID,
		).Scan(&nonPublicPermissions))
		assert.Zero(t, nonPublicPermissions)

		_, err = store.CreateSavedQueryPermissionToPublic(ctx, publicExtensionQuery.ID)
		require.NoError(t, err)
	})

	t.Run("CreateSavedQueryPermissionToPublic/missing_query", func(t *testing.T) {
		_, err := store.CreateSavedQueryPermissionToPublic(ctx, 9223372036854775807)
		require.ErrorIs(t, err, services.ErrSavedQueryNotFound)
	})

	t.Run("GetSavedQueriesByExtensionID/includes_queries_without_permissions", func(t *testing.T) {
		savedQueries, err := store.GetSavedQueriesByExtensionID(ctx, extension.ID)
		require.NoError(t, err)

		require.Len(t, savedQueries, 2)
		assert.ElementsMatch(t,
			[]int64{publicExtensionQuery.ID, hiddenExtensionQuery.ID},
			[]int64{savedQueries[0].ID, savedQueries[1].ID},
		)
		for _, savedQuery := range savedQueries {
			require.NotNil(t, savedQuery.QueryKey)
		}
	})

	t.Run("GetSavedQueriesByExtensionID/unknown_extension", func(t *testing.T) {
		savedQueries, err := store.GetSavedQueriesByExtensionID(ctx, 2147483647)
		require.NoError(t, err)
		assert.Empty(t, savedQueries)
	})

	t.Run("UpdateSavedQuery/success", func(t *testing.T) {
		var (
			name        = "Renamed extension query"
			query       = "MATCH (n:Domain) RETURN n LIMIT 10"
			description = "Updated by the extension"
			category    = "updated"
		)

		updated, err := store.UpdateSavedQuery(ctx, hiddenExtensionQuery.ID, name, query, description, category)
		require.NoError(t, err)

		assert.Equal(t, hiddenExtensionQuery.ID, updated.ID)
		assert.Equal(t, name, updated.Name)
		assert.Equal(t, query, updated.Query)
		assert.Equal(t, description, updated.Description)
		assert.Equal(t, category, updated.Category)
		assert.Equal(t, hiddenExtensionQuery.UserID, updated.UserID)
		assert.Equal(t, hiddenExtensionQuery.QueryKey, updated.QueryKey)
		assert.Equal(t, hiddenExtensionQuery.SchemaExtensionID, updated.SchemaExtensionID)
		assert.True(t, updated.CreatedAt.Equal(hiddenExtensionQuery.CreatedAt))
		assert.False(t, updated.UpdatedAt.Before(hiddenExtensionQuery.UpdatedAt))

		persisted, _, err := store.GetSavedQuery(ctx, hiddenExtensionQuery.ID, ownerID)
		require.NoError(t, err)
		assert.Equal(t, name, persisted.Name)
	})

	t.Run("UpdateSavedQuery/duplicate_name", func(t *testing.T) {
		_, err := store.UpdateSavedQuery(ctx, sharedQuery.ID, privateQuery.Name, sharedQuery.Query, sharedQuery.Description, sharedQuery.Category)
		require.ErrorIs(t, err, services.ErrSavedQueryAlreadyExists)
	})

	t.Run("UpdateSavedQuery/missing_query", func(t *testing.T) {
		_, err := store.UpdateSavedQuery(ctx, 9223372036854775807, privateQuery.Name, privateQuery.Query, privateQuery.Description, privateQuery.Category)
		require.ErrorIs(t, err, services.ErrSavedQueryNotFound)
	})

	t.Run("DeleteSavedQuery/cascades_permissions", func(t *testing.T) {
		var remainingPermissions int

		require.NoError(t, store.DeleteSavedQuery(ctx, publicQuery.ID))

		_, _, err := store.GetSavedQuery(ctx, publicQuery.ID, ownerID)
		require.ErrorIs(t, err, services.ErrSavedQueryNotFound)

		require.NoError(t, pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM saved_queries_permissions WHERE query_id = $1`, publicQuery.ID,
		).Scan(&remainingPermissions))
		assert.Zero(t, remainingPermissions)
	})

	t.Run("DeleteSavedQuery/missing_query", func(t *testing.T) {
		require.ErrorIs(t, store.DeleteSavedQuery(ctx, publicQuery.ID), services.ErrSavedQueryNotFound)
	})
}
