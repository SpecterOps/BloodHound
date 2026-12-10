// Copyright 2025 Specter Ops, Inc.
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

import userEvent from '@testing-library/user-event';
import {
    createAuthStateWithPermissions,
    cypherTestResponse,
    mockGetConfigurationHandler,
    mockKindsHandler,
    mockSourceKindsHandler,
    singleNodeResponse,
} from 'bh-shared-ui/testing';
import { MultiDirectedGraph } from 'graphology';
import { GraphEdge } from 'js-client-library';
import { rest } from 'msw';
import { setupServer } from 'msw/node';
import type { ComponentProps } from 'react';
import type { SigmaStageEventPayload } from 'sigma/sigma';
import type { Coordinates } from 'sigma/types';
import { GraphEdgeEvents } from 'src/components/SigmaChart/GraphEdgeEvents';
import { fireEvent, render, screen, waitFor, within } from 'src/test-utils';
import GraphView from './GraphView';

const captureGraph = vi.hoisted(() => vi.fn());
const sigmaHarness = vi.hoisted(() => ({ enabled: false }));

vi.mock('bh-shared-ui', async (importOriginal) => ({
    ...(await importOriginal<typeof import('bh-shared-ui')>()),
    isWebGLEnabled: () => true,
}));

vi.mock('@react-sigma/core', async (importOriginal) => {
    const actual = await importOriginal<typeof import('@react-sigma/core')>();
    return { ...actual, useSigma: useSigmaStub, useRegisterEvents: () => registerSigmaEvents };
});

const mouseCanvas = document.createElement('canvas');
const edgeLabels = document.createElement('canvas');
type ChartProps = ComponentProps<typeof import('src/components/SigmaChart').default>;
let chartProps: Pick<ChartProps, 'graph' | 'showEdgeLabels'>;
const sigmaStub = {
    getCanvases: () => ({ mouse: mouseCanvas, edgeLabels }),
    getSettings: () => ({ renderEdgeLabels: chartProps.showEdgeLabels }),
    getGraph: () => chartProps.graph,
    getEdgeDisplayData: (id: string) => chartProps.graph?.getEdgeAttributes(id),
    getNodeDisplayData: (id: string) => ({ x: id === '1' ? 0 : 100, y: 0 }),
    framedGraphToViewport: (point: Coordinates) => point,
    scaleSize: (size: number) => size,
    scheduleRefresh: () => {},
};

function useSigmaStub() {
    return sigmaStub;
}

function registerSigmaEvents(handlers: { rightClickStage: (payload: SigmaStageEventPayload) => void }) {
    // Emulate Sigma forwarding a click that hit no node to its stage listener.
    mouseCanvas.oncontextmenu = (original) => {
        const preventSigmaDefault = vi.fn();
        handlers.rightClickStage({
            preventSigmaDefault,
            event: {
                x: original.clientX,
                y: original.clientY,
                original,
                preventSigmaDefault,
                sigmaDefaultPrevented: false,
            },
        });
    };
}

// Mock sigma here to avoid rendering conflicts in jsdom
vi.mock('src/components/SigmaChart', async () => {
    const { forwardRef, useImperativeHandle } = await import('react');

    return {
        default: forwardRef<unknown, ChartProps>((props, ref) => {
            captureGraph(props.graph);
            chartProps = props;
            useImperativeHandle(ref, () => ({
                runStandardLayout: vi.fn(),
                runSequentialLayout: vi.fn(),
                resetCamera: vi.fn(),
                zoomTo: vi.fn(),
            }));

            return (
                <div data-testid='sigma-container-wrapper'>
                    {sigmaHarness.enabled && <GraphEdgeEvents onRightClickEdge={props.onRightClickEdge} />}
                </div>
            );
        }),
    };
});

const baseGlobalView = {
    notifications: [],
    darkMode: false,
    autoRunQueries: true,
    exploreLayout: undefined,
    isExploreTableSelected: false,
    isExploreLayoutSelected: false,
    selectedExploreTableColumns: undefined,
    pinnedExploreTableColumns: undefined,
    timeoutSetting: false,
};

