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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	oidcservice "github.com/specterops/bloodhound/cmd/api/src/services/oidc"
	"github.com/specterops/bloodhound/cmd/api/src/utils"
	"github.com/specterops/bloodhound/cmd/api/src/utils/validation"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	"github.com/specterops/bloodhound/packages/go/headers"
	"github.com/specterops/bloodhound/packages/go/mediatypes"
	"golang.org/x/oauth2"
)

const (
	oidcInvalidIssuerMessage       = "Your SSO provider's issuer URL must be a valid HTTPS URL. Ask your administrator to update it"
	ssoMisconfigurationMessage     = "Your SSO connection failed due to misconfiguration, please contact your Administrator"
	ssoSignInFailureMessage        = "SSO sign-in failed. Please contact your administrator."
	oidcInvalidIssuerLogMessage    = "[OIDC] Invalid provider issuer URL"
	oidcProviderCreationLogMessage = "[OIDC] Failed to create OIDC provider"
)

var (
	ErrOIDCProviderMissing  = errors.New("oidc provider missing")
	ErrOIDCIssuerURLInvalid = errors.New("oidc provider issuer url invalid")
	ErrRoleIDInvalid        = errors.New("role id invalid")
	ErrEmailMissing         = errors.New("email missing")
)

type oidcClaims struct {
	Name      string
	LastName  string
	FirstName string
	Email     string
	Issuer    null.String
	Subject   null.String

	Roles []string
}

// Bespoke logic to support the various custom fallbacks in oidc claims for different providers
func (s *oidcClaims) UnmarshalJSON(data []byte) error {
	rawClaims := struct {
		Name      string      `json:"name"`
		LastName  string      `json:"family_name"`
		FirstName string      `json:"given_name"`
		Email     string      `json:"email"`
		Issuer    null.String `json:"iss"`
		Subject   null.String `json:"sub"`

		Roles []string `json:"roles"` // Used to enforce BH user role

		PreferredUsername string `json:"preferred_username"` // Present in Entra claims, may be an email
		LastNameFallback  string `json:"last_name"`          // Present in Okta custom claims, escape hatch b/c thin tokens are returned
		FirstNameFallback string `json:"first_name"`         // Present in Okta custom claims, escape hatch b/c thin tokens are returned
	}{}
	if err := json.Unmarshal(data, &rawClaims); err != nil {
		return err
	}

	*s = oidcClaims{
		Name:      rawClaims.Name,
		LastName:  rawClaims.LastName,
		FirstName: rawClaims.FirstName,
		Email:     rawClaims.Email,
		Issuer:    rawClaims.Issuer,
		Subject:   rawClaims.Subject,
		Roles:     rawClaims.Roles,
	}

	// Fallback to preferred username if no email present and preferredUsername is an email
	if s.Email == "" {
		if utils.IsValidEmail(rawClaims.PreferredUsername) {
			s.Email = rawClaims.PreferredUsername
		} else {
			return ErrEmailMissing
		}
	}

	// Fallback to custom claims if missing names or default
	if s.FirstName == "" {
		if rawClaims.FirstNameFallback != "" {
			s.FirstName = rawClaims.FirstNameFallback
		} else {
			// Default to email
			s.FirstName = s.Email
		}
	}

	if s.LastName == "" {
		if rawClaims.LastNameFallback != "" {
			s.LastName = rawClaims.LastNameFallback
		} else {
			// Default to below
			s.LastName = "Last name not found"
		}
	}

	return nil
}

// UpsertOIDCProviderRequest represents the body of create & update provider endpoints
type UpsertOIDCProviderRequest struct {
	Name     string                   `json:"name" validate:"required"`
	Issuer   *string                  `json:"issuer,omitempty" validate:"required"`
	ClientID string                   `json:"client_id" validate:"required"`
	Config   *model.SSOProviderConfig `json:"config,omitempty"`
}

