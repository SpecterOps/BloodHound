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

package appdb

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/huandu/go-sqlbuilder"
	"github.com/jackc/pgx/v5"
	"github.com/specterops/bloodhound/packages/go/params"
	paramsql "github.com/specterops/bloodhound/packages/go/params/sql"
	"github.com/specterops/bloodhound/server/auth/internal/services"
)

const (
	TableSSOProviders  = "sso_providers"
	TableOIDCProviders = "oidc_providers"
	TableSAMLProviders = "saml_providers"

	ssoProviderColumnID         = "id"
	ssoProviderColumnName       = "name"
	ssoProviderColumnType       = "type"
	ssoProviderColumnSlug       = "slug"
	ssoProviderColumnConfig     = "config"
	ssoProviderColumnCreatedAt  = "created_at"
	ssoProviderColumnUpdatedAt  = "updated_at"
	providerColumnSSOProviderID = "sso_provider_id"

	ssoProviderAlias  = "sso"
	oidcProviderAlias = "oidc"
	samlProviderAlias = "saml"
)

var ssoProviderColumns = []string{
	ssoProviderColumnID,
	ssoProviderColumnName,
	ssoProviderColumnType,
	ssoProviderColumnSlug,
	ssoProviderColumnConfig,
}

type authProviderRow struct {
	ID           int32  `db:"id"`
	Name         string `db:"name"`
	Type         int    `db:"type"`
	Slug         string `db:"slug"`
	Config       []byte `db:"config"`
	OIDCProvider []byte `db:"oidc_provider"`
	SAMLProvider []byte `db:"saml_provider"`
}

// parseInt32 converts a base-10 filter value to an int32.
func parseInt32(value string) (int32, error) {
	if parsed, err := strconv.ParseInt(value, 10, 32); err != nil {
		return 0, fmt.Errorf("value %q is not an integer", value)
	} else {
		return int32(parsed), nil
	}
}

// parseProviderTimestamp converts a timestamp filter value, accepting an RFC3339 timestamp or a YYYY-MM-DD
// date.
func parseProviderTimestamp(value string) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed, nil
	} else if parsed, err := time.Parse(time.DateOnly, value); err != nil {
		return time.Time{}, fmt.Errorf("value %q is not an RFC3339 timestamp or YYYY-MM-DD date", value)
	} else {
		return parsed, nil
	}
}

// ListAuthProviders loads both provider kinds and their protocol details
func (s *Store) ListAuthProviders(ctx context.Context, filters params.Filters, sortItems params.SortItems) ([]services.SSOProvider, error) {
	var (
		columns       = qualifyAll(ssoProviderAlias, ssoProviderColumns...)
		selectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder()

		columnAliases = map[string]string{
			ssoProviderColumnID:        qualify(ssoProviderAlias, ssoProviderColumnID),
			ssoProviderColumnName:      qualify(ssoProviderAlias, ssoProviderColumnName),
			ssoProviderColumnSlug:      qualify(ssoProviderAlias, ssoProviderColumnSlug),
			ssoProviderColumnType:      qualify(ssoProviderAlias, ssoProviderColumnType),
			ssoProviderColumnCreatedAt: qualify(ssoProviderAlias, ssoProviderColumnCreatedAt),
			ssoProviderColumnUpdatedAt: qualify(ssoProviderAlias, ssoProviderColumnUpdatedAt),
		}

		// The middleware passes values through as raw strings. Convert them to the column's type so that a
		// bad value returns a 400 rather than a Postgres cast error surfaced as a 500.
		filterOverrides = map[string]paramsql.FilterOverride{
			ssoProviderColumnID:        paramsql.OverrideParsed(parseInt32),
			ssoProviderColumnType:      paramsql.OverrideParsed(parseInt32),
			ssoProviderColumnCreatedAt: paramsql.OverrideParsed(parseProviderTimestamp),
			ssoProviderColumnUpdatedAt: paramsql.OverrideParsed(parseProviderTimestamp),
		}
	)

	if len(sortItems) == 0 {
		sortItems = params.SortItems{{Field: ssoProviderColumnCreatedAt, Direction: params.Ascending}}
	}

	selectBuilder.Select(append(columns,
		selectBuilder.As("to_jsonb("+oidcProviderAlias+")", "oidc_provider"),
		selectBuilder.As("to_jsonb("+samlProviderAlias+")", "saml_provider"),
	)...)
	selectBuilder.From(selectBuilder.As(TableSSOProviders, ssoProviderAlias))
	selectBuilder.JoinWithOption(sqlbuilder.LeftJoin,
		selectBuilder.As(TableOIDCProviders, oidcProviderAlias),
		qualify(oidcProviderAlias, providerColumnSSOProviderID)+" = "+qualify(ssoProviderAlias, ssoProviderColumnID),
	)
	selectBuilder.JoinWithOption(sqlbuilder.LeftJoin,
		selectBuilder.As(TableSAMLProviders, samlProviderAlias),
		qualify(samlProviderAlias, providerColumnSSOProviderID)+" = "+qualify(ssoProviderAlias, ssoProviderColumnID),
	)
	// Retain OIDC visibility controlled by the legacy feature flag
	selectBuilder.Where("(sso.type = 1 OR (SELECT enabled FROM feature_flags WHERE key = 'oidc_support'))")

	if err := paramsql.BuildParams(
		paramsql.BuilderInput{Filters: filters, Sort: sortItems},
		paramsql.BuilderOutput{SelectBuilder: selectBuilder},
		paramsql.BuilderOptions{ColumnAliases: columnAliases, FilterOverrides: filterOverrides},
	); err != nil {
		return nil, fmt.Errorf("%w: %s", services.ErrInvalidProviderQuery, err)
	}

	selectQuery, args := selectBuilder.Build()

	if rows, err := s.db.Query(ctx, selectQuery, args...); err != nil {
		return nil, fmt.Errorf("listing SSO providers: %w", err)
	} else if providerRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[authProviderRow]); err != nil {
		return nil, fmt.Errorf("reading SSO providers: %w", err)
	} else {
		return toAuthProviders(providerRows)
	}
}

