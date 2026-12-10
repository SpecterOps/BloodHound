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

import { MenuItem, MenuSub, MenuSubContent, MenuSubTrigger } from 'doodle-ui';
import { useNotifications } from '../../../providers';
import { escapeCypherString } from '../../../utils/cypher';
import { getRelationshipId } from '../../../utils/parseItemId';

const EdgeCopyMenuItem = ({ edgeKey, edgeKind }: { edgeKey: string; edgeKind: string }) => {
    const { addNotification } = useNotifications();
    const relationshipId = getRelationshipId(edgeKey);

    const handleCopyEdgeType = () => {
        navigator.clipboard.writeText(edgeKind);
        addNotification('Edge type copied to clipboard', 'copyToClipboard');
    };

    const handleCopyEdgeCypher = () => {
        navigator.clipboard.writeText(`MATCH p = ()-[r]->() WHERE id(r) = ${relationshipId} RETURN p`);
        addNotification('Cypher copied to clipboard', 'copyToClipboard');
    };

    const handleCopyEdgeTypeCypher = () => {
        navigator.clipboard.writeText(
            `MATCH p = ()-[r]->() WHERE type(r) = ${escapeCypherString(edgeKind)} RETURN p LIMIT 100`
        );
        addNotification('Cypher copied to clipboard', 'copyToClipboard');
    };

    return (
        <MenuSub>
            <MenuSubTrigger>Copy</MenuSubTrigger>
            <MenuSubContent
                className='max-h-[var(--radix-dropdown-menu-content-available-height)] overflow-y-auto'
                aria-label='Copy options'>
                <MenuItem onSelect={handleCopyEdgeType}>Edge type</MenuItem>
                <MenuItem disabled={relationshipId === undefined} onSelect={handleCopyEdgeCypher}>
                    Cypher for this edge
                </MenuItem>
                <MenuItem onSelect={handleCopyEdgeTypeCypher}>Cypher for this edge type</MenuItem>
            </MenuSubContent>
        </MenuSub>
    );
};

export default EdgeCopyMenuItem;
