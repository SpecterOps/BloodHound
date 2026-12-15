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
import { Select, SelectContent, SelectItem, SelectPortal, SelectTrigger, SelectValue } from '../Select';
import { cn } from '../utils';
import {
    calendarDayClasses,
    calendarDropdownItemClasses,
    calendarDropdownTriggerClasses,
    calendarIconClasses,
    calendarRootClasses,
} from './Calendar.styles';

export type CalendarProps = React.ComponentProps<typeof DayPicker>;

function CalendarDayWithAccessibleLabels({ date, displayMonth }: DayProps) {
    const dayElementRef = React.useRef<HTMLButtonElement | null>(null);
    const { locale } = useDayPicker();
    const { isHidden, isButton, buttonProps, divProps } = useDayRender(date, displayMonth, dayElementRef);
    const { 'aria-braillelabel': brailleLabel, 'aria-label': spokenDate } =
        getDateAccessibilityProps(date, { locale }) ?? {};
    const calendarDayRefCallback = React.useCallback(
        (element: HTMLButtonElement | HTMLDivElement | null) => {
            if (element === null || element instanceof HTMLButtonElement) {
                dayElementRef.current = element;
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

const calendarComponents = {
    Day: CalendarDayWithAccessibleLabels,
    IconLeft: () => <ChevronLeft className={calendarIconClasses} />,
    IconRight: () => <ChevronRight className={calendarIconClasses} />,
    Dropdown: ({ 'aria-label': ariaLabel, caption, children, name, onChange, value }) => (
        <Select
            name={name}
            onValueChange={(nextValue) => {
                onChange?.({ target: { value: nextValue } } as React.ChangeEvent<HTMLSelectElement>);
            }}
            value={value === undefined ? undefined : String(value)}>
            <SelectTrigger aria-label={ariaLabel} className={calendarDropdownTriggerClasses}>
                <SelectValue placeholder={caption}>{caption}</SelectValue>
            </SelectTrigger>
            <SelectPortal>
                <SelectContent>
                    {React.Children.map(children, (child) => {
                        if (!React.isValidElement<React.ComponentProps<'option'>>(child) || child.props.value == null) {
                            return null;
                        }

                        return (
                            <SelectItem value={String(child.props.value)} className={calendarDropdownItemClasses}>
                                {child.props.children}
                            </SelectItem>
                        );
                    })}
                </SelectContent>
            </SelectPortal>
        </Select>
    ),
} satisfies CalendarProps['components'];

function Calendar({
    className,
    classNames,
    components,
    showOutsideDays = true,
    ...props
}: CalendarProps & { onChange?: React.ChangeEventHandler<HTMLSelectElement> }) {
    return (
        <DayPicker
            showOutsideDays={showOutsideDays}
            className={cn(calendarRootClasses, className)}
            classNames={{
                ...calendarDayClasses,
                ...classNames,
            }}
            components={{
                ...calendarComponents,
                ...components,
            }}
            {...props}
        />
    );
}
Calendar.displayName = 'Calendar';

export { Calendar };
