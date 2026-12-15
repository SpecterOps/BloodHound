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

package azure

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/specterops/bloodhound/packages/go/analysis/hybrid"
	"github.com/specterops/bloodhound/packages/go/analysis/post"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	"github.com/specterops/bloodhound/packages/go/bhlog/measure"
	"github.com/specterops/bloodhound/packages/go/graphschema/azure"
	"github.com/specterops/bloodhound/packages/go/graphschema/common"
	"github.com/specterops/dawgs/cardinality"
	"github.com/specterops/dawgs/graph"
	"github.com/specterops/dawgs/ops"
	"github.com/specterops/dawgs/query"
)

func AddMemberAllGroupsTargetRoles() []string {
	return []string{
		azure.CompanyAdministratorRole,
		azure.PrivilegedRoleAdministratorRole,
	}
}

func AddMemberGroupNotRoleAssignableTargetRoles() []string {
	return []string{
		azure.GroupsAdministratorRole,
		azure.DirectoryWritersRole,
		azure.IdentityGovernanceAdministrator,
		azure.UserAccountAdministratorRole,
		azure.IntuneServiceAdministratorRole,
		azure.KnowledgeAdministratorRole,
		azure.KnowledgeManagerRole,
	}
}

func ResetPasswordRoleIDs() []string {
	return []string{
		azure.CompanyAdministratorRole,
		azure.PrivilegedAuthenticationAdministratorRole,
		azure.PartnerTier2SupportRole,
		azure.HelpdeskAdministratorRole,
		azure.AuthenticationAdministratorRole,
		azure.UserAccountAdministratorRole,
		azure.PasswordAdministratorRole,
		azure.PartnerTier1SupportRole,
	}
}

func AddSecretRoleIDs() []string {
	return []string{
		azure.ApplicationAdministratorRole,
		azure.CloudApplicationAdministratorRole,
	}
}

func AddOwnerRoleIDs() []string {
	return []string{
		azure.HybridIdentityAdministratorRole,
		azure.PartnerTier1SupportRole,
		azure.PartnerTier2SupportRole,
		azure.DirectorySynchronizationAccountsRole,
	}
}

func HelpdeskAdministratorPasswordResetTargetRoles() []string {
	return []string{
		azure.ReportsReaderRole,
		azure.MessageCenterReaderRole,
		azure.HelpdeskAdministratorRole,
		azure.GuestInviterRole,
		azure.DirectoryReadersRole,
		azure.PasswordAdministratorRole,
		azure.UsageSummaryReportsReaderRole,
	}
}

func AuthenticationAdministratorPasswordResetTargetRoles() []string {
	return []string{
		azure.AuthenticationAdministratorRole,
		azure.ReportsReaderRole,
		azure.MessageCenterReaderRole,
		azure.GuestInviterRole,
		azure.DirectoryReadersRole,
		azure.PasswordAdministratorRole,
		azure.UsageSummaryReportsReaderRole,
	}
}

func UserAdministratorPasswordResetTargetRoles() []string {
	return []string{
		azure.UserAccountAdministratorRole,
		azure.ReportsReaderRole,
		azure.MessageCenterReaderRole,
		azure.HelpdeskAdministratorRole,
		azure.GuestInviterRole,
		azure.DirectoryReadersRole,
		azure.PasswordAdministratorRole,
		azure.UsageSummaryReportsReaderRole,
		azure.GroupsAdministratorRole,
	}
}

func PasswordAdministratorPasswordResetTargetRoles() []string {
	return []string{
		azure.PasswordAdministratorRole,
		azure.GuestInviterRole,
		azure.DirectoryReadersRole,
	}
}

func IsWindowsDevice(node *graph.Node) (bool, error) {
	if os, err := node.Properties.Get(common.OperatingSystem.String()).String(); err != nil {
		if graph.IsErrPropertyNotFound(err) {
			return false, nil
		}

		return false, err
	} else {
		return strings.Contains(strings.ToLower(os), "windows"), nil
	}
}

func EndNodes(tx graph.Transaction, root *graph.Node, relationship graph.Kind, nodeKinds ...graph.Kind) (graph.NodeSet, error) {
	return ops.FetchEndNodes(tx.Relationships().Filterf(func() graph.Criteria {
		return query.And(
			query.InIDs(query.StartID(), root.ID),
			query.Kind(query.Relationship(), relationship),
			query.KindIn(query.End(), nodeKinds...),
		)
	}))
}

func fetchTenantContainsReadWriteAllGroupRelationships(tx graph.Transaction, tenant *graph.Node) ([]*graph.Relationship, error) {
	return ops.FetchRelationships(tx.Relationships().Filterf(func() graph.Criteria {
		return query.And(
			query.InIDs(query.StartID(), tenant.ID),
			query.Kind(query.Relationship(), azure.Contains),
			query.KindIn(query.End(), azure.Group),
			query.Equals(query.EndProperty(azure.IsAssignableToRole.String()), false),
		)
	}))
}

func fetchTenantContainsRelationships(tx graph.Transaction, tenant *graph.Node, nodeKinds ...graph.Kind) ([]*graph.Relationship, error) {
	return ops.FetchRelationships(tx.Relationships().Filterf(func() graph.Criteria {
		return query.And(
			query.InIDs(query.StartID(), tenant.ID),
			query.Kind(query.Relationship(), azure.Contains),
			query.KindIn(query.End(), nodeKinds...),
		)
	}))
}

// fetchReadWriteServicePrincipals returns the service principals that hold the given MS Graph permission against any of
// the given target service principals.
func fetchReadWriteServicePrincipals(tx graph.Transaction, relationship graph.Kind, targetIDs []graph.ID) (graph.NodeSet, error) {
	return ops.FetchStartNodes(tx.Relationships().Filterf(func() graph.Criteria {
		return query.And(
			query.Kind(query.Start(), azure.ServicePrincipal),
			query.Kind(query.Relationship(), relationship),
			query.Kind(query.End(), azure.ServicePrincipal),
			query.InIDs(query.EndID(), targetIDs...),
		)
	}))
}

// aggregateSourceReadWriteServicePrincipals returns the service principals that hold the given MS Graph permission
// against any service principal contained by the tenant. All tenant service principals are matched in a single query
// rather than one query per service principal, which does not scale for tenants with millions of service principals.
func aggregateSourceReadWriteServicePrincipals(tx graph.Transaction, tenantContainsServicePrincipalRelationships []*graph.Relationship, relationship graph.Kind) (graph.NodeSet, error) {
	defer measure.LogAndMeasure(
		slog.LevelInfo,
		"Fetching source service principals for MS Graph permission",
		attr.Namespace("analysis"),
		attr.Function("aggregateSourceReadWriteServicePrincipals"),
		attr.Scope("routine"),
		slog.String("permission", relationship.String()),
		slog.Int("num_target_service_principals", len(tenantContainsServicePrincipalRelationships)),
	)()

	if len(tenantContainsServicePrincipalRelationships) == 0 {
		return graph.NewNodeSet(), nil
	}

	targetIDs := make([]graph.ID, 0, len(tenantContainsServicePrincipalRelationships))

	for _, tenantContainsServicePrincipalRelationship := range tenantContainsServicePrincipalRelationships {
		targetIDs = append(targetIDs, tenantContainsServicePrincipalRelationship.EndID)
	}

	return fetchReadWriteServicePrincipals(tx, relationship, targetIDs)
}

