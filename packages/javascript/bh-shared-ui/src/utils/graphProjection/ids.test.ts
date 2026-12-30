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

import {
    COLLAPSED_ID_PREFIX,
    compareIds,
    createGroupEdgeId,
    createLeafGroupId,
    createRelationshipGroupId,
    isCollapsedItemId,
} from './ids';

const groupId = 'collapsed:leaf:42:out:MemberOf:User';

describe('createLeafGroupId', () => {
    it('builds a deterministic id from the group signature', () => {
        expect(createLeafGroupId({ anchorId: '42', direction: 'out', edgeKind: 'MemberOf', nodeKind: 'User' })).toBe(
            groupId
        );
        expect(groupId.startsWith(COLLAPSED_ID_PREFIX)).toBe(true);
    });

    it('keeps signatures distinct when parts contain the separator', () => {
        expect(createLeafGroupId({ anchorId: '1:out', direction: 'out', edgeKind: 'A', nodeKind: 'B' })).not.toBe(
            createLeafGroupId({ anchorId: '1', direction: 'out', edgeKind: 'out:A', nodeKind: 'B' })
        );
    });
});

describe('createRelationshipGroupId', () => {
    it('builds the id from the ordered pair', () => {
        expect(createRelationshipGroupId('a', 'b')).toBe('collapsed:rel:a:b');
        expect(isCollapsedItemId(createRelationshipGroupId('a', 'b'))).toBe(true);
    });

    it('keeps pairs distinct when ids contain the separator', () => {
        expect(createRelationshipGroupId('1:2', '3')).not.toBe(createRelationshipGroupId('1', '2:3'));
    });
});

describe('createGroupEdgeId', () => {
    it('suffixes the group id', () => {
        expect(createGroupEdgeId('collapsed:x')).toBe('collapsed:x|edge');
    });
});

describe('isCollapsedItemId', () => {
    it.each([groupId, `${groupId}|edge`])('is true for %s', (itemId) => {
        expect(isCollapsedItemId(itemId)).toBe(true);
    });

    it.each(['rel_1', '1', 'node_S-1-5-21', '', null, undefined])('is false for %s', (itemId) => {
        expect(isCollapsedItemId(itemId)).toBe(false);
    });
});

describe('compareIds', () => {
    it('orders numeric ids numerically and other ids naturally', () => {
        expect(['10', '9', 'a2', 'a10'].sort(compareIds)).toEqual(['9', '10', 'a2', 'a10']);
    });

    it('orders distinct ids that compare equal numerically the same way regardless of input order', () => {
        expect(['u1', 'u01'].sort(compareIds)).toEqual(['u01', 'u1']);
        expect(['u01', 'u1'].sort(compareIds)).toEqual(['u01', 'u1']);
        expect(compareIds('u1', 'u1')).toBe(0);
    });
});
