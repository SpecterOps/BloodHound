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

package services_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/gofrs/uuid"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/appcfg"
	"github.com/specterops/bloodhound/server/audit"
	"github.com/specterops/bloodhound/server/identity/internal/services"
	"github.com/specterops/bloodhound/server/identity/internal/services/mocks"
	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestService_GetPermission(t *testing.T) {
	type mock struct {
		database *mocks.MockDatabase
	}

	type expected struct {
		permission services.Permission
		err        error
	}

	type testData struct {
		name       string
		setupMocks func(mock mock)
		expected   expected
	}

	var (
		ctx                = context.Background()
		permissionID       = 7
		unexpectedErr      = errors.New("connection refused")
		expectedPermission = services.Permission{
			ID:        7,
			Authority: "app",
			Name:      "ManageProviders",
			CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpdatedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		}
	)

	tt := []testData{
		{
			name: "Success: permission is returned - 200",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetPermission(ctx, permissionID).Return(expectedPermission, nil)
			},
			expected: expected{permission: expectedPermission},
		},
		{
			name: "Error: missing permission is propagated - 404",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetPermission(ctx, permissionID).Return(services.Permission{}, services.ErrNoPermissionFound)
			},
			expected: expected{err: services.ErrNoPermissionFound},
		},
		{
			name: "Error: database query fails - 500",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetPermission(ctx, permissionID).Return(services.Permission{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = mocks.NewMockDatabase(t)
				svc          = services.NewService(databaseMock, mocks.NewMockTokenConfigReader(t), mocks.NewMockAuditor(t))
			)

			testCase.setupMocks(mock{database: databaseMock})

			result, err := svc.GetPermission(ctx, permissionID)
			if testCase.expected.err != nil {
				assert.ErrorIs(t, err, testCase.expected.err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expected.permission, result)
			}
		})
	}
}

func TestService_GetRole(t *testing.T) {
	type mock struct {
		database *mocks.MockDatabase
	}

	type expected struct {
		role services.Role
		err  error
	}

	type testData struct {
		name       string
		setupMocks func(mock mock)
		expected   expected
	}

	var (
		ctx           = context.Background()
		roleID        = int32(3)
		unexpectedErr = errors.New("connection refused")
		expectedRole  = services.Role{
			ID:          3,
			Name:        "Administrator",
			Description: "Can manage the application",
			Permissions: []services.Permission{
				{ID: 1, Authority: "app", Name: "ManageProviders"},
			},
			CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpdatedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		}
	)

	tt := []testData{
		{
			name: "Success: role is returned - 200",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetRole(ctx, roleID).Return(expectedRole, nil)
			},
			expected: expected{role: expectedRole},
		},
		{
			name: "Error: missing role is propagated - 404",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetRole(ctx, roleID).Return(services.Role{}, services.ErrNoRoleFound)
			},
			expected: expected{err: services.ErrNoRoleFound},
		},
		{
			name: "Error: database query fails - 500",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().GetRole(ctx, roleID).Return(services.Role{}, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = mocks.NewMockDatabase(t)
				svc          = services.NewService(databaseMock, mocks.NewMockTokenConfigReader(t), mocks.NewMockAuditor(t))
			)

			testCase.setupMocks(mock{database: databaseMock})

			result, err := svc.GetRole(ctx, roleID)
			if testCase.expected.err != nil {
				assert.ErrorIs(t, err, testCase.expected.err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expected.role, result)
			}
		})
	}
}

