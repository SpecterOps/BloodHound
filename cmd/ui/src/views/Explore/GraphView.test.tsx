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
import { createGroupEdgeId, createRelationshipGroupId } from 'bh-shared-ui';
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
import { QueryClient } from 'react-query';
import { SIGMA_DOUBLE_CLICK_TIMEOUT_MS } from 'src/components/SigmaChart/utils';
import { act, render, screen, waitFor, within } from 'src/test-utils';
import GraphView from './GraphView';

const captureGraph = vi.hoisted(() => vi.fn());
const captureSigmaProps = vi.hoisted(() => vi.fn());
const zoomToSpy = vi.hoisted(() => vi.fn());
const resetCameraSpy = vi.hoisted(() => vi.fn());
const fitToNodesSpy = vi.hoisted(() => vi.fn());

// Mock sigma here to avoid rendering conflicts in jsdom
vi.mock('src/components/SigmaChart', async () => {
    const { forwardRef, useImperativeHandle } = await import('react');

    return {
        default: forwardRef<unknown, { graph?: MultiDirectedGraph }>((props, ref) => {
            captureGraph(props.graph);
            captureSigmaProps(props);
            useImperativeHandle(ref, () => ({
                runStandardLayout: vi.fn(),
                runSequentialLayout: vi.fn(),
                resetCamera: resetCameraSpy,
                zoomTo: zoomToSpy,
                fitToNodes: fitToNodesSpy,
            }));

            return <div data-testid='sigma-container-wrapper' />;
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
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('GraphView', () => {
    it('applies traversability when metadata arrives without replacing the graph', async () => {
        let releaseMetadata!: () => void;
        const metadataReady = new Promise<void>((resolve) => {
            releaseMetadata = resolve;
        });
        // Each kind on its own pair, plus Enroll and CustomAttack from 3 to 2, which collapse into one aggregate.
        const edgeEnds: [string, string, string][] = [
            ['AdminTo', '1', '2'],
            ['Enroll', '1', '3'],
            ['CustomAttack', '1', '1'],
            ['Unknown', '2', '1'],
            ['Enroll', '3', '2'],
            ['CustomAttack', '3', '2'],
        ];
        const edges = edgeEnds.map(([kind, source, target], index) => ({
            id: index + 1,
            source,
            target,
            label: kind,
            kind,
            lastSeen: '',
        }));
        const aggregateEdgeId = createGroupEdgeId(createRelationshipGroupId('3', '2'));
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
                        data: {
                            nodes: {
                                '1': searchedNode,
                                '2': { ...searchedNode, objectId: 'other-node' },
                                '3': { ...searchedNode, objectId: 'third-node' },
                            },
                            edges,
                        },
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
        await waitFor(() => expect(captureGraph.mock.lastCall?.[0]?.size).toBe(5));
        const graph = captureGraph.mock.lastCall?.[0] as MultiDirectedGraph;
        // Dashed styles are set when the graph is built; custom kinds are unknown until metadata arrives.
        expect(graph.getEdgeAttribute('rel_1', 'dashed')).toBe(false);
        expect(graph.getEdgeAttribute('rel_2', 'dashed')).toBe(true);
        expect(graph.getEdgeAttribute('rel_3', 'dashed')).toBe(true);
        expect(graph.getEdgeAttribute('rel_4', 'dashed')).toBe(true);
        expect(graph.getEdgeAttribute(aggregateEdgeId, 'dashed')).toBe(true);
        releaseMetadata();
        await waitFor(() => expect(graph.getEdgeAttribute('rel_3', 'dashed')).toBe(false));
        expect(graph.getEdgeAttribute('rel_1', 'dashed')).toBe(false);
        expect(graph.getEdgeAttribute('rel_2', 'dashed')).toBe(true);
        expect(graph.getEdgeAttribute('rel_4', 'dashed')).toBe(true);
        // The aggregate is solid once any of its relationships (CustomAttack) is known to be traversable.
        expect(graph.getEdgeAttribute(aggregateEdgeId, 'dashed')).toBe(false);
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
    describe('collapsed groups', () => {
        const representativeId = 'collapsed:leaf:4:out:MemberOf:User';
        const user = (index: number) => ({ ...searchedNode, label: `USER${index}@CORP`, objectId: `user-${index}` });
        // Users that are members of group '4' and of nothing else, so they collapse into one group.
        const collapsedGraphResponse = (userIds: number[]) => ({
            data: {
                nodes: {
                    ...Object.fromEntries(userIds.map((index) => [String(index), user(index)])),
                    '4': { ...searchedNode, kind: 'Group', kinds: ['Group'], objectId: 'group-4' },
                },
                edges: userIds.map((index) => ({
                    id: index,
                    source: String(index),
                    target: '4',
                    label: 'MemberOf',
                    kind: 'MemberOf',
                    lastSeen: '',
                })),
            },
        });

        beforeEach(() => {
            server.use(
                rest.get('/api/v2/features', (_req, res, ctx) =>
                    res(ctx.json({ data: [{ key: 'tier_management_engine', enabled: false }] }))
                ),
                rest.post('/api/v2/graphs/cypher', (_req, res, ctx) => res(ctx.json(collapsedGraphResponse([1, 2, 3]))))
            );
        });

        const renderCollapsedGraph = async () => {
            render(<GraphView />, { route: '/explore?searchType=cypher&cypherSearch=encodedquery' });
            await waitFor(() => expect(captureGraph.mock.lastCall?.[0]?.hasNode(representativeId)).toBe(true));
            return captureGraph.mock.lastCall?.[0] as MultiDirectedGraph;
        };

        it('collapses leaf members by default', async () => {
            const graph = await renderCollapsedGraph();

            expect(graph.order).toBe(2);
            expect(graph.getNodeAttribute(representativeId, 'label')).toBe('3 × User');
        });

        it('expands all groups in place from the graph controls', async () => {
            const graph = await renderCollapsedGraph();
            const expandAllButton = screen.getByRole('button', { name: 'Expand All Groups' });
            expect(expandAllButton).toBeEnabled();

            await userEvent.click(expandAllButton);

            await waitFor(() => expect(graph.order).toBe(4));
            expect(captureGraph.mock.lastCall?.[0]).toBe(graph);
            expect(screen.getByRole('button', { name: 'Collapse All Groups' })).toBeEnabled();
        });

        it('fits the whole graph after expand all and collapse all', async () => {
            const graph = await renderCollapsedGraph();
            await act(() => new Promise((resolve) => requestAnimationFrame(resolve)));
            resetCameraSpy.mockClear();

            await userEvent.click(screen.getByRole('button', { name: 'Expand All Groups' }));
            await waitFor(() => expect(graph.hasNode('2')).toBe(true));
            await waitFor(() => expect(resetCameraSpy).toHaveBeenCalledTimes(1));

            await userEvent.click(screen.getByRole('button', { name: 'Collapse All Groups' }));
            await waitFor(() => expect(graph.hasNode(representativeId)).toBe(true));
            await waitFor(() => expect(resetCameraSpy).toHaveBeenCalledTimes(2));
        });

        it('removes the relationship badge on expand all and brings it back on collapse all', async () => {
            const aggregateEdgeId = createGroupEdgeId(createRelationshipGroupId('1', '4'));
            const response = collapsedGraphResponse([1]);
            response.data.edges.push(
                { id: 11, source: '1', target: '4', label: 'AdminTo', kind: 'AdminTo', lastSeen: '' },
                { id: 12, source: '1', target: '4', label: 'GenericAll', kind: 'GenericAll', lastSeen: '' }
            );
            server.use(rest.post('/api/v2/graphs/cypher', (_req, res, ctx) => res(ctx.json(response))));
            render(<GraphView />, { route: '/explore?searchType=cypher&cypherSearch=encodedquery' });
            await waitFor(() => expect(captureGraph.mock.lastCall?.[0]?.hasEdge(aggregateEdgeId)).toBe(true));
            const graph = captureGraph.mock.lastCall?.[0] as MultiDirectedGraph;

            await userEvent.click(screen.getByRole('button', { name: 'Expand All Groups' }));
            await waitFor(() => expect(graph.hasEdge('rel_11')).toBe(true));
            expect(graph.hasEdge('rel_12')).toBe(true);
            expect(graph.hasEdge(aggregateEdgeId)).toBe(false);

            await userEvent.click(screen.getByRole('button', { name: 'Collapse All Groups' }));
            await waitFor(() => expect(graph.hasEdge(aggregateEdgeId)).toBe(true));
            expect(graph.hasEdge('rel_11')).toBe(false);
            expect(graph.hasEdge('rel_12')).toBe(false);
        });

        it('frames a single expanded group with its neighbor, unless it is already in view', async () => {
            const graph = await renderCollapsedGraph();
            await act(() => new Promise((resolve) => requestAnimationFrame(resolve)));
            resetCameraSpy.mockClear();

            act(() => captureSigmaProps.mock.lastCall?.[0].onDoubleClickNode(representativeId));
            await waitFor(() => expect(graph.hasNode('2')).toBe(true));

            await waitFor(() =>
                expect(fitToNodesSpy).toHaveBeenCalledWith(['4', '1', '2', '3'], { unlessInView: true })
            );
            expect(resetCameraSpy).not.toHaveBeenCalled();
        });

        it('expands collapsed relationships in place when the aggregate is double-clicked', async () => {
            const aggregateEdgeId = createGroupEdgeId(createRelationshipGroupId('1', '4'));
            const response = collapsedGraphResponse([1]);
            response.data.edges.push(
                { id: 11, source: '1', target: '4', label: 'AdminTo', kind: 'AdminTo', lastSeen: '' },
                { id: 12, source: '1', target: '4', label: 'GenericAll', kind: 'GenericAll', lastSeen: '' }
            );
            server.use(rest.post('/api/v2/graphs/cypher', (_req, res, ctx) => res(ctx.json(response))));
            render(<GraphView />, { route: '/explore?searchType=cypher&cypherSearch=encodedquery' });
            await waitFor(() => expect(captureGraph.mock.lastCall?.[0]?.hasEdge(aggregateEdgeId)).toBe(true));
            const graph = captureGraph.mock.lastCall?.[0] as MultiDirectedGraph;
            const positionsBefore = graph.nodes().map((nodeId) => ({ ...graph.getNodeAttributes(nodeId) }));
            resetCameraSpy.mockClear();
            zoomToSpy.mockClear();

            act(() => captureSigmaProps.mock.lastCall?.[0].onDoubleClickEdge(aggregateEdgeId));

            await waitFor(() => expect(graph.hasEdge('rel_11')).toBe(true));
            expect(graph.hasEdge(aggregateEdgeId)).toBe(false);
            expect(graph.edges().sort()).toEqual(['rel_1', 'rel_11', 'rel_12'].sort());
            expect(graph.nodes().map((nodeId) => ({ ...graph.getNodeAttributes(nodeId) }))).toEqual(positionsBefore);
            expect(captureGraph.mock.lastCall?.[0]).toBe(graph);
            await act(() => new Promise((resolve) => requestAnimationFrame(resolve)));
            expect(resetCameraSpy).not.toHaveBeenCalled();
            expect(zoomToSpy).not.toHaveBeenCalled();
        });

        it('expands a group when its representative is double-clicked', async () => {
            const graph = await renderCollapsedGraph();

            captureSigmaProps.mock.lastCall?.[0].onDoubleClickNode(representativeId);

            await waitFor(() => expect(graph.hasNode('2')).toBe(true));
            expect(graph.hasNode(representativeId)).toBe(false);
        });

        const wasEverHighlighted = (id: string) =>
            captureSigmaProps.mock.calls.some(([props]) => props.highlightedItem === id);
        const outlastDoubleClickWindow = () =>
            act(() => new Promise((resolve) => setTimeout(resolve, SIGMA_DOUBLE_CLICK_TIMEOUT_MS + 50)));

        it("selects a group on a single click once Sigma's double-click window has passed", async () => {
            await renderCollapsedGraph();
            const { onClickNode } = captureSigmaProps.mock.lastCall?.[0] ?? {};

            act(() => onClickNode(representativeId));

            expect(window.location.search).not.toContain('selectedItem=');
            await waitFor(() => expect(captureSigmaProps.mock.lastCall?.[0].highlightedItem).toBe(representativeId));
        });

        // Sigma reports the first click of a double-click as a click: selecting the group then would open its info
        // panel just before the expansion clears it.
        it('expands a double-clicked group without selecting it first', async () => {
            const graph = await renderCollapsedGraph();
            const { onClickNode, onDoubleClickNode } = captureSigmaProps.mock.lastCall?.[0] ?? {};
            captureSigmaProps.mockClear();

            act(() => {
                onClickNode(representativeId);
                onDoubleClickNode(representativeId);
            });

            await waitFor(() => expect(graph.hasNode('2')).toBe(true));
            await outlastDoubleClickWindow();
            expect(wasEverHighlighted(representativeId)).toBe(false);
        });

        it('drops a group selection still waiting when the background is clicked', async () => {
            await renderCollapsedGraph();
            const { onClickNode, onClickStage } = captureSigmaProps.mock.lastCall?.[0] ?? {};
            captureSigmaProps.mockClear();

            act(() => {
                onClickNode(representativeId);
                onClickStage();
            });
            await outlastDoubleClickWindow();

            expect(wasEverHighlighted(representativeId)).toBe(false);
        });

        it('expands a double-clicked relationship badge without selecting it first', async () => {
            const aggregateEdgeId = createGroupEdgeId(createRelationshipGroupId('1', '4'));
            const response = collapsedGraphResponse([1]);
            response.data.edges.push(
                { id: 11, source: '1', target: '4', label: 'AdminTo', kind: 'AdminTo', lastSeen: '' },
                { id: 12, source: '1', target: '4', label: 'GenericAll', kind: 'GenericAll', lastSeen: '' }
            );
            server.use(rest.post('/api/v2/graphs/cypher', (_req, res, ctx) => res(ctx.json(response))));
            render(<GraphView />, { route: '/explore?searchType=cypher&cypherSearch=encodedquery' });
            await waitFor(() => expect(captureGraph.mock.lastCall?.[0]?.hasEdge(aggregateEdgeId)).toBe(true));
            const graph = captureGraph.mock.lastCall?.[0] as MultiDirectedGraph;
            const { onClickEdge, onDoubleClickEdge } = captureSigmaProps.mock.lastCall?.[0] ?? {};
            captureSigmaProps.mockClear();

            act(() => {
                onClickEdge(aggregateEdgeId);
                onDoubleClickEdge(aggregateEdgeId);
            });

            await waitFor(() => expect(graph.hasEdge('rel_11')).toBe(true));
            await outlastDoubleClickWindow();
            expect(wasEverHighlighted(aggregateEdgeId)).toBe(false);
        });

        it('fits the whole graph, not a member selected in the table, when the graph is shown again', async () => {
            render(<GraphView />, {
                route: '/explore?searchType=cypher&cypherSearch=encodedquery',
                initialState: {
                    global: {
                        view: { ...baseGlobalView, isExploreTableSelected: true, isExploreLayoutSelected: true },
                    },
                },
            });
            const user = userEvent.setup();
            await user.click(await screen.findByText('USER2@CORP'));
            zoomToSpy.mockClear();
            fitToNodesSpy.mockClear();

            await user.click(screen.getByRole('button', { name: 'Layout' }));
            await user.click(await screen.findByTestId('explore_graph-controls_table-buttonLabel'));

            await waitFor(() => expect(captureSigmaProps.mock.lastCall?.[0].highlightedItem).toBe('2'));
            expect(captureGraph.mock.lastCall?.[0]?.hasNode('2')).toBe(true);
            await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
            expect(zoomToSpy).not.toHaveBeenCalled();
            expect(fitToNodesSpy).not.toHaveBeenCalled();
        });

        it('clears a selected representative when expand all removes it', async () => {
            render(<GraphView />, {
                route: `/explore?searchType=cypher&cypherSearch=encodedquery&selectedItem=${encodeURIComponent(representativeId)}`,
            });
            await waitFor(() => expect(captureSigmaProps.mock.lastCall?.[0].highlightedItem).toBe(representativeId));

            await userEvent.click(await screen.findByRole('button', { name: 'Expand All Groups' }));

            await waitFor(() => expect(captureSigmaProps.mock.lastCall?.[0].highlightedItem).toBeFalsy());
        });

        const rightClick = (node: string) =>
            act(() =>
                captureSigmaProps.mock.lastCall?.[0].handleContextMenu({
                    node,
                    event: { original: { clientX: 10, clientY: 10 } },
                })
            );

        const searchGraphFor = async (label: string) => {
            const user = userEvent.setup();
            await user.click(screen.getByTestId('explore_graph-controls_search-current-results'));
            await user.type(await screen.findByPlaceholderText('Search node in results'), label);
            const result = await screen.findByTestId('explore_search_result-list-item');
            await act(async () => {
                await user.click(result);
            });
        };

        it('zooms to a searched node that is already drawn', async () => {
            await renderCollapsedGraph();
            zoomToSpy.mockClear();

            await searchGraphFor('Searched Node');

            await waitFor(() => expect(zoomToSpy).toHaveBeenCalledWith('4'));
        });

        it('does not zoom to an earlier search result when the graph is rebuilt', async () => {
            const graphBeforeTable = await renderCollapsedGraph();
            await searchGraphFor('Searched Node');
            await waitFor(() => expect(zoomToSpy).toHaveBeenCalledWith('4'));
            zoomToSpy.mockClear();

            const user = userEvent.setup();
            await user.click(screen.getByRole('button', { name: 'Layout' }));
            await user.click(await screen.findByTestId('explore_graph-controls_table-buttonLabel'));
            await screen.findByRole('table');
            await user.click(screen.getByRole('button', { name: 'Layout' }));
            await user.click(await screen.findByTestId('explore_graph-controls_table-buttonLabel'));

            await waitFor(() => {
                const rebuiltGraph = captureGraph.mock.lastCall?.[0];
                expect(rebuiltGraph?.hasNode('4')).toBe(true);
                expect(rebuiltGraph).not.toBe(graphBeforeTable);
            });
            await act(() => new Promise((resolve) => requestAnimationFrame(resolve)));
            expect(zoomToSpy).not.toHaveBeenCalled();
        });

        it('zooms to a searched member after its group expands', async () => {
            const graph = await renderCollapsedGraph();
            zoomToSpy.mockClear();

            await searchGraphFor('USER2@CORP');

            await waitFor(() => expect(zoomToSpy).toHaveBeenCalledWith('2'));
            expect(graph.hasNode('2')).toBe(true);
        });

        it('starts collapsed again when a refetch returns new data', async () => {
            let requestCount = 0;
            server.use(
                rest.post('/api/v2/graphs/cypher', (_req, res, ctx) => {
                    requestCount += 1;
                    // The refetch finds one more member, so the query returns new data for the same search.
                    return res(ctx.json(collapsedGraphResponse(requestCount === 1 ? [1, 2, 3] : [1, 2, 3, 5])));
                })
            );
            const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
            render(<GraphView />, { route: '/explore?searchType=cypher&cypherSearch=encodedquery', queryClient });
            await waitFor(() => expect(captureGraph.mock.lastCall?.[0]?.hasNode(representativeId)).toBe(true));
            const firstGraph = captureGraph.mock.lastCall?.[0] as MultiDirectedGraph;

            act(() => captureSigmaProps.mock.lastCall?.[0].onDoubleClickNode(representativeId));
            await waitFor(() => expect(firstGraph.hasNode('2')).toBe(true));

            await act(() => queryClient.invalidateQueries());

            await waitFor(() =>
                expect(captureGraph.mock.lastCall?.[0]?.getNodeAttribute(representativeId, 'label')).toBe('4 × User')
            );
            expect(captureGraph.mock.lastCall?.[0].hasNode('2')).toBe(false);
        });

        // React Query keeps the previous data object when a refetch returns equal data, so the plan doesn't change.
        it('keeps expansions when a refetch returns the same data', async () => {
            const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
            render(<GraphView />, { route: '/explore?searchType=cypher&cypherSearch=encodedquery', queryClient });
            await waitFor(() => expect(captureGraph.mock.lastCall?.[0]?.hasNode(representativeId)).toBe(true));
            const graph = captureGraph.mock.lastCall?.[0] as MultiDirectedGraph;

            act(() => captureSigmaProps.mock.lastCall?.[0].onDoubleClickNode(representativeId));
            await waitFor(() => expect(graph.hasNode('2')).toBe(true));

            await act(() => queryClient.invalidateQueries());
            await waitFor(() => expect(queryClient.isFetching()).toBe(0));

            expect(captureGraph.mock.lastCall?.[0]).toBe(graph);
            expect(graph.hasNode('2')).toBe(true);
            expect(graph.hasNode(representativeId)).toBe(false);
        });

        it('opens the context menu for a node that is right-clicked', async () => {
            await renderCollapsedGraph();

            rightClick('4');

            expect(await screen.findByRole('menuitem', { name: /set as starting node/i })).toBeInTheDocument();
        });

        it('does not open a context menu for the previously selected node when a representative is right-clicked', async () => {
            await renderCollapsedGraph();
            rightClick('4');
            await screen.findByRole('menuitem', { name: /set as starting node/i });
            await userEvent.keyboard('{Escape}');
            await waitFor(() => expect(screen.queryByRole('menuitem', { name: /set as starting node/i })).toBeNull());

            rightClick(representativeId);

            await new Promise((resolve) => setTimeout(resolve, 100));
            expect(screen.queryByRole('menuitem', { name: /set as starting node/i })).toBeNull();
        });
    });
});
