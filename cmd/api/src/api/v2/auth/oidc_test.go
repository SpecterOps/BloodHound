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

package auth_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v4"
	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	apimocks "github.com/specterops/bloodhound/cmd/api/src/api/mocks"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database/mocks"
	oidcmock "github.com/specterops/bloodhound/cmd/api/src/services/oidc/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/specterops/bloodhound/cmd/api/src/api/v2/apitest"
	v2auth "github.com/specterops/bloodhound/cmd/api/src/api/v2/auth"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	oidcservice "github.com/specterops/bloodhound/cmd/api/src/services/oidc"
	"github.com/specterops/bloodhound/cmd/api/src/utils/test"
	"go.uber.org/mock/gomock"
)

func TestManagementResource_CreateOIDCProvider(t *testing.T) {
	var (
		mockCtrl             = gomock.NewController(t)
		resources, mockDB, _ = apitest.NewAuthManagementResource(mockCtrl)
	)
	defer mockCtrl.Finish()

	t.Run("successfully create a new OIDCProvider", func(t *testing.T) {
		mockDB.EXPECT().GetRole(gomock.Any(), int32(0)).Return(model.Role{}, nil)
		mockDB.EXPECT().CreateOIDCProvider(gomock.Any(), "Bloodhound gang", "https://idp.example/v2auth", "bloodhound", model.SSOProviderConfig{}).Return(model.OIDCProvider{
			ClientID: "bloodhound",
			Issuer:   "https://idp.example/v2auth",
		}, nil)

		test.Request(t).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "Bloodhound gang",
				Issuer:   new("https://idp.example/v2auth"),
				ClientID: "bloodhound",
				Config:   &model.SSOProviderConfig{},
			}).
			OnHandlerFunc(resources.CreateOIDCProvider).
			Require().
			ResponseStatusCode(http.StatusCreated)
	})

	t.Run("successfully create a new OIDCProvider with config values", func(t *testing.T) {
		config := model.SSOProviderConfig{
			AutoProvision: model.SSOProviderAutoProvisionConfig{
				Enabled:       true,
				DefaultRoleId: 3,
				RoleProvision: true,
			},
		}

		mockDB.EXPECT().GetRole(gomock.Any(), int32(3)).Return(model.Role{Serial: model.Serial{ID: 3}}, nil)
		mockDB.EXPECT().CreateOIDCProvider(gomock.Any(), "Bloodhound gang2", "https://idp.example/v2auth", "bloodhound", config).Return(model.OIDCProvider{
			ClientID: "bloodhound",
			Issuer:   "https://idp.example/v2auth",
		}, nil)

		test.Request(t).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "Bloodhound gang2",
				Issuer:   new("https://idp.example/v2auth"),
				ClientID: "bloodhound",
				Config:   &config,
			}).
			OnHandlerFunc(resources.CreateOIDCProvider).
			Require().
			ResponseStatusCode(http.StatusCreated)
	})

	t.Run("error invalid role id", func(t *testing.T) {
		mockDB.EXPECT().GetRole(gomock.Any(), int32(7)).Return(model.Role{Serial: model.Serial{ID: 7}}, fmt.Errorf("role id is invalid"))

		test.Request(t).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "Gotham Net 2",
				Issuer:   new("https://gotham-2.net"),
				ClientID: "gotham-net-2",
				Config: &model.SSOProviderConfig{
					AutoProvision: model.SSOProviderAutoProvisionConfig{
						Enabled:       true,
						DefaultRoleId: 7,
						RoleProvision: true,
					},
				},
			}).
			OnHandlerFunc(resources.CreateOIDCProvider).
			Require().
			ResponseStatusCode(http.StatusBadRequest)
	})

	t.Run("error parsing body request", func(t *testing.T) {
		test.Request(t).
			OnHandlerFunc(resources.CreateOIDCProvider).
			Require().
			ResponseStatusCode(http.StatusBadRequest)
	})

	t.Run("error validating request field", func(t *testing.T) {
		test.Request(t).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "test",
				Issuer:   new("1234:not:a:url"),
				ClientID: "bloodhound",
			}).
			OnHandlerFunc(resources.CreateOIDCProvider).
			Require().
			ResponseStatusCode(http.StatusBadRequest)
	})

	t.Run("error invalid Issuer", func(t *testing.T) {
		request := v2auth.UpsertOIDCProviderRequest{
			Issuer: new("12345:bloodhound"),
		}
		test.Request(t).
			WithBody(request).
			OnHandlerFunc(resources.CreateOIDCProvider).
			Require().
			ResponseStatusCode(http.StatusBadRequest)
	})

	t.Run("error issuer uses HTTP", func(t *testing.T) {
		test.Request(t).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "test",
				Issuer:   new("http://test-issuer.com"),
				ClientID: "bloodhound",
				Config:   &model.SSOProviderConfig{},
			}).
			OnHandlerFunc(resources.CreateOIDCProvider).
			Require().
			ResponseStatusCode(http.StatusBadRequest).
			ResponseJSONBody(api.ErrorWrapper{
				HTTPStatus: http.StatusBadRequest,
				Errors:     []api.ErrorDetails{{Message: "Issuer: URL must use HTTPS"}},
			})
	})

	t.Run("error creating oidc provider db entry", func(t *testing.T) {
		mockDB.EXPECT().GetRole(gomock.Any(), int32(0)).Return(model.Role{}, nil)
		mockDB.EXPECT().CreateOIDCProvider(gomock.Any(), "test", "https://idp.example/v2auth", "bloodhound", model.SSOProviderConfig{}).Return(model.OIDCProvider{}, fmt.Errorf("error"))

		test.Request(t).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "test",
				Issuer:   new("https://idp.example/v2auth"),
				ClientID: "bloodhound",
				Config:   &model.SSOProviderConfig{},
			}).
			OnHandlerFunc(resources.CreateOIDCProvider).
			Require().
			ResponseStatusCode(http.StatusInternalServerError)
	})
}

