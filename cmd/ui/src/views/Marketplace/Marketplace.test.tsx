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
import { render, screen, within } from 'src/test-utils';
import Marketplace from './Marketplace';
import { COMMUNITY_EXTENSIONS_DISCLAIMER } from './marketplaceCatalog';

describe('Marketplace', () => {
    it('renders the CE catalog, outbound links, and complete community disclaimer', () => {
        render(<Marketplace />);

        expect(screen.getByRole('heading', { name: 'Marketplace' })).toBeInTheDocument();
        const enterpriseExtensionsRegion = screen.getByRole('region', { name: 'OpenGraph Enterprise Extensions' });
        const extensionsRegion = screen.getByRole('region', { name: 'Community Extensions' });
        const enterpriseIntegrationsRegion = screen.getByRole('region', { name: 'Enterprise Integrations' });
        const communityIntegrationsRegion = screen.getByRole('region', { name: 'Community Integrations' });
        const developmentExtensionsRegion = screen.getByRole('region', {
            name: 'OpenGraph Enterprise Extensions in Development',
        });
        expect(enterpriseExtensionsRegion).toHaveTextContent('· 9 items');
        expect(enterpriseExtensionsRegion).toHaveTextContent(
            'SpecterOps-authored OpenGraph extensions for additional identity and infrastructure platforms.'
        );
        expect(extensionsRegion).toHaveTextContent('· 34 items');
        expect(enterpriseIntegrationsRegion).toHaveTextContent('· 11 items');
        expect(communityIntegrationsRegion).toHaveTextContent('· 3 items');
        expect(developmentExtensionsRegion).toHaveTextContent('· 11 items');
        expect(
            [...document.querySelectorAll('section[aria-label]')].map((section) => section.getAttribute('aria-label'))
        ).toEqual([
            'Community Extensions',
            'Community Integrations',
            'OpenGraph Enterprise Extensions',
            'OpenGraph Enterprise Extensions in Development',
            'Enterprise Integrations',
        ]);
        expect(screen.getAllByRole('article')).toHaveLength(68);
        expect(screen.getAllByText('Enterprise Extension')).toHaveLength(20);
        expect(screen.getAllByText('Community Extension')).toHaveLength(34);
        expect(screen.getAllByText('Enterprise Integration')).toHaveLength(11);
        expect(screen.getAllByText('Community Integration')).toHaveLength(3);
        expect(within(developmentExtensionsRegion).getAllByText('Under development')).toHaveLength(11);
        expect(within(developmentExtensionsRegion).getAllByText('Enterprise Extension')).toHaveLength(11);
        expect(developmentExtensionsRegion).toHaveTextContent(
            'Explore OpenGraph extensions in active development. Roadmap items and availability are subject to change.'
        );
        expect(screen.getByLabelText('Community Extensions disclaimer')).toHaveTextContent(
            COMMUNITY_EXTENSIONS_DISCLAIMER
        );

        const onePasswordCard = screen.getByRole('article', { name: '1Password' });
        expect(within(onePasswordCard).getByText('SpecterOps')).toBeInTheDocument();
        expect(within(onePasswordCard).getByTestId('product-logo')).toHaveAttribute(
            'src',
            '/img/product-logos/community-1password.png'
        );
        const onePasswordLink = within(onePasswordCard).getByRole('link', { name: /View on GitHub 1Password/ });
        expect(onePasswordLink).toHaveAttribute('href', 'https://github.com/SpecterOps/1PassHound');
        expect(onePasswordLink).toHaveAttribute('target', '_blank');
        expect(onePasswordLink).toHaveAttribute('rel', 'noopener noreferrer');

        const teleportCard = screen.getByRole('article', { name: 'Teleport' });
        const developmentCta = within(teleportCard).getByRole('link', { name: /Sign up to learn more Teleport/ });
        expect(developmentCta).toHaveAttribute('href', 'https://specterops.io/bhe-beta-access/');
        expect(developmentCta).toHaveAttribute('target', '_blank');
        expect(developmentCta).toHaveAttribute('rel', 'noopener noreferrer');

        const awsCard = screen.getByRole('article', { name: 'AWS' });
        expect(within(awsCard).queryByText('Beta')).not.toBeInTheDocument();
        expect(within(awsCard).getByRole('link', { name: /Learn More AWS/ })).toHaveAttribute(
            'href',
            'https://bloodhound.specterops.io/openhound/collectors/aws/overview'
        );
        expect(within(awsCard).getByTestId('product-logo')).toHaveAttribute('src', '/img/product-logos/aws.svg');

        const enterpriseNote = screen.getByRole('note', { name: 'BloodHound Enterprise extension capabilities' });
        expect(enterpriseNote).toHaveTextContent('Unlock automated analysis with BloodHound Enterprise');
        expect(enterpriseNote).toHaveTextContent(
            'Generally available extensions can be used in BloodHound Community Edition with manual collection and data maintenance. Beta access is available through BloodHound Enterprise.'
        );
        const enterpriseLink = within(enterpriseNote).getByRole('link', {
            name: /Learn More About BloodHound Enterprise/,
        });
        expect(enterpriseLink).toHaveAttribute('href', 'https://specterops.io/get-a-demo/');
        expect(enterpriseLink).toHaveAttribute('target', '_blank');
        expect(enterpriseLink).toHaveAttribute('rel', 'noopener noreferrer');

        const integrationNote = screen.getByRole('note', {
            name: 'BloodHound Enterprise integration capabilities',
        });
        expect(integrationNote).toHaveTextContent('Connect your security ecosystem with BloodHound Enterprise');
        expect(integrationNote).toHaveTextContent(
            'Enterprise Integrations are listed here for discovery. They connect BloodHound Enterprise with supported security, automation, and IT operations platforms and are not available in BloodHound Community Edition.'
        );
        expect(
            within(integrationNote).getByRole('link', { name: /Learn More About BloodHound Enterprise/ })
        ).toHaveAttribute('href', 'https://specterops.io/get-a-demo/');

        const mcpCard = screen.getByRole('article', { name: 'BloodHound MCP' });
        expect(within(mcpCard).getByText('mwnickerson')).toBeInTheDocument();
        expect(within(mcpCard).getByRole('link', { name: /Learn More BloodHound MCP/ })).toHaveAttribute(
            'href',
            'https://github.com/mwnickerson/bloodhound_mcp'
        );

        const cliCard = screen.getByRole('article', { name: 'BloodHound CLI' });
        expect(within(cliCard).getByRole('link', { name: /Learn More BloodHound CLI/ })).toHaveAttribute(
            'href',
            'https://github.com/SpecterOps/bloodhound-cli'
        );
        expect(screen.queryByText(/upgrade your license/i)).not.toBeInTheDocument();
    });

    it('searches by item content and filters by type, publisher, and availability', async () => {
        const user = userEvent.setup();
        render(<Marketplace />);

        const search = screen.getByRole('searchbox', { name: 'Search Marketplace' });
        const typeFilter = screen.getByRole('combobox', { name: 'Filter Marketplace items by type' });
        const publisherFilter = screen.getByRole('combobox', { name: 'Filter Marketplace items by publisher' });
        const availabilityFilter = screen.getByRole('combobox', {
            name: 'Filter Marketplace items by availability',
        });
        expect(typeFilter).toHaveTextContent('All types');
        expect(publisherFilter).toHaveTextContent('All publishers');
        expect(availabilityFilter).toHaveTextContent('All availability');

        await user.type(search, 'terminal companion');
        expect(screen.getByRole('article', { name: 'CypherHound' })).toBeInTheDocument();
        expect(screen.getAllByRole('article')).toHaveLength(1);
        expect(screen.queryByRole('region', { name: 'Community Extensions' })).not.toBeInTheDocument();

        await user.clear(search);
        await user.click(typeFilter);
        await user.click(screen.getByRole('option', { name: 'OG Extensions' }));
        expect(screen.getByRole('region', { name: 'Community Extensions' })).toBeInTheDocument();
        expect(screen.queryByRole('region', { name: 'Enterprise Integrations' })).not.toBeInTheDocument();
        expect(screen.queryByRole('region', { name: 'Community Integrations' })).not.toBeInTheDocument();

        await user.click(publisherFilter);
        await user.click(screen.getByRole('option', { name: 'SpecterOps' }));
        expect(screen.getAllByRole('article')).toHaveLength(24);
        expect(screen.getByRole('article', { name: 'MSSQL' })).toBeInTheDocument();

        await user.click(availabilityFilter);
        await user.click(screen.getByRole('option', { name: 'Early Access' }));
        const betaCards = screen.getAllByRole('article');
        expect(betaCards.map((card) => card.getAttribute('aria-label'))).toEqual([
            'AS/400',
            'HashiCorp Vault',
            'Microsoft Entra Agent ID',
            'PingOne',
            'Snowflake',
        ]);
        for (const betaCard of betaCards) {
            const card = within(betaCard);
            expect(card.getByText('Beta')).toBeInTheDocument();
            expect(card.getByRole('link', { name: /Sign up to learn more/ })).toHaveAttribute(
                'href',
                'https://specterops.io/bhe-beta-access/'
            );
        }

        await user.click(availabilityFilter);
        await user.click(screen.getByRole('option', { name: 'Generally Available' }));
        expect(screen.getByRole('article', { name: 'AWS' })).toBeInTheDocument();

        await user.click(availabilityFilter);
        await user.click(screen.getByRole('option', { name: 'Coming Soon' }));
        expect(screen.getAllByRole('article')).toHaveLength(11);
        expect(
            screen.getByRole('region', { name: 'OpenGraph Enterprise Extensions in Development' })
        ).toBeInTheDocument();
        expect(screen.getByRole('article', { name: 'Teleport' })).toBeInTheDocument();

        await user.click(typeFilter);
        await user.click(screen.getByRole('option', { name: 'Integrations' }));
        expect(screen.getByRole('status')).toHaveTextContent('No Marketplace items match your search and filters.');
        expect(screen.queryByLabelText('Community Extensions disclaimer')).not.toBeInTheDocument();

        await user.click(availabilityFilter);
        await user.click(screen.getByRole('option', { name: 'All availability' }));
        await user.click(publisherFilter);
        await user.click(screen.getByRole('option', { name: 'All publishers' }));
        expect(screen.getByRole('region', { name: 'Enterprise Integrations' })).toHaveTextContent('· 11 items');
        expect(screen.getByRole('region', { name: 'Community Integrations' })).toHaveTextContent('· 3 items');
        expect(screen.getAllByRole('article')).toHaveLength(14);

        await user.click(publisherFilter);
        await user.click(screen.getByRole('option', { name: 'Integration Partners' }));
        expect(screen.getAllByRole('article')).toHaveLength(4);
        expect(screen.getByRole('article', { name: 'Tines' })).toBeInTheDocument();
        expect(screen.queryByRole('region', { name: 'Community Integrations' })).not.toBeInTheDocument();
    });
});
