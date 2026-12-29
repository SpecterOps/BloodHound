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
import { resolveThemeValue } from '../../tokenRows';
import { ColorSwatch, SwatchValues } from '../ColorSwatch';
import {
    colorPaletteClasses,
    colorSectionClasses,
    colorSectionDescriptionClasses,
    colorSectionHeadingClasses,
    colorSwatchClasses,
    colorSwatchListClasses,
    colorSwatchTokenClasses,
} from './ColorPalette.styles';

const { backgroundColor, borderColor, colors, textColor } = preset.theme.extend;
const colorEntries = Object.entries(colors).filter((entry): entry is [string, string] => typeof entry[1] === 'string');

/** Reads a preset value, such as `var(--primary)`, as the color it shows in one theme. */
const themeValue = (value: string, theme: 'light' | 'dark') => {
    const token = value.match(/^var\((--[\w-]+)\)$/)?.[1];
    return token ? resolveThemeValue(token, theme) : value;
};

type Swatch = {
    /** The class or JavaScript name a developer types, such as `bg-primary`. */
    name: string;
    value: string;
    /** Draw as text on the theme's surface, or on another color for inverse text. */
    text?: 'surface' | 'primary';
};

type Section = { title: string; description: string; swatches: Swatch[] };

const pick = (prefix: string, names: string[]): Swatch[] =>
    names.map((name) => ({ name: `${prefix}${name}`, value: colors[name as keyof typeof colors] as string }));

const sections: Section[] = [
    {
        title: 'Brand',
        description: 'Every name in this group also works with text- and border-.',
        swatches: pick('bg-', [
            'primary',
            'primary-variant',
            'secondary',
            'secondary-variant',
            'tertiary',
            'tertiary-variant',
            'bhe-main',
            'bhce-main',
            'brand-orange',
        ]),
    },
    {
        title: 'Text',
        description:
            'Shown on the base surface for each theme. text-inverse is shown on primary, where it is meant to be used.',
        swatches: [
            ...Object.entries(textColor).map(([name, value]) => ({
                name: `text-${name}`,
                value,
                text: name === 'inverse' ? ('primary' as const) : ('surface' as const),
            })),
            { name: 'text-link', value: colors.link, text: 'surface' as const },
            { name: 'text-link-hover', value: colors['link-hover'], text: 'surface' as const },
        ],
    },
    {
        title: 'Surfaces and elevation',
        description:
            'bg-surface matches bg-elevation-1, bg-surface-subtle matches bg-elevation-2 and bg-surface-hover matches bg-elevation-4. Pick the name that says what the color is for.',
        swatches: pick('bg-', [
            'surface',
            'surface-subtle',
            'surface-hover',
            'elevation-1',
            'elevation-2',
            'elevation-3',
            'elevation-4',
            'elevation-5',
        ]),
    },
    {
        title: 'Controls and borders',
        description: 'Some of these exist for one property only, so the class name is written out in full.',
        swatches: [
            { name: 'bg-interactive', value: colors.interactive },
            { name: 'border-control', value: borderColor.control },
            { name: 'border-panel', value: borderColor.panel },
            { name: 'border-input-disabled', value: borderColor['input-disabled'] },
            { name: 'bg-control-disabled', value: backgroundColor['control-disabled'] },
            { name: 'bg-border-control', value: backgroundColor['border-control'] },
        ],
    },
    {
        title: 'Status',
        description:
            'Fills go behind text-success, text-warning, text-info or text-error-strong. Borders use the brighter -main shade, which meets 3:1 for graphics.',
        swatches: [
            ...Object.entries(backgroundColor)
                .filter(([, value]) => value.startsWith('var(--status-'))
                .map(([name, value]) => ({ name: `bg-${name}`, value })),
            ...Object.entries(borderColor)
                .filter(([, value]) => value.startsWith('var(--status-'))
                .map(([name, value]) => ({ name: `border-${name}`, value })),
        ],
    },
    {
        title: 'Neutral scale',
        description: 'Follows the theme: neutral-50 is the lightest step in light mode and the darkest in dark mode.',
        swatches: colorEntries
            .filter(([name]) => /^neutral-\d{2,3}$/.test(name))
            .map(([name, value]) => ({ name: `bg-${name}`, value })),
    },
    {
        title: 'Fixed neutral shades',
        description:
            'These stay the same in both themes. Use them only when a color must not change with the theme, and pair them with dark: yourself, as Calendar does with hover:bg-neutral-light-3 dark:hover:bg-neutral-dark-5.',
        swatches: colorEntries
            .filter(([name]) => /^neutral-(light|dark)-\d$/.test(name))
            .map(([name, value]) => ({ name: `bg-${name}`, value })),
    },
    {
        title: 'Fixed common colors',
        description:
            'Utility classes for the common colors. Use these instead of the Tailwind defaults text-white and text-black.',
        swatches: pick('bg-', ['common-white', 'common-dark', 'common-black']),
    },
    {
        title: 'Charts',
        description: 'Series colors for charts. They are the same in both themes.',
        swatches: colorEntries
            .filter(([name]) => name.startsWith('chart-'))
            .map(([name, value]) => ({ name: `bg-${name}`, value })),
    },
    {
        title: 'Risk badges',
        description: 'The same in both themes. Each severity has a fill and a border.',
        swatches: [
            ...Object.entries(backgroundColor)
                .filter(([name]) => name.startsWith('risk-badge-'))
                .map(([name, value]) => ({ name: `bg-${name}`, value })),
            ...Object.entries(borderColor)
                .filter(([name]) => name.startsWith('risk-badge-'))
                .map(([name, value]) => ({ name: `border-${name}`, value })),
        ],
    },
    {
        title: 'Component utilities',
        description:
            'Registered in the preset for one component family. Prefer a shared name above unless you are working on that component.',
        swatches: colorEntries
            .filter(([name]) => name.startsWith('dropdown-') || name === 'icon')
            .map(([name, value]) => ({ name: `bg-${name}`, value })),
    },
    {
        title: 'JavaScript exports',
        description:
            'For code that needs a hex string rather than a class, such as a canvas or chart library. Import commonColors and riskColors from doodle-ui.',
        swatches: [
            ...Object.entries(common).map(([name, value]) => ({
                name: name.includes('-') ? `commonColors['${name}']` : `commonColors.${name}`,
                value,
            })),
            ...Object.entries(riskColors).map(([name, value]) => ({ name: `riskColors.${name}`, value })),
        ],
    },
];

