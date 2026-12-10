// Copyright 2023 Specter Ops, Inc.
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

import { faFilter } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { IconButton } from 'doodle-ui';
import { useState } from 'react';
import type { UnlistedExclusion } from '../../../../hooks/useExploreGraph/usePathfindingFilters';
import { EdgeCheckboxType } from './edgeCategories';
import EdgeFilteringDialog from './EdgeFilteringDialog';

export type PathfindingFilterState = {
    selectedFilters: EdgeCheckboxType[];
    initialize: () => void;
    handleApplyFilters: () => void;
    handleUpdateFilters: (checked: EdgeCheckboxType[]) => void;
    unlistedExclusions: UnlistedExclusion[];
    handleUpdateUnlistedExclusion: (edgeType: string, included: boolean) => void;
};

export const EdgeFilter = ({ pathfindingFilterState }: { pathfindingFilterState: PathfindingFilterState }) => {
    const [isOpenDialog, setIsOpenDialog] = useState(false);

    const {
        selectedFilters,
        handleApplyFilters,
        handleUpdateFilters,
        initialize,
        unlistedExclusions,
        handleUpdateUnlistedExclusion,
    } = pathfindingFilterState;

    return (
        <>
            <IconButton
                variant='primary'
                size={14}
                className='h-7 w-7 min-w-7 p-0 rounded-[4px] border-black/25'
                aria-label='Show pathfinding filter options'
                onClick={() => {
                    setIsOpenDialog(true);
                    // Save the initial edge filter state
                    initialize();
                }}>
                <FontAwesomeIcon icon={faFilter} />
            </IconButton>
            <EdgeFilteringDialog
                isOpen={isOpenDialog}
                selectedFilters={selectedFilters}
                handleApply={() => {
                    setIsOpenDialog(false);
                    handleApplyFilters();
                }}
                handleUpdate={handleUpdateFilters}
                unlistedExclusions={unlistedExclusions}
                handleUpdateUnlistedExclusion={handleUpdateUnlistedExclusion}
                handleCancel={() => {
                    setIsOpenDialog(false);
                    initialize();
                }}
            />
        </>
    );
};