func TestManagementResource_UpdateOIDCProvider(t *testing.T) {
	var (
		mockCtrl             = gomock.NewController(t)
		resources, mockDB, _ = apitest.NewAuthManagementResource(mockCtrl)
		baseProvider         = model.SSOProvider{
			Type: model.SessionAuthProviderOIDC,
			Name: "Gotham Net",
			OIDCProvider: &model.OIDCProvider{
				ClientID: "gotham-net",
				Issuer:   "https://gotham.net",
			},
		}
		urlParams = map[string]string{"sso_provider_id": "1"}
	)
	defer mockCtrl.Finish()

	t.Run("successfully update an OIDCProvider", func(t *testing.T) {
		mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(baseProvider, nil)
		mockDB.EXPECT().UpdateOIDCProvider(gomock.Any(), gomock.Any())

		test.Request(t).
			WithURLPathVars(urlParams).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "Gotham Net 2",
				Issuer:   new("https://gotham-2.net"),
				ClientID: "gotham-net-2",
			}).
			OnHandlerFunc(resources.UpdateSSOProvider).
			Require().
			ResponseStatusCode(http.StatusOK)
	})

	t.Run("omitting issuer preserves the stored value", func(t *testing.T) {
		provider := model.SSOProvider{
			Type:         model.SessionAuthProviderOIDC,
			OIDCProvider: &model.OIDCProvider{Issuer: "https://idp.example/tenant"},
		}
		mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(provider, nil)
		mockDB.EXPECT().UpdateOIDCProvider(gomock.Any(), gomock.Any()).Do(func(_ context.Context, updated model.SSOProvider) {
			require.Equal(t, "https://idp.example/tenant", updated.OIDCProvider.Issuer)
		})

		test.Request(t).
			WithURLPathVars(urlParams).
			WithBody(v2auth.UpsertOIDCProviderRequest{Name: "Renamed"}).
			OnHandlerFunc(resources.UpdateSSOProvider).
			Require().
			ResponseStatusCode(http.StatusOK)
	})

	t.Run("successfully update an OIDCProvider with config values", func(t *testing.T) {
		mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(baseProvider, nil)
		mockDB.EXPECT().GetRole(gomock.Any(), int32(3)).Return(model.Role{Serial: model.Serial{ID: 3}}, nil)
		mockDB.EXPECT().UpdateOIDCProvider(gomock.Any(), gomock.Any())

		test.Request(t).
			WithURLPathVars(urlParams).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "Gotham Net 2",
				Issuer:   new("https://gotham-2.net"),
				ClientID: "gotham-net-2",
				Config: &model.SSOProviderConfig{
					AutoProvision: model.SSOProviderAutoProvisionConfig{
						Enabled:       true,
						DefaultRoleId: 3,
						RoleProvision: true,
					},
				},
			}).
			OnHandlerFunc(resources.UpdateSSOProvider).
			Require().
			ResponseStatusCode(http.StatusOK)
	})

	t.Run("error invalid role id", func(t *testing.T) {
		mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(baseProvider, nil)
		mockDB.EXPECT().GetRole(gomock.Any(), int32(7)).Return(model.Role{Serial: model.Serial{ID: 7}}, fmt.Errorf("role id is invalid"))

		test.Request(t).
			WithURLPathVars(urlParams).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "Gotham Net 2",
				Issuer:   new("https://gotham-2.net"),
				ClientID: "gotham-net-2",
				Config: &model.SSOProviderConfig{
					AutoProvision: model.SSOProviderAutoProvisionConfig{
						Enabled:       true,
						DefaultRoleId: 7,
						RoleProvision: true,
					},
				},
			}).
			OnHandlerFunc(resources.UpdateSSOProvider).
			Require().
			ResponseStatusCode(http.StatusBadRequest)
	})

	t.Run("error not found while updating an unknown OIDCProvider", func(t *testing.T) {
		mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(model.SSOProvider{}, database.ErrNotFound)

		test.Request(t).
			WithURLPathVars(urlParams).
			OnHandlerFunc(resources.UpdateSSOProvider).
			Require().
			ResponseStatusCode(http.StatusNotFound)
	})

	t.Run("error parsing body request", func(t *testing.T) {
		mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(baseProvider, nil)

		test.Request(t).
			WithURLPathVars(urlParams).
			OnHandlerFunc(resources.UpdateSSOProvider).
			Require().
			ResponseStatusCode(http.StatusBadRequest)
	})

	t.Run("error validating request field", func(t *testing.T) {
		mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(baseProvider, nil)

		test.Request(t).
			WithURLPathVars(urlParams).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "test",
				Issuer:   new("1234:not:a:url"),
				ClientID: "bloodhound",
			}).
			OnHandlerFunc(resources.UpdateSSOProvider).
			Require().
			ResponseStatusCode(http.StatusBadRequest)
	})

	t.Run("error issuer uses HTTP", func(t *testing.T) {
		mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(baseProvider, nil)

		test.Request(t).
			WithURLPathVars(urlParams).
			WithBody(v2auth.UpsertOIDCProviderRequest{Issuer: new("http://test-issuer.com")}).
			OnHandlerFunc(resources.UpdateSSOProvider).
			Require().
			ResponseStatusCode(http.StatusBadRequest).
			ResponseJSONBody(api.ErrorWrapper{
				HTTPStatus: http.StatusBadRequest,
				Errors:     []api.ErrorDetails{{Message: "oidc provider issuer url invalid: URL must use HTTPS"}},
			})
	})

	t.Run("error creating oidc provider db entry", func(t *testing.T) {
		mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(baseProvider, nil)
		mockDB.EXPECT().UpdateOIDCProvider(gomock.Any(), gomock.Any()).Return(model.OIDCProvider{}, fmt.Errorf("error"))

		test.Request(t).
			WithURLPathVars(urlParams).
			WithBody(v2auth.UpsertOIDCProviderRequest{
				Name:     "test",
				Issuer:   new("https://idp.example/v2auth"),
				ClientID: "bloodhound",
			}).
			OnHandlerFunc(resources.UpdateSSOProvider).
			Require().
			ResponseStatusCode(http.StatusInternalServerError)
	})
}

