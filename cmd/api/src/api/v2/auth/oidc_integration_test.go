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

//go:build integration

package auth_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v4"
	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	v2auth "github.com/specterops/bloodhound/cmd/api/src/api/v2/auth"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	dbmocks "github.com/specterops/bloodhound/cmd/api/src/database/mocks"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	oidcservice "github.com/specterops/bloodhound/cmd/api/src/services/oidc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestManagementResource_OIDCOutboundPolicy(t *testing.T) {
	const (
		bloodhoundURL  = "https://bloodhound.example"
		loginPath      = "/api/v2/sso/example/login"
		callbackPath   = "/api/v2/sso/example/callback"
		endpointOrigin = "https://example.com"
		issuer         = endpointOrigin + ":443/tenant/"
		googleIssuer   = "https://accounts.google.com"
		signingKeysURL = "https://keys.example.com/keys?tenant=example"
		deniedIssuer   = "https://restricted.example"
		deniedLiteral  = "https://[::ffff:127.0.0.1]"
		clientID       = "test-client"
		userEmail      = "user@example.com"
		wellKnownPath  = "/.well-known/openid-configuration"
		discoveryPath  = "/tenant" + wellKnownPath
		authorizePath  = "/authorize"
		tokenPath      = "/token"
		tokenRedirect  = "/token/redirected"
		keysPath       = "/keys"
		issuerError    = "Your SSO provider's issuer URL must be a valid HTTPS URL. Ask your administrator to update it"
		signInError    = "SSO sign-in failed. Please contact your administrator."
		discoveryError = "Your SSO connection failed due to misconfiguration, please contact your Administrator"
		signingKeyBody = "SYNTHETIC_JWKS_BODY"
		tokenStatusLog = "token exchange: token endpoint returned HTTP Status Code 400"
		bodyLimit      = 1 << 20
	)

	signingKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	signIDToken := func(issuerClaim string) string {
		token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss":   issuerClaim,
			"aud":   clientID,
			"sub":   "test-user",
			"email": userEmail,
			"exp":   time.Now().Add(time.Hour).Unix(),
		}).SignedString(signingKey)
		require.NoError(t, err)

		return token
	}

	var (
		idToken           = signIDToken(issuer)
		invalidIDToken    = idToken[:strings.LastIndex(idToken, ".")+1] + "AA"
		legacyGoogleToken = signIDToken("accounts.google.com")
	)

	tests := []struct {
		name               string
		loginOnly          bool
		httpIssuer         bool
		endpointPath       string
		endpointOverride   string
		deniedIssuer       bool
		metadataIssuer     string
		legacyGoogleIssuer bool
		tokenStatus        int
		tokenContentType   string
		tokenErrorBody     string
		expectedDiagnostic string
		redirectPath       string
		redirectLocation   string
		invalidSignature   bool
		nullTokenResponse  bool
		signingKeyStatus   int
		responseSizePath   string
		responseSize       int
		startSignIn        bool
		expectedRequests   []string
		expectedError      string
	}{
		{
			name:          "login rejects stored HTTP issuer",
			loginOnly:     true,
			httpIssuer:    true,
			expectedError: issuerError,
		},
		{
			name:          "callback rejects stored HTTP issuer",
			httpIssuer:    true,
			expectedError: issuerError,
		},
		{
			name:             "login rejects HTTP authorization endpoint",
			loginOnly:        true,
			endpointPath:     authorizePath,
			endpointOverride: "http://example.com" + authorizePath,
			expectedRequests: []string{discoveryPath},
			expectedError:    "Your SSO provider's authorization endpoint must be a valid HTTPS URL. Ask your administrator to update the provider configuration.",
		},
		{
			name:             "callback rejects HTTP token endpoint",
			endpointPath:     tokenPath,
			endpointOverride: "http://example.com" + tokenPath,
			expectedRequests: []string{discoveryPath},
			expectedError:    signInError,
		},
		{
			name:             "callback rejects HTTP signing-key endpoint",
			endpointPath:     keysPath,
			endpointOverride: "http://example.com" + keysPath,
			expectedRequests: []string{discoveryPath},
			expectedError:    signInError,
		},
		{
			name:             "discovery rejects HTTP redirect",
			loginOnly:        true,
			redirectPath:     discoveryPath,
			redirectLocation: "http://idp.example/discovery",
			expectedRequests: []string{discoveryPath},
			expectedError:    discoveryError,
		},
		{
			name:             "token exchange rejects HTTP redirect",
			redirectPath:     tokenPath,
			redirectLocation: "http://idp.example" + tokenRedirect,
			expectedRequests: []string{discoveryPath, tokenPath},
			expectedError:    signInError,
		},
		{
			name:             "signing-key retrieval rejects HTTP redirect",
			redirectPath:     keysPath,
			redirectLocation: "http://idp.example/keys/redirected",
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
		},
		{
			name:             "authorization endpoint rejects an empty fragment",
			loginOnly:        true,
			endpointPath:     authorizePath,
			endpointOverride: endpointOrigin + authorizePath + "#",
			expectedRequests: []string{discoveryPath},
			expectedError:    "Your SSO provider's authorization endpoint must be a valid HTTPS URL. Ask your administrator to update the provider configuration.",
		},
		{
			name:             "token endpoint rejects a fragment",
			endpointPath:     tokenPath,
			endpointOverride: endpointOrigin + tokenPath + "#fragment",
			expectedRequests: []string{discoveryPath},
			expectedError:    signInError,
		},
		{
			name:             "discovery issuer must match the configured trailing slash",
			loginOnly:        true,
			metadataIssuer:   strings.TrimSuffix(issuer, "/"),
			expectedRequests: []string{discoveryPath},
			expectedError:    discoveryError,
		},
		{
			name:               "Google HTTPS provider accepts a schemeless Google token issuer",
			legacyGoogleIssuer: true,
			expectedRequests:   []string{wellKnownPath, tokenPath, keysPath},
		},
		{
			name:               "Google HTTPS provider rejects a schemeless discovery issuer",
			loginOnly:          true,
			legacyGoogleIssuer: true,
			metadataIssuer:     "accounts.google.com",
			expectedRequests:   []string{wellKnownPath},
			expectedError:      discoveryError,
		},
		{
			name:             "token endpoint error status fails even with a valid token body",
			tokenStatus:      http.StatusBadRequest,
			expectedRequests: []string{discoveryPath, tokenPath},
			expectedError:    signInError,
		},
		{
			name:               "token exchange logs invalid_grant from JSON",
			tokenStatus:        http.StatusBadRequest,
			tokenErrorBody:     `{"error":"invalid_grant","error_description":"PRIVATE_PROVIDER_DETAIL","error_uri":"https://idp.example/PRIVATE_PROVIDER_DETAIL"}`,
			expectedDiagnostic: tokenStatusLog + ": invalid_grant",
			expectedRequests:   []string{discoveryPath, tokenPath},
			expectedError:      signInError,
		},
		{
			name:               "token exchange logs invalid_client from a form",
			tokenStatus:        http.StatusBadRequest,
			tokenContentType:   "application/x-www-form-urlencoded; charset=utf-8",
			tokenErrorBody:     "error=invalid_client&error_description=PRIVATE_PROVIDER_DETAIL",
			expectedDiagnostic: tokenStatusLog + ": invalid_client",
			expectedRequests:   []string{discoveryPath, tokenPath},
			expectedError:      signInError,
		},
		{
			name:               "token exchange omits unknown provider error codes",
			tokenStatus:        http.StatusBadRequest,
			tokenErrorBody:     `{"error":"PRIVATE_PROVIDER_DETAIL"}`,
			expectedDiagnostic: tokenStatusLog,
			expectedRequests:   []string{discoveryPath, tokenPath},
			expectedError:      signInError,
		},
		{
			name:               "token exchange omits errors from malformed responses",
			tokenStatus:        http.StatusBadRequest,
			tokenErrorBody:     `{"error":"invalid_grant"}PRIVATE_PROVIDER_DETAIL`,
			expectedDiagnostic: tokenStatusLog,
			expectedRequests:   []string{discoveryPath, tokenPath},
			expectedError:      signInError,
		},
		{
			name:               "token exchange omits errors from oversized responses",
			tokenStatus:        http.StatusBadRequest,
			tokenErrorBody:     `{"error":"invalid_grant"}` + strings.Repeat(" ", bodyLimit),
			expectedDiagnostic: tokenStatusLog,
			expectedRequests:   []string{discoveryPath, tokenPath},
			expectedError:      signInError,
		},
		{
			name:             "key retrieval requires a certificate for the advertised hostname",
			endpointPath:     keysPath,
			endpointOverride: "https://uncovered.example/keys",
			expectedRequests: []string{discoveryPath, tokenPath},
			expectedError:    signInError,
		},
		{
			name:             "invalid signature prevents session creation",
			invalidSignature: true,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
		},
		{
			name:              "null token response fails sign-in",
			nullTokenResponse: true,
			expectedRequests:  []string{discoveryPath, tokenPath},
			expectedError:     signInError,
		},
		{
			name:             "signing-key HTTP failure hides the response body",
			signingKeyStatus: http.StatusBadGateway,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
		},
		{
			name:             "signing-key parse failure hides the response body",
			signingKeyStatus: http.StatusOK,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
		},
		{
			name:             "discovery rejects a response over the size limit",
			loginOnly:        true,
			responseSizePath: discoveryPath,
			responseSize:     bodyLimit + 1,
			expectedRequests: []string{discoveryPath},
			expectedError:    discoveryError,
		},
		{
			name:             "token exchange rejects a response over the size limit",
			responseSizePath: tokenPath,
			responseSize:     bodyLimit + 1,
			expectedRequests: []string{discoveryPath, tokenPath},
			expectedError:    signInError,
		},
		{
			name:             "signing-key retrieval rejects a response over the size limit",
			responseSizePath: keysPath,
			responseSize:     bodyLimit + 1,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
		},
		{
			name:             "signing-key retrieval accepts a response at the size limit",
			responseSizePath: keysPath,
			responseSize:     bodyLimit,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
		},
		{
			name:             "approved HTTPS IdP sign-in issues a session with a fragment in jwks_uri",
			startSignIn:      true,
			endpointPath:     keysPath,
			endpointOverride: signingKeysURL + "#current",
			expectedRequests: []string{discoveryPath, discoveryPath, tokenPath, keysPath},
		},
		{
			name:             "token exchange follows HTTPS redirect",
			redirectPath:     tokenPath,
			redirectLocation: endpointOrigin + tokenRedirect,
			expectedRequests: []string{discoveryPath, tokenPath, tokenRedirect, keysPath},
		},
		{
			name:          "discovery denies an issuer that resolves to loopback",
			loginOnly:     true,
			deniedIssuer:  true,
			expectedError: discoveryError,
		},
		{
			name:             "token exchange denies an endpoint that resolves to loopback",
			endpointPath:     tokenPath,
			endpointOverride: deniedIssuer + tokenPath,
			expectedRequests: []string{discoveryPath},
			expectedError:    signInError,
		},
		{
			name:             "signing-key retrieval denies an endpoint that resolves to loopback",
			endpointPath:     keysPath,
			endpointOverride: deniedIssuer + keysPath,
			expectedRequests: []string{discoveryPath, tokenPath},
			expectedError:    signInError,
		},
		{
			name:             "discovery denies an HTTPS redirect to a mapped loopback literal",
			loginOnly:        true,
			redirectPath:     discoveryPath,
			redirectLocation: deniedLiteral + discoveryPath,
			expectedRequests: []string{discoveryPath},
			expectedError:    discoveryError,
		},
		{
			name:             "token exchange denies an HTTPS redirect to loopback",
			redirectPath:     tokenPath,
			redirectLocation: deniedIssuer + tokenRedirect,
			expectedRequests: []string{discoveryPath, tokenPath},
			expectedError:    signInError,
		},
		{
			name:             "signing-key retrieval denies an HTTPS redirect to loopback",
			redirectPath:     keysPath,
			redirectLocation: deniedIssuer + keysPath,
			expectedRequests: []string{discoveryPath, tokenPath, keysPath},
			expectedError:    signInError,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var (
				requests        []string
				lookupHosts     []string
				dialAddresses   []string
				tokenForm       url.Values
				logBuffer       bytes.Buffer
				networkActivity sync.Mutex
				provider        = model.SSOProvider{
					Serial:       model.Serial{ID: 1},
					Slug:         "example",
					Type:         model.SessionAuthProviderOIDC,
					OIDCProvider: &model.OIDCProvider{Issuer: issuer, ClientID: clientID},
				}
				ctrl = gomock.NewController(t)
			)

			if testCase.httpIssuer {
				provider.OIDCProvider.Issuer = "http://example.com"
			} else if testCase.deniedIssuer {
				provider.OIDCProvider.Issuer = deniedIssuer
			} else if testCase.legacyGoogleIssuer {
				provider.OIDCProvider.Issuer = googleIssuer
			}

			metadataIssuer := provider.OIDCProvider.Issuer

			if testCase.metadataIssuer != "" {
				metadataIssuer = testCase.metadataIssuer
			}

			endpointURL := func(path string) string {
				if testCase.endpointPath == path {
					return testCase.endpointOverride
				}

				if path == keysPath {
					return signingKeysURL
				}

				return endpointOrigin + path + "?tenant=example"
			}

			idp := httptest.NewUnstartedServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
				networkActivity.Lock()
				requests = append(requests, request.URL.Path)
				networkActivity.Unlock()

				if request.URL.Path == testCase.redirectPath {
					response.Header().Set("Location", testCase.redirectLocation)
					response.WriteHeader(http.StatusTemporaryRedirect)
					return
				}

				var body any

				switch request.URL.Path {
				case discoveryPath, wellKnownPath:
					body = oidc.ProviderConfig{
						IssuerURL: metadataIssuer,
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
					if err := request.ParseForm(); err != nil {
						t.Errorf("parse token request: %v", err)
						response.WriteHeader(http.StatusBadRequest)

						return
					}
					networkActivity.Lock()
					tokenForm = request.PostForm
					networkActivity.Unlock()

					responseIDToken := idToken

					if testCase.invalidSignature {
						responseIDToken = invalidIDToken
					} else if testCase.legacyGoogleIssuer {
						responseIDToken = legacyGoogleToken
					}

					if !testCase.nullTokenResponse {
						body = map[string]string{"access_token": "test-access-token", "id_token": responseIDToken}
					}
				case keysPath:
					if testCase.startSignIn {
						assert.Equal(t, "/keys?tenant=example", request.RequestURI)
					}

					if testCase.signingKeyStatus != 0 {
						response.Header().Set("Content-Type", "application/json")
						response.WriteHeader(testCase.signingKeyStatus)

						if _, err := io.WriteString(response, signingKeyBody); err != nil {
							t.Errorf("write signing-key response: %v", err)
						}

						return
					}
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
				if request.URL.Path == tokenPath && testCase.tokenStatus != 0 {
					if testCase.tokenContentType != "" {
						response.Header().Set("Content-Type", testCase.tokenContentType)
					}

					response.WriteHeader(testCase.tokenStatus)

					if testCase.tokenErrorBody != "" {
						if _, err := io.WriteString(response, testCase.tokenErrorBody); err != nil {
							t.Errorf("write token error response: %v", err)
						}

						return
					}
				}

				if request.URL.Path == testCase.responseSizePath {
					encodedBody, err := json.Marshal(body)

					if err != nil {
						t.Errorf("encode IdP response: %v", err)
						response.WriteHeader(http.StatusInternalServerError)
						return
					}

					// Valid JSON with trailing whitespace still counts toward the body limit.
					if _, err := io.WriteString(response, string(encodedBody)+strings.Repeat(" ", testCase.responseSize-len(encodedBody))); err != nil {
						t.Errorf("write IdP response: %v", err)
					}

					return
				}

				if err := json.NewEncoder(response).Encode(body); err != nil {
					t.Errorf("encode IdP response: %v", err)
				}
			}))

			if testCase.legacyGoogleIssuer {
				// Give the local fixture a trusted certificate for the issuer used by go-oidc's exception.
				cert := &x509.Certificate{
					SerialNumber: big.NewInt(1),
					NotBefore:    time.Now().Add(-time.Hour),
					NotAfter:     time.Now().Add(time.Hour),
					DNSNames:     []string{"accounts.google.com", "example.com", "keys.example.com"},
				}

				der, err := x509.CreateCertificate(rand.Reader, cert, cert, &signingKey.PublicKey, signingKey)
				require.NoError(t, err)
				idp.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: signingKey}}}
			}

			idp.StartTLS()
			t.Cleanup(idp.Close)

			baseTransport := idp.Client().Transport.(*http.Transport).Clone()
			baseTransport.Proxy = func(*http.Request) (*url.URL, error) {
				return nil, errors.New("the OIDC transport must not use a proxy")
			}
			baseTransport.DialTLSContext = func(context.Context, string, string) (net.Conn, error) {
				return nil, errors.New("the OIDC transport must use the destination-checked dialer for HTTPS")
			}

			idpAddress := idp.Listener.Addr().String()
			const approvedAddress = "93.184.216.34:443"
			baseTransport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				networkActivity.Lock()
				dialAddresses = append(dialAddresses, address)
				networkActivity.Unlock()
				if address != approvedAddress {
					return nil, fmt.Errorf("unexpected dial to %s", address)
				}
				// Route the approved synthetic address to the fixture while retaining TLS hostname verification.
				return (&net.Dialer{}).DialContext(ctx, network, idpAddress)
			}
			lookupIP := func(_ context.Context, _, host string) ([]netip.Addr, error) {
				networkActivity.Lock()
				lookupHosts = append(lookupHosts, host)
				networkActivity.Unlock()

				switch host {
				case "example.com", "keys.example.com", "uncovered.example", "accounts.google.com", "idp.example":
					return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
				case "restricted.example":
					return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
				default:
					return nil, fmt.Errorf("unexpected DNS lookup for %s", host)
				}
			}

			mockDB := dbmocks.NewMockDatabase(ctrl)
			lookupCount := 1
			if testCase.startSignIn {
				lookupCount++
			}

			mockDB.EXPECT().GetSSOProviderBySlug(gomock.Any(), provider.Slug).Return(provider, nil).Times(lookupCount)
			cfg := config.Configuration{}

			if testCase.expectedError == "" {
				mockDB.EXPECT().CreateAuditLog(gomock.Any(), gomock.Any()).Times(2)
				// The callback looks up the user to bind the identity, then session creation looks the user up again
				mockDB.EXPECT().LookupUser(gomock.Any(), userEmail).Return(model.User{
					PrincipalName: userEmail,
					SSOProviderID: null.Int32From(provider.ID),
				}, nil).Times(2)

				// The first OIDC sign-in binds the token's issuer and subject to the user. Google's token uses a schemeless issuer
				expectedIssuer := issuer

				if testCase.legacyGoogleIssuer {
					expectedIssuer = "accounts.google.com"
				}

				mockDB.EXPECT().UpdateUser(gomock.Any(), gomock.Cond(func(updatedUser model.User) bool {
					return updatedUser.OIDCIssuer == null.StringFrom(expectedIssuer) && updatedUser.OIDCSubject == null.StringFrom("test-user")
				})).Return(nil)
				mockDB.EXPECT().GetConfigurationParameter(gomock.Any(), appcfg.SessionTTLHours).Return(appcfg.Parameter{}, nil).Times(2)
				mockDB.EXPECT().CreateUserSession(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, session model.UserSession) (model.UserSession, error) {
					assert.Equal(t, model.SessionAuthProviderOIDC, session.AuthProviderType)
					return session, nil
				})
			}

			resource := v2auth.NewManagementResource(cfg, mockDB, auth.Authorizer{}, api.NewAuthenticator(cfg, mockDB, nil), nil, nil, nil)
			resource.OIDC = oidcservice.NewClient(baseTransport, lookupIP)
			router := mux.NewRouter()
			ssoPath := "/api/v2/sso/{" + api.URIPathVariableSSOProviderSlug + "}"
			router.HandleFunc(ssoPath+"/login", resource.SSOLoginHandler).Methods(http.MethodGet)
			router.HandleFunc(ssoPath+"/callback", resource.SSOCallbackHandler).Methods(http.MethodPost)
			hostURL, err := url.Parse(bloodhoundURL)
			require.NoError(t, err)
			serve := func(request *http.Request) *httptest.ResponseRecorder {
				response := httptest.NewRecorder()
				ctx := context.WithValue(request.Context(), bhctx.ValueKey, &bhctx.Context{Host: hostURL})
				router.ServeHTTP(response, request.WithContext(ctx))
				return response
			}

			var (
				callbackForm  = url.Values{"code": {"test"}, "state": {"test"}}
				cookies       = []*http.Cookie{{Name: api.AuthStateCookieName, Value: "test"}, {Name: api.AuthPKCECookieName, Value: "test"}}
				pkceChallenge string
				response      *httptest.ResponseRecorder
			)

			if testCase.startSignIn {
				loginResponse := serve(httptest.NewRequest(http.MethodGet, bloodhoundURL+loginPath, nil))
				require.Equal(t, http.StatusFound, loginResponse.Code)
				authorizationURL, err := loginResponse.Result().Location()
				require.NoError(t, err)
				authorizationQuery := authorizationURL.Query()
				authorizationURL.RawQuery = ""
				require.Equal(t, endpointOrigin+authorizePath, authorizationURL.String())
				require.Equal(t, "example", authorizationQuery.Get("tenant"))
				require.NotEmpty(t, authorizationQuery.Get("state"))
				callbackForm.Set("state", authorizationQuery.Get("state"))
				pkceChallenge = authorizationQuery.Get("code_challenge")
				cookies = loginResponse.Result().Cookies()
			}

			if testCase.expectedDiagnostic != "" {
				previousLogger := slog.Default()
				t.Cleanup(func() { slog.SetDefault(previousLogger) })
				slog.SetDefault(slog.New(slog.NewJSONHandler(&logBuffer, nil)))
			}

			if testCase.loginOnly {
				response = serve(httptest.NewRequest(http.MethodGet, bloodhoundURL+loginPath, nil))
			} else {
				request := httptest.NewRequest(http.MethodPost, bloodhoundURL+callbackPath, strings.NewReader(callbackForm.Encode()))
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				for _, cookie := range cookies {
					request.AddCookie(cookie)
				}
				response = serve(request)
			}

			redirectURL, err := url.Parse(testCase.redirectLocation)
			require.NoError(t, err)

			networkActivity.Lock()
			assert.Equal(t, testCase.expectedRequests, requests)

			if redirectURL.Scheme == "http" {
				assert.NotContains(t, lookupHosts, redirectURL.Hostname(), "HTTP redirects must be rejected before DNS lookup")
			}

			if len(testCase.expectedRequests) == 0 {
				assert.Empty(t, dialAddresses)
			}

			for _, address := range dialAddresses {
				assert.Equal(t, approvedAddress, address)
			}

			if testCase.startSignIn {
				assert.Equal(t, bloodhoundURL+callbackPath, tokenForm.Get("redirect_uri"))
				assert.Equal(t, callbackForm.Get("code"), tokenForm.Get("code"))
				challenge := sha256.Sum256([]byte(tokenForm.Get("code_verifier")))
				assert.Equal(t, pkceChallenge, base64.RawURLEncoding.EncodeToString(challenge[:]))
			}

			networkActivity.Unlock()
			require.Equal(t, http.StatusFound, response.Code)
			location, err := response.Result().Location()
			require.NoError(t, err)

			if testCase.expectedError != "" {
				assert.Equal(t, testCase.expectedError, location.Query().Get("error"))
				if testCase.expectedDiagnostic != "" {
					assert.Contains(t, logBuffer.String(), `"err":"`+testCase.expectedDiagnostic+`"`)
					assert.NotContains(t, logBuffer.String(), "PRIVATE_PROVIDER_DETAIL")
					assert.NotContains(t, location.String(), "PRIVATE_PROVIDER_DETAIL")
					assert.NotContains(t, response.Body.String(), "PRIVATE_PROVIDER_DETAIL")
				}

				if testCase.signingKeyStatus != 0 {
					assert.NotContains(t, location.String(), signingKeyBody)
					assert.NotContains(t, response.Body.String(), signingKeyBody)
				}
			} else {
				assert.Equal(t, bloodhoundURL+"/ui", location.String())
				assert.True(t, slices.ContainsFunc(response.Result().Cookies(), func(cookie *http.Cookie) bool {
					return cookie.Name == api.AuthTokenCookieName && cookie.Value != "" && cookie.Secure
				}), "expected a secure session token cookie")
			}
		})
	}
}