// UpdateOIDCProviderRequest updates an OIDC provider, support for only partial payloads
func (s ManagementResource) UpdateOIDCProviderRequest(response http.ResponseWriter, request *http.Request, ssoProvider model.SSOProvider) {
	var upsertReq UpsertOIDCProviderRequest

	if err := api.ReadJSONRequestPayloadLimited(&upsertReq, request); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request), response)
	} else if ssoProvider, err := updateOIDCProvider(request.Context(), ssoProvider, upsertReq, s.db); errors.Is(err, ErrOIDCProviderMissing) {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusNotFound, api.ErrorResponseDetailsResourceNotFound, request), response)
	} else if errors.Is(err, ErrOIDCIssuerURLInvalid) {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request), response)
	} else if errors.Is(err, ErrRoleIDInvalid) {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, ErrRoleIDInvalid.Error(), request), response)
	} else if err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, api.ErrorResponseDetailsInternalServerError, request), response)
	} else if oidcProvider, err := s.db.UpdateOIDCProvider(request.Context(), ssoProvider); errors.Is(err, database.ErrDuplicateSSOProviderName) {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusConflict, api.ErrorResponseSSOProviderDuplicateName, request), response)
	} else if err != nil {
		api.HandleDatabaseError(request, response, err)
	} else {
		api.WriteBasicResponse(request.Context(), oidcProvider, http.StatusOK, response)
	}
}

func updateOIDCProvider(ctx context.Context, ssoProvider model.SSOProvider, upsertReq UpsertOIDCProviderRequest, r getRoler) (model.SSOProvider, error) {
	if ssoProvider.OIDCProvider == nil {
		return ssoProvider, ErrOIDCProviderMissing
	}

	if upsertReq.Issuer != nil {
		if err := oidcservice.ValidateIssuerURL(*upsertReq.Issuer); err != nil {
			return ssoProvider, fmt.Errorf("%w: %s", ErrOIDCIssuerURLInvalid, err)
		}

		ssoProvider.OIDCProvider.Issuer = *upsertReq.Issuer
	}

	if upsertReq.Name != "" {
		ssoProvider.Name = upsertReq.Name
	}

	if upsertReq.ClientID != "" {
		ssoProvider.OIDCProvider.ClientID = upsertReq.ClientID
	}

	// Need to ensure that if no config is specified, we don't accidentally wipe the existing configuration
	if upsertReq.Config != nil {
		if !upsertReq.Config.AutoProvision.Enabled {
			ssoProvider.Config.AutoProvision = model.SSOProviderAutoProvisionConfig{}
		} else if _, err := r.GetRole(ctx, upsertReq.Config.AutoProvision.DefaultRoleId); err != nil {
			return ssoProvider, ErrRoleIDInvalid
		} else {
			ssoProvider.Config.AutoProvision = upsertReq.Config.AutoProvision
		}
	}

	return ssoProvider, nil
}

// CreateOIDCProvider creates an OIDC provider entry given a valid request
func (s ManagementResource) CreateOIDCProvider(response http.ResponseWriter, request *http.Request) {
	var upsertReq UpsertOIDCProviderRequest

	if err := api.ReadJSONRequestPayloadLimited(&upsertReq, request); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request), response)
	} else if validated := validation.Validate(upsertReq); validated != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, validated.Error(), request), response)
	} else if err := oidcservice.ValidateIssuerURL(*upsertReq.Issuer); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Issuer: %s", err), request), response)
	} else if upsertReq.Config == nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, "config is required", request), response)
	} else if _, err := s.db.GetRole(request.Context(), upsertReq.Config.AutoProvision.DefaultRoleId); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, ErrRoleIDInvalid.Error(), request), response)
	} else if oidcProvider, err := s.db.CreateOIDCProvider(request.Context(), upsertReq.Name, *upsertReq.Issuer, upsertReq.ClientID, *upsertReq.Config); errors.Is(err, database.ErrDuplicateSSOProviderName) {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusConflict, api.ErrorResponseSSOProviderDuplicateName, request), response)
	} else if err != nil {
		api.HandleDatabaseError(request, response, err)
	} else {
		api.WriteBasicResponse(request.Context(), oidcProvider, http.StatusCreated, response)
	}
}

func getRedirectURL(hostUrl url.URL, provider model.SSOProvider) string {
	return fmt.Sprintf("%s/api/v2/sso/%s/callback", hostUrl.String(), provider.Slug)
}

