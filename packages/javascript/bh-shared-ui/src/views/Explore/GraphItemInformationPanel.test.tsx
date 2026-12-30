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
import { AssetGroupTagTypeLabel, AssetGroupTagTypeOwned, AssetGroupTagTypeZone } from 'js-client-library';
import { rest } from 'msw';
import { setupServer } from 'msw/node';
import { QueryClient } from 'react-query';
import { render, screen, waitFor, within } from '../../test-utils';
import { Roles } from '../../utils/roles';
import GraphItemInformationPanel from './GraphItemInformationPanel';

const nodeId = 42;

const tag = (id: number, name: string, type: number, position: number | null = null) => ({
    id,
    name,
    type,
    position,
    kind_id: id,
    description: '',
    glyph: null,
    require_certify: null,
    analysis_enabled: null,
    created_at: '',
    created_by: '',
    updated_at: '',
    updated_by: '',
    deleted_at: null,
    deleted_by: null,
});

// Returned out of display order to prove sorting: zones by position, labels by name.
const tags = [
    tag(3, 'NHI', AssetGroupTagTypeLabel),
    tag(2, 'Zone B', AssetGroupTagTypeZone, 2),
    tag(4, 'Owned', AssetGroupTagTypeOwned),
    tag(1, 'Tier Zero', AssetGroupTagTypeZone, 1),
    tag(5, 'Demo Label', AssetGroupTagTypeLabel),
];

const rule = (id: number, name: string) => ({ id, name, asset_group_tag_id: null, seeds: [] });

const memberRules: Record<string, ReturnType<typeof rule>[]> = {
    1: [rule(11, 'Domain Admins'), rule(12, 'Enterprise Admins')],
    3: [rule(31, 'Service Accounts')],
};

let nodeKinds: string[] = [];
const memberInfoRequests: string[] = [];

const server = setupServer(
    rest.get('/api/v2/features', (_req, res, ctx) =>
        res(ctx.json({ data: [{ id: 1, key: 'tier_management_engine', enabled: true }] }))
    ),
    rest.get('/api/v2/asset-group-tags', (_req, res, ctx) => res(ctx.json({ data: { tags } }))),
    rest.get('/api/v2/asset-group-tags/:tagId/members/:memberId', (req, res, ctx) => {
        const tagId = req.params.tagId as string;
        memberInfoRequests.push(tagId);
        return res(ctx.json({ data: { member: { id: nodeId, selectors: memberRules[tagId] ?? [] } } }));
    }),
    rest.get(`/api/v2/nodes/${nodeId}`, (_req, res, ctx) =>
        res(
            ctx.json({
                data: {
                    node_id: nodeId,
                    kinds: nodeKinds.map((name) => ({ name, node_kind_id: null })),
                    properties: { name: 'TEST NODE', objectid: 'TEST-OBJECT-ID' },
                },
            })
        )
    ),
    rest.get('/api/v2/self', (_req, res, ctx) =>
        res(ctx.json({ data: { id: 'user', all_environments: true, roles: [{ id: 1 }] } }))
    ),
    rest.get('/api/v2/roles', (_req, res, ctx) =>
        res(ctx.json({ data: { roles: [{ id: 1, name: Roles.READ_ONLY }] } }))
    ),
    rest.get('/api/v2/graphs/source-kinds', (_req, res, ctx) => res(ctx.json({ data: { kinds: [] } }))),
    rest.get('/api/v2/custom-nodes', (_req, res, ctx) => res(ctx.json({ data: [] }))),
    rest.get('/api/v2/graphs/kinds', (_req, res, ctx) => res(ctx.json({ data: { kinds: [] } })))
);

const renderPanel = () => render(<GraphItemInformationPanel />, { route: `/?selectedItem=${nodeId}` });

const getSection = (label: string) => screen.getByRole('button', { name: new RegExp(`^${label}`) });
const findParent = () => screen.findByRole('button', { name: /^Privilege Zones & Labels/ });