var appRoleAssignmentPostProcessedEdges = graph.Kinds{
	azure.AZMGAddSecret,
	azure.AZMGAddOwner,
	azure.AZMGGrantAppRoles,
	azure.AZMGAddMember,
	azure.AZMGGrantRole,
	azure.AddSecret,
}

func AppRoleAssignments(ctx context.Context, db graph.Database) (*post.AtomicPostProcessingStats, error) {
	defer measure.ContextLogAndMeasure(
		ctx,
		slog.LevelInfo,
		"Post-processing App Role Assignments",
		attr.Namespace("analysis"),
		attr.Function("AppRoleAssignments"),
		attr.Scope("process"),
	)()

	// Clear old post-processed edges that will not have a `firstseen` property
	if err := post.MigrationForDCAPostProcessedEdges(ctx, db, appRoleAssignmentPostProcessedEdges); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	}

	// Pull a subgraph to compare against for tracking changes
	if appRoleAssignmentTracker, err := post.FetchTracker(ctx, db, appRoleAssignmentPostProcessedEdges); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	} else if tenants, err := FetchTenants(ctx, db); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	} else {
		sink := post.NewFilteredRelationshipSink(ctx, "Azure App Role Assignments Post Processing", db, appRoleAssignmentTracker)
		defer sink.Abort()

		slog.InfoContext(
			ctx,
			"Post-processing App Role Assignments for tenants",
			attr.Namespace("analysis"),
			attr.Function("AppRoleAssignments"),
			attr.Scope("process"),
			slog.Int("num_tenants", tenants.Len()),
		)

		for _, tenant := range tenants {
			if err := postAppRoleAssignmentsForTenant(ctx, db, sink, tenant); err != nil {
				return &post.AtomicPostProcessingStats{}, errors.Join(err, sink.Abort())
			}
		}

		return sink.Stats(), sink.Done()
	}
}

// tenantReadWriteAllGroupTargets fetches the non-role-assignable groups contained by a tenant at most once. The groups
// are targeted by the Directory.ReadWrite.All, Group.ReadWrite.All and GroupMember.ReadWrite.All post-processing steps,
// and are only fetched once a step has source service principals to create edges from.
type tenantReadWriteAllGroupTargets struct {
	tenant        *graph.Node
	relationships []*graph.Relationship
	fetched       bool
}

func (s *tenantReadWriteAllGroupTargets) Fetch(ctx context.Context, tx graph.Transaction) ([]*graph.Relationship, error) {
	if s.fetched {
		return s.relationships, nil
	}

	measureDone := measure.ContextLogAndMeasureWithResults(
		ctx,
		slog.LevelInfo,
		"Fetching tenant groups targeted by MS Graph ReadWrite.All permissions",
		attr.Namespace("analysis"),
		attr.Function("fetchTenantContainsReadWriteAllGroupRelationships"),
		attr.Scope("routine"),
		slog.Int64("tenant_id", s.tenant.ID.Int64()),
	)

	relationships, err := fetchTenantContainsReadWriteAllGroupRelationships(tx, s.tenant)
	if err != nil {
		measureDone(slog.String("outcome", "failed"), attr.Error(err))
		return nil, err
	}

	measureDone(slog.Int("num_groups", len(relationships)))

	s.relationships, s.fetched = relationships, true
	return s.relationships, nil
}

func postAppRoleAssignmentsForTenant(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, tenant *graph.Node) error {
	var (
		numTenantServicePrincipals = 0
		numTenantApplications      = 0
		groupTargets               = &tenantReadWriteAllGroupTargets{tenant: tenant}
		measureDone                = measure.ContextLogAndMeasureWithResults(
			ctx,
			slog.LevelInfo,
			"Post-processing App Role Assignments for tenant",
			attr.Namespace("analysis"),
			attr.Function("postAppRoleAssignmentsForTenant"),
			attr.Scope("routine"),
			slog.Int64("tenant_id", tenant.ID.Int64()),
		)
	)

	defer func() {
		measureDone(slog.Int("num_service_principals", numTenantServicePrincipals), slog.Int("num_applications", numTenantApplications))
	}()

	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		// Fetch the tenant's service principals and applications once; they are the source lookup and target set for
		// several of the steps below.
		fetchMeasureDone := measure.ContextLogAndMeasureWithResults(
			ctx,
			slog.LevelInfo,
			"Fetching tenant service principals and applications",
			attr.Namespace("analysis"),
			attr.Function("fetchTenantContainsRelationships"),
			attr.Scope("routine"),
			slog.Int64("tenant_id", tenant.ID.Int64()),
		)

		tenantContainsServicePrincipalRelationships, err := fetchTenantContainsRelationships(tx, tenant, azure.ServicePrincipal)
		if err != nil {
			fetchMeasureDone(slog.String("outcome", "failed"), attr.Error(err))
			return err
		}

		tenantContainsAppRelationships, err := fetchTenantContainsRelationships(tx, tenant, azure.App)
		if err != nil {
			fetchMeasureDone(slog.String("outcome", "failed"), attr.Error(err), slog.Int("num_service_principals", len(tenantContainsServicePrincipalRelationships)))
			return err
		}

		numTenantServicePrincipals, numTenantApplications = len(tenantContainsServicePrincipalRelationships), len(tenantContainsAppRelationships)
		fetchMeasureDone(slog.Int("num_service_principals", numTenantServicePrincipals), slog.Int("num_applications", numTenantApplications))

		steps := []struct {
			name string
			run  func() error
		}{
			{"postAZMGApplicationReadWriteAllEdges", func() error {
				return postAZMGApplicationReadWriteAllEdges(ctx, db, sink, tenantContainsServicePrincipalRelationships, tenantContainsAppRelationships)
			}},
			{"postAZMGAppRoleAssignmentReadWriteAllEdges", func() error {
				return postAZMGAppRoleAssignmentReadWriteAllEdges(ctx, db, sink, tenant, tenantContainsServicePrincipalRelationships)
			}},
			{"postAZMGDirectoryReadWriteAllEdges", func() error {
				return postAZMGDirectoryReadWriteAllEdges(ctx, db, sink, groupTargets, tenantContainsServicePrincipalRelationships)
			}},
			{"postAZMGGroupReadWriteAllEdges", func() error {
				return postAZMGGroupReadWriteAllEdges(ctx, db, sink, groupTargets, tenantContainsServicePrincipalRelationships)
			}},
			{"postAZMGGroupMemberReadWriteAllEdges", func() error {
				return postAZMGGroupMemberReadWriteAllEdges(ctx, db, sink, groupTargets, tenantContainsServicePrincipalRelationships)
			}},
			{"postAZMGRoleManagementReadWriteDirectoryEdges", func() error {
				return postAZMGRoleManagementReadWriteDirectoryEdges(ctx, db, sink, tenant, tenantContainsServicePrincipalRelationships)
			}},
			{"postAZMGServicePrincipalEndpointReadWriteAllEdges", func() error {
				return postAZMGServicePrincipalEndpointReadWriteAllEdges(ctx, db, sink, tenantContainsServicePrincipalRelationships)
			}},
			{"postAddSecret", func() error {
				return postAddSecret(ctx, db, sink, tenant, tenantContainsServicePrincipalRelationships, tenantContainsAppRelationships)
			}},
		}

		for _, step := range steps {
			stepMeasureDone := measure.ContextLogAndMeasureWithResults(
				ctx,
				slog.LevelInfo,
				"Post-processing App Role Assignments step",
				attr.Namespace("analysis"),
				attr.Function(step.name),
				attr.Scope("routine"),
				slog.Int64("tenant_id", tenant.ID.Int64()),
			)

			if err := step.run(); err != nil {
				stepMeasureDone(slog.String("outcome", "failed"), attr.Error(err))
				return err
			}

			stepMeasureDone()
		}

		return nil
	})
}