func (s ManagementResource) OIDCLoginHandler(response http.ResponseWriter, request *http.Request, ssoProvider model.SSOProvider) {
	var hostURL = *bhctx.Get(request.Context()).Host

	if ssoProvider.OIDCProvider == nil {
		// SSO misconfiguration scenario
		api.RedirectToLoginURL(response, request, ssoMisconfigurationMessage)
	} else if state, err := config.GenerateRandomBase64String(77); err != nil {
		slog.ErrorContext(request.Context(), "[OIDC] Failed to generate state", attr.Error(err))
		// Technical issues scenario
		api.RedirectToLoginURL(response, request, "We're having trouble connecting. Please check your internet and try again.")
	} else if err := oidcservice.ValidateIssuerURL(ssoProvider.OIDCProvider.Issuer); err != nil {
		slog.ErrorContext(request.Context(), oidcInvalidIssuerLogMessage, attr.Error(err))
		api.RedirectToLoginURL(response, request, oidcInvalidIssuerMessage)
	} else if provider, err := s.OIDC.NewProvider(request.Context(), ssoProvider.OIDCProvider.Issuer); err != nil {
		slog.ErrorContext(request.Context(), oidcProviderCreationLogMessage, attr.Error(err))
		// SSO misconfiguration or technical issue
		// Treat this as a misconfiguration scenario
		api.RedirectToLoginURL(response, request, ssoMisconfigurationMessage)
	} else {
		// Discovery can advertise an HTTP authorization endpoint even when the issuer uses HTTPS.
		// Validate the endpoint before redirecting the browser
		if err := oidcservice.ValidateEndpointURL(provider.Endpoint().AuthURL); err != nil {
			slog.ErrorContext(request.Context(), "[OIDC] Invalid authorization endpoint URL", attr.Error(err))
			api.RedirectToLoginURL(response, request, "Your SSO provider's authorization endpoint must be a valid HTTPS URL. Ask your administrator to update the provider configuration.")
			return
		}

		conf := &oauth2.Config{
			ClientID:    ssoProvider.OIDCProvider.ClientID,
			Endpoint:    provider.Endpoint(),
			RedirectURL: getRedirectURL(hostURL, ssoProvider),
			Scopes:      []string{oidc.ScopeOpenID, "profile", "email"},
		}

		// use PKCE to protect against CSRF attacks
		// https://www.ietf.org/archive/id/draft-ietf-oauth-security-topics-22.html#name-countermeasures-6
		verifier := oauth2.GenerateVerifier()

		// Store PKCE on web browser in secure cookie for retrieval in callback
		api.SetSecureBrowserCookie(request, response, api.AuthPKCECookieName, verifier, time.Now().UTC().Add(time.Minute*7), true, http.SameSiteNoneMode)

		// Store State on web browser in secure cookie for retrieval in callback
		api.SetSecureBrowserCookie(request, response, api.AuthStateCookieName, state, time.Now().UTC().Add(time.Minute*7), true, http.SameSiteNoneMode)

		// Redirect user to consent page to ask for permission for the scopes specified above and specify POST callback
		redirectURL := conf.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("response_mode", "form_post"))
		response.Header().Add(headers.Location.String(), redirectURL)
		response.WriteHeader(http.StatusFound)
	}
}

