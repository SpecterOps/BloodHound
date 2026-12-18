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
import { createRef } from 'react';
import { act, render } from 'src/test-utils';
import { GraphEvents } from './GraphEvents';

type EdgeLabelRenderer = (...args: any[]) => void;

type EventHandlers = Record<string, (event: any) => void>;

const sigmaMock = vi.hoisted(() => ({
    graph: undefined as unknown,
    events: {} as Record<string, (event: any) => void>,
    setSettings: undefined as unknown as ReturnType<typeof vi.fn>,
    camera: { ratio: 1, animate: vi.fn() },
    dimensions: { width: 1000, height: 800 },
}));

vi.mock('@react-sigma/core', () => {
    const sigma = {
        getGraph: () => sigmaMock.graph,
        viewportToGraph: (event: { x: number; y: number }) => ({ x: event.x, y: event.y }),
        getCamera: () => sigmaMock.camera,
        // Graph coordinates are viewport coordinates in these tests, on a 1000 x 800 viewport unless a test changes it.
        graphToViewport: (point: { x: number; y: number }) => point,
        viewportToFramedGraph: (point: { x: number; y: number }) => point,
        getDimensions: () => sigmaMock.dimensions,
        refresh: vi.fn(),
        scheduleRefresh: vi.fn(),
        getNodeDisplayData: vi.fn(),
    };
    const setSettings = vi.fn();
    sigmaMock.setSettings = setSettings;
    const registerEvents = (events: EventHandlers) => {
        sigmaMock.events = events;
    };
    return {
        useSigma: () => sigma,
        useSetSettings: () => setSettings,
        useRegisterEvents: () => registerEvents,
    };
});

vi.mock('src/ducks/graph/utils', async (importOriginal) => ({
    ...(await importOriginal<typeof import('src/ducks/graph/utils')>()),
    resetCamera: vi.fn(),
}));

const pointerEvent = { x: 0, y: 0, original: { button: 0 }, preventSigmaDefault: vi.fn() };

