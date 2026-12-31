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
import { ReactNode } from 'react';

/** Renders `code` and **bold** spans in a cell, the two bits of Markdown the docs tables use. */
const renderInline = (text: string): ReactNode[] =>
    text
        .split(/(`[^`]+`|\*\*[^*]+\*\*)/)
        .filter(Boolean)
        .map((part, index) => {
            if (part.startsWith('`')) return <code key={index}>{part.slice(1, -1)}</code>;
            if (part.startsWith('**')) return <strong key={index}>{part.slice(2, -2)}</strong>;
            return part;
        });

export type DocTableProps = {
    head: string[];
    rows: string[][];
};

/**
 * A table for the styleguide docs pages. Storybook's MDX does not include GitHub-flavored Markdown tables, so the
 * pages use this instead. Plain table markup picks up the Storybook docs table styles.
 */
export const DocTable = ({ head, rows }: DocTableProps) => (
    <table>
        <thead>
            <tr>
                {head.map((cell) => (
                    <th key={cell} scope='col'>
                        {renderInline(cell)}
                    </th>
                ))}
            </tr>
        </thead>
        <tbody>
            {rows.map((row) => (
                <tr key={row.join('|')}>
                    {row.map((cell, index) => (
                        <td key={index}>{renderInline(cell)}</td>
                    ))}
                </tr>
            ))}
        </tbody>
    </table>
);
