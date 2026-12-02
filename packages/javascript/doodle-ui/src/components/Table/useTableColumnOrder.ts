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

import type { DragEndEvent } from '@dnd-kit/core';
import { arrayMove } from '@dnd-kit/sortable';
import { useState } from 'react';

export const useTableColumnOrder = (initialColumnOrder: string[]) => {
    const [columnOrder, setColumnOrder] = useState(initialColumnOrder);

    const handleDragEnd = ({ active, over }: DragEndEvent) => {
        if (!over || active.id === over.id) return;

        setColumnOrder((order) => {
            const oldIndex = order.indexOf(String(active.id));
            const newIndex = order.indexOf(String(over.id));

            return oldIndex < 0 || newIndex < 0 ? order : arrayMove(order, oldIndex, newIndex);
        });
    };

    return { columnOrder, setColumnOrder, handleDragEnd };
};
