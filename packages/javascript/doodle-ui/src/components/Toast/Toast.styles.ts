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

// Fixed to the top-right of the screen. z-[1601] keeps toasts above dialogs and drawers, matching the notistack container.
export const toastViewportClasses =
    'pointer-events-none fixed right-4 top-4 z-[1601] w-[calc(100vw-2rem)] max-w-sm outline-none';

// Adapted from shadcn's Base UI toast, translated to Tailwind 3 and flipped so the deck hangs from the top edge.
// Collapsed toasts peek out below the frontmost one; hovering or focusing the viewport expands them into a list.
export const toastRootVariants = cva(
    cn(
        'pointer-events-auto absolute right-0 top-0 z-[calc(1000-var(--toast-index))] w-full origin-top select-none rounded shadow-lg outline-none will-change-transform',
        'focus-visible:focus-ring',
        '[--gap:0.75rem] [--height:var(--toast-frontmost-height,var(--toast-height))] [--offset-y:calc(var(--toast-offset-y)+calc(var(--toast-index)*var(--gap))+var(--toast-swipe-movement-y))] [--peek:0.75rem] [--scale:calc(max(0,1-(var(--toast-index)*0.1)))] [--shrink:calc(1-var(--scale))]',
        'h-[var(--height)] [transform:translateX(var(--toast-swipe-movement-x))_translateY(calc(var(--toast-swipe-movement-y)+(var(--toast-index)*var(--peek))+(var(--shrink)*var(--height))))_scale(var(--scale))] [transition:transform_500ms_cubic-bezier(0.22,1,0.36,1),opacity_500ms,height_150ms]',
        // Fills the gap above each toast so the stack stays expanded while the pointer moves between toasts.
        "after:absolute after:bottom-full after:left-0 after:h-[calc(var(--gap)+1px)] after:w-full after:content-['']",
        'data-[expanded]:h-[var(--toast-height)] data-[expanded]:[transform:translateX(var(--toast-swipe-movement-x))_translateY(var(--offset-y))]',
        'data-[limited]:opacity-0 data-[starting-style]:[transform:translateY(-150%)]',
        '[&[data-ending-style]:not([data-limited]):not([data-swipe-direction])]:[transform:translateY(-150%)]',
        'data-[ending-style]:data-[swipe-direction=up]:[transform:translateY(calc(var(--toast-swipe-movement-y)-150%))]',
        'data-[ending-style]:data-[swipe-direction=down]:[transform:translateY(calc(var(--toast-swipe-movement-y)+150%))]',
        'data-[ending-style]:data-[swipe-direction=left]:[transform:translateX(calc(var(--toast-swipe-movement-x)-150%))_translateY(var(--offset-y))]',
        'data-[ending-style]:data-[swipe-direction=right]:[transform:translateX(calc(var(--toast-swipe-movement-x)+150%))_translateY(var(--offset-y))]',
        // With reduced motion, only opacity transitions: toasts fade in, and stack and close without sliding.
        'motion-reduce:[transition:opacity_200ms] motion-reduce:data-[ending-style]:opacity-0 motion-reduce:data-[starting-style]:opacity-0'
    ),
    {
        variants: {
            // Matches the Alert fill so toasts tucked behind the frontmost one keep their color.
            variant: {
                default: 'bg-status-indeterminate-fill',
                error: 'bg-status-error-fill',
                info: 'bg-status-info-fill',
                success: 'bg-status-success-fill',
                warning: 'bg-status-warning-fill',
                loading: 'bg-status-indeterminate-fill',
            },
        },
        defaultVariants: {
            variant: 'default',
        },
    }
);

export const toastContentClasses =
    'h-full overflow-hidden transition-opacity duration-200 [transition-timing-function:cubic-bezier(0.22,1,0.36,1)] data-[behind]:opacity-0 data-[expanded]:opacity-100';

export const toastAlertClasses = 'h-full';
