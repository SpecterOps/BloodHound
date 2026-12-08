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
import { findIconDefinition } from '@fortawesome/fontawesome-svg-core';
import { IconName } from '@fortawesome/free-solid-svg-icons';
import { AssetGroupTag, AssetGroupTagTypeLabel, AssetGroupTagTypeOwned } from 'js-client-library';
import { useEffect, useState } from 'react';
import { TagLabelPrefix } from '../../constants';
import {
    DEFAULT_GLYPH_BACKGROUND_COLOR,
    DEFAULT_GLYPH_COLOR,
    GLYPH_SCALE,
    getModifiedSvgUrlFromIcon,
} from '../../utils';
import { useTagsQuery } from './useAssetGroupTags';

const glyphQualifier = (glyph: string | null) => !glyph?.includes('http');

const glyphTransformer = (glyph: string, darkMode?: boolean): string => {
    const iconDefiniton = findIconDefinition({ prefix: 'fas', iconName: glyph as IconName });

    if (!iconDefiniton) return '';

    const glyphIconUrl = getModifiedSvgUrlFromIcon(iconDefiniton, {
        styles: {
            'transform-origin': 'center',
            scale: GLYPH_SCALE,
            background: darkMode ? DEFAULT_GLYPH_COLOR : DEFAULT_GLYPH_BACKGROUND_COLOR,
            color: darkMode ? DEFAULT_GLYPH_BACKGROUND_COLOR : DEFAULT_GLYPH_COLOR,
        },
    });

    return glyphIconUrl;
};

export interface GlyphUtils {
    qualifier?: (glyph: string | null) => boolean;
    transformer: (glyph: string, darkMode?: boolean) => string;
    separateNhi?: boolean;
}

export const glyphUtils: GlyphUtils = {
    qualifier: glyphQualifier,
    transformer: glyphTransformer,
};

export const createGlyphMapFromTags = (
    tags: AssetGroupTag[] | undefined,
    utils: GlyphUtils,
    darkMode?: boolean
): Record<string, string> => {
    const glyphMap: Record<string, string> = {};
    const { qualifier = () => true, transformer, separateNhi } = utils;
    const nhiTag = separateNhi
        ? // TODO : Remove this fallback once the API exposes the NHI system_key.
          tags?.find((tag) => tag.type === AssetGroupTagTypeLabel && tag.glyph === 'ghost')
        : undefined;

    tags?.forEach((tag) => {
        if (tag.glyph === null || (tag === nhiTag && tag.glyph === '')) return;
        if (!qualifier(tag.glyph)) return;

        const tagKind = `${TagLabelPrefix}${tag.name.split(' ').join('_')}`;
        const glyphValue = transformer(tag.glyph, darkMode);

        if (tag === nhiTag) {
            glyphMap.nhi = tagKind;
            glyphMap.nhiGlyph = glyphValue;
            return;
        }

        if (tag.type === AssetGroupTagTypeOwned) {
            glyphMap.owned = tagKind;
            glyphMap.ownedGlyph = glyphValue;
            return;
        }

        if (glyphValue !== '') glyphMap[tagKind] = glyphValue;
    });

    return glyphMap;
};

export const getGlyphFromKinds = (kinds: string[] = [], tagGlyphMap: Record<string, string> = {}): string | null => {
    for (let index = kinds.length - 1; index > -1; index--) {
        const kind = kinds[index];

        if (!kind.includes(TagLabelPrefix)) continue;

        if (tagGlyphMap[kind]) return tagGlyphMap[kind];
    }
    return null;
};

export type TagGlyphs = Record<string, string>;

export const useTagGlyphs = (glyphUtils: GlyphUtils, darkMode?: boolean): TagGlyphs => {
    const [glyphMap, setGlyphMap] = useState<Record<string, string>>({});
    const tagsQuery = useTagsQuery();

    useEffect(() => {
        if (!tagsQuery.data) return;

        const newMap = createGlyphMapFromTags(tagsQuery.data, glyphUtils, darkMode);
        setGlyphMap(newMap);
    }, [tagsQuery.data, glyphUtils, darkMode]);

    return glyphMap;
};
