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
import { buildTestGraph } from 'src/mocks/factories/exploreGraphHighlighting';
import { createEdgeClickClassifier, getFullPathHighlightedEntities, getIsHighlightedItemInGraph } from './utils';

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

describe('createEdgeClickClassifier', () => {
    it('reports a second click on the same edge within the timeout as a double-click', () => {
        const { classify } = createEdgeClickClassifier(300);

        expect(classify('edge-a', 1000)).toBe('click');
        expect(classify('edge-a', 1299)).toBe('doubleClick');
    });

    it('reports clicks further apart than the timeout as clicks', () => {
        const { classify } = createEdgeClickClassifier(300);

        expect(classify('edge-a', 1000)).toBe('click');
        expect(classify('edge-a', 1300)).toBe('click');
    });

    it('reports quick clicks on different edges as clicks', () => {
        const { classify } = createEdgeClickClassifier(300);

        expect(classify('edge-a', 1000)).toBe('click');
        expect(classify('edge-b', 1100)).toBe('click');
    });

    it('starts over after a double-click', () => {
        const { classify } = createEdgeClickClassifier(300);

        classify('edge-a', 1000);
        classify('edge-a', 1100);

        expect(classify('edge-a', 1200)).toBe('click');
    });

    it('starts over after a click that hits no edge label', () => {
        const { classify, reset } = createEdgeClickClassifier(300);

        classify('edge-a', 1000);
        reset();

        expect(classify('edge-a', 1100)).toBe('click');
    });
});
