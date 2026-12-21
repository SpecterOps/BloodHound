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

package assetgroups_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/cmd/api/src/api/middleware"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/server/internal/servertest"
	"github.com/specterops/bloodhound/server/modules"
	"github.com/specterops/dawgs/graph"
	"github.com/stretchr/testify/require"
)

type assetGroupResponse struct {
	Data struct {
		ID          int32  `json:"id"`
		Name        string `json:"name"`
		Tag         string `json:"tag"`
		SystemGroup bool   `json:"system_group"`
		MemberCount int    `json:"member_count"`
		// The legacy model has no json tag on Selectors, so the key is capitalized.
		// The UI reads this exact key, so the migration must preserve it.
		Selectors []struct {
			AssetGroupID   int32  `json:"asset_group_id"`
			Name           string `json:"name"`
			Selector       string `json:"selector"`
			SystemSelector bool   `json:"system_selector"`
		} `json:"Selectors"`
	} `json:"data"`
}

func mapKeys(values map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

func TestAssetGroups_GetAssetGroup(t *testing.T) {
	var (
		ctx = context.Background()
		cfg = config.Configuration{}
		// NewHarness provisions an isolated database, wires the production router
		// with the FOSS global middleware, registers your feature's routes, and
		// starts a test server. All resources are torn down automatically.
		harness = servertest.NewHarness(t, func(routerInst *router.Router, db *database.BloodhoundDB) {
			modules.Register(modules.Deps{
				Router: routerInst, Pool: db.Pool(), Graph: &graph.DatabaseSwitch{},
				Config:                  cfg,
				DogTags:                 dogtags.NewTestService(dogtags.TestOverrides{}),
				ConfigUpdateSideEffects: db,
				IdentityResolver:        auth.NewIdentityResolver(),
				RateLimitMiddleware:     func() mux.MiddlewareFunc { return middleware.DefaultRateLimitMiddleware(db) },
			})
		})
		db     = harness.DB
		server = harness.Server
		user   = model.User{
			PrincipalName: "test-user@example.com",
			EmailAddress:  null.StringFrom("test-user@example.com"),
			EULAAccepted:  true, // Required for permission checks to work
			Roles:         model.Roles{servertest.AdminRole(t, ctx, db)},
		}
		// MintJWT persists the user with an auth secret and returns a valid bearer token.
		token = servertest.MintJWT(t, ctx, db, harness.Auther, user)
		// A user with no roles has no GraphDBRead permission.
		readerToken = servertest.MintJWT(t, ctx, db, harness.Auther, model.User{
			PrincipalName: "reader@example.com",
			EmailAddress:  null.StringFrom("reader@example.com"),
			EULAAccepted:  true,
		})
	)

	// Group with no selectors and no collections: member_count must be 0.
	assetGroup, err := db.CreateAssetGroup(ctx, "test-group", "test_tag", false)
	require.NoError(t, err)

	// Group with one selector and a collection of 3 entries: exercises Selectors and member_count.
	richGroup, err := db.CreateAssetGroup(ctx, "rich-group", "rich_tag", false)
	require.NoError(t, err)

	// System group: system_group must be true in the response.
	systemGroup, err := db.CreateAssetGroup(ctx, "system-group", "system_tag", true)
	require.NoError(t, err)

	_, err = db.UpdateAssetGroupSelectors(ctx, richGroup, []model.AssetGroupSelectorSpec{
		{SelectorName: "selector-one", EntityObjectID: "S-1-5-21-1", Action: model.SelectorSpecActionAdd},
	}, false)
	require.NoError(t, err)

	// Older collection with 1 entry: member_count must come from the LATEST collection only.
	err = db.CreateAssetGroupCollection(ctx, model.AssetGroupCollection{AssetGroupID: richGroup.ID}, model.AssetGroupCollectionEntries{
		{ObjectID: "old1", NodeLabel: "User"},
	})
	require.NoError(t, err)

	err = db.CreateAssetGroupCollection(ctx, model.AssetGroupCollection{AssetGroupID: richGroup.ID}, model.AssetGroupCollectionEntries{
		{ObjectID: "obj1", NodeLabel: "User"},
		{ObjectID: "obj2", NodeLabel: "User"},
		{ObjectID: "obj3", NodeLabel: "Computer"},
	})
	require.NoError(t, err)

	t.Run("returns 401 when unauthenticated", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v2/asset-groups/%d", server.URL, assetGroup.ID), nil)
		require.NoError(t, err)

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("returns 200 with valid data", func(t *testing.T) {
		url := fmt.Sprintf("%s/api/v2/asset-groups/%d", server.URL, assetGroup.ID)
		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))

		var result assetGroupResponse
		require.NoError(t, json.Unmarshal(body, &result))
		require.Equal(t, assetGroup.ID, result.Data.ID)
		require.Equal(t, "test-group", result.Data.Name)
		require.Equal(t, "test_tag", result.Data.Tag)
		require.False(t, result.Data.SystemGroup)
		require.Equal(t, 0, result.Data.MemberCount)
		require.Empty(t, result.Data.Selectors)
	})

	t.Run("returns 200 with selectors and member count", func(t *testing.T) {
		url := fmt.Sprintf("%s/api/v2/asset-groups/%d", server.URL, richGroup.ID)
		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))

		var result assetGroupResponse
		require.NoError(t, json.Unmarshal(body, &result))
		require.Equal(t, "application/json", resp.Header.Get("Content-Type"))
		// encoding/json matches keys case-insensitively, so the typed struct above would also accept
		// "selectors". Check the raw body to pin the capitalized key the UI depends on.
		require.Contains(t, string(body), `"Selectors"`)
		require.Equal(t, richGroup.ID, result.Data.ID)
		require.Equal(t, "rich-group", result.Data.Name)
		require.Equal(t, 3, result.Data.MemberCount)
		require.Len(t, result.Data.Selectors, 1)
		require.Equal(t, richGroup.ID, result.Data.Selectors[0].AssetGroupID)
		require.Equal(t, "selector-one", result.Data.Selectors[0].Name)
		require.Equal(t, "S-1-5-21-1", result.Data.Selectors[0].Selector)
		require.False(t, result.Data.Selectors[0].SystemSelector)

		// Exact key sets pin the wire contract, including the always-empty legacy deleted_at.
		var raw struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		require.NoError(t, json.Unmarshal(body, &raw))
		require.ElementsMatch(t, []string{"name", "tag", "system_group", "Selectors", "member_count", "id", "created_at", "updated_at", "deleted_at"}, mapKeys(raw.Data))
		require.JSONEq(t, `{"Time":"0001-01-01T00:00:00Z","Valid":false}`, string(raw.Data["deleted_at"]))

		var selectors []map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(raw.Data["Selectors"], &selectors))
		require.Len(t, selectors, 1)
		require.ElementsMatch(t, []string{"asset_group_id", "name", "selector", "system_selector", "id", "created_at", "updated_at", "deleted_at"}, mapKeys(selectors[0]))
	})

	t.Run("returns 200 with system group flag", func(t *testing.T) {
		url := fmt.Sprintf("%s/api/v2/asset-groups/%d", server.URL, systemGroup.ID)
		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))

		var result assetGroupResponse
		require.NoError(t, json.Unmarshal(body, &result))
		require.Equal(t, systemGroup.ID, result.Data.ID)
		require.True(t, result.Data.SystemGroup)
	})

	t.Run("returns 401 with invalid token", func(t *testing.T) {
		url := fmt.Sprintf("%s/api/v2/asset-groups/%d", server.URL, assetGroup.ID)
		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer invalid-token")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		require.Equal(t, http.StatusUnauthorized, resp.StatusCode, string(body))
	})

	t.Run("returns 403 without GraphDBRead permission", func(t *testing.T) {
		url := fmt.Sprintf("%s/api/v2/asset-groups/%d", server.URL, assetGroup.ID)
		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", readerToken))

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		require.Equal(t, http.StatusForbidden, resp.StatusCode, string(body))
	})

	t.Run("returns 400 with malformed ID", func(t *testing.T) {
		url := fmt.Sprintf("%s/api/v2/asset-groups/%s", server.URL, "not-an-int")
		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(body))
	})

	t.Run("returns 404 with unknown ID", func(t *testing.T) {
		url := fmt.Sprintf("%s/api/v2/asset-groups/%d", server.URL, 99999)
		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)

		require.Equal(t, http.StatusNotFound, resp.StatusCode, string(body))
		require.Contains(t, string(body), "resource not found")
	})
}
