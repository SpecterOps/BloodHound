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

import { formatCollapsedCount } from './format';
import { compareIds, createGroupEdgeId, createRelationshipGroupId } from './ids';
import { ClaimedItems, CollapseRule, GroupSubstitute, ProjectionInput, RelationshipGroup } from './types';

const MINIMUM_GROUP_SIZE = 2;

/** The kind of the edge drawn for collapsed relationships; its members' kinds are on the members. */
export const RELATIONSHIPS_EDGE_KIND = 'Relationships';

const findRelationshipGroups = (input: ProjectionInput, claimed: ClaimedItems): RelationshipGroup[] => {
    const edgeIdsByPair = new Map<string, { sourceId: string; targetId: string; edgeIds: string[] }>();

    for (const edge of Object.values(input.edges)) {
        if (edge.source === edge.target || claimed.edgeIds.has(edge.id)) continue;
        if (!input.nodes[edge.source] || !input.nodes[edge.target]) continue;

        const groupId = createRelationshipGroupId(edge.source, edge.target);
        const pair = edgeIdsByPair.get(groupId);
        if (pair) pair.edgeIds.push(edge.id);
        else edgeIdsByPair.set(groupId, { sourceId: edge.source, targetId: edge.target, edgeIds: [edge.id] });
    }

    return [...edgeIdsByPair]
        .filter(([, pair]) => pair.edgeIds.length >= MINIMUM_GROUP_SIZE)
        .map(([groupId, { sourceId, targetId, edgeIds }]) => {
            const memberEdgeIds = [...edgeIds].sort(compareIds);
            return {
                id: groupId,
                type: 'relationships',
                sourceId,
                targetId,
                memberEdgeIds,
                hiddenNodeIds: [],
                hiddenEdgeIds: memberEdgeIds,
            };
        });
};

const substituteRelationshipGroup = <TNode, TEdge>(
    group: RelationshipGroup,
    input: ProjectionInput<TNode, TEdge>
): GroupSubstitute<TNode, TEdge> => {
    const members = group.memberEdgeIds.map((edgeId) => input.edges[edgeId]);

    return {
        nodes: [],
        edges: [
            {
                type: 'groupEdge',
                id: createGroupEdgeId(group.id),
                groupId: group.id,
                source: group.sourceId,
                target: group.targetId,
                kind: RELATIONSHIPS_EDGE_KIND,
                label: formatCollapsedCount(members.length),
                labelStyle: 'badge',
                count: members.length,
                members,
            },
        ],
    };
};

/**
 * Groups the relationships from one node to another when there are two or more (A -> B and B -> A are separate
 * groups; self-loops are never grouped). A collapsed group draws one edge with a count glyph; nothing moves when it
 * expands, so it has no placement.
 */
export const relationshipRule: CollapseRule<RelationshipGroup> = {
    id: 'relationships',
    findGroups: findRelationshipGroups,
    substitute: substituteRelationshipGroup,
};
