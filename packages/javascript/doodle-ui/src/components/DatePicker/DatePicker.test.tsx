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

import { composeStories } from '@storybook/react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fr } from 'date-fns/locale';
import { DateTime } from 'luxon';
import { expect } from 'vitest';
import { formatSpokenDate } from '../../formatSpokenDate';
import { DatePicker } from './DatePicker';
import * as stories from './DatePicker.stories';

const { Default, InputVariantUnderlined, BasicSingle } = composeStories(stories);

const spokenDayName = (date: DateTime) => formatSpokenDate(date.toJSDate(), undefined, 'words', { weekday: true });
const calendarButtonName = /^(Choose|Change) Date/;

describe('DatePicker stories', () => {
    it.each([
        ['Default', Default],
        ['Underlined', InputVariantUnderlined],
        ['BasicSingle', BasicSingle],
    ] as const)('updates the %s input when a date is selected', async (_name, Story) => {
        const user = userEvent.setup();
        const selectedDate = DateTime.local().minus({ months: 1 }).set({ day: 15 });
        render(<Story />);

        await user.click(screen.getByRole('button', { name: calendarButtonName }));
        await user.click(screen.getByRole('button', { name: 'Go to previous month' }));
        await user.click(screen.getByRole('gridcell', { name: spokenDayName(selectedDate) }));

        expect(screen.getByRole('textbox')).toHaveValue(selectedDate.toFormat('yyyy-MM-dd'));
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
        const calendarButton = screen.getByRole('button', {
            name: `Change Date, ${spokenDayName(selectedDate)}`,
        });
        expect(calendarButton).toHaveFocus();
    });

    it.each([
        ['Default', Default],
        ['BasicSingle', BasicSingle],
    ] as const)('shows the month of a date typed into %s', async (_name, Story) => {
        const user = userEvent.setup();
        const typedDate = DateTime.local().minus({ months: 1 }).set({ day: 15 });
        render(<Story />);

        const input = screen.getByRole('textbox');
        await user.clear(input);
        await user.type(input, typedDate.toFormat('yyyy-MM-dd'));
        await user.click(screen.getByRole('button', { name: `Change Date, ${spokenDayName(typedDate)}` }));

        expect(screen.getByRole('grid', { name: typedDate.toFormat('MMMM yyyy') })).toBeInTheDocument();
        expect(screen.getByRole('gridcell', { name: spokenDayName(typedDate) })).toHaveAttribute(
            'aria-selected',
            'true'
        );

        await user.click(screen.getByRole('button', { name: 'Go to previous month' }));

        expect(
            screen.getByRole('grid', { name: typedDate.minus({ months: 1 }).toFormat('MMMM yyyy') })
        ).toBeInTheDocument();
    });
});

it('keeps focus on the calendar month dropdown when the picker rerenders', async () => {
    const user = userEvent.setup();
    const calendarProps = {
        captionLayout: 'dropdown' as const,
        defaultMonth: new Date(2026, 0),
        fromDate: new Date(2026, 0),
        toDate: new Date(2026, 11, 31),
    };
    const { rerender } = render(<DatePicker calendarProps={calendarProps} placeholder='Date' />);

    await user.click(screen.getByRole('button', { name: 'Choose Date' }));
    const monthDropdown = screen.getByRole('combobox', { name: 'Month:' });
    monthDropdown.focus();

    rerender(<DatePicker calendarProps={calendarProps} placeholder='Start date' />);

    expect(monthDropdown).toHaveFocus();

    await user.keyboard('{Enter}');
    await user.click(await screen.findByRole('option', { name: 'February' }));

    expect(screen.getByRole('grid', { name: 'February 2026' })).toBeInTheDocument();
});

it('uses spoken and numeric dates during keyboard navigation', async () => {
    const user = userEvent.setup();
    const selectedDate = new Date(2026, 11, 7);
    const onSelect = vi.fn();
    render(
        <DatePicker
            calendarProps={{
                mode: 'single',
                month: selectedDate,
                selected: selectedDate,
                onSelect,
            }}
        />
    );

    const calendarButton = screen.getByRole('button', {
        name: 'Change Date, Monday, December 7th, two thousand twenty six',
    });
    await user.click(calendarButton);
    expect(screen.getByRole('dialog', { name: 'Choose Date' })).toBeInTheDocument();
    const selectedDay = screen.getByRole('gridcell', { name: 'Monday, December 7th, two thousand twenty six' });
    const nextDay = screen.getByRole('gridcell', { name: 'Tuesday, December 8th, two thousand twenty six' });
    expect(selectedDay).toHaveFocus();
    await user.keyboard('{ArrowRight}');
    expect(nextDay).toHaveFocus();
    expect(nextDay).toHaveAttribute('aria-braillelabel', 'Tuesday, December 8th, 2026');
    expect(nextDay.querySelector('[aria-hidden="true"]')).toHaveTextContent('8');
    await user.keyboard('{Enter}');
    expect(onSelect).toHaveBeenCalledWith(
        new Date(2026, 11, 8),
        expect.any(Date),
        expect.any(Object),
        expect.any(Object)
    );
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(calendarButton).toHaveFocus();
});

it('focuses today when the calendar opens without a selected date', async () => {
    const user = userEvent.setup();
    const today = DateTime.local();
    render(<DatePicker calendarProps={{ mode: 'single' }} />);

    await user.click(screen.getByRole('button', { name: 'Choose Date' }));

    expect(screen.getByRole('gridcell', { name: spokenDayName(today) })).toHaveFocus();
});

it('names the calendar button and dialog with the date label', async () => {
    const user = userEvent.setup();
    render(<DatePicker dateLabel='Start Date' calendarProps={{ mode: 'single' }} />);

    await user.click(screen.getByRole('button', { name: 'Choose Start Date' }));

    expect(screen.getByRole('dialog', { name: 'Choose Start Date' })).toBeInTheDocument();
});

it('keeps the calendar open after a pick when closeOnSelect is false', async () => {
    const user = userEvent.setup();
    const month = new Date(2026, 11, 7);
    render(<DatePicker closeOnSelect={false} calendarProps={{ mode: 'single', month }} />);

    await user.click(screen.getByRole('button', { name: 'Choose Date' }));
    await user.click(screen.getByRole('gridcell', { name: 'Monday, December 7th, two thousand twenty six' }));

    expect(screen.getByRole('dialog', { name: 'Choose Date' })).toBeInTheDocument();
});

it('clears the braille label on a static day when the localized label is shared', async () => {
    const user = userEvent.setup();
    const month = new Date(2026, 11, 7);
    const { rerender } = render(<DatePicker calendarProps={{ month }} />);

    await user.click(screen.getByRole('button', { name: 'Choose Date' }));
    const day = screen.getByRole('gridcell', { name: 'Monday, December 7th, two thousand twenty six' });
    expect(day).toHaveAttribute('aria-braillelabel', 'Monday, December 7th, 2026');

    rerender(<DatePicker calendarProps={{ month, locale: fr }} />);

    expect(day).toHaveAccessibleName('lundi 7 décembre 2026');
    expect(day).not.toHaveAttribute('aria-braillelabel');
});
