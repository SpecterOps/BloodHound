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
package routes

import (
	"fmt"

	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/server/featureflags"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/handlers"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
)

// Register attaches the extensions endpoints to the given router instance.
func Register(routerInst *router.Router, handlerSet *handlers.Handlers, featureFlags services.FeatureFlag) {
	var (
		permissions           = auth.Permissions()
		nodeKindRoute         = routerInst.GET(fmt.Sprintf("/api/v2/node-kinds/{%s}", handlers.URIPathVariableNodeKindID), handlerSet.GetNodeKindByID)
		relationshipKindRoute = routerInst.GET(fmt.Sprintf("/api/v2/relationship-kinds/{%s}", handlers.URIPathVariableRelationshipKindID), handlerSet.GetRelationshipKindByID)
	)

	routerInst.GET("/api/v2/extensions", handlerSet.ListExtensions).CheckFeatureFlag(featureFlags, featureflags.FeatureOpenGraphExtensionManagement).RequirePermissions(permissions.OpenGraphRead)
	routerInst.PUT("/api/v2/extensions", handlerSet.UpsertExtension).CheckFeatureFlag(featureFlags, featureflags.FeatureOpenGraphExtensionManagement).RequirePermissions(permissions.OpenGraphWrite)

	nodeKindRoute.RequirePermissions(permissions.GraphDBRead)
	relationshipKindRoute.RequirePermissions(permissions.GraphDBRead)
}
