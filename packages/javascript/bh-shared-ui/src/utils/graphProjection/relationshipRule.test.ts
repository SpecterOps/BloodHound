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

import { createGroupEdgeId, createRelationshipGroupId } from './ids';
import { leafNodeRule } from './leafNodeRule';
import { AB_GROUP_ID, parallelEdgesInput, testEdge } from './mocks';
import { planCollapse, project } from './plan';
import { relationshipRule } from './relationshipRule';
import { CollapseRule, LeafNodeGroup } from './types';

const rules = [leafNodeRule, relationshipRule];

describe('relationshipRule', () => {
    it('groups the edges of an ordered pair', () => {
        const plan = planCollapse(parallelEdgesInput(), rules);

        expect(Object.keys(plan.groups)).toEqual([AB_GROUP_ID]);
        expect(plan.groups[AB_GROUP_ID]).toEqual({
            id: AB_GROUP_ID,
            type: 'relationships',
            sourceId: 'a',
            targetId: 'b',
            memberEdgeIds: ['ab1', 'ab2', 'ab3'],
            hiddenNodeIds: [],
            hiddenEdgeIds: ['ab1', 'ab2', 'ab3'],
        });
    });

    it('keeps opposite directions apart', () => {
        const input = parallelEdgesInput();
        input.edges.ba2 = testEdge('ba2', 'b', 'a', 'CanRDP');

        const plan = planCollapse(input, rules);

        expect(Object.keys(plan.groups).sort()).toEqual([AB_GROUP_ID, createRelationshipGroupId('b', 'a')].sort());
        expect(plan.groups[createRelationshipGroupId('b', 'a')].hiddenEdgeIds).toEqual(['ba1', 'ba2']);
    });

    it('draws one badge edge in place of the pair', () => {
        const view = project(planCollapse(parallelEdgesInput(), rules), new Set());
        const edgeId = createGroupEdgeId(AB_GROUP_ID);
        const edge = view.edges[edgeId];

        expect(edge).toMatchObject({
            type: 'groupEdge',
            groupId: AB_GROUP_ID,
            source: 'a',
            target: 'b',
            kind: 'Relationships',
            label: '3',
            labelStyle: 'badge',
            count: 3,
        });
        expect(edge.type === 'groupEdge' && edge.members.map((member) => member.id)).toEqual(['ab1', 'ab2', 'ab3']);
        expect(Object.keys(view.edges).sort()).toEqual(['aa1', 'aa2', 'ac1', 'ba1', edgeId].sort());
        expect(Object.keys(view.nodes).sort()).toEqual(['a', 'b', 'c']);
    });

    it('skips edges claimed by earlier rules', () => {
        const claimAb1: CollapseRule<LeafNodeGroup> = {
            id: 'claim',
            findGroups: () => [
                {
                    id: 'collapsed:test',
                    type: 'leafNodes',
                    anchorId: 'b',
                    direction: 'out',
                    edgeKind: 'AdminTo',
                    edgeLabel: 'AdminTo',
                    nodeKind: 'User',
                    memberIds: [],
                    memberEdgeIds: ['ab1'],
                    hiddenNodeIds: [],
                    hiddenEdgeIds: ['ab1'],
                },
            ],
            substitute: () => ({ nodes: [], edges: [] }),
        };

        const plan = planCollapse(parallelEdgesInput(), [claimAb1, relationshipRule]);

        expect(plan.groups[AB_GROUP_ID].hiddenEdgeIds).toEqual(['ab2', 'ab3']);
    });

    it('expands to the original relationships', () => {
        const view = project(planCollapse(parallelEdgesInput(), rules), new Set([AB_GROUP_ID]));

        expect(Object.keys(view.edges)).toEqual(expect.arrayContaining(['ab1', 'ab2', 'ab3']));
        expect(view.edges[createGroupEdgeId(AB_GROUP_ID)]).toBeUndefined();
    });
});
