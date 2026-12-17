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

package services

import (
	"context"
	"fmt"

	"github.com/specterops/bloodhound/packages/go/reconcile"
)

// extensionSavedQueryOwnerID is the nil UUID. chk_saved_queries_extension_shape requires it as the
// owner of every extension-provided saved query.
const extensionSavedQueryOwnerID = "00000000-0000-0000-0000-000000000000"

// SavedQueriesInput is the set of saved queries an OpenGraph extension declares.
type SavedQueriesInput []SavedQueryInput

// SavedQueryInput is a saved query an OpenGraph extension declares. QueryKey identifies it across
// upserts of the same extension.
type SavedQueryInput struct {
	QueryKey    string
	Name        string
	Query       string
	Description string
	Category    string
}

// ReconcileExtensionSavedQueries makes an extension's stored saved queries match savedQueriesInput,
// matching on query key: stored queries missing from the input are deleted, matching ones are
// updated in place so their IDs survive, and new ones are created and made public.
//
// It is only atomic when the Database is bound to a transaction.
func (s *Service) ReconcileExtensionSavedQueries(ctx context.Context, extensionID int32, savedQueriesInput SavedQueriesInput) (reconcile.Result[SavedQuery], error) {
	if existingSavedQueries, err := s.database.GetSavedQueriesByExtensionID(ctx, extensionID); err != nil {
		return reconcile.Result[SavedQuery]{}, fmt.Errorf("fetching saved queries for extension %d: %w", extensionID, err)
	} else {
		return reconcile.Reconcile(ctx, savedQueriesInput, existingSavedQueries, s.extensionSavedQueryReconcileConfig(extensionID))
	}
}

// extensionSavedQueryReconcileConfig matches an extension's saved queries by query key and persists
// each change through the Database.
func (s *Service) extensionSavedQueryReconcileConfig(extensionID int32) reconcile.Config[SavedQueryInput, SavedQuery, string] {
	return reconcile.Config[SavedQueryInput, SavedQuery, string]{
		InputKey: func(input SavedQueryInput) string { return input.QueryKey },
		ExistingKey: func(existing SavedQuery) string {
			if existing.QueryKey == nil {
				return ""
			}
			return *existing.QueryKey
		},
		Create: func(ctx context.Context, input SavedQueryInput) (SavedQuery, error) {
			return s.createExtensionSavedQuery(ctx, extensionID, input)
		},
		Update: func(ctx context.Context, existing SavedQuery, input SavedQueryInput) (SavedQuery, error) {
			if updated, err := s.database.UpdateSavedQuery(ctx, existing.ID, input.Name, input.Query, input.Description, input.Category); err != nil {
				return SavedQuery{}, fmt.Errorf("updating extension saved query %q: %w", input.QueryKey, err)
			} else {
				return updated, nil
			}
		},
		Delete: func(ctx context.Context, existing SavedQuery) error {
			if err := s.database.DeleteSavedQuery(ctx, existing.ID); err != nil {
				return fmt.Errorf("deleting extension saved query %d: %w", existing.ID, err)
			}
			return nil
		},
	}
}

// createExtensionSavedQuery inserts an extension-owned saved query and makes it public, since
// extension queries are shared with every user.
func (s *Service) createExtensionSavedQuery(ctx context.Context, extensionID int32, input SavedQueryInput) (SavedQuery, error) {
	var queryKey = input.QueryKey

	if created, err := s.database.CreateSavedQuery(ctx, extensionSavedQueryOwnerID, input.Name, input.Query, input.Description, &extensionID, &queryKey, input.Category); err != nil {
		return SavedQuery{}, fmt.Errorf("creating extension saved query %q: %w", input.QueryKey, err)
	} else if _, err := s.database.CreateSavedQueryPermissionToPublic(ctx, created.ID); err != nil {
		return SavedQuery{}, fmt.Errorf("making extension saved query %q public: %w", input.QueryKey, err)
	} else {
		return created, nil
	}
}
