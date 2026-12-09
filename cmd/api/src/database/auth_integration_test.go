// Copyright 2023 Specter Ops, Inc.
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

package database_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/gofrs/uuid"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/database/types"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	"github.com/specterops/bloodhound/cmd/api/src/test/integration"
	"github.com/specterops/bloodhound/cmd/api/src/utils/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	userPrincipal  = "first.last@example.com"
	user2Principal = "first2.last2@example.com"
	user3Principal = "first3.last3@example.com"
	user4Principal = "first4.last4@example.com"
	user5Principal = "dev.support@example.com"

	roleToDelete = auth.RoleReadOnly
)

func initAndGetRoles(t *testing.T) (database.Database, model.Roles) {
	dbInst := integration.SetupDB(t)

	if roles, err := dbInst.GetAllRoles(context.Background(), "", model.SQLFilter{}); err != nil {
		t.Fatalf("Error fetching roles: %v", err)
	} else {
		return dbInst, roles
	}

	return nil, nil
}

func createUser(t *testing.T, dbInst database.Database, principalName string) model.User {
	if roles, err := dbInst.GetAllRoles(context.Background(), "", model.SQLFilter{}); err != nil {
		t.Fatalf("Error fetching roles: %v", err)
	} else if administratorRole, found := roles.FindByName(auth.RoleAdministrator); !found {
		t.Fatalf("Administrator role not found")
	} else if newUser, err := dbInst.CreateUser(context.Background(), model.User{
		Roles:         model.Roles{administratorRole},
		FirstName:     null.StringFrom("First"),
		LastName:      null.StringFrom("Last"),
		EmailAddress:  null.StringFrom(principalName),
		PrincipalName: principalName,
	}); err != nil {
		t.Fatalf("Error creating user: %v", err)
	} else {
		return newUser
	}

	return model.User{}
}

func initAndCreateUser(t *testing.T) (database.Database, model.User) {
	var (
		dbInst, roles        = initAndGetRoles(t)
		administratorRole, _ = roles.FindByName(auth.RoleAdministrator)
		user                 = model.User{
			Roles:         model.Roles{administratorRole},
			FirstName:     null.StringFrom("First"),
			LastName:      null.StringFrom("Last"),
			EmailAddress:  null.StringFrom(userPrincipal),
			PrincipalName: userPrincipal,
		}
	)

	if newUser, err := dbInst.CreateUser(context.Background(), user); err != nil {
		t.Fatalf("Error creating user: %v", err)
	} else {
		return dbInst, newUser
	}

	return nil, model.User{}
}

func createAuthContext(user model.User) context.Context {
	authenticatedBHCtx := &bhctx.Context{
		AuthCtx: auth.Context{
			Owner: user,
		},
	}
	return bhctx.Set(context.Background(), authenticatedBHCtx)
}

func TestDatabase_Installation(t *testing.T) {
	var (
		dbInst  = integration.SetupDB(t)
		testCtx = context.Background()
	)
	if installation, err := dbInst.CreateInstallation(testCtx); err != nil {
		t.Fatalf("Error creating installation: %v", err)
	} else if fetchedInstallation, err := dbInst.GetInstallation(testCtx); err != nil {
		t.Fatalf("Failed to fetch installation: %v", err)
	} else if installation.ID.String() != fetchedInstallation.ID.String() {
		t.Fatalf("Installation fetched does not match the initially created installation")
	}
}

func TestDatabase_InitializeRoles(t *testing.T) {
	var (
		_, roles  = initAndGetRoles(t)
		templates = auth.Roles()
	)

	for _, roleTemplate := range templates {
		found := false

		for _, role := range roles {
			if role.Name == roleTemplate.Name {
				found = true
				break
			}
		}

		if !found {
			t.Fatalf("Missing role %s", roleTemplate.Name)
		}
	}
}

