// Copyright 2023 Specter Ops, Inc.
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

package v2

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/queries"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/packages/go/analysis"
	"github.com/specterops/bloodhound/packages/go/analysis/ad"
	"github.com/specterops/bloodhound/packages/go/analysis/edgecomposition"
	"github.com/specterops/bloodhound/packages/go/ein"
	"github.com/specterops/bloodhound/packages/go/graphschema/common"
	"github.com/specterops/dawgs/graph"
)

const (
	edgeParameterEdgeType   = "edge_type"
	edgeParameterSourceNode = "source_node"
	edgeParameterTargetNode = "target_node"
)

func (s *Resources) GetEdgeRelayTargets(response http.ResponseWriter, request *http.Request) {
	var (
		params = request.URL.Query()
	)

	if user, isUser := auth.GetUserFromAuthCtx(bhctx.FromRequest(request).AuthCtx); !isUser {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusForbidden, "unknown user", request), response)
	} else if edgeType, hasParameter := params[edgeParameterEdgeType]; !hasParameter {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected %s parameter to be set.", edgeParameterEdgeType), request), response)
	} else if sourceNode, hasParameter := params[edgeParameterSourceNode]; !hasParameter {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected %s parameter to be set.", edgeParameterSourceNode), request), response)
	} else if targetNode, hasParameter := params[edgeParameterTargetNode]; !hasParameter {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected %s parameter to be set.", edgeParameterTargetNode), request), response)
	} else if len(edgeType) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected only one %s.", edgeParameterEdgeType), request), response)
	} else if len(sourceNode) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected only one %s.", edgeParameterSourceNode), request), response)
	} else if len(targetNode) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected only one %s.", edgeParameterTargetNode), request), response)
	} else if kind, err := ein.ParseKind(edgeType[0]); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Invalid edge requested: %s", edgeType[0]), request), response)
	} else if startID, err := strconv.ParseInt(sourceNode[0], 10, 64); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Invalid value for startID: %s", sourceNode[0]), request), response)
	} else if endID, err := strconv.ParseInt(targetNode[0], 10, 64); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Invalid value for endID: %s", targetNode[0]), request), response)
	} else if apiError := validateNodeAccess(request, s.GraphQuery, s.DogTags, user, startID, endID); apiError != nil {
		api.WriteErrorResponse(request.Context(), apiError, response)
	} else if edge, err := analysis.FetchEdgeByStartAndEnd(request.Context(), s.Graph, graph.ID(startID), graph.ID(endID), kind); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Could not find edge matching criteria: %v", err), request), response)
	} else if nodeSet, err := ad.GetRelayTargets(request.Context(), s.Graph, edge); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("Error getting composition for edge: %v", err), request), response)
	} else if primaryDisplayKinds, err := s.DB.GetPrimaryDisplayKinds(request.Context()); err != nil {
		api.HandleDatabaseError(request, response, err)
	} else {
		unifiedGraph := model.NewUnifiedGraph()
		for _, node := range nodeSet {
			unifiedGraph.AddNode(primaryDisplayKinds, node, true)
		}

		if ShouldFilterForETAC(s.DogTags, user) {
			if filteredGraph, err := filterETACGraph(unifiedGraph, user); err != nil {
				api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, "error filtering graph for ETAC", request), response)
				return
			} else {
				unifiedGraph = filteredGraph
			}
		}

		api.WriteBasicResponse(request.Context(), unifiedGraph, http.StatusOK, response)
	}
}

func validateNodeAccess(request *http.Request, graphQuery queries.Graph, dogTagsService dogtags.Service, user model.User, startID, endID int64) *api.ErrorWrapper {
	if sourceGraphNode, err := graphQuery.FetchNodeByGraphId(request.Context(), graph.ID(startID)); err != nil {
		return api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request)
	} else if targetGraphNode, err := graphQuery.FetchNodeByGraphId(request.Context(), graph.ID(endID)); err != nil {
		return api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request)
	} else if sourceNodeObjectID, err := sourceGraphNode.Properties.Get(common.ObjectID.String()).String(); err != nil {
		return api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request)
	} else if targetNodeObjectID, err := targetGraphNode.Properties.Get(common.ObjectID.String()).String(); err != nil {
		return api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request)
	} else if hasSourceAccess, err := CheckUserHasAccessToNodeById(request.Context(), graphQuery, dogTagsService, user, sourceNodeObjectID, sourceGraphNode.Kinds[0]); err != nil {
		return api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request)
	} else if !hasSourceAccess {
		return api.BuildErrorResponse(http.StatusNotFound, "not found", request)
	} else if hasTargetAccess, err := CheckUserHasAccessToNodeById(request.Context(), graphQuery, dogTagsService, user, targetNodeObjectID, targetGraphNode.Kinds[0]); err != nil {
		return api.BuildErrorResponse(http.StatusBadRequest, err.Error(), request)
	} else if !hasTargetAccess {
		return api.BuildErrorResponse(http.StatusNotFound, "not found", request)
	}

	return nil
}

