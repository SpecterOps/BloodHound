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

import { formatCollapsedCount, formatCollapsedLabel } from './format';
import { compareIds, createGroupEdgeId, createLeafGroupId } from './ids';
import {
    ClaimedItems,
    CollapseDirection,
    CollapseRule,
    GroupSubstitute,
    LeafNodeGroup,
    ProjectionEdge,
    ProjectionInput,
} from './types';

const MINIMUM_GROUP_SIZE = 2;

/** A group in the making: its signature, and each member with the one edge that joins it to the anchor. */
interface LeafCandidate {
    id: string;
    anchorId: string;
    direction: CollapseDirection;
    edgeKind: string;
    nodeKind: string;
    members: { nodeId: string; edgeId: string }[];
}

const findLeafGroups = (input: ProjectionInput, claimed: ClaimedItems): LeafNodeGroup[] => {
    const incidentEdges = new Map<string, ProjectionEdge[]>();
    const candidates = new Map<string, LeafCandidate>();

    const addIncidentEdge = (nodeId: string, edge: ProjectionEdge) => {
        const edges = incidentEdges.get(nodeId);
        if (edges) edges.push(edge);
        else incidentEdges.set(nodeId, [edge]);
    };

    for (const edge of Object.values(input.edges)) {
        addIncidentEdge(edge.source, edge);
        if (edge.target !== edge.source) addIncidentEdge(edge.target, edge);
    }

    for (const [nodeId, edges] of incidentEdges) {
        const node = input.nodes[nodeId];
        const edge = edges[0];
        if (!node || edges.length !== 1 || edge.source === edge.target) continue;
        if (claimed.nodeIds.has(nodeId) || claimed.edgeIds.has(edge.id)) continue;

        const direction: CollapseDirection = edge.source === nodeId ? 'out' : 'in';
        const anchorId = direction === 'out' ? edge.target : edge.source;
        if (!input.nodes[anchorId]) continue;

        const groupId = createLeafGroupId({ anchorId, direction, edgeKind: edge.kind, nodeKind: node.kind });
        const candidate = candidates.get(groupId);

        if (candidate) {
            candidate.members.push({ nodeId, edgeId: edge.id });
        } else {
            candidates.set(groupId, {
                id: groupId,
                anchorId,
                direction,
                edgeKind: edge.kind,
                nodeKind: node.kind,
                members: [{ nodeId, edgeId: edge.id }],
            });
        }
    }

    return [...candidates.values()]
        .filter((candidate) => candidate.members.length >= MINIMUM_GROUP_SIZE)
        .map(({ members, ...signature }): LeafNodeGroup => {
            const sortedMembers = [...members].sort((left, right) => compareIds(left.nodeId, right.nodeId));
            const memberIds = sortedMembers.map((member) => member.nodeId);
            const memberEdgeIds = sortedMembers.map((member) => member.edgeId);
            const lowestEdgeId = memberEdgeIds.reduce((lowest, edgeId) =>
                compareIds(edgeId, lowest) < 0 ? edgeId : lowest
            );

            return {
                ...signature,
                type: 'leafNodes',
                // The label comes from the lowest edge id so that it does not depend on input order.
                edgeLabel: input.edges[lowestEdgeId].label,
                memberIds,
                memberEdgeIds,
                hiddenNodeIds: memberIds,
                hiddenEdgeIds: memberEdgeIds,
            };
        });
};

const substituteLeafGroup = <TNode, TEdge>(
    group: LeafNodeGroup,
    input: ProjectionInput<TNode, TEdge>
): GroupSubstitute<TNode, TEdge> => {
    const members = group.memberIds.map((memberId) => input.nodes[memberId]);
    const memberEdges = group.memberEdgeIds.map((edgeId) => input.edges[edgeId]);
    const count = members.length;
    const edgeId = createGroupEdgeId(group.id);

    return {
        nodes: [
            {
                type: 'groupNode',
                id: group.id,
                groupId: group.id,
                kind: group.nodeKind,
                kinds: [...new Set(members.flatMap((member) => member.kinds))],
                label: formatCollapsedLabel(count, group.nodeKind),
                isTierZero: members.some((member) => member.isTierZero),
                isOwnedObject: members.some((member) => member.isOwnedObject),
                count,
                countLabel: formatCollapsedCount(count),
                members,
            },
        ],
        edges: [
            {
                type: 'groupEdge',
                id: edgeId,
                groupId: group.id,
                source: group.direction === 'out' ? group.id : group.anchorId,
                target: group.direction === 'out' ? group.anchorId : group.id,
                kind: group.edgeKind,
                label: group.edgeLabel,
                labelStyle: 'kind',
                count,
                members: memberEdges,
            },
        ],
    };
};

/**
 * Groups leaf nodes (exactly one incident edge, not a self-loop) that share their single neighbor, the edge
 * direction, the edge kind and the node kind. A collapsed group draws one node ("3 × User") and one edge to the
 * neighbor; expanded members are placed around that node.
 */
export const leafNodeRule: CollapseRule<LeafNodeGroup> = {
    id: 'leaf',
    findGroups: findLeafGroups,
    substitute: substituteLeafGroup,
    placement: (group) => ({
        groupId: group.id,
        anchorId: group.anchorId,
        representativeId: group.id,
        memberIds: group.memberIds,
    }),
};