describe('GraphItemInformationPanel privilege zone sections', () => {
    beforeAll(() => server.listen({ onUnhandledRequest: 'bypass' }));
    afterEach(() => {
        server.resetHandlers();
        memberInfoRequests.length = 0;
    });
    afterAll(() => server.close());

    it('renders one collapsed Privilege Zones & Labels section at the bottom of the panel for a custom kind', async () => {
        nodeKinds = ['CustomKind', 'Tag_Tier_Zero', 'Tag_NHI'];
        renderPanel();

        const parent = await findParent();
        const objectInformation = await screen.findByText('Object Information');

        expect(screen.getAllByRole('button', { name: /^Privilege Zones & Labels/ })).toHaveLength(1);
        expect(parent).toHaveAttribute('aria-expanded', 'false');
        expect(objectInformation.compareDocumentPosition(parent) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

        // The parent count is the number of zones and labels the node belongs to
        expect(within(parent).getByText('2')).toBeInTheDocument();
    });

    it('renders the section after the relationship sections for a built-in kind', async () => {
        nodeKinds = ['Base', 'User', 'Tag_Tier_Zero'];
        renderPanel();

        const parent = await findParent();
        const lastRelationshipSection = await screen.findByRole('button', { name: /^Inbound Object Control/ });

        expect(lastRelationshipSection.compareDocumentPosition(parent) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });

    it('groups zones above labels under subheadings', async () => {
        const user = userEvent.setup();
        nodeKinds = ['CustomKind', 'Tag_Tier_Zero', 'Tag_NHI'];
        renderPanel();

        await user.click(await findParent());

        const zonesGroup = await screen.findByRole('group', { name: 'Zones' });
        const labelsGroup = screen.getByRole('group', { name: 'Labels' });
        expect(zonesGroup.compareDocumentPosition(labelsGroup) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

        const titles = (group: HTMLElement) =>
            within(group)
                .getAllByRole('button')
                .map((button) => within(button).getByRole('heading').textContent);
        expect(titles(zonesGroup)).toEqual(['Tier Zero', 'Zone B']);
        expect(titles(labelsGroup)).toEqual(['Demo Label', 'NHI', 'Owned']);
    });

    it('shows matched rule counts and links, and unmatched zones disabled at zero', async () => {
        const user = userEvent.setup();
        nodeKinds = ['CustomKind', 'Tag_Tier_Zero'];
        renderPanel();

        await user.click(await findParent());

        const tierZero = await screen.findByRole('button', { name: /^Tier Zero/ });
        const zoneB = getSection('Zone B');
        await waitFor(() => expect(within(tierZero).getByText('2')).toBeInTheDocument());
        expect(within(zoneB).getByText('0')).toBeInTheDocument();
        expect(zoneB).toHaveAttribute('aria-disabled', 'true');

        // Rules are fetched only for matched tags
        expect(memberInfoRequests).toEqual(['1']);

        await user.click(tierZero);
        const ruleList = await screen.findByRole('list', { name: 'Tier Zero rules' });
        const ruleLinks = within(ruleList).getAllByRole('link');
        expect(ruleLinks.map((link) => link.textContent)).toEqual(['Domain Admins', 'Enterprise Admins']);
        expect(ruleLinks[0]).toHaveAttribute(
            'href',
            expect.stringContaining('/privilege-zones/zones/1/rules/11/details')
        );
    });

    it('links label rules to the labels route', async () => {
        const user = userEvent.setup();
        nodeKinds = ['CustomKind', 'Tag_NHI'];
        renderPanel();

        await user.click(await findParent());
        await waitFor(() => expect(within(getSection('NHI')).getByText('1')).toBeInTheDocument());

        await user.click(getSection('NHI'));
        const ruleList = await screen.findByRole('list', { name: 'NHI rules' });
        expect(within(ruleList).getByRole('link', { name: 'Service Accounts' })).toHaveAttribute(
            'href',
            expect.stringContaining('/privilege-zones/labels/3/rules/31/details')
        );
    });

    it('still lists every zone and label for a node in none, without fetching rules', async () => {
        const user = userEvent.setup();
        nodeKinds = ['CustomKind'];
        renderPanel();

        const parent = await findParent();
        expect(within(parent).getByText('0')).toBeInTheDocument();
        expect(parent).not.toHaveAttribute('aria-disabled', 'true');

        await user.click(parent);
        for (const name of ['Tier Zero', 'Zone B', 'Demo Label', 'NHI', 'Owned']) {
            const section = await screen.findByRole('button', { name: new RegExp(`^${name}`) });
            expect(within(section).getByText('0')).toBeInTheDocument();
            expect(section).toHaveAttribute('aria-disabled', 'true');
        }
        expect(memberInfoRequests).toEqual([]);
    });

    it('shows zero rules without retrying when a tagged node has no rule selections', async () => {
        const user = userEvent.setup();
        nodeKinds = ['CustomKind', 'Tag_Tier_Zero'];
        server.use(
            rest.get('/api/v2/asset-group-tags/:tagId/members/:memberId', (req, res, ctx) => {
                memberInfoRequests.push(req.params.tagId as string);
                return res(ctx.status(404), ctx.json({ errors: [{ message: 'resource not found' }] }));
            })
        );
        // Use the app's default retry behavior instead of the test client's retry: false
        const queryClient = new QueryClient();
        render(<GraphItemInformationPanel />, { route: `/?selectedItem=${nodeId}`, queryClient });

        await user.click(await findParent());

        const tierZero = await screen.findByRole('button', { name: /^Tier Zero/ });
        await waitFor(() => expect(within(tierZero).getByText('0')).toBeInTheDocument());
        expect(within(tierZero).queryByRole('alert')).not.toBeInTheDocument();
        expect(memberInfoRequests).toEqual(['1']);
    });

    it('shows an error, without retrying, when access to rules is denied', async () => {
        const user = userEvent.setup();
        nodeKinds = ['CustomKind', 'Tag_Tier_Zero'];
        server.use(
            rest.get('/api/v2/asset-group-tags/:tagId/members/:memberId', (req, res, ctx) => {
                memberInfoRequests.push(req.params.tagId as string);
                return res(ctx.status(403), ctx.json({ errors: [{ message: 'forbidden' }] }));
            })
        );
        // Use the app's default retry behavior instead of the test client's retry: false
        render(<GraphItemInformationPanel />, { route: `/?selectedItem=${nodeId}`, queryClient: new QueryClient() });

        await user.click(await findParent());

        const tierZero = await screen.findByRole('button', { name: /^Tier Zero/ });
        expect(await within(tierZero).findByRole('alert')).toBeInTheDocument();
        expect(tierZero).toBeEnabled();
        expect(within(tierZero).queryByText('0')).not.toBeInTheDocument();
        expect(memberInfoRequests).toEqual(['1']);
    });

    it('explains instead of fetching rules for users without access to all environments', async () => {
        const user = userEvent.setup();
        nodeKinds = ['CustomKind', 'Tag_Tier_Zero'];
        server.use(
            rest.get('/api/v2/self', (_req, res, ctx) =>
                res(ctx.json({ data: { id: 'user', all_environments: false, roles: [{ id: 1 }] } }))
            )
        );
        renderPanel();

        await user.click(await findParent());
        await user.click(await screen.findByRole('button', { name: /^Tier Zero/ }));

        expect(
            await screen.findByText('Viewing the rules for this object requires access to all environments.')
        ).toBeInTheDocument();
        expect(memberInfoRequests).toEqual([]);
    });

    it('does not request rules for restricted users before their roles load, even when opened from a link', async () => {
        nodeKinds = ['CustomKind', 'Tag_Tier_Zero'];
        server.use(
            rest.get('/api/v2/self', (_req, res, ctx) =>
                res(ctx.delay(200), ctx.json({ data: { id: 'user', all_environments: false, roles: [{ id: 1 }] } }))
            )
        );
        const section = encodeURIComponent('Privilege Zones & Labels');
        const tierZero = encodeURIComponent('Privilege Zones & Labels:Tier Zero');
        render(<GraphItemInformationPanel />, {
            route: `/?selectedItem=${nodeId}&expandedPanelSections=${section}&expandedPanelSections=${tierZero}`,
        });

        expect(
            await screen.findByText('Viewing the rules for this object requires access to all environments.')
        ).toBeInTheDocument();
        expect(memberInfoRequests).toEqual([]);
    });
});
