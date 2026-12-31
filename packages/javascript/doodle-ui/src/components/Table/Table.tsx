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

import * as React from 'react';

import { type DragMoveEvent, useDndContext, useDndMonitor } from '@dnd-kit/core';
import { hasSortableData, useSortable } from '@dnd-kit/sortable';
import { CSS, useIsomorphicLayoutEffect } from '@dnd-kit/utilities';
import { faGripVertical } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { Cell, Header } from '@tanstack/react-table';
import { getDateAccessibilityProps, setBrailleLabel } from '../../accessibility';
import '../../tanstack-table';
import { IconButton } from '../IconButton';
import { cn } from '../utils';
import {
    tableBodyClasses,
    tableCaptionClasses,
    tableCellClasses,
    tableClasses,
    tableContainerClasses,
    tableContainerOverflowClasses,
    tableDragHandleClasses,
    tableDragHandleCursorClasses,
    tableDraggingCellClasses,
    tableFooterClasses,
    tableHeadClasses,
    tableHeadContentClasses,
    tableHeaderClasses,
    tableRowClasses,
} from './Table.styles';

type TableDragDelta = { x: number; y: number };

const TableDragContext = React.createContext<{
    dragDeltas: React.MutableRefObject<Map<string, TableDragDelta>>;
    columnTransforms: ReadonlyMap<string, string>;
    setColumnTransform: (columnId: string, transform?: string) => void;
} | null>(null);

const TableDragMonitor = ({ onMove, onReset }: { onMove: (event: DragMoveEvent) => void; onReset: () => void }) => {
    useDndMonitor({ onDragMove: onMove, onDragEnd: onReset, onDragCancel: onReset });
    return null;
};

const Table = React.forwardRef<
    HTMLTableElement,
    React.HTMLAttributes<HTMLTableElement> & { disableDefaultOverflowAuto?: boolean; tableContainerClassName?: string }
>(({ className, disableDefaultOverflowAuto, tableContainerClassName, ...props }, ref) => {
    const { active } = useDndContext();
    const dragDeltas = React.useRef(new Map<string, TableDragDelta>());
    const [columnTransforms, setColumnTransforms] = React.useState(new Map<string, string>());
    const setColumnTransform = React.useCallback((columnId: string, transform?: string) => {
        setColumnTransforms((current) => {
            if (current.get(columnId) === transform) return current;

            const next = new Map(current);
            if (transform === undefined) next.delete(columnId);
            else next.set(columnId, transform);
            return next;
        });
    }, []);

    const recordDragDelta = ({ active, delta }: DragMoveEvent) => {
        if (typeof active.id === 'string') {
            dragDeltas.current.set(active.id, delta);
        }
    };
    const resetDragDeltas = () => dragDeltas.current.clear();

    return (
        <TableDragContext.Provider value={{ dragDeltas, columnTransforms, setColumnTransform }}>
            {hasSortableData(active) && <TableDragMonitor onMove={recordDragDelta} onReset={resetDragDeltas} />}
            <div
                className={cn(
                    tableContainerClasses,
                    !disableDefaultOverflowAuto && tableContainerOverflowClasses,
                    tableContainerClassName
                )}>
                <table ref={ref} className={cn(tableClasses, className)} {...props} />
            </div>
        </TableDragContext.Provider>
    );
});
Table.displayName = 'Table';

const TableHeader = React.forwardRef<HTMLTableSectionElement, React.HTMLAttributes<HTMLTableSectionElement>>(
    ({ className, ...props }, ref) => <thead ref={ref} className={cn(tableHeaderClasses, className)} {...props} />
);
TableHeader.displayName = 'TableHeader';

const TableBody = React.forwardRef<HTMLTableSectionElement, React.HTMLAttributes<HTMLTableSectionElement>>(
    ({ className, ...props }, ref) => <tbody ref={ref} className={cn(tableBodyClasses, className)} {...props} />
);
TableBody.displayName = 'TableBody';

