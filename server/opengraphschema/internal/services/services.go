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
	"github.com/specterops/bloodhound/packages/go/pgtransaction"
	"github.com/specterops/bloodhound/server/assetgrouptags"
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
	GetGraphSchemaNodeKindsByExtensionId(ctx context.Context, extensionID int32) ([]NodeKind, error)
	CreateGraphSchemaNodeKind(ctx context.Context, extensionID int32, nodeKind NodeInput) (NodeKind, error)
	UpdateGraphSchemaNodeKind(ctx context.Context, nodeKind NodeKind) (NodeKind, error)
	DeleteGraphSchemaNodeKind(ctx context.Context, nodeKindID int32) error
	CreateKindInfo(ctx context.Context, kindID int32, nodeKindID, relationshipKindID *int32, kindInfo KindInfoInput) (KindInfo, error)
	UpdateKindInfo(ctx context.Context, kindInfo KindInfo) (KindInfo, error)
	DeleteKindInfo(ctx context.Context, kindInfoID int32) error
	CreateCustomNodeKinds(ctx context.Context, customNodeKinds []CustomNodeKind) ([]CustomNodeKind, error)
	GetCustomNodeKinds(ctx context.Context) ([]CustomNodeKind, error)
	UpdateCustomNodeKind(ctx context.Context, customNodeKind CustomNodeKind) (CustomNodeKind, error)
	DeleteCustomNodeKind(ctx context.Context, kindName string) error
	GetGraphSchemaRelationshipKindsByExtensionId(ctx context.Context, extensionID int32) ([]RelationshipKind, error)
	CreateGraphSchemaRelationshipKind(ctx context.Context, extensionID int32, relationshipKind RelationshipKindInput) (RelationshipKind, error)
	UpdateGraphSchemaRelationshipKind(ctx context.Context, relationshipKind RelationshipKind) (RelationshipKind, error)
	DeleteGraphSchemaRelationshipKind(ctx context.Context, relationshipKindID int32) error
	CreateEnvironment(ctx context.Context, extensionID int32, environmentKindName, sourceKindName string) (Environment, error)
	UpdateEnvironment(ctx context.Context, environmentID int32, sourceKindName string) (Environment, error)
	DeleteEnvironment(ctx context.Context, environmentID int32) error
	CreatePrincipalKind(ctx context.Context, environmentID int32, principalKindName string) (EnvironmentPrincipalKind, error)
	GetPrincipalKindsByEnvironmentID(ctx context.Context, environmentID int32) ([]EnvironmentPrincipalKind, error)
	DeletePrincipalKind(ctx context.Context, environmentID, principalKindID int32) error
	GetFindingsByExtensionId(ctx context.Context, extensionID int32) ([]Finding, error)
	CreateFinding(ctx context.Context, findingType FindingType, extensionID int32, relationshipKindName, environmentKindName, name, displayName, pzDisplayName string) (Finding, error)
	UpdateFinding(ctx context.Context, findingID int32, findingInput FindingInput) (Finding, error)
	DeleteFinding(ctx context.Context, findingID int32) error
	CreateRemediation(ctx context.Context, findingID int32, shortDescription, longDescription, shortRemediation, longRemediation string) (Remediation, error)
	UpdateRemediation(ctx context.Context, findingID int32, shortDescription, longDescription, shortRemediation, longRemediation string) (Remediation, error)

	// BeginTransaction opens a transaction the service commits or rolls back.
	BeginTransaction(ctx context.Context) (pgtransaction.Transaction, error)
	// NewTransactionStore builds a Database whose operations run inside transaction.
	NewTransactionStore(transaction pgtransaction.Transaction) Database
}

type FeatureFlag interface {
	IsEnabled(ctx context.Context, key string) (bool, error)
}

// KindRefresher reloads the graph database's in-memory kind maps. The extension upsert calls it after
// committing so newly created kinds are usable right away.
type KindRefresher interface {
	RefreshKinds(ctx context.Context) error
}

// Service implements the OpenGraph schema use cases on top of a Database implementation.
type Service struct {
	db                           Database
	savedQueriesAdapterGenerator savedqueries.ExtensionSavedQueriesAdapterGenerator
	pzRulesAdapterGenerator      assetgrouptags.ExtensionPZRulesAdapterGenerator
	markdownValidator            *markdownValidator
	featureFlags                 FeatureFlag
	kindRefresher                KindRefresher
}

// NewService constructs a Service backed by the supplied Database implementation. The adapter generators
// let the extension upsert run the saved queries and PZ rules slices on its own transaction.
// The feature flag reader and kind refresher are used only by the extension upsert, so callers that never
// upsert may pass nil.
func NewService(databaseInterface Database, savedQueriesAdapterGenerator savedqueries.ExtensionSavedQueriesAdapterGenerator, pzRulesAdapterGenerator assetgrouptags.ExtensionPZRulesAdapterGenerator, featureFlags FeatureFlag, kindRefresher KindRefresher) *Service {
	return &Service{
		db:                           databaseInterface,
		savedQueriesAdapterGenerator: savedQueriesAdapterGenerator,
		pzRulesAdapterGenerator:      pzRulesAdapterGenerator,
		markdownValidator:            newMarkdownValidator(),
		featureFlags:                 featureFlags,
		kindRefresher:                kindRefresher,
	}
}