const searchedNode = {
    label: 'Searched Node',
    kind: 'User',
    kinds: ['User'],
    objectId: 'testing-node-123',
    isTierZero: false,
    isOwnedObject: false,
    lastSeen: '',
};
const graphSearchResponse = {
    data: { data: { nodes: { '42': searchedNode }, edges: [] } },
};

const buildGraphShapedCypherResponse = () => {
    const edges: Array<GraphEdge> = [
        {
            id: 1,
            source: '108',
            target: '108',
            label: 'some label',
            kind: 'some kind',
            lastSeen: 'some lastSeen',
            impactPercent: 10,
            exploreGraphId: 'some exploreGraphId',
            data: {},
        },
    ];
    return {
        ...cypherTestResponse,
        data: {
            ...cypherTestResponse.data,
            edges,
        },
    };
};

const server = setupServer(
    rest.get('/api/v2/extensions-edges', (_req, res, ctx) => res(ctx.json({ data: [] }))),
    rest.post('/api/v2/graphs/cypher', (req, res, ctx) => {
        return res(ctx.json(cypherTestResponse));
    }),
    rest.get('/api/v2/features', (req, res, ctx) => {
        return res(ctx.json({ data: [] }));
    }),
    rest.get('/api/v2/self', (req, res, ctx) => {
        return res(ctx.json({ data: createAuthStateWithPermissions([]).user }));
    }),
    rest.get(`/api/v2/custom-nodes`, async (_req, res, ctx) => {
        return res(ctx.json({ data: [] }));
    }),
    rest.get('/api/v2/asset-group-tags', async (_, res, ctx) => {
        return res(ctx.json({ data: { tags: [] } }));
    }),
    rest.get('/api/v2/file-upload/accepted-types', async (_, res, ctx) => {
        return res(ctx.json({ data: [] }));
    }),
    rest.get('/api/v2/saved-queries', async (_, res, ctx) => {
        return res(ctx.json({ queries: [] }));
    }),
    rest.get('/api/v2/graph-search', (_req, res, ctx) => {
        return res(ctx.json(graphSearchResponse));
    }),
    mockKindsHandler(),
    mockGetConfigurationHandler(),
    mockSourceKindsHandler(),
    rest.get(`/api/v2/roles`, (req, res, ctx) => {
        return res(
            ctx.json({
                data: {
                    roles: [],
                },
            })
        );
    }),
    rest.get('/api/v2/search', (_req, res, ctx) => {
        return res(ctx.json({ data: [] }));
    }),
    rest.get('/api/v2/graphs/shortest-path', (_req, res, ctx) => {
        return res(ctx.json({ data: { nodes: {}, edges: [] } }));
    }),
    rest.get('/api/v2/users/:id', (_req, res, ctx) => {
        return res(
            ctx.json({
                data: {
                    data: {
                        kinds: ['Base', 'User'],
                        props: {
                            objectid: searchedNode.objectId,
                            name: searchedNode.label,
                        },
                    },
                },
            })
        );
    }),
    rest.get('/api/v2/users/:id/:relationship', (_req, res, ctx) => {
        return res(
            ctx.json({
                count: 0,
                skip: 0,
                limit: 128,
                data: [],
            })
        );
    }),
    rest.get('/api/v2/nodes/:id', (_req, res, ctx) => {
        return res(
            ctx.json({
                data: {
                    node_id: 42,
                    kinds: [{ node_kind_id: 1, name: searchedNode.kind }],
                    properties: {
                        objectid: searchedNode.objectId,
                        name: searchedNode.label,
                        lastSeen: searchedNode.lastSeen,
                    },
                },
            })
        );
    })
);

beforeAll(() => server.listen());
afterEach(() => {
    server.resetHandlers();
    sigmaHarness.enabled = false;
    mouseCanvas.oncontextmenu = null;
});
afterAll(() => server.close());

