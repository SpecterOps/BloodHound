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
import { common, riskColors } from '../../../tailwind/colors';
import preset from '../../../tailwind/preset';
import {
    colorPaletteClasses,
    colorSectionClasses,
    colorSectionHeadingClasses,
    colorSwatchClasses,
    colorSwatchListClasses,
    colorSwatchPreviewClasses,
    colorSwatchTokenClasses,
    colorSwatchValueClasses,
} from './ColorPalette.styles';

const { backgroundColor, colors, textColor } = preset.theme.extend;
const utilityColors = Object.entries(colors).filter((entry): entry is [string, string] => typeof entry[1] === 'string');

type SwatchGroup = { colors: [string, string][]; usage: string };

const sections: (SwatchGroup & { title: string })[] = [
    {
        title: 'Brand',
        colors: [
            ['primary', colors.primary],
            ['primary-variant', colors['primary-variant']],
            ['secondary', colors.secondary],
            ['secondary-variant', colors['secondary-variant']],
            ['tertiary', colors.tertiary],
            ['tertiary-variant', colors['tertiary-variant']],
            ['bhe-main', colors['bhe-main']],
            ['bhce-main', colors['bhce-main']],
            ['brand-orange', colors['brand-orange']],
        ],
        usage: 'bg-',
    },
    { title: 'Text', colors: Object.entries({ ...textColor, disabled: colors.disabled }), usage: 'text-' },
    {
        title: 'Surfaces and controls',
        colors: [
            ['surface', colors.surface],
            ['surface-subtle', colors['surface-subtle']],
            ['surface-hover', colors['surface-hover']],
            ['interactive', colors.interactive],
            ['common-white', colors['common-white']],
            ['common-dark', colors['common-dark']],
            ['common-black', colors['common-black']],
        ],
        usage: 'bg-',
    },
    { title: 'Neutral scale', colors: utilityColors.filter(([name]) => /^neutral-\d{2,3}$/.test(name)), usage: 'bg-' },
    { title: 'Elevations', colors: utilityColors.filter(([name]) => name.startsWith('elevation-')), usage: 'bg-' },
    {
        title: 'Status backgrounds',
        colors: [
            ['error-fill', backgroundColor['error-fill']],
            ['success-fill', backgroundColor['success-fill']],
            ['warning-fill', backgroundColor['warning-fill']],
            ['info-fill', backgroundColor['info-fill']],
            ['indeterminate-fill', backgroundColor['indeterminate-fill']],
        ],
        usage: 'bg-',
    },
    { title: 'Charts', colors: utilityColors.filter(([name]) => name.startsWith('chart-')), usage: 'bg-' },
    { title: 'Common colors', colors: Object.entries(common), usage: 'commonColors.' },
    { title: 'Risk colors', colors: Object.entries(riskColors), usage: 'riskColors.' },
];

const ColorSwatches = ({ colors, usage }: SwatchGroup) => (
    <ul className={colorSwatchListClasses}>
        {colors.map(([name, value]) => (
            <li key={name} className={colorSwatchClasses}>
                <div
                    aria-hidden='true'
                    className={colorSwatchPreviewClasses}
                    style={usage === 'text-' ? { color: value } : { backgroundColor: value }}>
                    {usage === 'text-' ? 'Aa' : null}
                </div>
                <code className={colorSwatchTokenClasses}>
                    {usage === 'commonColors.' && name.includes('-') ? `commonColors['${name}']` : usage + name}
                </code>
                <code className={colorSwatchValueClasses}>{value}</code>
            </li>
        ))}
    </ul>
);

const ColorPalette = () => (
    <div className={colorPaletteClasses}>
        {sections.map(({ title, colors, usage }) => (
            <section key={title} className={colorSectionClasses}>
                <h2 className={colorSectionHeadingClasses}>{title}</h2>
                <ColorSwatches colors={colors} usage={usage} />
            </section>
        ))}
    </div>
);

export { ColorPalette };
