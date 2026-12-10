// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0

package services

//go:generate go tool mockery

import (
	"context"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/specterops/bloodhound/server/pgtransaction"
	"github.com/specterops/bloodhound/server/savedqueries"
)

// Database describes the persistence capabilities the opengraphschema Service requires.
type Database interface {
	ListExtensions(ctx context.Context, extensionFilters params.Filters, sort params.SortItems, skip, limit int) ([]Extension, int, error)
	ListEnvironments(ctx context.Context, filters params.Filters, sort params.SortItems, skip, limit int) ([]Environment, int, error)
	GetNodeKind(ctx context.Context, id int32) (NodeKind, error)
	GetKindInfos(ctx context.Context, kindName string) ([]KindInfo, error)
	GetExtension(ctx context.Context, id int32) (Extension, error)
	GetRelationshipKind(ctx context.Context, id int32) (RelationshipKind, error)
	CreateExtension(ctx context.Context, extension Extension) (Extension, error)
	UpdateExtension(ctx context.Context, extension Extension) (Extension, error)

	// BeginTransaction opens a transaction the service commits or rolls back.
	BeginTransaction(ctx context.Context) (pgtransaction.Transaction, error)
	// NewTransactionStore builds a Database whose operations run inside transaction.
	NewTransactionStore(transaction pgtransaction.Transaction) Database
}

type SavedQueriesFactory interface {
	NewTransactionAdapter(transaction pgtransaction.Transaction) savedqueries.ExtensionSavedQueriesAdapter
}

type SavedQueries interface {
	ReconcileExtensionSavedQueries(ctx context.Context, extensionID int32, savedQueriesInput savedqueries.SavedQueriesInput) (reconcile.Result[savedqueries.SavedQuery], error)
}

type FeatureFlag interface {
	IsEnabled(ctx context.Context, key string) (bool, error)
}

// Service implements the OpenGraph schema use cases on top of a Database implementation.
type Service struct {
	db                  Database
	savedQueriesFactory SavedQueriesFactory
}

// NewService constructs a Service backed by the supplied Database implementation and the saved
// queries adapter the extension upsert reconciles through.
func NewService(databaseInterface Database, savedQueriesFactory SavedQueriesFactory) *Service {
	return &Service{db: databaseInterface, savedQueriesFactory: savedQueriesFactory}
}

type TransactionService struct {
	db           Database
	savedQueries SavedQueries
}

// newTransactionService builds a Service whose store and cross-slice adapters are new instances
// bound to transaction. Methods called on it use s.db and s.savedQueries as usual and never see
// the transaction; this is the only place it is bound.
func (s *Service) newTransactionService(transaction pgtransaction.Transaction) *TransactionService {
	return &TransactionService{
		db:           s.db.NewTransactionStore(transaction),
		savedQueries: s.savedQueriesFactory.NewTransactionAdapter(transaction),
	}
}