func (s ManagementResource) OIDCCallbackHandler(response http.ResponseWriter, request *http.Request, ssoProvider model.SSOProvider) {
	var (
		state               = request.FormValue(api.FormParameterState)
		code                = request.FormValue(api.FormParameterCode)
		autoProvisionConfig = ssoProvider.Config.AutoProvision
		provisionedRoles    model.Roles
	)

	// No matter what happens, wipe the auth cookies
	api.DeleteBrowserCookie(request, response, api.AuthStateCookieName)
	api.DeleteBrowserCookie(request, response, api.AuthPKCECookieName)

	if ssoProvider.OIDCProvider == nil {
		// SSO misconfiguration scenario
		api.RedirectToLoginURL(response, request, ssoMisconfigurationMessage)
	} else if code == "" {
		// Missing authorization code implies a credentials or form issue
		slog.ErrorContext(request.Context(), "[OIDC] auth code is missing")
		api.RedirectToLoginURL(response, request, "Invalid SSO Provider response: `code` parameter is missing")
	} else if state == "" {
		// Missing state parameter - treat as technical issue
		slog.ErrorContext(request.Context(), "[OIDC] state parameter is missing")
		api.RedirectToLoginURL(response, request, "Invalid SSO Provider response: `state` parameter is missing")
	} else if pkceVerifier, err := request.Cookie(api.AuthPKCECookieName); err != nil {
		// Missing PKCE verifier - likely a technical or config issue
		slog.ErrorContext(request.Context(), "[OIDC] pkce cookie is missing")
		api.RedirectToLoginURL(response, request, "Invalid request: `pkce` is missing")
	} else if stateCookie, err := request.Cookie(api.AuthStateCookieName); err != nil {
		// Missing state - likely a technical or config issue
		slog.ErrorContext(request.Context(), "[OIDC] state cookie is missing")
		api.RedirectToLoginURL(response, request, "Invalid request: `state` is missing")
	} else if stateCookie.Value != state {
		// State mismatch
		slog.ErrorContext(request.Context(), "[OIDC] state does not match")
		api.RedirectToLoginURL(response, request, "Invalid: `state` do not match")
	} else if err := oidcservice.ValidateIssuerURL(ssoProvider.OIDCProvider.Issuer); err != nil {
		slog.ErrorContext(request.Context(), oidcInvalidIssuerLogMessage, attr.Error(err))
		api.RedirectToLoginURL(response, request, oidcInvalidIssuerMessage)
	} else if provider, err := s.OIDC.NewProvider(request.Context(), ssoProvider.OIDCProvider.Issuer); err != nil {
		// SSO misconfiguration scenario
		slog.ErrorContext(request.Context(), oidcProviderCreationLogMessage, attr.Error(err))
		api.RedirectToLoginURL(response, request, ssoMisconfigurationMessage)
	} else if claims, err := s.getOIDCClaims(request.Context(), provider, ssoProvider, pkceVerifier, code); errors.Is(err, ErrEmailMissing) {
		slog.ErrorContext(request.Context(), "[OIDC] Claims did not contain any valid email address")
		api.RedirectToLoginURL(response, request, "Claims invalid: no valid email address found")
	} else if err != nil {
		slog.ErrorContext(request.Context(), "[OIDC] Exchange failed", attr.Error(err))
		api.RedirectToLoginURL(response, request, ssoSignInFailureMessage)
	} else {

		if autoProvisionConfig.Enabled {
			// It is safe to let a failure here continue so that CreateSSOSession or RejectSSOLogin can audit log the attempt
			if roles, err := SanitizeAndGetRoles(request.Context(), autoProvisionConfig, claims.Roles, s.db); err != nil {
				slog.ErrorContext(request.Context(), "[OIDC] Error during JIT User Creation", attr.Error(fmt.Errorf("sanitize roles: %w", err)))
			} else if len(roles) != 1 {
				slog.ErrorContext(request.Context(), "[OIDC] Error during JIT User Creation", attr.Error(errors.New("invalid roles")))
			} else {
				provisionedRoles = roles
			}
		}

		if user, err := s.db.LookupUser(request.Context(), claims.Email); errors.Is(err, database.ErrNotFound) {
			if len(provisionedRoles) == 1 {
				if err := jitOIDCUserCreate(request.Context(), ssoProvider, claims, s.db, provisionedRoles, s.DogTags); err != nil {
					slog.ErrorContext(request.Context(), "[OIDC] Error during JIT User Creation", attr.Error(err))
				}
			}
		} else if err == nil && user.SSOProviderID.Valid && user.SSOProviderID.Int32 == ssoProvider.ID {
			if !user.OIDCIdentityMatches(claims.Issuer, claims.Subject) {
				s.authenticator.RejectSSOLogin(request, response, claims.Email, user, ssoProvider, api.ErrOIDCIdentityMismatch)
				return
			} else if !user.IsDisabled {
				userChanged := false

				if !user.OIDCIdentityIsBound() {
					user.OIDCIssuer = claims.Issuer
					user.OIDCSubject = claims.Subject
					userChanged = true
				}

				if autoProvisionConfig.RoleProvision && len(provisionedRoles) == 1 && !user.Roles.Has(provisionedRoles[0]) {
					user.Roles = provisionedRoles
					user.AllEnvironments = allEnvironmentsForSSORoles(provisionedRoles, s.DogTags)
					userChanged = true
				}

				if userChanged {
					if err := s.db.UpdateUser(request.Context(), user); err != nil {
						s.authenticator.RejectSSOLogin(request, response, claims.Email, user, ssoProvider, fmt.Errorf("update user: %w", err))
						return
					}
				}
			}
		}

		s.authenticator.CreateSSOSession(request, response, claims.Email, ssoProvider)
	}
}

