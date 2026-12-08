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
import { act, render } from 'src/test-utils';
import { GraphEvents } from './GraphEvents';

type EventHandlers = Record<string, (event: any) => void>;

const sigmaMock = vi.hoisted(() => ({
    graph: undefined as unknown,
    events: {} as Record<string, (event: any) => void>,
}));

vi.mock('@react-sigma/core', () => {
    const sigma = {
        getGraph: () => sigmaMock.graph,
        viewportToGraph: (event: { x: number; y: number }) => ({ x: event.x, y: event.y }),
        getCamera: () => ({ ratio: 1, animate: vi.fn() }),
        refresh: vi.fn(),
        scheduleRefresh: vi.fn(),
        getNodeDisplayData: vi.fn(),
    };
    const setSettings = vi.fn();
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
});
