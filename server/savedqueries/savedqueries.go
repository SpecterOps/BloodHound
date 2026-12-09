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

package savedqueries

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/specterops/bloodhound/server/pgtransaction"
	"github.com/specterops/bloodhound/server/savedqueries/internal/appdb"
	"github.com/specterops/bloodhound/server/savedqueries/internal/handlers"
	"github.com/specterops/bloodhound/server/savedqueries/internal/routes"
	"github.com/specterops/bloodhound/server/savedqueries/internal/services"
	"github.com/specterops/bloodhound/server/users"
)

// SavedQuery, SavedQueryInput and SavedQueriesInput expose the slice-owned models without
// requiring callers to import an internal package.
type (
	SavedQuery        = services.SavedQuery
	SavedQueryInput   = services.SavedQueryInput
	SavedQueriesInput = services.SavedQueriesInput
)

// ExtensionSavedQueriesAdapter is the saved queries capability the OpenGraph extension upsert
// depends on. Built on the pool its writes are not atomic; NewTransactionAdapter returns a copy
// whose writes commit or roll back with the caller's transaction.
//
// Consumers declare their own interface, but it must name this type as NewTransactionAdapter's
// return type: Go has no covariant returns, and returning the concrete adapter would make the
// transaction-bound copy impossible to mock.
type ExtensionSavedQueriesAdapter interface {
	NewTransactionAdapter(transaction pgtransaction.Transaction) ExtensionSavedQueriesAdapter
	ReconcileExtensionSavedQueries(ctx context.Context, extensionID int32, savedQueriesInput SavedQueriesInput) (reconcile.Result[SavedQuery], error)
}

// extensionSavedQueriesAdapter exposes the saved queries service to other slices. The connection
// it runs on, pool or transaction, is fixed when it is built.
type extensionSavedQueriesAdapter struct {
	service *services.Service
}

// NewExtensionSavedQueriesAdapter returns a pool-backed saved queries adapter for the extension upsert.
func NewExtensionSavedQueriesAdapter(pool *pgxpool.Pool) ExtensionSavedQueriesAdapter {
	return extensionSavedQueriesAdapter{service: services.NewService(appdb.NewStore(pool))}
}

// NewTransactionAdapter builds an adapter whose service is derived from this one with its store
// bound to transaction, so its writes join the caller's transaction. The receiver is left unchanged.
func (s extensionSavedQueriesAdapter) NewTransactionAdapter(transaction pgtransaction.Transaction) ExtensionSavedQueriesAdapter {
	return extensionSavedQueriesAdapter{service: s.service.NewTransactionService(transaction)}
}

// ReconcileExtensionSavedQueries reconciles an extension's saved queries on the adapter's connection.
func (s extensionSavedQueriesAdapter) ReconcileExtensionSavedQueries(ctx context.Context, extensionID int32, savedQueriesInput SavedQueriesInput) (reconcile.Result[SavedQuery], error) {
	return s.service.ReconcileExtensionSavedQueries(ctx, extensionID, savedQueriesInput)
}

// Register builds the saved queries store, service and handlers on the pool and attaches the
// saved queries routes.
func Register(routerInst *router.Router, pool *pgxpool.Pool) {
	var (
		store      = appdb.NewStore(pool)
		service    = services.NewService(store)
		handlerSet = handlers.NewHandlersContainer(service, users.NewResolver())
	)

	routes.Register(routerInst, handlerSet)
}
