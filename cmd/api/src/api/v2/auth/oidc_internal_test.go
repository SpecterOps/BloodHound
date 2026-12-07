// Copyright 2024 Specter Ops, Inc.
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

package auth

import (
	"testing"

	"github.com/gofrs/uuid"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	dbmocks "github.com/specterops/bloodhound/cmd/api/src/database/mocks"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestJITOIDCUserIdentity(t *testing.T) {
	var (
		ctx      = t.Context()
		role     = model.Role{Name: "Viewer", Serial: model.Serial{ID: 1}}
		provider = model.SSOProvider{
			Serial: model.Serial{ID: 2},
			Config: model.SSOProviderConfig{
				AutoProvision: model.SSOProviderAutoProvisionConfig{
					Enabled:       true,
					DefaultRoleId: role.ID,
					RoleProvision: true,
				},
			},
		}
		claims = oidcClaims{
			Email:    "user@example.com",
			Identity: model.OIDCIdentity{Issuer: "https://idp.example", Subject: "subject"},
		}
		dogTagsService = dogtags.NewDefaultService()
	)

	t.Run("new account stores the verified pair", func(t *testing.T) {
		databaseMock := dbmocks.NewMockDatabase(gomock.NewController(t))
		databaseMock.EXPECT().GetAllRoles(ctx, "", model.SQLFilter{}).Return(model.Roles{role}, nil)
		databaseMock.EXPECT().LookupUser(ctx, claims.Email).Return(model.User{}, database.ErrNotFound)
		databaseMock.EXPECT().CreateUser(ctx, gomock.Cond(func(user model.User) bool {
			return user.OIDCIssuer == null.StringFrom(claims.Identity.Issuer) &&
				user.OIDCSubject == null.StringFrom(claims.Identity.Subject)
		})).Return(model.User{}, nil)

		provisionedRole, err := prepareOIDCUserProvisioning(ctx, provider, claims, databaseMock, dogTagsService)
		require.NoError(t, err)
		require.Nil(t, provisionedRole)
	})

	t.Run("different subject blocks role update", func(t *testing.T) {
		databaseMock := dbmocks.NewMockDatabase(gomock.NewController(t))
		databaseMock.EXPECT().GetAllRoles(ctx, "", model.SQLFilter{}).Return(model.Roles{role}, nil)
		databaseMock.EXPECT().LookupUser(ctx, claims.Email).Return(model.User{
			SSOProviderID: null.Int32From(provider.ID),
			OIDCIssuer:    null.StringFrom(claims.Identity.Issuer),
			OIDCSubject:   null.StringFrom("other-subject"),
		}, nil)

		provisionedRole, err := prepareOIDCUserProvisioning(ctx, provider, claims, databaseMock, dogTagsService)
		require.ErrorIs(t, err, api.ErrOIDCIdentityMismatch)
		require.Nil(t, provisionedRole)
	})

	t.Run("different issuer blocks role update", func(t *testing.T) {
		databaseMock := dbmocks.NewMockDatabase(gomock.NewController(t))
		databaseMock.EXPECT().GetAllRoles(ctx, "", model.SQLFilter{}).Return(model.Roles{role}, nil)
		databaseMock.EXPECT().LookupUser(ctx, claims.Email).Return(model.User{
			SSOProviderID: null.Int32From(provider.ID),
			OIDCIssuer:    null.StringFrom("https://other-idp.example"),
			OIDCSubject:   null.StringFrom(claims.Identity.Subject),
		}, nil)

		provisionedRole, err := prepareOIDCUserProvisioning(ctx, provider, claims, databaseMock, dogTagsService)
		require.ErrorIs(t, err, api.ErrOIDCIdentityMismatch)
		require.Nil(t, provisionedRole)
	})

	t.Run("legacy account defers role update to session creation", func(t *testing.T) {
		databaseMock := dbmocks.NewMockDatabase(gomock.NewController(t))
		databaseMock.EXPECT().GetAllRoles(ctx, "", model.SQLFilter{}).Return(model.Roles{role}, nil)
		legacyUser := model.User{
			SSOProviderID: null.Int32From(provider.ID),
			Unique:        model.Unique{ID: uuid.Must(uuid.NewV4())},
		}
		databaseMock.EXPECT().LookupUser(ctx, claims.Email).Return(legacyUser, nil)
		provisionedRole, err := prepareOIDCUserProvisioning(ctx, provider, claims, databaseMock, dogTagsService)
		require.NoError(t, err)
		require.Equal(t, &api.OIDCProvisionedRole{UserID: legacyUser.ID, Role: role}, provisionedRole)
	})
}