func TestManagementResource_OIDCRejectsInvalidIssuerOnSave(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		issuer string
	}{
		{name: "empty issuer", issuer: ""},
		{name: "query", issuer: "https://idp.example/tenant?tenant=example"},
		{name: "empty query", issuer: "https://idp.example/tenant?"},
		{name: "fragment", issuer: "https://idp.example/tenant#tenant"},
		{name: "empty fragment", issuer: "https://idp.example/tenant#"},
		{name: "user information", issuer: "https://username@idp.example/tenant"},
		{name: "localhost", issuer: "https://localhost/tenant"},
		{name: "localhost subdomain", issuer: "https://idp.LOCALHOST./tenant"},
		{name: "private IP", issuer: "https://10.0.0.1/tenant"},
		{name: "cloud metadata IP", issuer: "https://169.254.169.254/tenant"},
		{name: "mapped loopback IP", issuer: "https://[::ffff:127.0.0.1]/tenant"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			resources, mockDB, _ := apitest.NewAuthManagementResource(gomock.NewController(t))

			test.Request(t).
				WithBody(v2auth.UpsertOIDCProviderRequest{
					Name:     "Example",
					Issuer:   new(testCase.issuer),
					ClientID: "bloodhound",
					Config:   &model.SSOProviderConfig{},
				}).
				OnHandlerFunc(resources.CreateOIDCProvider).
				Require().
				ResponseStatusCode(http.StatusBadRequest)

			mockDB.EXPECT().GetSSOProviderById(gomock.Any(), int32(1)).Return(model.SSOProvider{
				Type:         model.SessionAuthProviderOIDC,
				OIDCProvider: &model.OIDCProvider{Issuer: "https://idp.example/tenant"},
			}, nil)
			test.Request(t).
				WithURLPathVars(map[string]string{"sso_provider_id": "1"}).
				WithBody(v2auth.UpsertOIDCProviderRequest{Issuer: new(testCase.issuer)}).
				OnHandlerFunc(resources.UpdateSSOProvider).
				Require().
				ResponseStatusCode(http.StatusBadRequest)
		})
	}
}

func TestManagementResource_OIDCLoginHandler(t *testing.T) {
	t.Parallel()

	type mock struct {
		mockDatabase *mocks.MockDatabase
		mockOIDC     *oidcmock.MockService
	}
	type expected struct {
		responseCode   int
		responseHeader http.Header
	}
	type testData struct {
		name         string
		buildRequest func() *http.Request
		setupMocks   func(t *testing.T, mock *mock)
		expected     expected
	}

	tt := []testData{
		{
			name: "Error: No OIDC Provider, Redirect to Login - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/login",
					},
					Method: http.MethodGet,
				}

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
				}, nil)
			},
			expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"/api/v2/sso/slug/login/ui/login?error=Your+SSO+connection+failed+due+to+misconfiguration%2C+please+contact+your+Administrator"}},
			},
		},
		{
			name: "Error: OIDC Provider Creation Fails oidc.NewProvider, Redirect to Login - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/login",
					},
					Method: http.MethodGet,
				}

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
					OIDCProvider: &model.OIDCProvider{
						Issuer:   "https://test-issuer.com",
						ClientID: "test-client-id",
					},
				}, nil)
				mocks.mockOIDC.EXPECT().NewProvider(gomock.Any(), "https://test-issuer.com").Return(&oidc.Provider{}, errors.New("error"))
			}, expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"/api/v2/sso/slug/login/ui/login?error=Your+SSO+connection+failed+due+to+misconfiguration%2C+please+contact+your+Administrator"}},
			},
		},
		{
			name: "Success: OIDC Login, Redirect to Provider - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/login",
					},
					Method: http.MethodGet,
				}

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
					OIDCProvider: &model.OIDCProvider{
						Issuer:   "https://test-issuer.com",
						ClientID: "test-client-id",
					},
				}, nil)
				providerConfig := oidc.ProviderConfig{AuthURL: "https://test-issuer.com/authorize"}
				mocks.mockOIDC.EXPECT().NewProvider(gomock.Any(), "https://test-issuer.com").Return(providerConfig.NewProvider(context.Background()), nil)
			},
			expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"https://test-issuer.com/authorize?access_type=offline&client_id=test-client-id&code_challenge=challenge&code_challenge_method=S256&redirect_uri=%2Fapi%2Fv2%2Fsso%2Fslug%2Flogin%2Fapi%2Fv2%2Fsso%2Ftest-provider%2Fcallback&response_mode=form_post&response_type=code&scope=openid+profile+email&state=state"}, "Set-Cookie": []string{"pkce=pkce; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT; HttpOnly; SameSite=None", "state=state; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT; HttpOnly; SameSite=None"}},
			},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			mocks := &mock{
				mockDatabase: mocks.NewMockDatabase(ctrl),
				mockOIDC:     oidcmock.NewMockService(ctrl),
			}

			request := testCase.buildRequest()
			testCase.setupMocks(t, mocks)

			resource := v2auth.NewManagementResource(config.Configuration{}, mocks.mockDatabase, auth.Authorizer{}, nil, nil, nil, nil)
			resource.OIDC = mocks.mockOIDC

			response := httptest.NewRecorder()

			router := mux.NewRouter()
			router.HandleFunc(fmt.Sprintf("/api/v2/sso/{%s}/login", api.URIPathVariableSSOProviderSlug), resource.SSOLoginHandler).Methods(request.Method)
			router.ServeHTTP(response, request)

			status, header, _ := test.ProcessResponse(t, response)

			// Cookies are regenerated in every response therefore the
			// the cookie attributes needed to be overwritten.
			header = test.ModifyCookieAttribute(header, "Expires", "Thu, 01 Jan 1970 00:00:00 GMT")
			header = test.ModifyCookieAttribute(header, "state", "state")
			header = test.ModifyCookieAttribute(header, "pkce", "pkce")

			// Normalize the generated query parameters while retaining the authorization URL
			location, err := url.Parse(header.Get("Location"))
			require.NoError(t, err)

			query := location.Query()

			for name, value := range map[string]string{"code_challenge": "challenge", "state": "state"} {
				if query.Has(name) {
					query.Set(name, value)
					location.RawQuery = query.Encode()
					header.Set("Location", location.String())
				}
			}

			assert.Equal(t, testCase.expected.responseCode, status)
			assert.Equal(t, testCase.expected.responseHeader, header)
		})
	}
}

