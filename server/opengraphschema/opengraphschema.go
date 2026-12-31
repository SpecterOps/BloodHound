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

// Package opengraphschema is the wireup module for the open graph schema feature.
// It composes the store and service so other feature slices can obtain a
// ready-to-use adapter without reaching into the persistence layer.
package opengraphschema

import (
	"context"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/assetgrouptags"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/adapter"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/appdb"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/handlers"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/routes"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/specterops/bloodhound/server/savedqueries"
	"github.com/specterops/dawgs/graph"
)

// Environment and EnvironmentKindsToEnvironment expose the slice-owned models
// without requiring callers to import an internal package.
type Environment = services.Environment
type EnvironmentByEnvironmentKinds = services.EnvironmentByEnvironmentKinds

// Extension is the schema extension model exposed to other slices.
type Extension = services.Extension

// GraphExtensionInput is the parsed content of an extension file, ready to be saved.
type GraphExtensionInput = services.GraphExtensionInput

// GraphExtensionUpsertResult describes what saving an extension changed.
type GraphExtensionUpsertResult = services.GraphExtensionUpsertResult

var (
	// ErrExtensionNotFound indicates that no extension exists for the requested id.
	ErrExtensionNotFound = services.ErrExtensionNotFound

	// ErrGraphExtensionValidation indicates that an extension was rejected because its content is invalid.
	ErrGraphExtensionValidation = services.ErrGraphExtensionValidation

	// ErrGraphExtensionBuiltIn indicates an attempt to change an extension that ships with the product.
	ErrGraphExtensionBuiltIn = services.ErrGraphExtensionBuiltIn

	// ErrGraphDBRefreshKinds indicates that an extension was saved but the graph kinds could not be reloaded.
	ErrGraphDBRefreshKinds = services.ErrGraphDBRefreshKinds
)

// ExtensionAdapter lets other packages read an extension file, save it and list what is saved.
type ExtensionAdapter interface {
	// ParseExtension reads a JSON extension, or a ZIP bundle of its parts when isZip is set.
	ParseExtension(data io.Reader, isZip bool) (GraphExtensionInput, error)

	// ListExtensions returns a page of the extensions that match the filters, along with the total count.
	ListExtensions(ctx context.Context, extensionFilters params.Filters, sort params.SortItems, skip, limit int) ([]Extension, int, error)

	// UpsertExtension creates or updates an extension along with all of its schema.
	UpsertExtension(ctx context.Context, graphExtensionInput GraphExtensionInput) (GraphExtensionUpsertResult, error)
}

// NewExtensionAdapter builds an ExtensionAdapter backed by the pgx pool. The kind refresher reloads the graph kinds
// after a save commits.
func NewExtensionAdapter(pool *pgxpool.Pool, kindRefresher services.KindRefresher) ExtensionAdapter {
	var (
		store   = appdb.NewStore(pool)
		service = services.NewService(store, savedqueries.NewExtensionSavedQueriesAdapterGenerator(), assetgrouptags.NewExtensionPZRulesAdapterGenerator(), kindRefresher)
	)

	return adapter.NewExtensionAdapter(service)
}

// OpenGraphSchemaRequestAdapter is the exported open graph schema capability
// other feature slices depend on. It is satisfied by the internal service
// constructed by NewOpenGraphSchemaRequestAdapter.
type OpenGraphSchemaRequestAdapter interface {
	GetExtension(ctx context.Context, id int32) (Extension, error)
	GetEnvironmentKindsAndSchemaEnvironmentData(ctx context.Context, onlyBuiltin bool) (graph.Kinds, EnvironmentByEnvironmentKinds, error)
}

// NewOpenGraphSchemaRequestAdapter builds a ready-to-use open graph schema
// adapter backed by the pgx pool, wiring the store and service together so
// callers obtain the service without reaching into the persistence layer.
// The adapter only exposes read capabilities, so the kind refresher that only the extension upsert uses is
// left nil.
func NewOpenGraphSchemaRequestAdapter(pool *pgxpool.Pool) OpenGraphSchemaRequestAdapter {
	return services.NewService(appdb.NewStore(pool), savedqueries.NewExtensionSavedQueriesAdapterGenerator(), assetgrouptags.NewExtensionPZRulesAdapterGenerator(), nil)
}

// Register wires the open graph schema store, service and handlers and attaches their routes. The kind
// refresher reloads the graph kinds after an extension upsert commits.
func Register(routerInst *router.Router, pool *pgxpool.Pool, featureFlagsService services.FeatureFlag, kindRefresher services.KindRefresher) {
	var (
		store      = appdb.NewStore(pool)
		service    = services.NewService(store, savedqueries.NewExtensionSavedQueriesAdapterGenerator(), assetgrouptags.NewExtensionPZRulesAdapterGenerator(), kindRefresher)
		handlerSet = handlers.NewHandlersContainer(service)
	)
	routes.Register(routerInst, handlerSet, featureFlagsService)
}
