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

package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/queries"
	"github.com/specterops/bloodhound/cmd/api/src/serde"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/cmd/api/src/utils/validation"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	"github.com/specterops/bloodhound/packages/go/crypto"
	"github.com/specterops/bloodhound/packages/go/graphschema"
	"github.com/specterops/bloodhound/packages/go/graphschema/ad"
	"github.com/specterops/bloodhound/packages/go/graphschema/azure"
	"github.com/specterops/bloodhound/packages/go/graphschema/common"
	"github.com/specterops/dawgs/query"
)

var ErrCreateUserSecretDigest = errors.New("failed to digest user secret")

type CreateUserBadRequestError struct {
	Details string
}

func (s CreateUserBadRequestError) Error() string {
	return s.Details
}

type CreateUserInput struct {
	FirstName          string
	LastName           string
	EmailAddress       string
	PrincipalName      string
	RoleIDs            []int32
	Secret             string
	NeedsPasswordReset bool
	SAMLProviderID     string
	SSOProviderID      null.Int32
	AllEnvironments    null.Bool
	ETACProvided       bool
	EnvironmentIDs     []string
}

type createUserSecretInput struct {
	Secret string `validate:"password,length=12,lower=1,upper=1,special=1,numeric=1"`
}

type CreateUserDatabase interface {
	GetRolesByID(ctx context.Context, ids []int32) ([]Role, error)
	GetSAMLSSOProviderID(ctx context.Context, id int32) (sql.NullInt32, error)
	CheckSSOProvider(ctx context.Context, id int32) error
	CreateUser(ctx context.Context, user User) (User, error)
	GetPasswordExpiration(ctx context.Context) time.Duration
}

type UserCreator interface {
	CreateUser(ctx context.Context, input CreateUserInput) (User, error)
}

type CreateUserService struct {
	db                    CreateUserDatabase
	secretDigester        crypto.SecretDigester
	dogTags               dogtags.Service
	graphQuery            queries.Graph
	requireEULAAcceptance bool
}

func NewCreateUserService(
	databaseInterface CreateUserDatabase,
	secretDigester crypto.SecretDigester,
	dogTagsService dogtags.Service,
	graphQuery queries.Graph,
	requireEULAAcceptance bool,
) *CreateUserService {
	return &CreateUserService{
		db:                    databaseInterface,
		secretDigester:        secretDigester,
		dogTags:               dogTagsService,
		graphQuery:            graphQuery,
		requireEULAAcceptance: requireEULAAcceptance,
	}
}

func (s *CreateUserService) CreateUser(ctx context.Context, input CreateUserInput) (User, error) {
	var user User

	roles, err := s.db.GetRolesByID(ctx, input.RoleIDs)
	if err != nil {
		return User{}, err
	}

	user.Roles = roles
	user.FirstName = sql.NullString{String: input.FirstName, Valid: true}
	user.LastName = sql.NullString{String: input.LastName, Valid: true}
	user.EmailAddress = sql.NullString{String: input.EmailAddress, Valid: true}
	user.PrincipalName = input.PrincipalName
	user.EULAAccepted = !s.requireEULAAcceptance

	if input.Secret != "" {
		if validationErrors := validation.Validate(createUserSecretInput{Secret: input.Secret}); validationErrors != nil {
			return User{}, CreateUserBadRequestError{Details: validationErrors.Error()}
		}

		secretDigest, err := s.secretDigester.Digest(input.Secret)
		if err != nil {
			slog.ErrorContext(ctx, "Error while attempting to digest secret for user", attr.Error(err))
			return User{}, fmt.Errorf("%w: %v", ErrCreateUserSecretDigest, err)
		}

		passwordExpiration := s.db.GetPasswordExpiration(ctx)
		user.AuthSecret = &AuthSecret{
			Digest:       secretDigest.String(),
			DigestMethod: s.secretDigester.Method(),
			ExpiresAt:    time.Now().Add(passwordExpiration).UTC(),
		}
		if input.NeedsPasswordReset {
			user.AuthSecret.ExpiresAt = time.Time{}
		}
	}

	if input.SAMLProviderID != "" {
		samlProviderID, err := serde.ParseInt32(input.SAMLProviderID)
		if err != nil {
			return User{}, CreateUserBadRequestError{Details: fmt.Sprintf("SAML Provider ID must be a number: %v", err.Error())}
		}

		samlProvider, err := s.db.GetSAMLSSOProviderID(ctx, samlProviderID)
		if err != nil {
			slog.ErrorContext(
				ctx,
				"Error while attempting to fetch SAML provider",
				slog.String("saml_provider_id", input.SAMLProviderID),
				attr.Error(err),
			)
			return User{}, err
		}
		user.SSOProviderID = samlProvider
	} else if input.SSOProviderID.Valid {
		if err := s.db.CheckSSOProvider(ctx, input.SSOProviderID.Int32); err != nil {
			return User{}, err
		}
		user.SSOProviderID = input.SSOProviderID.NullInt32
	}

	user.AllEnvironments = true
	if s.dogTags.GetFlagAsBool(dogtags.ETAC_ENABLED) {
		user.AllEnvironments = false
		if err := s.applyCreateUserETAC(input, roles, &user); err != nil {
			return User{}, err
		}
	}

	createdUser, err := s.db.CreateUser(ctx, user)
	if err != nil {
		return User{}, err
	}

	return createdUser, nil
}

