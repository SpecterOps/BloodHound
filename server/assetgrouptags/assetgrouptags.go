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

// Package assetgrouptags is the wireup module for the asset group tags feature. It composes
// the store and service so other feature slices can obtain a ready-to-use adapter
// without reaching into the persistence layer.
package assetgrouptags

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/packages/go/pgtransaction"
	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/appdb"
	"github.com/specterops/bloodhound/server/assetgrouptags/internal/services"
)

// ErrDuplicateAssetGroupTagSelectorName lets other slices recognise a rule name that is already taken.
var ErrDuplicateAssetGroupTagSelectorName = services.ErrDuplicateAssetGroupTagSelectorName

// AssetGroupTag is the domain representation of an asset group tag exposed to other
// feature slices. It aliases the internal services type so callers need not import the
// internal package.
type AssetGroupTag = services.AssetGroupTag

// AssetGroupTagsRequestAdapter is the exported asset group tags capability other feature slices
// depend on. It is satisfied by the internal service constructed by
// NewAssetGroupTagsRequestAdapter.
type AssetGroupTagsRequestAdapter interface {
	ResolveTagIDsWithFallback(ctx context.Context, maybeAssetGroupTagID string) ([]int, error)
	GetTierZeroTag(ctx context.Context) (AssetGroupTag, error)
}

// NewAssetGroupTagsRequestAdapter builds a ready-to-use asset group tags adapter backed by the
// pgx pool, wiring the store and service together so callers obtain the service without
// reaching into the persistence layer.
func NewAssetGroupTagsRequestAdapter(pool *pgxpool.Pool) AssetGroupTagsRequestAdapter {
	return services.NewService(appdb.NewStore(pool))
}

// AssetGroupTagSelector, SelectorSeed, SelectorType, PZRuleInput and PZRulesInput expose the
// slice-owned models without requiring callers to import an internal package.
type (
	AssetGroupTagSelector = services.AssetGroupTagSelector
	SelectorSeed          = services.SelectorSeed
	SelectorType          = services.SelectorType
	PZRuleInput           = services.PZRuleInput
	PZRulesInput          = services.PZRulesInput
)

// ExtensionPZRulesAdapterGenerator lets other slices build a PZ rules adapter on their own transaction.
type ExtensionPZRulesAdapterGenerator interface {
	NewTransactionAdapter(transaction pgtransaction.Transaction) ExtensionPZRulesAdapter
}

type extensionPZRulesAdapterGenerator struct{}

// NewExtensionPZRulesAdapterGenerator returns the generator other slices use to build
// transaction-bound PZ rules adapters.
func NewExtensionPZRulesAdapterGenerator() extensionPZRulesAdapterGenerator {
	return extensionPZRulesAdapterGenerator{}
}

// ExtensionPZRulesAdapter reconciles an extension's PZ rules inside the transaction it was generated with.
type ExtensionPZRulesAdapter interface {
	ReconcileExtensionPZRules(ctx context.Context, extensionID int32, pzRulesInput PZRulesInput) (reconcile.Result[AssetGroupTagSelector], error)
}

type extensionPZRulesAdapter struct {
	service *services.Service
}

// NewTransactionAdapter builds an adapter whose store runs on transaction.
func (s extensionPZRulesAdapterGenerator) NewTransactionAdapter(transaction pgtransaction.Transaction) ExtensionPZRulesAdapter {
	return extensionPZRulesAdapter{service: services.NewService(appdb.NewStore(transaction))}
}

// ReconcileExtensionPZRules reconciles an extension's PZ rules on the adapter's transaction.
func (s extensionPZRulesAdapter) ReconcileExtensionPZRules(ctx context.Context, extensionID int32, pzRulesInput PZRulesInput) (reconcile.Result[AssetGroupTagSelector], error) {
	return s.service.ReconcileExtensionPZRules(ctx, extensionID, pzRulesInput)
}
