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
import {
    createGroupEdgeId,
    createLeafGroupId,
    createRelationshipGroupId,
    leafNodeRule,
    planCollapse,
    project,
    REL_ID_PREFIX,
    relationshipRule,
} from 'bh-shared-ui';
import { GraphData, GraphEdge, GraphNode } from 'js-client-library';
import { ExploreProjectedGraph, graphDataToProjectionInput } from './projection';

/**
 * For use in test files that exercise graph collapsing. Alice, Bob and Carol are members of IT Admins and of nothing
 * else, so they collapse into one group. `mockTwoGroupGraphData` adds two workstations IT Admins is admin of, which
 * collapse into a second group on the same anchor.
 */
export const mockNodeIds = {
    alice: '1',
    bob: '2',
    carol: '3',
    itAdmins: '4',
    workstation1: '5',
    workstation2: '6',
} as const;

const memberOfEdgeIds = [1, 2, 3];
/** The graphology keys of the users' MemberOf edges. */
export const mockMemberOfEdgeKeys = memberOfEdgeIds.map((edgeId) => `${REL_ID_PREFIX}${edgeId}`);

export const mockUsersGroupId = createLeafGroupId({
    anchorId: mockNodeIds.itAdmins,
    direction: 'out',
    edgeKind: 'MemberOf',
    nodeKind: 'User',
});
export const mockUsersGroupEdgeId = createGroupEdgeId(mockUsersGroupId);
export const mockComputersGroupId = createLeafGroupId({
    anchorId: mockNodeIds.itAdmins,
    direction: 'in',
    edgeKind: 'AdminTo',
    nodeKind: 'Computer',
});

const mockNode = (label: string, kind: string, objectId: string, tagKinds: string[] = []): GraphNode => ({
    label,
    kind,
    kinds: [kind, ...tagKinds],
    objectId,
    lastSeen: '',
    isTierZero: false,
    isOwnedObject: false,
});

const mockEdge = (id: number, source: string, target: string, kind: string): GraphEdge => ({
    id,
    source,
    target,
    label: kind,
    kind,
    lastSeen: '',
});

export const mockMemberOfGraphData = (): GraphData => ({
    nodes: {
        [mockNodeIds.alice]: mockNode('ALICE@CORP.LOCAL', 'User', 'S-1-5-21-1000-1101', ['Tag_Tier_One']),
        [mockNodeIds.bob]: mockNode('BOB@CORP.LOCAL', 'User', 'S-1-5-21-1000-1102', ['Tag_Tier_Zero']),
        [mockNodeIds.carol]: mockNode('CAROL@CORP.LOCAL', 'User', 'S-1-5-21-1000-1103'),
        [mockNodeIds.itAdmins]: mockNode('IT ADMINS@CORP.LOCAL', 'Group', 'S-1-5-21-1000-2101'),
    },
    edges: [mockNodeIds.alice, mockNodeIds.bob, mockNodeIds.carol].map((userId, index) =>
        mockEdge(memberOfEdgeIds[index], userId, mockNodeIds.itAdmins, 'MemberOf')
    ),
});

export const mockTwoGroupGraphData = (): GraphData => {
    const data = mockMemberOfGraphData();
    return {
        nodes: {
            ...data.nodes,
            [mockNodeIds.workstation1]: mockNode('WS01.CORP.LOCAL', 'Computer', 'S-1-5-21-1000-3101'),
            [mockNodeIds.workstation2]: mockNode('WS02.CORP.LOCAL', 'Computer', 'S-1-5-21-1000-3102'),
        },
        edges: [
            ...data.edges,
            mockEdge(4, mockNodeIds.itAdmins, mockNodeIds.workstation1, 'AdminTo'),
            mockEdge(5, mockNodeIds.itAdmins, mockNodeIds.workstation2, 'AdminTo'),
        ],
    };
};

/**
 * Alice has three relationships to WS01 (AdminTo, CanRDP, HasSession), collapsed into one aggregate; WS01 has one
 * back (HasSession), drawn as is.
 */
export const mockParallelEdgeKeys = [11, 12, 13].map((edgeId) => `${REL_ID_PREFIX}${edgeId}`);
export const mockReverseEdgeKey = `${REL_ID_PREFIX}14`;
export const mockAliceToWorkstationGroupId = createRelationshipGroupId(mockNodeIds.alice, mockNodeIds.workstation1);
export const mockAliceToWorkstationEdgeId = createGroupEdgeId(mockAliceToWorkstationGroupId);

export const mockParallelGraphData = (): GraphData => ({
    nodes: {
        [mockNodeIds.alice]: mockNode('ALICE@CORP.LOCAL', 'User', 'S-1-5-21-1000-1101'),
        [mockNodeIds.workstation1]: mockNode('WS01.CORP.LOCAL', 'Computer', 'S-1-5-21-1000-3101'),
    },
    edges: [
        mockEdge(11, mockNodeIds.alice, mockNodeIds.workstation1, 'AdminTo'),
        mockEdge(12, mockNodeIds.alice, mockNodeIds.workstation1, 'CanRDP'),
        mockEdge(13, mockNodeIds.alice, mockNodeIds.workstation1, 'HasSession'),
        mockEdge(14, mockNodeIds.workstation1, mockNodeIds.alice, 'HasSession'),
    ],
});

/** The view of `data` that Explore draws, with the given groups expanded and every other group collapsed. */
export const createMockView = (data: GraphData, expandedGroupIds: string[] = []): ExploreProjectedGraph =>
    project(
        planCollapse(graphDataToProjectionInput(data), [leafNodeRule, relationshipRule]),
        new Set(expandedGroupIds)
    );