const TableFooter = React.forwardRef<HTMLTableSectionElement, React.HTMLAttributes<HTMLTableSectionElement>>(
    ({ className, ...props }, ref) => <tfoot ref={ref} className={cn(tableFooterClasses, className)} {...props} />
);
TableFooter.displayName = 'TableFooter';

const TableRow = React.forwardRef<HTMLTableRowElement, React.HTMLAttributes<HTMLTableRowElement>>(
    ({ className, ...props }, ref) => <tr ref={ref} className={cn(tableRowClasses, className)} {...props} />
);
TableRow.displayName = 'TableRow';

interface TableHeadProps<TData, TValue> extends React.ThHTMLAttributes<HTMLTableCellElement> {
    header?: Header<TData, TValue>;
    // True when table level and column level drag and drop enabled.
    enableDragging?: boolean;
}

const TableHead = React.forwardRef(function TableHead<TData, TValue>(
    { className, header, enableDragging = true, style: propsStyle, ...props }: TableHeadProps<TData, TValue>,
    ref: React.ForwardedRef<HTMLTableCellElement>
) {
    const columnId = header?.column.id;
    const setColumnTransform = React.useContext(TableDragContext)?.setColumnTransform;
    const { attributes, isDragging, listeners, setNodeRef, transform } = useSortable({
        id: columnId ?? '',
        disabled: !enableDragging,
    });
    const translation = CSS.Translate.toString(transform);

    // Share the translation resolved by the header's SortableContext without registering cells as sortable nodes.
    useIsomorphicLayoutEffect(() => {
        if (!setColumnTransform || columnId === undefined || translation === undefined) return;

        setColumnTransform(columnId, translation);
        return () => setColumnTransform(columnId);
    }, [columnId, setColumnTransform, translation]);

    const headerStyle: React.CSSProperties = {
        opacity: isDragging ? 0.8 : 1,
        position: 'relative',
        transform: translation,
        borderRadius: isDragging ? '4px 4px 0 0' : '',
    };

    const zIndex = isDragging ? 40 : header?.column.getIsPinned() ? 30 : 1;
    const leftValue = isDragging && header?.column.getIsPinned() ? 'initial' : '';
    return (
        <th
            ref={setNodeRef}
            className={cn(tableHeadClasses, className, isDragging ? tableDraggingCellClasses : '')}
            {...props}
            style={{
                ...headerStyle,
                ...propsStyle,
                zIndex: zIndex,
                left: leftValue,
            }}>
            <div ref={ref} className={tableHeadContentClasses}>
                {enableDragging && header?.id !== 'empty-column' && (
                    <IconButton
                        aria-label='Drag to reorder'
                        className={cn(
                            tableDragHandleClasses,
                            tableDragHandleCursorClasses[isDragging ? 'dragging' : 'idle']
                        )}
                        {...attributes}
                        {...listeners}>
                        <FontAwesomeIcon icon={faGripVertical} />
                    </IconButton>
                )}
                {props.children}
            </div>
        </th>
    );
}) as (<TData, TValue>(
    props: TableHeadProps<TData, TValue> & React.RefAttributes<HTMLTableCellElement>
) => React.ReactElement | null) & { displayName?: string };
TableHead.displayName = 'TableHead';

interface TableCellProps<TData, TValue> extends React.TdHTMLAttributes<HTMLTableCellElement> {
    cell?: Cell<TData, TValue>;
    // Kept for existing callers. The header controls column dragging.
    enableDragging?: boolean;
}

// Mounted only during a drag, when a DndContext is present. Plain tables do not
// require a DndContext.
const TableCellDragMonitor = ({ onMove }: { onMove: (delta: TableDragDelta) => void }) => {
    useDndMonitor({
        onDragMove: ({ delta }) => onMove(delta),
        onDragEnd: () => onMove({ x: 0, y: 0 }),
        onDragCancel: () => onMove({ x: 0, y: 0 }),
    });
    return null;
};

