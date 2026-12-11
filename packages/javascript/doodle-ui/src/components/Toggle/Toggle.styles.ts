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

export const ToggleVariants = cva(
    [
        'inline-flex items-center justify-center gap-2 rounded border border-[var(--toggle-btn-border)] bg-[var(--toggle-btn-fill)] text-sm text-main transition-colors',
        '[&_svg]:pointer-events-none [&_svg]:size-4 [&_svg]:shrink-0',
        'hover:border-[var(--toggle-hover-border)] hover:bg-secondary hover:text-[var(--toggle-highlight-text)]',
        'focus:outline-none focus-visible:border-[var(--toggle-hover-border)] focus-visible:bg-secondary focus-visible:text-[var(--toggle-highlight-text)] focus-visible:focus-ring',
        'active:border-[var(--toggle-active-border)] active:bg-primary-variant active:text-[var(--toggle-highlight-text)]',
        'data-[state=on]:border-[var(--toggle-selected-border)] data-[state=on]:bg-primary data-[state=on]:text-[var(--toggle-highlight-text)]',
        'disabled:hover:data-[state=on]:text-[var(--toggle-highlight-text)]',
        'disabled:hover:text-[var(--toggle-disabled-hover-text)]',
        'disabled:cursor-not-allowed disabled:border-[var(--toggle-disabled-border)] disabled:bg-control-disabled disabled:text-disabled',
    ],
    {
        variants: {
            size: {
                sm: 'h-6 px-2 py-1',
                lg: 'h-10 px-2',
            },
        },
        defaultVariants: {
            size: 'sm',
        },
    }
);
