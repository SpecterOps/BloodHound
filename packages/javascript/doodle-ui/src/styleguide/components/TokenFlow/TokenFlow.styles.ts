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

export const tokenFlowClasses = 'grid gap-6 rounded-lg bg-surface-subtle p-4 text-main';
export const tokenFlowLaneClasses = 'grid gap-2';
export const tokenFlowLaneTitleClasses = 'text-sm font-semibold';
export const tokenFlowStepsClasses = 'grid gap-2 lg:grid-cols-[repeat(4,minmax(0,1fr)_auto)_minmax(0,1fr)]';
export const tokenFlowArrowClasses =
    'flex shrink-0 items-center justify-center text-lg text-muted lg:w-6 [&>span]:rotate-90 lg:[&>span]:rotate-0';

export const tokenFlowStepVariants = cva('grid min-w-0 flex-1 content-start gap-1 rounded-md border p-3', {
    variants: {
        skipped: {
            true: 'border-dashed border-elevation-5 bg-transparent text-muted',
            false: 'border-panel bg-surface',
        },
    },
    defaultVariants: { skipped: false },
});

export const tokenFlowFileClasses = 'text-xs font-semibold uppercase tracking-wide text-muted';
export const tokenFlowCodeClasses = 'whitespace-pre-wrap font-mono text-xs [overflow-wrap:anywhere]';
export const tokenFlowResultClasses = 'flex flex-wrap items-center gap-2';
