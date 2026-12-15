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
    AssetGroupTagSelector,
    AssetGroupTagSelectorAutoCertifyAllMembers,
    SeedTypeCypher,
    SeedTypeObjectId,
} from 'js-client-library';
import { rest } from 'msw';
import { setupServer } from 'msw/node';
import { useParams } from 'react-router-dom';
import RuleForm from '.';
import { privilegeZonesKeys } from '../../../../hooks';
import { zoneHandlers } from '../../../../mocks';
import { act, render, screen, waitFor, within } from '../../../../test-utils';
import { mockCodemirrorLayoutMethods, setUpQueryClient } from '../../../../testing';
import { apiClient } from '../../../../utils';
import * as utils from '../utils';

const testSelector: AssetGroupTagSelector = {
    id: 777,
    asset_group_tag_id: 1,
    name: 'foo',
    allow_disable: true,
    description: 'bar',
    is_default: false,
    auto_certify: AssetGroupTagSelectorAutoCertifyAllMembers,
    created_at: '2024-10-05T17:54:32.245Z',
    created_by: 'Stephen64@gmail.com',
    updated_at: '2024-07-20T11:22:18.219Z',
    updated_by: 'Donna13@yahoo.com',
    disabled_at: '2024-09-15T09:55:04.177Z',
    disabled_by: 'Roberta_Morar72@hotmail.com',
    counts: {
        members: 3821,
    },
    seeds: [{ selector_id: 777, type: SeedTypeCypher, value: 'match(n) return n limit 5' }],
};

const testNodes = [
    {
        name: 'bar',
        objectid: '777',
        type: 'Bat',
    },
];
const testSearchResults = {
    data: testNodes,
};

const handlers = [
    ...zoneHandlers,
    rest.post(`/api/v2/asset-group-tags/preview-selectors`, (_, res, ctx) => {
        return res(ctx.json({ data: { members: [] } }));
    }),
    rest.post(`/api/v2/graphs/cypher`, (_, res, ctx) => {
        return res(ctx.json({ data: { nodes: {}, edges: [] } }));
    }),
    rest.get(`/api/v2/search`, (_, res, ctx) => {
        return res(ctx.json(testSearchResults));
    }),
];

const server = setupServer(...handlers);

beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const mockNavigate = vi.fn();
vi.mock('react-router-dom', async () => {
    const actual = await vi.importActual('react-router-dom');
    return {
        ...actual,
        useParams: vi.fn(),
        useNavigate: () => mockNavigate,
    };
});

const handleErrorSpy = vi.spyOn(utils, 'handleError');

mockCodemirrorLayoutMethods();