func TestDatabase_CreateGetDeleteUser(t *testing.T) {
	var (
		ctx                 = context.Background()
		dbInst, roles       = initAndGetRoles(t)
		roleToDeleteRole, _ = roles.FindByName(roleToDelete)

		users = model.Users{

			{
				Roles:         model.Roles{roleToDeleteRole},
				FirstName:     null.StringFrom("First"),
				LastName:      null.StringFrom("Last"),
				EmailAddress:  null.StringFrom(userPrincipal),
				PrincipalName: userPrincipal,
			},
			{
				Roles:         model.Roles{roleToDeleteRole},
				FirstName:     null.StringFrom("First2"),
				LastName:      null.StringFrom("Last2"),
				EmailAddress:  null.StringFrom(user2Principal),
				PrincipalName: user2Principal,
			},
			// Support account
			{
				Roles:          model.Roles{roleToDeleteRole},
				FirstName:      null.StringFrom("Dev"),
				LastName:       null.StringFrom("Support"),
				EmailAddress:   null.StringFrom(user5Principal),
				PrincipalName:  user5Principal,
				SupportAccount: true,
			},
		}

		createdUsers []model.User
	)

	for _, user := range users {
		if _, err := dbInst.CreateUser(ctx, user); err != nil {
			t.Fatalf("Error creating user: %v", err)
		} else if newUser, err := dbInst.LookupUser(ctx, user.PrincipalName); err != nil {
			t.Fatalf("Failed looking up user by principal %s: %v", user.PrincipalName, err)
		} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionCreateUser, "principal_name", newUser.PrincipalName); err != nil {
			t.Fatalf("Failed to validate CreateUser audit logs:\n%v", err)
		} else {
			for _, role := range user.Roles {
				found := false

				for _, userRole := range newUser.Roles {
					if userRole.Name == role.Name {
						found = true
						break
					}
				}

				if !found {
					t.Fatalf("Missing role %s", role.Name)
				}
			}
			createdUsers = append(createdUsers, newUser)

			newUser.Roles = newUser.Roles.RemoveByName(roleToDelete)

			if err := dbInst.UpdateUser(ctx, newUser); err != nil {
				t.Fatalf("Failed to update user: %v", err)
			} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionUpdateUser, "principal_name", newUser.PrincipalName); err != nil {
				t.Fatalf("Failed to validate UpdateUser audit logs:\n%v", err)
			} else if updatedUser, err := dbInst.LookupUser(ctx, user.PrincipalName); err != nil {
				t.Fatalf("Failed looking up user by principal %s: %v", user.PrincipalName, err)
			} else if _, found := updatedUser.Roles.FindByName(roleToDelete); found {
				t.Fatalf("Found role %s on user %s but expected it to be removed", roleToDelete, user.PrincipalName)
			}
		}
	}

	ingestJobUserId1 := uuid.NullUUID{UUID: createdUsers[1].ID, Valid: true}
	seedIngestJobs := []model.IngestJob{{UserID: ingestJobUserId1}, {UserID: ingestJobUserId1}, {UserID: ingestJobUserId1}}
	for _, job := range seedIngestJobs {
		if _, err := dbInst.CreateIngestJob(ctx, job); err != nil {
			t.Fatalf("Failed to create ingest job: %v", err)
		}
	}

	// Get all users, ensuring the support account is not returned
	all_users, err := dbInst.GetAllUsers(ctx, "first_name", model.SQLFilter{SQLString: "support_account = false"})
	if err != nil {
		t.Fatalf("Error getting users: %v", err)
	}

	for _, user := range all_users {
		assert.False(t, user.SupportAccount, "Expected user %s to not be a support account", user.PrincipalName)
	}

	if err := dbInst.DeleteUser(ctx, createdUsers[1]); err != nil {
		t.Fatalf("Failed to delete user: %v", err)
	} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionDeleteUser, "principal_name", users[1].PrincipalName); err != nil {
		t.Fatalf("Failed to validate Deleteuser audit logs:\n%v", err)
	} else if jobs, _, err := dbInst.GetAllIngestJobs(ctx, 0, 3, "start_time", model.SQLFilter{}); err != nil {
		t.Fatalf("Failed to get users ingest jobs: %v", err)
	} else {
		for _, job := range jobs {
			if isValidUuid := job.UserID.Valid; isValidUuid {
				t.Fatalf("Failed to clear ingest job association")
			} else if jobEmail := job.UserEmailAddress; jobEmail.Valid == false {
				t.Fatalf("Failed to add user email to ingest job")
			}
		}
	}

	if usersResponse, err := dbInst.GetAllUsers(ctx, "first_name", model.SQLFilter{SQLString: "support_account = false"}); err != nil {
		t.Fatalf("Error getting users: %v", err)
	} else if usersResponse[0].FirstName.String != "First" {
		t.Fatalf("ListUsers returned incorrectly sorted data")
	} else if len(usersResponse) > 1 {
		t.Fatalf("User '%s' exists but should have been deleted. Response: %v", createdUsers[1].PrincipalName, usersResponse)
	}
}

func TestDatabase_UpdateUserAuth(t *testing.T) {
	var (
		ctx          = context.Background()
		dbInst, user = initAndCreateUser(t)
		secret       = model.AuthSecret{
			UserID:       user.ID,
			Digest:       "digest",
			DigestMethod: "fake",
			ExpiresAt:    time.Now().Add(1 * time.Hour),
		}
		samlProvider = model.SAMLProvider{
			Name:            "provider",
			DisplayName:     "provider name",
			IssuerURI:       "https://idp.example.com/idp.xml",
			SingleSignOnURI: "https://idp.example.com/sso",
		}
	)

	if newSecret, err := dbInst.CreateAuthSecret(ctx, secret); err != nil {
		t.Fatalf("Failed to create auth secret: %v", err)
	} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionCreateAuthSecret, "secret_user_id", newSecret.UserID.String()); err != nil {
		t.Fatalf("Failed to validate CreateAuthSecret audit logs:\n%v", err)
	} else {
		if newSAMLProvider, err := dbInst.CreateSAMLIdentityProvider(ctx, samlProvider, model.SSOProviderConfig{}); err != nil {
			t.Fatalf("Failed to create SAML provider: %v", err)
		} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionCreateSAMLIdentityProvider, "saml_name", newSAMLProvider.Name); err != nil {
			t.Fatalf("Failed to validate CreateSAMLIdentityProvider audit logs:\n%v", err)
		} else {
			user, err = dbInst.GetUser(ctx, user.ID)
			if err != nil {
				t.Fatalf("Failed looking up user by principal %s: %v", user.PrincipalName, err)
			}

			user.FirstName = null.StringFrom("friendly man")

			if err := dbInst.UpdateUser(ctx, user); err != nil {
				t.Fatalf("Failed to update user: %v", err)
			} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionUpdateUser, "principal_name", user.PrincipalName); err != nil {
				t.Fatalf("Failed to validate UpdateUser audit logs:\n%v", err)
			} else if updatedUser, err := dbInst.GetUser(ctx, user.ID); err != nil {
				t.Fatalf("Failed looking up user by principal %s: %v", user.PrincipalName, err)
			} else if updatedUser.AuthSecret == nil {
				t.Fatalf("Failed to find authsecret for user %s", user.PrincipalName)
			} else if _, err := dbInst.GetAuthSecret(ctx, updatedUser.AuthSecret.ID); err != nil {
				t.Fatalf("Failed to get authsecret by id %d", updatedUser.AuthSecret.ID)
			}

			user.AuthSecret = nil
			user.SSOProviderID = newSAMLProvider.SSOProviderID

			if err := dbInst.UpdateUser(ctx, user); err != nil {
				t.Fatalf("Failed to update user: %v", err)
			} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionUpdateUser, "principal_name", user.PrincipalName); err != nil {
				t.Fatalf("Failed to validate UpdateUser audit logs:\n%v", err)
			} else if updatedUser, err := dbInst.GetUser(ctx, user.ID); err != nil {
				t.Fatalf("Failed looking up user by principal %s: %v", user.PrincipalName, err)
			} else if updatedUser.AuthSecret != nil {
				t.Fatalf("Found authsecret for user %s but expected it to be removed", user.PrincipalName)
			} else if _, err := dbInst.GetAuthSecret(ctx, newSecret.ID); err == nil {
				t.Fatalf("Found authsecret for id %d but expected it to be removed", newSecret.ID)
			}
		}
	}
}

