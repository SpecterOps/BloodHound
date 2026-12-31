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
import { rest } from 'msw';
import { setupServer } from 'msw/node';
import { render, screen, waitFor } from '../../../../test-utils';
import { SavedQueriesProvider } from '../../providers';
import TagToZoneLabel from './TagToZoneLabel';

const handlers = [
    rest.get('/api/v2/asset-group-tags', async (_, res, ctx) => {
        return res(
            ctx.json({
                data: [],
            })
        );
    }),
    rest.get('/api/v2/features', async (_, res, ctx) => {
        return res(
            ctx.json({
                data: [
                    {
                        id: 5,
                        created_at: '2025-08-19T18:29:42.724243Z',
                        updated_at: '2025-08-19T18:29:42.724243Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        key: 'entity_panel_cache',
                        name: 'Enable application level caching',
                        description: 'Enables the use of application level caching for entity panel queries',
                        enabled: true,
                        user_updatable: false,
                    },
                    {
                        id: 9,
                        created_at: '2025-08-19T18:29:42.724243Z',
                        updated_at: '2025-08-19T18:29:42.724243Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        key: 'clear_graph_data',
                        name: 'Clear Graph Data',
                        description: 'Enables the ability to delete all nodes and edges from the graph database.',
                        enabled: true,
                        user_updatable: false,
                    },
                    {
                        id: 10,
                        created_at: '2025-08-19T18:29:42.724243Z',
                        updated_at: '2025-08-19T18:29:42.724243Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        key: 'risk_exposure_new_calculation',
                        name: 'Use new tier zero risk exposure calculation',
                        description: 'Enables the use of new tier zero risk exposure metatree metrics.',
                        enabled: false,
                        user_updatable: false,
                    },
                    {
                        id: 11,
                        created_at: '2025-08-19T18:29:42.724243Z',
                        updated_at: '2025-08-19T18:29:42.724243Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        key: 'fedramp_eula',
                        name: 'FedRAMP EULA',
                        description: 'Enables showing the FedRAMP EULA on every login. (Enterprise only)',
                        enabled: false,
                        user_updatable: false,
                    },
                    {
                        id: 12,
                        created_at: '2025-08-19T18:29:42.724243Z',
                        updated_at: '2025-08-19T18:29:42.724243Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        key: 'auto_tag_t0_parent_objects',
                        name: 'Automatically add parent OUs and containers of Tier Zero AD objects to Tier Zero',
                        description:
                            'Parent OUs and containers of Tier Zero AD objects are automatically added to Tier Zero during analysis. Containers are only added if they have a Tier Zero child object with ACL inheritance enabled.',
                        enabled: true,
                        user_updatable: false,
                    },
                    {
                        id: 20,
                        created_at: '2025-08-19T18:29:42.884227Z',
                        updated_at: '2025-08-19T18:29:42.884227Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        key: 'targeted_access_control',
                        name: 'Targeted Access Control',
                        description: 'Enable power users and admins to set targeted access controls on users',
                        enabled: false,
                        user_updatable: false,
                    },
                    {
                        id: 13,
                        created_at: '2025-08-19T18:29:42.724243Z',
                        updated_at: '2025-08-19T18:29:42.724243Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        key: 'oidc_support',
                        name: 'OIDC Support',
                        description: 'Enables OpenID Connect authentication support for SSO Authentication.',
                        enabled: true,
                        user_updatable: false,
                    },
                    {
                        id: 17,
                        created_at: '2025-08-19T18:29:42.857614Z',
                        updated_at: '2025-08-19T18:29:42.857614Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        key: 'ntlm_post_processing',
                        name: 'NTLM Post Processing Support',
                        description:
                            'Enable the post processing of NTLM relay attack paths, this will enable the creation of CoerceAndRelayNTLMTo[LDAP, LDAPS, ADCS, SMB] edges.',
                        enabled: true,
                        user_updatable: false,
                    },
                ],
            })
        );
    }),
    rest.get('/api/v2/saved-queries', async (_, res, ctx) => {
        return res(
            ctx.json({
                data: [
                    {
                        user_id: '65d70a82-5c54-48df-b172-a6d973cae737',
                        name: 'Custom Az Query',
                        query: 'MATCH p = (:User)-[:SyncedToEntraUser]->(:AZUser)-[:AZMemberOf]->(:AZGroup)\nRETURN p\nLIMIT 900',
                        description: '',
                        id: 34,
                        created_at: '2025-08-21T22:11:01.221359Z',
                        updated_at: '2025-08-22T15:21:27.530818Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        scope: 'owned',
                    },
                    {
                        user_id: '65d70a82-5c54-48df-b172-a6d973cae737',
                        name: 'Uploaded Query 1',
                        query: "MATCH p = (t:Group)<-[:MemberOf*1..]-(a) WHERE (a:User or a:Computer) and t.objectid ENDS WITH '-512' RETURN p LIMIT 101",
                        description: 'Uploaded Query 1 Desc',
                        id: 1,
                        created_at: '2025-08-19T18:32:09.287148Z',
                        updated_at: '2025-08-20T03:34:44.522163Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        scope: 'owned',
                    },
                    {
                        user_id: '65d70a82-5c54-48df-b172-a6d973cae737',
                        name: 'Uploaded Query 2 - update',
                        query: 'MATCH p = (:Domain)-[:SameForestTrust|CrossForestTrust]->(:Domain)\nRETURN p\nLIMIT 1022',
                        description: 'Uploaded Query 2 ',
                        id: 2,
                        created_at: '2025-08-19T18:32:09.287148Z',
                        updated_at: '2025-08-20T21:41:19.575045Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        scope: 'owned',
                    },
                    {
                        user_id: '65d70a82-5c54-48df-b172-a6d973cae737',
                        name: 'Uploaded Query 3',
                        query: "MATCH p = (t:Group)<-[:MemberOf*1..]-(a) WHERE (a:User or a:Computer) and t.objectid ENDS WITH '-512' RETURN p LIMIT 103",
                        description: 'Uploaded Query 3 Desc',
                        id: 3,
                        created_at: '2025-08-19T18:32:09.287148Z',
                        updated_at: '2025-08-19T18:32:09.287148Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        scope: 'owned',
                    },
                    {
                        user_id: '65d70a82-5c54-48df-b172-a6d973cae737',
                        name: 'Uploaded Query 4',
                        query: "MATCH p = (t:Group)<-[:MemberOf*1..]-(a) WHERE (a:User or a:Computer) and t.objectid ENDS WITH '-512' RETURN p LIMIT 104",
                        description: 'Uploaded Query 4 Desc',
                        id: 4,
                        created_at: '2025-08-19T18:32:09.307504Z',
                        updated_at: '2025-08-22T15:27:49.018151Z',
                        deleted_at: {
                            Time: '0001-01-01T00:00:00Z',
                            Valid: false,
                        },
                        scope: 'owned',
                    },
                ],
            })
        );
    }),
    rest.get('/api/v2/self', async (_, res, ctx) => {
        return res(
            ctx.json({
                data: {},
            })
        );
    }),
];

