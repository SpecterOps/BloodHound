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
import React from 'react';
import { usePrimaryKind } from '../../hooks';
import { isBuiltInKind } from '../../utils';
import { EntityInfoContentProps } from '../../utils/content';
import EntityInfoList, { EntityInfoAdditionalTables } from './EntityInfoDataTableList';
import EntityInfoDataTablePriorityList from './EntityInfoDataTablePriorityList';
import EntityObjectInformation from './EntityObjectInformation';
import { KindInfoItems } from './KindInfoItems';

const EntityInfoContent: React.FC<EntityInfoContentProps> = (props) => {
    const primaryKind = usePrimaryKind(props.selectedNode.kinds);

    return (
        <div>
            <EntityInfoDataTablePriorityList priorityTables={props.priorityTables} />
            <EntityObjectInformation selectedNode={props.selectedNode} />
            {/* we have decided to initially omit showing KindInfoItems for built in kinds even if `KindInfo` is available */}
            {isBuiltInKind(primaryKind) ? (
                <EntityInfoList {...props} />
            ) : (
                <>
                    <KindInfoItems items={props.selectedNode.info} />
                    <EntityInfoAdditionalTables additionalTables={props.additionalTables} />
                </>
            )}
        </div>
    );
};

export default EntityInfoContent;