func TestManagementResource_OIDCCallbackHandler(t *testing.T) {
	t.Parallel()

	type mock struct {
		mockDatabase *mocks.MockDatabase
		mockOIDC     *oidcmock.MockService
	}
	type expected struct {
		responseCode   int
		responseHeader http.Header
	}
	type testData struct {
		name         string
		buildRequest func() *http.Request
		setupMocks   func(t *testing.T, mock *mock)
		expected     expected
	}
	tt := []testData{
		{
			name: "Error: No OIDC Provider, Redirect to Login - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/callback",
					},
					Method: http.MethodGet,
				}

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
					OIDCProvider: nil,
				}, nil)
			},
			expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"/api/v2/sso/slug/callback/ui/login?error=Your+SSO+connection+failed+due+to+misconfiguration%2C+please+contact+your+Administrator"}, "Set-Cookie": []string{"state=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT", "pkce=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT"}},
			},
		},
		{
			name: "Error: Empty Authorization Code, Redirect to Login - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/callback",
					},
					Method: http.MethodGet,
				}

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
					OIDCProvider: &model.OIDCProvider{
						Issuer:   "https://test-issuer.com",
						ClientID: "test-client-id",
					},
				}, nil)
			},
			expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"/api/v2/sso/slug/callback/ui/login?error=Invalid+SSO+Provider+response%3A+%60code%60+parameter+is+missing"}, "Set-Cookie": []string{"state=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT", "pkce=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT"}},
			},
		},
		{
			name: "Error: Empty State, Redirect to Login - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/callback",
					},
					Method: http.MethodGet,
					Form:   url.Values{},
				}

				request.Form.Add("code", "test")

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
					OIDCProvider: &model.OIDCProvider{
						Issuer:   "https://test-issuer.com",
						ClientID: "test-client-id",
					},
				}, nil)
			},
			expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"/api/v2/sso/slug/callback/ui/login?error=Invalid+SSO+Provider+response%3A+%60state%60+parameter+is+missing"}, "Set-Cookie": []string{"state=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT", "pkce=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT"}},
			},
		},
		{
			name: "Error: Auth PKCE Cookie ErrNoCookie, Redirect to Login - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/callback",
					},
					Method: http.MethodGet,
					Form:   url.Values{},
				}

				request.Form.Add("code", "test")
				request.Form.Add("state", "test")

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
					OIDCProvider: &model.OIDCProvider{
						Issuer:   "https://test-issuer.com",
						ClientID: "test-client-id",
					},
				}, nil)
			},
			expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"/api/v2/sso/slug/callback/ui/login?error=Invalid+request%3A+%60pkce%60+is+missing"}, "Set-Cookie": []string{"state=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT", "pkce=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT"}},
			},
		},
		{
			name: "Error: Auth State Cookie ErrNoCookie, Redirect to Login - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/callback",
					},
					Method: http.MethodGet,
					Form:   url.Values{},
					Header: http.Header{},
				}

				request.Form.Add("code", "test")
				request.Form.Add("state", "test")

				pkceCookie := &http.Cookie{
					Name:     api.AuthPKCECookieName,
					Value:    "valid-pkce",
					Path:     "/",
					Secure:   true,
					HttpOnly: true,
				}
				request.AddCookie(pkceCookie)

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
					OIDCProvider: &model.OIDCProvider{
						Issuer:   "https://test-issuer.com",
						ClientID: "test-client-id",
					},
				}, nil)
			},
			expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"/api/v2/sso/slug/callback/ui/login?error=Invalid+request%3A+%60state%60+is+missing"}, "Set-Cookie": []string{"state=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT", "pkce=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT"}},
			},
		},
		{
			name: "Error: State Mismatch, Redirect to Login - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/callback",
					},
					Method: http.MethodGet,
					Form:   url.Values{},
					Header: http.Header{},
				}

				request.Form.Add("code", "test")
				request.Form.Add("state", "test")

				pkceCookie := &http.Cookie{
					Name:     api.AuthPKCECookieName,
					Value:    "valid-pkce",
					Path:     "/",
					Secure:   true,
					HttpOnly: true,
				}
				request.AddCookie(pkceCookie)

				stateCookie := &http.Cookie{
					Name:     api.AuthStateCookieName,
					Value:    "state",
					Path:     "/",
					Secure:   true,
					HttpOnly: true,
				}
				request.AddCookie(stateCookie)

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
					OIDCProvider: &model.OIDCProvider{
						Issuer:   "https://test-issuer.com",
						ClientID: "test-client-id",
					},
				}, nil)
			},
			expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"/api/v2/sso/slug/callback/ui/login?error=Invalid%3A+%60state%60+do+not+match"}, "Set-Cookie": []string{"state=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT", "pkce=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT"}},
			},
		},
		{
			name: "Error: oidc.NewProvider Error, Redirect to Login - Found",
			buildRequest: func() *http.Request {
				request := http.Request{
					URL: &url.URL{
						Path: "/api/v2/sso/slug/callback",
					},
					Method: http.MethodGet,
					Form:   url.Values{},
					Header: http.Header{},
				}

				request.Form.Add("code", "test")
				request.Form.Add("state", "state")

				pkceCookie := &http.Cookie{
					Name:     api.AuthPKCECookieName,
					Value:    "valid-pkce",
					Path:     "/",
					Secure:   true,
					HttpOnly: true,
				}
				request.AddCookie(pkceCookie)

				stateCookie := &http.Cookie{
					Name:     api.AuthStateCookieName,
					Value:    "state",
					Path:     "/",
					Secure:   true,
					HttpOnly: true,
				}
				request.AddCookie(stateCookie)

				bhContext := &bhctx.Context{
					Host: request.URL,
				}

				return request.WithContext(context.WithValue(context.Background(), bhctx.ValueKey, bhContext))
			},
			setupMocks: func(t *testing.T, mocks *mock) {
				mocks.mockDatabase.EXPECT().GetSSOProviderBySlug(gomock.Any(), "slug").Return(model.SSOProvider{
					Name: "Test Provider",
					Type: model.SessionAuthProviderOIDC,
					Slug: "test-provider",
					Config: model.SSOProviderConfig{
						AutoProvision: model.SSOProviderAutoProvisionConfig{
							Enabled:       true,
							RoleProvision: true,
							DefaultRoleId: 1,
						},
					},
					Serial: model.Serial{
						ID: 1,
					},
					OIDCProvider: &model.OIDCProvider{
						Issuer:   "https://test-issuer.com",
						ClientID: "test-client-id",
					},
				}, nil)
				mocks.mockOIDC.EXPECT().NewProvider(gomock.Any(), "https://test-issuer.com").Return(&oidc.Provider{}, errors.New("error"))
			},
			expected: expected{
				responseCode:   http.StatusFound,
				responseHeader: http.Header{"Location": []string{"/api/v2/sso/slug/callback/ui/login?error=Your+SSO+connection+failed+due+to+misconfiguration%2C+please+contact+your+Administrator"}, "Set-Cookie": []string{"state=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT", "pkce=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT"}},
			},
		},
	}

	for _, testCase := range tt {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			mocks := &mock{
				mockDatabase: mocks.NewMockDatabase(ctrl),
				mockOIDC:     oidcmock.NewMockService(ctrl),
			}

			request := testCase.buildRequest()
			testCase.setupMocks(t, mocks)

			resource := v2auth.NewManagementResource(config.Configuration{}, mocks.mockDatabase, auth.Authorizer{}, nil, nil, nil, nil)
			resource.OIDC = mocks.mockOIDC
			response := httptest.NewRecorder()

			router := mux.NewRouter()
			router.HandleFunc(fmt.Sprintf("/api/v2/sso/{%s}/callback", api.URIPathVariableSSOProviderSlug), http.HandlerFunc(resource.SSOCallbackHandler)).Methods(request.Method)
			router.ServeHTTP(response, request)

			status, header, _ := test.ProcessResponse(t, response)

			updatedHeader := test.ModifyCookieAttribute(header, "Expires", "Thu, 01 Jan 1970 00:00:00 GMT")

			assert.Equal(t, testCase.expected.responseCode, status)
			assert.Equal(t, testCase.expected.responseHeader, updatedHeader)
		})
	}
}

