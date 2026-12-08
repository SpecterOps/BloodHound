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

import { act, renderHook } from '../../test-utils';
import { useExploreGraphQueryKey } from './useExploreGraphQueryKey';
import { useExploreParams } from './useExploreParams';

describe('useExploreGraphQueryKey', () => {
    it('changes only when explore search params change', () => {
        const { result } = renderHook(() => ({ queryKey: useExploreGraphQueryKey(), params: useExploreParams() }), {
            route: '/?searchType=cypher&cypherSearch=abc',
        });
        const initial = result.current.queryKey;

        act(() => result.current.params.setExploreParams({ exploreSearchTab: 'node' }));
        expect(result.current.queryKey).toBe(initial);

        act(() => result.current.params.setExploreParams({ cypherSearch: 'def' }));
        expect(result.current.queryKey).not.toBe(initial);
    });
});
