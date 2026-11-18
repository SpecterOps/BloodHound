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

package handlers

//go:generate go tool mockery

import (
	"context"
	"errors"
	"net/http"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/responses"
	"github.com/specterops/bloodhound/server/identity/internal/services"
)

// Identity defines the identity service boundary for the identity handlers package.
type Identity interface {
	CreateUser(ctx context.Context, input services.CreateUserInput) (services.User, error)
	GetRole(ctx context.Context, id int32) (services.Role, error)
	GetPermission(ctx context.Context, id int) (services.Permission, error)
	ListRoles(ctx context.Context, queryFilters params.Filters, sortItems params.SortItems) ([]services.Role, error)
	ListUsers(ctx context.Context, queryFilters params.Filters, sortItems params.SortItems) ([]services.User, error)
	ListPermissions(ctx context.Context, queryFilters params.Filters, sortItems params.SortItems) ([]services.Permission, error)
	ListAuthTokens(ctx context.Context, requester services.AuthTokenRequester, queryFilters params.Filters, sortItems params.SortItems) ([]services.AuthToken, error)
	ListActiveUsersMinimal(ctx context.Context, queryFilters params.Filters, sortItems params.SortItems) ([]services.UserMinimal, error)
	CreateAuthToken(ctx context.Context, requester services.AuthTokenRequester, request services.CreateAuthTokenRequest) (services.CreatedAuthToken, error)
}

// Handlers is a dependency injection container for identity handlers.
type Handlers struct {
	identity   Identity
	authorizer auth.Authorizer
}

// NewHandlersContainer initializes the Handlers dependency injection container
func NewHandlersContainer(identity Identity, authorizer auth.Authorizer) *Handlers {
	return &Handlers{
		identity:   identity,
		authorizer: authorizer,
	}
}

// GetPermission returns the permission for the id in the request path.
func (s *Handlers) GetPermission(response http.ResponseWriter, request *http.Request) {
	var (
		ctx = request.Context()
	)

	permissionIDValue, err := params.PathInt64(request, api.URIPathVariablePermissionID)
	if err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, api.ErrorResponseDetailsIDMalformed, response)
		return
	}
	permissionID := int(permissionIDValue)
	if int64(permissionID) != permissionIDValue {
		responses.WriteError(ctx, http.StatusBadRequest, api.ErrorResponseDetailsIDMalformed, response)
		return
	}

	permission, err := s.identity.GetPermission(ctx, permissionID)
	if err != nil {
		handleIdentityError(request, response, err)
		return
	}

	responses.WriteBasic(ctx, BuildPermissionView(permission), http.StatusOK, response)
}

// GetRole returns the role for the id in the request path.
func (s *Handlers) GetRole(response http.ResponseWriter, request *http.Request) {
	var (
		ctx = request.Context()
	)

	roleID, err := params.PathInt32(request, api.URIPathVariableRoleID)
	if err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, api.ErrorResponseDetailsIDMalformed, response)
		return
	}

	role, err := s.identity.GetRole(ctx, roleID)
	if err != nil {
		handleIdentityError(request, response, err)
		return
	}

	responses.WriteBasic(ctx, BuildRoleView(role), http.StatusOK, response)
}

// ListRoles returns the roles matching the filters and ordering parsed from the
// request query parameters. The filter and sort middleware validate the query
// parameters against RoleListView and enrich the context before this handler
// runs, so it reads the parsed values directly from the BloodHound context.
func (s *Handlers) ListRoles(response http.ResponseWriter, request *http.Request) {
	var (
		ctx   = request.Context()
		bhCtx = bhctx.Get(ctx)
	)

	roles, err := s.identity.ListRoles(ctx, bhCtx.Filters, bhCtx.Sort)
	if err != nil {
		handleIdentityError(request, response, err)
		return
	}

	responses.WriteBasic(ctx, BuildRoleListView(roles), http.StatusOK, response)
}

// ListUsers returns the users matching the filters and ordering parsed from the request query parameters.
func (s *Handlers) ListUsers(response http.ResponseWriter, request *http.Request) {
	var (
		ctx   = request.Context()
		bhCtx = bhctx.Get(ctx)
	)

	users, err := s.identity.ListUsers(ctx, bhCtx.Filters, bhCtx.Sort)
	if err != nil {
		handleIdentityError(request, response, err)
		return
	}

	responses.WriteBasic(ctx, BuildUserListView(users), http.StatusOK, response)
}

