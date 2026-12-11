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
import { render, screen } from '../../../test-utils';
import { LeafNodeGroup, leafNodeRule } from '../../../utils/graphProjection';
import { MEMBER_OF_GROUP_ID, memberOfInput, testEdge, testInput, testNode } from '../../../utils/graphProjection/mocks';
import { planCollapse } from '../../../utils/graphProjection/plan';
import { LeafGroupInfoPane } from './CollapsedGroupInfoPane';

const setupLeaf = (input = memberOfInput(), groupId = MEMBER_OF_GROUP_ID) => {
    const group = planCollapse(input, [leafNodeRule]).groups[groupId] as LeafNodeGroup;
    const onSelectMember = vi.fn();
    render(
        <LeafGroupInfoPane
            group={group}
            anchor={input.nodes[group.anchorId]}
            members={group.memberIds.map((memberId) => input.nodes[memberId])}
            onSelectMember={onSelectMember}
        />
    );
    return { onSelectMember, user: userEvent.setup() };
};

describe('LeafGroupInfoPane', () => {
    it('summarizes the group', () => {
        setupLeaf();

        expect(screen.getByRole('heading', { name: '3 × User' })).toBeInTheDocument();
        expect(screen.getByText('User')).toBeInTheDocument();
        expect(screen.getByText('MemberOf (members → G@CORP)')).toBeInTheDocument();
        expect(screen.getByText('G@CORP')).toBeInTheDocument();
    });

    it('describes inbound relationships from the neighbor', () => {
        const input = testInput(
            [testNode('g', 'OU'), testNode('c1', 'Computer'), testNode('c2', 'Computer')],
            [testEdge('e1', 'g', 'c1', 'Contains'), testEdge('e2', 'g', 'c2', 'Contains')]
        );
        setupLeaf(input, 'collapsed:leaf:g:in:Contains:Computer');

        expect(screen.getByText('Contains (G@CORP → members)')).toBeInTheDocument();
    });

    it('selects a member when it is clicked', async () => {
        const { onSelectMember, user } = setupLeaf();

        await user.click(screen.getByText('U2@CORP'));

        expect(onSelectMember).toHaveBeenCalledWith('u2');
    });
});