func toAuthProviders(rows []authProviderRow) ([]services.SSOProvider, error) {
	// Preserve the legacy nil slice when no providers are configured
	var providers []services.SSOProvider

	for _, row := range rows {
		if provider, err := toAuthProvider(row); err != nil {
			return nil, err
		} else {
			providers = append(providers, provider)
		}
	}

	return providers, nil
}

func toAuthProvider(row authProviderRow) (services.SSOProvider, error) {
	var (
		provider = services.SSOProvider{ID: row.ID, Name: row.Name, Type: services.ProviderType(row.Type), Slug: row.Slug}
		oidc     *OIDCProvider
		saml     *SAMLProvider
		config   ProviderConfig
	)

	if len(row.OIDCProvider) > 0 {
		if err := json.Unmarshal(row.OIDCProvider, &oidc); err != nil {
			return services.SSOProvider{}, fmt.Errorf("decoding OIDC provider: %w", err)
		} else if oidc != nil {
			provider.OIDCProvider = &services.OIDCProvider{
				ClientID:           oidc.ClientID,
				Issuer:             oidc.Issuer,
				SSOProviderID:      oidc.SSOProviderID,
				ProviderTimestamps: domainTimestamps(oidc.ProviderTimestamps),
			}
		}
	}

	if len(row.SAMLProvider) > 0 {
		if err := json.Unmarshal(row.SAMLProvider, &saml); err != nil {
			return services.SSOProvider{}, fmt.Errorf("decoding SAML provider: %w", err)
		} else if saml != nil {
			provider.SAMLProvider = &services.SAMLProvider{
				Name:                       saml.Name,
				DisplayName:                saml.DisplayName,
				IssuerURI:                  saml.IssuerURI,
				SingleSignOnURI:            saml.SingleSignOnURI,
				RootURIVersion:             saml.RootURIVersion,
				PrincipalAttributeMappings: saml.PrincipalAttributeMappings,
				SSOProviderID:              saml.SSOProviderID,
				ProviderTimestamps:         domainTimestamps(saml.ProviderTimestamps),
			}
		}
	}

	if len(row.Config) > 0 {
		if err := json.Unmarshal(row.Config, &config); err != nil {
			return services.SSOProvider{}, fmt.Errorf("decoding SSO config: %w", err)
		}
	}

	provider.Config = services.ProviderConfig{AutoProvision: services.AutoProvisionConfig(config.AutoProvision)}

	return provider, nil
}

func domainTimestamps(input ProviderTimestamps) services.ProviderTimestamps {
	var deletedAt sql.NullTime

	if input.DeletedAt != nil {
		deletedAt = sql.NullTime{Time: *input.DeletedAt, Valid: true}
	}

	return services.ProviderTimestamps{ID: input.ID, CreatedAt: input.CreatedAt, UpdatedAt: input.UpdatedAt, DeletedAt: deletedAt}
}
