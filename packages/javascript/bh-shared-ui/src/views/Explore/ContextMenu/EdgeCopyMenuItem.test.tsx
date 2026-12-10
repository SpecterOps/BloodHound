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

import userEvent from '@testing-library/user-event';
import { Menu, MenuContent } from 'doodle-ui';
import { fireEvent, render, screen } from '../../../test-utils';
import EdgeCopyMenuItem from './EdgeCopyMenuItem';

const renderMenu = (edgeKey: string, edgeKind: string) =>
    render(
        <Menu open modal={false}>
            <MenuContent>
                <EdgeCopyMenuItem edgeKey={edgeKey} edgeKind={edgeKind} />
            </MenuContent>
        </Menu>
    );

const openCopyOptions = async () => {
    const user = userEvent.setup();
    await user.click(screen.getByRole('menuitem', { name: /copy/i }));
};

describe('EdgeCopyMenuItem', () => {
    it.each([
        ['Edge type', "Vendor'sEdge"],
        ['Cypher for this edge', 'MATCH p = ()-[r]->() WHERE id(r) = 123 RETURN p'],
        ['Cypher for this edge type', "MATCH p = ()-[r]->() WHERE type(r) = 'Vendor\\'sEdge' RETURN p LIMIT 100"],
    ])('copies %s', async (name, expected) => {
        renderMenu('rel_123', "Vendor'sEdge");
        await openCopyOptions();

        fireEvent.click(await screen.findByRole('menuitem', { name }));

        expect(await navigator.clipboard.readText()).toBe(expected);
    });

    it('offers no node options', async () => {
        renderMenu('rel_123', 'MemberOf');
        await openCopyOptions();

        await screen.findByRole('menuitem', { name: 'Edge type' });
        expect(screen.queryByRole('menuitem', { name: 'Object ID' })).not.toBeInTheDocument();
        expect(screen.queryByRole('menuitem', { name: 'Name' })).not.toBeInTheDocument();
    });

    it('disables the single-edge Cypher when the key has no relationship ID', async () => {
        renderMenu('not-a-relationship', 'MemberOf');
        await openCopyOptions();

        expect(await screen.findByRole('menuitem', { name: 'Cypher for this edge' })).toHaveAttribute(
            'aria-disabled',
            'true'
        );
    });
});
