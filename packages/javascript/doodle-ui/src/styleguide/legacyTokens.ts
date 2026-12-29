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
import { resolveThemeValue } from './tokenRows';

/** A color for each theme. */
export type ThemePair = { light: string; dark: string };

export type LegacyGroup =
    | 'Utility class'
    | 'Theme variable'
    | 'Component variable'
    | 'Never generated CSS'
    | 'Kept name, new color';

/**
 * A color name that BED-11018 removed. `before` holds the hex it resolved to before the removal. Those values are
 * written out because the definitions are gone; they were read from the plugin and preset at the parent of commit
 * c978b1b974a.
 */
export type LegacyToken = {
    legacy: string;
    group: LegacyGroup;
    /** What to write instead. Empty when the name was removed with nothing to replace it. */
    replacement: string;
    /**
     * What the replacement reads, used to draw the "after" swatch from the current tokens: a CSS variable such as
     * `--surface`, a fixed color, or one of those per theme.
     */
    target?: string | ThemePair;
    before: ThemePair;
    note?: string;
};

export type LegacyResult = 'same' | 'changed' | 'removed' | 'new';

export type LegacyRow = LegacyToken & { after?: ThemePair; result: LegacyResult };

const pair = (light: string, dark = light): ThemePair => ({ light, dark });
const none = pair('');

/** Resolves a target to a color per theme, using `resolveValue` for CSS variables. */
const resolveTarget = (
    target: string | ThemePair,
    resolveValue: (token: string, theme: 'light' | 'dark') => string
): ThemePair => {
    const { light, dark } = typeof target === 'string' ? pair(target) : target;
    const read = (value: string, theme: 'light' | 'dark') =>
        value.startsWith('--') ? resolveValue(value, theme) : value;
    return { light: read(light, 'light'), dark: read(dark, 'dark') };
};

const sameColor = (a: string, b: string) => a.toUpperCase() === b.toUpperCase();

/** Adds the current "after" colors to each legacy token and says whether the color changed. */
export const buildLegacyRows = (
    tokens: LegacyToken[],
    resolveValue: (token: string, theme: 'light' | 'dark') => string
): LegacyRow[] =>
    tokens.map((token) => {
        if (!token.target) return { ...token, result: 'removed' };
        const after = resolveTarget(token.target, resolveValue);
        if (!token.before.light && !token.before.dark) return { ...token, after, result: 'new' };
        const unchanged = sameColor(token.before.light, after.light) && sameColor(token.before.dark, after.dark);
        return { ...token, after, result: unchanged ? 'same' : 'changed' };
    });

export type Consolidation = { target: string; after: ThemePair; legacy: string[] };

/** Groups rows by the CSS variable that replaced them, largest group first. */
export const groupByTarget = (rows: LegacyRow[]): Consolidation[] => {
    const groups = new Map<string, Consolidation>();
    for (const row of rows) {
        if (typeof row.target !== 'string' || !row.target.startsWith('--') || !row.after) continue;
        const group = groups.get(row.target) ?? { target: row.target, after: row.after, legacy: [] };
        groups.set(row.target, { ...group, legacy: [...group.legacy, row.legacy] });
    }
    return [...groups.values()].sort((a, b) => b.legacy.length - a.legacy.length);
};

const utility = (
    legacy: string,
    replacement: string,
    target: LegacyToken['target'],
    before: ThemePair,
    note?: string
) => ({ legacy, group: 'Utility class', replacement, target, before, note }) satisfies LegacyToken;

const themeVariable = (
    legacy: string,
    replacement: string,
    target: LegacyToken['target'],
    before: ThemePair,
    note?: string
) => ({ legacy, group: 'Theme variable', replacement, target, before, note }) satisfies LegacyToken;

const componentVariable = (
    legacy: string,
    replacement: string,
    target: LegacyToken['target'],
    before: ThemePair,
    note?: string
) => ({ legacy, group: 'Component variable', replacement, target, before, note }) satisfies LegacyToken;

const unused = 'No component read this variable, so removing it changed nothing on screen.';

const badgeColors = ['primary', 'secondary', 'grey', 'red', 'orange', 'green', 'blue'] as const;
const badgeBefore: Record<(typeof badgeColors)[number], { surface: ThemePair; accent: ThemePair }> = {
    primary: { surface: pair('#A1A0FF', '#605DF7'), accent: pair('#2C2677', '#A1A0FF') },
    secondary: { surface: pair('#66A3FF', '#1569E7'), accent: pair('#4A3BD7', '#66A3FF') },
    grey: { surface: pair('#E3E7EA', '#272727'), accent: pair('#CACFD3', '#2E2E2E') },
    red: { surface: pair('#EF9A9A', '#D32F2F'), accent: pair('#B44641', '#EF9A9A') },
    orange: { surface: pair('#FFCC80', '#C15012'), accent: pair('#E65100', '#FFCC80') },
    green: { surface: pair('#A5D6A7', '#2E7D32'), accent: pair('#43A047', '#A5D6A7') },
    blue: { surface: pair('#81D4FA', '#0277BD'), accent: pair('#0288D1', '#81D4FA') },
};

