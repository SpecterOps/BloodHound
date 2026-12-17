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

import {
    communityExtensions,
    communityIntegrations,
    developmentExtensions,
    enterpriseExtensions,
    enterpriseIntegrations,
} from './marketplaceCatalog';

describe('Marketplace catalog', () => {
    const catalog = [
        ...enterpriseExtensions,
        ...communityExtensions,
        ...enterpriseIntegrations,
        ...communityIntegrations,
        ...developmentExtensions,
    ];

    it('contains complete, uniquely identified CE records', () => {
        expect(enterpriseExtensions).toHaveLength(9);
        expect(communityExtensions).toHaveLength(34);
        expect(enterpriseIntegrations).toHaveLength(11);
        expect(communityIntegrations).toHaveLength(3);
        expect(developmentExtensions).toHaveLength(11);
        expect(
            new Set(catalog.map(({ name, publisher, availability }) => `${name}:${publisher}:${availability}`)).size
        ).toBe(catalog.length);

        for (const item of catalog) {
            expect(item).toEqual(
                expect.objectContaining({
                    author: expect.any(String),
                    availability: expect.stringMatching(/^(general|early-access|coming-soon)$/),
                    description: expect.any(String),
                    href: expect.stringMatching(/^https:\/\//),
                    logoPath: expect.stringMatching(/^\/img\/.+\.(png|svg)$/),
                    name: expect.any(String),
                    publisher: expect.stringMatching(/^(specterops|community|partner)$/),
                })
            );
        }
    });

    it('uses the BHE signup for prerelease extensions and GitHub for community listings', () => {
        const betaExtensions = enterpriseExtensions.filter(({ availability }) => availability === 'early-access');
        expect(betaExtensions).toHaveLength(5);
        expect(betaExtensions).toEqual(
            expect.arrayContaining([
                expect.objectContaining({ name: 'Microsoft Entra Agent ID', badge: 'Beta' }),
                expect.objectContaining({ name: 'HashiCorp Vault', badge: 'Beta' }),
                expect.objectContaining({ name: 'AS/400', badge: 'Beta' }),
                expect.objectContaining({ name: 'PingOne', badge: 'Beta' }),
                expect.objectContaining({ name: 'Snowflake', badge: 'Beta' }),
            ])
        );
        expect(enterpriseIntegrations.filter(({ publisher }) => publisher === 'partner')).toHaveLength(4);
        expect(enterpriseIntegrations.every(({ availability }) => availability === 'general')).toBe(true);
        expect(new Set(developmentExtensions.map(({ name }) => name))).toEqual(
            new Set([
                'AWS Bedrock',
                'Entra Domain Services',
                'Azure DevOps',
                'Teleport',
                'GitLab',
                'Microsoft Intune',
                'M365',
                'Ping Federate',
                'OpenAI',
                'CyberArk',
                'ServiceNow',
            ])
        );
        for (const extension of developmentExtensions) {
            expect(extension).toMatchObject({
                publisher: 'specterops',
                availability: 'coming-soon',
                badge: 'Under development',
                badgeColor: 'orange',
            });
        }
        expect(new Set([...betaExtensions, ...developmentExtensions].map(({ href }) => href))).toEqual(
            new Set(['https://specterops.io/bhe-beta-access/'])
        );

        for (const item of [...communityExtensions, ...communityIntegrations]) {
            expect(`${item.name} ${item.description}`).not.toMatch(/BloodHound Enterprise|upgrade your license/i);
            expect(item.href).not.toContain('/integrations/');
            expect(item.href).toMatch(/^https:\/\/github\.com\//);
            expect(item.availability).toBe('general');
        }
    });
});