// OIDC Token exchange adapted from golang.org/x/oauth2
func (s ManagementResource) exchangeCodeForToken(reqCtx context.Context, ssoProvider model.SSOProvider, tokenUrl string, pkceVerifier *http.Cookie, code string) (*oauth2.Token, error) {
	var (
		hostUrl = *bhctx.Get(reqCtx).Host
		payload = url.Values{
			"grant_type":    {"authorization_code"},
			"client_id":     {ssoProvider.OIDCProvider.ClientID},
			"redirect_uri":  {getRedirectURL(hostUrl, ssoProvider)},
			"code":          {code},
			"code_verifier": {pkceVerifier.Value},
		}
		token *oauth2.Token
	)

	if request, err := http.NewRequestWithContext(reqCtx, http.MethodPost, tokenUrl, strings.NewReader(payload.Encode())); err != nil {
		return nil, fmt.Errorf("failed to initialize token exchange request: %w", err)
	} else {
		// Set custom headers
		request.Header.Set(headers.ContentType.String(), mediatypes.ApplicationXWwwFormUrlencoded.String())
		request.Header.Set(headers.Origin.String(), hostUrl.String())

		// The shared OIDC client enforces HTTPS and checks the destination for the token request and every redirect
		response, err := s.OIDC.DoRequest(request)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()

		if response.StatusCode != http.StatusOK {
			return nil, tokenEndpointError(response)
		} else if body, err := io.ReadAll(response.Body); err != nil {
			return nil, fmt.Errorf("cannot fetch token: %w", err)
		} else {
			contentType, _, _ := mime.ParseMediaType(response.Header.Get(headers.ContentType.String()))

			switch contentType {
			case mediatypes.ApplicationXWwwFormUrlencoded.String(), "text/plain":
				// some endpoints return a query string
				if vals, err := url.ParseQuery(string(body)); err != nil {
					return nil, fmt.Errorf("cannot parse token response: %w", err)
				} else {
					token = &oauth2.Token{
						AccessToken:  vals.Get("access_token"),
						TokenType:    vals.Get("token_type"),
						RefreshToken: vals.Get("refresh_token"),
					}
					token = token.WithExtra(vals)

					if expiresIn, _ := strconv.Atoi(vals.Get("expires_in")); expiresIn != 0 {
						token.Expiry = time.Now().Add(time.Duration(expiresIn) * time.Second)
					}
				}
			default:
				if err := json.Unmarshal(body, &token); err != nil {
					return nil, fmt.Errorf("cannot parse token json: %w", err)
				} else if token == nil {
					return nil, errors.New("token endpoint returned a null token response")
				}

				optionalFields := make(map[string]any)
				_ = json.Unmarshal(body, &optionalFields) // no error checks for optional fields
				token = token.WithExtra(optionalFields)
			}

			if token.AccessToken == "" {
				return nil, fmt.Errorf("server response missing access_token %v %v %v", token.Extra("error"), token.Extra("error_description"), token.Extra("error_uri"))
			}

			return token, nil
		}
	}
}

func tokenEndpointError(response *http.Response) error {
	var (
		statusError = fmt.Errorf("token endpoint returned HTTP Status Code %d", response.StatusCode)
		payload     struct {
			Code string `json:"error"`
		}
	)

	// The OIDC transport limits the response body. Discard partial bodies on read errors
	if body, err := io.ReadAll(response.Body); err != nil {
		return statusError
	} else {
		contentType, _, _ := mime.ParseMediaType(response.Header.Get(headers.ContentType.String()))

		switch contentType {
		case mediatypes.ApplicationXWwwFormUrlencoded.String(), "text/plain":
			if values, err := url.ParseQuery(string(body)); err != nil {
				return statusError
			} else {
				payload.Code = values.Get("error")
			}
		default:
			if err := json.Unmarshal(body, &payload); err != nil {
				return statusError
			}
		}

		// Log only the token endpoint error codes defined in RFC 6749 section 5.2
		switch payload.Code {
		case "invalid_request", "invalid_client", "invalid_grant", "unauthorized_client", "unsupported_grant_type", "invalid_scope":
			return fmt.Errorf("%w: %s", statusError, payload.Code)
		default:
			return statusError
		}
	}
}

