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

import { fireEvent, renderHook } from '../../test-utils';
import { useEscapeKey } from './useKeybindings';

describe('useEscapeKey', () => {
    it('calls onEscape once when Escape is pressed on the document', () => {
        const onEscape = vi.fn();
        renderHook(() => useEscapeKey(onEscape));

        fireEvent.keyDown(document, { key: 'Escape' });

        expect(onEscape).toHaveBeenCalledTimes(1);
    });

    it('does not call onEscape for other keys', () => {
        const onEscape = vi.fn();
        renderHook(() => useEscapeKey(onEscape));

        fireEvent.keyDown(document, { key: 'Enter' });

        expect(onEscape).not.toHaveBeenCalled();
    });

    it('does not call onEscape when the keydown was already default-prevented', () => {
        const onEscape = vi.fn();
        const preventEsc = (event: KeyboardEvent) => event.preventDefault();
        window.addEventListener('keydown', preventEsc, true);
        renderHook(() => useEscapeKey(onEscape));

        try {
            fireEvent.keyDown(document.body, { key: 'Escape', cancelable: true });
        } finally {
            window.removeEventListener('keydown', preventEsc, true);
        }

        expect(onEscape).not.toHaveBeenCalled();
    });

    it('does not call onEscape when Escape is pressed in an input', () => {
        const onEscape = vi.fn();
        const input = document.createElement('input');
        document.body.appendChild(input);
        renderHook(() => useEscapeKey(onEscape));

        try {
            input.focus();
            fireEvent.keyDown(input, { key: 'Escape' });
        } finally {
            input.remove();
        }

        expect(onEscape).not.toHaveBeenCalled();
    });

    it('does not call onEscape after unmount', () => {
        const onEscape = vi.fn();
        const { unmount } = renderHook(() => useEscapeKey(onEscape));

        unmount();
        fireEvent.keyDown(document, { key: 'Escape' });

        expect(onEscape).not.toHaveBeenCalled();
    });
});
