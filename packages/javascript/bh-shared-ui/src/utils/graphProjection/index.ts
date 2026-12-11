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

// The model's public API. Id encoding, id ordering and the planning steps behind the controller stay internal.
export { formatCollapsedCount, formatCollapsedLabel, getRepresentativeGlyphKinds } from './format';
export type { RepresentativeGlyphOptions } from './format';
export { GraphProjectionController } from './GraphProjectionController';
export { createGroupEdgeId, createLeafGroupId, createRelationshipGroupId, isCollapsedItemId } from './ids';
export { leafNodeRule } from './leafNodeRule';
export { placeExpansions } from './placement';
export type { ExpansionsPlacementResult, PlacementLayout, Point } from './placement';
export { diffViews } from './plan';
export type { ResolvedId, ViewDiff } from './plan';
export { relationshipRule } from './relationshipRule';
export type {
    CameraIntent,
    ClaimedItems,
    CollapseDirection,
    CollapseGroup,
    CollapseGroupBase,
    CollapsePlan,
    CollapseRule,
    CollapsedEdgeInfo,
    CollapsedNodeInfo,
    ExpansionPlacement,
    GroupEdgeLabelStyle,
    GroupEdgeView,
    GroupNodeView,
    GroupSubstitute,
    LayoutIntent,
    LeafNodeGroup,
    ProjectedGraph,
    ProjectionEdge,
    ProjectionInput,
    ProjectionIntent,
    ProjectionNode,
    ProjectionSnapshot,
    RelationshipGroup,
    ViewEdge,
    ViewNode,
} from './types';
