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

package ad

import (
	"github.com/specterops/bloodhound/packages/go/graphschema"
	"github.com/specterops/bloodhound/packages/go/graphschema/ad"
	"github.com/specterops/dawgs/graph"
	"github.com/specterops/dawgs/ops"
	"github.com/specterops/dawgs/query"
	"github.com/specterops/dawgs/traversal"
)

func FilterSessions() graph.Criteria {
	return query.Kind(query.Relationship(), ad.HasSession)
}

func FilterGroupMembership() graph.Criteria {
	return query.Kind(query.Relationship(), ad.MemberOf)
}

func FilterGroupMembers() graph.Criteria {
	return query.And(
		query.Kind(query.Relationship(), ad.MemberOf),
		query.Kind(query.Start(), ad.Entity),
	)
}

func IsValidInboundControllerPath(next *graph.PathSegment) bool {
	// First degree edge may not be MemberOf
	if next.Depth() == 1 {
		return !next.Edge.Kind.Is(ad.MemberOf)
	}

	// All 1+n degree edges must be MemberOf
	return next.Edge.Kind.Is(ad.MemberOf)
}

func InboundControllerPaths() traversal.SegmentFilter {
	return traversal.UniquePathSegmentFilter(IsValidInboundControllerPath)
}

func InboundControllerNodes(nodes *traversal.NodeCollector, skip, limit int) traversal.SegmentFilter {
	return traversal.AcyclicNodeFilter(
		traversal.FilteredSkipLimit(
			func(next *graph.PathSegment) (bool, bool) {
				// Controllers collect and descend only on valid controller path segments
				isValidInboundController := IsValidInboundControllerPath(next)
				return isValidInboundController, isValidInboundController
			},
			nodes.Collect,
			skip,
			limit,
		),
	)
}

func OutboundControlledPaths(paths *traversal.PathCollector) traversal.SegmentFilter {
	return traversal.UniquePathSegmentFilter(func(next *graph.PathSegment) bool {
		// Is this a controlling edge?
		if next.Edge.Kind.Is(ad.ACLRelationships()...) {
			// If so, then this path is terminal. Mark it as a result and do not descend into it.
			paths.Add(next.Path())
			return false
		}

		// Otherwise descend past this node in traversal
		return true
	})
}

func OutboundControlledNodes(nodes *traversal.NodeCollector, skip, limit int) traversal.SegmentFilter {
	return traversal.AcyclicNodeFilter(
		traversal.FilteredSkipLimit(
			func(next *graph.PathSegment) (bool, bool) {
				// Collect path segments that end in an ACL kind and continue descent only if the segment is MemberOf
				return next.Edge.Kind.Is(ad.ACLRelationships()...), next.Edge.Kind.Is(ad.MemberOf)
			},
			nodes.Collect,
			skip,
			limit,
		),
	)
}

func OutboundControlDescentFilter(ctx *ops.TraversalContext, segment *graph.PathSegment) bool {
	var (
		shouldDescend = true
		sawControlRel = false
	)

	// We want to ensure that MemberOf is expanded as well as controls relationships but with one exception: we do not
	// want to traverse more than one degree of control relationships. The question being answered for this entity query
	// is, "what does this entity have direct control of, including the entity's group memberships." We also do not want to
	// traverse a MemberOf after we traverse a control relationship
	segment.Path().Walk(func(_, _ *graph.Node, relationship *graph.Relationship) bool {
		if relationship.Kind.Is(ad.ACLRelationships()...) {
			if !sawControlRel {
				sawControlRel = true
			} else {
				// Reaching this condition means that this descent would result in a second control
				// relationship in this path, making this descendent ineligible for further traversal
				shouldDescend = false
				return false
			}
		} else if relationship.Kind.Is(ad.MemberOf) && sawControlRel {
			// If we've already seen a control rel, and we get to a MemberOf, we need to prevent a descent as well
			shouldDescend = false
			return false
		}

		return true
	})

	return shouldDescend
}

func FilterContainsRelationship() graph.Criteria {
	return query.Kind(query.Relationship(), ad.Contains)
}

// BlocksInheritanceDescentFilter stops descent at any OU that blocks GPO inheritance. The blocking OU is excluded as well
// since blocking applies to the OU itself and not only to its children.
//
// The traversal root is never passed to this filter. This is intended: a GPO linked directly to a blocking OU still
// applies to that OU and is inherited by the objects below it.
func BlocksInheritanceDescentFilter(ctx *ops.TraversalContext, segment *graph.PathSegment) bool {
	return !blocksGPOInheritance(segment.Node)
}

// blocksGPOInheritance returns true if the node is an OU that blocks GPO inheritance. A missing property is treated as
// not blocking.
func blocksGPOInheritance(node *graph.Node) bool {
	if !node.Kinds.ContainsOneOf(ad.OU) {
		return false
	}

	blocksInheritance, _ := node.Properties.GetOrDefault(ad.BlocksInheritance.String(), false).Bool()
	return blocksInheritance
}

// isGPOInheritedAlongPath expects a path that starts at the target and ends at the GPO. It returns false if an OU between
// the container the GPO is linked to and the target, including the target itself, blocks inheritance. The linked container
// is not checked because blocking does not affect GPOs that are linked directly to it.
func isGPOInheritedAlongPath(path graph.Path) bool {
	inherited := true

	path.WalkReverse(func(start, end *graph.Node, relationship *graph.Relationship) bool {
		if relationship.Kind.Is(ad.Contains) && blocksGPOInheritance(start) {
			inherited = false
		}

		return inherited
	})

	return inherited
}

func SelectUsersCandidateFilter(node *graph.Node) bool {
	return node.Kinds.ContainsOneOf(ad.User)
}

func SelectSitesCandidateFilter(node *graph.Node) bool {
	return node.Kinds.ContainsOneOf(ad.Site)
}

func SelectComputersCandidateFilter(node *graph.Node) bool {
	return node.Kinds.ContainsOneOf(ad.Computer)
}

func SelectGPOTierZeroCandidateFilter(node *graph.Node) bool {
	if node.Kinds.ContainsOneOf(ad.Group) {
		// GPOs don’t apply to groups.
		return false
	}
	return graphschema.IsTierZero(node)
}

func SelectGPOContainerCandidateFilter(node *graph.Node) bool {
	return node.Kinds.ContainsOneOf(ad.OU, ad.Domain)
}

func FilterEnrollers(node graph.Node) graph.Criteria {
	return query.And(
		query.Equals(query.EndID(), node.ID),
		query.Kind(query.Relationship(), ad.Enroll),
		query.Kind(query.Start(), ad.Entity),
	)
}

func FilterPublishedCAs(certTemplate *graph.Node) graph.Criteria {
	return query.And(
		query.Equals(query.StartID(), certTemplate.ID),
		query.KindIn(query.End(), ad.EnterpriseCA),
		query.KindIn(query.Relationship(), ad.PublishedTo),
	)
}