func postAZMGApplicationReadWriteAllEdges(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, tenantContainsServicePrincipalRelationships []*graph.Relationship, tenantContainsAppRelationships []*graph.Relationship) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if sourceNodes, err := aggregateSourceReadWriteServicePrincipals(tx, tenantContainsServicePrincipalRelationships, azure.ApplicationReadWriteAll); err != nil {
			return err
		} else {
			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAZMGApplicationReadWriteAllEdges"),
				attr.Scope("routine"),
				slog.String("permission", azure.ApplicationReadWriteAll.String()),
				slog.Int("num_sources", sourceNodes.Len()),
				slog.Int("num_targets", len(tenantContainsServicePrincipalRelationships)+len(tenantContainsAppRelationships)),
			)

			// Service principals and applications are both targets
			for _, targetRelationships := range [][]*graph.Relationship{tenantContainsServicePrincipalRelationships, tenantContainsAppRelationships} {
				for _, targetRelationship := range targetRelationships {
					for _, sourceNode := range sourceNodes {
						sink.Submit(ctx, post.EnsureRelationshipJob{
							FromID: sourceNode.ID,
							ToID:   targetRelationship.EndID,
							Kind:   azure.AZMGAddSecret,
						})

						sink.Submit(ctx, post.EnsureRelationshipJob{
							FromID: sourceNode.ID,
							ToID:   targetRelationship.EndID,
							Kind:   azure.AZMGAddOwner,
						})
					}
				}
			}
		}

		return nil
	})
}

func postAZMGAppRoleAssignmentReadWriteAllEdges(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, tenant *graph.Node, tenantContainsServicePrincipalRelationships []*graph.Relationship) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if sourceNodes, err := aggregateSourceReadWriteServicePrincipals(tx, tenantContainsServicePrincipalRelationships, azure.AppRoleAssignmentReadWriteAll); err != nil {
			return err
		} else {
			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAZMGAppRoleAssignmentReadWriteAllEdges"),
				attr.Scope("routine"),
				slog.String("permission", azure.AppRoleAssignmentReadWriteAll.String()),
				slog.Int("num_sources", sourceNodes.Len()),
			)

			// The target is the tenant itself, so each source needs a single edge. Sources are only found when the tenant
			// contains at least one service principal.
			for _, sourceNode := range sourceNodes {
				sink.Submit(ctx, post.EnsureRelationshipJob{
					FromID: sourceNode.ID,
					ToID:   tenant.ID,
					Kind:   azure.AZMGGrantAppRoles,
				})
			}
		}

		return nil
	})
}

func postAZMGDirectoryReadWriteAllEdges(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, groupTargets *tenantReadWriteAllGroupTargets, tenantContainsServicePrincipalRelationships []*graph.Relationship) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if sourceNodes, err := aggregateSourceReadWriteServicePrincipals(tx, tenantContainsServicePrincipalRelationships, azure.DirectoryReadWriteAll); err != nil {
			return err
		} else if sourceNodes.Len() == 0 {
			// Without sources there are no edges to submit, so avoid fetching the tenant's groups.
			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAZMGDirectoryReadWriteAllEdges"),
				attr.Scope("routine"),
				slog.String("permission", azure.DirectoryReadWriteAll.String()),
				slog.Int("num_sources", 0),
			)

			return nil
		} else if tenantContainsGroupRelationships, err := groupTargets.Fetch(ctx, tx); err != nil {
			return err
		} else {
			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAZMGDirectoryReadWriteAllEdges"),
				attr.Scope("routine"),
				slog.String("permission", azure.DirectoryReadWriteAll.String()),
				slog.Int("num_sources", sourceNodes.Len()),
				slog.Int("num_targets", len(tenantContainsGroupRelationships)),
			)

			for _, tenantContainsGroupRelationship := range tenantContainsGroupRelationships {
				for _, sourceNode := range sourceNodes {
					sink.Submit(ctx, post.EnsureRelationshipJob{
						FromID: sourceNode.ID,
						ToID:   tenantContainsGroupRelationship.EndID,
						Kind:   azure.AZMGAddMember,
					})

					sink.Submit(ctx, post.EnsureRelationshipJob{
						FromID: sourceNode.ID,
						ToID:   tenantContainsGroupRelationship.EndID,
						Kind:   azure.AZMGAddOwner,
					})
				}
			}
		}

		return nil
	})
}

func postAZMGGroupReadWriteAllEdges(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, groupTargets *tenantReadWriteAllGroupTargets, tenantContainsServicePrincipalRelationships []*graph.Relationship) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if sourceNodes, err := aggregateSourceReadWriteServicePrincipals(tx, tenantContainsServicePrincipalRelationships, azure.GroupReadWriteAll); err != nil {
			return err
		} else if sourceNodes.Len() == 0 {
			// Without sources there are no edges to submit, so avoid fetching the tenant's groups.
			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAZMGGroupReadWriteAllEdges"),
				attr.Scope("routine"),
				slog.String("permission", azure.GroupReadWriteAll.String()),
				slog.Int("num_sources", 0),
			)

			return nil
		} else if tenantContainsGroupRelationships, err := groupTargets.Fetch(ctx, tx); err != nil {
			return err
		} else {
			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAZMGGroupReadWriteAllEdges"),
				attr.Scope("routine"),
				slog.String("permission", azure.GroupReadWriteAll.String()),
				slog.Int("num_sources", sourceNodes.Len()),
				slog.Int("num_targets", len(tenantContainsGroupRelationships)),
			)

			for _, tenantContainsGroupRelationship := range tenantContainsGroupRelationships {
				for _, sourceNode := range sourceNodes {
					sink.Submit(ctx, post.EnsureRelationshipJob{
						FromID: sourceNode.ID,
						ToID:   tenantContainsGroupRelationship.EndID,
						Kind:   azure.AZMGAddMember,
					})

					sink.Submit(ctx, post.EnsureRelationshipJob{
						FromID: sourceNode.ID,
						ToID:   tenantContainsGroupRelationship.EndID,
						Kind:   azure.AZMGAddOwner,
					})
				}
			}
		}

		return nil
	})
}

