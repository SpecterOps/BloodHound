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

const linkBaseClasses = 'inline-flex items-center rounded-sm focus:outline-none focus-visible:focus-ring';

// Links show no underline at rest. Hover, keyboard focus and press add it, in the matching state color.
export const styledLinkClasses = cn(
    'text-link no-underline underline-offset-1',
    'hover:underline hover:text-link-hover hover:decoration-link-hover',
    'active:underline active:text-primary active:decoration-primary',
    'dark:active:text-secondary-variant dark:active:decoration-secondary-variant',
    'focus-visible:underline focus-visible:decoration-2 focus-visible:underline-offset-2'
);

/** Link styles for an anchor that can't use `<Link>`, such as a mailto link or one that opens in the same tab. */
export const linkClasses = cn(linkBaseClasses, styledLinkClasses);

export const linkVariants = cva(linkBaseClasses, {
    variants: {
        variant: {
            styled: styledLinkClasses,
            unstyled: 'text-inherit no-underline',
        },
    },
    defaultVariants: {
        variant: 'styled',
    },
});

export const linkScreenReaderClasses = 'sr-only';
export const linkExternalIconClasses = 'ml-1.5 shrink-0 text-[0.85em] align-baseline';
