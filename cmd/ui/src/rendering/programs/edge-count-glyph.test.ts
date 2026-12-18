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
import { blendHexColors, GraphItemData } from '../utils/utils';
import { drawEdgeCountGlyph, measureEdgeCountGlyph } from './edge-count-glyph';

/** A canvas context that records the glyph's fills and text. Text is ten pixels wide per character. */
const recordingContext = () => {
    const fills: { color: string; alpha: number }[] = [];
    const texts: { text: string; x: number; y: number; color: string; alpha: number; font: string }[] = [];
    const shapes: { x: number; y: number; width: number; height: number; radius: number }[] = [];
    const context = {
        fillStyle: '',
        font: '',
        globalAlpha: 1,
        textAlign: 'start',
        textBaseline: 'alphabetic',
        saved: [] as { font: string; globalAlpha: number; textAlign: string; textBaseline: string }[],
        save() {
            const { font, globalAlpha, textAlign, textBaseline } = this;
            this.saved.push({ font, globalAlpha, textAlign, textBaseline });
        },
        restore() {
            Object.assign(this, this.saved.pop());
        },
        measureText: (text: string) => ({ width: text.length * 10 }),
        beginPath() {},
        roundRect(x: number, y: number, width: number, height: number, radius: number) {
            shapes.push({ x, y, width, height, radius });
        },
        fill() {
            fills.push({ color: this.fillStyle, alpha: this.globalAlpha });
        },
        fillRect() {
            throw new Error('count glyphs are not rectangles');
        },
        fillText(text: string, x: number, y: number) {
            expect(this.textAlign).toBe('center');
            expect(this.textBaseline).toBe('middle');
            texts.push({ text, x, y, color: this.fillStyle, alpha: this.globalAlpha, font: this.font });
        },
    };
    return { context: context as unknown as CanvasRenderingContext2D, fills, texts, shapes };
};

const settings = {
    edgeLabelSize: 12,
    labelSize: 12,
    labelFont: 'Figtree',
    labelWeight: 'normal',
    labelColor: { color: '#111111' },
} as unknown as Settings;

const glyphEdge: GraphItemData = {
    x: 100,
    y: 50,
    size: 4,
    color: '#55595C',
    label: '3',
    type: 'arrow',
    inverseSqrtZoomRatio: 1,
    backgroundColor: '#FFFFFF',
    labelStyle: 'badge',
    badgeBackground: '#000000',
    badgeText: '#FFFFFF',
};

/** A context whose text is a fixed width, so glyph bounds can be checked without a canvas. Records the fonts measured in. */
const measuringContext = (textWidth: number) => {
    const measuredFonts: string[] = [];
    const context = {
        font: 'normal 12px Figtree',
        saved: [] as string[],
        save() {
            this.saved.push(this.font);
        },
        restore() {
            this.font = this.saved.pop() ?? '';
        },
        measureText() {
            measuredFonts.push(this.font);
            return { width: textWidth };
        },
    };
    return Object.assign(context as unknown as CanvasRenderingContext2D, { measuredFonts });
};

describe('measureEdgeCountGlyph', () => {
    it('is a circle centered on the edge for a one- or two-digit count', () => {
        expect(measureEdgeCountGlyph(measuringContext(7), '3', { x: 100, y: 50 }, 12, 'Figtree')).toEqual({
            x: 89.5,
            y: 39.5,
            width: 21,
            height: 21,
        });
        expect(measureEdgeCountGlyph(measuringContext(15), '12', { x: 100, y: 50 }, 12, 'Figtree')).toEqual({
            x: 89.5,
            y: 39.5,
            width: 21,
            height: 21,
        });
    });

    it('widens into a pill for a long count, keeping its height', () => {
        expect(measureEdgeCountGlyph(measuringContext(30), '1234', { x: 100, y: 50 }, 12, 'Figtree')).toEqual({
            x: 82,
            y: 39.5,
            width: 36,
            height: 21,
        });
    });

    // The hit-test measures badges and ordinary labels with one context, so the glyph font must not leak.
    it('measures the count in the glyph font and leaves the context font as it found it', () => {
        const context = measuringContext(40);

        measureEdgeCountGlyph(context, '1.2k', { x: 100, y: 50 }, 12, 'Figtree');

        expect(context.measuredFonts).toEqual(['bold 12px Figtree']);
        expect(context.font).toBe('normal 12px Figtree');
    });
});

describe('drawEdgeCountGlyph', () => {
    it('draws the count centered on the edge in the glyph colors', () => {
        const { context, fills, texts } = recordingContext();

        drawEdgeCountGlyph(context, glyphEdge, settings);

        expect(fills).toEqual([{ color: '#000000', alpha: 1 }]);
        expect(texts).toEqual([{ text: '3', x: 100, y: 50, color: '#FFFFFF', alpha: 1, font: 'bold 12px Figtree' }]);
    });

    it('draws a round glyph for a one-digit count', () => {
        const { context, shapes } = recordingContext();

        drawEdgeCountGlyph(context, glyphEdge, settings);

        // As wide as it is tall, with corners of half its height: a circle.
        expect(shapes).toEqual([{ x: 89.5, y: 39.5, width: 21, height: 21, radius: 10.5 }]);
    });

    it('leaves the context font as it found it, so label hit-testing measures in the label font', () => {
        const { context } = recordingContext();
        context.font = 'normal 12px Figtree';

        drawEdgeCountGlyph(context, glyphEdge, settings);

        expect(context.font).toBe('normal 12px Figtree');
    });

    it('scales with zoom like other labels', () => {
        const { context, texts } = recordingContext();

        drawEdgeCountGlyph(context, { ...glyphEdge, inverseSqrtZoomRatio: 2 }, settings);

        expect(texts[0].font).toBe('bold 24px Figtree');
    });

    it('draws a selected glyph in the highlight colors', () => {
        const { context, fills, texts } = recordingContext();

        drawEdgeCountGlyph(
            context,
            { ...glyphEdge, highlighted: true, highlightedBackground: '#1A30FF', highlightedText: '#FAFAFA' },
            settings
        );

        expect(fills.map((fill) => fill.color)).toEqual(['#1A30FF']);
        expect(texts.map((text) => text.color)).toEqual(['#FAFAFA']);
    });

    it('fades a dimmed glyph toward the background', () => {
        const { context, fills, texts } = recordingContext();

        drawEdgeCountGlyph(context, { ...glyphEdge, isDimmed: true, labelDimFactor: 0.1 }, settings);

        expect(fills.map((fill) => fill.color)).toEqual([blendHexColors('#000000', '#FFFFFF', 0.9)]);
        expect(texts.map((text) => text.alpha)).toEqual([0.1]);
    });

    // It can be clicked at any zoom level, so it must be seen at any zoom level, as other edge labels are.
    it('stays fully visible when zoomed far out', () => {
        const { context, fills, texts } = recordingContext();

        drawEdgeCountGlyph(context, { ...glyphEdge, inverseSqrtZoomRatio: 0.01 }, settings);

        expect(fills.map((fill) => fill.alpha)).toEqual([1]);
        expect(texts.map((text) => text.alpha)).toEqual([1]);
    });
});
