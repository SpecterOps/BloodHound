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

import { MenuItem } from 'doodle-ui';
import { useEffect, useRef } from 'react';
import { useExploreParams, usePathfindingFilters } from '../../../hooks';
import EdgeCopyMenuItem from './EdgeCopyMenuItem';
import GraphContextMenu, { type EdgeContextMenuTarget } from './GraphContextMenu';

const FilterEdgeMenuItem = ({ edgeKey, edgeKind }: { edgeKey: string; edgeKind: string }) => {
    const { selectedItem } = useExploreParams();
    const { canExcludeEdgeType, excludeEdgeType } = usePathfindingFilters();
    const canExclude = canExcludeEdgeType(edgeKind);

    // The clicked edge leaves the graph once its type is filtered out, so stop showing it as selected.
    const handleSelect = () =>
        excludeEdgeType(edgeKind, selectedItem === edgeKey ? { selectedItem: null, expandedPanelSections: null } : {});

    return (
        <MenuItem disabled={!canExclude} onSelect={handleSelect}>
            {canExclude ? `Filter out ${edgeKind} edges` : `${edgeKind} edges already filtered out`}
        </MenuItem>
    );
};

export const EdgeContextMenu = ({ target, onClose }: { target: EdgeContextMenuTarget | null; onClose: () => void }) => {
    const { searchType } = useExploreParams();
    // Keep the items rendered while the menu fades out after the target is cleared.
    const lastTarget = useRef(target);
    useEffect(() => {
        if (target) lastTarget.current = target;
    }, [target]);
    const shownTarget = target ?? lastTarget.current;

    return (
        <GraphContextMenu contextMenu={target} onClose={onClose}>
            {shownTarget && (
                <>
                    {searchType === 'pathfinding' && (
                        <FilterEdgeMenuItem edgeKey={shownTarget.edgeKey} edgeKind={shownTarget.edgeKind} />
                    )}
                    <EdgeCopyMenuItem edgeKey={shownTarget.edgeKey} edgeKind={shownTarget.edgeKind} />
                </>
            )}
        </GraphContextMenu>
    );
};