func (s *Handlers) ListPermissions(response http.ResponseWriter, request *http.Request) {
	var (
		ctx   = request.Context()
		bhCtx = bhctx.Get(ctx)
	)

	permissions, err := s.identity.ListPermissions(ctx, bhCtx.Filters, bhCtx.Sort)
	if err != nil {
		handleIdentityError(request, response, err)
		return
	}

	responses.WriteBasic(ctx, BuildPermissionListView(permissions), http.StatusOK, response)
}

func (s *Handlers) ListAuthTokens(response http.ResponseWriter, request *http.Request) {
	var (
		ctx       = request.Context()
		bhCtx     = bhctx.Get(ctx)
		requester = services.AuthTokenRequester{}
	)

	if user, isUser := auth.GetUserFromAuthCtx(bhCtx.AuthCtx); isUser {
		requester = services.AuthTokenRequester{
			UserID:         user.ID,
			IsUser:         true,
			CanManageUsers: s.authorizer.AllowsPermission(bhCtx.AuthCtx, auth.Permissions().AuthManageUsers),
		}
	}

	authTokens, err := s.identity.ListAuthTokens(ctx, requester, bhCtx.Filters, bhCtx.Sort)
	if err != nil {
		handleIdentityError(request, response, err)
		return
	}

	responses.WriteBasic(ctx, BuildAuthTokenListView(authTokens), http.StatusOK, response)
}

// CreateAuthToken creates an auth token for the requester, or for the user_id in
// the body when the requester can manage users. The response is the only place
// the token's key is ever returned.
func (s *Handlers) CreateAuthToken(response http.ResponseWriter, request *http.Request) {
	var (
		ctx          = request.Context()
		bhCtx        = bhctx.Get(ctx)
		user, isUser = auth.GetUserFromAuthCtx(bhCtx.AuthCtx)
		input        CreateAuthTokenInputView
	)

	if !isUser {
		responses.WriteError(ctx, http.StatusInternalServerError, api.ErrorResponseDetailsInternalServerError, response)
		return
	}

	if err := api.ReadJSONRequestPayloadLimited(&input, request); err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, api.ErrorResponsePayloadUnmarshalError, response)
		return
	}

	requester := services.AuthTokenRequester{
		UserID:         user.ID,
		IsUser:         true,
		CanManageUsers: s.authorizer.AllowsPermission(bhCtx.AuthCtx, auth.Permissions().AuthManageUsers),
	}

	createdToken, err := s.identity.CreateAuthToken(ctx, requester, services.CreateAuthTokenRequest{Name: input.TokenName, UserID: input.UserID})
	if err != nil {
		handleIdentityError(request, response, err)
		return
	}

	responses.WriteBasic(ctx, BuildCreatedAuthTokenView(createdToken), http.StatusOK, response)
}

// ListActiveUsersMinimal returns the id, email address and name of every active,
// non-support user matching the filters and ordering parsed from the request
// query parameters.
func (s *Handlers) ListActiveUsersMinimal(response http.ResponseWriter, request *http.Request) {
	var (
		ctx   = request.Context()
		bhCtx = bhctx.Get(ctx)
	)

	users, err := s.identity.ListActiveUsersMinimal(ctx, bhCtx.Filters, bhCtx.Sort)
	if err != nil {
		handleIdentityError(request, response, err)
		return
	}

	responses.WriteBasic(ctx, BuildUserMinimalListView(users), http.StatusOK, response)
}

func handleIdentityError(request *http.Request, response http.ResponseWriter, err error) {
	var ctx = request.Context()

	if errors.Is(err, services.ErrNoRoleFound) || errors.Is(err, services.ErrNoPermissionFound) {
		responses.WriteError(ctx, http.StatusNotFound, api.ErrorResponseDetailsResourceNotFound, response)
	} else if errors.Is(err, services.ErrInvalidAuthTokenUserID) {
		responses.WriteError(ctx, http.StatusBadRequest, err.Error(), response)
	} else if errors.Is(err, services.ErrAuthTokenUserNotFound) {
		// The wrapped database error must not reach the client.
		responses.WriteError(ctx, http.StatusBadRequest, services.ErrAuthTokenUserNotFound.Error(), response)
	} else if errors.Is(err, services.ErrAuthTokenUserIDRequiresAdmin) || errors.Is(err, services.ErrAuthTokenUserIDOperatorNotAllowed) ||
		errors.Is(err, services.ErrAPITokensDisabled) || errors.Is(err, services.ErrAuthTokenTargetRequiresAdmin) {
		responses.WriteError(ctx, http.StatusForbidden, err.Error(), response)
	} else if errors.Is(err, context.DeadlineExceeded) {
		responses.WriteError(ctx, http.StatusInternalServerError, api.ErrorResponseRequestTimeout, response)
	} else {
		responses.WriteInternalServerError(ctx, err, response)
	}
}
