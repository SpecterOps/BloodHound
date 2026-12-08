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
import { useExploreParams, usePathfindingFilters } from '../../../hooks';
import CopyMenuItem from './CopyMenuItem';
import GraphContextMenu, { type GraphContextMenuPosition } from './GraphContextMenu';

type EdgeContextMenuTarget = GraphContextMenuPosition & { edgeKey: string; edgeKind: string };
export type GraphContextMenuTarget = EdgeContextMenuTarget | (GraphContextMenuPosition & { edgeKind?: undefined });

const FilterEdgeMenuItem = ({ edgeKind }: { edgeKind: string }) => {
    const { canExcludeEdgeType, excludeEdgeType } = usePathfindingFilters();
    const canExclude = canExcludeEdgeType(edgeKind);

    return (
        <MenuItem disabled={!canExclude} onSelect={() => excludeEdgeType(edgeKind)}>
            {canExclude ? 'Filter out Edge' : 'Non-filterable Edge'}
        </MenuItem>
    );
};

export const EdgeContextMenu = ({ target, onClose }: { target: EdgeContextMenuTarget | null; onClose: () => void }) => {
    const { searchType } = useExploreParams();

    return (
        <GraphContextMenu contextMenu={target} onClose={onClose}>
            {target && (
                <>
                    {searchType === 'pathfinding' && <FilterEdgeMenuItem edgeKind={target.edgeKind} />}
                    <CopyMenuItem edgeKey={target.edgeKey} edgeKind={target.edgeKind} />
                </>
            )}
        </GraphContextMenu>
    );
};
