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

import { leafNodeRule } from './leafNodeRule';
import { MEMBER_OF_GROUP_ID, memberOfInput, testEdge, testInput, testNode } from './mocks';
import { diffViews, planCollapse, project, resolveId } from './plan';
import { ClaimedItems, CollapseRule, LeafNodeGroup } from './types';

const gid = MEMBER_OF_GROUP_ID;

describe('planCollapse with leafNodeRule', () => {
    it('groups leaves sharing anchor, direction, edge kind and node kind', () => {
        const plan = planCollapse(memberOfInput(), [leafNodeRule]);

        expect(Object.keys(plan.groups)).toEqual([gid]);
        expect(plan.groups[gid]).toEqual({
            id: gid,
            type: 'leafNodes',
            hiddenNodeIds: ['u1', 'u2', 'u3'],
            hiddenEdgeIds: ['e1', 'e2', 'e3'],
            anchorId: 'g',
            direction: 'out',
            edgeKind: 'MemberOf',
            edgeLabel: 'MemberOf',
            nodeKind: 'User',
            memberIds: ['u1', 'u2', 'u3'],
            memberEdgeIds: ['e1', 'e2', 'e3'],
        });
    });

    it('indexes hidden node, hidden edge and substitute ids by group', () => {
        const plan = planCollapse(memberOfInput(), [leafNodeRule]);

        expect(plan.groupIdByHiddenNodeId).toEqual({ u1: gid, u2: gid, u3: gid });
        expect(plan.groupIdByHiddenEdgeId).toEqual({ e1: gid, e2: gid, e3: gid });
        expect(plan.groupIdBySubstituteId).toEqual({ [gid]: gid, [`${gid}|edge`]: gid });
    });

    it('builds the leaf substitute from member items', () => {
        const plan = planCollapse(memberOfInput(), [leafNodeRule]);
        const { nodes, edges } = plan.substitutes[gid];

        expect(nodes).toHaveLength(1);
        expect(nodes[0]).toMatchObject({
            type: 'groupNode',
            id: gid,
            groupId: gid,
            kind: 'User',
            label: '3 × User',
            count: 3,
            countLabel: '3',
            isTierZero: false,
            isOwnedObject: false,
        });
        expect(nodes[0].members.map((member) => member.item)).toEqual([{ raw: 'u1' }, { raw: 'u2' }, { raw: 'u3' }]);
        expect(edges).toHaveLength(1);
        expect(edges[0]).toMatchObject({
            type: 'groupEdge',
            id: `${gid}|edge`,
            groupId: gid,
            source: gid,
            target: 'g',
            kind: 'MemberOf',
            label: 'MemberOf',
            labelStyle: 'kind',
            count: 3,
        });
        expect(edges[0].members.map((member) => member.id)).toEqual(['e1', 'e2', 'e3']);
    });

    it('points the substitute edge from the anchor for direction "in"', () => {
        const input = testInput(
            [testNode('g', 'OU'), testNode('c1', 'Computer'), testNode('c2', 'Computer')],
            [testEdge('e1', 'g', 'c1', 'Contains'), testEdge('e2', 'g', 'c2', 'Contains')]
        );
        const groupId = 'collapsed:leaf:g:in:Contains:Computer';
        const plan = planCollapse(input, [leafNodeRule]);

        expect(Object.keys(plan.groups)).toEqual([groupId]);
        expect(plan.substitutes[groupId].edges[0]).toMatchObject({ source: 'g', target: groupId });
    });

    it('marks the substitute as tier zero or owned when any member is', () => {
        const input = testInput(
            [
                testNode('u1', 'User', { isTierZero: true, kinds: ['User', 'Tag_Tier_Zero'] }),
                testNode('u2', 'User', { isOwnedObject: true, kinds: ['User', 'Tag_Owned'] }),
                testNode('g', 'Group'),
            ],
            [testEdge('e1', 'u1', 'g', 'MemberOf'), testEdge('e2', 'u2', 'g', 'MemberOf')]
        );
        const [node] = planCollapse(input, [leafNodeRule]).substitutes[gid].nodes;

        expect(node).toMatchObject({ isTierZero: true, isOwnedObject: true });
        expect(node.kinds).toEqual(['User', 'Tag_Tier_Zero', 'Tag_Owned']);
    });

    it('provides a placement hint for leaf groups', () => {
        expect(planCollapse(memberOfInput(), [leafNodeRule]).placements[gid]).toEqual({
            groupId: gid,
            anchorId: 'g',
            representativeId: gid,
            memberIds: ['u1', 'u2', 'u3'],
        });
    });

    it.each([
        [
            'node kinds differ',
            [testNode('u1', 'User'), testNode('c1', 'Computer'), testNode('g', 'Group')],
            [testEdge('e1', 'u1', 'g', 'MemberOf'), testEdge('e2', 'c1', 'g', 'MemberOf')],
        ],
        [
            'directions differ',
            [testNode('u1', 'User'), testNode('u2', 'User'), testNode('g', 'Group')],
            [testEdge('e1', 'u1', 'g', 'GenericAll'), testEdge('e2', 'g', 'u2', 'GenericAll')],
        ],
        [
            'edge kinds differ',
            [testNode('u1', 'User'), testNode('u2', 'User'), testNode('g', 'Group')],
            [testEdge('e1', 'u1', 'g', 'MemberOf'), testEdge('e2', 'u2', 'g', 'GenericAll')],
        ],
        [
            'only one member matches',
            [testNode('u1', 'User'), testNode('g', 'Group'), testNode('h', 'Group')],
            [testEdge('e1', 'u1', 'g', 'MemberOf'), testEdge('e2', 'g', 'h', 'MemberOf')],
        ],
        [
            'a node has multiple edges to the anchor',
            [testNode('u1', 'User'), testNode('u2', 'User'), testNode('g', 'Group')],
            [
                testEdge('e1', 'u1', 'g', 'GenericAll'),
                testEdge('e2', 'u1', 'g', 'WriteDacl'),
                testEdge('e3', 'u2', 'g', 'GenericAll'),
            ],
        ],
        [
            'the only edges are self-loops',
            [testNode('u1', 'User'), testNode('u2', 'User')],
            [testEdge('e1', 'u1', 'u1', 'Owns'), testEdge('e2', 'u2', 'u2', 'Owns')],
        ],
        ['nodes are isolated', [testNode('u1', 'User'), testNode('u2', 'User')], []],
        [
            'two leaves only connect to each other',
            [testNode('a', 'User'), testNode('b', 'User')],
            [testEdge('e1', 'a', 'b', 'HasSession')],
        ],
    ])('creates no group when %s', (_description, nodes, edges) => {
        expect(planCollapse(testInput(nodes, edges), [leafNodeRule]).groups).toEqual({});
    });

    it('produces identical plans regardless of input order, including ids that differ only by leading zeros', () => {
        const input = memberOfInput();
        const nodes = [...Object.values(input.nodes), testNode('u01', 'User')];
        const edges = [...Object.values(input.edges), testEdge('e01', 'u01', 'g', 'MemberOf')];
        const plan = planCollapse(testInput(nodes, edges), [leafNodeRule]);
        const reversedPlan = planCollapse(testInput([...nodes].reverse(), [...edges].reverse()), [leafNodeRule]);

        expect(reversedPlan.groups).toEqual(plan.groups);
        expect(reversedPlan.substitutes).toEqual(plan.substitutes);
        expect((plan.groups[gid] as LeafNodeGroup).memberIds).toEqual(['u01', 'u1', 'u2', 'u3']);
    });

    it('sorts numeric ids numerically and keeps member edges aligned with members', () => {
        const input = testInput(
            [testNode('10', 'User'), testNode('9', 'User'), testNode('1', 'Group')],
            [testEdge('99', '10', '1', 'MemberOf'), testEdge('100', '9', '1', 'MemberOf')]
        );
        const group = planCollapse(input, [leafNodeRule]).groups['collapsed:leaf:1:out:MemberOf:User'] as LeafNodeGroup;

        expect(group.memberIds).toEqual(['9', '10']);
        expect(group.memberEdgeIds).toEqual(['100', '99']);
    });

    it('takes the edge label from the lowest edge id', () => {
        const input = testInput(
            [testNode('a', 'User'), testNode('b', 'User'), testNode('g', 'Group')],
            [
                { ...testEdge('e2', 'a', 'g', 'MemberOf'), label: 'second' },
                { ...testEdge('e1', 'b', 'g', 'MemberOf'), label: 'first' },
            ]
        );

        expect((planCollapse(input, [leafNodeRule]).groups[gid] as LeafNodeGroup).edgeLabel).toBe('first');
    });
});

