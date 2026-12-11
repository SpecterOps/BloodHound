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
}

// SavedQueries is the saved queries slice capability the extension upsert needs.
type SavedQueries interface {
	ReconcileExtensionSavedQueries(ctx context.Context, extensionID int32, savedQueriesInput savedqueries.SavedQueriesInput) (reconcile.Result[savedqueries.SavedQuery], error)
}

type FeatureFlag interface {
	IsEnabled(ctx context.Context, key string) (bool, error)
}

// TransactionDependencies are a TransactionService's collaborators, all bound to one transaction.
type TransactionDependencies struct {
	Database     Database
	SavedQueries SavedQueries
}

// TransactionDependenciesFactory builds TransactionDependencies on transaction. The composition
// root supplies it, because only the composition root may construct stores and other slices'
// adapters.
type TransactionDependenciesFactory func(transaction pgtransaction.Transaction) TransactionDependencies

// Service implements the OpenGraph schema use cases on top of a pool-backed Database. Use cases
// that must be atomic begin a transaction and run their steps on a TransactionService.
type Service struct {
	db                             Database
	transactionDependenciesFactory TransactionDependenciesFactory
}

// NewService builds a Service on databaseInterface, keeping transactionDependenciesFactory to build
// a TransactionService whenever a use case opens a transaction.
func NewService(databaseInterface Database, transactionDependenciesFactory TransactionDependenciesFactory) *Service {
	return &Service{db: databaseInterface, transactionDependenciesFactory: transactionDependenciesFactory}
}

// TransactionService runs the steps of a use case that commit or roll back together. Every
// dependency it holds is bound to one transaction, so its methods cannot run outside of one.
type TransactionService struct {
	db           Database
	savedQueries SavedQueries
}

// newTransactionService builds a TransactionService from the composition root's factory on
// transaction. Its methods use s.db and s.savedQueries as usual and never see the transaction.
func (s *Service) newTransactionService(transaction pgtransaction.Transaction) *TransactionService {
	var dependencies = s.transactionDependenciesFactory(transaction)

	return &TransactionService{db: dependencies.Database, savedQueries: dependencies.SavedQueries}
}
