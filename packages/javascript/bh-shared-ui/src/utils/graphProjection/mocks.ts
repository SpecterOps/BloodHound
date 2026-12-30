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

import { createLeafGroupId, createRelationshipGroupId } from './ids';
import { ProjectionEdge, ProjectionInput, ProjectionNode } from './types';

/**
 * For use in test files of the graph projection: builders for projection input. Test items stand in for an app's own
 * objects as `{ raw: id }`, so a test can check that the projection hands back the very objects it was given.
 */
export type TestItem = { raw: string };

export const testNode = (
    id: string,
    kind: string,
    overrides: Partial<ProjectionNode<TestItem>> = {}
): ProjectionNode<TestItem> => ({
    id,
    kind,
    kinds: ['Base', kind],
    label: `${id.toUpperCase()}@CORP`,
    objectId: `OID-${id}`,
    isTierZero: false,
    isOwnedObject: false,
    item: { raw: id },
    ...overrides,
});

export const testEdge = (id: string, source: string, target: string, kind: string): ProjectionEdge<TestItem> => ({
    id,
    source,
    target,
    kind,
    label: kind,
    item: { raw: id },
});

export const testInput = (
    nodes: ProjectionNode<TestItem>[],
    edges: ProjectionEdge<TestItem>[]
): ProjectionInput<TestItem, TestItem> => ({
    nodes: Object.fromEntries(nodes.map((node) => [node.id, node])),
    edges: Object.fromEntries(edges.map((edge) => [edge.id, edge])),
});

/** u1, u2, u3 (User) -MemberOf-> g (Group) */
export const memberOfInput = (): ProjectionInput<TestItem, TestItem> =>
    testInput(
        [testNode('u1', 'User'), testNode('u2', 'User'), testNode('u3', 'User'), testNode('g', 'Group')],
        [
            testEdge('e1', 'u1', 'g', 'MemberOf'),
            testEdge('e2', 'u2', 'g', 'MemberOf'),
            testEdge('e3', 'u3', 'g', 'MemberOf'),
        ]
    );

export const MEMBER_OF_GROUP_ID = createLeafGroupId({
    anchorId: 'g',
    direction: 'out',
    edgeKind: 'MemberOf',
    nodeKind: 'User',
});

/**
 * a (User) has three relationships to b and one back; one to c; and two self-loops. Only a -> b is grouped: b -> a
 * and a -> c have one edge each, and self-loops are never grouped.
 */
export const parallelEdgesInput = (): ProjectionInput<TestItem, TestItem> =>
    testInput(
        [testNode('a', 'User'), testNode('b', 'Computer'), testNode('c', 'Computer')],
        [
            testEdge('ab1', 'a', 'b', 'AdminTo'),
            testEdge('ab2', 'a', 'b', 'CanRDP'),
            testEdge('ab3', 'a', 'b', 'HasSession'),
            testEdge('ba1', 'b', 'a', 'HasSession'),
            testEdge('ac1', 'a', 'c', 'AdminTo'),
            testEdge('aa1', 'a', 'a', 'Owns'),
            testEdge('aa2', 'a', 'a', 'GenericAll'),
        ]
    );

export const AB_GROUP_ID = createRelationshipGroupId('a', 'b');