func (s ManagementResource) getOIDCClaims(reqCtx context.Context, provider *oidc.Provider, ssoProvider model.SSOProvider, pkceVerifier *http.Cookie, code string) (oidcClaims, error) {
	var (
		oidcVerifier      = provider.Verifier(&oidc.Config{ClientID: ssoProvider.OIDCProvider.ClientID})
		discoveryMetadata struct {
			JWKSURL string `json:"jwks_uri"`
		}
		claims = oidcClaims{}
	)

	// Validate the discovered signing-key and token URLs against the HTTPS destination policy before exchanging the authorization code
	if err := provider.Claims(&discoveryMetadata); err != nil {
		return claims, errors.New("invalid OIDC discovery metadata")
	} else if err := oidcservice.ValidateProviderURL(discoveryMetadata.JWKSURL); err != nil {
		return claims, fmt.Errorf("invalid OIDC signing-key URL: %w", err)
	} else if err := oidcservice.ValidateEndpointURL(provider.Endpoint().TokenURL); err != nil {
		return claims, fmt.Errorf("invalid OIDC token URL: %w", err)
	} else if token, err := s.exchangeCodeForToken(reqCtx, ssoProvider, provider.Endpoint().TokenURL, pkceVerifier, code); err != nil {
		return claims, fmt.Errorf("token exchange: %v", err)
	} else if token == nil {
		return claims, fmt.Errorf("token is nil somehow... abort")
	} else if rawIDToken, ok := token.Extra("id_token").(string); !ok { // Extract the ID Token from OAuth2 token
		return claims, errors.New("token response must include id_token as a string")
	} else if idToken, err := oidcVerifier.Verify(reqCtx, rawIDToken); err != nil {
		return claims, fmt.Errorf("id token verification: %v", err)
	} else if idToken.Issuer != ssoProvider.OIDCProvider.Issuer && // OpenID Connect Discovery §4.3 requires exact equality: https://openid.net/specs/openid-connect-discovery-1_0.html#ProviderConfigurationValidation
		(ssoProvider.OIDCProvider.Issuer != "https://accounts.google.com" || idToken.Issuer != "accounts.google.com") { // Match go-oidc's exception for Google's schemeless token issuer when the configured issuer is https://accounts.google.com
		return claims, errors.New("ID token issuer does not match the configured OIDC issuer url")
	} else if err := idToken.Claims(&claims); errors.Is(err, ErrEmailMissing) {
		return claims, err
	} else if err != nil {
		return claims, fmt.Errorf("parse claims: %v", err)
	} else if claims.Issuer.ValueOrZero() == "" {
		return claims, errors.New("id token is missing an issuer")
	} else if claims.Subject.ValueOrZero() == "" {
		return claims, errors.New("id token is missing a subject")
	} else {
		return claims, nil
	}
}

func jitOIDCUserCreate(ctx context.Context, ssoProvider model.SSOProvider, claims oidcClaims, u jitUserUpserter, roles model.Roles, dogTagsService dogtags.Service) error {
	user := model.User{
		EmailAddress:  null.StringFrom(claims.Email),
		PrincipalName: claims.Email,
		Roles:         roles,
		SSOProviderID: null.Int32From(ssoProvider.ID),
		OIDCIssuer:    claims.Issuer,
		OIDCSubject:   claims.Subject,
		EULAAccepted:  true, // EULA Acceptance does not pertain to Bloodhound Community Edition; this flag is used for Bloodhound Enterprise users
		FirstName:     null.StringFrom(claims.FirstName),
		LastName:      null.StringFrom(claims.LastName),
	}

	user.AllEnvironments = allEnvironmentsForSSORoles(roles, dogTagsService)

	if _, err := u.CreateUser(ctx, user); err != nil {
		return fmt.Errorf("create user: %v", err)
	}

	return nil
}