export const legacyTokens: LegacyToken[] = [
    // Utility classes generated by the preset, plus Tailwind defaults the app replaced with Doodle names.
    utility(
        'bg-neutral-1',
        'bg-surface',
        '--surface',
        pair('#FFFFFF', '#121212'),
        'Or bg-elevation-1. For a bordered card, use the panel class.'
    ),
    utility('bg-neutral-2', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222'), 'Or bg-elevation-2.'),
    utility('bg-neutral-3', 'bg-elevation-3', '--elevation-3', pair('#E3E7EA', '#272727')),
    utility(
        'bg-neutral-4',
        'bg-elevation-4',
        '--elevation-4',
        pair('#DADEE1', '#2C2C2C'),
        'Use bg-surface-hover for a hover state. It is the same color.'
    ),
    utility('bg-neutral-5', 'bg-elevation-5', '--elevation-5', pair('#CACFD3', '#2E2E2E')),
    utility(
        'border-neutral-3',
        'border-elevation-3',
        '--elevation-3',
        pair('#E3E7EA', '#272727'),
        'Every border-, divide- and ring- neutral-N class maps to elevation-N the same way.'
    ),
    utility(
        'text-neutral-1',
        'text-inverse',
        '--text-inverse',
        pair('#FFFFFF', '#121212'),
        'For text on a primary or other strong fill.'
    ),
    utility(
        'text-light',
        'text-muted',
        '--text-muted',
        pair('#505050', '#CDCDCD'),
        'text-muted already existed and read the same variable.'
    ),
    utility(
        'text-contrast',
        'text-main',
        '--text-main',
        pair('#121212', '#FFFFFF'),
        'Despite the name, it was the default text color. bg-contrast and border-contrast are gone too.'
    ),
    utility(
        'border-border-control',
        'border-control',
        '--border-control',
        pair('#616161', '#515151'),
        'bg-border-control still exists.'
    ),
    utility('text-icon-disabled', 'text-disabled', '--disabled', pair('#616161', '#A6A6A6')),
    utility(
        'bg-status-error-fill',
        'bg-error-fill',
        '--status-error-fill',
        pair('#FEEBEE', '#5F2120'),
        'Likewise bg-success-fill, bg-warning-fill, bg-info-fill and bg-indeterminate-fill.'
    ),
    utility(
        'text-status-error-text',
        'text-error-strong',
        '--status-error-text',
        pair('#5F2120', '#FECDD2'),
        'For a label on bg-error-fill.'
    ),
    utility(
        'text-status-success-text',
        'text-success',
        '--status-success-text',
        pair('#1E4620', '#C8E6C9'),
        'Likewise text-warning and text-info.'
    ),
    utility(
        'text-status-error-main',
        'text-error',
        '--status-error-main',
        pair('#B44641', '#EF9A9A'),
        'For error text on a regular surface, such as form validation.'
    ),
    utility(
        'text-status-warning-main',
        'text-warning-icon',
        '--status-warning-main',
        pair('#E65100', '#FF9800'),
        'For icons. Likewise text-error-icon, text-success-icon and text-info-icon.'
    ),
    utility(
        'border-status-error-main',
        'border-error',
        '--status-error-main',
        pair('#B44641', '#EF9A9A'),
        'Likewise border-success and border-warning. There is no border-info.'
    ),
    utility(
        'text-white',
        'text-common-white',
        '--common-white',
        pair('#FFFFFF'),
        'Tailwind default. Doodle names fixed colors common-*.'
    ),
    utility(
        'text-black',
        'text-common-black',
        '--common-black',
        pair('#000000'),
        'Tailwind default. Same for bg-black and border-black.'
    ),

    // Classes that matched nothing in the preset, so Tailwind generated no CSS for them.
    {
        legacy: 'text-text-main',
        group: 'Never generated CSS',
        replacement: 'text-main',
        target: '--text-main',
        before: none,
        note: 'A doubled prefix. The element inherited its color instead.',
    },
    {
        legacy: 'text-text-muted',
        group: 'Never generated CSS',
        replacement: 'text-muted',
        target: '--text-muted',
        before: none,
        note: 'A doubled prefix.',
    },
    {
        legacy: 'text-muted-foreground',
        group: 'Never generated CSS',
        replacement: 'text-muted',
        target: '--text-muted',
        before: none,
        note: 'A shadcn/ui name. Table headers and captions now get the muted color they were meant to have.',
    },
    {
        legacy: 'text-popover-foreground',
        group: 'Never generated CSS',
        replacement: '',
        before: none,
        note: 'A shadcn/ui name. Removed from Tooltip, which already sets text-main.',
    },
    {
        legacy: 'ring-offset-background',
        group: 'Never generated CSS',
        replacement: '',
        before: none,
        note: 'A shadcn/ui name. Removed from Checkbox.',
    },

    // Variables that kept their name, but whose color changed.
    {
        legacy: '--link-main',
        group: 'Kept name, new color',
        replacement: 'text-link',
        target: '--link-main',
        before: pair('#3729BB', '#8D8BF8'),
        note: 'Links now use --secondary at rest. Link was restyled in the same change: no underline until hover, focus or press.',
    },
    {
        legacy: '--link-hover',
        group: 'Kept name, new color',
        replacement: 'text-link-hover',
        target: '--link-hover',
        before: pair('#3729BB', '#4E95FF'),
        note: 'The dark-mode hover color is now --primary.',
    },
    {
        legacy: '--details-accordion-accent-fill',
        group: 'Kept name, new color',
        replacement: '--details-accordion-accent-fill',
        target: '--details-accordion-accent-fill',
        before: pair('#E0E0E0'),
        note: 'Dark mode now uses --surface-subtle instead of the light gray.',
    },
    {
        legacy: '--select-trigger-placeholder-text',
        group: 'Kept name, new color',
        replacement: '--select-trigger-placeholder-text',
        target: '--select-trigger-placeholder-text',
        before: pair('#CACFD3', '#868686'),
        note: 'The light-mode value now matches --form-placeholder-text.',
    },

    // Theme-level CSS variables.
    themeVariable('--neutral-1', 'var(--surface)', '--surface', pair('#FFFFFF', '#121212'), 'Or var(--elevation-1).'),
    themeVariable(
        '--neutral-2',
        'var(--surface-subtle)',
        '--surface-subtle',
        pair('#F4F4F4', '#222222'),
        'Or var(--elevation-2).'
    ),
    themeVariable('--neutral-3', 'var(--elevation-3)', '--elevation-3', pair('#E3E7EA', '#272727')),
    themeVariable('--neutral-4', 'var(--elevation-4)', '--elevation-4', pair('#DADEE1', '#2C2C2C')),
    themeVariable('--neutral-5', 'var(--elevation-5)', '--elevation-5', pair('#CACFD3', '#2E2E2E')),
    ...([1, 2, 3, 4, 5] as const).map((level) =>
        themeVariable(
            `--neutral-light-${level}`,
            `theme('colors.neutral-light-${level}')`,
            ['#FFFFFF', '#F4F4F4', '#E3E7EA', '#DADEE1', '#CACFD3'][level - 1],
            pair(['#FFFFFF', '#F4F4F4', '#E3E7EA', '#DADEE1', '#CACFD3'][level - 1]),
            'The bg-neutral-light-N classes still exist. They now compile to a fixed hex instead of a variable.'
        )
    ),
    ...([1, 2, 3, 4, 5] as const).map((level) =>
        themeVariable(
            `--neutral-dark-${level}`,
            `theme('colors.neutral-dark-${level}')`,
            ['#121212', '#222222', '#272727', '#2C2C2C', '#2E2E2E'][level - 1],
            pair(['#121212', '#222222', '#272727', '#2C2C2C', '#2E2E2E'][level - 1]),
            'The bg-neutral-dark-N classes still exist. They now compile to a fixed hex instead of a variable.'
        )
    ),
    themeVariable('--contrast', 'var(--text-main)', '--text-main', pair('#121212', '#FFFFFF')),
    themeVariable(
        '--text-contrast',
        'var(--text-inverse)',
        '--text-inverse',
        pair('#FFFFFF', '#121212'),
        'Renamed. text-inverse is the same class as before.'
    ),
    themeVariable('--text-light', 'var(--text-muted)', '--text-muted', pair('#505050', '#CDCDCD'), 'Renamed.'),
    themeVariable(
        '--input-placeholder-text',
        'text-form-placeholder',
        '--form-placeholder-text',
        pair('#6D6D6D', '#868686'),
        'Renamed to --form-placeholder-text and given a utility.'
    ),
    themeVariable('--icon-disabled', 'text-disabled', '--disabled', pair('#616161', '#A6A6A6')),
    themeVariable('--elevation-0', '', undefined, pair('#FFFFFF'), unused),

    // Component variables. Most became a shared utility, because their values already matched one.
    componentVariable('--accordion-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    ...badgeColors.flatMap((color) => [
        componentVariable(
            `--badge-${color}-surface`,
            `--badge-${color}-fill`,
            `--badge-${color}-fill`,
            badgeBefore[color].surface,
            'Renamed to match the Badge fill variant.'
        ),
        componentVariable(
            `--badge-${color}-accent`,
            `--badge-${color}-outline`,
            `--badge-${color}-outline`,
            badgeBefore[color].accent,
            'Renamed to match the Badge outline variant.'
        ),
    ]),
    componentVariable(
        '--badge-error-surface',
        '--badge-error-fill',
        '--badge-error-fill',
        pair('#B44641', '#5F2120'),
        'Renamed. Likewise --badge-warning-fill and --badge-success-fill.'
    ),
    componentVariable('--breadcrumb-page-text', 'text-primary', '--primary', pair('#2C2677', '#A1A0FF')),
    componentVariable('--breadcrumb-text', '', undefined, pair('inherit', '#FFFFFF'), unused),
    componentVariable('--button-disabled-text', 'text-disabled', '--disabled', pair('#616161', '#A6A6A6')),
    componentVariable('--button-highlight-text', 'text-inverse', '--text-inverse', pair('#FFFFFF', '#121212')),
    componentVariable('--button-primary-text', 'text-inverse', '--text-inverse', pair('#FFFFFF', '#121212')),
    componentVariable(
        '--button-primary-active-fill',
        'bg-primary-variant',
        '--primary-variant',
        pair('#0D0A30', '#8D8BF8')
    ),
    componentVariable('--button-secondary-text', 'text-main', '--text-main', pair('#121212', '#FFFFFF')),
    componentVariable('--button-secondary-active-fill', 'bg-elevation-5', '--elevation-5', pair('#CACFD3', '#2E2E2E')),
    componentVariable('--button-transparent-border', 'border-elevation-5', '--elevation-5', pair('#CACFD3', '#2E2E2E')),
    componentVariable('--checkbox-border', 'border-control', '--border-control', pair('#616161', '#515151')),
    componentVariable('--checkbox-check', 'text-inverse', '--text-inverse', pair('#FFFFFF', '#121212')),
    componentVariable('--checkbox-disabled-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--checkbox-focus-ring', 'ring-interactive', '--interactive', pair('#4A3BD7', '#A1A0FF')),
    componentVariable('--checkbox-hover', 'border-secondary, bg-secondary', '--secondary', pair('#4A3BD7', '#66A3FF')),
    componentVariable('--combo-badge-fill', 'bg-elevation-5', '--elevation-5', pair('#CACFD3', '#2E2E2E')),
    componentVariable(
        '--combo-badge-text',
        'text-primary dark:text-common-white',
        { light: '--primary', dark: '--common-white' },
        pair('#2C2677', '#FFFFFF')
    ),
    componentVariable('--data-table-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222'), unused),
    componentVariable(
        '--data-table-header-fill',
        'bg-surface-subtle',
        '--surface-subtle',
        pair('#F4F4F4', '#222222'),
        unused
    ),
    componentVariable(
        '--data-table-row-even-fill',
        'bg-elevation-3',
        '--elevation-3',
        pair('#E3E7EA', '#272727'),
        'Used by the striped FieldsContainer rows.'
    ),
    componentVariable('--data-table-row-odd-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--data-table-row-hover-fill', 'bg-surface-hover', '--surface-hover', pair('#DADEE1', '#2C2C2C')),
    componentVariable('--date-picker-input-fill', 'bg-surface', '--surface', pair('#FFFFFF', '#121212')),
    componentVariable('--dialog-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222'), unused),
    componentVariable(
        '--dialog-text',
        'dark:text-main',
        { light: 'inherit', dark: '--text-main' },
        pair('inherit', '#FFFFFF'),
        unused
    ),
    componentVariable(
        '--dialog-overlay-fill',
        'bg-black/40',
        'rgb(0 0 0 / 0.4)',
        pair('rgb(0 0 0 / 0.4)'),
        `${unused} The Dialog overlay sets bg-black/40 directly.`
    ),
    componentVariable(
        '--input-fill',
        'bg-surface',
        '--surface',
        pair('#FFFFFF', '#121212'),
        'Part of outlinedControlClasses.'
    ),
    componentVariable('--input-disabled-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--input-border-focus', 'border-interactive', '--interactive', pair('#4A3BD7', '#A1A0FF')),
    componentVariable(
        '--input-outlined-border-default',
        'border-control',
        '--border-control',
        pair('#616161', '#515151'),
        'Part of outlinedControlClasses.'
    ),
    componentVariable('--input-outlined-border-hover', 'border-secondary', '--secondary', pair('#4A3BD7', '#66A3FF')),
    componentVariable('--menu-content-border', 'border-surface-hover', '--surface-hover', pair('#DADEE1', '#2C2C2C')),
    componentVariable('--menu-item-active-fill', 'bg-primary', '--primary', pair('#2C2677', '#A1A0FF')),
    componentVariable(
        '--menu-item-disabled-fill',
        'bg-control-disabled',
        '--button-disabled-fill',
        pair('#E3E7EA', '#2E2E2E')
    ),
    componentVariable('--menu-item-disabled-text', 'text-disabled', '--disabled', pair('#616161', '#A6A6A6')),
    componentVariable(
        '--menu-item-highlight-fill',
        'bg-secondary',
        '--secondary',
        pair('#4A3BD7', '#66A3FF'),
        'Same for --menu-item-highlight-border.'
    ),
    componentVariable('--menu-separator-fill', 'bg-surface-hover', '--surface-hover', pair('#DADEE1', '#2C2C2C')),
    componentVariable('--popover-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--popover-text', 'text-main', '--text-main', pair('#121212', '#FFFFFF')),
    componentVariable('--radio-border-hover', 'border-interactive', '--interactive', pair('#4A3BD7', '#A1A0FF')),
    componentVariable('--radio-disabled-border', 'border-surface-hover', '--surface-hover', pair('#DADEE1', '#2C2C2C')),
    componentVariable('--radio-disabled-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--radio-indicator-fill', 'bg-primary', '--primary', pair('#2C2677', '#A1A0FF')),
    componentVariable('--select-border-focus', 'border-interactive', '--interactive', pair('#4A3BD7', '#A1A0FF')),
    componentVariable('--select-disabled-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--select-highlight-text', 'text-inverse', '--text-inverse', pair('#FFFFFF', '#121212')),
    componentVariable('--select-item-checked-text', 'text-primary', '--primary', pair('#2C2677', '#A1A0FF')),
    componentVariable(
        '--select-open-invalid-hover-focus-border',
        'border-error',
        '--status-error-main',
        pair('#B44641', '#EF9A9A')
    ),
    componentVariable(
        '--select-outlined-focus-border',
        'border-control',
        '--border-control',
        pair('#616161', '#515151')
    ),
    componentVariable(
        '--select-outlined-hover-focus-border',
        'border-[var(--input-outlined-hover-focus-border)]',
        '--input-outlined-hover-focus-border',
        pair('#4A3BD7', '#515151'),
        'Select now shares the Input variable.'
    ),
    componentVariable('--select-trigger-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--select-trigger-outlined-fill', 'bg-surface', '--surface', pair('#FFFFFF', '#121212')),
    componentVariable('--skeleton-fill', 'bg-elevation-5', '--elevation-5', pair('#CACFD3', '#2E2E2E')),
    componentVariable('--slider-thumb-focus-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--slider-track-fill', '', undefined, pair('#E3E7EA', '#1A1A1A'), unused),
    componentVariable('--table-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--table-dragging-fill', 'bg-surface', '--surface', pair('#FFFFFF', '#121212')),
    componentVariable(
        '--tabs-active-accent',
        'text-primary, border-b-primary',
        '--primary',
        pair('#2C2677', '#A1A0FF')
    ),
    componentVariable(
        '--textarea-fill',
        'bg-surface',
        '--surface',
        pair('#FFFFFF', '#121212'),
        'Part of outlinedControlClasses.'
    ),
    componentVariable(
        '--textarea-border-default',
        'border-control',
        '--border-control',
        pair('#616161', '#515151'),
        'Same for --textarea-focus-border.'
    ),
    componentVariable('--textarea-border-hover', 'border-secondary', '--secondary', pair('#4A3BD7', '#66A3FF')),
    componentVariable('--textarea-disabled-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--toggle-group-fill', 'bg-surface-subtle', '--surface-subtle', pair('#F4F4F4', '#222222')),
    componentVariable('--toggle-highlight-text', 'text-inverse', '--text-inverse', pair('#FFFFFF', '#121212')),
];

/** Every legacy token with its current "after" colors, for the Legacy tokens docs page. */
export const legacyRows = buildLegacyRows(legacyTokens, resolveThemeValue);
