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

import { AnchorHTMLAttributes, FC } from 'react';
import { cn } from '../../utils';

/**
 * An accessibility "skip link" that lets keyboard and screen reader users jump straight to a
 * landmark (e.g. main content or the nav) instead of tabbing through every element before it.
 *
 * It stays visually hidden (`sr-only`) until it gets keyboard focus, then appears pinned to the
 * top-left corner above everything else. Render it as early as possible in the DOM so it is
 * among the first tab stops, and point `href` at the `id` of the element to skip to
 * (e.g. `href='#content-wrapper'`). If the target isn't natively focusable, give it
 * `tabIndex={-1}` so focus actually moves there.
 */

export const SkipLink: FC<AnchorHTMLAttributes<HTMLAnchorElement>> = ({ children, className, ...props }) => (
    <a
        className={cn(
            'sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-[10000]',
            'focus:rounded focus:bg-surface focus:px-4 focus:py-2 focus:text-primary focus:shadow-lg focus:focus-ring',
            className
        )}
        {...props}>
        {children}
    </a>
);
