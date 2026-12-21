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

export const MultiSelectTriggerVariants = cva(
    [
        'flex h-10 w-full items-center justify-between rounded px-[14px] py-2 text-base font-normal leading-6 tracking-[0.15px]',
        'focus:outline-none focus-visible:focus-ring',
        'enabled:hover:bg-secondary enabled:hover:text-inverse',
        'data-[state=open]:bg-primary data-[state=open]:text-inverse',
        'disabled:cursor-not-allowed disabled:border disabled:border-input-disabled disabled:bg-[var(--input-disabled-fill)] disabled:text-disabled',
        'aria-[invalid=true]:[&>svg]:text-main aria-[invalid=true]:border aria-[invalid=true]:border-status-error-main aria-[invalid=true]:bg-surface aria-[invalid=true]:text-form-placeholder aria-[invalid=true]:enabled:hover:border-status-error-main aria-[invalid=true]:enabled:hover:bg-surface aria-[invalid=true]:data-[state=open]:bg-surface aria-[invalid=true]:enabled:hover:text-form-placeholder aria-[invalid=true]:data-[state=open]:text-form-placeholder aria-[invalid=true]:[&:enabled:hover>svg]:text-main aria-[invalid=true]:[&[data-state=open]>svg]:text-main',
    ],
    {
        variants: {
            variant: {
                outlined:
                    'ring-1 ring-[var(--input-border-default)] bg-surface text-form-placeholder [&>svg]:text-main [&:enabled:hover>svg]:text-inverse [&[data-state=open]>svg]:text-inverse',
                filled: 'bg-primary text-inverse',
            },
        },
        defaultVariants: {
            variant: 'filled',
        },
    }
);

export const multiSelectRowStyles = 'flex w-full items-center gap-2 rounded-lg p-2';

export const multiSelectInteractiveRowStyles = cn(
    'group cursor-pointer hover:bg-secondary hover:text-inverse',
    '[&:has(:focus-visible)]:ring-0 [&:has(:focus-visible)]:ring-offset-0 [&:has(:focus-visible)]:outline [&:has(:focus-visible)]:outline-2',
    '[&:has(:focus-visible)]:outline-offset-2 [&:has(:focus-visible)]:outline-interactive'
);

// Override Checkbox hover styles because the entire MultiSelect row owns the hover state.
// While the row is highlighted (bg-secondary), the checkbox inverts so it contrasts with the highlight:
// unchecked/indeterminate use the inverse text color, checked fills with the inverse color and shows a secondary check.
export const multiSelectCheckboxStyles = cn(
    'enabled:data-[state=unchecked]:!border-[color:var(--input-border-default)]',
    'group-hover:enabled:!border-current',
    'group-hover:enabled:data-[state=checked]:!border-[color:var(--text-inverse)] group-hover:enabled:data-[state=checked]:!bg-[color:var(--text-inverse)] group-hover:enabled:data-[state=checked]:!text-secondary',
    'group-hover:enabled:data-[state=indeterminate]:!bg-transparent group-hover:enabled:data-[state=indeterminate]:!text-inverse'
);

// Controls the default, unhovered partial-selection appearance.
export const multiSelectIndeterminateCheckboxStyles =
    'enabled:data-[state=indeterminate]:!border-control enabled:data-[state=indeterminate]:!bg-[var(--checkbox-unchecked-fill)] enabled:data-[state=indeterminate]:!text-[var(--border-control)]';

export const multiSelectCaretClasses = 'ml-2 shrink-0 transition-transform duration-200';

export const multiSelectLoadingRowsClasses = 'flex items-center gap-2 mx-1 p-2 py-2';

export const multiSelectStateRowClasses = 'px-3 py-2 text-center text-main';

export const multiSelectContentSurfaceClasses = 'rounded-lg bg-[var(--select-content-fill)] p-0 text-main';

export const multiSelectContentClasses = cn('w-[var(--radix-popover-trigger-width)]', multiSelectContentSurfaceClasses);

export const multiSelectSearchRowClasses = 'flex items-center gap-0 p-2';

export const multiSelectSearchIconClasses = 'size-3.5 shrink-0 text-main';

export const multiSelectSearchInputClasses = cn(
    'h-6 border-none bg-transparent px-2 text-main leading-4',
    'placeholder:text-form-placeholder',
    'focus-visible:outline-none focus-visible:ring-0 focus-visible:ring-offset-0'
);

export const multiSelectStyles = {
    triggerLabel: 'truncate',
    openCaret: 'rotate-180',
    optionWrapper: 'p-1',
    optionText: 'text-base font-normal leading-4',
    disabledRow: 'cursor-not-allowed bg-control-disabled text-disabled',
    optionLabel: 'min-w-0 flex-1 truncate text-inherit',
    loadingSkeleton: 'h-4 flex-1',
    error: 'px-3 py-2 text-status-error-main',
    scrollArea: 'max-h-60 [&_[data-radix-scroll-area-viewport]]:max-h-60',
    optionsList: 'p-1 pr-2',
};
