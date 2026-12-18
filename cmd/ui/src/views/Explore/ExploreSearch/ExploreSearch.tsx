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

import {
    IconDefinition,
    faChevronDown,
    faChevronUp,
    faCode,
    faDirections,
    faSearch,
} from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import {
    CypherSearch,
    ExploreQueryParams,
    ExploreSearchTab,
    NodeSearch,
    PathfindingSearch,
    cn,
    encodeCypherQuery,
    isGraphResponse,
    useCypherSearch,
    useExploreParams,
    useExploreSelectedItem,
    useNodeSearch,
    usePathfindingFilters,
    usePathfindingSearch,
} from 'bh-shared-ui';
import { IconButton, Tabs, TabsContent, TabsList, TabsTrigger } from 'doodle-ui';
import { FlatGraphResponse, GraphResponse } from 'js-client-library';
import React, { useState } from 'react';
import { setAutoRunQueries, setTimeoutSetting } from 'src/ducks/global/actions';
import { useAppDispatch, useAppSelector } from 'src/store';

const tabs: { value: ExploreSearchTab; label: string; icon: IconDefinition }[] = [
    {
        value: 'node',
        label: 'Search',
        icon: faSearch,
    },
    {
        value: 'pathfinding',
        label: 'Pathfinding',
        icon: faDirections,
    },
    {
        value: 'cypher',
        label: 'Cypher',
        icon: faCode,
    },
];

const isExploreSearchTab = (value: unknown): value is ExploreSearchTab => tabs.some((tab) => tab.value === value);

const getTab = (exploreSearchTab: ExploreQueryParams['exploreSearchTab']): ExploreSearchTab => {
    if (isExploreSearchTab(exploreSearchTab)) return exploreSearchTab;
    return 'node';
};

