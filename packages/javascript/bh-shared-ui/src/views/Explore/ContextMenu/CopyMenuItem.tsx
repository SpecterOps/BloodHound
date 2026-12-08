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

import { MenuItem, MenuSub, MenuSubContent, MenuSubTrigger } from 'doodle-ui';

import { isNodeResponse, useExploreSelectedItem } from '../../../hooks';
import { usePrimaryKind } from '../../../hooks/usePrimaryKind';
import { useNotifications } from '../../../providers';
import { escapeCypherString } from '../../../utils/cypher';
import { REL_ID_PREFIX } from '../../../utils/parseItemId';

const RELATIONSHIP_KEY_PATTERN = new RegExp(`^${REL_ID_PREFIX}(\\d+)$`);

const CopyMenuItem = ({ edgeKey, edgeKind }: { edgeKey?: string; edgeKind?: string }) => {
    const { addNotification } = useNotifications();
    const { selectedItemQuery } = useExploreSelectedItem();
    const nodeInfo = isNodeResponse(selectedItemQuery.data) ? selectedItemQuery.data : undefined;
    const relationshipId = edgeKey?.match(RELATIONSHIP_KEY_PATTERN)?.[1];

    const primaryKind = usePrimaryKind(nodeInfo?.kinds || []);

    const handleCopyName = () => {
        if (edgeKind || nodeInfo) {
            navigator.clipboard.writeText(edgeKind || nodeInfo?.properties.name || nodeInfo?.properties.objectid || '');
            addNotification(`Name copied to clipboard`, 'copyToClipboard');
        }
    };

    const handleCopyObjectId = () => {
        if (nodeInfo) {
            navigator.clipboard.writeText(nodeInfo.properties.objectid || '');
            addNotification(`Object ID copied to clipboard`, 'copyToClipboard');
        }
    };

    const copyCypher = (cypher: string) => {
        navigator.clipboard.writeText(cypher);
        addNotification(`Cypher copied to clipboard`, 'copyToClipboard');
    };

    const handleCopyNodeCypher = () => {
        if (nodeInfo) {
            copyCypher(
                `MATCH (n:${primaryKind}) WHERE n.objectid = ${escapeCypherString(nodeInfo.properties.objectid || '')} RETURN n`
            );
        }
    };

    return (
        <MenuSub>
            <MenuSubTrigger>Copy</MenuSubTrigger>
            <MenuSubContent
                className='max-h-[var(--radix-dropdown-menu-content-available-height)] overflow-y-auto'
                aria-label='Copy options'>
                <MenuItem onSelect={handleCopyName}>Name</MenuItem>
                {edgeKind ? (
                    <>
                        <MenuItem
                            disabled={relationshipId === undefined}
                            onSelect={() =>
                                copyCypher(`MATCH p = ()-[r]->() WHERE id(r) = ${relationshipId} RETURN p`)
                            }>
                            Cypher for this edge
                        </MenuItem>
                        <MenuItem
                            onSelect={() =>
                                copyCypher(
                                    `MATCH p = ()-[r]->() WHERE type(r) = ${escapeCypherString(edgeKind)} RETURN p LIMIT 100`
                                )
                            }>
                            Cypher for this edge type
                        </MenuItem>
                    </>
                ) : (
                    <>
                        <MenuItem onSelect={handleCopyObjectId}>Object ID</MenuItem>
                        <MenuItem onSelect={handleCopyNodeCypher}>Cypher</MenuItem>
                    </>
                )}
            </MenuSubContent>
        </MenuSub>
    );
};

export default CopyMenuItem;
