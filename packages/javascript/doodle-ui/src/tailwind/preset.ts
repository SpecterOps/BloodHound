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

import animate from 'tailwindcss-animate';
import defaultTheme from 'tailwindcss/defaultTheme';
import { common, palette } from './colors';
import { riskBadgeUtilityColors } from './riskBadge';

export default {
    theme: {
        fontFamily: {
            mono: defaultTheme.fontFamily.mono,
            sans: ['Figtree', '"Segoe UI"', 'Helvetica', 'Arial', 'sans-serif'],
            heading: ['"Nunito Sans"', '"Avenir Next"', '"Segoe UI"', 'Helvetica', 'Arial', 'sans-serif'],
        },
        container: {
            center: true,
            padding: '2rem',
            screens: {
                '2xl': '1400px',
                '3xl': '1920px',
            },
        },
        extend: {
            textColor: {
                main: 'var(--text-main)',
                muted: 'var(--text-muted)',
                disabled: 'var(--disabled)',
                // Status colors come in two roles:
                // - `text-{status}` is for text. It meets 4.5:1 on surface in both themes.
                // - `text-{status}-icon` is the brighter --status-*-main shade for icons and other graphics, and for
                //   large text. In light mode it is 3.3:1 to 3.9:1 on surface: enough for graphics (WCAG 1.4.11) and
                //   large text, not for body text.
                // Error is the one status with two text shades. `text-error` is the -main shade: unlike the other -main
                // shades it meets 4.5:1, so it is used for error messages on regular surfaces (form validation, load
                // failures). `text-error-strong` is the higher-contrast --status-error-text shade for error labels in
                // badges, alerts and status cells, the same role as `text-success`, `text-warning` and `text-info`.
                // DESIGN DECISION: `border-{status}` and `bg-{status}` use the -main shade, but `text-{status}` uses
                // the -text shade, so one name means two colors depending on the property. Consider renaming the
                // border and background utilities to match the -icon role.
                error: 'var(--status-error-main)',
                'error-strong': 'var(--status-error-text)',
                'error-icon': 'var(--status-error-main)',
                success: 'var(--status-success-text)',
                'success-icon': 'var(--status-success-main)',
                warning: 'var(--status-warning-text)',
                'warning-icon': 'var(--status-warning-main)',
                info: 'var(--status-info-text)',
                'info-icon': 'var(--status-info-main)',
                inverse: 'var(--text-inverse)',
                faint: 'var(--text-faint)',
                'form-placeholder': 'var(--form-placeholder-text)',
            },
            colors: {
                // Raw Doodle palette shades, such as bg-palette-indigo-800 or theme('colors.palette.grey.800').
                // Prefer a semantic token when one fits.
                palette: { ...palette, common },

                // These shades stay fixed in both themes. The neutral-50 through neutral-900 utilities follow the theme.
                'neutral-light-1': common.white,
                'neutral-light-2': palette.neutral.light[100],
                'neutral-light-3': palette.neutral.light[200],
                'neutral-light-4': palette.neutral.light[300],
                'neutral-light-5': palette.neutral.light[400],

                'neutral-dark-1': common.dark,
                'neutral-dark-2': palette.neutral.dark[400],
                'neutral-dark-3': palette.neutral.dark[500],
                'neutral-dark-4': palette.neutral.dark[600],
                'neutral-dark-5': palette.neutral.dark[700],

                // New color tokens:
                primary: 'var(--primary)',
                'primary-variant': 'var(--primary-variant)',

                secondary: 'var(--secondary)',
                'secondary-variant': 'var(--secondary-variant)',

                tertiary: 'var(--tertiary)',
                'tertiary-variant': 'var(--tertiary-variant)',

                disabled: 'var(--disabled)',

                // Shared control and surface tokens
                interactive: 'var(--interactive)',
                surface: 'var(--surface)',
                'surface-subtle': 'var(--surface-subtle)',
                'surface-hover': 'var(--surface-hover)',

                link: 'var(--link-main)',
                'link-hover': 'var(--link-hover)',

                'common-dark': 'var(--common-dark)',
                'common-black': 'var(--common-black)',
                'common-white': 'var(--common-white)',

                'neutral-50': 'var(--neutral-50)',
                'neutral-100': 'var(--neutral-100)',
                'neutral-200': 'var(--neutral-200)',
                'neutral-300': 'var(--neutral-300)',
                'neutral-400': 'var(--neutral-400)',
                'neutral-500': 'var(--neutral-500)',
                'neutral-600': 'var(--neutral-600)',
                'neutral-700': 'var(--neutral-700)',
                'neutral-800': 'var(--neutral-800)',
                'neutral-900': 'var(--neutral-900)',

                // elevation: 'var(--elevation-0)',
                'elevation-1': 'var(--elevation-1)',
                'elevation-2': 'var(--elevation-2)',
                'elevation-3': 'var(--elevation-3)',
                'elevation-4': 'var(--elevation-4)',
                'elevation-5': 'var(--elevation-5)',

                'chart-indigo': 'var(--chart-indigo)',
                'chart-green': 'var(--chart-green)',
                'chart-magenta': 'var(--chart-magenta)',
                'chart-brown': 'var(--chart-brown)',
                'chart-blue': 'var(--chart-blue)',
                'chart-teal': 'var(--chart-teal)',
                'chart-olive': 'var(--chart-olive)',
                'chart-slate': 'var(--chart-slate)',

                'bhe-main': 'var(--bhe-main)',
                'brand-orange': 'var(--brand-orange)',
                // 'sp-main': 'var(--sp-main)',
                'bhce-main': 'var(--bhce-main)',

                // 'brand-primary-dark-purple': 'var(--brand-primary-dark-purple)',
                // 'brand-primary-deep-purple': 'var(--brand-primary-deep-purple)',
                // 'brand-primary-medium-blue': 'var(--brand-primary-medium-blue)',
                // 'brand-primary-highlight-neon-blue': 'var(--brand-primary-highlight-neon-blue)',
                // 'brand-primary-highlight-orange': 'var(--brand-primary-highlight-orange)',
                // 'brand-secondary-medium-purple': 'var(--brand-secondary-medium-purple)',
                // 'brand-secondary-light-purple': 'var(--brand-secondary-light-purple)',
                // 'brand-secondary-light-blue-gray': 'var(--brand-secondary-light-blue-gray)',
                // 'brand-secondary-highlight-light-blue': 'var(--brand-secondary-highlight-light-blue)',
                // 'brand-secondary-highlight-green': 'var(--brand-secondary-highlight-green)',

                // 'input-border-hover': 'var(--input-border-hover)',

                'dropdown-trigger-border': 'var(--dropdown-trigger-border)',
                'dropdown-popover-border': 'var(--dropdown-popover-border)',
                'dropdown-popover-fill': 'var(--dropdown-popover-fill)',
                'dropdown-option-hover-fill': 'var(--dropdown-option-hover-fill)',
                'dropdown-option-disabled-fill': 'var(--dropdown-option-disabled-fill)',
                'dropdown-tooltip-fill': 'var(--dropdown-tooltip-fill)',

                // 'sidenav-bg': 'var(--sidenav-bg)',
                // 'sidenav-bg-hover': 'var(--sidenav-bg-hover)',
                // 'sidenav-bg-active': 'var(--sidenav-bg-active)',
                // 'nav-control-btn': 'var(--nav-control-btn)',
                // 'nav-control-btn-hover': 'var(--nav-control-btn-hover)',
                // 'nav-control-btn-focus': 'var(--nav-control-btn-focus)',
                // 'nav-item-default': 'var(--nav-item-default)',
                // 'nav-item-hover': 'var(--nav-item-hover)',
                // 'nav-item-active': 'var(--nav-item-active)',

                // 'platform-badge-bg': 'var(--platform-badge-bg)',

                // 'edge-color': 'var(--edge-color)',
                // 'edge-label-bg': 'var(--edge-label-bg)',
                // 'edge-label-text': 'var(--edge-label-text)',

                icon: 'var(--icon)',
                // 'icon-contrast': 'var(--icon-contrast)',
                // divider: 'var(--divider)',

                // 'risk-mitigated': 'var(--risk-mitigated)',
                // 'risk-accepted': 'var(--risk-accepted)',
            },
            backgroundColor: {
                'control-disabled': 'var(--button-disabled-fill)',
                'border-control': 'var(--border-control)',
                'error-fill': 'var(--status-error-fill)',
                'success-fill': 'var(--status-success-fill)',
                'warning-fill': 'var(--status-warning-fill)',
                'info-fill': 'var(--status-info-fill)',
                'indeterminate-fill': 'var(--status-indeterminate-fill)',
                ...riskBadgeUtilityColors('fill'),
            },
            borderColor: {
                control: 'var(--border-control)',
                panel: 'var(--card-border)',
                'input-disabled': 'var(--input-border-disabled)',
                error: 'var(--status-error-main)',
                success: 'var(--status-success-main)',
                warning: 'var(--status-warning-main)',
                ...riskBadgeUtilityColors('border'),
            },
            keyframes: {
                'progress-indeterminate': {
                    from: { transform: 'translateX(-100%)' },
                    to: { transform: 'translateX(300%)' },
                },
                'loading-spinner-rotate': {
                    from: { transform: 'rotate(0deg)' },
                    to: { transform: 'rotate(360deg)' },
                },
                'loading-spinner-dash': {
                    '0%': { '--doodle-spinner-start': '0deg', '--doodle-spinner-sweep': '3deg' },
                    '50%': { '--doodle-spinner-start': '45deg', '--doodle-spinner-sweep': '285deg' },
                    '100%': { '--doodle-spinner-start': '357deg', '--doodle-spinner-sweep': '3deg' },
                },
                'accordion-down': {
                    from: { height: '0' },
                    to: { height: 'var(--radix-accordion-content-height)' },
                },
                'accordion-up': {
                    from: { height: 'var(--radix-accordion-content-height)' },
                    to: { height: '0' },
                },
                'fade-in': {
                    from: {
                        opacity: '0',
                    },
                    to: {
                        opacity: '1',
                    },
                },
                'fade-out': {
                    from: {
                        opacity: '1',
                    },
                    to: {
                        opacity: '0',
                    },
                },
            },
            animation: {
                'progress-indeterminate': 'progress-indeterminate 1.5s linear infinite',
                'loading-spinner':
                    'loading-spinner-rotate 1.4s linear infinite, loading-spinner-dash 1.4s ease-in-out infinite',
                'accordion-down': 'accordion-down 0.2s ease-out',
                'accordion-up': 'accordion-up 0.2s ease-out',
                'fade-in': 'fade-in 300ms ease-out forwards',
                'fade-out': 'fade-out 300ms ease-out forwards',
            },
            boxShadow: {
                inner1xl: '0px 1px 2px 0px rgba(0, 0, 0, 0.2) inset',
                'outer-1': '0px 1px 2px 0px rgba(0, 0, 0, 0.2)',
                'outer-2': '0px 2px 2px 0px rgba(0, 0, 0, 0.3)',
            },
            fontSize: {
                'headline-1': '2.125rem',
                'headline-2': '1.5rem',
                'headline-3': '1.25rem',
                base: '1rem',
                body: '1rem',
                'body-2': '0.875rem',
                sm: '0.875rem',
                button: '0.875rem',
                caption: '0.75rem',
                eyeline: '0.625rem',
            },
        },
    },
    plugins: [animate],
    safelist: [
        {
            pattern:
                /(bg|text|border|w|ring|ring-offset)-(primary|secondary|accent|contrast|link|error|tertiary|neutral|checkbox|base|headline|button|caption|eyeline|body|az|group|ou|computer|user|container|meta|domain|default|gpo|aiaca|root-ca|enterprise-ca|nt-auth-store|cert-template|issuance-policy|az-function-app|faint)/,
        },
        {
            pattern: /(w|top|left)-(0|px|[1-9][0-9]?|-[1-9][0-9]?)/, // Safelist padding values including 0, px, and positive/negative numbers
        },
    ],
};