const TagToZoneLabelWithProvider = () => (
    <SavedQueriesProvider>
        <TagToZoneLabel
            cypherQuery={
                "MATCH p = (t:Group)<-[:MemberOf*1..]-(a)\nWHERE (a:User or a:Computer) and t.objectid ENDS WITH '-512'\nRETURN p\nLIMIT 10"
            }></TagToZoneLabel>
    </SavedQueriesProvider>
);

const server = setupServer(...handlers);
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('TagToZoneLabel', () => {
    it('renders trigger button and dropdown items', async () => {
        const user = userEvent.setup();

        render(<TagToZoneLabelWithProvider />);

        const tagTrigger = screen.getByText('Tag');
        expect(tagTrigger).toBeInTheDocument();

        await user.click(tagTrigger);
        await waitFor(() => expect(screen.getByText('Zone')).toBeInTheDocument());

        expect(screen.getByText('Zone')).toBeInTheDocument();
        expect(screen.getByText('Label')).toBeInTheDocument();
    });

    it('does fires TagToZoneDialog when the Zone option is clicked', async () => {
        const user = userEvent.setup();

        render(<TagToZoneLabelWithProvider />);

        const tagTrigger = screen.getByText('Tag');
        expect(tagTrigger).toBeInTheDocument();

        await user.click(tagTrigger);
        const zoneOption = screen.getByText('Zone');

        await user.click(zoneOption);

        expect(zoneOption).not.toBeInTheDocument();
        expect(screen.getByText('Tag Results to Zone')).toBeInTheDocument();
    });

    it('does fires TagToLabelDialog when the Label option is clicked', async () => {
        const user = userEvent.setup();

        render(<TagToZoneLabelWithProvider />);

        const tagTrigger = screen.getByText('Tag');
        expect(tagTrigger).toBeInTheDocument();

        await user.click(tagTrigger);
        const labelOption = screen.getByText('Label');

        await user.click(labelOption);

        expect(labelOption).not.toBeInTheDocument();
        expect(screen.getByText('Tag Results to Label')).toBeInTheDocument();
    });
});
