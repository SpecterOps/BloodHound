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

import { rest } from 'msw';
import { setupServer } from 'msw/node';
import { act, render, screen, waitFor } from 'src/test-utils';
import ExploreSearch from './ExploreSearch';

import userEvent from '@testing-library/user-event';
import { encodeCypherQuery } from 'bh-shared-ui';
import { createGraphKinds, cypherTestResponse, mockCodemirrorLayoutMethods } from 'bh-shared-ui/testing';
import { ConfigurationKey, GraphData } from 'js-client-library';

const comboboxLookaheadOptions = {
    data: [
        {
            name: 'admin',
            objectid: '1',
            type: 'User',
        },
        {
            name: 'computer',
            objectid: '2',
            type: 'Computer',
        },
    ],
};

const setInitialServerState = (savedConfigurationValue?: boolean) => {
    return {
        isTimeoutLimitEnabled: savedConfigurationValue || false,
    };
};

let serverState = setInitialServerState();

const server = setupServer(
    rest.get('/api/v2/search', (req, res, ctx) => {
        return res(ctx.json(comboboxLookaheadOptions));
    }),
    rest.get('/api/v2/features', (req, res, ctx) => {
        return res(
            ctx.json({
                data: [{ id: 1, key: 'tier_management_engine', enabled: true }],
            })
        );
    }),
    rest.get('/api/v2/graphs/kinds', async (_req, res, ctx) => {
        return res(
            ctx.json({
                data: createGraphKinds(['Tier Zero', 'Tier One', 'Tier Two'], []),
            })
        );
    }),
    rest.get(`/api/v2/custom-nodes`, async (req, res, ctx) => {
        return res(
            ctx.json({
                data: [],
            })
        );
    }),
    rest.get(`/api/v2/self`, async (req, res, ctx) => {
        return res(
            ctx.json({
                data: {
                    id: '4e09c965-65bd-4f15-ae71-5075a6fed14b',
                    roles: [{ name: 'Administrator', permissions: [] }],
                },
            })
        );
    }),
    rest.get(`/api/v2/saved-queries/:id/permissions`, async (req, res, ctx) => {
        return res(
            ctx.json({
                data: [],
            })
        );
    }),
    rest.get(`/api/v2/saved-queries`, async (req, res, ctx) => {
        return res(
            ctx.json({
                data: [],
            })
        );
    }),
    rest.get(`/api/v2/config`, async (_req, res, ctx) => {
        return res(
            ctx.json({
                data: [
                    {
                        key: ConfigurationKey.TimeoutLimit,
                        value: {
                            enabled: serverState.isTimeoutLimitEnabled,
                        },
                    },
                ],
            })
        );
    })
);

beforeAll(() => {
    server.listen();
    const style = document.createElement('style');
    style.innerHTML = '.hidden { display: none; }';
    document.head.appendChild(style);
});

beforeEach(() => {
    mockCodemirrorLayoutMethods();

    serverState = setInitialServerState();
});
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const setup = async (exploreSearchTab?: string) => {
    const url = exploreSearchTab ? `/?exploreSearchTab=${exploreSearchTab}` : '/';

    const screen = await act(async () => {
        return render(<ExploreSearch />, { route: url });
    });

    const user = userEvent.setup();

    return { screen, user };
};

// Example

describe('ExploreSearch rendering per tab', async () => {
    it('renders hidden h2 with current tab name for screen readers', async () => {
        await setup();
        const hiddenHeading = screen.getByRole('heading', { level: 2, name: /search/i });
        expect(hiddenHeading).toBeInTheDocument();
        expect(hiddenHeading).toHaveClass('sr-only');
    });
    it('should render', async () => {
        await setup();
        expect(screen.getByLabelText('Search Nodes')).toBeInTheDocument();

        expect(screen.getByRole('tab', { name: /search/i })).toBeInTheDocument();
        expect(screen.getByRole('tab', { name: /pathfinding/i })).toBeInTheDocument();
        expect(screen.getByRole('tab', { name: /cypher/i })).toBeInTheDocument();
    });
    it('should render the pathfinding search controls when searchType is pathfinding', async () => {
        await setup('pathfinding');

        expect(screen.getByRole('textbox', { name: /start node/i })).toBeInTheDocument();
        expect(screen.getByRole('textbox', { name: /destination node 1/i })).toBeInTheDocument();

        expect(screen.getByRole('button', { name: /Swap start and destination/i })).toBeDisabled();
        expect(screen.getByRole('button', { name: /Show pathfinding filter options/i })).toBeInTheDocument();
    });

    it('should render the cypher search controls when user clicks on cypher tab ', async () => {
        await setup('cypher');

        expect(screen.getByTestId('cypher-search-section')).toBeInTheDocument();

        expect(screen.getByRole('link', { name: /Learn more about cypher/i })).toBeInTheDocument();
        expect(screen.getByLabelText('Run cypher query')).toBeInTheDocument();
    });
    // To do: Work on this when TW css classes are applied in test environment
    it.todo('should hide/expand search widget when user clicks minus/plus button', async () => {
        const { user } = await setup();
        const widgetBody = screen.getByLabelText('Search Nodes');
        expect(widgetBody).toBeVisible();

        const toggleWidgetButton = screen.getByRole('button', { name: /minus/i });

        await user.click(toggleWidgetButton);

        expect(widgetBody).not.toBeVisible();
        // button changes from minus to plus
        expect(toggleWidgetButton).toHaveAccessibleName('plus');
    });
});

