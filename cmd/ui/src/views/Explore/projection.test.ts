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
    createMockView,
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
import { applyViewChange, graphDataToProjectionInput, projectedViewToGraphData } from './projection';
import { initGraph, sequentialLayout, standardLayout } from './utils';

vi.mock('./utils', async (importOriginal) => {
    const actual = await importOriginal<typeof import('./utils')>();
    return {
        ...actual,
        sequentialLayout: vi.fn(actual.sequentialLayout),
        standardLayout: vi.fn(actual.standardLayout),
    };
});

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

    // Four relationships from alice to the workstation, two of them AdminTo with different ids: the chart draws one
    // AdminTo, so the badge counts 3 and expanding draws 3.
    it('keeps the first of several edges with the same source, kind and target', () => {
        const raw = mockParallelGraphData();
        raw.edges.push({ ...raw.edges[0], id: 15 });

        expect(Object.keys(graphDataToProjectionInput(raw).edges)).toEqual([
            ...mockParallelEdgeKeys,
            mockReverseEdgeKey,
        ]);
        const badge = projectedViewToGraphData(createMockView(raw)).edges.find(
            (edge) => edge.key === mockAliceToWorkstationEdgeId
        );
        expect(badge?.collapsed?.count).toBe(3);
    });
});

describe('projectedViewToGraphData', () => {
    it('converts a collapsed view without raw data', () => {
        const raw = mockMemberOfGraphData();
        const data = projectedViewToGraphData(createMockView(raw));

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
        const data = projectedViewToGraphData(createMockView(raw, [mockUsersGroupId]));

        expect(data.nodes[alice]).toBe(raw.nodes[alice]);
        expect(data.edges).toEqual(raw.edges.map((edge, index) => ({ ...edge, key: mockMemberOfEdgeKeys[index] })));
    });

    it('carries the count and member kinds of collapsed relationships', () => {
        const data = projectedViewToGraphData(createMockView(mockParallelGraphData()));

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
    const drawn = createMockView(data);
    const graph = initGraph(projectedViewToGraphData(drawn), options);
    const apply = (expandedGroupIds: string[], layout: 'sequential' | 'standard' = 'sequential') =>
        applyViewChange(graph, drawn, createMockView(data, expandedGroupIds), { ...options, layout });
    const getPositions = () => graph.nodes().map((id) => ({ ...graph.getNodeAttributes(id) }));
    return { graph, apply, getPositions };
};

describe('applyViewChange', () => {
    it('replaces the representative with its members in place', () => {
        const { graph, apply } = setup();

        apply([mockUsersGroupId]);

        expect(graph.hasNode(mockUsersGroupId)).toBe(false);
        expect(graph.hasEdge(mockUsersGroupEdgeId)).toBe(false);
        expect(graph.order).toBe(4);
        for (const edgeKey of mockMemberOfEdgeKeys) expect(graph.hasEdge(edgeKey)).toBe(true);
    });

    it.each([
        ['sequential', sequentialLayout, standardLayout],
        ['standard', standardLayout, sequentialLayout],
    ] as const)('runs the %s layout again when nodes change', (layout, chosenLayout, otherLayout) => {
        const { graph, apply } = setup(mockTwoGroupGraphData());
        vi.mocked(chosenLayout).mockClear();
        vi.mocked(otherLayout).mockClear();

        apply([mockUsersGroupId, mockComputersGroupId], layout);

        expect(graph.order).toBe(6);
        for (const id of [...userIds, workstation1, workstation2]) expect(graph.hasNode(id)).toBe(true);
        expect(chosenLayout).toHaveBeenCalledExactlyOnceWith(graph);
        expect(otherLayout).not.toHaveBeenCalled();
    });

    it('curves every edge between two nodes apart after relationships expand, without moving nodes', () => {
        const { graph, apply, getPositions } = setup(mockParallelGraphData());
        const positionsBefore = getPositions();

        apply([mockAliceToWorkstationGroupId]);

        const pairEdgeKeys = [...mockParallelEdgeKeys, mockReverseEdgeKey];
        expect(graph.hasEdge(mockAliceToWorkstationEdgeId)).toBe(false);
        expect(graph.edges().sort()).toEqual([...pairEdgeKeys].sort());
        const edges = pairEdgeKeys.map((key) => graph.getEdgeAttributes(key));
        for (const edge of edges) expect(edge).toMatchObject({ type: 'curved', groupSize: 4 });
        expect(new Set(edges.map((edge) => edge.groupPosition)).size).toBe(4);
        expect(getPositions()).toEqual(positionsBefore);
    });

    it('changes nothing when the view is the same', () => {
        const { graph, apply, getPositions } = setup(mockParallelGraphData());
        const positionsBefore = getPositions();
        const edgesBefore = graph.edges();

        apply([]);

        expect(graph.edges()).toEqual(edgesBefore);
        expect(getPositions()).toEqual(positionsBefore);
    });
});
