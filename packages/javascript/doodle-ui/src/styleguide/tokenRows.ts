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
import { common, palette } from '../tailwind/colors';
import { darkTokens, lightTokens } from '../tailwind/plugin';
import preset from '../tailwind/preset';

/** A row in the Color Palette docs table. */
export type TokenRow = {
    token: string;
    light: string;
    dark: string;
    lightReference: string;
    darkReference: string;
    lightPalette: string;
    darkPalette: string;
    components: string[];
    utilities?: string[];
};

export type TokenSources = {
    light: Record<string, string>;
    dark: Record<string, string>;
    /** Preset utility sections, such as `textColor`, keyed by class name. */
    utilitySections: Record<string, unknown>;
    /** Component source files keyed by path, such as `../components/Button/Button.styles.ts`. */
    componentSources: Record<string, string>;
};

/** The class prefix each preset color section generates. `colors` generates all three. */
const sectionPrefixes: Record<string, string[]> = {
    textColor: ['text'],
    backgroundColor: ['bg'],
    borderColor: ['border'],
    colors: ['bg', 'text', 'border'],
};

/** Flattens a nested color object into `[path, value]` pairs, such as `['neutral.light[300]', '#DADEE1']`. */
const flatten = (node: unknown, path: string, out: [string, string][] = []) => {
    if (typeof node === 'string') out.push([path, node]);
    else if (node && typeof node === 'object')
        for (const [key, value] of Object.entries(node)) {
            const step = /^\d+$/.test(key) ? `[${key}]` : /^[a-z]\w*$/i.test(key) ? `.${key}` : `['${key}']`;
            flatten(value, path + step, out);
        }
    return out;
};

/** The first palette path for each hex value. Several shades can share a hex; the first one wins. */
const paletteNames = new Map<string, string>();
for (const [path, value] of [...flatten(palette, 'palette'), ...flatten(common, 'common')])
    if (!paletteNames.has(value.toUpperCase())) paletteNames.set(value.toUpperCase(), path);

/** Maps each `--token` to the utilities the preset generates from it, such as `--text-main` → `text-main`. */
const utilitiesByToken = (sections: Record<string, unknown>) => {
    const result: Record<string, string[]> = {};
    for (const [section, prefixes] of Object.entries(sectionPrefixes))
        for (const [path, value] of flatten(sections[section], '')) {
            const token = value.match(/^var\((--[\w-]+)\)$/)?.[1];
            if (!token) continue;
            const name = path
                .replace(/^\./, '')
                .replace(/\.DEFAULT$/, '')
                .replace(/[.[\]']+/g, '-')
                .replace(/^-+|-+$/g, '');
            (result[token] ??= []).push(...prefixes.map((prefix) => `${prefix}-${name}`));
        }
    return result;
};

/** Follows `var()` references to the final value, keeping the first reference for display. */
const resolve = (tokens: Record<string, string>, token: string, depth = 0): { value: string; reference: string } => {
    const value = tokens[token] ?? '';
    const referenced = value.match(/^var\((--[\w-]+)\)$/)?.[1];
    if (!referenced || !(referenced in tokens) || depth > 10) return { value, reference: '' };
    return { value: resolve(tokens, referenced, depth + 1).value, reference: value };
};

/** The final value of a Doodle CSS variable in one theme, such as `#4A3BD7` for `--secondary` in light mode. */
export const resolveThemeValue = (token: string, theme: 'light' | 'dark') =>
    resolve(theme === 'light' ? lightTokens : { ...lightTokens, ...darkTokens }, token).value;

const escape = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** Builds one docs row for every CSS variable. Dark mode falls back to the light value when not overridden. */
export const buildTokenRows = ({ light, dark, utilitySections, componentSources }: TokenSources): TokenRow[] => {
    const darkWithFallback = { ...light, ...dark };
    const utilities = utilitiesByToken(utilitySections);
    const sources = Object.entries(componentSources).map(([path, source]) => ({
        component: path.match(/components\/([^/]+)\//)?.[1] ?? path.replace(/^.*\/|\..*$/g, ''),
        source,
    }));

    return Object.keys(darkWithFallback)
        .sort()
        .map((token) => {
            const lightValue = resolve(light, token);
            const darkValue = resolve(darkWithFallback, token);
            const names = [`var(${token})`, ...(utilities[token] ?? [])];
            const pattern = new RegExp(names.map((name) => `(?<![\\w-])${escape(name)}(?![\\w-])`).join('|'));
            const components = [
                ...new Set(sources.filter((file) => pattern.test(file.source)).map((file) => file.component)),
            ];

            return {
                token,
                light: lightValue.value,
                dark: darkValue.value,
                lightReference: lightValue.reference,
                darkReference: darkValue.reference,
                lightPalette: paletteNames.get(lightValue.value.toUpperCase()) ?? '',
                darkPalette: paletteNames.get(darkValue.value.toUpperCase()) ?? '',
                components: components.sort(),
                ...(utilities[token] && { utilities: utilities[token] }),
            };
        });
};

/** Doodle component sources, used to list which components read each token. Tests and stories are left out. */
const componentSources = import.meta.glob(
    ['../components/**/*.{ts,tsx}', '!../components/**/*.test.tsx', '!../components/**/*.stories.tsx'],
    { query: '?raw', import: 'default', eager: true }
) as Record<string, string>;

export const tokenRows = buildTokenRows({
    light: lightTokens,
    dark: darkTokens,
    utilitySections: preset.theme.extend,
    componentSources,
});
