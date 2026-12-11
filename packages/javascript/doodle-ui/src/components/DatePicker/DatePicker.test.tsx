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

import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fr } from 'date-fns/locale';
import { DatePicker } from './DatePicker';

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
                initialFocus: true,
            }}
        />
    );

    await user.click(screen.getByRole('button', { name: 'Choose Date' }));
    expect(screen.getByRole('dialog', { name: 'December 2026' })).toBeInTheDocument();
    const selectedDay = screen.getByRole('gridcell', { name: 'December 7th, two thousand twenty six' });
    const nextDay = screen.getByRole('gridcell', { name: 'December 8th, two thousand twenty six' });
    expect(selectedDay).toHaveFocus();
    await user.keyboard('{ArrowRight}');
    expect(nextDay).toHaveFocus();
    expect(nextDay).toHaveAttribute('aria-braillelabel', 'December 8th, 2026');
    expect(nextDay.querySelector('[aria-hidden="true"]')).toHaveTextContent('8');
    await user.keyboard('{Enter}');
    expect(onSelect).toHaveBeenCalledWith(
        new Date(2026, 11, 8),
        expect.any(Date),
        expect.any(Object),
        expect.any(Object)
    );
});

it('clears the braille label on a static day when the localized label is shared', async () => {
    const user = userEvent.setup();
    const month = new Date(2026, 11, 7);
    const { rerender } = render(<DatePicker calendarProps={{ month }} />);

    await user.click(screen.getByRole('button', { name: 'Choose Date' }));
    const day = screen.getByRole('gridcell', { name: 'December 7th, two thousand twenty six' });
    expect(day).toHaveAttribute('aria-braillelabel', 'December 7th, 2026');

    rerender(<DatePicker calendarProps={{ month, locale: fr }} />);

    expect(day).toHaveAccessibleName('7 décembre 2026');
    expect(day).not.toHaveAttribute('aria-braillelabel');
});
