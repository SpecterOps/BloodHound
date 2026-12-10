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
import { useCallback } from 'react';
import { NavigateOptions, useSearchParams } from 'react-router-dom';
import { MappedStringLiteral } from '../../types';
import { EntityRelationshipQueryTypes, entityRelationshipEndpoints } from '../../utils/content';
import { setParamsFactory } from '../../utils/searchParams/searchParams';
import { EdgeCheckboxType } from '../../views/Explore/ExploreSearch/EdgeFilter/edgeCategories';

export type ExploreSearchTab = 'node' | 'pathfinding' | 'cypher';
type SearchType = ExploreSearchTab | 'relationship' | 'composition' | 'aclinheritance';

export type ExploreQueryParams = {
    exploreSearchTab: ExploreSearchTab | null;
    primarySearch: string | null;
    secondarySearch: string | null;
    tertiarySearch: string | null;
    quaternarySearch: string | null;
    cypherSearch: string | null;
    searchType: SearchType | null;
    expandedPanelSections: string[] | null;
    selectedItem: string | null;
    relationshipQueryType: EntityRelationshipQueryTypes | null;
    relationshipQueryItemId: string | null;
    pathFilters: EdgeCheckboxType['edgeType'][] | null;
    excludedPathFilters: EdgeCheckboxType['edgeType'][] | null;
};

export const acceptedExploreSearchTabs = {
    node: 'node',
    pathfinding: 'pathfinding',
    cypher: 'cypher',
} satisfies MappedStringLiteral<ExploreSearchTab, ExploreSearchTab>;

export const parseSearchTab = (paramValue: string | null): ExploreSearchTab | null => {
    if (paramValue && paramValue in acceptedExploreSearchTabs) {
        return paramValue as ExploreSearchTab;
    }
    return null;
};

export const acceptedSearchTypes = {
    ...acceptedExploreSearchTabs,
    relationship: 'relationship',
    composition: 'composition',
    aclinheritance: 'aclinheritance',
} satisfies MappedStringLiteral<SearchType, SearchType>;

export const parseSearchType = (paramValue: string | null): SearchType | null => {
    if (paramValue && paramValue in acceptedSearchTypes) {
        return paramValue as SearchType;
    }
    return null;
};

export const parseRelationshipQueryType = (paramValue: string | null): EntityRelationshipQueryTypes | null => {
    if (paramValue && paramValue in entityRelationshipEndpoints) {
        return paramValue as EntityRelationshipQueryTypes;
    }
    return null;
};

interface UseExploreParamsReturn extends ExploreQueryParams {
    setExploreParams: (params: Partial<ExploreQueryParams>, navigateOpts?: NavigateOptions) => void;
}

export const useExploreParams = (): UseExploreParamsReturn => {
    const [searchParams, setSearchParams] = useSearchParams();

    return {
        exploreSearchTab: parseSearchTab(searchParams.get('exploreSearchTab')),
        primarySearch: searchParams.get('primarySearch'),
        secondarySearch: searchParams.get('secondarySearch'),
        tertiarySearch: searchParams.get('tertiarySearch'),
        quaternarySearch: searchParams.get('quaternarySearch'),
        cypherSearch: searchParams.get('cypherSearch'),
        searchType: parseSearchType(searchParams.get('searchType')),
        expandedPanelSections: searchParams.getAll('expandedPanelSections'),
        selectedItem: searchParams.get('selectedItem'),
        relationshipQueryType: parseRelationshipQueryType(searchParams.get('relationshipQueryType')),
        relationshipQueryItemId: searchParams.get('relationshipQueryItemId'),
        pathFilters: searchParams.getAll('pathFilters'),
        excludedPathFilters: searchParams.getAll('excludedPathFilters'),
        setExploreParams: useCallback(
            (updatedParams: Partial<ExploreQueryParams>, navigateOpts?: NavigateOptions) =>
                setParamsFactory(
                    setSearchParams,
                    [
                        'exploreSearchTab',
                        'primarySearch',
                        'secondarySearch',
                        'tertiarySearch',
                        'quaternarySearch',
                        'cypherSearch',
                        'searchType',
                        'expandedPanelSections',
                        'selectedItem',
                        'relationshipQueryType',
                        'relationshipQueryItemId',
                        'pathFilters',
                        'excludedPathFilters',
                    ],
                    navigateOpts
                )(updatedParams),
            [setSearchParams]
        ),
    };
};
