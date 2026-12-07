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

package identity

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/queries"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/server/appcfg"
	"github.com/specterops/bloodhound/server/audit"
	"github.com/specterops/bloodhound/server/identity/internal/appdb"
	"github.com/specterops/bloodhound/server/identity/internal/handlers"
	"github.com/specterops/bloodhound/server/identity/internal/routes"
	"github.com/specterops/bloodhound/server/identity/internal/services"
)

// CreateUserOptions configures EULA defaults and route aliases.
type CreateUserOptions struct {
	RequireEULAAcceptance bool
	Aliases               []string
}

type CreateUserDependencies struct {
	Config     config.Configuration
	DogTags    dogtags.Service
	GraphQuery queries.Graph
	Auditor    *audit.AuditLogAdapter
	Options    CreateUserOptions
}

type AuthToken = services.AuthToken

// AuthTokenReader allows applications to enforce additional token visibility
// rules without replacing identity's requester authorization and scoping.
type AuthTokenReader = services.AuthTokenReader

// Option configures the dependencies used by the identity routes.
type Option = services.Option

// WithAuthTokenReader supplies an application-specific token reader
func WithAuthTokenReader(reader AuthTokenReader) Option {
	return services.WithAuthTokenReader(reader)
}

// Register builds the identity store -> service -> handler chain and attaches
// the identity routes to the provided router.
func Register(routerInst *router.Router, pool *pgxpool.Pool, createUserDependencies CreateUserDependencies, options ...Option) {
	var (
		auditor           = resolveAuditor(pool, createUserDependencies.Auditor)
		auditLogStdout    = createUserDependencies.Config.EnableAuditLogStdout
		store             = appdb.NewStore(pool)
		createUserService = services.NewCreateUserService(
			store,
			createUserDependencies.Config.Crypto.Argon2.NewDigester(),
			createUserDependencies.DogTags,
			createUserDependencies.GraphQuery,
			createUserDependencies.Options.RequireEULAAcceptance,
		)
		serviceOptions = append([]Option{services.WithUserCreator(createUserService), services.WithAuditLogStdout(auditLogStdout)}, options...)
		svc            = services.NewService(store, appcfg.NewConfigurationReadAdapter(pool), auditor, serviceOptions...)
		handlerSet     = handlers.NewHandlersContainer(svc, routerInst.Authorizer())
	)

	store.ConfigureAudit(auditor, auditLogStdout)
	routes.Register(routerInst, handlerSet)
	for _, path := range createUserDependencies.Options.Aliases {
		routes.RegisterCreateUserRoute(routerInst, handlerSet, path)
	}
}

// RegisterUserListAlias registers the list-users endpoint at an enterprise
// backwards-compatibility path (e.g. /api/v2/bhe-users).
func RegisterUserListAlias(routerInst *router.Router, pool *pgxpool.Pool, path string) {
	var (
		store      = appdb.NewStore(pool)
		svc        = services.NewService(store, appcfg.NewConfigurationReadAdapter(pool), resolveAuditor(pool, nil))
		handlerSet = handlers.NewHandlersContainer(svc, routerInst.Authorizer())
	)
	routes.RegisterUserListRoute(routerInst, handlerSet, path)
}

// resolveAuditor returns the supplied audit adapter, or builds one from the pool.
// It never returns nil: a nil pointer would pass NewService's nil check inside the Auditor interface.
func resolveAuditor(pool *pgxpool.Pool, auditor *audit.AuditLogAdapter) *audit.AuditLogAdapter {
	if auditor == nil {
		return audit.NewAuditLogAdapter(pool, auth.NewIdentityResolver())
	}

	return auditor
}
