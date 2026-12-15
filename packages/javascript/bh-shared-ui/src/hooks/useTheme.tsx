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
import { useCallback, useEffect, useMemo, useState } from 'react';

const spacingScalar = 8;
const spacing = (value: number = 1) => value * spacingScalar;

const shape = { borderRadius: 8 };

export type Theme = {
    primary: string;
    primaryVariant: string;
    secondary: string;
    link: string;
    error: string;
    contrast: string;
    neutral: { primary: string; secondary: string; tertiary: string; quaternary: string; quinary: string };
    shape: typeof shape;
    spacing: typeof spacing;
};

// BED-10952 sources the remaining primary, secondary, and link defaults from Doodle.
export const lightTheme: Theme = {
    primary: '#33318F',
    primaryVariant: lightThemeColors.primary.variant,
    secondary: '#1A300F',
    link: '#1A300F',
    error: lightThemeColors.status.error.main,
    contrast: commonColors.black,
    neutral: {
        primary: commonColors.white,
        secondary: neutralColors.light[100],
        tertiary: neutralColors.light[200],
        quaternary: neutralColors.light[300],
        quinary: neutralColors.light[400],
    },
    shape,
    spacing,
};

export const darkTheme: Theme = {
    primary: '#33318F',
    primaryVariant: darkThemeColors.primary.variant,
    secondary: '#1A300F',
    link: '#99A3FF',
    error: darkThemeColors.status.error.main,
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

const ThemeCSSVars = {
    primary: '--primary',
    primaryVariant: '--primary-variant',
    secondary: '--secondary',
    link: '--link',
    error: '--status-error-main',
    contrast: '--contrast',
    neutral: {
        primary: '--neutral-1',
        secondary: '--neutral-2',
        tertiary: '--neutral-3',
        quaternary: '--neutral-4',
        quinary: '--neutral-5',
    },
};

const observerOptions = {
    attributes: true,
    attributeFilter: ['class'],
};

/**
 * React hook that syncs the application's theme with CSS variables
 * defined on the `<html>` element.
 *
 * Whenever the `<html>` class list changes (e.g., switching themes), the
 * hook re-reads the CSS variables and dark-mode status, updating the returned theme object.
 */
export const useTheme = () => {
    const htmlTag = getHtmlTag();

    const [isDarkMode, setIsDarkMode] = useState(htmlTag?.classList.contains('dark') ?? false);
    const [theme, setTheme] = useState<Theme>(isDarkMode ? darkTheme : lightTheme);

    const updateTheme = useCallback(() => {
        const htmlTag = getHtmlTag();
        if (!htmlTag) return;

        const computedStyles = getComputedStyle(htmlTag);

        const neutralPrimary = computedStyles.getPropertyValue(ThemeCSSVars.neutral.primary);
        const neutralSecondary = computedStyles.getPropertyValue(ThemeCSSVars.neutral.secondary);
        const neutralTertiary = computedStyles.getPropertyValue(ThemeCSSVars.neutral.tertiary);
        const neutralQuaternary = computedStyles.getPropertyValue(ThemeCSSVars.neutral.quaternary);
        const neutralQuinary = computedStyles.getPropertyValue(ThemeCSSVars.neutral.quinary);

        const primary = computedStyles.getPropertyValue(ThemeCSSVars.primary);
        const primaryVariant = computedStyles.getPropertyValue(ThemeCSSVars.primaryVariant);
        const secondary = computedStyles.getPropertyValue(ThemeCSSVars.secondary);

        const link = computedStyles.getPropertyValue(ThemeCSSVars.link);
        const error = computedStyles.getPropertyValue(ThemeCSSVars.error);
        const contrast = computedStyles.getPropertyValue(ThemeCSSVars.contrast);

        setIsDarkMode(htmlTag.classList.contains('dark'));
        setTheme({
            primary,
            primaryVariant,
            secondary,
            link,
            error,
            contrast,
            neutral: {
                primary: neutralPrimary,
                secondary: neutralSecondary,
                tertiary: neutralTertiary,
                quaternary: neutralQuaternary,
                quinary: neutralQuinary,
            },
            shape,
            spacing,
        });
    }, []);

    const mutationCallback = useCallback(
        (mutationsList: MutationRecord[]) => {
            for (const mutation of mutationsList) {
                if (mutation.type === 'attributes' && mutation.attributeName === 'class') updateTheme();
            }
        },
        [updateTheme]
    );

    useEffect(() => {
        const htmlTag = getHtmlTag();
        if (!htmlTag) return;

        // Sync CSS variables immediately on mount so the initial theme reflects
        // the real computed values rather than the hardcoded lightTheme / darkTheme objects.
        updateTheme();

        const observer = new MutationObserver(mutationCallback);

        observer.observe(htmlTag, observerOptions);

        return () => {
            observer.disconnect();
        };
    }, [mutationCallback, updateTheme]);

    return useMemo(() => ({ ...theme, isDarkMode }), [theme, isDarkMode]);
};
