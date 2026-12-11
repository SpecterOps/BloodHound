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
import type { getDateAccessibilityProps } from './formatSpokenDate';

declare module '@tanstack/react-table' {
    interface ColumnMeta<TData extends import('@tanstack/react-table').RowData, TValue> {
        label?: string;
        enableDragging?: boolean;
        /** Formats the accessor's ISO string or Date. The date-time option includes local time. */
        dateAccessibility?: 'date-only' | 'date-time';
        /** Overrides dateAccessibility when the cell needs custom text or a fallback. */
        getCellAccessibilityProps?: (
            context: import('@tanstack/react-table').CellContext<TData, TValue>
        ) => ReturnType<typeof getDateAccessibilityProps>;
    }
}
