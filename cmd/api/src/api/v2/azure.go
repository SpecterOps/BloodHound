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
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"

	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/api/bloodhoundgraph"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/utils"
	"github.com/specterops/bloodhound/packages/go/analysis/azure"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	azure_schema "github.com/specterops/bloodhound/packages/go/graphschema/azure"
	"github.com/specterops/dawgs/graph"
	"github.com/specterops/dawgs/ops"
)

const (
	relatedEntityReturnTypeList               = "list"
	relatedEntityReturnTypeGraph              = "graph"
	entityTypePathParameterName               = "entity_type"
	objectIDQueryParameterName                = "object_id"
	relatedEntityTypeQueryParameterName       = "related_entity_type"
	relatedEntityReturnTypeQueryParameterName = "type"

	entityTypeBase                         = "az-base"
	entityTypeUsers                        = "users"
	entityTypeGroups                       = "groups"
	entityTypeTenants                      = "tenants"
	entityTypeManagementGroups             = "management-groups"
	entityTypeSubscriptions                = "subscriptions"
	entityTypeResourceGroups               = "resource-groups"
	entityTypeVMs                          = "vms"
	entityTypeManagedClusters              = "managed-clusters"
	entityTypeContainerRegistries          = "container-registries"
	entityTypeWebApps                      = "web-apps"
	entityTypeLogicApps                    = "logic-apps"
	entityTypeAutomationAccounts           = "automation-accounts"
	entityTypeKeyVaults                    = "key-vaults"
	entityTypeDevices                      = "devices"
	entityTypeApplications                 = "applications"
	entityTypeVMScaleSets                  = "vm-scale-sets"
	entityTypeServicePrincipals            = "service-principals"
	entityTypeRoles                        = "roles"
	entityTypeFunctionApps                 = "function-apps"
	entityTypeDomainServices               = "domain-services"
	entityTypeFederatedIdentityCredentials = "federated-identity-credentials"
)

var (
	errBadRelatedEntityReturnType = errors.New("invalid return type requested for related entities")
	errParameterRequired          = errors.New("missing required parameter")
	ErrParameterRelatedEntityType = errors.New("invalid related entity type")
)

