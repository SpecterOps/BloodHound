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

import { fr } from 'date-fns/locale';
import { expect, it } from 'vitest';
import { getDateAccessibilityProps } from './formatSpokenDate';

it('includes the time and description in both date labels', () => {
    expect(getDateAccessibilityProps('2026-12-07', { time: '16:00 UTC', description: 'by Ada' })).toEqual({
        'aria-label': 'December 7th, two thousand twenty six at 16:00 UTC, by Ada',
        'aria-braillelabel': 'December 7th, 2026 at 16:00 UTC, by Ada',
    });
});

it('prefixes both date labels with the weekday when requested', () => {
    expect(getDateAccessibilityProps('2026-12-07', { weekday: true })).toEqual({
        'aria-label': 'Monday, December 7th, two thousand twenty six',
        'aria-braillelabel': 'Monday, December 7th, 2026',
    });
});

it('uses the localized full date pattern for the weekday outside English locales', () => {
    expect(getDateAccessibilityProps('2026-12-07', { locale: fr, weekday: true })).toEqual({
        'aria-label': 'lundi 7 décembre 2026',
        'aria-braillelabel': undefined,
    });
});

it('returns no accessibility props for a missing or invalid date', () => {
    expect(getDateAccessibilityProps(null)).toBeUndefined();
    expect(getDateAccessibilityProps('invalid')).toBeUndefined();
});