func TestDatabase_UpdateAuthTokenExpiration(t *testing.T) {
	var (
		ctx          = context.Background()
		dbInst, user = initAndCreateUser(t)
		clientId     = uuid.Must(uuid.NewV4())
		authCtx      = createAuthContext(user)
	)

	// Create the Auth Token Expiration Parameter
	expirationValues, err := types.NewJSONBObject(map[string]any{"enabled": true, "expiration_period": 30})
	require.NoError(t, err)

	t.Run("test auth tokens with null and later dates for expires_at", func(t *testing.T) {
		tokens := []model.AuthToken{
			model.AuthToken{
				UserID:     database.NullUUID(user.ID),
				Key:        "TokenExpiresNull",
				HmacMethod: "method1",
				Name:       null.StringFrom("test1"),
				Unique: model.Unique{
					ID: uuid.Must(uuid.NewV4()),
				},
				CreatedBy: database.NullUUID(user.ID),
			},
			model.AuthToken{
				UserID:     database.NullUUID(user.ID),
				Key:        "TokenExpiresLater",
				HmacMethod: "method2",
				Name:       null.StringFrom("test2"),
				ExpiresAt:  sql.NullTime{Time: time.Now().AddDate(1, 0, 0), Valid: true},
				Unique: model.Unique{
					ID: uuid.Must(uuid.NewV4()),
				},
				CreatedBy: database.NullUUID(user.ID),
			},
			model.AuthToken{
				ClientID:   database.NullUUID(clientId),
				Key:        "ClientTokenTest",
				HmacMethod: "method3",
				Name:       null.StringFrom("test3"),
				Unique: model.Unique{
					ID: uuid.Must(uuid.NewV4()),
				},
				CreatedBy: database.NullUUID(user.ID),
			},
		}

		// Iterate and Create Auth Tokens for Testing
		for _, token := range tokens {
			_, err := dbInst.CreateAuthToken(authCtx, token)
			require.NoError(t, err)
		}

		require.Nil(t, dbInst.SetConfigurationParameter(ctx, appcfg.Parameter{
			Key:   appcfg.APITokenExpiration,
			Value: expirationValues,
		}))

		err = dbInst.UpdateAuthTokenExpiration(ctx)
		require.NoError(t, err)

		updatedTokens, err := dbInst.GetAllAuthTokens(ctx, "", model.SQLFilter{})
		require.NoError(t, err)

		expectedExpiration := sql.NullTime{Time: time.Now().AddDate(0, 0, 30), Valid: true}

		for _, updatedToken := range updatedTokens {
			// Check the Expiration has a max delta of 1 second due to slight lag with processing
			require.WithinDuration(t, expectedExpiration.Time, updatedToken.ExpiresAt.Time, 5*time.Minute)
		}
	})

	t.Run("test tokens with expires_at dates sooner than the set expiration period", func(t *testing.T) {
		// Delete all previous testing tokens before new ones are used
		dErr := dbInst.DeleteAllAuthTokens(ctx)
		require.NoError(t, dErr, "Failed to delete auth tokens")

		tokens := []model.AuthToken{
			model.AuthToken{
				UserID:     database.NullUUID(user.ID),
				Key:        "TokenExpiresSooner",
				HmacMethod: "method1",
				Name:       null.StringFrom("test1"),
				ExpiresAt:  sql.NullTime{Time: time.Now().AddDate(0, 0, 5), Valid: true},
				Unique: model.Unique{
					ID: uuid.Must(uuid.NewV4()),
				},
				CreatedBy: database.NullUUID(user.ID),
			},
			model.AuthToken{
				ClientID:   database.NullUUID(clientId),
				Key:        "ClientTokenExpiresSooner",
				HmacMethod: "method2",
				Name:       null.StringFrom("test2"),
				ExpiresAt:  sql.NullTime{Time: time.Now().AddDate(0, 0, 29), Valid: true},
				Unique: model.Unique{
					ID: uuid.Must(uuid.NewV4()),
				},
				CreatedBy: database.NullUUID(user.ID),
			},
		}

		// Set the Configuration Parameter BEFORE Creating Auth Tokens (for this test specifically)
		// This Allows us to Set the Expiration Date to not be Reset to Null after Creation and the Parameter is Set in the DB for the Unit Test DB Instance
		require.Nil(t, dbInst.SetConfigurationParameter(ctx, appcfg.Parameter{
			Key:   appcfg.APITokenExpiration,
			Value: expirationValues,
		}))

		// Iterate and Create Auth Tokens for Testing
		for _, token := range tokens {
			_, err := dbInst.CreateAuthToken(authCtx, token)
			require.NoError(t, err)
		}

		// Set the Configuration Parameter AFTER Creating Auth Tokens
		// This Allows us to Set the Expiration Date outside of the Required Expiration Period for Testing
		require.Nil(t, dbInst.SetConfigurationParameter(ctx, appcfg.Parameter{
			Key:   appcfg.APITokenExpiration,
			Value: expirationValues,
		}))

		err = dbInst.UpdateAuthTokenExpiration(ctx)
		require.NoError(t, err)

		updatedTokens, err := dbInst.GetAllAuthTokens(ctx, "", model.SQLFilter{})
		require.NoError(t, err)

		for pos, updatedToken := range updatedTokens {
			// Check the Expiration has a max delta of 1 second due to slight lag with processing
			require.WithinDuration(t, tokens[pos].ExpiresAt.Time, updatedToken.ExpiresAt.Time, 5*time.Minute)
		}
	})
}

