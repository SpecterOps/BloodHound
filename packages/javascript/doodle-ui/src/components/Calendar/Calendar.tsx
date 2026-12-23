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

import { faChevronLeft, faChevronRight } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import * as React from 'react';
import {
    Button as DayButton,
    DayPicker,
    type DayProps,
    type RowProps,
    useDayPicker,
    useDayRender,
    WeekNumber,
} from 'react-day-picker';

import { getDateAccessibilityProps, setBrailleLabel } from '../../accessibility';
import { Select, SelectContent, SelectItem, SelectPortal, SelectTrigger, SelectValue } from '../Select';
import { cn } from '../utils';
import { VisuallyHidden } from '../VisuallyHidden';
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
        getDateAccessibilityProps(date, { locale, weekday: true }) ?? {};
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

    // The day is its own gridcell, so screen readers read its content as the cell's value. With the full date only
    // in aria-label, the content is empty and VoiceOver announces "blank"; hidden text gives the cell real content.
    const content = spokenDate ? (
        <>
            <span aria-hidden='true'>{divProps.children}</span>
            <VisuallyHidden>{spokenDate}</VisuallyHidden>
        </>
    ) : (
        divProps.children
    );

    return isButton ? (
        <DayButton name='day' ref={calendarDayRefCallback} {...buttonProps}>
            {content}
        </DayButton>
    ) : (
        <div ref={calendarDayRefCallback} {...divProps}>
            {content}
        </div>
    );
}

// Without its own name, a row is named from all seven date labels, and VoiceOver reads that whole string when
// focus enters a row. A short label keeps the row announcement brief.
function getWeekRowLabel(weekStart: Date, localeCode: string): string {
    return `Week of ${new Intl.DateTimeFormat(localeCode, { month: 'long', day: 'numeric' }).format(weekStart)}`;
}

// Mirrors react-day-picker's Row, adding the row's accessible name.
function CalendarRowWithWeekLabel({ dates, displayMonth, weekNumber }: RowProps) {
    const { classNames, components, locale, showWeekNumber, styles } = useDayPicker();
    const DayComponent = components?.Day ?? CalendarDayWithAccessibleLabels;
    const WeekNumberComponent = components?.WeekNumber ?? WeekNumber;

    return (
        <tr className={classNames.row} style={styles.row} aria-label={getWeekRowLabel(dates[0], locale.code)}>
            {showWeekNumber && (
                <td className={classNames.cell} style={styles.cell}>
                    <WeekNumberComponent number={weekNumber} dates={dates} />
                </td>
            )}
            {dates.map((date) => (
                // oxlint-disable-next-line a11y-compat/no-interactive-element-to-noninteractive-role -- The day button inside is the gridcell, as in react-day-picker's Row; a td cell here would nest two cells.
                <td className={classNames.cell} style={styles.cell} key={date.getTime()} role='presentation'>
                    <DayComponent displayMonth={displayMonth} date={date} />
                </td>
            ))}
        </tr>
    );
}

const calendarComponents = {
    Day: CalendarDayWithAccessibleLabels,
    Row: CalendarRowWithWeekLabel,
    IconLeft: () => <FontAwesomeIcon icon={faChevronLeft} className={calendarIconClasses} />,
    IconRight: () => <FontAwesomeIcon icon={faChevronRight} className={calendarIconClasses} />,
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