describe('GraphEvents', () => {
    it('does not throw when a double-click removes the node that the first click started dragging', () => {
        const graph = new Graph();
        graph.addNode('representative', { x: 0, y: 0 });
        graph.addNode('anchor', { x: 10, y: 0 });
        sigmaMock.graph = graph;

        let rerenderGraphEvents: (version: number) => void = () => {};
        const onDoubleClickNode = (nodeId: string) => {
            graph.dropNode(nodeId);
            rerenderGraphEvents(1);
        };
        const ui = (version: number) => (
            <GraphEvents highlightedItem={null} onDoubleClickNode={onDoubleClickNode} graphVersion={version} />
        );
        const { rerender } = render(ui(0));
        rerenderGraphEvents = (version) => rerender(ui(version));

        // The second mousedown of a double-click starts a drag, and mouseup only clears it after a timeout.
        act(() => sigmaMock.events.downNode({ node: 'representative', event: pointerEvent }));
        act(() => sigmaMock.events.mouseup({}));

        expect(() =>
            act(() => sigmaMock.events.doubleClickNode({ node: 'representative', event: pointerEvent }))
        ).not.toThrow();
        expect(() => act(() => sigmaMock.events.mousemovebody({ x: 5, y: 5, original: {} }))).not.toThrow();
    });

    it('keeps drawing relationship badges while a node is dragged', () => {
        const graph = new Graph();
        graph.addNode('a', { x: 0, y: 0 });
        graph.addNode('b', { x: 100, y: 0 });
        graph.addEdge('a', 'b', { labelStyle: 'badge' });
        sigmaMock.graph = graph;
        sigmaMock.setSettings.mockClear();
        const context = {} as CanvasRenderingContext2D;
        const source = { x: 0, y: 0, size: 10 };
        const target = { x: 100, y: 0, size: 10 };
        const settings = { edgeLabelSize: 12, labelFont: 'Figtree' } as never;
        const badgeEdge = {
            label: '3',
            type: 'arrow',
            labelStyle: 'badge',
            badgeBackground: '#000',
            badgeText: '#FFF',
        };

        render(<GraphEvents highlightedItem={null} />);
        act(() => sigmaMock.events.downNode({ node: 'a', event: pointerEvent }));

        const settingsCalls = sigmaMock.setSettings.mock.calls.map(([settings]) => settings);
        expect(settingsCalls.every((call) => call.renderEdgeLabels !== false)).toBe(true);

        const renderer: EdgeLabelRenderer = settingsCalls
            .filter((call) => call.edgeLabelRenderer)
            .at(-1).edgeLabelRenderer;
        const fillText = vi.fn();
        const recording = {
            ...context,
            save: vi.fn(),
            restore: vi.fn(),
            beginPath: vi.fn(),
            roundRect: vi.fn(),
            fill: vi.fn(),
            fillText,
            measureText: () => ({ width: 10 }),
        };

        renderer(recording, { label: 'AdminTo', type: 'arrow' }, source, target, settings);
        expect(fillText).not.toHaveBeenCalled();

        renderer(recording, badgeEdge, source, target, settings);
        expect(fillText).toHaveBeenCalledWith('3', 50, 0);
    });

    const lastRenderEdgeLabels = () =>
        sigmaMock.setSettings.mock.calls
            .map(([settings]) => settings)
            .filter((settings) => 'renderEdgeLabels' in settings)
            .at(-1)?.renderEdgeLabels;

    const graphWithEdge = (attributes: Record<string, unknown>) => {
        const graph = new Graph();
        graph.addNode('a', { x: 0, y: 0 });
        graph.addNode('b', { x: 100, y: 0 });
        graph.addEdge('a', 'b', attributes);
        sigmaMock.graph = graph;
        sigmaMock.setSettings.mockClear();
    };

    // Sigma lays out every edge label before the renderer can skip it, so it is turned off when nothing would draw.
    it.each([
        { name: 'shown labels', showEdgeLabels: true, attributes: {}, expected: true },
        { name: 'hidden labels and no badges', showEdgeLabels: false, attributes: {}, expected: false },
        {
            name: 'hidden labels and a badge',
            showEdgeLabels: false,
            attributes: { labelStyle: 'badge' },
            expected: true,
        },
    ])('renders edge labels only when something would draw: $name', ({ showEdgeLabels, attributes, expected }) => {
        graphWithEdge(attributes);

        render(<GraphEvents highlightedItem={null} showEdgeLabels={showEdgeLabels} />);

        expect(lastRenderEdgeLabels()).toBe(expected);
    });

    it('stops rendering edge labels while a node is dragged in a graph without badges', () => {
        graphWithEdge({});

        render(<GraphEvents highlightedItem={null} />);
        act(() => sigmaMock.events.downNode({ node: 'a', event: pointerEvent }));

        expect(lastRenderEdgeLabels()).toBe(false);
    });

    describe('fitToNodes', () => {
        const renderWithRef = (a = { x: 0, y: 0 }, b = { x: 200, y: 0 }) => {
            const graph = new Graph();
            graph.addNode('a', a);
            graph.addNode('b', b);
            sigmaMock.graph = graph;
            sigmaMock.camera.animate.mockClear();
            sigmaMock.dimensions = { width: 1000, height: 800 };
            const ref = createRef<{ fitToNodes: (ids: string[], options?: { unlessInView?: boolean }) => void }>();
            render(<GraphEvents ref={ref} highlightedItem={null} />);
            return ref;
        };

        it('frames the nodes, zooming in no more than 3x, with extra room below them for labels', () => {
            const ref = renderWithRef();

            act(() => ref.current?.fitToNodes(['a', 'b', 'missing']));

            // 1000px wide less 120px each side, over 200px of nodes, is 3.8x: capped at 3x. The centre moves down by
            // half the difference between the bottom (100px) and top (50px) padding, in graph units.
            expect(sigmaMock.camera.animate).toHaveBeenCalledWith(
                { x: 100, y: 25 / 3, ratio: 1 / 3 },
                { duration: 300 },
                expect.any(Function)
            );
        });

        // The frame is the 1000 x 800 viewport less the padding: 120px each side, 50px above and 100px below.
        it.each([
            ['keeps the camera with unlessInView', { x: 120, y: 50 }, { x: 880, y: 700 }, true, false],
            ['moves the camera with unlessInView', { x: 120, y: 50 }, { x: 880, y: 701 }, true, true],
            ['moves the camera without unlessInView', { x: 120, y: 50 }, { x: 880, y: 700 }, false, true],
        ])('%s when the nodes span from %o to %o', (_, a, b, unlessInView, moves) => {
            const ref = renderWithRef(a, b);

            act(() => ref.current?.fitToNodes(['a', 'b'], { unlessInView }));

            expect(sigmaMock.camera.animate).toHaveBeenCalledTimes(moves ? 1 : 0);
        });

        it('leaves the camera alone when none of the nodes is drawn', () => {
            const ref = renderWithRef();

            act(() => ref.current?.fitToNodes(['missing']));

            expect(sigmaMock.camera.animate).not.toHaveBeenCalled();
        });

        // No wider than the side padding (2 x 120px), or no taller than the top and bottom padding (50 + 100px).
        it.each([
            [240, 800],
            [200, 800],
            [1000, 150],
        ])('leaves the camera alone on a %i x %i canvas, too small to frame the nodes in', (width, height) => {
            const ref = renderWithRef();
            sigmaMock.dimensions = { width, height };

            act(() => ref.current?.fitToNodes(['a', 'b']));

            expect(sigmaMock.camera.animate).not.toHaveBeenCalled();
        });
    });
});
