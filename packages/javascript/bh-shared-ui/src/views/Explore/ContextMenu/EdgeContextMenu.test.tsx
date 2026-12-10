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

import userEvent from '@testing-library/user-event';
import { rest } from 'msw';
import { setupServer } from 'msw/node';
import { mockSourceKindsHandler } from '../../../mocks';
import { render, screen } from '../../../test-utils';
import { EdgeContextMenu } from './EdgeContextMenu';

const server = setupServer(
    mockSourceKindsHandler(),
    rest.get('/api/v2/features', (_req, res, ctx) => res(ctx.json({ data: [] }))),
    rest.get('/api/v2/custom-nodes', (_req, res, ctx) => res(ctx.json({ data: [] }))),
    rest.get('/api/v2/relationships/:id', (req, res, ctx) =>
        res(ctx.json({ data: { relationship_id: Number(req.params.id), kind: { name: 'MemberOf' }, properties: {} } }))
    )
);

beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const target = { mouseX: 0, mouseY: 0, edgeKey: 'rel_1', edgeKind: 'MemberOf' };

const renderMenu = (route: string) => render(<EdgeContextMenu target={target} onClose={vi.fn()} />, { route });

describe('EdgeContextMenu', () => {
    it('filters out the clicked edge type and clears the edge selection in the same update', async () => {
        renderMenu('/?searchType=pathfinding&selectedItem=rel_1&expandedPanelSections=Properties');
        const user = userEvent.setup();

        await user.click(await screen.findByRole('menuitem', { name: 'Filter out MemberOf edges' }));

        const params = new URLSearchParams(window.location.search);
        expect(params.getAll('excludedPathFilters')).toEqual(['MemberOf']);
        expect(params.has('selectedItem')).toBe(false);
        expect(params.has('expandedPanelSections')).toBe(false);
        expect(params.get('searchType')).toBe('pathfinding');
    });

    it('keeps the selection when a different item is selected', async () => {
        renderMenu('/?searchType=pathfinding&selectedItem=rel_2');
        const user = userEvent.setup();

        await user.click(await screen.findByRole('menuitem', { name: 'Filter out MemberOf edges' }));

        const params = new URLSearchParams(window.location.search);
        expect(params.getAll('excludedPathFilters')).toEqual(['MemberOf']);
        expect(params.get('selectedItem')).toBe('rel_2');
    });

    it('disables filtering for an edge type that is already filtered out', async () => {
        renderMenu('/?searchType=pathfinding&excludedPathFilters=MemberOf');

        const item = await screen.findByRole('menuitem', { name: 'MemberOf edges already filtered out' });

        expect(item).toHaveAttribute('aria-disabled', 'true');
    });

    it('only offers filtering for pathfinding searches', async () => {
        renderMenu('/?searchType=node');

        expect(await screen.findByRole('menuitem', { name: /copy/i })).toBeInTheDocument();
        expect(screen.queryByRole('menuitem', { name: /filter/i })).not.toBeInTheDocument();
    });
});