/** A leaf group over memberOfInput's u1-u3, with every field set directly. */
const fakeGroup = (overrides: Partial<LeafNodeGroup>): LeafNodeGroup => ({
    id: 'collapsed:fake',
    type: 'leafNodes',
    anchorId: 'g',
    direction: 'out',
    edgeKind: 'MemberOf',
    edgeLabel: 'MemberOf',
    nodeKind: 'User',
    memberIds: ['u1', 'u2', 'u3'],
    memberEdgeIds: ['e1', 'e2', 'e3'],
    hiddenNodeIds: ['u1', 'u2', 'u3'],
    hiddenEdgeIds: ['e1', 'e2', 'e3'],
    ...overrides,
});

const stubRule = (id: string, groups: LeafNodeGroup[]): CollapseRule => ({
    id,
    findGroups: () => groups,
    substitute: () => ({ nodes: [], edges: [] }),
});

describe('planCollapse rule ordering', () => {
    it('gives later rules only unclaimed nodes and edges', () => {
        let received: ClaimedItems | undefined;
        const recorder: CollapseRule = {
            id: 'recorder',
            findGroups: (_input, claimed) => {
                received = { nodeIds: new Set(claimed.nodeIds), edgeIds: new Set(claimed.edgeIds) };
                return [];
            },
            substitute: () => ({ nodes: [], edges: [] }),
        };

        planCollapse(memberOfInput(), [leafNodeRule, recorder]);

        expect([...received!.nodeIds]).toEqual(['u1', 'u2', 'u3']);
        expect([...received!.edgeIds]).toEqual(['e1', 'e2', 'e3']);
    });

    it('lets an earlier rule claim members so the leaf rule keeps only the rest', () => {
        const claimU1 = stubRule('claim', [
            fakeGroup({
                id: 'collapsed:claim',
                memberIds: ['u1'],
                memberEdgeIds: ['e1'],
                hiddenNodeIds: ['u1'],
                hiddenEdgeIds: ['e1'],
            }),
        ]);

        const plan = planCollapse(memberOfInput(), [claimU1, leafNodeRule]);

        expect(Object.keys(plan.groups)).toEqual(['collapsed:claim', gid]);
        expect((plan.groups[gid] as LeafNodeGroup).memberIds).toEqual(['u2', 'u3']);
    });

    it('drops a group that hides an already-claimed item and logs an error', () => {
        const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
        const conflicting = stubRule('conflict', [fakeGroup({ id: 'collapsed:conflict' })]);

        const plan = planCollapse(memberOfInput(), [leafNodeRule, conflicting]);

        expect(Object.keys(plan.groups)).toEqual([gid]);
        expect(errorSpy).toHaveBeenCalled();
        errorSpy.mockRestore();
    });

    it('drops a group whose id is already taken and logs an error', () => {
        const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
        const single = (nodeId: string, edgeId: string) =>
            fakeGroup({
                id: 'collapsed:duplicate',
                memberIds: [nodeId],
                memberEdgeIds: [edgeId],
                hiddenNodeIds: [nodeId],
                hiddenEdgeIds: [edgeId],
            });

        const plan = planCollapse(memberOfInput(), [stubRule('duplicate', [single('u1', 'e1'), single('u2', 'e2')])]);

        expect(plan.groups['collapsed:duplicate'].hiddenNodeIds).toEqual(['u1']);
        expect(project(plan, new Set()).nodes.u1).toBeUndefined();
        expect(project(plan, new Set()).nodes.u2).toBeDefined();
        expect(resolveId(plan, new Set(), 'u2')).toEqual({ type: 'item', id: 'u2', itemType: 'node' });
        expect(errorSpy).toHaveBeenCalled();
        errorSpy.mockRestore();
    });
});

