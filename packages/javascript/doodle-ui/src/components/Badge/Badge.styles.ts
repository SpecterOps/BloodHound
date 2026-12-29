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
import { cva } from 'class-variance-authority';
import { cn } from '../utils';

const badgeBaseClasses = cn(
    'inline-flex min-w-16 items-center justify-center',
    'rounded px-2 py-1',
    'text-base text-main'
);

export const BadgeVariants = cva(badgeBaseClasses, {
    variants: {
        variant: {
            fill: 'bg-[var(--badge-fill)]',
            outline: cn(
                'border border-[var(--badge-outline)] bg-[var(--badge-grey-fill)]',
                '[&>span>svg]:text-[var(--badge-outline)]'
            ),
        },
        // DESIGN DECISION: two overlapping color sets. red, orange and green sit beside error, warning and success.
        // Their outlines already match the status colors (except orange in dark mode: #FFCC80 vs #FF9800), but their
        // fills differ: red fill is #EF9A9A light / #D32F2F dark, error fill is #B44641 light / #5F2120 dark.
        // Decide whether badges should name colors by meaning (status) or by hue, and keep one set.
        color: {
            primary: '[--badge-fill:var(--badge-primary-fill)] [--badge-outline:var(--badge-primary-outline)]',
            secondary: '[--badge-fill:var(--badge-secondary-fill)] [--badge-outline:var(--badge-secondary-outline)]',
            grey: '[--badge-fill:var(--badge-grey-fill)] [--badge-outline:var(--badge-grey-outline)]',
            red: '[--badge-fill:var(--badge-red-fill)] [--badge-outline:var(--badge-red-outline)]',
            orange: '[--badge-fill:var(--badge-orange-fill)] [--badge-outline:var(--badge-orange-outline)]',
            green: '[--badge-fill:var(--badge-green-fill)] [--badge-outline:var(--badge-green-outline)]',
            blue: '[--badge-fill:var(--badge-blue-fill)] [--badge-outline:var(--badge-blue-outline)]',
            error: '[--badge-fill:var(--badge-error-fill)] [--badge-outline:var(--status-error-main)]',
            warning: '[--badge-fill:var(--badge-warning-fill)] [--badge-outline:var(--status-warning-main)]',
            success: '[--badge-fill:var(--badge-success-fill)] [--badge-outline:var(--status-success-main)]',
            disabled: '[--badge-fill:var(--neutral-500)] [--badge-outline:var(--neutral-500)]',
        },
        iconPosition: {
            left: 'flex-row',
            right: 'flex-row-reverse',
        },
        hasIcon: {
            true: 'gap-2',
            false: '',
        },
    },
    compoundVariants: [{ variant: 'outline', color: 'grey', className: '[&>span>svg]:text-inherit' }],
    defaultVariants: {
        variant: 'outline',
        color: 'grey',
    },
});

export const badgeIconClasses = cn('badge-icon flex shrink-0 items-center', '[&>svg]:h-3 [&>svg]:w-3');

export const badgeLabelClasses = 'badge-label translate-y-[1px]';
