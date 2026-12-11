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

import { HTMLProps } from 'react';
import { EntityInfoDataTableGraphed, EntityInfoPanel } from '../../components';
import { isNodeResponse, isRelationshipResponse, useExploreSelectedItem } from '../../hooks';
import { GraphProjectionContextValue, useGraphProjectionContext } from '../../hooks/useGraphProjection';
import { isCollapsedItemId, ProjectionEdge, ProjectionNode } from '../../utils/graphProjection';
import { LeafGroupInfoPane, RelationshipGroupInfoPane } from './CollapsedGroupInfoPane';
import { EdgeInfoPane } from './EdgeInfo';

const defaultClasses: HTMLProps<HTMLElement>['className'] = 'bottom-0 top-0 py-4 absolute right-4';

/** Panel content for a selected collapsed group, or null when the id doesn't belong to a group in this graph. */
const CollapsedGroupPanel = ({
    projection,
    itemId,
    onSelectMember,
}: {
    projection: GraphProjectionContextValue | null;
    itemId: string;
    onSelectMember: (itemId: string) => void;
}) => {
    const resolved = projection?.controller.resolve(itemId);
    if (!projection || resolved?.type !== 'group') return null;

    const { controller } = projection;
    const { group } = resolved;

    switch (group.type) {
        case 'leafNodes':
            return (
                <LeafGroupInfoPane
                    className={defaultClasses}
                    group={group}
                    anchor={controller.getNode(group.anchorId)}
                    members={group.memberIds
                        .map((memberId) => controller.getNode(memberId))
                        .filter((member): member is ProjectionNode => member !== undefined)}
                    onSelectMember={onSelectMember}
                />
            );
        case 'relationships':
            return (
                <RelationshipGroupInfoPane
                    className={defaultClasses}
                    group={group}
                    source={controller.getNode(group.sourceId)}
                    target={controller.getNode(group.targetId)}
                    relationships={group.memberEdgeIds
                        .map((edgeId) => controller.getEdge(edgeId))
                        .filter((relationship): relationship is ProjectionEdge => relationship !== undefined)}
                    onSelectRelationship={onSelectMember}
                />
            );
    }
};

const GraphItemInformationPanel = () => {
    const { selectedItem, selectedItemQuery, setSelectedItem } = useExploreSelectedItem();
    const projection = useGraphProjectionContext();

    if (selectedItem && isCollapsedItemId(selectedItem)) {
        return <CollapsedGroupPanel projection={projection} itemId={selectedItem} onSelectMember={setSelectedItem} />;
    }

    if (!selectedItem || selectedItemQuery.isLoading) {
        return null;
    }

    if (selectedItemQuery.isError) {
        return <EntityInfoPanel DataTable={EntityInfoDataTableGraphed} className={defaultClasses} />;
    }

    if (!selectedItemQuery.data) return null;

    if (isRelationshipResponse(selectedItemQuery.data)) {
        return <EdgeInfoPane className={defaultClasses} selectedEdge={selectedItemQuery.data} />;
    }

    if (isNodeResponse(selectedItemQuery.data)) {
        return (
            <EntityInfoPanel
                className={defaultClasses}
                selectedNode={selectedItemQuery.data}
                DataTable={EntityInfoDataTableGraphed}
            />
        );
    }
};

export default GraphItemInformationPanel;