func TestService_ListRoles(t *testing.T) {
	type mock struct {
		database *mocks.MockDatabase
	}

	type expected struct {
		roles []services.Role
		err   error
	}

	type testData struct {
		name       string
		setupMocks func(mock mock)
		expected   expected
	}

	var (
		ctx           = context.Background()
		queryFilters  = params.Filters{"name": {{Operator: params.Equals, Value: "Administrator"}}}
		sortItems     = params.SortItems{{Field: "name", Direction: params.Ascending}}
		unexpectedErr = errors.New("connection refused")
		expectedRoles = []services.Role{
			{
				ID:          3,
				Name:        "Administrator",
				Description: "Can manage the application",
				Permissions: []services.Permission{
					{ID: 1, Authority: "app", Name: "ManageProviders"},
				},
				CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
				UpdatedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
			},
		}
	)

	tt := []testData{
		{
			name: "Success: roles are returned - 200",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListRoles(ctx, queryFilters, sortItems).Return(expectedRoles, nil)
			},
			expected: expected{roles: expectedRoles},
		},
		{
			name: "Success: no roles match - 200",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListRoles(ctx, queryFilters, sortItems).Return([]services.Role{}, nil)
			},
			expected: expected{roles: []services.Role{}},
		},
		{
			name: "Error: database query fails - 500",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListRoles(ctx, queryFilters, sortItems).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = mocks.NewMockDatabase(t)
				svc          = services.NewService(databaseMock, mocks.NewMockTokenConfigReader(t), mocks.NewMockAuditor(t))
			)

			testCase.setupMocks(mock{database: databaseMock})

			result, err := svc.ListRoles(ctx, queryFilters, sortItems)
			if testCase.expected.err != nil {
				assert.ErrorIs(t, err, testCase.expected.err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expected.roles, result)
			}
		})
	}
}

func TestService_ListPermissions(t *testing.T) {
	type mock struct {
		database *mocks.MockDatabase
	}

	type expected struct {
		permissions []services.Permission
		err         error
	}

	type testData struct {
		name       string
		setupMocks func(mock mock)
		expected   expected
	}

	var (
		ctx                 = context.Background()
		queryFilters        = params.Filters{"authority": {{Operator: params.Equals, Value: "app"}}}
		sortItems           = params.SortItems{{Field: "name", Direction: params.Ascending}}
		unexpectedErr       = errors.New("connection refused")
		expectedPermissions = []services.Permission{{ID: 7, Authority: "app", Name: "ManageProviders"}}
	)

	tt := []testData{
		{
			name: "Success: permissions are returned",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListPermissions(ctx, queryFilters, sortItems).Return(expectedPermissions, nil)
			},
			expected: expected{permissions: expectedPermissions},
		},
		{
			name: "Success: no permissions match",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListPermissions(ctx, queryFilters, sortItems).Return([]services.Permission{}, nil)
			},
			expected: expected{permissions: []services.Permission{}},
		},
		{
			name: "Error: database query fails",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListPermissions(ctx, queryFilters, sortItems).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = mocks.NewMockDatabase(t)
				svc          = services.NewService(databaseMock, mocks.NewMockTokenConfigReader(t), mocks.NewMockAuditor(t))
			)

			testCase.setupMocks(mock{database: databaseMock})

			result, err := svc.ListPermissions(ctx, queryFilters, sortItems)
			if testCase.expected.err != nil {
				assert.ErrorIs(t, err, testCase.expected.err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expected.permissions, result)
			}
		})
	}
}