func TestDatabase_DeleteExpiredAuthTokens(t *testing.T) {
	var (
		ctx          = context.Background()
		dbInst, user = initAndCreateUser(t)
		authCtx      = createAuthContext(user)
		clientId     = uuid.Must(uuid.NewV4())
		tokens       = []model.AuthToken{
			model.AuthToken{
				UserID:     database.NullUUID(user.ID),
				Key:        "TokenExpiresNull",
				HmacMethod: "method1",
				Name:       null.StringFrom("test1"),
				Unique: model.Unique{
					ID: uuid.Must(uuid.NewV4()),
				},
				CreatedBy: database.NullUUID(user.ID),
			},
			model.AuthToken{
				UserID:     database.NullUUID(user.ID),
				Key:        "TokenExpired",
				HmacMethod: "method2",
				Name:       null.StringFrom("test2"),
				ExpiresAt:  sql.NullTime{Time: time.Now().AddDate(0, 0, -1), Valid: true},
				Unique: model.Unique{
					ID: uuid.Must(uuid.NewV4()),
				},
				CreatedBy: database.NullUUID(user.ID),
			},
			model.AuthToken{
				UserID:     database.NullUUID(user.ID),
				Key:        "TokenExpiresLater",
				HmacMethod: "method3",
				Name:       null.StringFrom("test3"),
				ExpiresAt:  sql.NullTime{Time: time.Now().AddDate(1, 0, 0), Valid: true},
				Unique: model.Unique{
					ID: uuid.Must(uuid.NewV4()),
				},
				CreatedBy: database.NullUUID(user.ID),
			},
			model.AuthToken{
				ClientID:   database.NullUUID(clientId),
				Key:        "ClientTokenTest",
				HmacMethod: "method4",
				Name:       null.StringFrom("test4"),
				Unique: model.Unique{
					ID: uuid.Must(uuid.NewV4()),
				},
				CreatedBy: database.NullUUID(user.ID),
			},
		}
	)

	// Iterate and Create Auth Tokens for Testing
	for _, token := range tokens {
		_, creationErr := dbInst.CreateAuthToken(authCtx, token)
		require.NoError(t, creationErr)
	}

	// Delete the Expired Auth Tokens
	err := dbInst.DeleteExpiredAuthTokens(ctx)
	require.NoError(t, err)

	// Get All Auth Tokens after Deletion
	updatedTokens, err := dbInst.GetAllAuthTokens(ctx, "", model.SQLFilter{})
	require.NoError(t, err)

	// Verify the Expired Auth Token was Deleted
	require.Len(t, updatedTokens, 3, "Only the expired token should have been deleted; leaving 3 remaining")
}

func TestDatabase_CreateGetDeleteAuthToken(t *testing.T) {
	var (
		ctx          = context.Background()
		dbInst, user = initAndCreateUser(t)
		authCtx      = createAuthContext(user)
		expectedName = "test"
		token        = model.AuthToken{
			UserID:     database.NullUUID(user.ID),
			Key:        "key",
			HmacMethod: "fake",
			Name:       null.StringFrom(expectedName),
			CreatedBy:  database.NullUUID(user.ID),
		}
	)

	if newToken, err := dbInst.CreateAuthToken(authCtx, token); err != nil {
		t.Fatalf("Failed to create auth token: %v", err)
	} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionCreateAuthToken, "id", newToken.ID.String()); err != nil {
		t.Fatalf("Failed to validate CreateAuthToken audit logs:\n%v", err)
	} else if updatedUser, err := dbInst.GetUser(ctx, user.ID); err != nil {
		t.Fatalf("Failed to fetch updated user: %v", err)
	} else if len(updatedUser.AuthTokens) != 1 {
		t.Fatalf("Expected 1 auth token for user %s but saw only %d", userPrincipal, len(updatedUser.AuthTokens))
	} else if !newToken.Name.Valid {
		t.Fatalf("Expected auth token to have valid name")
	} else if newToken.Name.String != expectedName {
		t.Fatalf("Expected auth token to have name %s but saw %v", expectedName, newToken.Name.String)
	} else if err = dbInst.DeleteAuthToken(ctx, newToken); err != nil {
		t.Fatalf("Failed to delete auth token: %v", err)
	}

	if updatedUser, err := dbInst.GetUser(ctx, user.ID); err != nil {
		t.Fatalf("Failed to fetch updated user: %v", err)
	} else if len(updatedUser.AuthTokens) != 0 {
		t.Fatalf("Expected 0 auth tokens for user %s but saw %d", userPrincipal, len(updatedUser.AuthTokens))
	}
}

func TestDatabase_DeleteAllAuthTokens(t *testing.T) {
	var (
		ctx          = context.Background()
		testDB, user = initAndCreateUser(t)
		authCtx      = createAuthContext(user)
		testClientID = uuid.Must(uuid.NewV4())
		token1       = model.AuthToken{
			UserID:     database.NullUUID(user.ID),
			Key:        "000009",
			HmacMethod: "some_method",
			Name:       null.StringFrom("test1"),
			Unique: model.Unique{
				ID: uuid.Must(uuid.NewV4()),
			},
			CreatedBy: database.NullUUID(user.ID),
		}
		token2 = model.AuthToken{
			UserID:     database.NullUUID(user.ID),
			Key:        "1233356",
			HmacMethod: "hmac123",
			Name:       null.StringFrom("test2"),
			Unique: model.Unique{
				ID: uuid.Must(uuid.NewV4()),
			},
			CreatedBy: database.NullUUID(user.ID),
		}
		clientToken1 = model.AuthToken{
			ClientID:   database.NullUUID(testClientID),
			Key:        "123456",
			HmacMethod: "hmachmac",
			Name:       null.StringFrom("test3"),
			Unique: model.Unique{
				ID: uuid.Must(uuid.NewV4()),
			},
			CreatedBy: database.NullUUID(user.ID),
		}
		numTestTokens = 3
	)

	// Setup: create and fetch multiple tokens
	testTokens := []model.AuthToken{token1, token2, clientToken1}
	for _, token := range testTokens {
		_, err := testDB.CreateAuthToken(authCtx, token)
		require.NoError(t, err, "Failed to create auth token")
	}

	tokens, gErr := testDB.GetAllAuthTokens(ctx, "", model.SQLFilter{})
	require.NoError(t, gErr, "Failed to get tokens")
	require.Lenf(t, tokens, numTestTokens, "Expected %d tokens", numTestTokens)

	// Delete all tokens
	dErr := testDB.DeleteAllAuthTokens(ctx)
	require.NoError(t, dErr, "Failed to delete auth tokens")

	// Verify deletion
	allTokens, getErr := testDB.GetAllAuthTokens(ctx, "", model.SQLFilter{})
	require.NoError(t, getErr, "Failed to get tokens")
	require.Len(t, allTokens, 0, "Expected to get no tokens")
}