// graphRelatedEntityType retrieves the graph.PathSet connecting the anchor node to related nodes based on
// the provided related entity type (relationship category, e.g. outbound-control).
func graphRelatedEntityType(request *http.Request, graphDb graph.Database, options relatedEntityTypeOptions) (graph.PathSet, *api.ErrorWrapper) {
	var (
		pathSet  graph.PathSet
		err      error
		ctx      = request.Context()
		objectID = options.sourceObjectID
	)

	switch relatedEntityType := azure.RelatedEntityType(options.relatedEntityString); relatedEntityType {
	case azure.RelatedEntityTypeDescendentUsers, azure.RelatedEntityTypeDescendentGroups,
		azure.RelatedEntityTypeDescendentManagementGroups, azure.RelatedEntityTypeDescendentSubscriptions,
		azure.RelatedEntityTypeDescendentResourceGroups, azure.RelatedEntityTypeDescendentVirtualMachines,
		azure.RelatedEntityTypeDescendentKeyVaults, azure.RelatedEntityTypeDescendentApplications,
		azure.RelatedEntityTypeDescendentServicePrincipals, azure.RelatedEntityTypeDescendentDevices,
		azure.RelatedEntityTypeDescendentManagedClusters,
		azure.RelatedEntityTypeDescendentVMScaleSets,
		azure.RelatedEntityTypeDescendentContainerRegistries,
		azure.RelatedEntityTypeDescendentWebApps,
		azure.RelatedEntityTypeDescendentAutomationAccounts,
		azure.RelatedEntityTypeDescendentLogicApps, azure.RelatedEntityTypeDescendentFunctionApps:
		if pathSet, err = azure.ListEntityDescendentPaths(ctx, graphDb, relatedEntityType, options.sourceKind, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeActiveAssignments:
		if pathSet, err = azure.ListEntityActiveAssignmentPaths(ctx, graphDb, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypePIMAssignments:
		if pathSet, err = azure.ListEntityPIMAssignmentPaths(ctx, graphDb, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeRoleApprovers:
		if pathSet, err = azure.ListRoleApproverPaths(ctx, graphDb, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeVaultKeyReaders, azure.RelatedEntityTypeVaultSecretReaders, azure.RelatedEntityTypeVaultCertReaders, azure.RelatedEntityTypeVaultAllReaders:
		if pathSet, err = azure.ListKeyVaultReaderPaths(ctx, graphDb, relatedEntityType, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeGroupMembers:
		if pathSet, err = azure.ListEntityGroupMemberPaths(ctx, graphDb, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeGroupMembership:
		if pathSet, err = azure.ListEntityGroupMembershipPaths(ctx, graphDb, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeRoles:
		if pathSet, err = azure.ListEntityRolePaths(ctx, graphDb, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeEligibleAndApproverRoles:
		if pathSet, err = azure.ListEntityEligibleAndApproverRolePaths(ctx, graphDb, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeOutboundExecutionPrivileges:
		if pathSet, err = azure.ListEntityExecutionPrivilegePaths(ctx, graphDb, objectID, graph.DirectionOutbound); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeInboundExecutionPrivileges:
		if pathSet, err = azure.ListEntityExecutionPrivilegePaths(ctx, graphDb, objectID, graph.DirectionInbound); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeOutboundAbusableAppRoleAssignments:
		if pathSet, err = azure.ListEntityAbusableAppRoleAssignmentsPaths(ctx, graphDb, objectID, graph.DirectionOutbound); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeInboundAbusableAppRoleAssignments:
		if pathSet, err = azure.ListEntityAbusableAppRoleAssignmentsPaths(ctx, graphDb, objectID, graph.DirectionInbound); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeOutboundControl:
		if pathSet, err = azure.ListEntityObjectControlPaths(ctx, graphDb, objectID, graph.DirectionOutbound); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeInboundControl:
		if pathSet, err = azure.ListEntityObjectControlPaths(ctx, graphDb, objectID, graph.DirectionInbound); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	case azure.RelatedEntityTypeFederatedIdentityCredentials:
		if pathSet, err = azure.ListAppFederatedIdentityCredentialPaths(ctx, graphDb, objectID); err != nil {
			return nil, api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("error fetching related entity type %s: %v", options.relatedEntityString, err), request)
		}
	default:
		return nil, api.BuildErrorResponse(http.StatusNotFound, fmt.Sprintf("no matching related entity list type for %s", options.relatedEntityString), request)
	}

	return pathSet, nil
}

func nodeSetToOrderedSlice(nodeSet graph.NodeSet) []*graph.Node {
	nodes := nodeSet.Slice()

	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].ID > nodes[j].ID
	})

	return nodes
}

type relatedEntityTypeOptions struct {
	relatedEntityString string
	sourceKind          graph.Kind
	sourceObjectID      string
}

// listRelatedEntityType retrieves the graph.NodeSet related to the anchor node based on the provided relatedEntityType (relationship category, e.g. outbound-control)
func listRelatedEntityType(ctx context.Context, db graph.Database, options relatedEntityTypeOptions) (graph.NodeSet, error) {
	var (
		nodeSet  graph.NodeSet
		err      error
		objectID = options.sourceObjectID
	)

	// NOTE: All skip/limit passed to lower level queries is currently hardcoded to 0 so we can get the full dataset for pagination by the handler
	switch relatedEntityType := azure.RelatedEntityType(options.relatedEntityString); relatedEntityType {
	case azure.RelatedEntityTypeDescendentUsers, azure.RelatedEntityTypeDescendentGroups,
		azure.RelatedEntityTypeDescendentManagementGroups, azure.RelatedEntityTypeDescendentSubscriptions,
		azure.RelatedEntityTypeDescendentResourceGroups, azure.RelatedEntityTypeDescendentVirtualMachines,
		azure.RelatedEntityTypeDescendentKeyVaults, azure.RelatedEntityTypeDescendentApplications,
		azure.RelatedEntityTypeDescendentServicePrincipals, azure.RelatedEntityTypeDescendentDevices,
		azure.RelatedEntityTypeDescendentManagedClusters,
		azure.RelatedEntityTypeDescendentVMScaleSets,
		azure.RelatedEntityTypeDescendentContainerRegistries,
		azure.RelatedEntityTypeDescendentWebApps,
		azure.RelatedEntityTypeDescendentLogicApps, azure.RelatedEntityTypeDescendentFunctionApps,
		azure.RelatedEntityTypeDescendentAutomationAccounts:
		if nodeSet, err = azure.ListEntityDescendents(ctx, db, relatedEntityType, options.sourceKind, objectID, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeActiveAssignments:
		if nodeSet, err = azure.ListEntityActiveAssignments(ctx, db, objectID, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypePIMAssignments:
		if nodeSet, err = azure.ListEntityPIMAssignments(ctx, db, objectID, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeRoleApprovers:
		if nodeSet, err = azure.ListRoleApprovers(ctx, db, objectID, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeVaultKeyReaders, azure.RelatedEntityTypeVaultSecretReaders, azure.RelatedEntityTypeVaultCertReaders, azure.RelatedEntityTypeVaultAllReaders:
		if nodeSet, err = azure.ListKeyVaultReaders(ctx, db, relatedEntityType, objectID, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeGroupMembers:
		if nodeSet, err = azure.ListEntityGroupMembers(ctx, db, objectID, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeGroupMembership:
		if nodeSet, err = azure.ListEntityGroupMembership(ctx, db, objectID, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeRoles:
		if nodeSet, err = azure.ListEntityRoles(ctx, db, objectID, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeEligibleAndApproverRoles:
		if nodeSet, err = azure.ListEntityEligibleAndApproverRoles(ctx, db, objectID); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeOutboundExecutionPrivileges:
		if nodeSet, err = azure.ListEntityExecutionPrivileges(ctx, db, objectID, graph.DirectionOutbound, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeInboundExecutionPrivileges:
		if nodeSet, err = azure.ListEntityExecutionPrivileges(ctx, db, objectID, graph.DirectionInbound, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeOutboundAbusableAppRoleAssignments:
		if nodeSet, err = azure.ListEntityAbusableAppRoleAssignments(ctx, db, objectID, graph.DirectionOutbound, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeInboundAbusableAppRoleAssignments:
		if nodeSet, err = azure.ListEntityAbusableAppRoleAssignments(ctx, db, objectID, graph.DirectionInbound, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeOutboundControl:
		if nodeSet, err = azure.ListEntityObjectControl(ctx, db, objectID, graph.DirectionOutbound, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeInboundControl:
		if nodeSet, err = azure.ListEntityObjectControl(ctx, db, objectID, graph.DirectionInbound, 0, 0); err != nil {
			return nil, err
		}
	case azure.RelatedEntityTypeFederatedIdentityCredentials:
		if nodeSet, err = azure.ListAppFederatedIdentityCredentials(ctx, db, objectID, 0, 0); err != nil {
			return nil, err
		}
	default:
		return nil, ErrParameterRelatedEntityType
	}

	return nodeSet, nil
}

// GetAZRelatedEntities handles requests with a non-empty related_entity_type query parameter, retrieving the anchor's related nodes/paths
// and writing the response as a graph (type=graph) or paginated list (type=list).
func (s *Resources) GetAZRelatedEntities(ctx context.Context, response http.ResponseWriter, request *http.Request, objectID string, sourceKind graph.Kind, user model.User) {
	var (
		queryParams = request.URL.Query()
		returnType  = queryParams.Get(relatedEntityReturnTypeQueryParameterName)
		allowList   = ExtractEnvironmentIDsFromUser(&user)
	)

	// If return type isn't set, default to list
	if returnType == "" {
		returnType = relatedEntityReturnTypeList
	}

	if relatedEntityType := queryParams.Get(relatedEntityTypeQueryParameterName); relatedEntityType == "" {
		api.WriteErrorResponse(ctx, ErrBadQueryParameter(request, relatedEntityTypeQueryParameterName, errParameterRequired), response)
	} else if returnType != relatedEntityReturnTypeGraph && returnType != relatedEntityReturnTypeList {
		api.WriteErrorResponse(ctx, ErrBadQueryParameter(request, "type", errBadRelatedEntityReturnType), response)
	} else if skip, err := ParseSkipQueryParameter(queryParams, 0); err != nil {
		api.WriteErrorResponse(ctx, ErrBadQueryParameter(request, model.PaginationQueryParameterSkip, err), response)
	} else if limit, err := ParseLimitQueryParameter(queryParams, 100); err != nil {
		api.WriteErrorResponse(ctx, ErrBadQueryParameter(request, model.PaginationQueryParameterLimit, err), response)
	} else if primaryDisplayKinds, err := s.DB.GetPrimaryDisplayKinds(ctx); err != nil {
		api.HandleDatabaseError(request, response, err)
	} else if returnType == relatedEntityReturnTypeGraph {
		var (
			graphResponse map[string]any
			options       = relatedEntityTypeOptions{
				relatedEntityString: relatedEntityType,
				sourceObjectID:      objectID,
				sourceKind:          sourceKind,
			}
		)

		pathSet, apiErr := graphRelatedEntityType(request, s.Graph, options)
		if apiErr != nil {
			api.WriteErrorResponse(ctx, apiErr, response)
			return
		}

		// convert node paths to BloodhoundGraph nodes/edges; redact for ETAC if conditions apply
		if ShouldFilterForETAC(s.DogTags, user) {
			graphResponse = pathSetToBloodHoundGraphETAC(primaryDisplayKinds, pathSet, allowList)
		} else {
			graphResponse = bloodhoundgraph.PathSetToBloodHoundGraph(primaryDisplayKinds, pathSet)
		}

		api.WriteJSONResponse(ctx, graphResponse, http.StatusOK, response)
	} else {
		// handle the type=list response

		options := relatedEntityTypeOptions{
			relatedEntityString: relatedEntityType,
			sourceObjectID:      objectID,
			sourceKind:          sourceKind,
		}

		nodeSet, err := listRelatedEntityType(ctx, s.Graph, options)
		if err != nil {
			if errors.Is(err, ErrParameterRelatedEntityType) {
				api.WriteErrorResponse(ctx, api.BuildErrorResponse(http.StatusNotFound, fmt.Sprintf("no matching related entity list type for %s", relatedEntityType), request), response)
			} else if errors.Is(err, ops.ErrGraphQueryMemoryLimit) {
				api.WriteErrorResponse(ctx, api.BuildErrorResponse(http.StatusInternalServerError, "calculating the request results exceeded memory limitations due to the volume of objects involved", request), response)
			} else {
				api.WriteErrorResponse(ctx, api.BuildErrorResponse(http.StatusInternalServerError, "an unknown error occurred during the request", request), response)
			}
			return
		}

		// for type=list responses, if ETAC conditions apply, nodes outside the user's allowed environments are dropped, not redacted
		if ShouldFilterForETAC(s.DogTags, user) {
			nodeSet = filterNodeSetByETAC(nodeSet, allowList)
		}

		paginatedNodes, err := paginateNodes(nodeSet, skip, limit)
		if err != nil {
			api.WriteErrorResponse(ctx, api.BuildErrorResponse(
				http.StatusBadRequest, err.Error(), request), response)
			return
		}

		azureNodes := azure.FromGraphNodes(primaryDisplayKinds, paginatedNodes)
		api.WriteResponseWrapperWithPagination(ctx, azureNodes, limit, skip, nodeSet.Len(), http.StatusOK, response)
	}
}

// paginateNodes orders the nodes and returns the requested pagination, returning an error if skip or limit is invalid.
func paginateNodes(graphNodes graph.NodeSet, skip, limit int) ([]*graph.Node, error) {
	var nodeCount = len(graphNodes)

	if skip < 0 || skip > nodeCount {
		return nil, fmt.Errorf(utils.ErrorInvalidSkip, skip)
	}
	if limit < 0 {
		return nil, fmt.Errorf(utils.ErrorInvalidLimit, limit)
	}

	remainingNodeCount := nodeCount - skip
	end := skip + min(limit, remainingNodeCount)

	orderedNodes := nodeSetToOrderedSlice(graphNodes)
	paginatedNodes := orderedNodes[skip:end]

	return paginatedNodes, nil
}

// GetAZEntityInformation retrieves information for the Azure anchor node identified by entityType and objectID
// and optionally hydrates its entity-information count fields.
func GetAZEntityInformation(ctx context.Context, db database.Database, graphDb graph.Database, entityType, objectID string, hydrateCounts bool) (any, error) {
	primaryDisplayKinds, err := db.GetPrimaryDisplayKinds(ctx)
	if err != nil {
		return nil, fmt.Errorf("error fetching primary display kinds: %v", err)
	}

	switch entityType {
	case entityTypeBase:
		return azure.BaseEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeUsers:
		return azure.UserEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeGroups:
		return azure.GroupEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeTenants:
		return azure.TenantEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeManagementGroups:
		return azure.ManagementGroupEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeSubscriptions:
		return azure.SubscriptionEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeResourceGroups:
		return azure.ResourceGroupEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeVMs:
		return azure.VMEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeManagedClusters:
		return azure.ManagedClusterEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeContainerRegistries:
		return azure.ContainerRegistryEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeWebApps:
		return azure.WebAppEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeLogicApps:
		return azure.LogicAppEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeAutomationAccounts:
		return azure.AutomationAccountEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeKeyVaults:
		return azure.KeyVaultEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeDevices:
		return azure.DeviceEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeApplications:
		return azure.ApplicationEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeVMScaleSets:
		return azure.VMScaleSetEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeServicePrincipals:
		return azure.ServicePrincipalEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeRoles:
		return azure.RoleEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeFunctionApps:
		return azure.FunctionAppEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeDomainServices:
		return azure.DomainServiceEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	case entityTypeFederatedIdentityCredentials:
		return azure.FederatedIdentityCredentialEntityDetails(ctx, graphDb, primaryDisplayKinds, objectID, hydrateCounts)
	default:
		return nil, fmt.Errorf("unknown azure entity %s", entityType)
	}
}

// GetAZEntity handles Azure entity requests, returning the anchor node's information or its related entities when the related_entity_type query parameter is provided.
func (s *Resources) GetAZEntity(response http.ResponseWriter, request *http.Request) {
	var (
		requestVars = mux.Vars(request)
		queryVars   = request.URL.Query()
		entityType  = requestVars[entityTypePathParameterName]
	)

	user, isUser := auth.GetUserFromAuthCtx(bhctx.FromRequest(request).AuthCtx)
	if !isUser {
		slog.Error("Unable to get user from auth context")
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, api.ErrorResponseDetailsInternalServerError, request), response)
		return
	}

	if objectID := queryVars.Get(objectIDQueryParameterName); objectID == "" {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, fmt.Sprintf("query parameter %s is required", objectIDQueryParameterName), request), response)
	} else if azKind, err := azEntityParamToKind(entityType); err != nil {
		slog.WarnContext(request.Context(), "Could not determine AZ type from entityType request var",
			slog.String("entity_type", entityType),
			attr.Error(err))
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, api.ErrorResponseDetailsBadQueryParameterFilters, request), response)
	} else if hasAnchorNodeAccess, err := CheckUserHasAccessToNodeById(request.Context(), s.GraphQuery, s.DogTags, user, objectID, azKind); err != nil {
		slog.ErrorContext(request.Context(), "Error checking if user has access to node for ETAC", attr.Error(err))
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, api.ErrorResponseDetailsInternalServerError, request), response)
	} else if !hasAnchorNodeAccess {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusForbidden, api.ErrorResponseDetailsForbidden, request), response)
	} else if relatedEntityTypeStr := queryVars.Get(relatedEntityTypeQueryParameterName); relatedEntityTypeStr != "" {
		s.GetAZRelatedEntities(request.Context(), response, request, objectID, azKind, user)
	} else if includeCounts, err := api.ParseOptionalBool(queryVars.Get(api.QueryParameterIncludeCounts), true); err != nil {
		api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusBadRequest, api.ErrorResponseDetailsBadQueryParameterFilters, request), response)
	} else if entityInformation, err := GetAZEntityInformation( // this branch handles requests without related_entity_type by returning information about the anchor node
		request.Context(),
		s.DB,
		s.Graph,
		entityType,
		objectID,
		// count hydration is disabled for ETAC-restricted users since those counts are not ETAC-aware
		includeCounts && !ShouldFilterForETAC(s.DogTags, user)); err != nil {
		if graph.IsErrNotFound(err) {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusNotFound, "not found", request), response)
		} else {
			api.WriteErrorResponse(request.Context(), api.BuildErrorResponse(http.StatusInternalServerError, fmt.Sprintf("db error: %v", err), request), response)
		}
	} else {
		api.WriteBasicResponse(request.Context(), entityInformation, http.StatusOK, response)
	}
}

// azEntityParamToKind takes a string which is parsed from a user's request params and converts it to a known Azure kind
// For example: `az-base` becomes the Kind `AZBase`
func azEntityParamToKind(entityType string) (graph.Kind, error) {
	switch entityType {
	case entityTypeBase:
		return azure_schema.Entity, nil
	case entityTypeUsers:
		return azure_schema.User, nil

	case entityTypeGroups:
		return azure_schema.Group, nil

	case entityTypeTenants:
		return azure_schema.Tenant, nil

	case entityTypeManagementGroups:
		return azure_schema.ManagementGroup, nil

	case entityTypeSubscriptions:
		return azure_schema.Subscription, nil

	case entityTypeResourceGroups:
		return azure_schema.ResourceGroup, nil

	case entityTypeVMs:
		return azure_schema.VM, nil

	case entityTypeManagedClusters:
		return azure_schema.ManagedCluster, nil

	case entityTypeContainerRegistries:
		return azure_schema.ContainerRegistry, nil

	case entityTypeWebApps:
		return azure_schema.WebApp, nil

	case entityTypeLogicApps:
		return azure_schema.LogicApp, nil

	case entityTypeAutomationAccounts:
		return azure_schema.AutomationAccount, nil

	case entityTypeKeyVaults:
		return azure_schema.KeyVault, nil

	case entityTypeDevices:
		return azure_schema.Device, nil

	case entityTypeApplications:
		return azure_schema.App, nil

	case entityTypeVMScaleSets:
		return azure_schema.VMScaleSet, nil

	case entityTypeServicePrincipals:
		return azure_schema.ServicePrincipal, nil

	case entityTypeRoles:
		return azure_schema.Role, nil

	case entityTypeFunctionApps:
		return azure_schema.FunctionApp, nil

	case entityTypeDomainServices:
		return azure_schema.EntraDS, nil

	case entityTypeFederatedIdentityCredentials:
		return azure_schema.FederatedIdentityCredential, nil

	default:
		return nil, fmt.Errorf("unknown azure entity %s", entityType)
	}
}