describe('ExploreSearch sets searchType on tab changing', async () => {
    it('sets exploreSearchTab param to node when the user clicks the `Search` tab', async () => {
        const { screen, user } = await setup('pathfinding');

        const exploreSearchTab = screen.getByRole('tab', { name: /search/i });
        await user.click(exploreSearchTab);

        expect(window.location.search).toContain('exploreSearchTab=node');
    });

    it('sets exploreSearchTab param to pathfinding when the user clicks the `pathfinding` tab', async () => {
        const { screen, user } = await setup();

        const pathfindingTab = screen.getByRole('tab', { name: /pathfinding/i });
        await user.click(pathfindingTab);

        expect(window.location.search).toContain('exploreSearchTab=pathfinding');
    });

    it('sets exploreSearchTab param to cypher when the user clicks the `cypher` tab', async () => {
        const { screen, user } = await setup();

        const cypherTab = screen.getByRole('tab', { name: /cypher/i });
        await user.click(cypherTab);

        expect(window.location.search).toContain('exploreSearchTab=cypher');
    });

    it('initializes search tab to node search if the exploreSearchTab is not a supported tab name on first render', async () => {
        const { screen } = await setup('unsupported_tab');
        const primarySearchInput = screen.getByPlaceholderText('Search Nodes');
        expect(primarySearchInput).toBeInTheDocument();
    });

    it('initializes search tab to the exploreSearchTab on initial render', async () => {
        const { screen } = await setup('pathfinding');
        const startNodeInput = screen.getByPlaceholderText('Start Node');
        const endNodeInput = screen.getByPlaceholderText('Destination Node');
        expect(startNodeInput).toBeInTheDocument();
        expect(endNodeInput).toBeInTheDocument();
    });
});

describe('ExploreSearch tabs', () => {
    it('marks only the tab matching the exploreSearchTab param as selected', async () => {
        const { screen } = await setup('cypher');

        expect(screen.getByRole('tab', { name: /cypher/i })).toHaveAttribute('aria-selected', 'true');
        expect(screen.getByRole('tab', { name: /search/i })).toHaveAttribute('aria-selected', 'false');
        expect(screen.getByRole('tab', { name: /pathfinding/i })).toHaveAttribute('aria-selected', 'false');
    });

    it('renders a single tab panel that is labelled by the active tab', async () => {
        const { screen } = await setup('pathfinding');

        const panels = screen.getAllByRole('tabpanel');
        expect(panels).toHaveLength(1);
        expect(panels[0]).toHaveAccessibleName(/pathfinding/i);
        expect(screen.getByRole('tab', { name: /pathfinding/i })).toHaveAttribute('aria-controls', panels[0].id);
    });

    it('does not update query params when the already active tab is clicked', async () => {
        const { screen, user } = await setup('pathfinding');
        const searchBefore = window.location.search;

        await user.click(screen.getByRole('tab', { name: /pathfinding/i }));

        expect(window.location.search).toBe(searchBefore);
    });

    it('expands a collapsed search widget when a tab is clicked', async () => {
        const { screen, user } = await setup();
        const searchInput = screen.getByPlaceholderText('Search Nodes');

        await user.click(screen.getByRole('button', { name: /hide search widget/i }));
        expect(searchInput).not.toBeVisible();

        await user.click(screen.getByRole('tab', { name: /search/i }));
        expect(searchInput).toBeVisible();
        expect(screen.getByRole('button', { name: /hide search widget/i })).toBeInTheDocument();
    });

    it('moves focus with arrow keys and activates the focused tab with Enter', async () => {
        const { screen, user } = await setup();
        const searchTab = screen.getByRole('tab', { name: /search/i });
        const pathfindingTab = screen.getByRole('tab', { name: /pathfinding/i });

        act(() => searchTab.focus());
        await user.keyboard('{ArrowRight}');
        await waitFor(() => expect(pathfindingTab).toHaveFocus());

        // Focus alone does not switch tabs (manual activation, matching the previous MUI behavior)
        expect(window.location.search).not.toContain('exploreSearchTab=pathfinding');

        await user.keyboard('{Enter}');
        expect(window.location.search).toContain('exploreSearchTab=pathfinding');
    });
});

