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

export const legacyRootClasses = 'grid gap-4 bg-surface p-4 text-main';
export const legacyControlsClasses = 'flex flex-wrap items-end gap-4';
export const legacySearchLabelClasses = 'grid min-w-64 flex-1 gap-1 text-sm font-medium';
export const legacySearchInputClasses =
    'rounded-md border border-control bg-surface px-3 py-2 text-sm text-main placeholder:text-form-placeholder focus:outline-none focus-visible:focus-ring';
export const legacyFilterGroupClasses = 'flex flex-wrap gap-1 rounded-md bg-surface-subtle p-1';

export const legacyFilterButtonVariants = cva(
    'rounded px-3 py-1.5 text-sm transition-colors focus:outline-none focus-visible:focus-ring',
    {
        variants: {
            selected: {
                true: 'bg-primary text-inverse',
                false: 'text-main hover:bg-surface-hover',
            },
        },
    }
);

export const legacyToggleLabelClasses = 'flex items-center gap-2 text-sm';
export const legacySummaryClasses = 'flex flex-wrap items-center gap-2 text-sm text-muted';
export const legacyTableWrapperClasses = 'overflow-x-auto rounded-lg border border-panel';
export const legacyTableClasses = 'w-full min-w-[56rem] border-collapse text-left text-sm';
export const legacyHeadCellClasses =
    'sticky top-0 bg-surface-subtle px-3 py-2 text-xs font-semibold uppercase tracking-wide text-muted';
export const legacyRowClasses = 'border-t border-panel align-top';
export const legacyCellClasses = 'px-3 py-3';
export const legacyNameClasses = 'break-all font-mono text-sm font-semibold';
export const legacyReplacementClasses = 'break-all font-mono text-sm text-main';
export const legacyNoteClasses = 'mt-1 block text-xs text-muted';
export const legacyEmptyClasses = 'px-3 py-6 text-center text-muted';

export const consolidationListClasses =
    'grid grid-cols-[repeat(auto-fill,minmax(min(100%,15rem),1fr))] gap-3 bg-surface p-4 text-main';
export const consolidationCardClasses = 'grid content-start gap-1.5 rounded-lg border border-panel p-3';
export const consolidationTitleClasses = 'text-sm font-semibold';
export const consolidationNamesClasses = 'break-words font-mono text-xs text-muted';

export const legacyResultVariants = cva(
    'inline-flex whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-semibold',
    {
        variants: {
            result: {
                same: 'bg-success-fill text-success',
                changed: 'bg-warning-fill text-warning',
                removed: 'bg-elevation-3 text-muted',
                new: 'bg-info-fill text-info',
            },
        },
    }
);