function getTableCellAccessibilityProps<TData, TValue>(cell?: Cell<TData, TValue>) {
    const meta = cell?.column.columnDef.meta;
    if (!cell || !meta) return;
    if (meta.getCellAccessibilityProps) return meta.getCellAccessibilityProps(cell.getContext());
    if (!meta.dateAccessibility) return;

    const date = cell.getValue();
    if (typeof date !== 'string' && !(date instanceof Date)) return;

    return getDateAccessibilityProps(date, meta.dateAccessibility === 'date-time' ? { time: true } : undefined);
}

const TableCell = React.forwardRef(function TableCell<TData, TValue>(
    { className, cell, style: propsStyle, ...props }: TableCellProps<TData, TValue>,
    ref: React.ForwardedRef<HTMLTableCellElement>
) {
    delete props.enableDragging;
    const { active, over } = useDndContext();
    const tableDrag = React.useContext(TableDragContext);
    const columnId = cell?.column.id;
    const items = hasSortableData(active) ? active.data.current.sortable.items : [];
    const index = cell ? items.indexOf(cell.column.id) : -1;
    const activeIndex = active ? items.indexOf(active.id) : -1;
    const overIndex = over ? items.indexOf(over.id) : -1;
    const isDragging = activeIndex >= 0 && index === activeIndex;
    const [dragDelta, setDragDelta] = React.useState<TableDragDelta>(
        () => (columnId ? tableDrag?.dragDeltas.current.get(columnId) : undefined) ?? { x: 0, y: 0 }
    );
    const headerTransform = columnId === undefined ? undefined : tableDrag?.columnTransforms.get(columnId);
    const dragTransform =
        isDragging && overIndex >= 0 ? CSS.Translate.toString({ ...dragDelta, scaleX: 1, scaleY: 1 }) : undefined;
    const cellStyle: React.CSSProperties = {
        opacity: isDragging ? 0.8 : 1,
        position: 'relative',
        transform: headerTransform ?? dragTransform,
    };
    const zIndex = isDragging ? 40 : cell?.column.getIsPinned() ? 30 : 1;
    const leftValue = isDragging && cell?.column.getIsPinned() ? 'initial' : '';
    const { 'aria-braillelabel': brailleLabel, 'aria-label': spokenDate } = getTableCellAccessibilityProps(cell) ?? {};
    const cellRefCallback = React.useCallback(
        (element: HTMLTableCellElement | null) => setBrailleLabel(element, brailleLabel),
        [brailleLabel]
    );

    return (
        <td
            ref={cellRefCallback}
            className={cn(tableCellClasses, className, isDragging ? tableDraggingCellClasses : '')}
            {...props}
            style={{ ...cellStyle, ...propsStyle, zIndex: zIndex, left: leftValue }}>
            <div ref={ref} aria-hidden={spokenDate ? true : undefined}>
                {props.children}
            </div>
            {/* Screen readers can read this as cell content during table navigation. */}
            {spokenDate && <span className='sr-only'>{spokenDate}</span>}
            {isDragging && <TableCellDragMonitor onMove={setDragDelta} />}
        </td>
    );
}) as (<TData, TValue>(
    props: TableCellProps<TData, TValue> & React.RefAttributes<HTMLTableCellElement>
) => React.ReactElement | null) & { displayName?: string };
TableCell.displayName = 'TableCell';

const TableCaption = React.forwardRef<HTMLTableCaptionElement, React.HTMLAttributes<HTMLTableCaptionElement>>(
    ({ className, ...props }, ref) => <caption ref={ref} className={cn(tableCaptionClasses, className)} {...props} />
);
TableCaption.displayName = 'TableCaption';

export { Table, TableBody, TableCaption, TableCell, TableFooter, TableHead, TableHeader, TableRow };
