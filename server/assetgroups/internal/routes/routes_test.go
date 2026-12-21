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

package routes_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/server/assetgroups/internal/handlers"
	"github.com/specterops/bloodhound/server/assetgroups/internal/handlers/mocks"
	"github.com/specterops/bloodhound/server/assetgroups/internal/routes"
	"github.com/specterops/bloodhound/server/assetgroups/internal/services"
	"github.com/stretchr/testify/assert"
	testifyMock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newRegisteredRouter(t *testing.T) (router.Router, *mocks.MockAssetGroups) {
	t.Helper()

	var (
		authorizer      = auth.NewAuthorizer(nil)
		routerInst      = router.NewRouter(config.Configuration{}, authorizer, "")
		assetGroupsMock = mocks.NewMockAssetGroups(t)
	)

	routes.Register(&routerInst, handlers.NewHandlersContainer(assetGroupsMock))
	return routerInst, assetGroupsMock
}

func TestRegister(t *testing.T) {
	t.Parallel()

	type args struct {
		method string
		path   string
	}
	type want struct {
		routeRegistered bool
	}

	var (
		routerInst, _ = newRegisteredRouter(t)
		tests         = []struct {
			name string
			args args
			want want
		}{
			{
				name: "Success: registers the GET asset group route",
				args: args{method: http.MethodGet, path: "/api/v2/asset-groups/1"},
				want: want{routeRegistered: true},
			},
		}
	)

	muxRouter := routerInst.MuxRouter()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var match mux.RouteMatch
			request := httptest.NewRequest(tt.args.method, tt.args.path, nil)

			assert.Equal(t, tt.want.routeRegistered, muxRouter.Match(request, &match), "%s %s route should be registered", tt.args.method, tt.args.path)
		})
	}
}

// TestRegister_RoutesRequireAuthentication dispatches real requests through the wired
// router. If the route ever loses RequirePermissions, this test fails.
func TestRegister_RoutesRequireAuthentication(t *testing.T) {
	t.Parallel()

	type args struct {
		method string
		path   string
	}
	type want struct {
		statusCode int
	}

	var (
		routerInst, _ = newRegisteredRouter(t)
		tests         = []struct {
			name string
			args args
			want want
		}{
			{
				name: "Error: unauthenticated GET asset group route - 401",
				args: args{method: http.MethodGet, path: "/api/v2/asset-groups/1"},
				want: want{statusCode: http.StatusUnauthorized},
			},
		}
	)

	handler := routerInst.Handler()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var (
				request  = httptest.NewRequest(tt.args.method, tt.args.path, nil)
				recorder = httptest.NewRecorder()
			)

			handler.ServeHTTP(recorder, request)

			assert.Equal(t, tt.want.statusCode, recorder.Code,
				"unauthenticated %s %s must be rejected by middleware before reaching the handler", tt.args.method, tt.args.path)
		})
	}
}

// TestRegister_GetAssetGroupPermissions pins the permission the legacy route enforced
// (GraphDBRead, registration/v2.go) so a wrong permission on the new route fails here.
func TestRegister_GetAssetGroupPermissions(t *testing.T) {
	t.Parallel()

	type args struct {
		permissions model.Permissions
	}
	type want struct {
		responseCode int
	}

	var (
		permissions = auth.Permissions()
		tests       = []struct {
			name string
			args args
			want want
		}{
			{
				name: "Success: user with GraphDBRead reaches the handler - 200",
				args: args{permissions: model.Permissions{permissions.GraphDBRead}},
				want: want{responseCode: http.StatusOK},
			},
			{
				name: "Error: user with only GraphDBWrite is forbidden - 403",
				args: args{permissions: model.Permissions{permissions.GraphDBWrite}},
				want: want{responseCode: http.StatusForbidden},
			},
			{
				name: "Error: user with no permissions is forbidden - 403",
				args: args{permissions: model.Permissions{}},
				want: want{responseCode: http.StatusForbidden},
			},
		}
	)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var (
				routerInst, assetGroupsMock = newRegisteredRouter(t)
				user                        = model.User{Roles: model.Roles{{Permissions: tt.args.permissions}}}
				recorder                    = httptest.NewRecorder()
				request                     = bhctx.SetRequestContext(
					httptest.NewRequest(http.MethodGet, "/api/v2/asset-groups/3", nil),
					&bhctx.Context{AuthCtx: auth.Context{Owner: user, Session: model.UserSession{User: user}}},
				)
			)

			// The router middleware replaces the request context, so a concrete context cannot match.
			if tt.want.responseCode == http.StatusOK {
				assetGroupsMock.EXPECT().GetAssetGroup(testifyMock.Anything, int32(3)).Return(services.AssetGroup{ID: 3}, nil).Once()
			}

			routerInst.Handler().ServeHTTP(recorder, request)

			require.Equal(t, tt.want.responseCode, recorder.Code, recorder.Body.String())
		})
	}
}