func TestDatabase_CreateGetDeleteAuthSecret(t *testing.T) {
	const updatedDigest = "updated"

	var (
		ctx          = context.Background()
		dbInst, user = initAndCreateUser(t)
		secret       = model.AuthSecret{
			UserID:       user.ID,
			Digest:       "digest",
			DigestMethod: "fake",
			ExpiresAt:    time.Now().Add(1 * time.Hour),
		}
	)

	if newSecret, err := dbInst.CreateAuthSecret(ctx, secret); err != nil {
		t.Fatalf("Failed to create auth secret: %v", err)
	} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionCreateAuthSecret, "secret_user_id", newSecret.UserID.String()); err != nil {
		t.Fatalf("Failed to validate CreateAuthSecret audit logs:\n%v", err)
	} else if updatedUser, err := dbInst.GetUser(ctx, user.ID); err != nil {
		t.Fatalf("Failed to fetch updated user: %v", err)
	} else if updatedUser.AuthSecret.ID != newSecret.ID {
		t.Fatalf("Expected auth secret for user %s to be %d but saw %d", userPrincipal, newSecret.ID, updatedUser.AuthSecret.ID)
	} else {
		newSecret.Digest = updatedDigest

		if err := dbInst.UpdateAuthSecret(ctx, newSecret); err != nil {
			t.Fatalf("Failed to update auth secret %d: %v", newSecret.ID, err)
		} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionUpdateAuthSecret, "secret_user_id", newSecret.UserID.String()); err != nil {
			t.Fatalf("Failed to validate UpdateAuthSecret audit logs:\n%v", err)
		} else if updatedSecret, err := dbInst.GetAuthSecret(ctx, newSecret.ID); err != nil {
			t.Fatalf("Failed to fetch updated auth secret: %v", err)
		} else if updatedSecret.Digest != updatedDigest {
			t.Fatalf("Expected updated auth secret digest to be %s but saw %s", updatedDigest, updatedSecret.Digest)
		}

		if err := dbInst.DeleteAuthSecret(ctx, newSecret); err != nil {
			t.Fatalf("Failed to delete auth token: %v", err)
		} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionDeleteAuthSecret, "secret_user_id", newSecret.UserID.String()); err != nil {
			t.Fatalf("Failed to validate DeleteAuthSecret audit logs:\n%v", err)
		}
	}

	if updatedUser, err := dbInst.GetUser(ctx, user.ID); err != nil {
		t.Fatalf("Failed to fetch updated user: %v", err)
	} else if updatedUser.AuthSecret != nil {
		t.Fatalf("Expected user %s to have no auth secret set", userPrincipal)
	}
}

