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

export const tokenReferenceClasses = 'grid gap-4 bg-surface p-4 text-main';
export const tokenReferenceControlsClasses = 'flex flex-wrap items-end gap-4';
export const tokenReferenceSearchClasses = 'grid min-w-64 flex-1 gap-1 text-sm font-medium';
export const tokenReferenceInputClasses =
    'rounded-md border border-control bg-surface px-3 py-2 text-sm text-main placeholder:text-form-placeholder focus:outline-none focus-visible:focus-ring';
export const tokenReferenceFilterGroupClasses = 'flex flex-wrap gap-1 rounded-md bg-surface-subtle p-1';

export const tokenReferenceFilterVariants = cva(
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

export const tokenReferenceSectionClasses = 'grid gap-2';
export const tokenReferenceHeadingClasses = 'font-heading text-lg font-bold';
export const tokenReferenceCountClasses = 'font-sans text-base font-normal text-muted';
export const tokenReferenceSummaryClasses = 'text-sm text-muted';
export const tokenReferenceTableWrapperClasses = 'overflow-x-auto rounded-lg border border-panel';
export const tokenReferenceTableClasses = 'w-full min-w-[48rem] table-fixed border-collapse text-left text-sm';
export const tokenReferenceHeadCellClasses =
    'sticky top-0 bg-surface-subtle px-3 py-2 text-xs font-semibold uppercase tracking-wide text-muted';
export const tokenReferenceRowClasses = 'border-t border-panel align-top';
export const tokenReferenceCellClasses = 'px-3 py-3';
export const tokenReferenceNameClasses = 'break-all font-mono text-sm font-semibold';
export const tokenReferenceMetaClasses = 'mt-1 block text-xs font-normal text-muted';
export const tokenReferenceValueClasses = 'grid grid-cols-[1.75rem_minmax(0,1fr)] items-start gap-2';
export const tokenReferenceValueTextClasses = 'grid min-w-0 gap-0.5';
export const tokenReferenceCodeClasses = 'break-all font-mono text-xs text-main';
export const tokenReferenceEmptyClasses = 'px-3 py-6 text-center text-muted';