func postAZMGGroupMemberReadWriteAllEdges(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, groupTargets *tenantReadWriteAllGroupTargets, tenantContainsServicePrincipalRelationships []*graph.Relationship) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if sourceNodes, err := aggregateSourceReadWriteServicePrincipals(tx, tenantContainsServicePrincipalRelationships, azure.GroupMemberReadWriteAll); err != nil {
			return err
		} else if sourceNodes.Len() == 0 {
			// Without sources there are no edges to submit, so avoid fetching the tenant's groups.
			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAZMGGroupMemberReadWriteAllEdges"),
				attr.Scope("routine"),
				slog.String("permission", azure.GroupMemberReadWriteAll.String()),
				slog.Int("num_sources", 0),
			)

			return nil
		} else if tenantContainsGroupRelationships, err := groupTargets.Fetch(ctx, tx); err != nil {
			return err
		} else {
			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAZMGGroupMemberReadWriteAllEdges"),
				attr.Scope("routine"),
				slog.String("permission", azure.GroupMemberReadWriteAll.String()),
				slog.Int("num_sources", sourceNodes.Len()),
				slog.Int("num_targets", len(tenantContainsGroupRelationships)),
			)

			for _, tenantContainsGroupRelationship := range tenantContainsGroupRelationships {
				for _, sourceNode := range sourceNodes {
					sink.Submit(ctx, post.EnsureRelationshipJob{
						FromID: sourceNode.ID,
						ToID:   tenantContainsGroupRelationship.EndID,
						Kind:   azure.AZMGAddMember,
					})
				}
			}
		}

		return nil
	})
}

// postAZMGRoleManagementReadWriteDirectoryEdges emits AZMGGrantRole from service
// principals with RoleManagement.ReadWrite.Directory to directory roles contained
// in the tenant. Permission grants are scoped to resource service principals
// contained in the same tenant. This permission authorizes creating directory role
// assignments:
// https://learn.microsoft.com/en-us/graph/api/rbacapplication-post-roleassignments?view=graph-rest-1.0#permissions
func postAZMGRoleManagementReadWriteDirectoryEdges(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, tenant *graph.Node, tenantContainsServicePrincipalRelationships []*graph.Relationship) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		var (
			tenantServicePrincipalIDs = make([]graph.ID, 0, len(tenantContainsServicePrincipalRelationships))
			roleManagementSources     = cardinality.NewBitmap64()
		)
		if len(tenantContainsServicePrincipalRelationships) == 0 {
			return nil
		}
		for _, relationship := range tenantContainsServicePrincipalRelationships {
			tenantServicePrincipalIDs = append(tenantServicePrincipalIDs, relationship.EndID)
		}

		// Deduplicate sources that hold the permission against multiple resource service principals.
		if err := tx.Relationships().Filter(query.And(
			query.Kind(query.Start(), azure.ServicePrincipal),
			query.Kind(query.End(), azure.ServicePrincipal),
			query.InIDs(query.EndID(), tenantServicePrincipalIDs...),
			query.Kind(query.Relationship(), azure.RoleManagementReadWriteDirectory),
		)).FetchKinds(func(cursor graph.Cursor[graph.RelationshipKindsResult]) error {
			for relationship := range cursor.Chan() {
				roleManagementSources.Add(relationship.StartID.Uint64())
			}
			return cursor.Error()
		}); err != nil {
			return err
		}

		slog.InfoContext(
			ctx,
			"App Role Assignments step inputs",
			attr.Namespace("analysis"),
			attr.Function("postAZMGRoleManagementReadWriteDirectoryEdges"),
			attr.Scope("routine"),
			slog.String("permission", azure.RoleManagementReadWriteDirectory.String()),
			slog.Uint64("num_sources", roleManagementSources.Cardinality()),
		)

		if roleManagementSources.Cardinality() == 0 {
			return ctx.Err()
		}

		return tx.Relationships().Filter(query.And(
			query.Equals(query.StartID(), tenant.ID),
			query.Kind(query.Relationship(), azure.Contains),
			query.Kind(query.End(), azure.Role),
		)).FetchKinds(func(cursor graph.Cursor[graph.RelationshipKindsResult]) error {
			for roleRelationship := range cursor.Chan() {
				roleManagementSources.Each(func(sourceID uint64) bool {
					return sink.Submit(ctx, post.EnsureRelationshipJob{
						FromID: graph.ID(sourceID),
						ToID:   roleRelationship.EndID,
						Kind:   azure.AZMGGrantRole,
					})
				})
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			return cursor.Error()
		})
	})
}

func postAZMGServicePrincipalEndpointReadWriteAllEdges(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, tenantContainsServicePrincipalRelationships []*graph.Relationship) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if sourceNodes, err := aggregateSourceReadWriteServicePrincipals(tx, tenantContainsServicePrincipalRelationships, azure.ServicePrincipalEndpointReadWriteAll); err != nil {
			return err
		} else {
			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAZMGServicePrincipalEndpointReadWriteAllEdges"),
				attr.Scope("routine"),
				slog.String("permission", azure.ServicePrincipalEndpointReadWriteAll.String()),
				slog.Int("num_sources", sourceNodes.Len()),
				slog.Int("num_targets", len(tenantContainsServicePrincipalRelationships)),
			)

			for _, tenantContainsServicePrincipalRelationship := range tenantContainsServicePrincipalRelationships {
				for _, sourceNode := range sourceNodes {
					sink.Submit(ctx, post.EnsureRelationshipJob{
						FromID: sourceNode.ID,
						ToID:   tenantContainsServicePrincipalRelationship.EndID,
						Kind:   azure.AZMGAddOwner,
					})
				}
			}
		}

		return nil
	})
}

