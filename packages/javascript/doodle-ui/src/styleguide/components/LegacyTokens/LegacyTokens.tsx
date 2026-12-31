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
import { useId, useState } from 'react';
import { LegacyGroup, LegacyResult, LegacyRow, groupByTarget, legacyRows } from '../../legacyTokens';
import { ColorSwatch, InlineSwatch, SwatchValues } from '../ColorSwatch';
import {
    consolidationCardClasses,
    consolidationListClasses,
    consolidationNamesClasses,
    consolidationTitleClasses,
    legacyCellClasses,
    legacyControlsClasses,
    legacyEmptyClasses,
    legacyFilterButtonVariants,
    legacyFilterGroupClasses,
    legacyHeadCellClasses,
    legacyNameClasses,
    legacyNoteClasses,
    legacyReplacementClasses,
    legacyResultVariants,
    legacyRootClasses,
    legacyRowClasses,
    legacySearchInputClasses,
    legacySearchLabelClasses,
    legacySummaryClasses,
    legacyTableClasses,
    legacyTableWrapperClasses,
    legacyToggleLabelClasses,
} from './LegacyTokens.styles';

/** The current tokens that absorbed the most legacy names, each with the names it replaced. */
export const LegacyConsolidations = ({ limit = 6 }: { limit?: number }) => (
    <ul className={consolidationListClasses}>
        {groupByTarget(legacyRows)
            .slice(0, limit)
            .map(({ target, after, legacy }) => (
                <li key={target} className={consolidationCardClasses}>
                    <ColorSwatch light={after.light} dark={after.dark} size='lg' />
                    <span className={consolidationTitleClasses}>
                        <code>{target}</code> replaced {legacy.length} names
                    </span>
                    <SwatchValues light={after.light} dark={after.dark} />
                    <span className={consolidationNamesClasses}>{legacy.join(', ')}</span>
                </li>
            ))}
    </ul>
);

const groups: (LegacyGroup | 'All')[] = [
    'All',
    'Utility class',
    'Theme variable',
    'Component variable',
    'Never generated CSS',
    'Kept name, new color',
];

const resultLabels: Record<LegacyResult, string> = {
    same: 'Same color',
    changed: 'Color changed',
    removed: 'Removed',
    new: 'Now styled',
};

/** True when every search term appears in the row's names, values or note. */
const matchesSearch = (row: LegacyRow, terms: string[]) => {
    const text = [
        row.legacy,
        row.replacement,
        row.note,
        row.before.light,
        row.before.dark,
        row.after?.light,
        row.after?.dark,
    ]
        .join(' ')
        .toLowerCase();
    return terms.every((term) => text.includes(term));
};

export type LegacyTokensProps = {
    /** The group selected when the table first renders. */
    initialGroup?: LegacyGroup | 'All';
    /** Start with only the rows whose color changed, was removed or is newly styled. */
    initialDifferencesOnly?: boolean;
};

/** Every color name BED-11018 removed, what replaced it, and whether the color on screen changed. */
export const LegacyTokens = ({ initialGroup = 'All', initialDifferencesOnly = false }: LegacyTokensProps) => {
    const [query, setQuery] = useState('');
    const [group, setGroup] = useState(initialGroup);
    const [differencesOnly, setDifferencesOnly] = useState(initialDifferencesOnly);
    const searchId = useId();
    const differencesId = useId();

    const terms = query.trim().toLowerCase().replace(/^--/, '').split(/\s+/).filter(Boolean);
    const visible = legacyRows.filter(
        (row) =>
            (group === 'All' || row.group === group) &&
            (!differencesOnly || row.result !== 'same') &&
            matchesSearch(row, terms)
    );
    const counts = visible.reduce<Record<LegacyResult, number>>(
        (total, row) => ({ ...total, [row.result]: total[row.result] + 1 }),
        { same: 0, changed: 0, removed: 0, new: 0 }
    );

    return (
        <div className={legacyRootClasses}>
            <div className={legacyControlsClasses}>
                <div className={legacySearchLabelClasses}>
                    <label htmlFor={searchId}>Search for a legacy name, replacement or hex</label>
                    <input
                        id={searchId}
                        type='search'
                        className={legacySearchInputClasses}
                        value={query}
                        onChange={(event) => setQuery(event.target.value)}
                        placeholder='Example: neutral-2, badge, #616161'
                    />
                </div>
                <div className={legacyToggleLabelClasses}>
                    <input
                        id={differencesId}
                        type='checkbox'
                        checked={differencesOnly}
                        onChange={(event) => setDifferencesOnly(event.target.checked)}
                    />
                    <label htmlFor={differencesId}>Only show rows where something changed</label>
                </div>
            </div>

            <div className={legacyFilterGroupClasses} role='group' aria-label='Filter by kind'>
                {groups.map((name) => (
                    <button
                        key={name}
                        type='button'
                        aria-pressed={group === name}
                        className={legacyFilterButtonVariants({ selected: group === name })}
                        onClick={() => setGroup(name)}>
                        {name}
                    </button>
                ))}
            </div>

            <p className={legacySummaryClasses} role='status' aria-live='polite'>
                {visible.length} of {legacyRows.length} names.
                {(Object.keys(counts) as LegacyResult[])
                    .filter((result) => counts[result] > 0)
                    .map((result) => (
                        <span key={result} className={legacyResultVariants({ result })}>
                            {counts[result]} {resultLabels[result].toLowerCase()}
                        </span>
                    ))}
            </p>

            <div className={legacyTableWrapperClasses}>
                <table className={legacyTableClasses}>
                    <thead>
                        <tr>
                            <th scope='col' className={legacyHeadCellClasses}>
                                Legacy name
                            </th>
                            <th scope='col' className={legacyHeadCellClasses}>
                                Before
                            </th>
                            <th scope='col' className={legacyHeadCellClasses}>
                                Use instead
                            </th>
                            <th scope='col' className={legacyHeadCellClasses}>
                                After
                            </th>
                            <th scope='col' className={legacyHeadCellClasses}>
                                Result
                            </th>
                        </tr>
                    </thead>
                    <tbody>
                        {visible.map((row) => (
                            <tr key={row.legacy} className={legacyRowClasses}>
                                <th scope='row' className={legacyCellClasses}>
                                    <code className={legacyNameClasses}>{row.legacy}</code>
                                    <span className={legacyNoteClasses}>{row.group}</span>
                                </th>
                                <td className={legacyCellClasses}>
                                    <InlineSwatch light={row.before.light} dark={row.before.dark} />
                                </td>
                                <td className={legacyCellClasses}>
                                    {row.replacement ? (
                                        <code className={legacyReplacementClasses}>{row.replacement}</code>
                                    ) : (
                                        <span className={legacyNoteClasses}>Nothing. Delete it.</span>
                                    )}
                                    {row.note && <span className={legacyNoteClasses}>{row.note}</span>}
                                </td>
                                <td className={legacyCellClasses}>
                                    {row.after ? (
                                        <InlineSwatch light={row.after.light} dark={row.after.dark} />
                                    ) : (
                                        <span className={legacyNoteClasses}>None</span>
                                    )}
                                </td>
                                <td className={legacyCellClasses}>
                                    <span className={legacyResultVariants({ result: row.result })}>
                                        {resultLabels[row.result]}
                                    </span>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {visible.length === 0 && (
                    <p className={legacyEmptyClasses}>No legacy names match. Try fewer words or pick All.</p>
                )}
            </div>
        </div>
    );
};
