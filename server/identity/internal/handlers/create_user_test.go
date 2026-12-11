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

package handlers_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	testutils "github.com/specterops/bloodhound/cmd/api/src/utils/test"
	"github.com/specterops/bloodhound/server/appcfg"
	"github.com/specterops/bloodhound/server/audit"
	"github.com/specterops/bloodhound/server/identity/internal/appdb"
	"github.com/specterops/bloodhound/server/identity/internal/handlers"
	"github.com/specterops/bloodhound/server/identity/internal/handlers/mocks"
	"github.com/specterops/bloodhound/server/identity/internal/services"
	"github.com/stretchr/testify/assert"
	testifyMock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestHandlers_CreateUser(t *testing.T) {
	t.Parallel()

	type expected struct {
		status  int
		message string
	}

	const path = "/api/v2/bloodhound-users"
	var (
		requestBody = `{"principal":"new-user","roles":[7]}`
		input       = services.CreateUserInput{PrincipalName: "new-user", RoleIDs: []int32{7}}
		user        = services.User{
			PrincipalName:   "new-user",
			EmailAddress:    sql.NullString{String: "new-user@example.com", Valid: true},
			EULAAccepted:    true,
			AllEnvironments: true,
		}
		testCases = []struct {
			name        string
			requestBody string
			setupMocks  func(*mocks.MockIdentity)
			expected    expected
		}{
			{
				name:        "Success: returns the created user - 200",
				requestBody: requestBody,
				setupMocks: func(identityMock *mocks.MockIdentity) {
					identityMock.EXPECT().CreateUser(testifyMock.Anything, input).Return(user, nil).Once()
				},
				expected: expected{status: http.StatusOK},
			},
			{
				name:        "Error: multiple roles - 400",
				requestBody: `{"roles":[1,2]}`,
				expected:    expected{status: http.StatusBadRequest, message: "a user can only have one role"},
			},
			{
				name:        "Error: first name has the wrong JSON type - 400",
				requestBody: `{"first_name":1}`,
				expected:    expected{status: http.StatusBadRequest, message: "could not decode limited payload request into value: json: cannot unmarshal number into Go struct field CreateUserRequest.first_name of type string"},
			},
			{
				name:        "Error: duplicate email - 409",
				requestBody: requestBody,
				setupMocks: func(identityMock *mocks.MockIdentity) {
					identityMock.EXPECT().CreateUser(testifyMock.Anything, input).Return(services.User{}, services.ErrDuplicateEmail).Once()
				},
				expected: expected{status: http.StatusConflict, message: api.ErrorResponseUserDuplicateEmail},
			},
			{
				name:        "Error: service fails - 500",
				requestBody: requestBody,
				setupMocks: func(identityMock *mocks.MockIdentity) {
					identityMock.EXPECT().CreateUser(testifyMock.Anything, input).Return(services.User{}, errors.New("database failure")).Once()
				},
				expected: expected{status: http.StatusInternalServerError, message: api.ErrorResponseDetailsInternalServerError},
			},
		}
	)

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				identityMock = mocks.NewMockIdentity(t)
				handlerSet   = handlers.NewHandlersContainer(identityMock, auth.NewAuthorizer(nil))
				routerInst   = mux.NewRouter()
				recorder     = httptest.NewRecorder()
				request      = httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(testCase.requestBody))
			)
			request.Header.Set("Content-Type", "application/json")
			routerInst.HandleFunc(path, handlerSet.CreateUser).Methods(http.MethodPost)
			if testCase.setupMocks != nil {
				testCase.setupMocks(identityMock)
			}

			routerInst.ServeHTTP(recorder, request)

			status, headers, body := testutils.ProcessResponse(t, recorder)
			assert.Equal(t, testCase.expected.status, status)
			assert.Equal(t, "application/json", headers.Get("Content-Type"))
			if testCase.expected.message != "" {
				var envelope api.ErrorWrapper
				require.NoError(t, json.Unmarshal([]byte(body), &envelope))
				assert.Equal(t, []api.ErrorDetails{{Message: testCase.expected.message}}, envelope.Errors)
				return
			}

			var envelope struct {
				Data struct {
					PrincipalName                    string          `json:"principal_name"`
					EmailAddress                     string          `json:"email_address"`
					EULAAccepted                     bool            `json:"eula_accepted"`
					AllEnvironments                  bool            `json:"all_environments"`
					EnvironmentTargetedAccessControl json.RawMessage `json:"environment_targeted_access_control"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal([]byte(body), &envelope))
			assert.Equal(t, user.PrincipalName, envelope.Data.PrincipalName)
			assert.Equal(t, user.EmailAddress.String, envelope.Data.EmailAddress)
			assert.True(t, envelope.Data.EULAAccepted)
			assert.True(t, envelope.Data.AllEnvironments)
			assert.JSONEq(t, "null", string(envelope.Data.EnvironmentTargetedAccessControl))
		})
	}
}

func TestHandlers_CreateUser_AuditIntentTimeout(t *testing.T) {
	t.Parallel()

	poolConfig, err := pgxpool.ParseConfig("postgres://localhost/postgres?sslmode=disable")
	require.NoError(t, err)
	poolConfig.BeforeConnect = func(context.Context, *pgx.ConnConfig) error {
		return context.DeadlineExceeded
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), poolConfig)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	var (
		store        = appdb.NewStore(pool)
		auditor      = audit.NewAuditLogAdapter(pool, auth.NewIdentityResolver())
		userCreator  = services.NewCreateUserService(store, nil, dogtags.NewTestService(dogtags.TestOverrides{}), nil, false)
		identity     = services.NewService(store, appcfg.NewConfigurationReadAdapter(pool), auditor, services.WithUserCreator(userCreator))
		handlerSet   = handlers.NewHandlersContainer(identity, auth.NewAuthorizer(nil))
		recorder     = httptest.NewRecorder()
		request      = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v2/bloodhound-users", strings.NewReader(`{"principal":"new-user"}`))
		responseBody api.ErrorWrapper
	)
	store.ConfigureAudit(auditor, false)
	request.Header.Set("Content-Type", "application/json")

	// With no role, provider, or password lookup, the intent insert is the first database operation.
	handlerSet.CreateUser(recorder, request)

	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &responseBody))
	assert.Equal(t, []api.ErrorDetails{{Message: "request timed out"}}, responseBody.Errors)
}