// postAddSecret creates AZAddSecret edges from the tenant's Application Administrator and Cloud Application Administrator
// roles to every application and service principal contained by the tenant.
func postAddSecret(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, tenant *graph.Node, tenantContainsServicePrincipalRelationships []*graph.Relationship, tenantContainsAppRelationships []*graph.Relationship) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if addSecretRoles, err := TenantRoles(tx, tenant, AddSecretRoleIDs()...); err != nil {
			return err
		} else {
			// Deduplicate targets in case a node is both an application and a service principal
			targetIDs := cardinality.NewBitmap64()

			for _, targetRelationships := range [][]*graph.Relationship{tenantContainsServicePrincipalRelationships, tenantContainsAppRelationships} {
				for _, targetRelationship := range targetRelationships {
					targetIDs.Add(targetRelationship.EndID.Uint64())
				}
			}

			slog.InfoContext(
				ctx,
				"App Role Assignments step inputs",
				attr.Namespace("analysis"),
				attr.Function("postAddSecret"),
				attr.Scope("routine"),
				slog.Int("num_sources", addSecretRoles.Len()),
				slog.Int("num_targets", int(targetIDs.Cardinality())),
			)

			for _, role := range addSecretRoles {
				targetIDs.Each(func(targetID uint64) bool {
					return sink.Submit(ctx, post.EnsureRelationshipJob{
						FromID: role.ID,
						ToID:   graph.ID(targetID),
						Kind:   azure.AddSecret,
					})
				})
			}
		}

		return nil
	})
}

var addOwnerPostProcessedEdges = graph.Kinds{
	azure.AddOwner,
}

func CreateAZAddOwnerEdge(ctx context.Context, db graph.Database) (*post.AtomicPostProcessingStats, error) {
	defer measure.ContextLogAndMeasure(
		ctx,
		slog.LevelInfo,
		"Post-processing Add Owner Role Assignments",
		attr.Namespace("analysis"),
		attr.Function("AddOwnerRoleAssignments"),
		attr.Scope("process"),
	)()

	// Clear old post-processed edges that will not have a `firstseen` property
	if err := post.MigrationForDCAPostProcessedEdges(ctx, db, addOwnerPostProcessedEdges); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	}

	// Pull a subgraph to compare against for tracking changes
	if addOwnerTracker, err := post.FetchTracker(ctx, db, addOwnerPostProcessedEdges); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	} else if tenantNodes, err := FetchTenants(ctx, db); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	} else {
		sink := post.NewFilteredRelationshipSink(ctx, "Azure Add Owner Post Processing", db, addOwnerTracker)
		defer sink.Abort()

		for _, tenant := range tenantNodes {
			if err := postAzureAddOwner(ctx, db, sink, tenant); err != nil {
				return &post.AtomicPostProcessingStats{}, errors.Join(err, sink.Abort())
			}
		}

		return sink.Stats(), sink.Done()
	}
}

func postAzureAddOwner(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, tenant *graph.Node) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if addOwnerRoles, err := TenantRoles(tx, tenant, AddOwnerRoleIDs()...); err != nil {
			return err
		} else if tenantAppsAndSPs, err := TenantApplicationsAndServicePrincipals(tx, tenant); err != nil {
			return err
		} else {
			for _, role := range addOwnerRoles {
				for _, target := range tenantAppsAndSPs {
					slog.DebugContext(
						ctx,
						"Adding AZAddOwner edge from role to target",
						slog.String("role_id", role.ID.String()),
						slog.String("target_kinds", strings.Join(target.Kinds.Strings(), ",")),
						slog.Uint64("target_id", target.ID.Uint64()),
					)
					nextJob := post.EnsureRelationshipJob{
						FromID: role.ID,
						ToID:   target.ID,
						Kind:   azure.AddOwner,
					}

					if !sink.Submit(ctx, nextJob) {
						return fmt.Errorf("unable to submit to channel in postAzureAddOwner")
					}
				}
			}
		}

		return nil
	})
}

var executeCommandPostProcessedEdges = graph.Kinds{
	azure.ExecuteCommand,
}

func ExecuteCommand(ctx context.Context, db graph.Database) (*post.AtomicPostProcessingStats, error) {
	defer measure.ContextLogAndMeasure(
		ctx,
		slog.LevelInfo,
		"Post-processing ExecuteCommand",
		attr.Namespace("analysis"),
		attr.Function("ExecuteCommand"),
		attr.Scope("process"),
	)()

	// Clear old post-processed edges that will not have a `firstseen` property
	if err := post.MigrationForDCAPostProcessedEdges(ctx, db, executeCommandPostProcessedEdges); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	}

	// Pull a subgraph to compare against for tracking changes
	if executeCommandTracker, err := post.FetchTracker(ctx, db, executeCommandPostProcessedEdges); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	} else if tenants, err := FetchTenants(ctx, db); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	} else {
		sink := post.NewFilteredRelationshipSink(ctx, "AZExecuteCommand Post Processing", db, executeCommandTracker)
		defer sink.Abort()

		if err := db.ReadTransaction(ctx, func(tx graph.Transaction) error {
			for _, tenant := range tenants {
				if tenantDevices, err := EndNodes(tx, tenant, azure.Contains, azure.Device); err != nil {
					return err
				} else if tenantDevices.Len() == 0 {
					continue
				} else if intuneAdmins, err := RoleMembers(tx, tenant, azure.IntuneServiceAdministratorRole); err != nil {
					return err
				} else {
					for _, tenantDevice := range tenantDevices {
						if isWindowsDevice, err := IsWindowsDevice(tenantDevice); err != nil {
							return err
						} else if isWindowsDevice {
							for _, intuneAdmin := range intuneAdmins {
								nextJob := post.EnsureRelationshipJob{
									FromID: intuneAdmin.ID,
									ToID:   tenantDevice.ID,
									Kind:   azure.ExecuteCommand,
								}

								if !sink.Submit(ctx, nextJob) {
									return fmt.Errorf("unable to submit to channel in ExecuteCommand")
								}
							}
						}
					}
				}
			}

			return nil
		}); err != nil {
			return &post.AtomicPostProcessingStats{}, errors.Join(err, sink.Abort())
		}

		return sink.Stats(), sink.Done()
	}
}

func postAzureResetPassword(ctx context.Context, db graph.Database, sink *post.FilteredRelationshipSink, tenant *graph.Node, roleAssignments RoleAssignments) error {
	return db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if pwResetRoles, err := TenantRoles(tx, tenant, ResetPasswordRoleIDs()...); err != nil {
			return err
		} else if pwResetRoles.Len() == 0 {
			return nil
		} else {
			targetsMeasureDone := measure.ContextLogAndMeasureWithResults(
				ctx,
				slog.LevelInfo,
				"Fetching active and eligible role members for AZResetPassword targets",
				attr.Namespace("analysis"),
				attr.Function("resetPasswordTargetRoleAssignments"),
				attr.Scope("routine"),
				slog.Int64("tenant_id", tenant.ID.Int64()),
			)

			targetRoleAssignments, err := resetPasswordTargetRoleAssignments(tx, tenant, roleAssignments)
			if err != nil {
				targetsMeasureDone(slog.String("outcome", "failed"), attr.Error(err))
				return err
			}

			targetsMeasureDone()

			// Use the combined active-and-eligible view to check for resettable targets,
			// but do not modify the original roleAssignments. This ensures that
			// the original roleAssignments is passed to other post-processing functions without mutations specific to this operation.
			for _, role := range pwResetRoles {
				if targets, err := resetPasswordEndNodeBitmapForRole(role, targetRoleAssignments); err != nil {
					return fmt.Errorf("unable to continue processing azresetpassword for tenant node %d: %w", tenant.ID, err)
				} else {
					targets.Each(func(nextID uint64) bool {
						nextJob := post.EnsureRelationshipJob{
							FromID: role.ID,
							ToID:   graph.ID(nextID),
							Kind:   azure.ResetPassword,
						}

						return sink.Submit(ctx, nextJob)
					})
				}
			}
		}

		return nil
	})
}

