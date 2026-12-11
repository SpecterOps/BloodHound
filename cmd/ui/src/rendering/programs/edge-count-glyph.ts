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
import { blendHexColors, calculateLabelOpacity, GraphItemData } from '../utils/utils';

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

/** Sets the glyph font on the context and returns the glyph's bounds for `count`. */
export const measureEdgeCountGlyph = (
    context: CanvasRenderingContext2D,
    count: string,
    center: Coordinates,
    fontSize: number,
    fontFamily: string
): EdgeCountGlyphBounds => {
    context.font = `bold ${fontSize}px ${fontFamily}`;
    return getEdgeCountGlyphBounds(center, context.measureText(count).width, fontSize);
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

const traceCapsule = (context: CanvasRenderingContext2D, { x, y, width, height }: EdgeCountGlyphBounds) => {
    const radius = height / 2;
    const left = x + radius;
    const right = x + width - radius;
    const centerY = y + radius;

    context.beginPath();
    context.moveTo(left, y);
    context.lineTo(right, y);
    context.arc(right, centerY, radius, -Math.PI / 2, Math.PI / 2);
    context.lineTo(left, y + height);
    context.arc(left, centerY, radius, Math.PI / 2, (3 * Math.PI) / 2);
    context.closePath();
};

/** Draws a collapsed-relationships count glyph at the middle of its edge (`data.x`, `data.y`). */
export const drawEdgeCountGlyph = (context: CanvasRenderingContext2D, data: GraphItemData, settings: Settings) => {
    const inverseSqrtZoomRatio = data.inverseSqrtZoomRatio || 1;
    const fontSize = settings.edgeLabelSize * inverseSqrtZoomRatio;
    const opacity = calculateLabelOpacity(inverseSqrtZoomRatio);

    // Saving the context restores the font, alignment and alpha for whatever draws next.
    context.save();

    const bounds = measureEdgeCountGlyph(context, data.label!, data, fontSize, settings.labelFont);
    const { background, text } = getGlyphColors(data);

    context.globalAlpha = opacity;
    traceCapsule(context, bounds);
    context.fillStyle = background ?? '';
    context.fill();

    // Like other labels, a dimmed glyph's text fades out.
    context.globalAlpha = opacity * (data.isDimmed ? data.labelDimFactor ?? 0.1 : 1);
    context.fillStyle = text ?? '';
    context.textAlign = 'center';
    context.textBaseline = 'middle';
    context.fillText(data.label!, data.x, data.y);

    context.restore();
};
