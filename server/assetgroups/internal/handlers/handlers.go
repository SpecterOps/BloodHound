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

//go:generate go tool mockery

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	"github.com/specterops/bloodhound/packages/go/responses"
	"github.com/specterops/bloodhound/server/assetgroups/internal/services"
)

// AssetGroups defines the asset group service boundary for the asset group handlers package.
type AssetGroups interface {
	GetAssetGroup(ctx context.Context, id int32) (services.AssetGroup, error)
}

// Handlers is a dependency injection container for asset group handlers.
type Handlers struct {
	assetGroups AssetGroups
}

// NewHandlersContainer initializes the Handlers dependency injection container
func NewHandlersContainer(assetGroups AssetGroups) *Handlers {
	return &Handlers{
		assetGroups: assetGroups,
	}
}

// GetAssetGroup returns the asset group for the id in the request path.
func (s *Handlers) GetAssetGroup(response http.ResponseWriter, request *http.Request) {
	var (
		ctx             = request.Context()
		rawAssetGroupID = mux.Vars(request)[api.URIPathVariableAssetGroupID]
	)

	// Parsed with Atoi + int32 cast like the legacy handler, so out-of-range ids wrap around.
	assetGroupID, err := strconv.Atoi(rawAssetGroupID)
	if err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, api.ErrorResponseDetailsIDMalformed, response)
		return
	}

	assetGroup, err := s.assetGroups.GetAssetGroup(ctx, int32(assetGroupID))
	if err != nil {
		handleAssetGroupsError(ctx, err, response)
		return
	}

	responses.WriteBasic(ctx, BuildAssetGroupView(assetGroup), http.StatusOK, response)
}

// handleAssetGroupsError maps service-layer sentinels to HTTP status codes.
func handleAssetGroupsError(ctx context.Context, err error, response http.ResponseWriter) {
	if errors.Is(err, services.ErrNotFound) {
		responses.WriteError(ctx, http.StatusNotFound, api.ErrorResponseDetailsResourceNotFound, response)
	} else if errors.Is(err, context.DeadlineExceeded) {
		responses.WriteError(ctx, http.StatusInternalServerError, api.ErrorResponseRequestTimeout, response)
	} else {
		slog.Error("Unexpected database error", attr.Error(err))
		responses.WriteError(ctx, http.StatusInternalServerError, api.ErrorResponseDetailsInternalServerError, response)
	}
}
