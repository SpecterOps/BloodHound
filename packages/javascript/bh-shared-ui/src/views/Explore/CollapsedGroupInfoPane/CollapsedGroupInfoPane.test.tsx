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
import { LeafNodeGroup, leafNodeRule, RelationshipGroup, relationshipRule } from '../../../utils/graphProjection';
import {
    AB_GROUP_ID,
    MEMBER_OF_GROUP_ID,
    memberOfInput,
    parallelEdgesInput,
    testEdge,
    testInput,
    testNode,
} from '../../../utils/graphProjection/mocks';
import { planCollapse } from '../../../utils/graphProjection/plan';
import { LeafGroupInfoPane, RelationshipGroupInfoPane } from './CollapsedGroupInfoPane';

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

const setupRelationship = () => {
    const input = parallelEdgesInput();
    const group = planCollapse(input, [relationshipRule]).groups[AB_GROUP_ID] as RelationshipGroup;
    const onSelectRelationship = vi.fn();
    render(
        <RelationshipGroupInfoPane
            group={group}
            source={input.nodes[group.sourceId]}
            target={input.nodes[group.targetId]}
            relationships={group.memberEdgeIds.map((edgeId) => input.edges[edgeId])}
            onSelectRelationship={onSelectRelationship}
        />
    );
    return { onSelectRelationship, user: userEvent.setup() };
};

describe('RelationshipGroupInfoPane', () => {
    it('summarizes the aggregate', () => {
        setupRelationship();

        expect(screen.getByRole('heading', { name: '3 relationships' })).toBeInTheDocument();
        expect(screen.getByText('A@CORP → B@CORP')).toBeInTheDocument();
        expect(screen.getByText('3')).toBeInTheDocument();
    });

    it('lists each relationship by kind', () => {
        setupRelationship();

        expect(screen.getByRole('button', { name: 'AdminTo' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'CanRDP' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'HasSession' })).toBeInTheDocument();
    });

    it('selects a relationship when it is clicked', async () => {
        const { onSelectRelationship, user } = setupRelationship();

        await user.click(screen.getByRole('button', { name: 'CanRDP' }));

        expect(onSelectRelationship).toHaveBeenCalledWith('ab2');
    });
});