func TestManagementResource_OIDCRequiresHTTPS(t *testing.T) {
	const (
		issuer        = "https://idp.example"
		clientID      = "test-client"
		userEmail     = "user@example.com"
		discoveryPath = "/.well-known/openid-configuration"
		authorizePath = "/authorize"
		tokenPath     = "/token"
		tokenRedirect = "/token/redirected"
		keysPath      = "/keys"
		issuerError   = "Your SSO provider's issuer URL must be a valid HTTPS URL. Ask your administrator to update it"
		// signInError is the fixed message the callback shows so internal failure details are never reflected to the caller
		signInError = "SSO sign-in failed. Please contact your administrator."
		// idpPublicAddress is the public IP the issuer's hostname resolves to, so the destination policy allows it
		idpPublicAddress = "93.184.216.34"
	)

	var provisionedRole = model.Role{Name: "Viewer", Serial: model.Serial{ID: 1}}

	signingKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	// Give the local IdP a certificate for the issuer's hostname so TLS verification runs as it does in production
	idpCertificateTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"idp.example"},
	}
	idpCertificateDER, err := x509.CreateCertificate(rand.Reader, idpCertificateTemplate, idpCertificateTemplate, &signingKey.PublicKey, signingKey)
	require.NoError(t, err)

	idToken, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   issuer,
		"aud":   clientID,
		"sub":   "test-user",
		"email": userEmail,
		"exp":   time.Now().Add(time.Hour).Unix(),
	}).SignedString(signingKey)
	require.NoError(t, err)

	invalidIDToken := idToken[:strings.LastIndex(idToken, ".")+1] + "AA"

	missingSubjectIDToken, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   issuer,
		"aud":   clientID,
		"email": userEmail,
		"exp":   time.Now().Add(time.Hour).Unix(),
	}).SignedString(signingKey)
	require.NoError(t, err)

	emptySubjectIDToken, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   issuer,
		"aud":   clientID,
		"sub":   "",
		"email": userEmail,
		"exp":   time.Now().Add(time.Hour).Unix(),
	}).SignedString(signingKey)
	require.NoError(t, err)

	missingIssuerIDToken, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"aud":   clientID,
		"sub":   "test-user",
		"email": userEmail,
		"exp":   time.Now().Add(time.Hour).Unix(),
	}).SignedString(signingKey)
	require.NoError(t, err)

	emptyIssuerIDToken, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   "",
		"aud":   clientID,
		"sub":   "test-user",
		"email": userEmail,
		"exp":   time.Now().Add(time.Hour).Unix(),
	}).SignedString(signingKey)
	require.NoError(t, err)

	tests := []struct {
		name             string
		handler          func(v2auth.ManagementResource, http.ResponseWriter, *http.Request, model.SSOProvider)
		httpIssuer       bool
		httpEndpoint     string
		redirectPath     string
		redirectLocation string
		invalidSignature bool
		responseIDToken  string
		expectedRequests []string
		expectedError    string
		expectedLog      string
		lookupError      error
		otherProvider    bool
		disabled         bool
		storedSubject    string
		storedRole       bool
		updateError      error
		provisionRole    bool
	}{
		{
			name:          "login rejects stored HTTP issuer",
			handler:       v2auth.ManagementResource.OIDCLoginHandler,
			httpIssuer:    true,
			expectedError: issuerError,
		},
		{
			name:          "callback rejects stored HTTP issuer",
			handler:       v2auth.ManagementResource.OIDCCallbackHandler,
			httpIssuer:    true,
			expectedError: issuerError,
		},
		{
			name:             "login rejects HTTP authorization endpoint",
			handler:          v2auth.ManagementResource.OIDCLoginHandler,
			httpEndpoint:     authorizePath,
			expectedRequests: []string{discoveryPath},
			expectedError:    "authorization endpoint must be a valid HTTPS URL",
		},
		{
			name:             "callback rejects HTTP token endpoint",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			httpEndpoint:     tokenPath,
			expectedRequests: []string{discoveryPath},
			expectedError:    signInError,
			expectedLog:      "invalid OIDC token URL: URL must use HTTPS",
		},
		{
			name:             "callback rejects HTTP signing-key endpoint",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			httpEndpoint:     keysPath,
			expectedRequests: []string{discoveryPath},
			expectedError:    signInError,
			expectedLog:      "invalid OIDC signing-key URL: URL must use HTTPS",
		},
		{
			name:             "discovery rejects HTTP redirect",
			handler:          v2auth.ManagementResource.OIDCLoginHandler,
			redirectPath:     discoveryPath,
			redirectLocation: "http://idp.example/discovery",
			expectedRequests: []string{discoveryPath},
			expectedError:    "Your SSO connection failed due to misconfiguration",
		},
		{
			name:             "token exchange rejects HTTP redirect",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			redirectPath:     tokenPath,
			redirectLocation: "http://idp.example" + tokenRedirect,
			expectedRequests: []string{discoveryPath, tokenPath},
			expectedError:    signInError,
			expectedLog:      `Post "http://idp.example/token/redirected": URL must use HTTPS`,
		},
		{
			name:             "signing-key retrieval rejects HTTP redirect",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			redirectPath:     keysPath,
			redirectLocation: "http://idp.example/keys/redirected",
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
			expectedLog:      `Get "http://idp.example/keys/redirected": URL must use HTTPS`,
		},
		{
			name:             "invalid signature prevents session creation",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			invalidSignature: true,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
			expectedLog:      "failed to verify signature",
		},
		{
			name:             "callback rejects an id token without a subject",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			responseIDToken:  missingSubjectIDToken,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
			expectedLog:      "id token is missing a subject",
		},
		{
			name:             "callback rejects an id token with an empty subject",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			responseIDToken:  emptySubjectIDToken,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
			expectedLog:      "id token is missing a subject",
		},
		{
			name:             "callback rejects an id token with a subject but without an issuer",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			responseIDToken:  missingIssuerIDToken,
			expectedRequests: []string{discoveryPath, tokenPath},
			expectedError:    signInError,
			expectedLog:      "id token issued by a different provider",
		},
		{
			name:             "callback rejects an id token with a subject but an empty issuer",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			responseIDToken:  emptyIssuerIDToken,
			expectedRequests: []string{discoveryPath, tokenPath},
			expectedError:    signInError,
			expectedLog:      "id token issued by a different provider",
		},
		{
			name:             "valid HTTPS callback reaches session creation",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
		},
		{
			name:             "token exchange follows HTTPS redirect",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			redirectPath:     tokenPath,
			redirectLocation: issuer + tokenRedirect,
			expectedRequests: []string{discoveryPath, tokenPath, tokenRedirect, keysPath},
		},
		{
			name:             "callback for a bound user with the same subject reaches session creation without an update",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			storedSubject:    "test-user",
		},
		{
			name:             "callback for a bound user with a different subject is rejected and audited",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			storedSubject:    "other-user",
		},
		{
			name:             "callback for an unbound user binds the verified identity",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
		},
		{
			name:             "callback whose user update fails is rejected and audited",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			updateError:      errors.New("database unavailable"),
		},
		{
			name:             "callback for an unknown user is left to session creation",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			lookupError:      database.ErrNotFound,
		},
		{
			name:             "callback for an unknown user with auto provisioning creates a bound user",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			lookupError:      database.ErrNotFound,
			provisionRole:    true,
		},
		{
			name:             "callback for a user of another provider is left to session creation",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			otherProvider:    true,
		},
		{
			name:             "callback for a disabled user is left to session creation without an update",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			disabled:         true,
		},
		{
			name:             "callback with role provisioning updates the role and binds the identity",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			provisionRole:    true,
		},
		{
			name:             "callback with role provisioning for a bound user that already has the role skips the update",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			storedSubject:    "test-user",
			storedRole:       true,
			provisionRole:    true,
		},
		{
			name:             "callback with role provisioning for a bound user with a different subject is rejected before any update",
			handler:          v2auth.ManagementResource.OIDCCallbackHandler,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			storedSubject:    "other-user",
			provisionRole:    true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var (
				requestsLock sync.Mutex
				requests     []string
				logBuffer    bytes.Buffer
				provider     = model.SSOProvider{OIDCProvider: &model.OIDCProvider{Issuer: issuer, ClientID: clientID}}
				ctrl         = gomock.NewController(t)
			)

			if testCase.httpIssuer {
				provider.OIDCProvider.Issuer = "http://idp.example"
			}

			endpointURL := func(path string) string {
				if testCase.httpEndpoint == path {
					return "http://idp.example" + path
				}
				return issuer + path
			}

			idp := httptest.NewUnstartedServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
				var body any

				requestsLock.Lock()
				requests = append(requests, request.URL.Path)
				requestsLock.Unlock()

				if request.URL.Path == testCase.redirectPath {
					response.Header().Set("Location", testCase.redirectLocation)
					response.WriteHeader(http.StatusTemporaryRedirect)
					return
				}

				switch request.URL.Path {
				case discoveryPath:
					body = oidc.ProviderConfig{
						IssuerURL: issuer,
						AuthURL:   endpointURL(authorizePath),
						TokenURL:  endpointURL(tokenPath),
						JWKSURL:   endpointURL(keysPath),
					}
				case tokenPath, tokenRedirect:
					if request.Method != http.MethodPost {
						t.Errorf("unexpected token request method: %s", request.Method)
						response.WriteHeader(http.StatusMethodNotAllowed)
						return
					}

					responseIDToken := idToken
					if testCase.invalidSignature {
						responseIDToken = invalidIDToken
					} else if testCase.responseIDToken != "" {
						responseIDToken = testCase.responseIDToken
					}

					body = map[string]string{"access_token": "test-access-token", "id_token": responseIDToken}
				case keysPath:
					body = map[string]any{"keys": []map[string]string{{
						"kty": "RSA",
						"n":   base64.RawURLEncoding.EncodeToString(signingKey.N.Bytes()),
						"e":   "AQAB",
					}}}
				default:
					t.Errorf("unexpected OIDC request to %s", request.URL)
					response.WriteHeader(http.StatusNotFound)
					return
				}

				response.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(response).Encode(body); err != nil {
					t.Errorf("encode IdP response: %v", err)
				}
			}))
			idp.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{idpCertificateDER}, PrivateKey: signingKey}}}
			idp.StartTLS()
			t.Cleanup(idp.Close)

			// Trust the local IdP's certificate and route the issuer's public address to it, so requests pass through the real OIDC destination policy
			baseTransport := idp.Client().Transport.(*http.Transport).Clone()
			baseTransport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				if address != net.JoinHostPort(idpPublicAddress, "443") {
					return nil, fmt.Errorf("unexpected dial to %s", address)
				}

				return (&net.Dialer{}).DialContext(ctx, network, idp.Listener.Addr().String())
			}

			lookupIP := func(_ context.Context, _, host string) ([]netip.Addr, error) {
				if host != "idp.example" {
					return nil, fmt.Errorf("unexpected DNS lookup for %s", host)
				}

				return []netip.Addr{netip.MustParseAddr(idpPublicAddress)}, nil
			}

			var (
				mockDatabase      = mocks.NewMockDatabase(ctrl)
				mockAuthenticator = apimocks.NewMockAuthenticator(ctrl)
				user              = model.User{PrincipalName: userEmail, SSOProviderID: null.Int32From(provider.ID), IsDisabled: testCase.disabled}
				expectedUser      model.User
			)

			if testCase.otherProvider {
				user.SSOProviderID = null.Int32From(provider.ID + 1)
			}
			if testCase.storedSubject != "" {
				user.OIDCIssuer = null.StringFrom(issuer)
				user.OIDCSubject = null.StringFrom(testCase.storedSubject)
			}
			if testCase.storedRole {
				user.Roles = model.Roles{provisionedRole}
			}
			if testCase.provisionRole {
				provider.Config.AutoProvision = model.SSOProviderAutoProvisionConfig{
					Enabled:       true,
					DefaultRoleId: provisionedRole.ID,
					RoleProvision: true,
				}
			}

			// The user the callback is expected to save: the verified identity bound and the provisioned role applied
			expectedUser = user
			expectedUser.OIDCIssuer = null.StringFrom(issuer)
			expectedUser.OIDCSubject = null.StringFrom("test-user")
			if testCase.provisionRole {
				expectedUser.Roles = model.Roles{provisionedRole}
				// ETAC is off in the default dogtags service, so a role change grants access to all environments
				expectedUser.AllEnvironments = true
			}

			if testCase.expectedError == "" {
				if testCase.provisionRole {
					mockDatabase.EXPECT().GetAllRoles(gomock.Any(), "", model.SQLFilter{}).Return(model.Roles{provisionedRole}, nil)
				}
				mockDatabase.EXPECT().LookupUser(gomock.Any(), userEmail).Return(user, testCase.lookupError)

				switch {
				case testCase.lookupError != nil && testCase.provisionRole:
					mockDatabase.EXPECT().CreateUser(gomock.Any(), gomock.Cond(func(createdUser model.User) bool {
						return createdUser.OIDCIssuer == null.StringFrom(issuer) && createdUser.OIDCSubject == null.StringFrom("test-user") && createdUser.Roles.Has(provisionedRole)
					})).Return(model.User{}, nil)
					mockAuthenticator.EXPECT().CreateSSOSession(gomock.Any(), gomock.Any(), userEmail, provider)
				case testCase.lookupError != nil || testCase.otherProvider || testCase.disabled:
					mockAuthenticator.EXPECT().CreateSSOSession(gomock.Any(), gomock.Any(), userEmail, provider)
				case testCase.storedSubject != "" && testCase.storedSubject != "test-user":
					mockAuthenticator.EXPECT().RejectSSOLogin(gomock.Any(), gomock.Any(), userEmail, user, provider, api.ErrOIDCIdentityMismatch)
				case testCase.storedSubject == "test-user" && (!testCase.provisionRole || testCase.storedRole):
					mockAuthenticator.EXPECT().CreateSSOSession(gomock.Any(), gomock.Any(), userEmail, provider)
				default:
					mockDatabase.EXPECT().UpdateUser(gomock.Any(), expectedUser).Return(testCase.updateError)
					if testCase.updateError != nil {
						mockAuthenticator.EXPECT().RejectSSOLogin(gomock.Any(), gomock.Any(), userEmail, expectedUser, provider, gomock.Cond(func(reason error) bool {
							return errors.Is(reason, testCase.updateError)
						}))
					} else {
						mockAuthenticator.EXPECT().CreateSSOSession(gomock.Any(), gomock.Any(), userEmail, provider)
					}
				}
			}

			resource := v2auth.NewManagementResource(config.Configuration{}, mockDatabase, auth.Authorizer{}, mockAuthenticator, nil, dogtags.NewDefaultService(), nil)
			resource.OIDC = oidcservice.NewClient(baseTransport, lookupIP)
			request := httptest.NewRequest(http.MethodGet, "https://bloodhound.example/sso?code=test&state=test", nil)
			request = request.WithContext(context.WithValue(request.Context(), bhctx.ValueKey, &bhctx.Context{Host: request.URL}))
			request.AddCookie(&http.Cookie{Name: api.AuthStateCookieName, Value: "test"})
			request.AddCookie(&http.Cookie{Name: api.AuthPKCECookieName, Value: "test"})
			response := httptest.NewRecorder()

			// Capture logs because the callback keeps failure details out of the redirect
			if testCase.expectedLog != "" {
				previousLogger := slog.Default()
				t.Cleanup(func() { slog.SetDefault(previousLogger) })
				slog.SetDefault(slog.New(slog.NewJSONHandler(&logBuffer, nil)))
			}

			testCase.handler(resource, response, request, provider)

			requestsLock.Lock()
			assert.Equal(t, testCase.expectedRequests, requests)
			requestsLock.Unlock()
			if testCase.expectedError != "" {
				assert.Equal(t, http.StatusFound, response.Code)
				location, err := url.Parse(response.Header().Get("Location"))
				require.NoError(t, err)

				// A callback failure shows only the fixed message so internal details are never reflected
				if testCase.expectedLog != "" {
					assert.Equal(t, testCase.expectedError, location.Query().Get("error"))
				} else {
					assert.Contains(t, location.Query().Get("error"), testCase.expectedError)
				}
			}

			if testCase.expectedLog != "" {
				var loggedErrors []string

				for _, line := range strings.Split(strings.TrimSpace(logBuffer.String()), "\n") {
					var record map[string]any

					require.NoError(t, json.Unmarshal([]byte(line), &record))
					if loggedError, ok := record["err"].(string); ok {
						loggedErrors = append(loggedErrors, loggedError)
					}
				}

				assert.Contains(t, strings.Join(loggedErrors, "\n"), testCase.expectedLog)
			}
		})
	}
}