describe('Rule Form', () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 });

    it('renders the form for creating a new rule', async () => {
        // Because there is no rule id path parameter in the url, the form is a create form
        // This means that none of the input fields should have any value aside from default values
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', labelId: undefined });

        const mockState = [{ key: [privilegeZonesKeys.ruleDetail('1', '')], data: null }];

        const queryClient = setUpQueryClient(mockState);

        render(<RuleForm />, { queryClient });

        expect(await screen.findByText('Defining Rule')).toBeInTheDocument();

        const nameInput = screen.getByRole('textbox', { name: 'Name' });
        expect(nameInput).toBeInTheDocument();
        expect(nameInput).toHaveValue('');

        const descriptionInput = screen.getByLabelText('Description');
        expect(descriptionInput).toBeInTheDocument();
        expect(descriptionInput).toHaveValue('');

        // Auto Certification dropdown should not render on BHCE
        const form = screen.getByTestId('rule-form');
        expect(within(form).queryByText(/Automatic Certification/i)).not.toBeInTheDocument();

        expect(screen.getByText('Rule Type')).toBeInTheDocument();

        // Object Selector component renders by default
        expect(screen.getByText('Object Rule')).toBeInTheDocument();
        // The delete button should not render when creating a new rule because it doesn't exist yet
        expect(screen.queryByRole('button', { name: /Delete Rule/ })).not.toBeInTheDocument();
        expect(screen.getByRole('button', { name: /Cancel/ })).toBeInTheDocument();
        // The save edits button should not render when creating a new rule
        expect(screen.queryByRole('button', { name: /Save Edits/ })).not.toBeInTheDocument();
        expect(screen.getByRole('button', { name: /Create Rule/ })).toBeInTheDocument();

        expect(screen.getByText('Sample Results')).toBeInTheDocument();
    });

    it('renders the form for editing an existing rule', async () => {
        server.use(
            rest.get('/api/v2/asset-group-tags/:tagId/selectors/:ruleId', async (_, res, ctx) => {
                return res(
                    ctx.json({
                        data: { selector: testSelector },
                    })
                );
            })
        );
        // This url has the rule id of 777 in the path
        // and so this rule's data is filled into the form for the user to edit
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', ruleId: '777' });

        const mockState = [{ key: [privilegeZonesKeys.ruleDetail('1', '777')], data: testSelector }];

        const queryClient = setUpQueryClient(mockState);

        render(<RuleForm />, { queryClient });

        expect(await screen.findByText('Defining Rule')).toBeInTheDocument();

        await waitFor(
            async () => {
                const selectorStatusSwitch = await screen.findByLabelText('Enable Rule');
                expect(selectorStatusSwitch).toBeInTheDocument();
                expect(selectorStatusSwitch).toHaveValue('');
                expect(screen.getByText('Disabled')).toBeInTheDocument();
            },
            { timeout: 5000 }
        );

        const nameInput = screen.getByRole('textbox', { name: 'Name' });
        expect(nameInput).toBeInTheDocument();
        await waitFor(
            () => {
                expect(nameInput).toHaveValue('foo');
            },
            { timeout: 5000 }
        );

        const descriptionInput = screen.getByLabelText('Description');
        expect(descriptionInput).toBeInTheDocument();
        await waitFor(() => {
            expect(descriptionInput).toHaveValue('bar');
        });

        // Auto Certification dropdown should not render on BHCE
        expect(screen.queryByText(/Automatic Certification/i)).not.toBeInTheDocument();

        expect(screen.getByText('Rule Type')).toBeInTheDocument();

        // Cypher Search renders because that is the seed type of the first seed of this rule
        await waitFor(() => {
            expect(screen.getByText('Cypher Rule')).toBeInTheDocument();
        });

        await waitFor(() => {
            // The delete button should render because this rule exists and can be deleted
            expect(screen.getByRole('button', { name: /Delete Rule/ })).toBeInTheDocument();
            expect(screen.getByRole('button', { name: /Cancel/ })).toBeInTheDocument();
            expect(screen.getByRole('button', { name: /Save Edits/ })).toBeInTheDocument();
        });

        expect(screen.getByText('Sample Results')).toBeInTheDocument();
    });

    it('changes the text from "Disabled" to "Enabled" when the Rule Status switch is toggled', async () => {
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', ruleId: '777' });
        server.use(
            rest.get('/api/v2/asset-group-tags/:tagId/selectors/:ruleId', async (_, res, ctx) => {
                return res(
                    ctx.json({
                        data: { selector: testSelector },
                    })
                );
            })
        );

        render(<RuleForm />);

        expect(await screen.findByText('Defining Rule')).toBeInTheDocument();

        await waitFor(async () => {
            const selectorStatusSwitch = screen.getByLabelText('Enable Rule');
            expect(selectorStatusSwitch).toBeInTheDocument();
            expect(selectorStatusSwitch).toHaveValue('');
            expect(screen.getByText('Disabled')).toBeInTheDocument();
            await user.click(selectorStatusSwitch);
            expect(screen.getByText('Enabled')).toBeInTheDocument();
        });
    });

    it('shows an error message when unable to delete a rule', async () => {
        console.error = vi.fn();
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', ruleId: '777' });
        server.use(
            rest.get('/api/v2/asset-group-tags/:tagId/selectors/:ruleId', async (_, res, ctx) => {
                return res(
                    ctx.json({
                        data: { selector: testSelector },
                    })
                );
            })
        );
        render(<RuleForm />);

        await waitFor(async () => {
            expect(await screen.findByRole('button', { name: /Delete Rule/ })).toBeInTheDocument();
        });

        await act(async () => {
            user.click(screen.getByRole('button', { name: /Delete Rule/ }));
        });

        await waitFor(async () => {
            expect(screen.getByText('Delete foo?')).toBeInTheDocument();
        });

        await act(async () => {
            await user.type(screen.getByTestId('confirmation-dialog_challenge-text'), 'delete this rule');
            await user.click(screen.getByRole('button', { name: /Confirm/ }));
        });

        await waitFor(() => {
            expect(handleErrorSpy).toBeCalled();
        });
    });

    test('clicking cancel on the form takes the user back to the details page the user was on previously', async () => {
        render(<RuleForm />);

        await user.click(await screen.findByRole('button', { name: /Cancel/ }));

        await waitFor(() => {
            expect(mockNavigate).toBeCalledWith(-1);
        });
    });

    test('a name value is required to submit the form', async () => {
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', ruleId: '' });
        render(<RuleForm />);

        const ruleButton = await screen.findByRole('button', { name: /Create Rule/ });
        expect(ruleButton).toBeInTheDocument();

        await user.click(ruleButton);

        const ruleReminder = await screen.findByText('Please provide a name for the Rule');
        expect(ruleReminder).toBeInTheDocument();
    });

    test('filling in the name value allows updating the rule and navigates back to the details page', async () => {
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', ruleId: '777' });

        render(<RuleForm />);

        const nameInput = await screen.findByRole('textbox', { name: 'Name' });

        await user.click(nameInput);
        await user.paste('foo');

        const saveButton = await screen.findByRole('button', { name: /Save Edits/ });
        await user.click(saveButton);

        expect(screen.queryByText('Please provide a name for the Rule')).not.toBeInTheDocument();
        expect(
            screen.queryByText(/This rule's Cypher query produces no results. Do you want to save it anyway?/)
        ).toBeInTheDocument();
        await user.click(screen.getByRole('button', { name: /Confirm/ }));

        await waitFor(() => {
            expect(mockNavigate).toBeCalled();
        });
    });

    it('handles creating a new rule', async () => {
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', ruleId: undefined });
        // Because there is no rule id path parameter in the url, the form is a create form
        // This means that none of the input fields should have any value aside from default values
        render(<RuleForm />);

        const nameInput = await screen.findByRole('textbox', { name: 'Name' });

        await user.click(nameInput);
        await user.paste('foo');

        const createSelectorSpy = vi.spyOn(apiClient, 'createAssetGroupTagSelector');

        const input = screen.getByLabelText('Search Objects To Add');

        await user.click(input);
        await user.paste('bar');

        const options = await screen.findAllByRole('option');

        await user.click(
            options.find((option) => {
                return option.innerText === 'bar';
            })!
        );

        await user.click(await screen.findByRole('button', { name: /Create Rule/ }));

        await waitFor(() => {
            expect(createSelectorSpy).toBeCalled();
        });
    });

    it('shows a warning for using labels associated with tags in zone forms', async () => {
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', labelId: undefined });
        render(<RuleForm />);

        //TODO: rewrite this test now that select is relocated
        const seedTypeSelect = await screen.findByLabelText('Rule Type');

        await user.click(seedTypeSelect);

        const cypherOption = await screen.findByRole('option', { name: /Cypher/ });

        await act(async () => {
            await user.click(cypherOption);
        });

        const textBoxes = screen.getAllByRole('textbox');
        const cypherTextBox = textBoxes.find((box) => box.className === 'flex-1');

        await user.click(cypherTextBox!);

        await act(async () => {
            await user.paste('match(n:Tag_foo) return n');
        });

        await waitFor(() => {
            expect(
                screen.getByText(
                    'Privilege Zone labels should only be used in cypher within the Explore page. Utilizing Privilege Zone labels in a cypher based Rule seed may result in incomplete data.'
                )
            ).toBeInTheDocument();
        });
    });

    it('does not show a warning for using labels associated with tags in label forms (also shows correct View in Explore link)', async () => {
        vi.mocked(useParams).mockReturnValue({ zoneId: '', labelId: '1' });
        render(<RuleForm />);

        const seedTypeSelect = await screen.findByLabelText('Rule Type');

        await user.click(seedTypeSelect);

        const cypherOption = await screen.findByRole('option', { name: /Cypher/ });

        await act(async () => {
            await user.click(cypherOption);
        });

        const viewInExploreButton = screen.queryByRole('link', { name: /View in Explore/ });

        expect(viewInExploreButton).not.toBeInTheDocument();
        const textBoxes = screen.getAllByRole('textbox');
        const cypherTextBox = textBoxes.find((box) => box.className === 'flex-1');

        await user.click(cypherTextBox!);

        await user.paste('match(n) return n limit 5');

        const viewInExploreButtonAfterTyping = screen.queryByRole('link', { name: /View in Explore/ });
        expect(viewInExploreButtonAfterTyping).not.toHaveClass('hidden');
        expect(viewInExploreButtonAfterTyping).toHaveAttribute(
            'href',
            '/explore?searchType=cypher&exploreSearchTab=cypher&cypherSearch=bWF0Y2gobikgcmV0dXJuIG4gbGltaXQgNQ%3D%3D'
        );
        expect(viewInExploreButtonAfterTyping).toHaveAttribute('target', '_blank');
        expect(screen.getByRole('button', { name: 'Run', exact: true }).nextElementSibling).toBe(
            viewInExploreButtonAfterTyping
        );

        expect(
            screen.queryByText(
                'Privilege Zone labels should only be used in cypher within the Explore page. Utilizing Privilege Zone labels in a cypher based Rule seed may result in incomplete data.'
            )
        ).not.toBeInTheDocument();
    });

    it('Preserves sample results when switching between Object ID and Cypher rule types', async () => {
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', labelId: undefined });

        const cypherPreviewMembers = [
            {
                id: 1,
                object_id: 'S-1-5-21-direct-user',
                environment_id: 'S-1-5-21',
                primary_kind: 'User',
                name: 'direct-cypher-result',
                source: 1,
                asset_group_tag_id: 1,
            },
            {
                id: 2,
                object_id: 'S-1-5-21-expanded-group',
                environment_id: 'S-1-5-21',
                primary_kind: 'Group',
                name: 'expanded-cypher-result',
                source: 2,
                asset_group_tag_id: 1,
            },
        ];

        const objectIdPreviewMembers = [
            {
                id: 3,
                object_id: '777',
                environment_id: 'S-1-5-21',
                primary_kind: 'Bat',
                name: 'direct-object-result',
                source: 1,
                asset_group_tag_id: 1,
            },
            {
                id: 4,
                object_id: 'S-1-5-21-expanded-object',
                environment_id: 'S-1-5-21',
                primary_kind: 'Group',
                name: 'expanded-object-result',
                source: 2,
                asset_group_tag_id: 1,
            },
        ];

        server.use(
            rest.post(`/api/v2/asset-group-tags/preview-selectors`, async (req, res, ctx) => {
                const body = await req.json();
                const isObjectIdSeed = body?.seeds?.some((seed: any) => seed.type === SeedTypeObjectId);
                return res(
                    ctx.json({
                        data: { members: isObjectIdSeed ? objectIdPreviewMembers : cypherPreviewMembers },
                    })
                );
            })
        );

        render(<RuleForm />);

        // Switch to the Cypher rule type and run a query
        const seedTypeSelect = await screen.findByLabelText('Rule Type');
        await user.click(seedTypeSelect);
        await act(async () => {
            await user.click(await screen.findByRole('option', { name: /Cypher/ }));
        });

        const textBoxes = screen.getAllByRole('textbox');
        const cypherTextBox = textBoxes.find((box) => box.className === 'flex-1');
        await user.click(cypherTextBox!);
        await act(async () => {
            await user.paste('match(n:User) return n');
        });

        await user.click(await screen.findByRole('button', { name: /Run/ }));

        // Cypher rule type renders direct and expanded sample results
        expect(await screen.findByText('direct-cypher-result')).toBeInTheDocument();
        expect(await screen.findByText('expanded-cypher-result')).toBeInTheDocument();

        // Switch to Object ID rule type and add an object
        await user.click(await screen.findByLabelText('Rule Type'));
        await act(async () => {
            await user.click(await screen.findByRole('option', { name: /Object ID/ }));
        });

        const searchInput = await screen.findByLabelText('Search Objects To Add');
        await user.click(searchInput);
        await user.paste('bar');

        const objectOption = await screen.findByTestId('explore_search_result-list-item');
        await user.click(objectOption);

        // Object ID rule type sample results render, cypher results are not visible
        expect(await screen.findByText('direct-object-result')).toBeInTheDocument();
        expect(await screen.findByText('expanded-object-result')).toBeInTheDocument();
        expect(screen.queryByText('direct-cypher-result')).not.toBeInTheDocument();
        expect(screen.queryByText('expanded-cypher-result')).not.toBeInTheDocument();

        // Switch back to Cypher rule type
        await user.click(await screen.findByLabelText('Rule Type'));
        await act(async () => {
            await user.click(await screen.findByRole('option', { name: /Cypher/ }));
        });

        // Cypher sample results are preserved and Object ID results are no longer visible
        expect(await screen.findByText('direct-cypher-result')).toBeInTheDocument();
        expect(await screen.findByText('expanded-cypher-result')).toBeInTheDocument();
        expect(screen.queryByText('direct-object-result')).not.toBeInTheDocument();
        expect(screen.queryByText('expanded-object-result')).not.toBeInTheDocument();

        // The cypher editor's contents are also preserved; the Run button is enabled
        // because the cypher query state was re-hydrated from the preserved seed
        expect(await screen.findByRole('button', { name: /Run/ })).toBeEnabled();
    });

    it('Explore URL Accounts for irregular characters in cypher query', async () => {
        vi.mocked(useParams).mockReturnValue({ zoneId: '', labelId: '1' });
        render(<RuleForm />);

        const seedTypeSelect = await screen.findByLabelText('Rule Type');

        await user.click(seedTypeSelect);

        const cypherOption = await screen.findByRole('option', { name: /Cypher/ });

        await user.click(cypherOption);

        const viewInExploreButton = screen.queryByRole('link', { name: /View in Explore/ });

        expect(viewInExploreButton).not.toBeInTheDocument();
        const textBoxes = screen.getAllByRole('textbox');
        const cypherTextBox = textBoxes.find((box) => box.className === 'flex-1');

        await user.click(cypherTextBox!);

        await user.paste('hello>world');

        const viewInExploreButtonAfterTyping = screen.queryByRole('link', { name: /View in Explore/ });

        expect(viewInExploreButtonAfterTyping).toHaveAttribute(
            'href',
            '/explore?searchType=cypher&exploreSearchTab=cypher&cypherSearch=aGVsbG8%2Bd29ybGQ%3D'
        );
    });

    it('calls handleError with ruleType when creating a rule fails', async () => {
        vi.mocked(useParams).mockReturnValue({ zoneId: '1', ruleId: undefined });

        server.use(
            rest.post('/api/v2/asset-group-tags/:tagId/selectors', (_, res, ctx) => {
                return res(
                    ctx.status(400),
                    ctx.json({
                        errors: [{ message: 'seeds are required' }],
                    })
                );
            })
        );

        render(<RuleForm />);

        const nameInput = await screen.findByRole('textbox', { name: 'Name' });
        await user.click(nameInput);
        await user.paste('test rule');

        // Submit without adding any seeds — should trigger the "seeds are required" path
        await user.click(await screen.findByRole('button', { name: /Create Rule/ }));

        await waitFor(() => {
            expect(handleErrorSpy).toHaveBeenCalledWith(
                expect.anything(),
                'creating',
                'rule',
                expect.any(Function),
                expect.objectContaining({ ruleType: expect.any(Number) })
            );
        });
    });
});
