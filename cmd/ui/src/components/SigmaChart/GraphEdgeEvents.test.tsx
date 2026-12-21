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
import Graph from 'graphology';
import { fireEvent, render } from 'src/test-utils';
import { GraphEdgeEvents } from './GraphEdgeEvents';

const sigmaMock = vi.hoisted(() => ({
    graph: undefined as unknown,
    nodes: {} as Record<string, { x: number; y: number; size: number }>,
    canvasTop: 0,
}));

vi.mock('@react-sigma/core', () => {
    // Text is ten pixels wide per character, measured in whatever font is set.
    const context = {
        font: '',
        saved: [] as string[],
        save() {
            this.saved.push(this.font);
        },
        restore() {
            this.font = this.saved.pop() ?? '';
        },
        measureText: (text: string) => ({ width: text.length * 10 }),
    };
    const edgeLabels = {
        getContext: () => context,
        getBoundingClientRect: () => ({ x: 0, y: sigmaMock.canvasTop, left: 0, top: sigmaMock.canvasTop }),
    };
    const mouse = { style: { width: '1000px', height: '800px' }, dispatchEvent: vi.fn() };
    // Graph coordinates are viewport coordinates in these tests, at camera ratio 1.
    const sigma = {
        getCanvases: () => ({ mouse, edgeLabels }),
        getCamera: () => ({ getState: () => ({ ratio: 1 }) }),
        getSettings: () => ({ edgeLabelSize: 12, labelFont: 'Figtree' }),
        getGraph: () => sigmaMock.graph,
        getNodeDisplayData: (nodeId: string) => sigmaMock.nodes[nodeId],
        framedGraphToViewport: (point: { x: number; y: number }) => point,
        scheduleRefresh: vi.fn(),
        getMouseCaptor: () => ({}),
    };
    return { useSigma: () => sigma };
});

const BADGE_EDGE_ID = 'collapsed:rel:a:b|edge';
const LABEL_EDGE_ID = 'rel_1';

/**
 * A badge at (100, 100), on the edge from a to b, crossed by the edge from c to d, whose "AdminTo" label box spans
 * x 60-140 and y 90-107 around the same point. The crossing edge is first in the graph.
 */
const crossingGraph = () => {
    sigmaMock.nodes = {
        a: { x: 0, y: 100, size: 10 },
        b: { x: 200, y: 100, size: 10 },
        c: { x: 100, y: 0, size: 10 },
        d: { x: 100, y: 200, size: 10 },
    };
    const graph = new Graph({ multi: true });
    for (const nodeId of Object.keys(sigmaMock.nodes)) graph.addNode(nodeId);
    graph.addEdgeWithKey(LABEL_EDGE_ID, 'c', 'd', {
        type: 'arrow',
        size: 4,
        label: 'AdminTo',
        exploreGraphId: 'c_AdminTo_d',
    });
    graph.addEdgeWithKey(BADGE_EDGE_ID, 'a', 'b', {
        type: 'arrow',
        size: 4,
        label: '3',
        labelStyle: 'badge',
        exploreGraphId: 'a_Relationships_b',
    });
    sigmaMock.graph = graph;
};

const renderEdgeEvents = () => {
    const onClickEdge = vi.fn();
    const { container } = render(<GraphEdgeEvents onClickEdge={onClickEdge} />);
    const canvas = container.querySelector('#edge-events') as HTMLCanvasElement;
    return { canvas, onClickEdge };
};

describe('GraphEdgeEvents', () => {
    beforeEach(() => {
        sigmaMock.canvasTop = 0;
        crossingGraph();
    });

    // A label box is hit-tested whether or not labels are shown, so a badge must win where they overlap.
    it("gives a click on a badge to the badge, even inside another edge's label box", () => {
        const { canvas, onClickEdge } = renderEdgeEvents();

        fireEvent.click(canvas, { clientX: 100, clientY: 100 });

        expect(onClickEdge).toHaveBeenCalledTimes(1);
        expect(onClickEdge).toHaveBeenCalledWith(BADGE_EDGE_ID);
    });

    it("gives a click inside a label box but outside the badge to the label's edge", () => {
        const { canvas, onClickEdge } = renderEdgeEvents();

        fireEvent.click(canvas, { clientX: 130, clientY: 100 });

        expect(onClickEdge).toHaveBeenCalledWith(LABEL_EDGE_ID);
    });

    it('hit-tests in canvas coordinates when the canvas starts below the top of the page', () => {
        sigmaMock.canvasTop = 40;
        const { canvas, onClickEdge } = renderEdgeEvents();

        fireEvent.click(canvas, { clientX: 100, clientY: 140 });

        expect(onClickEdge).toHaveBeenCalledWith(BADGE_EDGE_ID);
    });
});