const ExploreSearch: React.FC = () => {
    /* Hooks */
    const { cypherSearch, exploreSearchTab, setExploreParams } = useExploreParams();
    const { clearSelectedItem, setSelectedItem } = useExploreSelectedItem();

    const nodeSearchState = useNodeSearch();
    const pathfindingSearchState = usePathfindingSearch();
    const cypherSearchState = useCypherSearch();

    // We can move this back down into the filter modal once we remove the redux implementation
    const pathfindingFilterState = usePathfindingFilters();

    const activeTab = getTab(exploreSearchTab);
    const activeTabLabel = tabs.find((tab) => tab.value === activeTab)?.label;

    const [showSearchWidget, setShowSearchWidget] = useState(true);

    /* Event Handlers */
    const handleTabChange = (nextTab: string) => {
        if (!isExploreSearchTab(nextTab) || nextTab === activeTab) return;

        const teardownParams = teardownActiveTab(activeTab);
        const setupParams = setupNextTab(nextTab);

        setExploreParams({ ...teardownParams, ...setupParams });
    };

    // Clean up query params from previous tab, removing query params when the field has been edited since the last search
    const teardownActiveTab = (tab: ExploreSearchTab): Partial<ExploreQueryParams> => {
        const params: Partial<ExploreQueryParams> = {};

        if (tab === 'node') {
            if (!nodeSearchState.selectedItem) {
                params.primarySearch = null;
                pathfindingSearchState.handleSourceNodeEdited(nodeSearchState.searchTerm);
            }
        }
        if (tab === 'pathfinding') {
            if (!pathfindingSearchState.sourceSelectedItem) {
                params.primarySearch = null;
                nodeSearchState.editSourceNode(pathfindingSearchState.sourceSearchTerm);
            }
            if (!pathfindingSearchState.destinationSelectedItem) {
                params.secondarySearch = null;
            }
            if (!pathfindingSearchState.nodes[2]?.selectedItem) {
                params.tertiarySearch = null;
            }
            if (!pathfindingSearchState.nodes[3]?.selectedItem) {
                params.quaternarySearch = null;
            }
        }
        if (tab === 'cypher') {
            if (!cypherSearchState.cypherQuery) {
                params.cypherSearch = null;
            }
        }
        return params;
    };

    // Set up up query params for the incoming tab. should only update the query type if the query can be performed
    const setupNextTab = (tab: ExploreSearchTab): Partial<ExploreQueryParams> => {
        const params: Partial<ExploreQueryParams> = {};

        if (tab === 'node') {
            if (nodeSearchState.selectedItem) {
                params.searchType = 'node';
            }
            params.exploreSearchTab = 'node';
        }
        if (tab === 'pathfinding') {
            if (pathfindingSearchState.sourceSelectedItem && pathfindingSearchState.destinationSelectedItem) {
                params.searchType = 'pathfinding';
            } else if (pathfindingSearchState.sourceSelectedItem || pathfindingSearchState.destinationSelectedItem) {
                params.searchType = 'node';
            }
            params.exploreSearchTab = 'pathfinding';
        }
        if (tab === 'cypher') {
            if (cypherSearchState.cypherQuery) {
                params.searchType = 'cypher';
            }
            params.cypherSearch = encodeCypherQuery(cypherSearchState.cypherQuery);
            params.exploreSearchTab = 'cypher';
        }
        return params;
    };

    //auto run queries
    const autoRun = useAppSelector((state) => state.global.view.autoRunQueries);
    const dispatch = useAppDispatch();
    const handleAutoRunChange = (autoRun: boolean) => {
        dispatch(setAutoRunQueries(autoRun));
    };

    // disable query timeout
    const disableTimeout = useAppSelector((state) => state.global.view.timeoutSetting);
    const handleDisableTimeoutChange = (disableTimeout: boolean) => {
        dispatch(setTimeoutSetting(disableTimeout));
    };

    const handleQuerySuccess: (data: GraphResponse | FlatGraphResponse) => void = (data) => {
        if (isGraphResponse(data)) {
            const returnedNodes = Object.keys(data.data.nodes || {});

            const keepSearchMenuOpenBecauseNoCypherQuery = !cypherSearch && exploreSearchTab === 'cypher';
            const shouldCloseMenu = !keepSearchMenuOpenBecauseNoCypherQuery && returnedNodes.length >= 1;

            if (returnedNodes.length > 1) {
                clearSelectedItem();
            } else if (returnedNodes.length === 1) {
                setSelectedItem(returnedNodes[0]);
            }

            if (shouldCloseMenu) {
                setShowSearchWidget(false);
            }
        }
    };

    return (
        <div data-testid='explore_search-container' className='h-full min-h-0 w-[600px] flex flex-col'>
            {/* Added for Screen Reader */}
            <h2 className='sr-only'>{`${activeTabLabel} tab`}</h2>
            <Tabs
                value={activeTab}
                onValueChange={handleTabChange}
                activationMode='manual'
                className='flex min-h-0 flex-col rounded-lg bg-surface-subtle border border-solid border-neutral-light-4 dark:border-neutral-900'>
                <div
                    className={cn(
                        'h-10 shrink-0 w-full flex gap-1 items-center rounded-t-lg pointer-events-auto text-main bg-surface-subtle',
                        { 'rounded-b-lg overflow-y-hidden': !showSearchWidget }
                    )}
                    data-testid='explore_search-container_header'>
                    <IconButton
                        data-testid='explore_search-container_header_expand-collapse-button'
                        aria-label={`${showSearchWidget ? 'Hide' : 'Show'} search widget`}
                        className='mx-2 rounded-sm'
                        onClick={() => {
                            setShowSearchWidget((v) => !v);
                        }}>
                        <FontAwesomeIcon icon={showSearchWidget ? faChevronUp : faChevronDown} size='sm' />
                    </IconButton>
                    <TabsList className='h-10 w-full gap-0' onClick={() => setShowSearchWidget(true)}>
                        {tabs.map(({ value, label, icon }) => (
                            <TabsTrigger
                                data-testid={`explore_search-container_header_${label.toLowerCase()}-tab`}
                                key={value}
                                value={value}
                                title={label}
                                className='h-10 flex flex-1 items-center justify-center gap-2 border-b-[3px] uppercase'>
                                <FontAwesomeIcon icon={icon} />
                                {label}
                            </TabsTrigger>
                        ))}
                    </TabsList>
                </div>

                <div
                    className={cn('hidden min-h-0 rounded-b-lg pointer-events-auto', {
                        block: showSearchWidget,
                        'p-2': activeTab !== 'cypher',
                    })}>
                    <TabsContent value='node' className='mt-0 h-full'>
                        <NodeSearch nodeSearchState={nodeSearchState} />
                    </TabsContent>
                    <TabsContent value='pathfinding' className='mt-0 h-full'>
                        <PathfindingSearch
                            pathfindingSearchState={pathfindingSearchState}
                            pathfindingFilterState={pathfindingFilterState}
                        />
                    </TabsContent>
                    <TabsContent value='cypher' className='mt-0 h-full'>
                        <CypherSearch
                            cypherSearchState={cypherSearchState}
                            autoRun={autoRun}
                            setAutoRun={handleAutoRunChange}
                            disableQueryLimit={disableTimeout}
                            setDisableQueryLimit={handleDisableTimeoutChange}
                            onQuerySuccess={handleQuerySuccess}
                        />
                    </TabsContent>
                </div>
            </Tabs>
        </div>
    );
};

export default ExploreSearch;
