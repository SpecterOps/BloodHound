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

import { formatCollapsedCount, formatCollapsedLabel, getCountGlyphImage } from './format';

describe('formatCollapsedCount', () => {
    it.each([
        [2, '2'],
        [999, '999'],
        [1000, '1k'],
        [10100, '10.1k'],
        [300000, '300k'],
        [1500000, '1.5m'],
    ])('formats %d as %s', (count, expected) => {
        expect(formatCollapsedCount(count)).toBe(expected);
    });
});

describe('formatCollapsedLabel', () => {
    it('joins the count and kind with a multiplication sign', () => {
        expect(formatCollapsedLabel(10, 'User')).toBe('10 × User');
    });

    it('uses the compact count', () => {
        expect(formatCollapsedLabel(10100, 'AZServicePrincipal')).toBe('10.1k × AZServicePrincipal');
    });
});

describe('getCountGlyphImage', () => {
    it('renders the count text into an SVG data URL in the given color', () => {
        const image = decodeURIComponent(getCountGlyphImage('10.1k', '#000000'));

        expect(image.startsWith('data:image/svg+xml')).toBe(true);
        expect(image).toContain('fill="#000000">10.1k</text>');
    });

    // The glyph keeps its size, so longer counts get smaller text to stay inside it.
    it.each([
        ['3', 36],
        ['99', 36],
        ['999', 30],
        ['1.2k', 24],
        ['10.1k', 24],
    ])('draws %s at %ipx in a 64px square', (countLabel, fontSize) => {
        const image = decodeURIComponent(getCountGlyphImage(countLabel, '#FFFFFF'));

        expect(image).toContain('viewBox="0 0 64 64"');
        expect(image).toContain(`font-size="${fontSize}"`);
    });

    it('returns the same string for the same arguments', () => {
        expect(getCountGlyphImage('300k', '#FFFFFF')).toBe(getCountGlyphImage('300k', '#FFFFFF'));
    });
});