func resetPasswordTargetRoleAssignments(tx graph.Transaction, tenant *graph.Node, roleAssignments RoleAssignments) (RoleAssignments, error) {
	var (
		roleMap               = make(map[string]cardinality.Duplex[uint64], len(roleAssignments.RoleMap))
		eligiblePrincipals    = cardinality.NewBitmap64()
		targetRoleAssignments = roleAssignments
	)

	for roleTemplateID, members := range roleAssignments.RoleMap {
		roleMap[roleTemplateID] = members
	}
	targetRoleAssignments.RoleMap = roleMap

	// Examine all tenant roles, not just Global Administrator or roles that can reset
	// passwords. Allowed eligible roles must remain valid targets, and any protected
	// eligible role must be visible to the source role's allowed-roles-only check.
	if tenantRoles, err := TenantRoles(tx, tenant); err != nil {
		return RoleAssignments{}, err
	} else {
		for _, role := range tenantRoles {
			if roleTemplateID, err := role.Properties.Get(azure.RoleTemplateID.String()).String(); err != nil {
				if !graph.IsErrPropertyNotFound(err) {
					return RoleAssignments{}, err
				}
			} else if members, err := roleMembersByRelationshipKinds(tx, graph.NewNodeSet(role), azure.MemberOf, azure.AZRoleEligible); err != nil {
				if !graph.IsErrNotFound(err) {
					return RoleAssignments{}, err
				}
			} else {
				// Traversal aggregates every node along accepted paths, including the
				// role at the root. Remove it so it is not treated as its own assignee.
				members.Remove(role.ID)
				eligibleMembers := members.IDBitmap()
				if eligibleMembers.Cardinality() == 0 {
					continue
				}

				// Collect eligible principals across roles so we can update the cached
				// user classifications after the traversal finishes.
				eligiblePrincipals.Or(eligibleMembers)
				if existingMembers, hasRole := roleMap[roleTemplateID]; hasRole {
					mergedMembers := existingMembers.Clone()
					mergedMembers.Or(eligibleMembers)
					roleMap[roleTemplateID] = mergedMembers
				} else {
					// A role with no active members can still protect eligible users.
					roleMap[roleTemplateID] = eligibleMembers
				}
			}
		}
	}

	// And intersects sets: restrict the collected IDs to this tenant's users.
	// Groups and service principals may participate in traversal but cannot be reset
	// targets. If no users are affected, the original view already gives the same result.
	eligiblePrincipals.And(roleAssignments.users)
	if eligiblePrincipals.Cardinality() == 0 {
		return roleAssignments, nil
	}

	// Reclassify eligible users in this view only. Or adds them to "with any role".
	targetRoleAssignments.usersWithAnyRole = roleAssignments.usersWithAnyRole.Clone()
	targetRoleAssignments.usersWithAnyRole.Or(eligiblePrincipals)
	targetRoleAssignments.usersWithoutRoles = roleAssignments.usersWithoutRoles.Clone()
	targetRoleAssignments.usersWithoutRoles.AndNot(eligiblePrincipals)
	return targetRoleAssignments, nil
}

func resetPasswordEndNodeBitmapForRole(role *graph.Node, roleAssignments RoleAssignments) (cardinality.Duplex[uint64], error) {
	if roleTemplateIDProp := role.Properties.Get(azure.RoleTemplateID.String()); roleTemplateIDProp.IsNil() {
		return nil, fmt.Errorf("role node %d is missing property %s", role.ID, azure.RoleTemplateID)
	} else if roleTemplateID, err := roleTemplateIDProp.String(); err != nil {
		return nil, fmt.Errorf("role node %d property %s is not a string", role.ID, azure.RoleTemplateID)
	} else {
		result := cardinality.NewBitmap64()
		switch roleTemplateID {
		case azure.CompanyAdministratorRole, azure.PrivilegedAuthenticationAdministratorRole, azure.PartnerTier2SupportRole:
			// These sources can reset any user, including active or eligible Global
			// Administrators. Eligibility should not remove their reset edges.
			result.Or(roleAssignments.Users())
		case azure.UserAccountAdministratorRole:
			// User Administrator can reset users with no active or eligible roles,
			// or users whose active and eligible roles are ALL in its allowed list.
			// Reports Reader is allowed, but Global Administrator is not. A user with
			// active Reports Reader and eligible Global Administrator is therefore
			// excluded: one allowed role does not override another role's protection.
			result.Or(roleAssignments.UsersWithoutRoles())
			result.Or(roleAssignments.UsersWithRolesExclusive(UserAdministratorPasswordResetTargetRoles()...))
			result.AndNot(roleAssignments.UsersWithRoleAssignableGroupMembership())
		case azure.HelpdeskAdministratorRole:
			result.Or(roleAssignments.UsersWithoutRoles())
			result.Or(roleAssignments.UsersWithRolesExclusive(HelpdeskAdministratorPasswordResetTargetRoles()...))
			result.AndNot(roleAssignments.UsersWithRoleAssignableGroupMembership())
		case azure.AuthenticationAdministratorRole:
			result.Or(roleAssignments.UsersWithoutRoles())
			result.Or(roleAssignments.UsersWithRolesExclusive(AuthenticationAdministratorPasswordResetTargetRoles()...))
			result.AndNot(roleAssignments.UsersWithRoleAssignableGroupMembership())
		case azure.PasswordAdministratorRole:
			result.Or(roleAssignments.UsersWithoutRoles())
			result.Or(roleAssignments.UsersWithRolesExclusive(PasswordAdministratorPasswordResetTargetRoles()...))
			result.AndNot(roleAssignments.UsersWithRoleAssignableGroupMembership())
		case azure.PartnerTier1SupportRole:
			result.Or(roleAssignments.UsersWithoutRoles())
			result.AndNot(roleAssignments.UsersWithRoleAssignableGroupMembership())
		default:
			return nil, fmt.Errorf("role node %d has unsupported role template id '%s'", role.ID, roleTemplateID)
		}

		return result, nil
	}
}

func postAzureGlobalAdmins(ctx context.Context, sink *post.FilteredRelationshipSink, roleAssignments RoleAssignments, tenant *graph.Node) error {
	roleAssignments.PrincipalsWithRole(azure.CompanyAdministratorRole).Each(func(nextID uint64) bool {
		nextJob := post.EnsureRelationshipJob{
			FromID: graph.ID(nextID),
			ToID:   tenant.ID,
			Kind:   azure.GlobalAdmin,
		}

		return sink.Submit(ctx, nextJob)
	})

	return nil
}