func TestDatabase_CreateUpdateDeleteSSOProvider(t *testing.T) {
	t.Run("successfully CreateUpdateDeleteSAMLProvider", func(t *testing.T) {
		var (
			ctx             = context.Background()
			dbInst, user    = initAndCreateUser(t)
			samlProvider    model.SAMLProvider
			newSAMLProvider model.SAMLProvider
			updatedUser     model.User
			config          = model.SSOProviderConfig{}
			err             error
		)
		// Initialize the SAMLProvider without setting SSOProviderID
		samlProvider = model.SAMLProvider{
			Name:            "provider",
			DisplayName:     "provider name",
			IssuerURI:       "https://idp.example.com/idp.xml",
			SingleSignOnURI: "https://idp.example.com/sso",
		}

		if newSAMLProvider, err = dbInst.CreateSAMLIdentityProvider(ctx, samlProvider, config); err != nil {
			t.Fatalf("Failed to create SAML provider: %v", err)
		} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionCreateSAMLIdentityProvider, "saml_name", newSAMLProvider.Name); err != nil {
			t.Fatalf("Failed to validate CreateSAMLIdentityProvider audit logs:\n%v", err)
		} else {
			user.SSOProviderID = newSAMLProvider.SSOProviderID
			if err = dbInst.UpdateUser(ctx, user); err != nil {
				t.Fatalf("Failed to update user: %v", err)
			} else if updatedUser, err = dbInst.GetUser(ctx, user.ID); err != nil {
				t.Fatalf("Failed to fetch updated user: %v", err)
			} else if updatedUser.SSOProvider == nil {
				t.Fatalf("Updated user does not have a SAMLProvider set when it should")
			} else if updatedUser.SSOProvider.ID != newSAMLProvider.SSOProviderID.Int32 {
				t.Fatalf("Updated user has SSOProvider ID %d when %v was expected", updatedUser.SSOProvider.ID, newSAMLProvider.SSOProviderID)
			} else if updatedUser.SSOProvider.SAMLProvider.IssuerURI != newSAMLProvider.IssuerURI {
				t.Fatalf("Updated user has SAMLProvider URL %s when %s was expected", updatedUser.SSOProvider.SAMLProvider.IssuerURI, newSAMLProvider.IssuerURI)
			} else {
				updatedSSOProvider := model.SSOProvider{
					Name: "updated provider",
					Type: model.SessionAuthProviderSAML,
					SAMLProvider: &model.SAMLProvider{
						Serial: model.Serial{
							ID: newSAMLProvider.ID,
						},
						Name:            "updated provider",
						DisplayName:     newSAMLProvider.DisplayName,
						IssuerURI:       newSAMLProvider.IssuerURI,
						SingleSignOnURI: newSAMLProvider.SingleSignOnURI,
						SSOProviderID:   newSAMLProvider.SSOProviderID,
					},
					Config: config,
				}

				if _, err = dbInst.UpdateSAMLIdentityProvider(ctx, updatedSSOProvider); err != nil {
					t.Fatalf("Failed to update SAML provider: %v", err)
				} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionUpdateSAMLIdentityProvider, "saml_name", "updated provider"); err != nil {
					t.Fatalf("Failed to validate UpdateSAMLIdentityProvider audit logs:\n%v", err)
				} else {
					user.SSOProviderID = null.Int32{}
					if err = dbInst.UpdateUser(ctx, user); err != nil {
						t.Fatalf("Failed to update user: %v", err)
					} else if err = dbInst.DeleteSSOProvider(ctx, int(newSAMLProvider.SSOProviderID.Int32)); err != nil {
						t.Fatalf("Failed to delete SAML provider: %v", err)
					} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionDeleteSSOIdentityProvider, "name", "provider"); err != nil {
						t.Fatalf("Failed to validate DeleteSAMLIdentityProvider audit logs:\n%v", err)
					}
				}
			}
		}
	})

	t.Run("successfully CreateUpdateDeleteOIDCProvider", func(t *testing.T) {
		var (
			testCtx      = context.Background()
			dbInst, user = initAndCreateUser(t)
			oidcProvider = model.OIDCProvider{
				ClientID: "bloodhound",
				Issuer:   "https://localhost/auth",
			}
			updatedUser model.User
			emptyConfig = model.SSOProviderConfig{}
			config      = model.SSOProviderConfig{
				AutoProvision: model.SSOProviderAutoProvisionConfig{
					Enabled:       true,
					DefaultRoleId: 3,
					RoleProvision: true,
				},
			}
		)

		if newOIDCProvider, err := dbInst.CreateOIDCProvider(testCtx, "test_oidc", oidcProvider.Issuer, oidcProvider.ClientID, emptyConfig); err != nil {
			t.Fatalf("Failed to create OIDC provider: %v", err)
		} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionCreateOIDCIdentityProvider, "client_id", "bloodhound"); err != nil {
			t.Fatalf("Failed to validate CreateOIDCIdentityProvider audit logs:\n%v", err)
		} else {
			user.SSOProviderID = null.Int32From(int32(newOIDCProvider.SSOProviderID))
			if err = dbInst.UpdateUser(testCtx, user); err != nil {
				t.Fatalf("Failed to update user: %v", err)
			} else if updatedUser, err = dbInst.GetUser(testCtx, user.ID); err != nil {
				t.Fatalf("Failed to fetch updated user: %v", err)
			} else if updatedUser.SSOProvider == nil {
				t.Fatalf("Updated user does not have a OIDCProvider set when it should")
			} else if updatedUser.SSOProvider.ID != int32(newOIDCProvider.SSOProviderID) {
				t.Fatalf("Updated user has SSOProvider ID %d when %v was expected", updatedUser.SSOProvider.ID, newOIDCProvider.ID)
			} else if updatedUser.SSOProvider.OIDCProvider.Issuer != newOIDCProvider.Issuer {
				t.Fatalf("Updated user has OIDCProvider Issuer %s when %s was expected", updatedUser.SSOProvider.OIDCProvider.Issuer, newOIDCProvider.Issuer)
			} else if updatedUser.SSOProvider.Config != emptyConfig {
				t.Fatalf("Updated user has Config %v when %v was expected", updatedUser.SSOProvider.Config, emptyConfig)
			} else {
				updatedSSOProvider := model.SSOProvider{
					Name: "updated provider",
					Type: model.SessionAuthProviderOIDC,
					OIDCProvider: &model.OIDCProvider{
						Serial: model.Serial{
							ID: newOIDCProvider.ID,
						},
						Issuer:        newOIDCProvider.Issuer,
						ClientID:      newOIDCProvider.ClientID,
						SSOProviderID: newOIDCProvider.SSOProviderID,
					},
					Config: config,
				}

				if _, err = dbInst.UpdateOIDCProvider(testCtx, updatedSSOProvider); err != nil {
					t.Fatalf("Failed to update OIDC provider: %v", err)
				} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionUpdateOIDCIdentityProvider, "client_id", "bloodhound"); err != nil {
					t.Fatalf("Failed to validate UpdateOIDCIdentityProvider audit logs:\n%v", err)
				} else {
					user.SSOProviderID = null.Int32{}
					if err = dbInst.UpdateUser(testCtx, user); err != nil {
						t.Fatalf("Failed to update user: %v", err)
					} else if err = dbInst.DeleteSSOProvider(testCtx, int(newOIDCProvider.SSOProviderID)); err != nil {
						t.Fatalf("Failed to delete OIDC provider: %v", err)
					} else if err = test.VerifyAuditLogs(dbInst, model.AuditLogActionDeleteSSOIdentityProvider, "name", "test_oidc"); err != nil {
						t.Fatalf("Failed to validate DeleteSSOIdentityProvider audit logs:\n%v", err)
					}
				}
			}
		}
	})
}

func TestDatabase_CreateUserSession(t *testing.T) {
	var (
		testCtx      = context.Background()
		dbInst, user = initAndCreateUser(t)
		userSession  = model.UserSession{
			User:      user,
			UserID:    user.ID,
			ExpiresAt: time.Now().UTC().Add(time.Hour),
		}
	)

	if newUserSession, err := dbInst.CreateUserSession(testCtx, userSession); err != nil {
		t.Fatalf("Failed to create new user session: %v", err)
	} else if newUserSession.Expired() {
		t.Fatalf("Expected user session to remain valid. Session expires at: %s", newUserSession.ExpiresAt)
	} else {
		assert.Equal(t, user, newUserSession.User)
	}

	// Test expiry
	userSession.ExpiresAt = time.Now().UTC().Add(-time.Hour)

	if newUserSession, err := dbInst.CreateUserSession(testCtx, userSession); err != nil {
		t.Fatalf("Failed to create new user session: %v", err)
	} else if !newUserSession.Expired() {
		t.Fatalf("Expected user session to be expired. Session expires at: %s", newUserSession.ExpiresAt)
	} else {
		assert.Equal(t, user, newUserSession.User)
	}
	user, err := dbInst.GetUser(testCtx, user.ID)
	assert.NoError(t, err)
	assert.False(t, user.LastLogin.IsZero(), "User last login date was not set")
}