describe('GraphView', () => {
    it('filters a relationship from the default pathfinding search by right-clicking its body with labels hidden', async () => {
        sigmaHarness.enabled = true;
        const requestedFilters = vi.fn();
        server.use(
            rest.get('/api/v2/graphs/shortest-path', (req, res, ctx) => {
                const filter = req.url.searchParams.get('relationship_kinds');
                requestedFilters(filter);
                return res(
                    ctx.json({
                        data: {
                            nodes: { '1': searchedNode, '2': { ...searchedNode, objectId: 'other-node' } },
                            edges: filter
                                ? []
                                : [{ id: 1, source: '1', target: '2', kind: 'MemberOf', label: 'MemberOf' }],
                        },
                    })
                );
            }),
            rest.get('/api/v2/relationships/1', (_req, res, ctx) =>
                res(ctx.json({ data: { relationship_id: 1, kind: { name: 'MemberOf' }, properties: {} } }))
            )
        );

        const { container } = render(<GraphView />, {
            route: '/graphview?searchType=pathfinding&primarySearch=start&secondarySearch=end',
        });
        await waitFor(() => expect(chartProps.graph?.hasEdge('rel_1')).toBe(true));

        const user = userEvent.setup();
        await user.click(screen.getByRole('button', { name: 'Hide Labels' }));
        await user.click(screen.getByRole('menuitem', { name: 'Hide Edge Labels Toggle' }));
        expect(chartProps.showEdgeLabels).toBe(false);

        fireEvent.contextMenu(container.querySelector('#edge-events')!, { clientX: 50, clientY: 0, button: 2 });
        await waitFor(() => expect(new URLSearchParams(window.location.search).get('selectedItem')).toBe('rel_1'));
        await user.click(await screen.findByRole('menuitem', { name: 'Filter out MemberOf edges' }));

        await waitFor(() => expect(requestedFilters).toHaveBeenLastCalledWith('nin:MemberOf'));
        // The filtered edge is gone from the graph, so it must not stay selected.
        expect(new URLSearchParams(window.location.search).has('selectedItem')).toBe(false);
    });

    it('applies traversability when metadata arrives without replacing the graph', async () => {
        let releaseMetadata!: () => void;
        const metadataReady = new Promise<void>((resolve) => {
            releaseMetadata = resolve;
        });
        const edges = ['AdminTo', 'Enroll', 'CustomAttack', 'Unknown'].map((kind, index) => ({
            id: index + 1,
            source: '1',
            target: kind === 'CustomAttack' ? '1' : '2',
            label: kind,
            kind,
            lastSeen: '',
        }));
        server.use(
            rest.get('/api/v2/features', (_req, res, ctx) =>
                res(
                    ctx.json({
                        data: [
                            { key: 'opengraph_extension_management', enabled: true },
                            { key: 'tier_management_engine', enabled: false },
                        ],
                    })
                )
            ),
            rest.post('/api/v2/graphs/cypher', (_req, res, ctx) =>
                res(
                    ctx.json({
                        data: { nodes: { '1': searchedNode, '2': { ...searchedNode, objectId: 'other-node' } }, edges },
                    })
                )
            ),
            rest.get('/api/v2/extensions-edges', async (_req, res, ctx) => {
                await metadataReady;
                return res(
                    ctx.json({
                        data: [
                            { name: 'AdminTo', is_traversable: true },
                            { name: 'Enroll', is_traversable: false },
                            { name: 'CustomAttack', is_traversable: true },
                        ],
                    })
                );
            })
        );
        render(<GraphView />, { route: '/explore?searchType=cypher&cypherSearch=encodedquery' });
        await waitFor(() => expect(captureGraph.mock.lastCall?.[0]?.size).toBe(4));
        const graph = captureGraph.mock.lastCall?.[0] as MultiDirectedGraph;
        // Dashed styles are set when the graph is built; custom kinds are unknown until metadata arrives.
        expect(graph.getEdgeAttribute('rel_1', 'dashed')).toBe(false);
        expect(graph.getEdgeAttribute('rel_2', 'dashed')).toBe(true);
        expect(graph.getEdgeAttribute('rel_3', 'dashed')).toBe(true);
        expect(graph.getEdgeAttribute('rel_4', 'dashed')).toBe(true);
        releaseMetadata();
        await waitFor(() => expect(graph.getEdgeAttribute('rel_3', 'dashed')).toBe(false));
        expect(graph.getEdgeAttribute('rel_1', 'dashed')).toBe(false);
        expect(graph.getEdgeAttribute('rel_2', 'dashed')).toBe(true);
        expect(graph.getEdgeAttribute('rel_4', 'dashed')).toBe(true);
        expect(captureGraph.mock.lastCall?.[0]).toBe(graph);
    });
    it('renders a hidden h1 with the text Explore for screen readers', async () => {
        render(<GraphView />, { route: `/explore?searchType=cypher&cypherSearch=encodedquery` });
        const hiddenHeading = screen.getByRole('heading', { level: 1, name: /explore/i });
        expect(hiddenHeading).toBeInTheDocument();
        expect(hiddenHeading).toHaveClass('sr-only');
    });
    it('renders a graph view', () => {
        render(<GraphView />, { route: `/explore?searchType=cypher&cypherSearch=encodedquery` });
        const container = screen.getByTestId('explore');
        expect(container).toBeInTheDocument();
    });

    it('displays an error message', async () => {
        server.use(
            rest.post('/api/v2/graphs/cypher', (req, res, ctx) => {
                return res(ctx.status(500));
            })
        );
        console.error = vi.fn();
        render(<GraphView />);
        const errorAlert = await waitFor(() =>
            screen.findByText('An unexpected error has occurred. Please refresh the page and try again.')
        );

        expect(errorAlert).toBeInTheDocument();
    });

    it('a cypher search 404 does not render the GraphViewErrorAlert', async () => {
        server.use(
            rest.post('/api/v2/graphs/cypher', async (req, res, ctx) => {
                const body = await req.json();

                if (body.query.includes('MigrationData')) return res(ctx.json({ data: { nodes: { 1: {} } } }));

                return res(ctx.status(404));
            })
        );

        console.error = vi.fn();
        render(<GraphView />, {
            route: '/explore?exploreSearchTab=cypher&cypherSearch=TUFUQ0gobikgd2hlcmUgbi5uYW1lID0gJ2Fyb29vb28nIHJldHVybiBu&searchType=cypher',
        });

        const throwErrorExpectation = async () => {
            await waitFor(
                async () =>
                    await screen.findByText('An unexpected error has occurred. Please refresh the page and try again.'),
                { timeout: 1000 }
            );
        };

        await expect(throwErrorExpectation).rejects.toThrowError();

        expect(
            screen.queryByText('An unexpected error has occurred. Please refresh the page and try again.')
        ).not.toBeInTheDocument();
    });

    it('renders a table if the query has NO node edges', async () => {
        render(<GraphView />, { route: `/explore?searchType=cypher&cypherSearch=encodedquery` });

        const table = await screen.findByRole('table');

        expect(table).toBeInTheDocument();

        const rows = await screen.findAllByRole('row');

        const expectedNumberOfRows = Object.keys(cypherTestResponse.data.nodes).length + 1; // plus one for the header row
        expect(rows.length).toBe(expectedNumberOfRows);
    });

    it('renders a graph if the query has any node edges', async () => {
        const tempEdges: Array<GraphEdge> = [];
        const clonedCypherResponse = {
            ...cypherTestResponse,
            data: {
                ...cypherTestResponse.data,
                edges: tempEdges,
            },
        };

        clonedCypherResponse.data.edges.push({
            id: 1,
            source: '108',
            target: '108',
            label: 'some label',
            kind: 'kind',
            lastSeen: 'some lastSeen',
            impactPercent: 10,
            exploreGraphId: '108_kind_108',
            data: {},
        });

        server.use(
            rest.post('/api/v2/graphs/cypher', (req, res, ctx) => {
                return res(ctx.json(clonedCypherResponse));
            })
        );

        render(<GraphView />, { route: `/explore?searchType=cypher&cypherSearch=encodedquery` });

        const sigma = await screen.findByTestId('sigma-container-wrapper');
        const table = screen.queryByRole('table');

        expect(sigma).toBeInTheDocument();
        expect(table).not.toBeInTheDocument();
    });

    const autoSelectRoute = `/explore?searchType=node&primarySearch=${searchedNode.objectId}`;

    it('auto-selects when a search result has a matching objectId', async () => {
        render(<GraphView />, { route: autoSelectRoute });

        await waitFor(() => expect(window.location.search).toContain('selectedItem=42'));
    });

    it('opens the entity information panel for the auto-selected node', async () => {
        server.use(
            rest.post('/api/v2/graphs/cypher', (_req, res, ctx) =>
                res(
                    ctx.json({
                        data: {
                            nodes: { '42': searchedNode },
                            edges: [],
                        },
                    })
                )
            )
        );

        render(<GraphView />, { route: autoSelectRoute });

        await waitFor(() => expect(window.location.search).toContain('selectedItem=42'));

        const panel = await screen.findByTestId('explore_entity-information-panel');
        expect(within(panel).getByText('Searched Node')).toBeInTheDocument();
    });

    it('clears selected item when pathfinding search returns results', async () => {
        server.use(
            rest.post('/api/v2/graphs/cypher', (_req, res, ctx) =>
                res(
                    ctx.json({
                        data: {
                            nodes: { '42': searchedNode },
                            edges: [],
                        },
                    })
                )
            )
        );

        const pathfindingRoute = `/explore?searchType=pathfinding&primarySearch=${searchedNode.objectId}&secondarySearch=some-destination`;

        render(<GraphView />, { route: pathfindingRoute });

        await waitFor(() => expect(window.location.search).not.toContain('selectedItem='));
    });

    it('renders correct search elements after keypresses', async () => {
        render(<GraphView />, { route: `/explore` });
        const user = userEvent.setup();

        await user.keyboard('{Alt>}[Tab]{/Alt}');
        await user.keyboard('{Alt>}c{/Alt}');

        const cypherSearchEl = screen.queryByTestId('cypher-search-section');
        const searchNodesEl = screen.queryByPlaceholderText('Search Nodes');
        const pathfindingEl = screen.queryByTestId('pathfinding-search');

        expect(cypherSearchEl).toBeInTheDocument();
        expect(searchNodesEl).not.toBeInTheDocument();
        expect(pathfindingEl).not.toBeInTheDocument();

        await user.keyboard('{Alt>}[Tab]{/Alt}');
        await user.keyboard('{Alt>}p{/Alt}');

        const pathfindingElAfter = screen.queryByTestId('pathfinding-search');

        expect(cypherSearchEl).not.toBeInTheDocument();
        expect(pathfindingElAfter).toBeInTheDocument();

        await user.keyboard('{Alt>}{Shift>}[Tab]{/Shift}{/Alt}');
        await user.keyboard('{Alt>}[Slash]{/Alt}');

        expect(cypherSearchEl).not.toBeInTheDocument();
        expect(pathfindingElAfter).not.toBeInTheDocument();
        const searchNodesElAfter = screen.queryByPlaceholderText('Search Nodes');

        expect(searchNodesElAfter).toBeInTheDocument();
    });

    describe('Layout selection and de-selection', () => {
        const cypherRoute = '/explore?searchType=cypher&cypherSearch=encodedquery';

        it('does not auto-display the table for a node-only cypher response when the user has already selected a graph layout', async () => {
            render(<GraphView />, {
                route: cypherRoute,
                initialState: {
                    global: {
                        view: {
                            ...baseGlobalView,
                            exploreLayout: 'standard',
                            isExploreLayoutSelected: true,
                        },
                    },
                },
            });

            expect(await screen.findByTestId('sigma-container-wrapper')).toBeInTheDocument();
            expect(screen.queryByRole('table')).not.toBeInTheDocument();
        });

        it('does not auto display the table for single node responses with no edges', async () => {
            server.use(
                rest.post('/api/v2/graphs/cypher', (req, res, ctx) => {
                    return res(ctx.json(singleNodeResponse));
                })
            );
            render(<GraphView />, {
                initialState: {
                    global: {
                        view: {
                            ...baseGlobalView,
                            exploreLayout: 'table',
                            isExploreLayoutSelected: true,
                        },
                    },
                },
            });

            expect(screen.queryByRole('table')).not.toBeInTheDocument();
        });

        it('reflects the persisted selected layout in the controls menu', async () => {
            render(<GraphView />, {
                route: cypherRoute,
                initialState: {
                    global: {
                        view: {
                            ...baseGlobalView,
                            exploreLayout: 'standard',
                            isExploreLayoutSelected: true,
                        },
                    },
                },
            });

            const user = userEvent.setup();
            const layoutMenu = await screen.findByRole('button', { name: 'Layout' });
            await user.click(layoutMenu);

            const standardOption = await screen.findByTestId('explore_graph-controls_standard-buttonLabel');
            expect(standardOption).toHaveClass('!bg-primary');

            const sequentialOption = await screen.findByTestId('explore_graph-controls_sequential-buttonLabel');
            expect(sequentialOption).not.toHaveClass('!bg-primary');

            const tableOption = await screen.findByTestId('explore_graph-controls_table-buttonLabel');
            expect(tableOption).not.toHaveClass('!bg-primary');
        });

        it('reverts to the default unselected state when the user de-selects the currently selected graph layout', async () => {
            render(<GraphView />, {
                route: cypherRoute,
                initialState: {
                    global: {
                        view: {
                            ...baseGlobalView,
                            exploreLayout: 'standard',
                            isExploreLayoutSelected: true,
                        },
                    },
                },
            });

            const user = userEvent.setup();
            const layoutMenu = await screen.findByRole('button', { name: 'Layout' });
            await user.click(layoutMenu);

            const standardOption = await screen.findByTestId('explore_graph-controls_standard-buttonLabel');
            await user.click(standardOption);

            await user.click(layoutMenu);

            const standardOptionAfter = await screen.findByTestId('explore_graph-controls_standard-buttonLabel');
            expect(standardOptionAfter).not.toHaveClass('!bg-primary');

            const sequentialOptionAfter = await screen.findByTestId('explore_graph-controls_sequential-buttonLabel');
            expect(sequentialOptionAfter).not.toHaveClass('!bg-primary');

            const tableOptionAfter = await screen.findByTestId('explore_graph-controls_table-buttonLabel');
            expect(tableOptionAfter).not.toHaveClass('!bg-primary');
        });

        it('reverts to the default graph view when the user de-selects the currently selected table layout', async () => {
            // Use a graph-shaped response so the default view after de-selection is the graph, not the table.
            server.use(
                rest.post('/api/v2/graphs/cypher', (req, res, ctx) => {
                    return res(ctx.json(buildGraphShapedCypherResponse()));
                })
            );

            render(<GraphView />, {
                route: cypherRoute,
                initialState: {
                    global: {
                        view: {
                            ...baseGlobalView,
                            isExploreTableSelected: true,
                            isExploreLayoutSelected: true,
                        },
                    },
                },
            });

            expect(await screen.findByRole('table')).toBeInTheDocument();

            const user = userEvent.setup();
            const layoutMenu = screen.getByRole('button', { name: 'Layout' });
            await user.click(layoutMenu);

            const tableOption = await screen.findByTestId('explore_graph-controls_table-buttonLabel');
            await user.click(tableOption);

            await waitFor(() => {
                expect(screen.queryByRole('table')).not.toBeInTheDocument();
            });
        });
    });
});
