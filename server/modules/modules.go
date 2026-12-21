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

// Package modules is the central registry of feature modules. The startup
// entrypoint calls Register with the shared Deps; adding a new feature module
// is a direct call to its Register function from within this package.
package modules

import (
	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	apiauth "github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/queries"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/cmd/api/src/services/graphretention"
	"github.com/specterops/bloodhound/server/alerts"
	"github.com/specterops/bloodhound/server/analysis"
	"github.com/specterops/bloodhound/server/appcfg"
	"github.com/specterops/bloodhound/server/assetgroups"
	"github.com/specterops/bloodhound/server/audit"
	serverauth "github.com/specterops/bloodhound/server/auth"
	"github.com/specterops/bloodhound/server/dataquality"
	"github.com/specterops/bloodhound/server/etac"
	"github.com/specterops/bloodhound/server/featureflags"
	"github.com/specterops/bloodhound/server/graphdb"
	"github.com/specterops/bloodhound/server/identity"
	"github.com/specterops/bloodhound/server/opengraphschema"
	"github.com/specterops/bloodhound/server/savedqueries"
	"github.com/specterops/dawgs/graph"
)

// Deps carries the shared infrastructure that feature modules need in order to
// construct and register their store, service and handler stacks. New cross-
// cutting dependencies (graph database, filesystem, caches, etc.) are added
// here so that every module has a single, consistent place to pull from.
type Deps struct {
	Router                    *router.Router
	Pool                      *pgxpool.Pool
	Graph                     graph.Database
	DogTags                   dogtags.Service
	Config                    config.Configuration
	GraphQuery                queries.Graph
	IdentityCreateUserOptions identity.CreateUserOptions
	AlertPublisher            alerts.Publisher
	IdentityOptions           []identity.Option
	IdentityResolver          apiauth.IdentityResolver
	// Included to allow the config module to continue requesting some side effect
	// legacy DB requests until that functionality can be migrated to onion
	ConfigUpdateSideEffects appcfg.ConfigUpdateSideEffecter
	// Included for backwards compatibility for the config onion
	GraphRetentionManager graphretention.GraphRetentionManager
	// RateLimitMiddleware is installed once for matched routes before authentication.
	RateLimitMiddleware func() mux.MiddlewareFunc
}

// Register wires up all feature modules with the provided infrastructure.
// Each feature module builds its own store → service → handler chain and
// attaches its routes to the shared router.
func Register(deps Deps) {
	if deps.Router == nil {
		panic("modules: Register requires a non-nil Router")
	}
	if deps.Pool == nil {
		panic("modules: Register requires a non-nil Pool")
	}
	if deps.Graph == nil {
		panic("modules: Register requires a non-nil Graph")
	}
	if deps.DogTags == nil {
		panic("modules: Register requires a non-nil DogTags")
	}
	if deps.ConfigUpdateSideEffects == nil {
		panic("modules: Register requires a non-nil ConfigUpdateSideEffects")
	}
	if deps.RateLimitMiddleware == nil {
		panic("modules: Register requires a non-nil RateLimitMiddleware")
	}
	if deps.IdentityResolver == nil {
		panic("modules: Register requires a non-nil IdentityResolver")
	}
	if err := deps.Router.EnsureMatchedRouteRateLimit(deps.RateLimitMiddleware); err != nil {
		panic("modules: failed to install RateLimitMiddleware: " + err.Error())
	}

	if deps.AlertPublisher == nil {
		deps.AlertPublisher = alerts.NewAlertEventPublisher()
	}

	auditLogAdapter := audit.NewAuditLogAdapter(deps.Pool, deps.IdentityResolver)
	featureFlagAdapter := featureflags.NewFeatureFlagRequestAdapter(deps.Pool)
	etacService := etac.Register(deps.Pool, deps.DogTags)

	analysis.Register(deps.Router, deps.Pool)
	appcfg.Register(deps.Router, deps.Pool, deps.ConfigUpdateSideEffects, deps.GraphRetentionManager, auditLogAdapter)
	serverauth.Register(deps.Router, deps.Pool)
	identity.Register(deps.Router, deps.Pool, identity.CreateUserDependencies{
		Config:     deps.Config,
		DogTags:    deps.DogTags,
		GraphQuery: deps.GraphQuery,
		Auditor:    auditLogAdapter,
		Options:    deps.IdentityCreateUserOptions,
	}, deps.IdentityOptions...)
	featureflags.Register(deps.Router, deps.Pool, auditLogAdapter)
	graphdb.Register(deps.Router, deps.Pool, deps.Graph, deps.DogTags)
	opengraphschema.Register(deps.Router, deps.Pool, featureFlagAdapter)
	dataquality.Register(deps.Router, deps.Pool, etacService)
	savedqueries.Register(deps.Router, deps.Pool)
	assetgroups.Register(deps.Router, deps.Pool)
}
