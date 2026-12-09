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

package auth

import (
	"errors"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/database"
	dbmocks "github.com/specterops/bloodhound/cmd/api/src/database/mocks"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestJITOIDCUserUpsert(t *testing.T) {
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
			Email:   "user@example.com",
			Issuer:  null.StringFrom("https://idp.example"),
			Subject: null.StringFrom("subject"),
		}
		dogTagsService = dogtags.NewDefaultService()
	)

	t.Run("new account stores the verified pair", func(t *testing.T) {
		databaseMock := dbmocks.NewMockDatabase(gomock.NewController(t))
		databaseMock.EXPECT().GetAllRoles(ctx, "", model.SQLFilter{}).Return(model.Roles{role}, nil)
		databaseMock.EXPECT().LookupUser(ctx, claims.Email).Return(model.User{}, database.ErrNotFound)
		databaseMock.EXPECT().CreateUser(ctx, gomock.Cond(func(user model.User) bool {
			return user.OIDCIssuer == claims.Issuer && user.OIDCSubject == claims.Subject
		})).Return(model.User{}, nil)

		provisionedRole, err := jitOIDCUserUpsert(ctx, provider, claims, databaseMock, dogTagsService)
		require.NoError(t, err)
		require.Nil(t, provisionedRole)
	})

	t.Run("existing account returns the role to provision without updating the user", func(t *testing.T) {
		databaseMock := dbmocks.NewMockDatabase(gomock.NewController(t))
		databaseMock.EXPECT().GetAllRoles(ctx, "", model.SQLFilter{}).Return(model.Roles{role}, nil)
		databaseMock.EXPECT().LookupUser(ctx, claims.Email).Return(model.User{}, nil)

		provisionedRole, err := jitOIDCUserUpsert(ctx, provider, claims, databaseMock, dogTagsService)
		require.NoError(t, err)
		require.Equal(t, &role, provisionedRole)
	})

	t.Run("lookup failure returns an error and no role", func(t *testing.T) {
		var (
			databaseMock = dbmocks.NewMockDatabase(gomock.NewController(t))
			lookupError  = errors.New("database unavailable")
		)

		databaseMock.EXPECT().GetAllRoles(ctx, "", model.SQLFilter{}).Return(model.Roles{role}, nil)
		databaseMock.EXPECT().LookupUser(ctx, claims.Email).Return(model.User{}, lookupError)

		provisionedRole, err := jitOIDCUserUpsert(ctx, provider, claims, databaseMock, dogTagsService)
		require.ErrorIs(t, err, lookupError)
		require.Nil(t, provisionedRole)
	})

	t.Run("existing account without role provisioning returns no role", func(t *testing.T) {
		var (
			databaseMock         = dbmocks.NewMockDatabase(gomock.NewController(t))
			providerWithoutRoles = provider
		)

		providerWithoutRoles.Config.AutoProvision.RoleProvision = false
		databaseMock.EXPECT().GetAllRoles(ctx, "", model.SQLFilter{}).Return(model.Roles{role}, nil)
		databaseMock.EXPECT().LookupUser(ctx, claims.Email).Return(model.User{}, nil)

		provisionedRole, err := jitOIDCUserUpsert(ctx, providerWithoutRoles, claims, databaseMock, dogTagsService)
		require.NoError(t, err)
		require.Nil(t, provisionedRole)
	})
}
