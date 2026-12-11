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

import { lightTheme } from 'bh-shared-ui';
import {
    createMockLoadedController,
    mockAliceToWorkstationEdgeId,
    mockAliceToWorkstationGroupId,
    mockComputersGroupId,
    mockMemberOfEdgeKeys,
    mockMemberOfGraphData,
    mockNodeIds,
    mockParallelEdgeKeys,
    mockParallelGraphData,
    mockReverseEdgeKey,
    mockTwoGroupGraphData,
    mockUsersGroupEdgeId,
    mockUsersGroupId,
} from './mocks';
import { applyProjectionChanges, graphDataToProjectionInput, projectedViewToGraphData } from './projection';
import { initGraph } from './utils';

const { alice, bob, carol, itAdmins, workstation1, workstation2 } = mockNodeIds;
const userIds = [alice, bob, carol];

describe('graphDataToProjectionInput', () => {
    it('converts nodes and carries the raw objects', () => {
        const raw = mockMemberOfGraphData();
        const input = graphDataToProjectionInput(raw);

        expect(input.nodes[alice]).toEqual({
            id: alice,
            kind: 'User',
            kinds: ['User', 'Tag_Tier_One'],
            label: 'ALICE@CORP.LOCAL',
            objectId: 'S-1-5-21-1000-1101',
            isTierZero: false,
            isOwnedObject: false,
            item: raw.nodes[alice],
        });
    });

    it('keys edges by their graphology key', () => {
        const raw = mockMemberOfGraphData();
        const input = graphDataToProjectionInput(raw);
        const [aliceMemberOfKey] = mockMemberOfEdgeKeys;

        expect(Object.keys(input.edges)).toEqual(mockMemberOfEdgeKeys);
        expect(input.edges[aliceMemberOfKey]).toEqual({
            id: aliceMemberOfKey,
            source: alice,
            target: itAdmins,
            kind: 'MemberOf',
            label: 'MemberOf',
            item: raw.edges[0],
        });
    });
});

describe('projectedViewToGraphData', () => {
    it('converts a collapsed view without raw data', () => {
        const raw = mockMemberOfGraphData();
        const data = projectedViewToGraphData(createMockLoadedController(raw).getSnapshot()!.view);

        expect(Object.keys(data.nodes).sort()).toEqual([mockUsersGroupId, itAdmins].sort());
        expect(data.nodes[itAdmins]).toBe(raw.nodes[itAdmins]);
        expect(data.nodes[mockUsersGroupId]).toMatchObject({
            label: '3 × User',
            kind: 'User',
            lastSeen: '',
            objectId: '',
        });
        expect(data.nodes[mockUsersGroupId].collapsed).toEqual({
            groupId: mockUsersGroupId,
            count: 3,
            countLabel: '3',
        });
        expect(data.edges).toEqual([
            expect.objectContaining({
                id: mockUsersGroupEdgeId,
                key: mockUsersGroupEdgeId,
                source: mockUsersGroupId,
                target: itAdmins,
                label: 'MemberOf',
            }),
        ]);
    });

    it('returns raw objects with their keys for expanded groups', () => {
        const raw = mockMemberOfGraphData();
        const controller = createMockLoadedController(raw);
        controller.expand(mockUsersGroupId);

        const data = projectedViewToGraphData(controller.getSnapshot()!.view);

        expect(data.nodes[alice]).toBe(raw.nodes[alice]);
        expect(data.edges).toEqual(raw.edges.map((edge, index) => ({ ...edge, key: mockMemberOfEdgeKeys[index] })));
    });

    it('carries the count and member kinds of collapsed relationships', () => {
        const data = projectedViewToGraphData(createMockLoadedController(mockParallelGraphData()).getSnapshot()!.view);

        expect(data.edges).toContainEqual(
            expect.objectContaining({
                key: mockAliceToWorkstationEdgeId,
                source: alice,
                target: workstation1,
                label: '3',
                collapsed: {
                    groupId: mockAliceToWorkstationGroupId,
                    count: 3,
                    labelStyle: 'badge',
                    memberKinds: ['AdminTo', 'CanRDP', 'HasSession'],
                },
            })
        );
    });
});

const options = {
    theme: lightTheme,
    hideNodes: false,
    customIcons: {},
    darkMode: false,
    tagGlyphs: {},
    pzFeatureFlagEnabled: false,
};

