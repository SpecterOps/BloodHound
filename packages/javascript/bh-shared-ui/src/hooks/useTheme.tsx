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
import { commonColors, darkThemeColors, lightThemeColors, neutralColors } from 'doodle-ui';
import { useEffect, useState } from 'react';

const spacingScalar = 8;
const spacing = (value: number = 1) => value * spacingScalar;

const shape = { borderRadius: 8 };

export const lightTheme = {
    primary: lightThemeColors.primary.main,
    primaryVariant: lightThemeColors.primary.variant,
    secondary: lightThemeColors.secondary.main,
    link: lightThemeColors.secondary.main,
    error: lightThemeColors.status.error.main,
    contrast: commonColors.black,
    neutral: {
        primary: commonColors.white as string,
        secondary: neutralColors.light[100],
        tertiary: neutralColors.light[200],
        quaternary: neutralColors.light[300],
        quinary: neutralColors.light[400],
    },
    shape,
    spacing,
};

export const darkTheme = {
    primary: darkThemeColors.primary.main,
    primaryVariant: darkThemeColors.primary.variant,
    secondary: darkThemeColors.secondary.main,
    link: darkThemeColors.secondary.main,
    error: darkThemeColors.legacyErrorText,
    contrast: commonColors.white,
    neutral: {
        primary: commonColors.dark,
        secondary: neutralColors.dark[400],
        tertiary: neutralColors.dark[500],
        quaternary: neutralColors.dark[600],
        quinary: neutralColors.dark[700],
    },
    shape,
    spacing,
};

const getHtmlTag = () => (typeof document !== 'undefined' ? document.documentElement : undefined);

export type Theme = typeof lightTheme;

/** Reads the CSS theme for callers that need color values in JavaScript. */
export const useTheme = () => {
    const [theme, setTheme] = useState<Theme & { isDarkMode: boolean }>(() => {
        const isDarkMode = getHtmlTag()?.classList.contains('dark') ?? false;
        return { ...(isDarkMode ? darkTheme : lightTheme), isDarkMode };
    });

    useEffect(() => {
        const htmlTag = getHtmlTag();
        if (!htmlTag) return;

        const updateTheme = () => {
            const styles = getComputedStyle(htmlTag);

            setTheme({
                isDarkMode: htmlTag.classList.contains('dark'),
                primary: styles.getPropertyValue('--primary'),
                primaryVariant: styles.getPropertyValue('--primary-variant'),
                secondary: styles.getPropertyValue('--secondary'),
                link: styles.getPropertyValue('--link-main'),
                error: styles.getPropertyValue('--error'),
                contrast: styles.getPropertyValue('--contrast'),
                neutral: {
                    primary: styles.getPropertyValue('--neutral-1'),
                    secondary: styles.getPropertyValue('--neutral-2'),
                    tertiary: styles.getPropertyValue('--neutral-3'),
                    quaternary: styles.getPropertyValue('--neutral-4'),
                    quinary: styles.getPropertyValue('--neutral-5'),
                },
                shape,
                spacing,
            });
        };

        updateTheme();

        const observer = new MutationObserver(updateTheme);
        observer.observe(htmlTag, { attributes: true, attributeFilter: ['class'] });
        return () => observer.disconnect();
    }, []);

    return theme;
};
