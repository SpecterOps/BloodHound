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
import { buildTokenRows, tokenRows } from './tokenRows';

describe('tokenRows', () => {
    it('resolves every var() reference to a token that exists', () => {
        // A value that is still a bare var() means it points at a token that was renamed or deleted.
        const broken = tokenRows.filter((row) => /^var\(/.test(row.light) || /^var\(/.test(row.dark));
        expect(broken.map((row) => row.token)).toEqual([]);
    });

    it('follows var() chains and names the palette shade', () => {
        expect(tokenRows.find((row) => row.token === '--card-border')).toMatchObject({
            light: '#DADEE1',
            dark: '#363636',
            darkReference: 'var(--neutral-900)',
            lightPalette: 'palette.neutral.light[300]',
            darkPalette: 'palette.neutral.dark[900]',
            utilities: ['border-panel'],
        });
    });

    it('uses the light definition in dark mode when dark mode does not override a token', () => {
        // --input-border-disabled is only defined in the light block, as var(--neutral-900).
        expect(tokenRows.find((row) => row.token === '--input-border-disabled')).toMatchObject({
            light: '#848C91',
            dark: '#363636',
            lightReference: 'var(--neutral-900)',
            darkReference: 'var(--neutral-900)',
        });
    });

    it('lists utilities from the preset and the components that use the token or its utilities', () => {
        const rows = buildTokenRows({
            light: { '--brand': '#111111', '--private': '#222222' },
            dark: {},
            utilitySections: { textColor: { brand: 'var(--brand)' } },
            componentSources: {
                '../components/Title/Title.styles.ts': "'text-brand'",
                '../components/Chip/Chip.styles.ts': "'bg-[var(--private)] text-brand-muted'",
            },
        });

        expect(rows).toMatchObject([
            { token: '--brand', utilities: ['text-brand'], components: ['Title'] },
            { token: '--private', components: ['Chip'] },
        ]);
        expect(rows[1].utilities).toBeUndefined();
    });
});
