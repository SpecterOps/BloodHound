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
import { isTypingTarget } from './keyboard';

describe('isTypingTarget', () => {
    // jsdom does not implement isContentEditable (it is undefined), so mimic the browser getter
    beforeAll(() => {
        Object.defineProperty(HTMLElement.prototype, 'isContentEditable', {
            configurable: true,
            get() {
                return this.getAttribute('contenteditable') === 'true';
            },
        });
    });

    afterAll(() => {
        Reflect.deleteProperty(HTMLElement.prototype, 'isContentEditable');
    });

    it('returns true for an input', () => {
        expect(isTypingTarget(document.createElement('input'))).toBe(true);
    });

    it('returns true for a textarea', () => {
        expect(isTypingTarget(document.createElement('textarea'))).toBe(true);
    });

    it('returns true for a contenteditable element', () => {
        const div = document.createElement('div');
        div.setAttribute('contenteditable', 'true');
        expect(isTypingTarget(div)).toBe(true);
    });

    it('returns false for a plain div', () => {
        expect(isTypingTarget(document.createElement('div'))).toBe(false);
    });

    it('returns false for a button', () => {
        expect(isTypingTarget(document.createElement('button'))).toBe(false);
    });

    it('returns false for null', () => {
        expect(isTypingTarget(null)).toBe(false);
    });

    it('returns false for window and document', () => {
        expect(isTypingTarget(window)).toBe(false);
        expect(isTypingTarget(document)).toBe(false);
    });
});

describe('isTypingTarget without isContentEditable support', () => {
    // jsdom leaves isContentEditable undefined; the helper must still return a strict boolean
    it('returns false, not undefined, for a plain div', () => {
        const div = document.createElement('div');
        expect(div.isContentEditable).toBeUndefined();
        expect(isTypingTarget(div)).toBe(false);
    });
});
