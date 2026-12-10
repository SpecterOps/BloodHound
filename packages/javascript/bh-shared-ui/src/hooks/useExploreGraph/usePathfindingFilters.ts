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

import { useState } from 'react';
import { areArraysSimilar } from '../../utils';
import { EdgeCheckboxType } from '../../views/Explore/ExploreSearch/EdgeFilter/edgeCategories';
import { useEdgeCategories } from '../../views/Explore/ExploreSearch/EdgeFilter/useEdgeCategories';
import { ExploreQueryParams, useExploreParams } from '../useExploreParams';
import { EMPTY_FILTER_VALUE } from './queries';
import { extractEdgeTypes, getInitialPathFilters, mapParamsToFilters } from './utils';

type OpenedDialogState = {
    checkedTypes: string[];
    unlistedExclusions: string[];
};

export type UnlistedExclusion = { edgeType: string; included: boolean };

export const usePathfindingFilters = () => {
    const [selectedFilters, updateSelectedFilters] = useState<EdgeCheckboxType[]>([]);
    // Right-click exclusions the dialog has no checkbox for, minus any the user chose to include again.
    const [keptUnlistedExclusions, setKeptUnlistedExclusions] = useState<string[]>([]);
    const [openedState, setOpenedState] = useState<OpenedDialogState | null>(null);
    const { pathFilters, excludedPathFilters, setExploreParams } = useExploreParams();
    const { edgeCategories, isLoading } = useEdgeCategories();

    const filters = getInitialPathFilters(edgeCategories);
    const types = extractEdgeTypes(filters);
    const excludedTypes = excludedPathFilters ?? [];
    // The URL uses a sentinel to distinguish an empty allowlist from the defaults.
    const includedTypes = pathFilters?.length ? (pathFilters[0] === EMPTY_FILTER_VALUE ? [] : pathFilters) : null;
    const isExclusionFilter = !includedTypes && excludedTypes.length > 0;
    const getAppliedFilters = () =>
        mapParamsToFilters(includedTypes ?? types.filter((type) => !excludedTypes.includes(type)), filters);

    // Instead of tracking this in an effect, we want to create a callback to let the consumer decide when to sync down
    // query params. This is useful for our filter form where we only want to sync once when the user opens it
    const initialize = () => {
        const appliedFilters = getAppliedFilters();
        const unlistedExclusions = isExclusionFilter ? excludedTypes.filter((type) => !types.includes(type)) : [];
        updateSelectedFilters(appliedFilters);
        setKeptUnlistedExclusions(unlistedExclusions);
        setOpenedState({ checkedTypes: extractEdgeTypes(appliedFilters), unlistedExclusions });
    };

    const handleUpdateFilters = (checked: EdgeCheckboxType[]) => updateSelectedFilters(checked);

    const handleUpdateUnlistedExclusion = (edgeType: string, included: boolean) =>
        setKeptUnlistedExclusions((kept) => {
            const others = kept.filter((type) => type !== edgeType);
            return included ? others : [...others, edgeType];
        });

    const getAllowlistParams = (edgeTypes: string[]): Partial<ExploreQueryParams> => ({
        pathFilters: edgeTypes.length ? edgeTypes : [EMPTY_FILTER_VALUE],
        excludedPathFilters: null,
    });
    const applyAllowlist = (edgeTypes: string[]) => setExploreParams(getAllowlistParams(edgeTypes));

    const handleApplyFilters = () => {
        const checkedTypes = extractEdgeTypes(selectedFilters);
        // Edits that end where the dialog started are not applied.
        if (
            openedState &&
            areArraysSimilar(checkedTypes, openedState.checkedTypes) &&
            areArraysSimilar(keptUnlistedExclusions, openedState.unlistedExclusions)
        ) {
            return;
        }

        if (!checkedTypes.length) {
            applyAllowlist([]);
        } else if (isExclusionFilter) {
            // Opened on right-click exclusions: stay "defaults minus exclusions" so edge types the dialog
            // doesn't list keep their default behavior instead of dropping out of the search.
            const exclusions = [...types.filter((type) => !checkedTypes.includes(type)), ...keptUnlistedExclusions];
            setExploreParams({ pathFilters: null, excludedPathFilters: exclusions.length ? exclusions : null });
        } else if (areArraysSimilar(types, checkedTypes)) {
            setExploreParams({ pathFilters: null, excludedPathFilters: null });
        } else {
            applyAllowlist(checkedTypes);
        }
    };

    // The graph menu operates on the applied URL filters, independently of any dialog edits.
    const canExcludeEdgeType = (edgeType: string) =>
        includedTypes ? includedTypes.includes(edgeType) : !excludedTypes.includes(edgeType);
    // Search param updates made in the same event overwrite each other, so callers pass any other
    // param changes here to land them in the same update as the filter.
    const excludeEdgeType = (edgeType: string, otherParams: Partial<ExploreQueryParams> = {}) => {
        if (!canExcludeEdgeType(edgeType)) return;
        const filterParams = includedTypes
            ? getAllowlistParams(includedTypes.filter((type) => type !== edgeType))
            : { excludedPathFilters: [...excludedTypes, edgeType] };
        setExploreParams({ ...otherParams, ...filterParams });
    };

    return {
        selectedFilters,
        initialize,
        handleApplyFilters,
        handleUpdateFilters,
        canExcludeEdgeType,
        excludeEdgeType,
        unlistedExclusions: (openedState?.unlistedExclusions ?? []).map(
            (edgeType): UnlistedExclusion => ({ edgeType, included: !keptUnlistedExclusions.includes(edgeType) })
        ),
        handleUpdateUnlistedExclusion,
        isLoading,
    };
};
