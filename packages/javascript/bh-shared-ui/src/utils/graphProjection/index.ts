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

// The model's public API: plan the groups, project a view for the expanded ones, build and resolve ids, format group
// labels. The id prefix and the id ordering stay internal.
export { formatCollapsedCount, formatCollapsedLabel, getCountGlyphImage, getRepresentativeGlyphKinds } from './format';
export type { RepresentativeGlyphOptions } from './format';
export { createGroupEdgeId, createLeafGroupId, createRelationshipGroupId, isCollapsedItemId } from './ids';
export { leafNodeRule } from './leafNodeRule';
export { diffViews, planCollapse, project, resolveId } from './plan';
export type { ResolvedId, ViewDiff } from './plan';
export { relationshipRule } from './relationshipRule';
export type {
    ClaimedItems,
    CollapseDirection,
    CollapseGroup,
    CollapseGroupBase,
    CollapsePlan,
    CollapseRule,
    CollapsedEdgeInfo,
    CollapsedNodeInfo,
    GroupEdgeLabelStyle,
    GroupEdgeView,
    GroupNodeView,
    GroupSubstitute,
    LeafNodeGroup,
    ProjectedGraph,
    ProjectionEdge,
    ProjectionInput,
    ProjectionNode,
    RelationshipGroup,
    ViewEdge,
    ViewNode,
} from './types';
