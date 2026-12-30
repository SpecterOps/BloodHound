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
import { AB_GROUP_ID, MEMBER_OF_GROUP_ID, parallelEdgesInput, testEdge, testInput, testNode } from './mocks';
import { planCollapse, project } from './plan';
import { relationshipRule } from './relationshipRule';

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

    // The leaf rule and this one never hide the same item: a node joined to its neighbour by two relationships is no
    // leaf, so its relationships are grouped instead.
    it("groups a node's two relationships to a neighbour whose leaves are grouped", () => {
        const input = testInput(
            [
                testNode('u1', 'User'),
                testNode('u2', 'User'),
                testNode('u3', 'User'),
                testNode('p', 'User'),
                testNode('g', 'Group'),
            ],
            [
                testEdge('e1', 'u1', 'g', 'MemberOf'),
                testEdge('e2', 'u2', 'g', 'MemberOf'),
                testEdge('e3', 'u3', 'g', 'MemberOf'),
                testEdge('pg1', 'p', 'g', 'MemberOf'),
                testEdge('pg2', 'p', 'g', 'AdminTo'),
            ]
        );
        const pairGroupId = createRelationshipGroupId('p', 'g');

        const plan = planCollapse(input, rules);

        expect(Object.keys(plan.groups).sort()).toEqual([MEMBER_OF_GROUP_ID, pairGroupId].sort());
        expect(plan.groups[MEMBER_OF_GROUP_ID].hiddenEdgeIds).toEqual(['e1', 'e2', 'e3']);
        expect(plan.groups[pairGroupId].hiddenEdgeIds).toEqual(['pg1', 'pg2']);
    });

    it('expands to the original relationships', () => {
        const view = project(planCollapse(parallelEdgesInput(), rules), new Set([AB_GROUP_ID]));

        expect(Object.keys(view.edges)).toEqual(expect.arrayContaining(['ab1', 'ab2', 'ab3']));
        expect(view.edges[createGroupEdgeId(AB_GROUP_ID)]).toBeUndefined();
    });
});
