// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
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

import (
	"errors"
	"net/http"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/identity/internal/services"
)

const errResponseDetailsNumRoles = "a user can only have one role"

type createUserRequestPayload struct {
	FirstName                        string                 `json:"first_name"`
	LastName                         string                 `json:"last_name"`
	EmailAddress                     string                 `json:"email_address"`
	Principal                        string                 `json:"principal"`
	Roles                            []int32                `json:"roles"`
	SAMLProviderID                   string                 `json:"saml_provider_id"`
	SSOProviderID                    null.Int32             `json:"sso_provider_id"`
	IsDisabled                       *bool                  `json:"is_disabled,omitempty"`
	AllEnvironments                  null.Bool              `json:"all_environments"`
	EnvironmentTargetedAccessControl *createUserETACRequest `json:"environment_targeted_access_control,omitempty"`
	CurrentSecret                    string                 `json:"current_secret"`
	Secret                           string                 `json:"secret"`
	NeedsPasswordReset               bool                   `json:"needs_password_reset"`
}

type createUserETACRequest struct {
	Environments []createUserEnvironmentRequest `json:"environments"`
}

type createUserEnvironmentRequest struct {
	EnvironmentID string `json:"environment_id"`
}

func (s *Handlers) CreateUser(response http.ResponseWriter, request *http.Request) {
	var createUserRequest createUserRequestPayload
	if err := api.ReadJSONRequestPayloadLimited(&createUserRequest, request); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request), response)
		return
	}

	if len(createUserRequest.Roles) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, errResponseDetailsNumRoles, request), response)
		return
	}

	var environmentIDs []string
	if createUserRequest.EnvironmentTargetedAccessControl != nil {
		environmentIDs = make([]string, 0, len(createUserRequest.EnvironmentTargetedAccessControl.Environments))
		for _, environment := range createUserRequest.EnvironmentTargetedAccessControl.Environments {
			environmentIDs = append(environmentIDs, environment.EnvironmentID)
		}
	}

	newUser, err := s.identity.CreateUser(request.Context(), services.CreateUserInput{
		FirstName:          createUserRequest.FirstName,
		LastName:           createUserRequest.LastName,
		EmailAddress:       createUserRequest.EmailAddress,
		PrincipalName:      createUserRequest.Principal,
		RoleIDs:            createUserRequest.Roles,
		Secret:             createUserRequest.Secret,
		NeedsPasswordReset: createUserRequest.NeedsPasswordReset,
		SAMLProviderID:     createUserRequest.SAMLProviderID,
		SSOProviderID:      createUserRequest.SSOProviderID,
		AllEnvironments:    createUserRequest.AllEnvironments,
		ETACProvided:       createUserRequest.EnvironmentTargetedAccessControl != nil,
		EnvironmentIDs:     environmentIDs,
	})
	if err != nil {
		if badRequest, ok := errors.AsType[services.CreateUserBadRequestError](err); ok {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, badRequest.Details, request), response)
		} else if errors.Is(err, services.ErrCreateUserSecretDigest) {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, api.ErrorResponseDetailsInternalServerError, request), response)
		} else if errors.Is(err, services.ErrNoIdentityProviderFound) {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusNotFound, api.ErrorResponseDetailsResourceNotFound, request), response)
		} else if errors.Is(err, services.ErrDuplicateUserPrincipal) {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusConflict, api.ErrorResponseUserDuplicatePrincipal, request), response)
		} else if errors.Is(err, services.ErrDuplicateEmail) {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusConflict, api.ErrorResponseUserDuplicateEmail, request), response)
		} else {
			api.HandleDatabaseError(request, response, err)
		}
		return
	}

	userView := BuildUserView(newUser)
	if newUser.EnvironmentTargetedAccessControl == nil {
		// Return JSON null when ETAC is disabled.
		userView.EnvironmentTargetedAccessControl = nil
	}
	api.WriteBasicResponse(request.Context(), userView, http.StatusOK, response)
}
