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

import { MultiDirectedGraph } from 'graphology';
import type { Coordinates } from 'sigma/types';
import { buildTestGraph } from 'src/mocks/factories/exploreGraphHighlighting';
import { findEdgeAtPosition, getFullPathHighlightedEntities, getIsHighlightedItemInGraph } from './utils';

const createEntityArray = (entityList: Set<string>) => [...entityList];

const testPathNodes = ['203', '1434', '104'];

const testPathEdges = ['1434_Enroll_203', '104_MemberOf_1434'];

const testSelectedNode = '203';

const testSelectedEdge = '1434_Enroll_203';

const testNodesWhenEdgeSelected = ['1434', '203'];

describe('SigmaChart Utils', () => {
    let graph: MultiDirectedGraph;

    beforeEach(() => {
        graph = buildTestGraph();
    });

    it('picks curved edges and self-loops at their rendered positions', () => {
        const graph = new MultiDirectedGraph();
        graph.addNode('left', { x: 0, y: 0 });
        graph.addNode('right', { x: 100, y: 0 });
        graph.addEdgeWithKey('curve', 'left', 'right', { kind: 'MemberOf' });
        graph.addEdgeWithKey('loop', 'left', 'left', { kind: 'AdminTo', groupPosition: 0 });

        const display = { label: null, size: 4, color: '', hidden: false, forceLabel: false, zIndex: 0 };
        const edgeDisplay = {
            curve: { ...display, type: 'curved', controlInViewport: { x: 50, y: 60 } },
            loop: { ...display, type: 'self', framedGraphNodeRadius: 20 },
        };
        const sigma = {
            getGraph: () => graph,
            getNodeDisplayData: (id: unknown) => ({
                ...display,
                x: graph.getNodeAttribute(String(id), 'x'),
                y: 0,
                type: 'circle',
                highlighted: false,
            }),
            getEdgeDisplayData: (id: unknown) => edgeDisplay[id as keyof typeof edgeDisplay],
            framedGraphToViewport: (point: Coordinates) => ({ x: point.x, y: -point.y }),
            scaleSize: (size: number) => size,
        };

        expect(findEdgeAtPosition(sigma, { x: 50, y: 30 })?.id).toBe('curve');
        expect(findEdgeAtPosition(sigma, { x: -22.5, y: -22.5 })?.id).toBe('loop');
        expect(findEdgeAtPosition(sigma, { x: 50, y: 0 })).toBeUndefined();
    });

    describe('getIsHighlightedItemInGraph', () => {
        it('returns true when the highlighted item is a node in the graph', () => {
            expect(getIsHighlightedItemInGraph(graph, testSelectedNode)).toBe(true);
        });

        it('returns true when the highlighted item is an edge in the graph', () => {
            expect(getIsHighlightedItemInGraph(graph, testSelectedEdge)).toBe(true);
        });

        it('returns undefined when highlightedItem is null', () => {
            expect(getIsHighlightedItemInGraph(graph, null)).toBeUndefined();
        });

        it('returns false when the highlighted item is not in the graph', () => {
            expect(getIsHighlightedItemInGraph(graph, 'node-unknown')).toBe(false);
        });
    });

    describe('getFullPathHighlightedEntities', () => {
        describe('when a node is selected', () => {
            it('returns the full inbound and outbound path when selecting a middle node', () => {
                const { highlightedNodeIds, highlightedEdgeIds } = getFullPathHighlightedEntities(
                    graph,
                    testSelectedNode
                );

                const nodeIds = createEntityArray(highlightedNodeIds);
                const edgeIds = createEntityArray(highlightedEdgeIds);

                expect(nodeIds).toEqual(expect.arrayContaining(testPathNodes));
                expect(nodeIds).toHaveLength(testPathNodes.length);
                expect(edgeIds).toEqual(expect.arrayContaining(testPathEdges));
                expect(edgeIds).toHaveLength(testPathEdges.length);
            });
        });

        describe('when an edge is selected', () => {
            it('returns the edge and both of its endpoint nodes', () => {
                const { highlightedNodeIds, highlightedEdgeIds } = getFullPathHighlightedEntities(
                    graph,
                    testSelectedEdge
                );

                const nodeIds = createEntityArray(highlightedNodeIds);
                const edgeIds = createEntityArray(highlightedEdgeIds);

                expect(nodeIds).toEqual(expect.arrayContaining(testNodesWhenEdgeSelected));
                expect(nodeIds).toHaveLength(2);
                expect(edgeIds).toEqual([testSelectedEdge]);
                expect(edgeIds).toHaveLength(1);
            });
        });

        it('returns empty sets when highlightedItem is null', () => {
            const { highlightedNodeIds, highlightedEdgeIds } = getFullPathHighlightedEntities(graph, null);

            expect(highlightedNodeIds.size).toBe(0);
            expect(highlightedEdgeIds.size).toBe(0);
        });
    });
});
