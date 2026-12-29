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
import { TokenRow, tokenRows } from '../../tokenRows';
import { ColorSwatch } from '../ColorSwatch';
import {
    tokenReferenceCellClasses,
    tokenReferenceClasses,
    tokenReferenceCodeClasses,
    tokenReferenceControlsClasses,
    tokenReferenceCountClasses,
    tokenReferenceEmptyClasses,
    tokenReferenceFilterGroupClasses,
    tokenReferenceFilterVariants,
    tokenReferenceHeadCellClasses,
    tokenReferenceHeadingClasses,
    tokenReferenceInputClasses,
    tokenReferenceMetaClasses,
    tokenReferenceNameClasses,
    tokenReferenceRowClasses,
    tokenReferenceSearchClasses,
    tokenReferenceSectionClasses,
    tokenReferenceSummaryClasses,
    tokenReferenceTableClasses,
    tokenReferenceTableWrapperClasses,
    tokenReferenceValueClasses,
    tokenReferenceValueTextClasses,
} from './TokenReference.styles';

export type TokenScope = 'all' | 'shared' | 'component';

const scopes: { value: TokenScope; label: string }[] = [
    { value: 'all', label: 'All tokens' },
    { value: 'shared', label: 'Shared: has a utility' },
    { value: 'component', label: 'Component: one component only' },
];

const inScope = (row: TokenRow, scope: TokenScope) =>
    scope === 'all' || (scope === 'shared' ? Boolean(row.utilities) : !row.utilities);

/** True when every search term appears in the row's token, components, utilities or values. */
const matchesSearch = (row: TokenRow, terms: string[]) => {
    const text = [
        row.token,
        ...row.components,
        ...(row.utilities ?? []),
        row.light,
        row.dark,
        row.lightReference,
        row.darkReference,
        row.lightPalette,
        row.darkPalette,
    ]
        .join(' ')
        .toLowerCase();
    return terms.every((term) => text.includes(term));
};

const TokenValue = ({
    value,
    reference,
    paletteSource,
}: {
    value: string;
    reference: string;
    paletteSource: string;
}) => (
    <span className={tokenReferenceValueClasses}>
        {value.startsWith('#') ? <ColorSwatch light={value} size='sm' /> : <span />}
        <span className={tokenReferenceValueTextClasses}>
            <code className={tokenReferenceCodeClasses}>{paletteSource || value}</code>
            {reference.startsWith('var(') && <span className={tokenReferenceMetaClasses}>{reference}</span>}
            {paletteSource && value.startsWith('#') && <span className={tokenReferenceMetaClasses}>{value}</span>}
            {value === 'inherit' && <span className={tokenReferenceMetaClasses}>Uses the surrounding color</span>}
        </span>
    </span>
);

/** True when a token resolves to the same value in light and dark mode. */
const isSameInBothThemes = (row: TokenRow) => row.light.toUpperCase() === row.dark.toUpperCase();

const TokenName = ({ row }: { row: TokenRow }) => (
    <th scope='row' className={tokenReferenceCellClasses}>
        <code className={tokenReferenceNameClasses}>{row.token}</code>
        {row.components.length > 0 && <span className={tokenReferenceMetaClasses}>{row.components.join(', ')}</span>}
        {row.utilities && <span className={tokenReferenceMetaClasses}>Utilities: {row.utilities.join(', ')}</span>}
    </th>
);

type TokenTableProps = {
    title: string;
    description: string;
    rows: TokenRow[];
    /** Show separate Light and Dark columns, or one Value column for tokens that are the same in both. */
    themed: boolean;
};