func (s *Resources) GetEdgeComposition(response http.ResponseWriter, request *http.Request) {
	var (
		params = request.URL.Query()
	)

	if edgeType, hasParameter := params[edgeParameterEdgeType]; !hasParameter {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected %s parameter to be set.", edgeParameterEdgeType), request), response)
	} else if sourceNode, hasParameter := params[edgeParameterSourceNode]; !hasParameter {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected %s parameter to be set.", edgeParameterSourceNode), request), response)
	} else if targetNode, hasParameter := params[edgeParameterTargetNode]; !hasParameter {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected %s parameter to be set.", edgeParameterTargetNode), request), response)
	} else if len(edgeType) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected only one %s.", edgeParameterEdgeType), request), response)
	} else if len(sourceNode) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected only one %s.", edgeParameterSourceNode), request), response)
	} else if len(targetNode) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected only one %s.", edgeParameterTargetNode), request), response)
	} else if kind, err := ein.ParseKind(edgeType[0]); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Invalid edge requested: %s", edgeType[0]), request), response)
	} else if startID, err := strconv.ParseInt(sourceNode[0], 10, 64); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Invalid value for startID: %s", sourceNode[0]), request), response)
	} else if endID, err := strconv.ParseInt(targetNode[0], 10, 64); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Invalid value for endID: %s", targetNode[0]), request), response)
	} else if edge, err := analysis.FetchEdgeByStartAndEnd(request.Context(), s.Graph, graph.ID(startID), graph.ID(endID), kind); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Could not find edge matching criteria: %v", err), request), response)
	} else if pathSet, err := edgecomposition.GetEdgeCompositionPath(request.Context(), s.Graph, edge); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("Error getting composition for edge: %v", err), request), response)
	} else if primaryDisplayKinds, err := s.DB.GetPrimaryDisplayKinds(request.Context()); err != nil {
		api.HandleDatabaseError(request, response, err)
	} else {
		unifiedGraph := model.NewUnifiedGraph()
		unifiedGraph.AddPathSet(primaryDisplayKinds, pathSet, true)
		api.WriteBasicResponse(request.Context(), unifiedGraph, http.StatusOK, response)
	}
}

func (s *Resources) GetEdgeACLInheritancePath(response http.ResponseWriter, request *http.Request) {
	var (
		params = request.URL.Query()
	)

	if user, isUser := auth.GetUserFromAuthCtx(bhctx.FromRequest(request).AuthCtx); !isUser {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusForbidden, "unknown user", request), response)
	} else if edgeType, hasParameter := params[edgeParameterEdgeType]; !hasParameter {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected %s parameter to be set.", edgeParameterEdgeType), request), response)
	} else if sourceNode, hasParameter := params[edgeParameterSourceNode]; !hasParameter {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected %s parameter to be set.", edgeParameterSourceNode), request), response)
	} else if targetNode, hasParameter := params[edgeParameterTargetNode]; !hasParameter {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected %s parameter to be set.", edgeParameterTargetNode), request), response)
	} else if len(edgeType) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected only one %s.", edgeParameterEdgeType), request), response)
	} else if len(sourceNode) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected only one %s.", edgeParameterSourceNode), request), response)
	} else if len(targetNode) > 1 {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Expected only one %s.", edgeParameterTargetNode), request), response)
	} else if kind, err := ein.ParseKind(edgeType[0]); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Invalid edge requested: %s", edgeType[0]), request), response)
	} else if startID, err := strconv.ParseInt(sourceNode[0], 10, 64); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Invalid value for startID: %s", sourceNode[0]), request), response)
	} else if endID, err := strconv.ParseInt(targetNode[0], 10, 64); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Invalid value for endID: %s", targetNode[0]), request), response)
	} else if apiError := validateNodeAccess(request, s.GraphQuery, s.DogTags, user, startID, endID); apiError != nil {
		api.WriteErrorResponse(request.Context(), apiError, response)
	} else if edge, err := analysis.FetchEdgeByStartAndEnd(request.Context(), s.Graph, graph.ID(startID), graph.ID(endID), kind); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("Could not find edge matching criteria: %v", err), request), response)
	} else if pathSet, err := ad.FetchACLInheritancePath(request.Context(), s.Graph, edge); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("Error getting ACL inheritance path for edge: %v", err), request), response)
	} else if primaryDisplayKinds, err := s.DB.GetPrimaryDisplayKinds(request.Context()); err != nil {
		api.HandleDatabaseError(request, response, err)
	} else {
		unifiedGraph := model.NewUnifiedGraph()
		unifiedGraph.AddPathSet(primaryDisplayKinds, pathSet, true)

		if ShouldFilterForETAC(s.DogTags, user) {
			if filteredGraph, err := filterETACGraph(unifiedGraph, user); err != nil {
				api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, "error filtering graph for ETAC", request), response)
				return
			} else {
				unifiedGraph = filteredGraph
			}
		}

		api.WriteBasicResponse(request.Context(), unifiedGraph, http.StatusOK, response)
	}
}