const textBackground = (text: Swatch['text']) =>
    text && {
        light: themeValue(text === 'primary' ? colors.primary : colors.surface, 'light'),
        dark: themeValue(text === 'primary' ? colors.primary : colors.surface, 'dark'),
    };

const SwatchCard = ({ name, value, text }: Swatch) => {
    const light = themeValue(value, 'light');
    const dark = themeValue(value, 'dark');
    return (
        <li className={colorSwatchClasses}>
            <ColorSwatch light={light} dark={dark} textOn={textBackground(text)} size='lg' title={value} />
            <code className={colorSwatchTokenClasses}>{name}</code>
            <SwatchValues light={light} dark={dark} />
        </li>
    );
};

export type ColorPaletteProps = {
    /** Show only the sections with these titles, in their usual order. Shows every section when omitted. */
    sections?: string[];
};

/**
 * Every color utility the Doodle preset generates, grouped by role. A swatch split in two shows light mode on the
 * left and dark mode on the right.
 */
const ColorPalette = ({ sections: only }: ColorPaletteProps) => (
    <div className={colorPaletteClasses}>
        {sections
            .filter(({ title }) => !only || only.includes(title))
            .map(({ title, description, swatches }) => (
                <section key={title} className={colorSectionClasses} aria-labelledby={`palette-${title}`}>
                    <h3 id={`palette-${title}`} className={colorSectionHeadingClasses}>
                        {title}
                    </h3>
                    <p className={colorSectionDescriptionClasses}>{description}</p>
                    <ul className={colorSwatchListClasses}>
                        {swatches.map((swatch) => (
                            <SwatchCard key={swatch.name} {...swatch} />
                        ))}
                    </ul>
                </section>
            ))}
    </div>
);

export { ColorPalette };