// Clicking a new tab in these tests cause a query param update but not an actual tab change -- maybe a bad interaction
// between createMemoryHistory and useExploreParams
describe('ExploreSearch interaction', () => {
    it('when user performs a single node search, the selected node carries over to the `start node` input field on the pathfinding tab', async () => {
        const { screen, user } = await setup();
        const searchInput = screen.getByPlaceholderText('Search Nodes');
        const userSuppliedSearchTerm = 'admin';
        await user.type(searchInput, userSuppliedSearchTerm);

        // select first option from list and check that text field input is updated
        const firstOption = await screen.findByRole('option', { name: /admin/i });
        await user.click(firstOption);
        expect(searchInput).toHaveValue(userSuppliedSearchTerm);

        const pathfindingTab = screen.getByRole('tab', { name: /pathfinding/i });
        await user.click(pathfindingTab);

        const startNodeInputField = screen.getByPlaceholderText(/start node/i);
        expect(startNodeInputField).toHaveValue(userSuppliedSearchTerm);
    });

    it('when user performs a pathfinding search, the selection for the start node is carried over to the `search` tab', async () => {
        const { screen, user } = await setup();
        const pathfindingTab = screen.getByRole('tab', { name: /pathfinding/i });
        await user.click(pathfindingTab);

        const startInput = screen.getByPlaceholderText(/start node/i);
        await user.type(startInput, 'admin');
        await user.click(await screen.findByRole('option', { name: /admin/i }));

        const exploreSearchTab = screen.getByRole('tab', { name: /search/i });
        await user.click(exploreSearchTab);

        const searchInput = screen.getByPlaceholderText('Search Nodes');
        expect(searchInput).toHaveValue('admin');
    });

    it('displays a “Disable query timeout” checkbox when timeout limit param config is enabled false', async () => {
        await setup('cypher');
        expect(await screen.findByRole('checkbox', { name: /Disable query timeout/i })).toBeInTheDocument();
    });

    it('does not display a “Disable query timeout” checkbox when timeout limit param config is enabled true', async () => {
        serverState = setInitialServerState(true);
        await setup('cypher');
        expect(screen.queryByRole('checkbox', { name: /Disable query timeout/i })).not.toBeInTheDocument();
    });
});

describe('ExploreSearch handling of cypher query responses', () => {
    const CYPHER_QUERY = 'match (n) return n limit 10';

    const multiNodeGraphResponse = {
        data: {
            nodes: {
                '108': cypherTestResponse.data.nodes['108'],
                '489': cypherTestResponse.data.nodes['489'],
            },
            edges: [],
        },
    };

    const singleNodeGraphResponse = {
        data: {
            nodes: { '108': cypherTestResponse.data.nodes['108'] },
            edges: [],
        },
    };

    const zeroNodeGraphResponse = {
        data: {
            nodes: {},
            edges: [
                { id: 1, source: '1', target: '2', label: 'HasSession', kind: 'HasSession', lastSeen: '2023-01-01' },
            ],
        },
    };

    const mockCypherEndpoint = (response: { data: GraphData }) => {
        server.use(rest.post('/api/v2/graphs/cypher', (_req, res, ctx) => res(ctx.json(response))));
    };

    // Renders ExploreSearch with the cypher tab active and a query already present in the URL, which
    // causes the query to run automatically on mount.
    const setupCypherSearch = async (extraParams = '') => {
        const route = `/?exploreSearchTab=cypher&searchType=cypher&cypherSearch=${encodeCypherQuery(
            CYPHER_QUERY
        )}${extraParams}`;

        const screen = await act(async () => render(<ExploreSearch />, { route }));

        return { screen };
    };

    it('keeps the search widget open and does not set a selected item when the query returns zero nodes', async () => {
        mockCypherEndpoint(zeroNodeGraphResponse);
        const { screen } = await setupCypherSearch();

        expect(await screen.findByRole('button', { name: /run cypher query/i })).not.toBeDisabled();

        expect(await screen.findByTestId('cypher-search-section')).toBeVisible();
        expect(window.location.search).not.toContain('selectedItem=');
    });

    it('selects the single returned node and closes the search widget when the query returns exactly one node', async () => {
        mockCypherEndpoint(singleNodeGraphResponse);
        const { screen } = await setupCypherSearch();

        expect(await screen.findByTestId('cypher-search-section')).not.toBeVisible();
    });

    it('clears the selected item and closes the search widget when the query returns multiple nodes', async () => {
        mockCypherEndpoint(multiNodeGraphResponse);
        const { screen } = await setupCypherSearch('&selectedItem=999');

        expect(window.location.search).not.toContain('selectedItem=');
        expect(await screen.findByTestId('cypher-search-section')).not.toBeVisible();
    });
});
