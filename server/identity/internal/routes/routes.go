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

package routes

import (
	"fmt"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/server/identity/internal/handlers"
)

// Register attaches the identity endpoints to the given router instance.
func Register(routerInst *router.Router, handler *handlers.Handlers) {
	var (
		permissions          = auth.Permissions()
		roleList             = handlers.RoleListView{}
		permissionList       = handlers.PermissionListView{}
		authTokenList        = handlers.AuthTokenListView{}
		userMinimalList      = handlers.UserMinimalListView{}
		roleListRoute        = routerInst.GET("/api/v2/roles", handler.ListRoles)
		roleRoute            = routerInst.GET(fmt.Sprintf("/api/v2/roles/{%s}", api.URIPathVariableRoleID), handler.GetRole)
		permissionRoute      = routerInst.GET(fmt.Sprintf("/api/v2/permissions/{%s}", api.URIPathVariablePermissionID), handler.GetPermission)
		permissionListRoute  = routerInst.GET("/api/v2/permissions", handler.ListPermissions)
		authTokenListRoute   = routerInst.GET("/api/v2/tokens", handler.ListAuthTokens)
		authTokenCreateRoute = routerInst.POST("/api/v2/tokens", handler.CreateAuthToken)
		userMinimalRoute     = routerInst.GET("/api/v2/bloodhound-users-minimal", handler.ListActiveUsersMinimal)
	)

	RegisterUserListRoute(routerInst, handler, "/api/v2/bloodhound-users")
	RegisterCreateUserRoute(routerInst, handler, "/api/v2/bloodhound-users")
	roleListRoute.RequirePermissions(permissions.AuthManageSelf).WithFilters(roleList).WithSort(roleList)
	roleRoute.RequirePermissions(permissions.AuthManageSelf)
	permissionRoute.RequirePermissions(permissions.AuthManageSelf)
	permissionListRoute.RequirePermissions(permissions.AuthManageSelf).WithSort(permissionList).WithFilters(permissionList)
	authTokenListRoute.RequirePermissions(permissions.AuthCreateToken).AuthorizeUserManagementAccess().WithSort(authTokenList).WithFilters(authTokenList)
	authTokenCreateRoute.RequirePermissions(permissions.AuthCreateToken).AuthorizeUserManagementAccess()
	userMinimalRoute.RequirePermissions(permissions.AuthReadUsersMinimal).WithSort(userMinimalList).WithFilters(userMinimalList)
}

func RegisterCreateUserRoute(routerInst *router.Router, handler *handlers.Handlers, path string) *router.Route {
	return routerInst.POST(path, handler.CreateUser).RequirePermissions(auth.Permissions().AuthManageUsers)
}

// RegisterUserListRoute registers the list-users route at the given path and returns it. It is
// exported so the enterprise /api/v2/bhe-users backwards-compat alias can reuse the same route.
func RegisterUserListRoute(routerInst *router.Router, handler *handlers.Handlers, path string) *router.Route {
	var (
		permissions = auth.Permissions()
		userList    = handlers.UserListView{}
	)

	return routerInst.GET(path, handler.ListUsers).RequireAtLeastOnePermission(permissions.AuthManageUsers, permissions.AuthReadUsers).WithSort(userList).WithFilters(userList)
}