func TestDatabase_SetUserSessionFlag(t *testing.T) {
	var (
		testCtx      = context.Background()
		dbInst, user = initAndCreateUser(t)
		userSession  = model.UserSession{
			User:      user,
			UserID:    user.ID,
			ExpiresAt: time.Now().UTC().Add(time.Hour),
		}
	)

	newUserSession, err := dbInst.CreateUserSession(testCtx, userSession)
	assert.Nil(t, err)

	err = dbInst.SetUserSessionFlag(testCtx, &newUserSession, model.SessionFlagFedEULAAccepted, true)
	assert.Nil(t, err)

	dbSess, err := dbInst.GetUserSession(testCtx, newUserSession.ID)
	assert.Nil(t, err)
	assert.True(t, dbSess.Flags[string(model.SessionFlagFedEULAAccepted)])
}

func TestDatabase_GetUserSSOSession(t *testing.T) {
	t.Run("Successful GetUserSSOSession (SAML)", func(t *testing.T) {
		var (
			testCtx      = context.Background()
			dbInst, user = initAndCreateUser(t)
			samlProvider = model.SAMLProvider{
				Name:            "provider",
				DisplayName:     "provider name",
				IssuerURI:       "https://idp.example.com/idp.xml",
				SingleSignOnURI: "https://idp.example.com/sso",
			}
		)

		// Initialize the SAMLProvider without setting SSOProviderID
		newSAMLProvider, err := dbInst.CreateSAMLIdentityProvider(testCtx, samlProvider, model.SSOProviderConfig{})
		require.Nil(t, err)

		user.SSOProviderID = newSAMLProvider.SSOProviderID
		err = dbInst.UpdateUser(testCtx, user)
		require.Nil(t, err)

		userSession := model.UserSession{
			AuthProviderID:   newSAMLProvider.ID,
			AuthProviderType: model.SessionAuthProviderSAML,
			User:             user,
			UserID:           user.ID,
			ExpiresAt:        time.Now().UTC().Add(time.Hour),
		}

		newUserSession, err := dbInst.CreateUserSession(testCtx, userSession)
		require.Nil(t, err)

		dbSess, err := dbInst.GetUserSession(testCtx, newUserSession.ID)
		require.Nil(t, err)
		require.NotNil(t, dbSess.User.SSOProvider)
		require.NotNil(t, dbSess.User.SSOProvider.SAMLProvider)
	})

	t.Run("Successful GetUserSSOSession (OIDC)", func(t *testing.T) {
		var (
			testCtx      = context.Background()
			dbInst, user = initAndCreateUser(t)
			oidcProvider = model.OIDCProvider{
				ClientID: "bloodhound",
				Issuer:   "https://localhost/auth",
			}
		)

		// Initialize the OIDCProvider without setting SSOProviderID
		newOIDCProvider, err := dbInst.CreateOIDCProvider(testCtx, "test", oidcProvider.Issuer, oidcProvider.ClientID, model.SSOProviderConfig{})
		require.Nil(t, err)

		user.SSOProviderID = null.Int32From(int32(newOIDCProvider.SSOProviderID))
		err = dbInst.UpdateUser(testCtx, user)
		require.Nil(t, err)

		userSession := model.UserSession{
			AuthProviderID:   newOIDCProvider.ID,
			AuthProviderType: model.SessionAuthProviderOIDC,
			User:             user,
			UserID:           user.ID,
			ExpiresAt:        time.Now().UTC().Add(time.Hour),
		}

		newUserSession, err := dbInst.CreateUserSession(testCtx, userSession)
		require.Nil(t, err)

		dbSess, err := dbInst.GetUserSession(testCtx, newUserSession.ID)
		require.Nil(t, err)
		require.NotNil(t, dbSess.User.SSOProvider)
		require.NotNil(t, dbSess.User.SSOProvider.OIDCProvider)
	})
}

func TestDatabase_UpdateUserClearsOIDCIdentityOnProviderChange(t *testing.T) {
	var (
		testCtx      = context.Background()
		dbInst, user = initAndCreateUser(t)
		issuer       = "https://localhost/auth"
	)

	providerA, err := dbInst.CreateOIDCProvider(testCtx, "provider-a", issuer, "bloodhound", model.SSOProviderConfig{})
	require.NoError(t, err)
	providerB, err := dbInst.CreateOIDCProvider(testCtx, "provider-b", issuer, "bloodhound", model.SSOProviderConfig{})
	require.NoError(t, err)

	user.SSOProviderID = null.Int32From(int32(providerA.SSOProviderID))
	require.NoError(t, dbInst.UpdateUser(testCtx, user))

	// Bind the account to provider A and give it an active OIDC session.
	pool := dbInst.(*database.BloodhoundDB).Pool()
	_, err = pool.Exec(testCtx, `UPDATE users SET oidc_issuer = $1, oidc_subject = 'subject' WHERE id = $2`, issuer, user.ID)
	require.NoError(t, err)
	var sessionID int64
	err = pool.QueryRow(testCtx,
		`INSERT INTO user_sessions (user_id, auth_provider_type, auth_provider_id, expires_at, created_at, updated_at)
		VALUES ($1, $2, $3, NOW() + INTERVAL '1 hour', NOW(), NOW()) RETURNING id`,
		user.ID, model.SessionAuthProviderOIDC, providerA.ID).Scan(&sessionID)
	require.NoError(t, err)

	t.Run("update without provider change keeps the identity", func(t *testing.T) {
		user.FirstName = null.StringFrom("Renamed")
		require.NoError(t, dbInst.UpdateUser(testCtx, user))

		currentUser, err := dbInst.GetUser(testCtx, user.ID)
		require.NoError(t, err)
		require.Equal(t, null.StringFrom(issuer), currentUser.OIDCIssuer)
		require.Equal(t, null.StringFrom("subject"), currentUser.OIDCSubject)

		session, err := dbInst.GetUserSession(testCtx, sessionID)
		require.NoError(t, err)
		require.False(t, session.Expired())
	})

	t.Run("provider change clears the identity and retires OIDC sessions", func(t *testing.T) {
		user.SSOProviderID = null.Int32From(int32(providerB.SSOProviderID))
		require.NoError(t, dbInst.UpdateUser(testCtx, user))

		currentUser, err := dbInst.GetUser(testCtx, user.ID)
		require.NoError(t, err)
		require.False(t, currentUser.OIDCIssuer.Valid)
		require.False(t, currentUser.OIDCSubject.Valid)
		require.Equal(t, null.Int32From(int32(providerB.SSOProviderID)), currentUser.SSOProviderID)

		session, err := dbInst.GetUserSession(testCtx, sessionID)
		require.NoError(t, err)
		require.True(t, session.Expired())
	})
}

