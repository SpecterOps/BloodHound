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
import { renderHook, waitFor } from '@testing-library/react';
import { useTheme } from './useTheme';

it('updates the CSS colors and theme mode when the root class changes', async () => {
    const html = document.documentElement;
    const wasDark = html.classList.contains('dark');
    const originalStyle = html.getAttribute('style');
    html.style.setProperty('--primary', '#2c2677');
    html.style.setProperty('--neutral-3', '#e3e7ea');
    html.classList.remove('dark');

    const { result, unmount } = renderHook(useTheme);

    try {
        expect(result.current).toMatchObject({
            isDarkMode: false,
            primary: '#2c2677',
            neutral: { tertiary: '#e3e7ea' },
        });

        html.style.setProperty('--primary', '#a1a0ff');
        html.style.setProperty('--neutral-3', '#272727');
        html.classList.add('dark');

        await waitFor(() =>
            expect(result.current).toMatchObject({
                isDarkMode: true,
                primary: '#a1a0ff',
                neutral: { tertiary: '#272727' },
            })
        );
    } finally {
        unmount();
        html.classList.toggle('dark', wasDark);
        if (originalStyle === null) {
            html.removeAttribute('style');
        } else {
            html.setAttribute('style', originalStyle);
        }
    }
});
