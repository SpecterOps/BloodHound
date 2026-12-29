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
import { commonColors, darkThemeColors, lightThemeColors, neutralColors } from 'doodle-ui';
import { useTheme } from './useTheme';

it('updates the CSS colors and theme mode when the root class changes', async () => {
    const html = document.documentElement;
    const wasDark = html.classList.contains('dark');
    const originalStyle = html.getAttribute('style');
    html.style.setProperty('--primary', lightThemeColors.primary.main);
    html.style.setProperty('--text-main', commonColors.dark);
    html.style.setProperty('--elevation-3', neutralColors.light[200]);
    html.classList.remove('dark');

    const { result, unmount } = renderHook(useTheme);

    try {
        expect(result.current).toMatchObject({
            isDarkMode: false,
            primary: lightThemeColors.primary.main,
            contrast: commonColors.dark,
            neutral: { tertiary: neutralColors.light[200] },
        });

        html.style.setProperty('--primary', darkThemeColors.primary.main);
        html.style.setProperty('--text-main', commonColors.white);
        html.style.setProperty('--elevation-3', neutralColors.dark[500]);
        html.classList.add('dark');

        await waitFor(() =>
            expect(result.current).toMatchObject({
                isDarkMode: true,
                primary: darkThemeColors.primary.main,
                contrast: commonColors.white,
                neutral: { tertiary: neutralColors.dark[500] },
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
