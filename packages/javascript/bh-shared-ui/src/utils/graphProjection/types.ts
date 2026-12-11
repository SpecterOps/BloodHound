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

/* The collapse model for Explore graphs. */

/**
 * A node as the model sees it: the BloodHound fields that rules and group nodes need (kind, kinds, tier zero, owned),
 * plus the app's own object.
 */
export interface ProjectionNode<TItem = unknown> {
    id: string;
    kind: string;
    kinds: string[];
    label: string;
    objectId: string;
    isTierZero: boolean;
    isOwnedObject: boolean;
    /** The app's own node, carried through untouched so adapters can draw from the view alone. */
    item: TItem;
}

/** An edge as the model sees it, plus the app's own object. */
export interface ProjectionEdge<TItem = unknown> {
    id: string;
    source: string;
    target: string;
    kind: string;
    label: string;
    /** The app's own edge, carried through untouched so adapters can draw from the view alone. */
    item: TItem;
}

export interface ProjectionInput<TNode = unknown, TEdge = unknown> {
    nodes: Record<string, ProjectionNode<TNode>>;
    edges: Record<string, ProjectionEdge<TEdge>>;
}

/** Items already hidden by groups from earlier rules. */
export interface ClaimedItems {
    nodeIds: ReadonlySet<string>;
    edgeIds: ReadonlySet<string>;
}

/** `out`: members are the edge source (member -> anchor). `in`: the anchor is the edge source. */
export type CollapseDirection = 'in' | 'out';

/** What every collapse group has: the items it hides while collapsed. Rules add their own fields under a `type`. */
export interface CollapseGroupBase {
    id: string;
    hiddenNodeIds: string[];
    hiddenEdgeIds: string[];
}

/** Leaf nodes sharing their only neighbor, edge kind, direction and node kind. */
export interface LeafNodeGroup extends CollapseGroupBase {
    type: 'leafNodes';
    anchorId: string;
    direction: CollapseDirection;
    edgeKind: string;
    edgeLabel: string;
    nodeKind: string;
    /** memberEdgeIds[i] is the edge of memberIds[i]. */
    memberIds: string[];
    memberEdgeIds: string[];
}

/** Two or more relationships from one node to another, drawn as one edge. Hides no nodes. */
export interface RelationshipGroup extends CollapseGroupBase {
    type: 'relationships';
    sourceId: string;
    targetId: string;
    memberEdgeIds: string[];
}

/** Every kind of collapse group. */
export type CollapseGroup = LeafNodeGroup | RelationshipGroup;

/** A node drawn in place of a collapsed group. */
export interface GroupNodeView<TNode = unknown> {
    type: 'groupNode';
    id: string;
    groupId: string;
    kind: string;
    kinds: string[];
    label: string;
    isTierZero: boolean;
    isOwnedObject: boolean;
    count: number;
    countLabel: string;
    members: ProjectionNode<TNode>[];
}

/**
 * How a group edge's label is drawn. `kind`: an ordinary edge label (the relationship kind), shown with edge labels.
 * `badge`: a count glyph ("3", "1.2k") drawn at the middle of the edge, always shown.
 */
export type GroupEdgeLabelStyle = 'kind' | 'badge';

/** An edge drawn in place of a collapsed group's edges. */
export interface GroupEdgeView<TEdge = unknown> {
    type: 'groupEdge';
    id: string;
    groupId: string;
    source: string;
    target: string;
    kind: string;
    label: string;
    labelStyle: GroupEdgeLabelStyle;
    count: number;
    members: ProjectionEdge<TEdge>[];
}

export type ViewNode<TNode = unknown> =
    | { type: 'node'; id: string; node: ProjectionNode<TNode> }
    | GroupNodeView<TNode>;

export type ViewEdge<TEdge = unknown> =
    | { type: 'edge'; id: string; source: string; target: string; edge: ProjectionEdge<TEdge> }
    | GroupEdgeView<TEdge>;

/** The graph to display. */
export interface ProjectedGraph<TNode = unknown, TEdge = unknown> {
    nodes: Record<string, ViewNode<TNode>>;
    edges: Record<string, ViewEdge<TEdge>>;
}

/** What adapters attach to a drawn group node for badges and lookups. */
export type CollapsedNodeInfo = Pick<GroupNodeView, 'groupId' | 'count' | 'countLabel'>;

/** What an adapter attaches to a drawn group edge, with its members' kinds for traversability. */
export type CollapsedEdgeInfo = Pick<GroupEdgeView, 'groupId' | 'count' | 'labelStyle'> & { memberKinds: string[] };

/** The items a group draws while collapsed. */
export interface GroupSubstitute<TNode = unknown, TEdge = unknown> {
    nodes: GroupNodeView<TNode>[];
    edges: GroupEdgeView<TEdge>[];
}

/** Where a group's members should appear when it expands: around its representative, next to its anchor. */
export interface ExpansionPlacement {
    groupId: string;
    anchorId: string;
    representativeId: string;
    memberIds: string[];
}

/** A rule decides which groups exist, what each draws while collapsed and how its members are placed on expand. */
export interface CollapseRule<TGroup extends CollapseGroup = CollapseGroup> {
    id: string;
    /** Must not return groups hiding claimed items, and enforces its own minimum group size. */
    findGroups(input: ProjectionInput, claimed: ClaimedItems): TGroup[];
    substitute<TNode, TEdge>(group: TGroup, input: ProjectionInput<TNode, TEdge>): GroupSubstitute<TNode, TEdge>;
    placement?(group: TGroup): ExpansionPlacement | undefined;
}

export interface CollapsePlan<TNode = unknown, TEdge = unknown> {
    input: ProjectionInput<TNode, TEdge>;
    groups: Record<string, CollapseGroup>;
    /** By group id. */
    substitutes: Record<string, GroupSubstitute<TNode, TEdge>>;
    /** By group id, for groups whose rule places members. */
    placements: Record<string, ExpansionPlacement>;
    groupIdByHiddenNodeId: Record<string, string>;
    groupIdByHiddenEdgeId: Record<string, string>;
    groupIdBySubstituteId: Record<string, string>;
}

/**
 * How an adapter should lay out the next view: `reload` when the data changed (rebuild as for a query),
 * `relayout` when the same data shows a different visible set (lay everything out again),
 * `incremental` to place expanded members and keep everything else where it is.
 */
export type LayoutIntent = 'reload' | 'relayout' | 'incremental';

export type CameraIntent = { type: 'fit' } | { type: 'preserve' } | { type: 'focus'; id: string };

export interface ProjectionIntent {
    layout: LayoutIntent;
    camera: CameraIntent;
    /** Groups whose members should be placed next to where the group was drawn. Only for `incremental`. */
    expansions: ExpansionPlacement[];
}

export interface ProjectionSnapshot<TNode = unknown, TEdge = unknown> {
    version: number;
    input: ProjectionInput<TNode, TEdge>;
    view: ProjectedGraph<TNode, TEdge>;
    /** What changed with this snapshot. Adapters that may skip snapshots use getIntentSince instead. */
    intent: ProjectionIntent;
}