func postAzurePrivilegedRoleAdmins(ctx context.Context, sink *post.FilteredRelationshipSink, roleAssignments RoleAssignments, tenant *graph.Node) {
	roleAssignments.PrincipalsWithRole(azure.PrivilegedRoleAdministratorRole).Each(func(nextID uint64) bool {
		nextJob := post.EnsureRelationshipJob{
			FromID: graph.ID(nextID),
			ToID:   tenant.ID,
			Kind:   azure.PrivilegedRoleAdmin,
		}

		return sink.Submit(ctx, nextJob)
	})
}

func postAzurePrivilegedAuthAdmins(ctx context.Context, sink *post.FilteredRelationshipSink, roleAssignments RoleAssignments, tenant *graph.Node) {
	roleAssignments.PrincipalsWithRole(azure.PrivilegedAuthenticationAdministratorRole).Each(func(nextID uint64) bool {
		nextJob := post.EnsureRelationshipJob{
			FromID: graph.ID(nextID),
			ToID:   tenant.ID,
			Kind:   azure.PrivilegedAuthAdmin,
		}

		return sink.Submit(ctx, nextJob)
	})
}

func postAzureAddMembers(ctx context.Context, sink *post.FilteredRelationshipSink, roleAssignments RoleAssignments) error {
	for tenantGroupID, tenantGroup := range roleAssignments.TenantPrincipals.Get(azure.Group) {
		roleAssignments.UsersWithRole(AddMemberAllGroupsTargetRoles()...).Each(func(nextID uint64) bool {
			nextJob := post.EnsureRelationshipJob{
				FromID: graph.ID(nextID),
				ToID:   tenantGroupID,
				Kind:   azure.AddMembers,
			}

			return sink.Submit(ctx, nextJob)
		})

		roleAssignments.ServicePrincipalsWithRole(AddMemberAllGroupsTargetRoles()...).Each(func(nextID uint64) bool {
			nextJob := post.EnsureRelationshipJob{
				FromID: graph.ID(nextID),
				ToID:   tenantGroupID,
				Kind:   azure.AddMembers,
			}

			return sink.Submit(ctx, nextJob)
		})

		if isRoleAssignable, err := tenantGroup.Properties.Get(azure.IsAssignableToRole.String()).Bool(); err != nil {
			if graph.IsErrPropertyNotFound(err) {
				slog.WarnContext(
					ctx,
					"Node is missing property",
					slog.Uint64("node_id", tenantGroup.ID.Uint64()),
					slog.String("property", azure.IsAssignableToRole.String()),
				)
			} else {
				return err
			}
		} else if !isRoleAssignable {
			roleAssignments.UsersWithRole(AddMemberGroupNotRoleAssignableTargetRoles()...).Each(func(nextID uint64) bool {
				nextJob := post.EnsureRelationshipJob{
					FromID: graph.ID(nextID),
					ToID:   tenantGroupID,
					Kind:   azure.AddMembers,
				}

				return sink.Submit(ctx, nextJob)
			})
		}

		if isRoleAssignable, err := tenantGroup.Properties.Get(azure.IsAssignableToRole.String()).Bool(); err != nil {
			if graph.IsErrPropertyNotFound(err) {
				slog.WarnContext(
					ctx,
					"Node is missing property",
					slog.Uint64("node_id", tenantGroup.ID.Uint64()),
					slog.String("property", azure.IsAssignableToRole.String()),
				)
			} else {
				return err
			}
		} else if !isRoleAssignable {
			roleAssignments.ServicePrincipalsWithRole(AddMemberGroupNotRoleAssignableTargetRoles()...).Each(func(nextID uint64) bool {
				nextJob := post.EnsureRelationshipJob{
					FromID: graph.ID(nextID),
					ToID:   tenantGroupID,
					Kind:   azure.AddMembers,
				}

				return sink.Submit(ctx, nextJob)
			})
		}
	}

	return nil
}

var userRoleAssignmentPostProcessedEdges = graph.Kinds{
	azure.ResetPassword,
	azure.GlobalAdmin,
	azure.PrivilegedRoleAdmin,
	azure.PrivilegedAuthAdmin,
	azure.AddMembers,
}

func UserRoleAssignments(ctx context.Context, db graph.Database) (*post.AtomicPostProcessingStats, error) {
	defer measure.ContextLogAndMeasure(
		ctx,
		slog.LevelInfo,
		"Post-processing User Role Assignments",
		attr.Namespace("analysis"),
		attr.Function("UserRoleAssignments"),
		attr.Scope("process"),
	)()

	// Clear old post-processed edges that will not have a `firstseen` property
	if err := post.MigrationForDCAPostProcessedEdges(ctx, db, userRoleAssignmentPostProcessedEdges); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	}

	// Pull a subgraph to compare against for tracking changes
	if userRoleAssignmentTracker, err := post.FetchTracker(ctx, db, userRoleAssignmentPostProcessedEdges); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	} else if tenantNodes, err := FetchTenants(ctx, db); err != nil {
		return &post.AtomicPostProcessingStats{}, err
	} else {
		sink := post.NewFilteredRelationshipSink(ctx, "Azure User Role Assignments Post Processing", db, userRoleAssignmentTracker)
		defer sink.Abort()

		slog.InfoContext(
			ctx,
			"Post-processing User Role Assignments for tenants",
			attr.Namespace("analysis"),
			attr.Function("UserRoleAssignments"),
			attr.Scope("process"),
			slog.Int("num_tenants", tenantNodes.Len()),
		)

		// Measurements that end in an error still log their elapsed time, marked as failed
		failureAttrs := func(err error) []slog.Attr {
			return []slog.Attr{slog.String("outcome", "failed"), attr.Error(err)}
		}

		for _, tenant := range tenantNodes {
			var (
				tenantIDAttr         = slog.Int64("tenant_id", tenant.ID.Int64())
				tenantMeasureDone    = measure.ContextLogAndMeasureWithResults(ctx, slog.LevelInfo, "Post-processing User Role Assignments for tenant", attr.Namespace("analysis"), attr.Function("UserRoleAssignments"), attr.Scope("routine"), tenantIDAttr)
				fetchMeasureDone     = measure.ContextLogAndMeasureWithResults(ctx, slog.LevelInfo, "Fetching tenant role assignments", attr.Namespace("analysis"), attr.Function("FetchTenantRoleAssignments"), attr.Scope("routine"), tenantIDAttr)
				roleAssignments, err = FetchTenantRoleAssignments(ctx, db, tenant)
			)

			if err != nil {
				fetchMeasureDone(failureAttrs(err)...)
				tenantMeasureDone(failureAttrs(err)...)
				return &post.AtomicPostProcessingStats{}, errors.Join(err, sink.Abort())
			}

			fetchMeasureDone()

			resetPasswordMeasureDone := measure.ContextLogAndMeasureWithResults(ctx, slog.LevelInfo, "Post-processing AZResetPassword edges", attr.Namespace("analysis"), attr.Function("postAzureResetPassword"), attr.Scope("routine"), tenantIDAttr)

			if err := postAzureResetPassword(ctx, db, sink, tenant, roleAssignments); err != nil {
				resetPasswordMeasureDone(failureAttrs(err)...)
				tenantMeasureDone(failureAttrs(err)...)
				return &post.AtomicPostProcessingStats{}, errors.Join(err, sink.Abort())
			}

			resetPasswordMeasureDone()

			adminRolesMeasureDone := measure.ContextLogAndMeasure(ctx, slog.LevelInfo, "Post-processing AZGlobalAdmin, AZPrivilegedRoleAdmin and AZPrivilegedAuthAdmin edges", attr.Namespace("analysis"), attr.Function("postAzureGlobalAdmins"), attr.Scope("routine"), tenantIDAttr)
			postAzureGlobalAdmins(ctx, sink, roleAssignments, tenant)
			postAzurePrivilegedRoleAdmins(ctx, sink, roleAssignments, tenant)
			postAzurePrivilegedAuthAdmins(ctx, sink, roleAssignments, tenant)
			adminRolesMeasureDone()

			addMembersMeasureDone := measure.ContextLogAndMeasureWithResults(ctx, slog.LevelInfo, "Post-processing AZAddMembers edges", attr.Namespace("analysis"), attr.Function("postAzureAddMembers"), attr.Scope("routine"), tenantIDAttr,
				slog.Int("num_groups", roleAssignments.TenantPrincipals.Get(azure.Group).Len()),
			)

			if err := postAzureAddMembers(ctx, sink, roleAssignments); err != nil {
				addMembersMeasureDone(failureAttrs(err)...)
				tenantMeasureDone(failureAttrs(err)...)
				slog.ErrorContext(ctx, "Azure AddMember Post-Processing Failure", attr.Error(err))
				return &post.AtomicPostProcessingStats{}, errors.Join(err, sink.Abort())
			}

			addMembersMeasureDone()
			tenantMeasureDone()
		}

		return sink.Stats(), sink.Done()
	}
}