func TestService_ListUsers(t *testing.T) {
	type mock struct {
		database *mocks.MockDatabase
	}

	type expected struct {
		users []services.User
		err   error
	}

	type testData struct {
		name       string
		setupMocks func(mock mock)
		expected   expected
	}

	var (
		ctx           = context.Background()
		queryFilters  = params.Filters{"email_address": {{Operator: params.Equals, Value: "ada@example.com"}}}
		sortItems     = params.SortItems{{Field: "principal_name", Direction: params.Ascending}}
		unexpectedErr = errors.New("connection refused")
		expectedUsers = []services.User{
			{
				PrincipalName: "ada",
				EmailAddress:  sql.NullString{String: "ada@example.com", Valid: true},
				FirstName:     sql.NullString{String: "Ada", Valid: true},
				Roles: []services.Role{
					{ID: 3, Name: "Administrator"},
				},
				CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
				UpdatedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
			},
		}
	)

	tt := []testData{
		{
			name: "Success: users are returned - 200",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListUsers(ctx, queryFilters, sortItems).Return(expectedUsers, nil)
			},
			expected: expected{users: expectedUsers},
		},
		{
			name: "Success: no users match - 200",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListUsers(ctx, queryFilters, sortItems).Return([]services.User{}, nil)
			},
			expected: expected{users: []services.User{}},
		},
		{
			name: "Error: database query fails - 500",
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListUsers(ctx, queryFilters, sortItems).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = mocks.NewMockDatabase(t)
				svc          = services.NewService(databaseMock, mocks.NewMockTokenConfigReader(t), mocks.NewMockAuditor(t))
			)

			testCase.setupMocks(mock{database: databaseMock})

			result, err := svc.ListUsers(ctx, queryFilters, sortItems)
			if testCase.expected.err != nil {
				assert.ErrorIs(t, err, testCase.expected.err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expected.users, result)
			}
		})
	}
}

func TestService_ListAuthTokens(t *testing.T) {
	type mock struct {
		database *mocks.MockDatabase
	}

	type expected struct {
		authTokens []services.AuthToken
		err        error
	}

	type testData struct {
		name         string
		requester    services.AuthTokenRequester
		queryFilters params.Filters
		setupMocks   func(mock mock)
		expected     expected
	}

	var (
		ctx                = context.Background()
		requesterID        = uuid.FromStringOrNil("11111111-1111-1111-1111-111111111111")
		otherUserID        = uuid.FromStringOrNil("22222222-2222-2222-2222-222222222222")
		sortItems          = params.SortItems{{Field: "name", Direction: params.Ascending}}
		unexpectedErr      = errors.New("connection refused")
		adminRequester     = services.AuthTokenRequester{UserID: requesterID, IsUser: true, CanManageUsers: true}
		nonAdminRequester  = services.AuthTokenRequester{UserID: requesterID, IsUser: true}
		nameFilters        = params.Filters{"name": {{Field: "name", Operator: params.Equals, Value: "token", SetOperator: params.FilterAnd, IsStringData: true}}}
		requesterIDFilters = []params.Filter{{Field: "user_id", Operator: params.Equals, Value: requesterID.String(), SetOperator: params.FilterAnd}}
		expectedAuthTokens = []services.AuthToken{
			{
				ID:         uuid.FromStringOrNil("33333333-3333-3333-3333-333333333333"),
				UserID:     uuid.NullUUID{UUID: requesterID, Valid: true},
				Name:       sql.NullString{String: "token", Valid: true},
				HmacMethod: "hmac-sha2-256",
				CreatedAt:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			},
		}
	)

	tt := []testData{
		{
			name:         "Success: admin filters are passed through unchanged - 200",
			requester:    adminRequester,
			queryFilters: params.Filters{"user_id": {{Field: "user_id", Operator: params.NotEquals, Value: otherUserID.String(), SetOperator: params.FilterAnd}}},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListAuthTokens(ctx, params.Filters{"user_id": {{Field: "user_id", Operator: params.NotEquals, Value: otherUserID.String(), SetOperator: params.FilterAnd}}}, sortItems).Return(expectedAuthTokens, nil)
			},
			expected: expected{authTokens: expectedAuthTokens},
		},
		{
			name:         "Success: non-user requester filters are passed through unchanged - 200",
			requester:    services.AuthTokenRequester{},
			queryFilters: nameFilters,
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListAuthTokens(ctx, nameFilters, sortItems).Return(expectedAuthTokens, nil)
			},
			expected: expected{authTokens: expectedAuthTokens},
		},
		{
			name:         "Success: non-admin is scoped to their own user_id - 200",
			requester:    nonAdminRequester,
			queryFilters: nameFilters,
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListAuthTokens(ctx, params.Filters{"name": nameFilters["name"], "user_id": requesterIDFilters}, sortItems).Return(expectedAuthTokens, nil)
			},
			expected: expected{authTokens: expectedAuthTokens},
		},
		{
			name:         "Success: non-admin filtering by their own user_id - 200",
			requester:    nonAdminRequester,
			queryFilters: params.Filters{"user_id": {{Field: "user_id", Operator: params.Equals, Value: requesterID.String(), SetOperator: params.FilterAnd}}},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListAuthTokens(ctx, params.Filters{"user_id": requesterIDFilters}, sortItems).Return(expectedAuthTokens, nil)
			},
			expected: expected{authTokens: expectedAuthTokens},
		},
		{
			name:         "Error: user_id filter is not a UUID - 400",
			requester:    adminRequester,
			queryFilters: params.Filters{"user_id": {{Field: "user_id", Operator: params.Equals, Value: "not-a-uuid", SetOperator: params.FilterAnd}}},
			setupMocks:   func(mock) {},
			expected:     expected{err: services.ErrInvalidAuthTokenUserID},
		},
		{
			name:         "Error: empty user_id is rejected before querying the database",
			requester:    nonAdminRequester,
			queryFilters: params.Filters{"user_id": {{Field: "user_id", Operator: params.Equals, Value: "", SetOperator: params.FilterAnd}}},
			setupMocks:   func(mock) {},
			expected:     expected{err: services.ErrInvalidAuthTokenUserID},
		},
		{
			name:         "Error: non-admin filtering by another user's user_id - 403",
			requester:    nonAdminRequester,
			queryFilters: params.Filters{"user_id": {{Field: "user_id", Operator: params.Equals, Value: otherUserID.String(), SetOperator: params.FilterAnd}}},
			setupMocks:   func(mock) {},
			expected:     expected{err: services.ErrAuthTokenUserIDRequiresAdmin},
		},
		{
			name:         "Error: non-admin filtering by their own user_id with neq - 403",
			requester:    nonAdminRequester,
			queryFilters: params.Filters{"user_id": {{Field: "user_id", Operator: params.NotEquals, Value: requesterID.String(), SetOperator: params.FilterAnd}}},
			setupMocks:   func(mock) {},
			expected:     expected{err: services.ErrAuthTokenUserIDOperatorNotAllowed},
		},
		{
			name:         "Error: database query fails - 500",
			requester:    adminRequester,
			queryFilters: nameFilters,
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListAuthTokens(ctx, nameFilters, sortItems).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = mocks.NewMockDatabase(t)
				svc          = services.NewService(databaseMock, mocks.NewMockTokenConfigReader(t), mocks.NewMockAuditor(t))
			)

			testCase.setupMocks(mock{database: databaseMock})

			result, err := svc.ListAuthTokens(ctx, testCase.requester, testCase.queryFilters, sortItems)
			if testCase.expected.err != nil {
				assert.ErrorIs(t, err, testCase.expected.err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expected.authTokens, result)
			}
		})
	}
}

