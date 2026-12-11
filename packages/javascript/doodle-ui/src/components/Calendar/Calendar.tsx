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
import { ChevronLeft, ChevronRight } from 'lucide-react';
import * as React from 'react';
import { Button as DayButton, DayPicker, type DayProps, useDayPicker, useDayRender } from 'react-day-picker';

import { getDateAccessibilityProps, setBrailleLabel } from '../../formatSpokenDate';
import { TextButtonVariants } from '../Button/Button';
import { Select, SelectContent, SelectItem, SelectPortal, SelectTrigger, SelectValue } from '../Select';
import { cn } from '../utils';

export type CalendarProps = React.ComponentProps<typeof DayPicker>;

function CalendarDayWithAccessibleLabels({ date, displayMonth }: DayProps) {
    const ref = React.useRef<HTMLButtonElement | null>(null);
    const { locale } = useDayPicker();
    const { isHidden, isButton, buttonProps, divProps } = useDayRender(date, displayMonth, ref);
    const { 'aria-braillelabel': brailleLabel, 'aria-label': spokenDate } =
        getDateAccessibilityProps(date, { locale }) ?? {};
    const calendarDayRefCallback = React.useCallback(
        (element: HTMLButtonElement | HTMLDivElement | null) => {
            if (element === null || element instanceof HTMLButtonElement) {
                ref.current = element;
            }
            setBrailleLabel(element, brailleLabel);
        },
        [brailleLabel]
    );

    if (isHidden) return <div role='gridcell' />;

    const content = spokenDate ? <span aria-hidden='true'>{divProps.children}</span> : divProps.children;

    return isButton ? (
        <DayButton name='day' ref={calendarDayRefCallback} {...buttonProps} aria-label={spokenDate}>
            {content}
        </DayButton>
    ) : (
        <div ref={calendarDayRefCallback} {...divProps} aria-label={spokenDate}>
            {content}
        </div>
    );
}

function Calendar({
    className,
    classNames,
    components,
    showOutsideDays = true,
    ...props
}: CalendarProps & { onChange?: React.ChangeEventHandler<HTMLSelectElement> }) {
    const handleCalendarChange = (_value: string | number, e: React.ChangeEventHandler<HTMLSelectElement>) => {
        const event = {
            target: {
                value: String(_value),
            },
        } as React.ChangeEvent<HTMLSelectElement>;
        e(event);
    };

    return (
        <DayPicker
            showOutsideDays={showOutsideDays}
            className={cn('p-3', className)}
            classNames={{
                months: 'flex flex-col sm:flex-row space-y-4 sm:space-x-4 sm:space-y-0',
                month: 'space-y-4',
                caption_start: 'is-start',
                caption_between: 'is-between',
                caption_end: 'is-end',
                caption: 'flex justify-center pt-1 relative items-center gap-2',
                caption_label:
                    'flex h-7 font-medium dark:text-white justify-center items-center grow [.is-multiple_&]:flex',
                caption_dropdowns: 'flex justify-center gap-1 grow dropdowns pl-8 pr-9',
                multiple_months: 'is-multiple',
                vhidden:
                    'sr-only [.is-between_&]:not-sr-only [.is-between_&]:flex [.is-end_&]:not-sr-only [.is-end_&]:flex [.is-start.is-end_&]:sr-only',
                nav: "flex items-center [&:has([name='previous-month'])]:order-first [&:has([name='next-month'])]:order-last gap-1",
                nav_button: cn(TextButtonVariants(), 'h-7 w-7 bg-transparent p-0 opacity-50 hover:opacity-100'),
                nav_button_previous: 'absolute left-1',
                nav_button_next: 'absolute right-1',
                table: 'w-full border-collapse space-y-1',
                head_row: 'flex',
                head_cell: 'rounded-md w-9 font-normal text-[0.8rem] dark:text-neutral-light-1 opacity-70',
                row: 'flex w-full mt-2',
                cell: 'h-9 w-9 text-center text-sm p-0 relative [&:has([aria-selected]:not(.day-range))]:rounded-md [&:has([aria-selected].day-range-end)]:rounded-r-md [&:has([aria-selected].day-range-start)]:rounded-l-md [&:has([aria-selected].day-outside)]:bg-neutral-light-2 [&:has([aria-selected])]:bg-neutral-light-3 dark:[&:has([aria-selected])]:bg-neutral-dark-5 dark:[&:has([aria-selected].day-outside)]:bg-neutral-dark-2 dark:[&:has([aria-selected])]:bg-neutral-dark-3 first:[&:has([aria-selected])]:rounded-l-md last:[&:has([aria-selected])]:rounded-r-md focus-within:relative focus-within:z-20',
                day: cn(
                    TextButtonVariants(),
                    'h-9 w-9 p-0 font-normal aria-selected:opacity-100 hover:no-underline hover:bg-neutral-light-3 dark:hover:bg-neutral-dark-5 dark:aria-selected:text-black dark:aria-selected:hover:bg-secondary aria-selected:hover:bg-secondary aria-selected:hover:text-white rounded-md'
                ),
                day_range_end: 'day-range-end day-range',
                day_range_start: 'day-range-start day-range',
                day_selected: 'bg-primary text-white dark:bg-neutral-light-1 [&&]:dark:text-neutral-dark-0',
                day_today: '[&&]:underline underline-offset-4 decoration-2',
                day_outside: 'day-outside opacity-50 aria-selected:bg-neutral-dark-1/50 aria-selected:opacity-30',
                day_disabled: 'text-neutral-dark-5 opacity-50',
                day_range_middle:
                    'aria-selected:bg-neutral-light-3 aria-selected:text-neutral-dark-1 dark:aria-selected:bg-neutral-dark-5 [&&]:dark:aria-selected:text-neutral-light-1 day-range',
                day_hidden: 'invisible',
                ...classNames,
            }}
            components={{
                Day: CalendarDayWithAccessibleLabels,
                IconLeft: () => <ChevronLeft className='h-4 w-4' />,
                IconRight: () => <ChevronRight className='h-4 w-4' />,
                Dropdown: ({ ...props }) => (
                    <Select
                        {...props}
                        onValueChange={(value) => {
                            if (props.onChange) {
                                handleCalendarChange(value, props.onChange);
                            }
                        }}
                        value={props.value as string}>
                        <SelectTrigger
                            className={cn(
                                TextButtonVariants(),
                                'py-2 px-1 rounded-sm border-0 h-7 w-fit font-medium text-base dark:text-white [.is-between_&]:hidden [.is-end_&]:hidden [.is-start.is-end_&]:flex'
                            )}>
                            <SelectValue placeholder={props?.caption}>{props?.caption}</SelectValue>
                        </SelectTrigger>
                        <SelectPortal>
                            <SelectContent>
                                {props.children &&
                                    React.Children.map(props.children, (child) => (
                                        <SelectItem
                                            value={(child as React.ReactElement)?.props?.value}
                                            className='text-sm min-w-[var(--radix-popper-anchor-width)]'>
                                            {(child as React.ReactElement)?.props?.children}
                                        </SelectItem>
                                    ))}
                            </SelectContent>
                        </SelectPortal>
                    </Select>
                ),
                ...components,
            }}
            {...props}
        />
    );
}
Calendar.displayName = 'Calendar';

export { Calendar };