func FixManagementGroupNames(ctx context.Context, db graph.Database, useRawObjectIDs bool) error {
	defer measure.ContextLogAndMeasure(
		ctx,
		slog.LevelInfo,
		"Fix Management Group Names",
		attr.Namespace("analysis"),
		attr.Function("FixManagementGroupNames"),
		attr.Scope("process"),
	)()

	if managementGroups, err := FetchManagementGroups(ctx, db); err != nil {
		return err
	} else if tenants, err := FetchTenants(ctx, db); err != nil {
		return err
	} else {
		tenantMap := make(map[string]string)
		for _, tenant := range tenants {
			if id, err := tenant.Properties.Get(common.ObjectID.String()).String(); err != nil {
				slog.WarnContext(
					ctx,
					"Error getting tenant objectid",
					slog.Int64("tenant_id", tenant.ID.Int64()),
					attr.Error(err),
				)
				continue
			} else if tenantName, err := tenant.Properties.Get(common.Name.String()).String(); err != nil {
				slog.WarnContext(
					ctx,
					"Error getting tenant name",
					slog.Int64("tenant_id", tenant.ID.Int64()),
					attr.Error(err),
				)
				continue
			} else {
				tenantMap[id] = tenantName
			}
		}

		return db.WriteTransaction(ctx, func(tx graph.Transaction) error {
			for _, managementGroup := range managementGroups {
				if tenantId, err := managementGroup.Properties.Get(azure.TenantID.String()).String(); err != nil {
					slog.WarnContext(
						ctx,
						"Error getting tenantid for management group",
						slog.Int64("management_group_id", managementGroup.ID.Int64()),
						attr.Error(err),
					)
					continue
				} else if displayName, err := managementGroup.Properties.Get(common.DisplayName.String()).String(); err != nil {
					slog.WarnContext(
						ctx,
						"Error getting display name for management group",
						slog.Int64("management_group_id", managementGroup.ID.Int64()),
						attr.Error(err),
					)
					continue
				} else if tenantName, ok := tenantMap[tenantId]; !ok {
					slog.WarnContext(ctx, "Could not find a tenant that matches management group", slog.Int64("management_group_id", managementGroup.ID.Int64()))
					continue
				} else {
					composedName := fmt.Sprintf("%s@%s", displayName, tenantName)
					if !useRawObjectIDs {
						composedName = strings.ToUpper(composedName)
					}

					managementGroup.Properties.Set(common.Name.String(), composedName)
					if err := tx.UpdateNode(managementGroup); err != nil {
						return err
					}
				}
			}

			return nil
		})
	}
}

func Post(ctx context.Context, db graph.Database, useRawObjectIDs, entraDomainServicesEnabled bool) (*post.AtomicPostProcessingStats, error) {
	defer measure.ContextLogAndMeasure(
		ctx,
		slog.LevelInfo,
		"Azure Post Processing",
		attr.Namespace("analysis"),
		attr.Function("Post"),
		attr.Scope("step"),
	)()

	aggregateStats := post.NewAtomicPostProcessingStats()

	if err := FixManagementGroupNames(ctx, db, useRawObjectIDs); err != nil {
		slog.WarnContext(ctx, "Error fixing management group names", attr.Error(err))
	}

	if userRoleStats, err := UserRoleAssignments(ctx, db); err != nil {
		return &aggregateStats, err
	} else if appRoleAssignmentStats, err := AppRoleAssignments(ctx, db); err != nil {
		return &aggregateStats, err
	} else {
		aggregateStats.Merge(userRoleStats)
		aggregateStats.Merge(appRoleAssignmentStats)
	}

	if executeCommandStats, err := ExecuteCommand(ctx, db); err != nil {
		return &aggregateStats, err
	} else if addOwnerStats, err := CreateAZAddOwnerEdge(ctx, db); err != nil {
		return &aggregateStats, err
	} else {
		aggregateStats.Merge(executeCommandStats)
		aggregateStats.Merge(addOwnerStats)
	}

	manageEntraDSStats, manageEntraDSErr := ManageEntraDS(ctx, db, entraDomainServicesEnabled)
	if manageEntraDSErr == nil {
		aggregateStats.Merge(manageEntraDSStats)
	}
	// Keep legacy hybrid reconciliation running without deriving Entra DS edges from stale management evidence.
	hybridStats, hybridErr := hybrid.PostHybrid(ctx, db, entraDomainServicesEnabled && manageEntraDSErr == nil)
	if hybridErr == nil {
		aggregateStats.Merge(hybridStats)
	}
	return &aggregateStats, errors.Join(manageEntraDSErr, hybridErr)
}
