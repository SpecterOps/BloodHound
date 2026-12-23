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

// Package appcfg is the wireup module for the application configuration feature.
// It is the single place where the appcfg store, service, handlers and routes are
// composed; the layered subpackages themselves remain unaware of each other.
package appcfg

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/appcfg/internal/adapter"
	"github.com/specterops/bloodhound/server/appcfg/internal/appdb"
	"github.com/specterops/bloodhound/server/appcfg/internal/handlers"
	"github.com/specterops/bloodhound/server/appcfg/internal/routes"
	"github.com/specterops/bloodhound/server/appcfg/internal/services"
	"github.com/specterops/bloodhound/server/featureflags"
)

type (
	ScheduledAnalysisParameter  = services.ScheduledAnalysisParameter
	Auditor                     = services.Auditor
	APITokensParameter          = services.APITokensParameter
	APITokenExpirationParameter = services.APITokenExpirationParameter

	// SelfUpdateParameter is the tenant's self-update setting for SharpHound Enterprise clients.
	SelfUpdateParameter = services.SelfUpdateParameter

	// SelfUpdateMode is disabled, manual or automatic.
	SelfUpdateMode = services.SelfUpdateMode
)

const (
	// SelfUpdateModeDisabled means no update may be queued for any client.
	SelfUpdateModeDisabled = services.SelfUpdateModeDisabled

	// SelfUpdateModeManual means operators queue each update themselves.
	SelfUpdateModeManual = services.SelfUpdateModeManual

	// SelfUpdateModeAutomatic means BloodHound also queues new releases for clients opted in to automatic updates.
	SelfUpdateModeAutomatic = services.SelfUpdateModeAutomatic
)

// ConfigurationReadAdapter supplies GetConfig<Type> methods for fetching typed parameter values.
// If any problem is encountered, these methods log a warning and return both the parameter default value and an error.
type ConfigurationReadAdapter interface {
	GetConfigScheduledAnalysis(ctx context.Context) (ScheduledAnalysisParameter, error)
	GetConfigAPITokens(ctx context.Context) (APITokensParameter, error)
	GetConfigAPITokenExpiration(ctx context.Context) (APITokenExpirationParameter, error)

	// GetConfigSelfUpdate returns the tenant's self-update setting for SharpHound Enterprise clients.
	GetConfigSelfUpdate(ctx context.Context) (SelfUpdateParameter, error)
}

func NewConfigurationReadAdapter(pool *pgxpool.Pool) ConfigurationReadAdapter {
	var (
		store  = appdb.NewStore(pool)
		reader = services.NewReader(store)
	)

	return adapter.NewConfigurationAdapter(reader)
}

// ConfigUpdateSideEffecter provides legacy database methods called as a side effects
// to updating a configuration
type ConfigUpdateSideEffecter interface {
	SetNextScheduledAnalysisStartTime(ctx context.Context, scheduledTime null.Time) error
	UpdateAuthTokenExpiration(ctx context.Context) error
}

// Register builds the appcfg store -> service -> handler chain and attaches
// the appcfg routes to the provided router. It is called from the modules
// registry and receives only the infrastructure it directly needs.
func Register(routerInst *router.Router, pool *pgxpool.Pool, configUpdateSideEffecter ConfigUpdateSideEffecter, graphRetentionManager handlers.GraphRetentionBaseTTLManager, auditor Auditor) {
	var (
		ffReader   = featureflags.NewFeatureFlagRequestAdapter(pool)
		store      = appdb.NewStore(pool)
		service    = services.NewService(store, auditor)
		handlerSet = handlers.NewHandlers(service, ffReader, configUpdateSideEffecter, configUpdateSideEffecter, graphRetentionManager)
	)

	routes.Register(routerInst, handlerSet)
}