func (s *CreateUserService) applyCreateUserETAC(input CreateUserInput, roles []Role, user *User) error {
	if input.AllEnvironments.Valid || input.ETACProvided {
		if !hasValidRolesForETAC(roles) && (!input.AllEnvironments.Bool || (input.ETACProvided && len(input.EnvironmentIDs) > 0)) {
			return CreateUserBadRequestError{Details: "administrators and power users may not have an ETAC list applied to them"}
		}
		user.AllEnvironments = input.AllEnvironments.Bool
	}

	if !input.AllEnvironments.Valid && !hasValidRolesForETAC(roles) {
		user.AllEnvironments = true
	}

	if !input.ETACProvided || len(input.EnvironmentIDs) == 0 {
		user.EnvironmentTargetedAccessControl = make([]EnvironmentAccessControl, 0)
		return nil
	}

	if input.AllEnvironments.Bool {
		return CreateUserBadRequestError{Details: "cannot specify environments when all_environments is true"}
	}

	nodes, err := s.graphQuery.GetFilteredAndSortedNodes(query.SortItems{},
		query.And(
			query.In(query.NodeProperty(common.ObjectID.String()), input.EnvironmentIDs),
			query.Or(
				query.In(query.NodeProperty(ad.DomainSID.String()), input.EnvironmentIDs),
				query.In(query.NodeProperty(azure.TenantID.String()), input.EnvironmentIDs),
				query.In(query.NodeProperty(graphschema.EnvironmentIDKey), input.EnvironmentIDs),
			),
		),
	)
	if err != nil {
		return CreateUserBadRequestError{Details: fmt.Sprintf("error fetching environments: %v", err)}
	}

	validNodes := make(map[string]bool)
	for _, node := range nodes {
		if objectID, err := node.Properties.Get(common.ObjectID.String()).String(); err == nil {
			validNodes[objectID] = true
		}
	}

	user.EnvironmentTargetedAccessControl = make([]EnvironmentAccessControl, 0, len(input.EnvironmentIDs))
	for _, environmentID := range input.EnvironmentIDs {
		if !validNodes[environmentID] {
			return CreateUserBadRequestError{Details: fmt.Sprintf("environment not found: %s", environmentID)}
		}
		user.EnvironmentTargetedAccessControl = append(user.EnvironmentTargetedAccessControl, EnvironmentAccessControl{
			UserID:        user.ID.String(),
			EnvironmentID: environmentID,
		})
	}

	return nil
}

func hasValidRolesForETAC(roles []Role) bool {
	for _, role := range roles {
		switch role.Name {
		case auth.RoleAdministrator, auth.RolePowerUser, auth.RoleAuditor:
			return false
		}
	}
	return true
}
