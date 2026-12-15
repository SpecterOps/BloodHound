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
import { fr } from 'date-fns/locale';
import { describe, expect, it } from 'vitest';
import { Calendar } from './Calendar';

const december2026 = new Date(2026, 11, 1);

describe('Calendar days', () => {
    it('gives each day cell the full date as content instead of an aria-label', () => {
        render(<Calendar mode='single' month={december2026} />);

        const day = screen.getByRole('gridcell', { name: 'Tuesday, December 8th, two thousand twenty six' });

        expect(day).not.toHaveAttribute('aria-label');
        expect(day).toHaveTextContent('Tuesday, December 8th, two thousand twenty six');
        expect(day).toHaveAttribute('aria-braillelabel', 'Tuesday, December 8th, 2026');
        expect(day.querySelector('[aria-hidden="true"]')).toHaveTextContent(/^8$/);
    });
});

describe('Calendar week rows', () => {
    it('names each week row after its first day instead of every date in the row', () => {
        render(<Calendar mode='single' month={december2026} />);

        const weekRows = screen.getAllByRole('row').slice(1);

        expect(weekRows.map((row) => row.getAttribute('aria-label'))).toEqual([
            'Week of November 29',
            'Week of December 6',
            'Week of December 13',
            'Week of December 20',
            'Week of December 27',
        ]);
        expect(screen.getByRole('row', { name: 'Week of December 6' })).toContainElement(
            screen.getByRole('gridcell', { name: 'Monday, December 7th, two thousand twenty six' })
        );
    });

    it('formats the week row date with the calendar locale', () => {
        render(<Calendar mode='single' month={december2026} locale={fr} />);

        expect(screen.getByRole('row', { name: 'Week of 7 décembre' })).toBeInTheDocument();
    });

    it('keeps the week number cell when week numbers are shown', () => {
        render(<Calendar mode='single' month={december2026} showWeekNumber />);

        expect(screen.getByRole('row', { name: 'Week of December 6' })).toHaveTextContent(/^50/);
    });
});
