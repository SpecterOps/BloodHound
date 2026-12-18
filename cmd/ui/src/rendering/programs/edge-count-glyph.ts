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
import { Settings } from 'sigma/settings';
import { Coordinates } from 'sigma/types';
import { blendHexColors, GraphItemData } from '../utils/utils';

/** Glyph height as a multiple of the font size. */
const HEIGHT_RATIO = 1.75;
/** Space each side of the count, as a multiple of the font size: one or two digits stay round. */
const SIDE_PADDING_RATIO = 0.25;

export interface EdgeCountGlyphBounds {
    x: number;
    y: number;
    width: number;
    height: number;
}

/**
 * The count glyph on collapsed relationships, centered on the edge: a circle, widening into a pill when the count is
 * too wide for one. Drawing and click hit-testing both use these bounds.
 */
const getEdgeCountGlyphBounds = (center: Coordinates, textWidth: number, fontSize: number): EdgeCountGlyphBounds => {
    const height = fontSize * HEIGHT_RATIO;
    const width = Math.max(height, textWidth + 2 * SIDE_PADDING_RATIO * fontSize);
    return { x: center.x - width / 2, y: center.y - height / 2, width, height };
};

const getEdgeCountGlyphFont = (fontSize: number, fontFamily: string) => `bold ${fontSize}px ${fontFamily}`;

/** The glyph's bounds for `count`, measured in the glyph font. Leaves the context as it found it. */
export const measureEdgeCountGlyph = (
    context: CanvasRenderingContext2D,
    count: string,
    center: Coordinates,
    fontSize: number,
    fontFamily: string
): EdgeCountGlyphBounds => {
    context.save();
    context.font = getEdgeCountGlyphFont(fontSize, fontFamily);
    const textWidth = context.measureText(count).width;
    context.restore();
    return getEdgeCountGlyphBounds(center, textWidth, fontSize);
};

/** The glyph's colors: its own unless highlighted; a dimmed glyph fades toward the background like the rest. */
const getGlyphColors = (data: GraphItemData) => {
    if (data.highlighted) {
        return { background: data.highlightedBackground, text: data.highlightedText };
    }
    const background = data.isDimmed
        ? blendHexColors(
              data.badgeBackground!,
              data.backgroundColor ?? data.badgeText!,
              1 - (data.labelDimFactor ?? 0.1)
          )
        : data.badgeBackground;
    return { background, text: data.badgeText };
};

/**
 * Draws a collapsed-relationships count glyph at the middle of its edge (`data.x`, `data.y`). Like other edge labels it
 * scales with zoom but never fades out, so it can always be seen where it can be clicked.
 */
export const drawEdgeCountGlyph = (context: CanvasRenderingContext2D, data: GraphItemData, settings: Settings) => {
    const fontSize = settings.edgeLabelSize * (data.inverseSqrtZoomRatio || 1);
    const { x, y, width, height } = measureEdgeCountGlyph(context, data.label!, data, fontSize, settings.labelFont);
    const { background, text } = getGlyphColors(data);

    // Saving the context restores the font, alignment and alpha for whatever draws next.
    context.save();

    // A circle, or a pill for a long count: the width is never less than the height.
    context.beginPath();
    context.roundRect(x, y, width, height, height / 2);
    context.fillStyle = background ?? '';
    context.fill();

    // Like other labels, a dimmed glyph's text fades out.
    if (data.isDimmed) context.globalAlpha = data.labelDimFactor ?? 0.1;
    context.font = getEdgeCountGlyphFont(fontSize, settings.labelFont);
    context.fillStyle = text ?? '';
    context.textAlign = 'center';
    context.textBaseline = 'middle';
    context.fillText(data.label!, data.x, data.y);

    context.restore();
};
