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
import { common, palette } from '../../../tailwind/colors';

/** A checkerboard sits under every chip so translucent colors read as translucent. */
export const swatchCheckerboardStyle = {
    backgroundColor: common.white,
    backgroundImage: `conic-gradient(${palette.neutral.light[300]} 25%, transparent 0 50%, ${palette.neutral.light[300]} 0 75%, transparent 0)`,
    backgroundSize: '0.75rem 0.75rem',
};

export const swatchChipVariants = cva('relative flex shrink-0 overflow-hidden rounded border border-neutral-500', {
    variants: {
        size: {
            sm: 'h-7 w-7',
            md: 'h-10 w-16',
            lg: 'h-16 w-full',
        },
    },
    defaultVariants: { size: 'md' },
});

export const swatchHalfClasses = 'flex flex-1 items-center justify-center text-lg font-bold';

/** Shown in place of a color when there is none, such as `inherit` or a class that generated no CSS. */
export const swatchEmptyClasses =
    'flex flex-1 items-center justify-center bg-surface text-[0.625rem] font-medium uppercase tracking-wide text-muted';

export const swatchPairClasses = 'flex items-center gap-2';
export const swatchValueListClasses = 'grid gap-0.5 text-xs';
export const swatchValueClasses = 'whitespace-nowrap font-mono text-xs text-main';
export const swatchThemeLabelClasses = 'text-muted';
