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

import { format, isValid, parseISO, type Locale } from 'date-fns';

const smallNumbers = [
    'zero',
    'one',
    'two',
    'three',
    'four',
    'five',
    'six',
    'seven',
    'eight',
    'nine',
    'ten',
    'eleven',
    'twelve',
    'thirteen',
    'fourteen',
    'fifteen',
    'sixteen',
    'seventeen',
    'eighteen',
    'nineteen',
];
const tens = ['twenty', 'thirty', 'forty', 'fifty', 'sixty', 'seventy', 'eighty', 'ninety'];

function spellYearNumber(number: number, includeAnd: boolean): string {
    if (number < 20) return smallNumbers[number];
    if (number < 100) {
        const ones = number % 10;
        const ten = tens[Math.floor(number / 10) - 2];
        return ones ? `${ten} ${smallNumbers[ones]}` : ten;
    }

    const scale = number >= 1000 ? 1000 : 100;
    const unit = scale === 1000 ? 'thousand' : 'hundred';
    const remainder = number % scale;
    const prefix = `${spellYearNumber(Math.floor(number / scale), includeAnd)} ${unit}`;
    if (!remainder) return prefix;

    return `${prefix}${includeAnd && remainder < 100 ? ' and ' : ' '}${spellYearNumber(remainder, includeAnd)}`;
}

type SpokenDateOptions = {
    /** Prefix the date with the full day of the week, for example "Monday, December 7th, 2026". */
    weekday?: boolean;
};

function formatDateParts(date: Date, locale: Locale | undefined, weekday: boolean): { text: string; year?: number } {
    const year = date.getFullYear();
    const localizedDatePattern = weekday ? 'PPPP' : 'PPP';
    if (year < 1) return { text: format(date, `${localizedDatePattern} G`, { locale }) };
    if (locale && !/^en(?:-|$)/.test(locale.code)) return { text: format(date, localizedDatePattern, { locale }) };

    return { text: format(date, weekday ? 'EEEE, MMMM do' : 'MMMM do', { locale }), year };
}

export function formatSpokenDate(
    date: Date,
    locale?: Locale,
    yearFormat: 'numeric' | 'words' | 'words-with-and' = 'words-with-and',
    { weekday = false }: SpokenDateOptions = {}
): string {
    const { text, year } = formatDateParts(date, locale, weekday);
    if (year === undefined) return text;

    const formattedYear = yearFormat === 'numeric' ? year : spellYearNumber(year, yearFormat === 'words-with-and');
    return `${text}, ${formattedYear}`;
}

export function getDateAccessibilityProps(
    value: Date | string | undefined | null,
    {
        locale,
        time,
        description,
        weekday,
    }: { locale?: Locale; time?: string | true; description?: string } & SpokenDateOptions = {}
) {
    const date = typeof value === 'string' ? parseISO(value) : value;
    if (!date || !isValid(date)) return;

    const displayedTime = time === true ? format(date, 'p zzz', { locale }) : time;

    const timeSuffix = displayedTime ? ` at ${displayedTime}` : '';
    const descriptionSuffix = description ? `, ${description}` : '';
    const suffix = `${timeSuffix}${descriptionSuffix}`;
    const spokenDate = formatSpokenDate(date, locale, 'words', { weekday });
    const brailleDate = formatSpokenDate(date, locale, 'numeric', { weekday });

    return {
        'aria-label': `${spokenDate}${suffix}`,
        'aria-braillelabel': brailleDate === spokenDate ? undefined : `${brailleDate}${suffix}`,
    };
}

// React 18 forwards this ARIA attribute but warns when it is set through JSX.
export function setBrailleLabel(element: HTMLElement | null, label?: string) {
    if (label) element?.setAttribute('aria-braillelabel', label);
    else element?.removeAttribute('aria-braillelabel');
}
