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

import {
    multiSelectContentSurfaceClasses,
    multiSelectLoadingRowsClasses,
    multiSelectRowStyles,
    multiSelectSearchIconClasses,
    multiSelectSearchInputClasses,
    multiSelectSearchRowClasses,
    multiSelectStateRowClasses,
    multiSelectStyles,
} from '../MultiSelect/MultiSelect.styles';
import { cn } from '../utils';

export const comboboxStyles = {
    trigger: 'disabled:ring-0 aria-[invalid=true]:ring-0',
    // Above Drawer (z-[1403]) and Dialog content (z-[1500]) so the popup is visible when nested in them.
    positioner: 'z-[1500] w-[var(--anchor-width)]',
    dialogPortal: 'contents',
    popup: cn(multiSelectContentSurfaceClasses, 'shadow outline-none'),
    searchRow: multiSelectSearchRowClasses,
    searchIcon: multiSelectSearchIconClasses,
    searchInput: multiSelectSearchInputClasses,
    error: multiSelectStyles.error,
    scrollArea: multiSelectStyles.scrollArea,
    list: cn(multiSelectStyles.optionsList, 'flex flex-col gap-2 empty:p-0'),
    option: cn(
        multiSelectRowStyles,
        multiSelectStyles.optionText,
        'min-h-[34px] justify-between data-[disabled]:cursor-not-allowed data-[disabled]:bg-[color:var(--button-disabled-fill)] data-[disabled]:text-disabled',
        '[&:not([data-disabled])]:cursor-pointer [&:not([data-disabled])]:data-[highlighted]:bg-secondary [&:not([data-disabled])]:data-[highlighted]:text-inverse'
    ),
    optionLabel: multiSelectStyles.optionLabel,
    check: 'shrink-0',
    loadingRow: multiSelectLoadingRowsClasses,
    loadingIndicator: 'size-4 shrink-0',
    loadingSkeleton: multiSelectStyles.loadingSkeleton,
    stateRow: multiSelectStateRowClasses,
};
