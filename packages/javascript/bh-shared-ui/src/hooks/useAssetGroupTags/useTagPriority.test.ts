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
    AssetGroupTag,
    AssetGroupTagTypeLabel,
    AssetGroupTagTypeOwned,
    AssetGroupTagTypeZone,
} from 'js-client-library';
import { createTagPriorityMap } from './useTagPriority';

const tag = (overrides: Partial<AssetGroupTag>) => ({ glyph: null, ...overrides }) as AssetGroupTag;

describe('createTagPriorityMap', () => {
    it('maps tag kinds to positions, ranking null positions last and skipping owned', () => {
        const tags = [
            tag({ name: 'Tier Zero', position: 1, type: AssetGroupTagTypeZone }),
            tag({ name: 'Owned', position: null, type: AssetGroupTagTypeOwned }),
            tag({ name: 'Custom Label', position: null, type: AssetGroupTagTypeLabel }),
        ];

        expect(createTagPriorityMap(tags)).toEqual({ Tag_Tier_Zero: 1, Tag_Custom_Label: Number.MAX_SAFE_INTEGER });
    });

    it('returns an empty map without tags', () => {
        expect(createTagPriorityMap(undefined)).toEqual({});
    });
});