func TestService_ListActiveUsersMinimal(t *testing.T) {
	type mock struct {
		database *mocks.MockDatabase
	}

	type expected struct {
		users []services.UserMinimal
		err   error
	}

	type testData struct {
		name       string
		sortItems  params.SortItems
		setupMocks func(mock mock)
		expected   expected
	}

	var (
		ctx              = context.Background()
		queryFilters     = params.Filters{"first_name": {{Operator: params.ApproximatelyEquals, Value: "ada"}}}
		requestedSort    = params.SortItems{{Field: "first_name", Direction: params.Descending}}
		tieBrokenSort    = params.SortItems{{Field: "first_name", Direction: params.Descending}, {Field: "email_address", Direction: params.Ascending}}
		emailSort        = params.SortItems{{Field: "last_name", Direction: params.Ascending}, {Field: "email_address", Direction: params.Descending}}
		defaultSort      = params.SortItems{{Field: "email_address", Direction: params.Ascending}}
		unexpectedErr    = errors.New("connection refused")
		expectedUserList = []services.UserMinimal{
			{
				ID:           uuid.Must(uuid.FromString("4b7c3f0e-2f7a-4d8e-9a43-6d1b1a2c3e4f")),
				EmailAddress: sql.NullString{String: "ada@example.com", Valid: true},
				FirstName:    sql.NullString{String: "Ada", Valid: true},
				LastName:     sql.NullString{String: "Lovelace", Valid: true},
			},
		}
	)

	tt := []testData{
		{
			name:      "Success: email_address ascending is appended as a tie-breaker to the requested sort - 200",
			sortItems: requestedSort,
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListActiveUsersMinimal(ctx, queryFilters, tieBrokenSort).Return(expectedUserList, nil)
			},
			expected: expected{users: expectedUserList},
		},
		{
			name:      "Success: requested sort already containing email_address is passed through unchanged - 200",
			sortItems: emailSort,
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListActiveUsersMinimal(ctx, queryFilters, emailSort).Return(expectedUserList, nil)
			},
			expected: expected{users: expectedUserList},
		},
		{
			name:      "Success: users are sorted by email_address ascending when no sort is requested - 200",
			sortItems: params.SortItems{},
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListActiveUsersMinimal(ctx, queryFilters, defaultSort).Return(expectedUserList, nil)
			},
			expected: expected{users: expectedUserList},
		},
		{
			name:      "Success: users are sorted by email_address ascending when sort is nil - 200",
			sortItems: nil,
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListActiveUsersMinimal(ctx, queryFilters, defaultSort).Return(expectedUserList, nil)
			},
			expected: expected{users: expectedUserList},
		},
		{
			name:      "Success: no users match - 200",
			sortItems: requestedSort,
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListActiveUsersMinimal(ctx, queryFilters, tieBrokenSort).Return([]services.UserMinimal{}, nil)
			},
			expected: expected{users: []services.UserMinimal{}},
		},
		{
			name:      "Error: database query fails - 500",
			sortItems: requestedSort,
			setupMocks: func(mock mock) {
				mock.database.EXPECT().ListActiveUsersMinimal(ctx, queryFilters, tieBrokenSort).Return(nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock = mocks.NewMockDatabase(t)
				svc          = services.NewService(databaseMock, mocks.NewMockTokenConfigReader(t), mocks.NewMockAuditor(t))
			)

			testCase.setupMocks(mock{database: databaseMock})

			result, err := svc.ListActiveUsersMinimal(ctx, queryFilters, testCase.sortItems)
			if testCase.expected.err != nil {
				assert.ErrorIs(t, err, testCase.expected.err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, testCase.expected.users, result)
			}
		})
	}
}

