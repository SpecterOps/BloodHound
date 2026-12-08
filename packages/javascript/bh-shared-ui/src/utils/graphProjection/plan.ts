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

import { compareIds } from './ids';
import {
    CollapseGroup,
    CollapsePlan,
    CollapseRule,
    ProjectedGraph,
    ProjectionInput,
    ViewEdge,
    ViewNode,
} from './types';

/**
 * A record with no prototype, so ids that match inherited property names (`constructor`, `__proto__`) are ordinary
 * keys.
 */
const createRecord = <T>(): Record<string, T> => Object.create(null);

/** Whether a caller-supplied record has `key` as its own entry, not an inherited property. */
const hasOwn = (record: object, key: string): boolean => Object.prototype.hasOwnProperty.call(record, key);

/**
 * Run collapse rules in order. Each rule sees the nodes and edges claimed by earlier rules and must leave them alone;
 * a group that hides a claimed item anyway, or reuses a group id, is a rule bug, and is dropped and reported. Builds each group's substitute
 * and placement, and indexes hidden and substitute ids by group.
 */
export const planCollapse = <TNode, TEdge>(
    input: ProjectionInput<TNode, TEdge>,
    rules: CollapseRule[]
): CollapsePlan<TNode, TEdge> => {
    const plan: CollapsePlan<TNode, TEdge> = {
        input,
        groups: createRecord(),
        substitutes: createRecord(),
        placements: createRecord(),
        groupIdByHiddenNodeId: createRecord(),
        groupIdByHiddenEdgeId: createRecord(),
        groupIdBySubstituteId: createRecord(),
    };
    const claimedNodeIds = new Set<string>();
    const claimedEdgeIds = new Set<string>();

    for (const rule of rules) {
        const groups = [...rule.findGroups(input, { nodeIds: claimedNodeIds, edgeIds: claimedEdgeIds })].sort(
            (left, right) => compareIds(left.id, right.id)
        );

        for (const group of groups) {
            if (hasOwn(plan.groups, group.id)) {
                console.error(`Collapse rule "${rule.id}" returned group "${group.id}", whose id is already taken`);
                continue;
            }
            if (!claimGroup(group, claimedNodeIds, claimedEdgeIds)) {
                console.error(`Collapse rule "${rule.id}" returned group "${group.id}" hiding claimed items`);
                continue;
            }

            const substitute = rule.substitute(group, input);
            const placement = rule.placement?.(group);

            plan.groups[group.id] = group;
            plan.substitutes[group.id] = substitute;
            if (placement) plan.placements[group.id] = placement;
            for (const nodeId of group.hiddenNodeIds) plan.groupIdByHiddenNodeId[nodeId] = group.id;
            for (const edgeId of group.hiddenEdgeIds) plan.groupIdByHiddenEdgeId[edgeId] = group.id;
            for (const item of [...substitute.nodes, ...substitute.edges])
                plan.groupIdBySubstituteId[item.id] = group.id;
        }
    }

    return plan;
};

const claimGroup = (group: CollapseGroup, claimedNodeIds: Set<string>, claimedEdgeIds: Set<string>): boolean => {
    const conflicts =
        group.hiddenNodeIds.some((nodeId) => claimedNodeIds.has(nodeId)) ||
        group.hiddenEdgeIds.some((edgeId) => claimedEdgeIds.has(edgeId));
    if (conflicts) return false;

    group.hiddenNodeIds.forEach((nodeId) => claimedNodeIds.add(nodeId));
    group.hiddenEdgeIds.forEach((edgeId) => claimedEdgeIds.add(edgeId));
    return true;
};

/**
 * Build the graph to display: every input item, except that each collapsed group's hidden items are replaced by the
 * items it substitutes. Raw items are referenced, never copied.
 */
export const project = <TNode, TEdge>(
    plan: CollapsePlan<TNode, TEdge>,
    expandedGroupIds: ReadonlySet<string>
): ProjectedGraph<TNode, TEdge> => {
    const nodes = createRecord<ViewNode<TNode>>();
    const edges = createRecord<ViewEdge<TEdge>>();
    const collapsedGroupIds = Object.keys(plan.groups).filter((groupId) => !expandedGroupIds.has(groupId));
    const isHiddenBy = (groupId: string | undefined) => groupId !== undefined && !expandedGroupIds.has(groupId);

    for (const [nodeId, node] of Object.entries(plan.input.nodes)) {
        if (!isHiddenBy(plan.groupIdByHiddenNodeId[nodeId])) nodes[nodeId] = { type: 'node', id: nodeId, node };
    }
    for (const [edgeId, edge] of Object.entries(plan.input.edges)) {
        if (!isHiddenBy(plan.groupIdByHiddenEdgeId[edgeId])) {
            edges[edgeId] = { type: 'edge', id: edgeId, source: edge.source, target: edge.target, edge };
        }
    }
    for (const groupId of collapsedGroupIds) {
        const substitute = plan.substitutes[groupId];
        for (const node of substitute.nodes) nodes[node.id] = node;
        for (const edge of substitute.edges) edges[edge.id] = edge;
    }

    return { nodes, edges };
};

/** What an id refers to in the current plan, given which groups are expanded. */
export type ResolvedId =
    /** A raw node or edge that is drawn. */
    | { type: 'item'; id: string; itemType: 'node' | 'edge' }
    /** A raw node or edge hidden inside a collapsed group. */
    | { type: 'hiddenItem'; id: string; itemType: 'node' | 'edge'; group: CollapseGroup }
    /** A node or edge a group draws while collapsed; `visible` is false once the group is expanded. */
    | { type: 'group'; id: string; group: CollapseGroup; visible: boolean }
    /** Not part of this graph, e.g. an id from another query. */
    | { type: 'unknown'; id: string };

export const resolveId = (plan: CollapsePlan, expandedGroupIds: ReadonlySet<string>, id: string): ResolvedId => {
    const substituteGroupId = plan.groupIdBySubstituteId[id];
    if (substituteGroupId) {
        return {
            type: 'group',
            id,
            group: plan.groups[substituteGroupId],
            visible: !expandedGroupIds.has(substituteGroupId),
        };
    }

    const itemType = hasOwn(plan.input.nodes, id) ? 'node' : hasOwn(plan.input.edges, id) ? 'edge' : undefined;
    if (!itemType) return { type: 'unknown', id };

    const groupId = itemType === 'node' ? plan.groupIdByHiddenNodeId[id] : plan.groupIdByHiddenEdgeId[id];
    if (groupId && !expandedGroupIds.has(groupId)) {
        return { type: 'hiddenItem', id, itemType, group: plan.groups[groupId] };
    }

    return { type: 'item', id, itemType };
};

export interface ViewDiff {
    addedNodeIds: string[];
    removedNodeIds: string[];
    addedEdgeIds: string[];
    removedEdgeIds: string[];
}

const difference = (ids: string[], other: Record<string, unknown>): string[] =>
    ids.filter((id) => !Object.prototype.hasOwnProperty.call(other, id));

/** What to add and remove to turn a drawn view into the next one. No previous view means everything is added. */
export const diffViews = (previous: ProjectedGraph | undefined, next: ProjectedGraph): ViewDiff => {
    const previousNodes = previous?.nodes ?? {};
    const previousEdges = previous?.edges ?? {};

    return {
        addedNodeIds: difference(Object.keys(next.nodes), previousNodes),
        removedNodeIds: difference(Object.keys(previousNodes), next.nodes),
        addedEdgeIds: difference(Object.keys(next.edges), previousEdges),
        removedEdgeIds: difference(Object.keys(previousEdges), next.edges),
    };
};
