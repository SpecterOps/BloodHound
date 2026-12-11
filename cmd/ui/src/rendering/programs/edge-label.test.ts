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
import { getEdgeLabelRenderer } from './edge-label';
import drawLabel from './node-label';

vi.mock('./node-label', () => ({ default: vi.fn() }));

/** A canvas context that records the glyph's fill and text. */
const recordingContext = () => {
    const fills: string[] = [];
    const texts: { text: string; x: number; y: number }[] = [];
    const context = {
        fillStyle: '',
        font: '',
        globalAlpha: 1,
        textAlign: 'start',
        textBaseline: 'alphabetic',
        save() {},
        restore() {},
        measureText: (text: string) => ({ width: text.length * 10 }),
        beginPath() {},
        closePath() {},
        moveTo() {},
        lineTo() {},
        arc() {},
        fill() {
            fills.push(this.fillStyle);
        },
        fillText(text: string, x: number, y: number) {
            texts.push({ text, x, y });
        },
    };
    return { context: context as unknown as CanvasRenderingContext2D, fills, texts };
};

const context = {} as CanvasRenderingContext2D;
const source = { x: 0, y: 0, size: 10 };
const target = { x: 100, y: 0, size: 10 };
const settings = { edgeLabelSize: 12, labelFont: 'Figtree' } as Settings;
const kindEdge = { label: 'AdminTo', type: 'arrow', size: 4 };
const badgeEdge = {
    label: '3',
    type: 'arrow',
    size: 4,
    labelStyle: 'badge',
    badgeBackground: '#000000',
    badgeText: '#FFFFFF',
};

describe('getEdgeLabelRenderer', () => {
    beforeEach(() => vi.mocked(drawLabel).mockClear());

    it('draws every edge label when edge labels are shown', () => {
        const render = getEdgeLabelRenderer(true);

        render(context, kindEdge, source, target, settings);

        expect(vi.mocked(drawLabel).mock.calls.map(([, data]) => data.label)).toEqual(['AdminTo']);
    });

    it('draws a badge edge as a count glyph at the edge midpoint', () => {
        const { context: recording, fills, texts } = recordingContext();

        getEdgeLabelRenderer(true)(recording, badgeEdge, source, target, settings);

        expect(drawLabel).not.toHaveBeenCalled();
        expect(fills).toEqual(['#000000']);
        expect(texts).toEqual([{ text: '3', x: 50, y: 0 }]);
    });

    it('draws only badges when edge labels are hidden', () => {
        const render = getEdgeLabelRenderer(false);

        render(context, kindEdge, source, target, settings);

        expect(drawLabel).not.toHaveBeenCalled();
    });

    it('draws badge edges when edge labels are hidden', () => {
        const { context: recording, texts } = recordingContext();

        getEdgeLabelRenderer(false)(recording, badgeEdge, source, target, settings);

        expect(texts).toEqual([{ text: '3', x: 50, y: 0 }]);
    });
});
