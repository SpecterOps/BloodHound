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

package handlers

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/specterops/bloodhound/server/assetgroups/internal/services"
)

// AssetGroupSelectorView is the JSON shape returned by the asset group handlers for a
// selector. It is decoupled from services.AssetGroupSelector so the wire format can
// evolve independently of the domain model.
type AssetGroupSelectorView struct {
	AssetGroupID   int32        `json:"asset_group_id"`
	Name           string       `json:"name"`
	Selector       string       `json:"selector"`
	SystemSelector bool         `json:"system_selector"`
	ID             int32        `json:"id"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
	DeletedAt      sql.NullTime `json:"deleted_at"`
}

// BuildAssetGroupSelectorView projects a services.AssetGroupSelector into the view type
// the handlers return in their JSON envelope.
func BuildAssetGroupSelectorView(selector services.AssetGroupSelector) AssetGroupSelectorView {
	return AssetGroupSelectorView{
		AssetGroupID:   selector.AssetGroupID,
		Name:           selector.Name,
		Selector:       selector.Selector,
		SystemSelector: selector.SystemSelector,
		ID:             selector.ID,
		CreatedAt:      selector.CreatedAt,
		UpdatedAt:      selector.UpdatedAt,
		DeletedAt:      selector.DeletedAt,
	}
}

// AssetGroupView is the JSON shape returned by the asset group handlers for an asset group.
// The Selectors key is capitalized because the legacy model has no json tag for it and
// clients depend on that spelling.
type AssetGroupView struct {
	Name        string                   `json:"name"`
	Tag         string                   `json:"tag"`
	SystemGroup bool                     `json:"system_group"`
	Selectors   []AssetGroupSelectorView `json:"Selectors"`
	MemberCount int                      `json:"member_count"`
	ID          int32                    `json:"id"`
	CreatedAt   time.Time                `json:"created_at"`
	UpdatedAt   time.Time                `json:"updated_at"`
	DeletedAt   sql.NullTime             `json:"deleted_at"`
}

// BuildAssetGroupView projects a services.AssetGroup into the view type the handlers
// return in their JSON envelope.
func BuildAssetGroupView(assetGroup services.AssetGroup) AssetGroupView {
	var selectors = make([]AssetGroupSelectorView, 0, len(assetGroup.Selectors))
	for _, selector := range assetGroup.Selectors {
		selectors = append(selectors, BuildAssetGroupSelectorView(selector))
	}

	return AssetGroupView{
		Name:        assetGroup.Name,
		Tag:         assetGroup.Tag,
		SystemGroup: assetGroup.SystemGroup,
		Selectors:   selectors,
		MemberCount: assetGroup.MemberCount,
		ID:          assetGroup.ID,
		CreatedAt:   assetGroup.CreatedAt,
		UpdatedAt:   assetGroup.UpdatedAt,
		DeletedAt:   assetGroup.DeletedAt,
	}
}

// JSONView marshals the view to the byte slice expected by responses.WriteBasic,
// satisfying the responses.JSONViewer contract.
func (s AssetGroupView) JSONView() ([]byte, error) {
	return json.Marshal(s)
}
