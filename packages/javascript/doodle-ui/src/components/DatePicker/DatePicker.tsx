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

import { faCalendarDay } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';

import { InputHTMLAttributes, forwardRef, useState } from 'react';
import { getDateAccessibilityProps } from '../../formatSpokenDate';
import { Calendar, CalendarProps } from '../Calendar';
import { IconButton } from '../IconButton';
import { Input, InputProps } from '../Input';
import { Popover, PopoverContent, PopoverTrigger } from '../Popover';
import { cn } from '../utils';
import {
    datePickerContentClasses,
    datePickerInputClasses,
    datePickerStyles,
    datePickerTriggerClasses,
} from './DatePicker.styles';

interface DatePickerProps extends InputHTMLAttributes<HTMLInputElement>, InputProps {
    calendarProps?: CalendarProps;
    /**
     * Closes the calendar and returns focus to the calendar button after a date is picked in `single` mode.
     * Defaults to `true`.
     */
    closeOnSelect?: boolean;
    /**
     * Names the date being chosen, such as "Start Date". Screen readers hear it in the calendar button
     * ("Choose Start Date", or "Change Start Date, <selected date>") and in the calendar dialog's name.
     * Defaults to "Date".
     */
    dateLabel?: string;
    InputElement?: React.ForwardRefExoticComponent<InputProps & React.RefAttributes<HTMLInputElement>>;
    onOpenChange?: (open: boolean) => void;
}

function getTriggerLabel(dateLabel: string, calendarProps: CalendarProps | undefined): string {
    const selectedDateLabel =
        calendarProps?.mode === 'single'
            ? getDateAccessibilityProps(calendarProps.selected, { locale: calendarProps.locale, weekday: true })?.[
                  'aria-label'
              ]
            : undefined;

    return selectedDateLabel ? `Change ${dateLabel}, ${selectedDateLabel}` : `Choose ${dateLabel}`;
}

function withCloseOnSelect(calendarProps: CalendarProps | undefined, closeCalendar: () => void) {
    if (calendarProps?.mode !== 'single') return calendarProps;

    const { onSelect } = calendarProps;
    return {
        ...calendarProps,
        onSelect: (...selectArgs: Parameters<NonNullable<typeof onSelect>>) => {
            onSelect?.(...selectArgs);
            closeCalendar();
        },
    };
}

export const DatePicker = forwardRef<HTMLInputElement, DatePickerProps>(
    ({ calendarProps, closeOnSelect = true, dateLabel = 'Date', InputElement, onOpenChange, ...props }, ref) => {
        const [calendarOpen, setCalendarOpen] = useState<boolean>(false);

        const handleOpenChange = (open: boolean) => {
            setCalendarOpen(open);
            onOpenChange?.(open);
        };

        const triggerLabel = getTriggerLabel(dateLabel, calendarProps);
        const resolvedCalendarProps = closeOnSelect
            ? withCloseOnSelect(calendarProps, () => handleOpenChange(false))
            : calendarProps;

        return (
            <Popover onOpenChange={handleOpenChange} open={calendarOpen}>
                <div className={datePickerStyles.wrapper}>
                    {InputElement ? (
                        <InputElement
                            {...props}
                            className={cn(datePickerInputClasses({ variant: props.variant }), props.className)}
                            ref={ref}
                        />
                    ) : (
                        <Input
                            variant='outlined'
                            {...props}
                            className={cn(datePickerInputClasses({ variant: props.variant }), props.className)}
                        />
                    )}
                    <PopoverTrigger asChild>
                        <IconButton
                            triggerClassName={datePickerStyles.iconTrigger}
                            className={datePickerTriggerClasses}
                            aria-label={triggerLabel}>
                            <FontAwesomeIcon aria-hidden='true' size='lg' icon={faCalendarDay} />
                        </IconButton>
                    </PopoverTrigger>
                </div>
                <PopoverContent
                    align='end'
                    alignOffset={-7}
                    className={datePickerContentClasses}
                    aria-label={`Choose ${dateLabel}`}>
                    {/* initialFocus moves focus to the selected date, or today, when the calendar opens. */}
                    <Calendar
                        classNames={{ day_selected: 'bg-primary text-neutral-light-1' }}
                        initialFocus
                        {...resolvedCalendarProps}
                    />
                </PopoverContent>
            </Popover>
        );
    }
);

DatePicker.displayName = 'DatePicker';