describe('project', () => {
    const plan = () => planCollapse(memberOfInput(), [leafNodeRule]);

    it('replaces a collapsed group with its substitute', () => {
        const view = project(plan(), new Set());

        expect(Object.keys(view.nodes).sort()).toEqual([gid, 'g'].sort());
        expect(view.nodes.g).toEqual({ type: 'node', id: 'g', node: expect.objectContaining({ item: { raw: 'g' } }) });
        expect(view.nodes[gid].type).toBe('groupNode');
        expect(Object.keys(view.edges)).toEqual([`${gid}|edge`]);
        expect(view.edges[`${gid}|edge`].type).toBe('groupEdge');
    });

    it('shows members of expanded groups and no substitute', () => {
        const view = project(plan(), new Set([gid]));

        expect(Object.keys(view.nodes).sort()).toEqual(['g', 'u1', 'u2', 'u3']);
        expect(Object.keys(view.edges).sort()).toEqual(['e1', 'e2', 'e3']);
        expect(view.edges.e1).toMatchObject({ type: 'edge', source: 'u1', target: 'g' });
    });

    it('keeps raw items untouched by reference', () => {
        const collapsePlan = plan();
        const view = project(collapsePlan, new Set([gid]));
        const node = view.nodes.g;
        const edge = view.edges.e1;

        expect(node.type === 'node' && node.node).toBe(collapsePlan.input.nodes.g);
        expect(edge.type === 'edge' && edge.edge).toBe(collapsePlan.input.edges.e1);
    });
});

