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

import { AssetGroupTagTypeLabel } from 'js-client-library';
import { rest } from 'msw';
import { setupServer } from 'msw/node';
import { mockSourceKindsHandler, zoneHandlers } from '../../../../mocks';
import * as zoneMocks from '../../../../mocks/factories/privilegeZones';
import { render, screen } from '../../../../test-utils';
import { ObjectTabValue, RuleTabValue, TagTabValue } from '../../utils';
import { SelectedDetailsTabContent } from './SelectedDetailsTabContent';

const server = setupServer(
    rest.get('/api/v2/asset-group-tags/:tagId/selectors/:selectorId', async (req, res, ctx) => {
        const { tagId, selectorId } = req.params;
        return res(
            ctx.json({
                data: {
                    selector: zoneMocks.createRuleWithCypher(parseInt(tagId as string), parseInt(selectorId as string)),
                },
            })
        );
    }),
    ...zoneHandlers,
    mockSourceKindsHandler()
);

beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('Selected Details Tab Content', () => {
    it('renders the Zone/Labels Tab content when first tab is chosen', async () => {
        render(<SelectedDetailsTabContent currentDetailsTab={TagTabValue} tagId='1' />);

        const zoneTitle = await screen.findByText(/tag-0/i); // can find the structure of title in mocks/factories/privilegeZones

        expect(zoneTitle).toBeInTheDocument();
    });
    it('renders the Rule Tab content when Rule tab is chosen', async () => {
        render(<SelectedDetailsTabContent currentDetailsTab={RuleTabValue} tagId='1' ruleId='2' />);

        const ruleTitle = await screen.findByText(/tag-0-rule-2/i); // can find the structure of title in mocks/factories/privilegeZones

        expect(ruleTitle).toBeInTheDocument();
    });
    it('renders the Cypher Rules Panel when clicking the Rule Tab', async () => {
        render(<SelectedDetailsTabContent currentDetailsTab={RuleTabValue} tagId='2' ruleId='2' />);

        const cypherTitle = await screen.findByText(/cypher preview/i);
        const cypherContainer = await screen.findByTestId('privilege-zones_cypher-container');

        expect(cypherTitle).toBeInTheDocument();
        expect(cypherContainer).toBeInTheDocument();
    });
    it('renders the Object Tab content when Object tab is chosen', async () => {
        render(<SelectedDetailsTabContent currentDetailsTab={ObjectTabValue} tagId='1' ruleId='2' memberId='1' />);

        const entityInfoPanel = await screen.findByTestId('explore_entity-information-panel');

        expect(entityInfoPanel).toBeInTheDocument();
    });
    it('renders object information for an OpenGraph object', async () => {
        server.use(
            rest.get('/api/v2/asset-group-tags/:tagId/members/:memberId', async (_req, res, ctx) => {
                return res(
                    ctx.json({
                        data: {
                            member: {
                                id: 123,
                                asset_group_tag_id: 1,
                                name: 'Custom Node',
                                object_id: 'CUSTOM-OBJECT-ID',
                            },
                        },
                    })
                );
            }),
            rest.get('/api/v2/nodes/:id', async (_req, res, ctx) => {
                return res(
                    ctx.json({
                        data: {
                            kinds: [{ name: 'Custom' }],
                            properties: {
                                customprop: 'OpenGraph Value',
                            },
                        },
                    })
                );
            })
        );

        render(<SelectedDetailsTabContent currentDetailsTab={ObjectTabValue} tagId='1' memberId='123' />);

        expect(await screen.findByText('OpenGraph Value')).toBeInTheDocument();
        expect(screen.queryByText('Unable to load object information for this node.')).not.toBeInTheDocument();
    });
    it('shows Rules above Object Information on the Object tab', async () => {
        server.use(
            rest.get('/api/v2/asset-group-tags/:tagId/members/:memberId', async (_req, res, ctx) => {
                return res(
                    ctx.json({
                        data: {
                            member: {
                                id: 123,
                                asset_group_tag_id: 1,
                                name: 'ADMIN@EXAMPLE.COM',
                                object_id: 'ADMIN-ID',
                                selectors: [{ id: 7, name: 'Admins Rule' }],
                            },
                        },
                    })
                );
            }),
            rest.get('/api/v2/nodes/:id', async (_req, res, ctx) => {
                return res(
                    ctx.json({
                        data: {
                            node_id: 123,
                            kinds: [{ name: 'User', node_kind_id: 1 }],
                            properties: { name: 'ADMIN@EXAMPLE.COM', objectid: 'ADMIN-ID' },
                        },
                    })
                );
            })
        );

        render(<SelectedDetailsTabContent currentDetailsTab={ObjectTabValue} tagId='1' memberId='123' />, {
            route: '/?assetGroupTagId=1&selectedItem=123',
        });

        const objectInformation = await screen.findByText('Object Information');
        const rules = await screen.findByText('tag-0 Zone Rules');

        expect(rules.compareDocumentPosition(objectInformation) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });
    it('names the Rules section after the label being viewed', async () => {
        server.use(
            rest.get('/api/v2/asset-group-tags/:tagId', async (_req, res, ctx) => {
                return res(
                    ctx.json({ data: { tag: zoneMocks.createAssetGroupTag(2, 'NHI', AssetGroupTagTypeLabel) } })
                );
            }),
            rest.get('/api/v2/asset-group-tags/:tagId/members/:memberId', async (_req, res, ctx) => {
                return res(
                    ctx.json({
                        data: {
                            member: {
                                id: 123,
                                asset_group_tag_id: 2,
                                name: 'SVC@EXAMPLE.COM',
                                object_id: 'SVC-ID',
                                selectors: [{ id: 8, name: 'Service Accounts' }],
                            },
                        },
                    })
                );
            }),
            rest.get('/api/v2/nodes/:id', async (_req, res, ctx) => {
                return res(
                    ctx.json({
                        data: {
                            node_id: 123,
                            kinds: [{ name: 'User', node_kind_id: 1 }],
                            properties: { name: 'SVC@EXAMPLE.COM', objectid: 'SVC-ID' },
                        },
                    })
                );
            })
        );

        render(<SelectedDetailsTabContent currentDetailsTab={ObjectTabValue} tagId='2' memberId='123' />, {
            route: '/?assetGroupTagId=2&selectedItem=123',
        });

        expect(await screen.findByText('NHI Label Rules')).toBeInTheDocument();
    });
});