func TestDatabase_BindOIDCIdentity(t *testing.T) {
	var (
		testCtx      = context.Background()
		dbInst, user = initAndCreateUser(t)
		pool         = dbInst.(*database.BloodhoundDB).Pool()
		issuer       = null.StringFrom("https://localhost/auth")
		subject      = null.StringFrom("subject")
	)

	oidcProvider, err := dbInst.CreateOIDCProvider(testCtx, "bind-test", issuer.String, "bloodhound", model.SSOProviderConfig{})
	require.NoError(t, err)
	ssoProviderID := int32(oidcProvider.SSOProviderID)

	user.SSOProviderID = null.Int32From(ssoProviderID)
	require.NoError(t, dbInst.UpdateUser(testCtx, user))

	roles, err := dbInst.GetAllRoles(testCtx, "", model.SQLFilter{})
	require.NoError(t, err)
	readOnlyRole, found := roles.FindByName(auth.RoleReadOnly)
	require.True(t, found)
	require.False(t, user.Roles.Has(readOnlyRole))

	insertSession := func(t *testing.T) int64 {
		var sessionID int64
		require.NoError(t, pool.QueryRow(testCtx,
			`INSERT INTO user_sessions (user_id, auth_provider_type, auth_provider_id, expires_at, created_at, updated_at)
			VALUES ($1, $2, $3, NOW() + INTERVAL '1 hour', NOW(), NOW()) RETURNING id`,
			user.ID, model.SessionAuthProviderOIDC, oidcProvider.ID).Scan(&sessionID))
		return sessionID
	}

	// A session issued before the account had an OIDC identity.
	legacySessionID := insertSession(t)

	t.Run("wrong provider is rejected without binding", func(t *testing.T) {
		err := dbInst.BindOIDCIdentity(testCtx, user.ID, ssoProviderID+1000, issuer, subject, &readOnlyRole)
		require.ErrorIs(t, err, database.ErrOIDCIdentityMismatch)

		currentUser, err := dbInst.GetUser(testCtx, user.ID)
		require.NoError(t, err)
		require.False(t, currentUser.OIDCIdentityIsBound())
		require.False(t, currentUser.Roles.Has(readOnlyRole))
	})

	t.Run("legacy account binds, retires earlier sessions and applies the role", func(t *testing.T) {
		require.NoError(t, dbInst.BindOIDCIdentity(testCtx, user.ID, ssoProviderID, issuer, subject, &readOnlyRole))

		currentUser, err := dbInst.GetUser(testCtx, user.ID)
		require.NoError(t, err)
		require.Equal(t, issuer, currentUser.OIDCIssuer)
		require.Equal(t, subject, currentUser.OIDCSubject)
		require.Equal(t, model.Roles{readOnlyRole}.IDs(), currentUser.Roles.IDs())

		legacySession, err := dbInst.GetUserSession(testCtx, legacySessionID)
		require.NoError(t, err)
		require.True(t, legacySession.Expired())
	})

	t.Run("different subject is rejected and roles are unchanged", func(t *testing.T) {
		err := dbInst.BindOIDCIdentity(testCtx, user.ID, ssoProviderID, issuer, null.StringFrom("different-subject"), &user.Roles[0])
		require.ErrorIs(t, err, database.ErrOIDCIdentityMismatch)

		currentUser, err := dbInst.GetUser(testCtx, user.ID)
		require.NoError(t, err)
		require.Equal(t, subject, currentUser.OIDCSubject)
		require.Equal(t, model.Roles{readOnlyRole}.IDs(), currentUser.Roles.IDs())
	})

	t.Run("matching identity keeps existing sessions", func(t *testing.T) {
		sessionID := insertSession(t)
		require.NoError(t, dbInst.BindOIDCIdentity(testCtx, user.ID, ssoProviderID, issuer, subject, nil))

		session, err := dbInst.GetUserSession(testCtx, sessionID)
		require.NoError(t, err)
		require.False(t, session.Expired())
	})

	t.Run("different issuer is rejected and roles are unchanged", func(t *testing.T) {
		err := dbInst.BindOIDCIdentity(testCtx, user.ID, ssoProviderID, null.StringFrom("https://other.example/auth"), subject, &user.Roles[0])
		require.ErrorIs(t, err, database.ErrOIDCIdentityMismatch)

		currentUser, err := dbInst.GetUser(testCtx, user.ID)
		require.NoError(t, err)
		require.Equal(t, issuer, currentUser.OIDCIssuer)
		require.Equal(t, model.Roles{readOnlyRole}.IDs(), currentUser.Roles.IDs())
	})

	t.Run("disabled user is left untouched", func(t *testing.T) {
		// Unbind and disable the account so the call would otherwise bind it and apply the role.
		_, err := pool.Exec(testCtx, `UPDATE users SET oidc_issuer = NULL, oidc_subject = NULL, is_disabled = true WHERE id = $1`, user.ID)
		require.NoError(t, err)
		sessionID := insertSession(t)

		require.NoError(t, dbInst.BindOIDCIdentity(testCtx, user.ID, ssoProviderID, issuer, subject, &user.Roles[0]))

		currentUser, err := dbInst.GetUser(testCtx, user.ID)
		require.NoError(t, err)
		require.False(t, currentUser.OIDCIdentityIsBound())
		require.Equal(t, model.Roles{readOnlyRole}.IDs(), currentUser.Roles.IDs())

		session, err := dbInst.GetUserSession(testCtx, sessionID)
		require.NoError(t, err)
		require.False(t, session.Expired())
	})
}