describe('project with inherited property names as ids', () => {
    it('keeps a node whose id is __proto__ as an own entry', () => {
        const input = testInput([testNode('__proto__', 'User'), testNode('g', 'Group')], []);
        const view = project(planCollapse(input, [leafNodeRule]), new Set());

        expect(Object.prototype.hasOwnProperty.call(view.nodes, '__proto__')).toBe(true);
        expect(Object.keys(view.nodes).sort()).toEqual(['__proto__', 'g']);
    });
});

describe('resolveId', () => {
    const plan = planCollapse(memberOfInput(), [leafNodeRule]);
    const group = plan.groups[gid];
    const collapsed = new Set<string>();
    const expanded = new Set([gid]);

    it('resolves drawn nodes and edges as items', () => {
        expect(resolveId(plan, collapsed, 'g')).toEqual({ type: 'item', id: 'g', itemType: 'node' });
        expect(resolveId(plan, expanded, 'e1')).toEqual({ type: 'item', id: 'e1', itemType: 'edge' });
    });

    it('resolves hidden members and hidden member edges to their group', () => {
        expect(resolveId(plan, collapsed, 'u1')).toEqual({ type: 'hiddenItem', id: 'u1', itemType: 'node', group });
        expect(resolveId(plan, collapsed, 'e1')).toEqual({ type: 'hiddenItem', id: 'e1', itemType: 'edge', group });
    });

    it('resolves substitute ids to their group with visibility', () => {
        expect(resolveId(plan, collapsed, gid)).toEqual({ type: 'group', id: gid, group, visible: true });
        expect(resolveId(plan, collapsed, `${gid}|edge`)).toEqual({
            type: 'group',
            id: `${gid}|edge`,
            group,
            visible: true,
        });
        expect(resolveId(plan, expanded, gid)).toEqual({ type: 'group', id: gid, group, visible: false });
        expect(resolveId(plan, expanded, 'u1')).toEqual({ type: 'item', id: 'u1', itemType: 'node' });
    });

    it('resolves ids from another graph as unknown', () => {
        expect(resolveId(plan, collapsed, 'collapsed:leaf:x:out:A:B')).toEqual({
            type: 'unknown',
            id: 'collapsed:leaf:x:out:A:B',
        });
        expect(resolveId(plan, collapsed, 'zzz')).toEqual({ type: 'unknown', id: 'zzz' });
    });

    it.each(['constructor', 'toString', '__proto__', 'hasOwnProperty'])(
        'resolves %s, an inherited property name, as unknown',
        (id) => {
            expect(resolveId(plan, collapsed, id)).toEqual({ type: 'unknown', id });
        }
    );

    it('resolves a node whose id is an inherited property name', () => {
        const input = testInput([testNode('constructor', 'User'), testNode('g', 'Group')], []);

        expect(resolveId(planCollapse(input, [leafNodeRule]), collapsed, 'constructor')).toEqual({
            type: 'item',
            id: 'constructor',
            itemType: 'node',
        });
    });
});

describe('diffViews', () => {
    const plan = planCollapse(memberOfInput(), [leafNodeRule]);

    it('lists added and removed nodes and edges', () => {
        const diff = diffViews(project(plan, new Set()), project(plan, new Set([gid])));

        expect(diff).toEqual({
            addedNodeIds: ['u1', 'u2', 'u3'],
            removedNodeIds: [gid],
            addedEdgeIds: ['e1', 'e2', 'e3'],
            removedEdgeIds: [`${gid}|edge`],
        });
    });

    it('treats a missing previous view as everything added', () => {
        const diff = diffViews(undefined, project(plan, new Set()));

        expect(diff.addedNodeIds.sort()).toEqual([gid, 'g'].sort());
        expect(diff.addedEdgeIds).toEqual([`${gid}|edge`]);
        expect(diff.removedNodeIds).toEqual([]);
        expect(diff.removedEdgeIds).toEqual([]);
    });
});
