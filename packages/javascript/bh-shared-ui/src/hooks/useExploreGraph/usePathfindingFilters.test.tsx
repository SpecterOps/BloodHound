// Copyright 2025 Specter Ops, Inc.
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
import {
    BUILTIN_EDGE_CATEGORIES,
    COMMON_EDGE_CATEGORY,
} from '../../views/Explore/ExploreSearch/EdgeFilter/edgeCategories';
import { EMPTY_FILTER_VALUE, INITIAL_FILTERS } from './queries';
import { usePathfindingFilters } from './usePathfindingFilters';
import { extractEdgeTypes, getInitialPathFilters } from './utils';

const TEST_FILTER = INITIAL_FILTERS[0];

// test-utils renders without an AppNameProvider, so the hook sees BloodHound Enterprise and includes the common category
const ENTERPRISE_INITIAL_FILTERS = getInitialPathFilters([...BUILTIN_EDGE_CATEGORIES, COMMON_EDGE_CATEGORY]);

describe('usePathfindingFilters', () => {
    it('initializes the list with all filters checked by default', async () => {
        const hook = renderHook(() => usePathfindingFilters());

        await act(() => hook.result.current.initialize());

        expect(hook.result.current.selectedFilters).toEqual(ENTERPRISE_INITIAL_FILTERS);
    });

    it('will update the selected filters based on the values stored in query params when the initialize function is called', async () => {
        const url = `?pathFilters=${TEST_FILTER.edgeType}`;
        const hook = renderHook(() => usePathfindingFilters(), { route: url });

        await act(() => hook.result.current.initialize());

        const edgeTypesInFilter = extractEdgeTypes(hook.result.current.selectedFilters);
        expect(edgeTypesInFilter).toEqual([TEST_FILTER.edgeType]);
    });

    it('allows you to update the list of selected filters, only updating the url after calling the apply function', async () => {
        const hook = renderHook(() => usePathfindingFilters());

        await act(() => hook.result.current.handleUpdateFilters([TEST_FILTER]));

        expect(hook.result.current.selectedFilters).toEqual([TEST_FILTER]);
        expect(window.location.search).toEqual('');

        await act(() => hook.result.current.handleApplyFilters());

        expect(hook.result.current.selectedFilters).toEqual([TEST_FILTER]);
        expect(window.location.search).toEqual(`?pathFilters=${TEST_FILTER.edgeType}`);
    });

    it('allows you to cancel filter updates before applying them to the url and reset to the default filter state', async () => {
        const hook = renderHook(() => usePathfindingFilters());

        await act(() => hook.result.current.handleUpdateFilters([TEST_FILTER]));
        await act(() => hook.result.current.initialize());

        expect(hook.result.current.selectedFilters).toEqual(ENTERPRISE_INITIAL_FILTERS);
        expect(window.location.search).toEqual('');
    });

    it('adds to the default exclusions without creating an allowlist, including types absent from the dialog', async () => {
        const hook = renderHook(() => usePathfindingFilters());

        await act(() => hook.result.current.excludeEdgeType(TEST_FILTER.edgeType));
        await act(() => hook.result.current.excludeEdgeType('UnlistedRelationshipKind'));

        const params = new URLSearchParams(window.location.search);
        expect(params.getAll('excludedPathFilters')).toEqual([TEST_FILTER.edgeType, 'UnlistedRelationshipKind']);
        expect(params.has('pathFilters')).toBe(false);
        expect(hook.result.current.canExcludeEdgeType(TEST_FILTER.edgeType)).toBe(false);

        await act(() => hook.result.current.initialize());
        expect(extractEdgeTypes(hook.result.current.selectedFilters)).not.toContain(TEST_FILTER.edgeType);
        await act(() => hook.result.current.handleApplyFilters());
        expect(window.location.search).toBe(`?${params}`);
    });

    it('represents an empty allowlist when excluding its last type', async () => {
        const hook = renderHook(() => usePathfindingFilters(), { route: `?pathFilters=${TEST_FILTER.edgeType}` });

        await act(() => hook.result.current.excludeEdgeType(TEST_FILTER.edgeType));

        expect(window.location.search).toBe(`?pathFilters=${EMPTY_FILTER_VALUE}`);
    });

    it('keeps the allowlist explicit even when the remaining types match the dialog defaults', async () => {
        const defaultTypes = extractEdgeTypes(ENTERPRISE_INITIAL_FILTERS);
        const unlistedType = 'UnlistedRelationshipKind';
        const params = new URLSearchParams();
        [...defaultTypes, unlistedType].forEach((type) => params.append('pathFilters', type));
        const hook = renderHook(() => usePathfindingFilters(), { route: `?${params}` });

        await act(() => hook.result.current.excludeEdgeType(unlistedType));

        expect(new URLSearchParams(window.location.search).getAll('pathFilters')).toEqual(defaultTypes);
    });
});