const setup = (data = mockMemberOfGraphData()) => {
    const controller = createMockLoadedController(data);
    const drawn = controller.getSnapshot()!;
    const graph = initGraph(projectedViewToGraphData(drawn.view), options);
    const apply = (layout: 'sequential' | 'standard' = 'sequential') =>
        applyProjectionChanges(
            graph,
            drawn.view,
            controller.getSnapshot()!.view,
            controller.getIntentSince(drawn.version),
            { ...options, layout }
        );
    return { controller, graph, apply };
};

describe('applyProjectionChanges', () => {
    it('replaces the representative with its members in place', () => {
        const { controller, graph, apply } = setup();
        const anchorBefore = { ...graph.getNodeAttributes(itAdmins) };

        controller.expand(mockUsersGroupId);
        apply();

        expect(graph.hasNode(mockUsersGroupId)).toBe(false);
        expect(graph.hasEdge(mockUsersGroupEdgeId)).toBe(false);
        expect(graph.order).toBe(4);
        for (const edgeKey of mockMemberOfEdgeKeys) expect(graph.hasEdge(edgeKey)).toBe(true);
        expect(graph.getNodeAttributes(itAdmins)).toMatchObject({ x: anchorBefore.x, y: anchorBefore.y });
    });

    it('places members around the representative position at expand time', () => {
        const { controller, graph, apply } = setup();
        graph.mergeNodeAttributes(mockUsersGroupId, { x: 900, y: 900 });

        controller.expand(mockUsersGroupId);
        apply();

        const members = userIds.map((id) => graph.getNodeAttributes(id));
        for (const member of members) expect(member.x).toBe(900);
        expect(members.reduce((sum, member) => sum + member.y, 0) / members.length).toBeCloseTo(900);
    });

    it('places members of every merged expansion', () => {
        const { controller, graph, apply } = setup(mockTwoGroupGraphData());
        graph.mergeNodeAttributes(mockUsersGroupId, { x: 900, y: 0 });
        graph.mergeNodeAttributes(mockComputersGroupId, { x: -900, y: 0 });

        controller.expand(mockUsersGroupId);
        controller.expand(mockComputersGroupId);
        apply();

        for (const id of userIds) expect(graph.getNodeAttribute(id, 'x')).toBe(900);
        for (const id of [workstation1, workstation2]) expect(graph.getNodeAttribute(id, 'x')).toBe(-900);
    });

    it('re-lays out the whole graph in place for expand all', () => {
        const { controller, graph, apply } = setup();

        controller.expandAll();
        apply('standard');

        expect(graph.order).toBe(4);
        graph.forEachNode((_id, attributes) => {
            expect(Number.isFinite(attributes.x)).toBe(true);
            expect(Number.isFinite(attributes.y)).toBe(true);
        });
    });

    it('curves every edge between two nodes apart after relationships expand', () => {
        const { controller, graph, apply } = setup(mockParallelGraphData());
        const positionsBefore = graph.nodes().map((id) => ({ ...graph.getNodeAttributes(id) }));

        controller.expand(mockAliceToWorkstationGroupId);
        apply();

        const pairEdgeKeys = [...mockParallelEdgeKeys, mockReverseEdgeKey];
        expect(graph.hasEdge(mockAliceToWorkstationEdgeId)).toBe(false);
        expect(graph.edges().sort()).toEqual([...pairEdgeKeys].sort());
        const edges = pairEdgeKeys.map((key) => graph.getEdgeAttributes(key));
        for (const edge of edges) expect(edge).toMatchObject({ type: 'curved', groupSize: 4 });
        expect(new Set(edges.map((edge) => edge.groupPosition)).size).toBe(4);
        expect(graph.nodes().map((id) => ({ ...graph.getNodeAttributes(id) }))).toEqual(positionsBefore);
    });

    it('throws for a reload intent, which needs a new graph', () => {
        const controller = createMockLoadedController(mockMemberOfGraphData());
        const { view } = controller.getSnapshot()!;
        const graph = initGraph(projectedViewToGraphData(view), options);

        expect(() =>
            applyProjectionChanges(graph, view, view, controller.getIntentSince(undefined), {
                ...options,
                layout: 'sequential',
            })
        ).toThrow();
    });
});