func TestService_CreateAuthToken(t *testing.T) {
	type mock struct {
		database          *mocks.MockDatabase
		tokenConfigReader *mocks.MockTokenConfigReader
		auditor           *mocks.MockAuditor
	}

	type expected struct {
		authToken   services.CreatedAuthToken
		err         error
		errContains string
	}

	type testData struct {
		name         string
		requester    services.AuthTokenRequester
		request      services.CreateAuthTokenRequest
		randomSource io.Reader
		setupMocks   func(mock mock)
		expected     expected
	}

	var (
		ctx               = context.Background()
		now               = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
		requesterID       = uuid.FromStringOrNil("11111111-1111-1111-1111-111111111111")
		otherUserID       = uuid.FromStringOrNil("22222222-2222-2222-2222-222222222222")
		unexpectedErr     = errors.New("connection refused")
		adminRequester    = services.AuthTokenRequester{UserID: requesterID, IsUser: true, CanManageUsers: true}
		nonAdminRequester = services.AuthTokenRequester{UserID: requesterID, IsUser: true}
		hexLetterUserID   = uuid.FromStringOrNil("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")
		expectedKey       = "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQ=="
		tokensEnabled     = func(mock mock) {
			mock.tokenConfigReader.EXPECT().GetConfigAPITokens(ctx).Return(appcfg.APITokensParameter{Enabled: true}, nil)
		}
		expirationDisabled = func(mock mock) {
			mock.tokenConfigReader.EXPECT().GetConfigAPITokenExpiration(ctx).Return(appcfg.APITokenExpirationParameter{ExpirationPeriod: 90}, nil)
		}
		commitID      = uuid.FromStringOrNil("33333333-3333-3333-3333-333333333333")
		auditAction   = audit.ActionCreateAuthToken
		auditEntryHas = testifymock.MatchedBy(func(entry audit.Entry) bool {
			_, hasKey := entry.Fields["key"]
			return entry.Action == auditAction && !hasKey && !entry.LogToStdout && entry.Fields["name"] == "my token"
		})
		auditIntent = func(mock mock) {
			mock.auditor.EXPECT().Begin(ctx, auditEntryHas).Return(commitID, nil)
		}
		auditOutcome = func(mock mock, operationErr error) {
			mock.auditor.EXPECT().Complete(ctx, commitID, auditEntryHas, operationErr).Return(nil)
		}
		insertEchoesToken = func(mock mock) {
			auditIntent(mock)
			mock.database.EXPECT().CreateAuthToken(ctx, testifymock.Anything).RunAndReturn(func(_ context.Context, authToken services.CreatedAuthToken) (services.CreatedAuthToken, error) {
				return authToken, nil
			})
			auditOutcome(mock, nil)
		}
		insertFails = func(mock mock, insertErr error) {
			auditIntent(mock)
			mock.database.EXPECT().CreateAuthToken(ctx, testifymock.Anything).Return(services.CreatedAuthToken{}, insertErr)
			auditOutcome(mock, insertErr)
		}
		createdToken = func(ownerID uuid.UUID, expiresAt sql.NullTime) services.CreatedAuthToken {
			return services.CreatedAuthToken{
				AuthToken: services.AuthToken{
					UserID:     uuid.NullUUID{UUID: ownerID, Valid: true},
					Name:       sql.NullString{String: "my token", Valid: true},
					HmacMethod: "hmac-sha2-256",
					LastAccess: now,
					ExpiresAt:  expiresAt,
					CreatedBy:  uuid.NullUUID{UUID: requesterID, Valid: true},
				},
				Key: expectedKey,
			}
		}
	)

	tt := []testData{
		{
			name:      "Success: user creates own token without user_id - 200",
			requester: nonAdminRequester,
			request:   services.CreateAuthTokenRequest{Name: "my token"},
			setupMocks: func(mock mock) {
				tokensEnabled(mock)
				expirationDisabled(mock)
				insertEchoesToken(mock)
			},
			expected: expected{authToken: createdToken(requesterID, sql.NullTime{})},
		},
		{
			name:      "Success: user creates own token with explicit user_id - 200",
			requester: nonAdminRequester,
			request:   services.CreateAuthTokenRequest{Name: "my token", UserID: requesterID.String()},
			setupMocks: func(mock mock) {
				tokensEnabled(mock)
				expirationDisabled(mock)
				insertEchoesToken(mock)
			},
			expected: expected{authToken: createdToken(requesterID, sql.NullTime{})},
		},
		{
			name:      "Success: admin creates token for another user and is recorded as creator - 200",
			requester: adminRequester,
			request:   services.CreateAuthTokenRequest{Name: "my token", UserID: otherUserID.String()},
			setupMocks: func(mock mock) {
				tokensEnabled(mock)
				expirationDisabled(mock)
				insertEchoesToken(mock)
			},
			expected: expected{authToken: createdToken(otherUserID, sql.NullTime{})},
		},
		{
			name:      "Success: enabled expiration sets expires_at - 200",
			requester: nonAdminRequester,
			request:   services.CreateAuthTokenRequest{Name: "my token"},
			setupMocks: func(mock mock) {
				tokensEnabled(mock)
				mock.tokenConfigReader.EXPECT().GetConfigAPITokenExpiration(ctx).Return(appcfg.APITokenExpirationParameter{Enabled: true, ExpirationPeriod: 30}, nil)
				insertEchoesToken(mock)
			},
			expected: expected{authToken: createdToken(requesterID, sql.NullTime{Time: now.AddDate(0, 0, 30), Valid: true})},
		},
		{
			name:      "Success: config read errors fall back to the returned defaults - 200",
			requester: nonAdminRequester,
			request:   services.CreateAuthTokenRequest{Name: "my token"},
			setupMocks: func(mock mock) {
				mock.tokenConfigReader.EXPECT().GetConfigAPITokens(ctx).Return(appcfg.APITokensParameter{Enabled: true}, unexpectedErr)
				mock.tokenConfigReader.EXPECT().GetConfigAPITokenExpiration(ctx).Return(appcfg.APITokenExpirationParameter{ExpirationPeriod: 90}, unexpectedErr)
				insertEchoesToken(mock)
			},
			expected: expected{authToken: createdToken(requesterID, sql.NullTime{})},
		},
		{
			name:      "Error: API tokens are disabled - 403",
			requester: adminRequester,
			request:   services.CreateAuthTokenRequest{Name: "my token"},
			setupMocks: func(mock mock) {
				mock.tokenConfigReader.EXPECT().GetConfigAPITokens(ctx).Return(appcfg.APITokensParameter{Enabled: false}, nil)
			},
			expected: expected{err: services.ErrAPITokensDisabled},
		},
		{
			name:       "Error: admin sends user_id that is not a UUID - 500",
			requester:  adminRequester,
			request:    services.CreateAuthTokenRequest{Name: "my token", UserID: "not-a-uuid"},
			setupMocks: tokensEnabled,
			expected:   expected{errContains: "parsing auth token user_id"},
		},
		{
			name:       "Error: non-admin sends user_id that is not a UUID - 403",
			requester:  nonAdminRequester,
			request:    services.CreateAuthTokenRequest{Name: "my token", UserID: "not-a-uuid"},
			setupMocks: tokensEnabled,
			expected:   expected{err: services.ErrAuthTokenTargetRequiresAdmin},
		},
		{
			name:       "Error: non-admin sends own user_id in upper case - 403",
			requester:  services.AuthTokenRequester{UserID: hexLetterUserID, IsUser: true},
			request:    services.CreateAuthTokenRequest{Name: "my token", UserID: strings.ToUpper(hexLetterUserID.String())},
			setupMocks: tokensEnabled,
			expected:   expected{err: services.ErrAuthTokenTargetRequiresAdmin},
		},
		{
			name:       "Error: non-admin creates token for another user - 403",
			requester:  nonAdminRequester,
			request:    services.CreateAuthTokenRequest{Name: "my token", UserID: otherUserID.String()},
			setupMocks: tokensEnabled,
			expected:   expected{err: services.ErrAuthTokenTargetRequiresAdmin},
		},
		{
			name:         "Error: random source fails - 500",
			requester:    nonAdminRequester,
			request:      services.CreateAuthTokenRequest{Name: "my token"},
			randomSource: iotest.ErrReader(errors.New("entropy unavailable")),
			setupMocks:   tokensEnabled,
			expected:     expected{err: services.ErrAuthTokenKeyGeneration},
		},
		{
			name:      "Error: database insert fails - 500",
			requester: nonAdminRequester,
			request:   services.CreateAuthTokenRequest{Name: "my token"},
			setupMocks: func(mock mock) {
				tokensEnabled(mock)
				expirationDisabled(mock)
				insertFails(mock, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:      "Error: audit intent fails and the token is not created - 500",
			requester: nonAdminRequester,
			request:   services.CreateAuthTokenRequest{Name: "my token"},
			setupMocks: func(mock mock) {
				tokensEnabled(mock)
				expirationDisabled(mock)
				mock.auditor.EXPECT().Begin(ctx, auditEntryHas).Return(uuid.Nil, unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
		{
			name:      "Error: audit outcome fails after the token insert - 500",
			requester: nonAdminRequester,
			request:   services.CreateAuthTokenRequest{Name: "my token"},
			setupMocks: func(mock mock) {
				tokensEnabled(mock)
				expirationDisabled(mock)
				auditIntent(mock)
				mock.database.EXPECT().CreateAuthToken(ctx, testifymock.Anything).RunAndReturn(func(_ context.Context, authToken services.CreatedAuthToken) (services.CreatedAuthToken, error) {
					return authToken, nil
				})
				mock.auditor.EXPECT().Complete(ctx, commitID, auditEntryHas, nil).Return(unexpectedErr)
			},
			expected: expected{err: unexpectedErr},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				databaseMock                    = mocks.NewMockDatabase(t)
				tokenConfigReaderMock           = mocks.NewMockTokenConfigReader(t)
				auditorMock                     = mocks.NewMockAuditor(t)
				randomSource          io.Reader = bytes.NewReader(bytes.Repeat([]byte{0x01}, 40))
			)

			if testCase.randomSource != nil {
				randomSource = testCase.randomSource
			}

			var svc = services.NewService(databaseMock, tokenConfigReaderMock, auditorMock, services.WithRandomSource(randomSource), services.WithClock(func() time.Time { return now }))

			testCase.setupMocks(mock{database: databaseMock, tokenConfigReader: tokenConfigReaderMock, auditor: auditorMock})

			result, err := svc.CreateAuthToken(ctx, testCase.requester, testCase.request)
			if testCase.expected.err != nil {
				assert.ErrorIs(t, err, testCase.expected.err)
			} else if testCase.expected.errContains != "" {
				assert.ErrorContains(t, err, testCase.expected.errContains)
			} else {
				require.NoError(t, err)
				assert.NotEqual(t, uuid.Nil, result.ID)
				result.ID = uuid.Nil
				assert.Equal(t, testCase.expected.authToken, result)
			}
		})
	}
}

func TestService_CreateAuthToken_AuditLogStdout(t *testing.T) {
	t.Parallel()

	var (
		ctx                   = context.Background()
		requester             = services.AuthTokenRequester{UserID: uuid.FromStringOrNil("11111111-1111-1111-1111-111111111111"), IsUser: true}
		commitID              = uuid.FromStringOrNil("33333333-3333-3333-3333-333333333333")
		databaseMock          = mocks.NewMockDatabase(t)
		tokenConfigReaderMock = mocks.NewMockTokenConfigReader(t)
		auditorMock           = mocks.NewMockAuditor(t)
		stdoutEntry           = testifymock.MatchedBy(func(entry audit.Entry) bool { return entry.LogToStdout })
		svc                   = services.NewService(databaseMock, tokenConfigReaderMock, auditorMock, services.WithAuditLogStdout(true), services.WithRandomSource(bytes.NewReader(bytes.Repeat([]byte{0x01}, 40))))
	)

	tokenConfigReaderMock.EXPECT().GetConfigAPITokens(ctx).Return(appcfg.APITokensParameter{Enabled: true}, nil)
	tokenConfigReaderMock.EXPECT().GetConfigAPITokenExpiration(ctx).Return(appcfg.APITokenExpirationParameter{}, nil)
	auditorMock.EXPECT().Begin(ctx, stdoutEntry).Return(commitID, nil)
	databaseMock.EXPECT().CreateAuthToken(ctx, testifymock.Anything).RunAndReturn(func(_ context.Context, authToken services.CreatedAuthToken) (services.CreatedAuthToken, error) {
		return authToken, nil
	})
	auditorMock.EXPECT().Complete(ctx, commitID, stdoutEntry, nil).Return(nil)

	_, err := svc.CreateAuthToken(ctx, requester, services.CreateAuthTokenRequest{Name: "my token"})
	require.NoError(t, err)
}
