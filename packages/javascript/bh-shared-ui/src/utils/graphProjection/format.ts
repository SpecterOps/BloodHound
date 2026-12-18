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

/*
 * Presentation helpers for drawn groups: count and label text, and the kinds that pick a group node's glyphs.
 */

import { TagLabelPrefix } from '../../constants';
import { GroupNodeView } from './types';

const compactCountFormatter = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 });

/** Compact, lowercase count for collapsed-group badges: 999, 1k, 10.1k, 300k, 1.5m. */
export const formatCollapsedCount = (count: number): string => compactCountFormatter.format(count).toLowerCase();

const COUNT_GLYPH_SIZE = 64;
const countGlyphImageCache = new Map<string, string>();

const countFontSizeFor = (text: string) => (text.length <= 2 ? 36 : text.length === 3 ? 30 : 24);

/**
 * SVG image of a collapsed group's count, shown inside a round glyph. The text shrinks as the count gets longer, so the
 * glyph stays a circle instead of stretching to fit the text.
 */
export const getCountGlyphImage = (countLabel: string, color: string): string => {
    const cacheKey = `${color}:${countLabel}`;
    const cached = countGlyphImageCache.get(cacheKey);
    if (cached) return cached;

    const svg =
        `<svg xmlns="http://www.w3.org/2000/svg" width="${COUNT_GLYPH_SIZE}" height="${COUNT_GLYPH_SIZE}" viewBox="0 0 ${COUNT_GLYPH_SIZE} ${COUNT_GLYPH_SIZE}">` +
        `<text x="50%" y="50%" dominant-baseline="central" text-anchor="middle" font-family="Figtree, Arial, sans-serif" font-weight="700" font-size="${countFontSizeFor(countLabel)}" fill="${color}">${countLabel}</text>` +
        `</svg>`;
    const image = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;

    countGlyphImageCache.set(cacheKey, image);
    return image;
};

/** Label for a collapsed group's representative node, e.g. `10 × User`. */
export const formatCollapsedLabel = (count: number, kind: string): string => `${formatCollapsedCount(count)} × ${kind}`;

const UNRANKED_PRIORITY = Number.MAX_SAFE_INTEGER;

export interface RepresentativeGlyphOptions {
    /** Zone tag kinds by position; lower positions rank first. */
    tagPriority: Record<string, number>;
    /** Glyph images by tag kind. Tags without one are skipped, as they are for ordinary nodes. */
    tagGlyphs: Record<string, string>;
    /** The owned tag kind, kept apart from the zones. */
    ownedKind?: string;
}

/**
 * The kinds that decide a group node's glyphs. A group node carries the union of its members' kinds; reduce that to
 * its own kind, the highest-priority tag that has a glyph (lowest position, then name), and the owned tag if any
 * member had it, so glyph lookups show one zone glyph and the owned glyph.
 */
export const getRepresentativeGlyphKinds = (
    node: Pick<GroupNodeView, 'kind' | 'kinds'>,
    { tagPriority, tagGlyphs, ownedKind }: RepresentativeGlyphOptions
): string[] => {
    const tagKinds = node.kinds.filter(
        (kind) => kind.startsWith(TagLabelPrefix) && kind !== ownedKind && Boolean(tagGlyphs[kind])
    );
    const priority = (kind: string) => tagPriority[kind] ?? UNRANKED_PRIORITY;
    const [zoneKind] = [...tagKinds].sort(
        (left, right) => priority(left) - priority(right) || left.localeCompare(right)
    );
    const hasOwned = ownedKind !== undefined && node.kinds.includes(ownedKind);

    return [node.kind, ...(zoneKind ? [zoneKind] : []), ...(hasOwned && ownedKind ? [ownedKind] : [])];
};