const TokenTable = ({ title, description, rows, themed }: TokenTableProps) => {
    const headingId = useId();
    return (
        <section className={tokenReferenceSectionClasses} aria-labelledby={headingId}>
            <h3 id={headingId} className={tokenReferenceHeadingClasses}>
                {title} <span className={tokenReferenceCountClasses}>({rows.length})</span>
            </h3>
            <p className={tokenReferenceSummaryClasses}>{description}</p>
            <div className={tokenReferenceTableWrapperClasses}>
                <table className={tokenReferenceTableClasses}>
                    <colgroup>
                        <col className={themed ? 'w-[34%]' : 'w-1/2'} />
                        <col className={themed ? 'w-[33%]' : 'w-1/2'} />
                        {themed && <col className='w-[33%]' />}
                    </colgroup>
                    <thead>
                        <tr>
                            <th scope='col' className={tokenReferenceHeadCellClasses}>
                                Token and components
                            </th>
                            {themed ? (
                                <>
                                    <th scope='col' className={tokenReferenceHeadCellClasses}>
                                        Light
                                    </th>
                                    <th scope='col' className={tokenReferenceHeadCellClasses}>
                                        Dark
                                    </th>
                                </>
                            ) : (
                                <th scope='col' className={tokenReferenceHeadCellClasses}>
                                    Value in both themes
                                </th>
                            )}
                        </tr>
                    </thead>
                    <tbody>
                        {rows.map((row) => (
                            <tr key={row.token} className={tokenReferenceRowClasses}>
                                <TokenName row={row} />
                                <td className={tokenReferenceCellClasses}>
                                    <TokenValue
                                        value={row.light}
                                        reference={row.lightReference}
                                        paletteSource={row.lightPalette}
                                    />
                                </td>
                                {themed && (
                                    <td className={tokenReferenceCellClasses}>
                                        <TokenValue
                                            value={row.dark}
                                            reference={row.darkReference}
                                            paletteSource={row.darkPalette}
                                        />
                                    </td>
                                )}
                            </tr>
                        ))}
                    </tbody>
                </table>
                {rows.length === 0 && (
                    <p className={tokenReferenceEmptyClasses}>
                        No tokens in this table match. Try fewer words or pick All tokens.
                    </p>
                )}
            </div>
        </section>
    );
};

export type TokenReferenceProps = {
    /** The filter selected when the tables first render. */
    initialScope?: TokenScope;
};

/**
 * Every CSS variable the Doodle plugin defines, with the value it resolves to, the palette shade it comes from, and
 * the components and utilities that read it. Tokens that change with the theme and tokens that stay the same are in
 * separate tables.
 */
export const TokenReference = ({ initialScope = 'all' }: TokenReferenceProps) => {
    const [query, setQuery] = useState('');
    const [scope, setScope] = useState(initialScope);
    const searchId = useId();

    const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const visible = tokenRows.filter((row) => inScope(row, scope) && matchesSearch(row, terms));
    const themedRows = visible.filter((row) => !isSameInBothThemes(row));
    const fixedRows = visible.filter(isSameInBothThemes);

    return (
        <div className={tokenReferenceClasses}>
            <div className={tokenReferenceControlsClasses}>
                <div className={tokenReferenceSearchClasses}>
                    <label htmlFor={searchId}>Search for a component, token, utility, palette shade or hex</label>
                    <input
                        id={searchId}
                        type='search'
                        className={tokenReferenceInputClasses}
                        value={query}
                        onChange={(event) => setQuery(event.target.value)}
                        placeholder='Example: Input disabled, or #616161'
                    />
                </div>
            </div>

            <div className={tokenReferenceFilterGroupClasses} role='group' aria-label='Filter by scope'>
                {scopes.map(({ value, label }) => (
                    <button
                        key={value}
                        type='button'
                        aria-pressed={scope === value}
                        className={tokenReferenceFilterVariants({ selected: scope === value })}
                        onClick={() => setScope(value)}>
                        {label}
                    </button>
                ))}
            </div>

            <p className={tokenReferenceSummaryClasses} role='status' aria-live='polite'>
                {visible.length} of {tokenRows.length} tokens: {themedRows.length} change with the theme,{' '}
                {fixedRows.length} stay the same.
            </p>

            <TokenTable
                title='Changes with the theme'
                description='These tokens have a different value in light and dark mode.'
                rows={themedRows}
                themed
            />
            <TokenTable
                title='Same in both themes'
                description='These tokens resolve to the same value in light and dark mode, such as the risk badge colors.'
                rows={fixedRows}
                themed={false}
            />
        </div>
    );
};
