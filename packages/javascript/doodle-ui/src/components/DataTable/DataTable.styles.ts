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

export const dataTableWrapperClasses =
    'w-full border border-solid border-[var(--data-table-wrapper-border)] bg-surface shadow-none';
export const dataTableClasses = 'after:block after:h-[var(--prevent-vanishing-sticky-header)]';
export const dataTableHeaderClasses = '[&_tr]:border-0';
export const dataTableHeaderRowClasses = 'border-0';
export const dataTableHeadClasses = 'bg-surface-subtle text-main text-nowrap group relative z-10 overflow-x-clip';
export const dataTableRowClasses = 'bg-surface hover:bg-[var(--data-table-row-hover-fill)]';
export const dataTableSelectedRowClasses = 'shadow-[shadow:var(--data-table-row-selected)]';
export const dataTableClickableRowClasses =
    'focus:outline-none focus-visible:focus-ring focus-visible:bg-[var(--data-table-row-hover-fill)]';
export const dataTableCellClasses = 'text-left overflow-x-clip -outline-offset-2';

export const dataTableResizeIndicatorClasses = `resizer opacity-0 absolute top-0 right-0 w-1 bg-[var(--data-table-resize-fill)] cursor-col-resize select-none touch-none group-hover:opacity-100 group-[.isResizing~_&:hover]:opacity-0 group-[.isResizing~_&:hover]:cursor-default [th:has(~_.isResizing)_>_&]:!opacity-0 [th:has(~_.isResizing)_>_&]:cursor-default`;

export const dataTableActiveResizeIndicatorClasses = 'bg-[var(--data-table-resize-active-fill)] opacity-100';

export const dataTableStyles = {
    stickyHeader: 'sticky top-0 z-10 shadow-sm text-base',
    screenReader: 'sr-only',
    externalScroll: 'flex-auto',
    fillHeight: 'flex-1 min-h-0 overflow-auto',
    emptyWrapper: 'pb-0',
    fillContainer: 'h-full',
    fixedLayout: 'table-fixed',
    empty: 'h-full after:hidden',
    emptyHeader: 'h-px',
    resizingHead: 'isResizing',
    pointerRow: 'cursor-pointer',
    defaultRow: 'cursor-default',
    noData: 'h-24 text-center',
    pinDialogActions: 'flex justify-end gap-4',
};
