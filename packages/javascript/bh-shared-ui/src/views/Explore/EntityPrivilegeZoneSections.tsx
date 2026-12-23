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

import {
    AssetGroupTag,
    AssetGroupTagTypeLabel,
    AssetGroupTagTypeOwned,
    AssetGroupTagTypeZone,
    NodeDetails,
} from 'js-client-library';
import React from 'react';
import EntityInfoCollapsibleSection from '../../components/EntityInfo/EntityInfoCollapsibleSection';
import { EntityTables } from '../../components/EntityInfo/EntityInfoPanel';
import { AppLink } from '../../components/Navigation';
import { isTaggedObject, useExploreParams, useExploreSelectedItem, useMemberInfo, useTagsQuery } from '../../hooks';
import { detailsPath, labelsPath, privilegeZonesPath, rulesPath, zonesPath } from '../../routes';
import { cn, EntityInfoDataTableProps } from '../../utils';

type TagGroup = {
    label: string;
    tagPath: typeof zonesPath | typeof labelsPath;
    getTags: (tags: AssetGroupTag[]) => AssetGroupTag[];
};

const byPosition = (a: AssetGroupTag, b: AssetGroupTag) =>
    (a.position ?? Number.MAX_SAFE_INTEGER) - (b.position ?? Number.MAX_SAFE_INTEGER);

const byName = (a: AssetGroupTag, b: AssetGroupTag) => a.name.localeCompare(b.name);

export const ZonesSectionLabel = 'Zones';
export const LabelsSectionLabel = 'Labels';

const tagGroups: TagGroup[] = [
    {
        label: ZonesSectionLabel,
        tagPath: zonesPath,
        getTags: (tags) => tags.filter((tag) => tag.type === AssetGroupTagTypeZone).sort(byPosition),
    },
    {
        label: LabelsSectionLabel,
        tagPath: labelsPath,
        getTags: (tags) =>
            tags
                .filter((tag) => tag.type === AssetGroupTagTypeLabel || tag.type === AssetGroupTagTypeOwned)
                .sort(byName),
    },
];

const TagRulesSection: React.FC<{
    tag: AssetGroupTag;
    node: NodeDetails;
    tagPath: TagGroup['tagPath'];
    parentLabel: string;
}> = ({ tag, node, tagPath, parentLabel }) => {
    const { expandedPanelSections, setExploreParams } = useExploreParams();
    const isMatched = isTaggedObject(node, tag);
    const memberInfoQuery = useMemberInfo(isMatched ? tag.id.toString() : '', isMatched ? node.node_id.toString() : '');
    const rules = memberInfoQuery.data?.selectors ?? [];
    const count = !isMatched ? 0 : memberInfoQuery.isSuccess ? rules.length : undefined;

    const isExpanded = expandedPanelSections?.[0] === parentLabel && expandedPanelSections?.[1] === tag.name;

    const handleChange = (isOpen: boolean) => {
        setExploreParams({ expandedPanelSections: isOpen ? [parentLabel, tag.name] : [parentLabel] });
    };

    return (
        <EntityInfoCollapsibleSection
            label={tag.name}
            count={count}
            isLoading={memberInfoQuery.isLoading}
            isError={memberInfoQuery.isError}
            error={memberInfoQuery.error}
            isExpanded={isExpanded}
            onChange={handleChange}>
            <ul aria-label={`${tag.name} rules`}>
                {rules.map((rule, index) => (
                    <li
                        key={rule.id}
                        className={cn('p-2 overflow-hidden', {
                            'bg-neutral-4': index % 2 === 0,
                        })}>
                        <AppLink
                            className='block truncate text-link underline'
                            title={rule.name}
                            to={`/${privilegeZonesPath}/${tagPath}/${tag.id}/${rulesPath}/${rule.id}/${detailsPath}`}>
                            {rule.name}
                        </AppLink>
                    </li>
                ))}
            </ul>
        </EntityInfoCollapsibleSection>
    );
};

/**
 * Cascading Explore entity panel section listing every zone or label, with each child showing the rules that
 * selected the currently selected node. Unmatched tags remain listed with a zero count.
 */
export const EntityPrivilegeZoneSection: React.FC<EntityInfoDataTableProps> = ({ label }) => {
    const { expandedPanelSections, setExploreParams } = useExploreParams();
    const { selectedItemQuery } = useExploreSelectedItem();
    const tagsQuery = useTagsQuery();

    const group = tagGroups.find((tagGroup) => tagGroup.label === label);
    const node = selectedItemQuery.data;

    if (!group || !node || !('node_id' in node)) return null;

    const tags = group.getTags(tagsQuery.data ?? []);
    const matchedCount = tags.filter((tag) => isTaggedObject(node, tag)).length;
    const isExpanded = expandedPanelSections?.[0] === label;

    const handleChange = (isOpen: boolean) => {
        setExploreParams({ expandedPanelSections: isOpen ? [label] : [] });
    };

    return (
        <EntityInfoCollapsibleSection
            label={label}
            count={matchedCount}
            isDisabled={tags.length === 0}
            isExpanded={isExpanded}
            onChange={handleChange}>
            {tags.map((tag) => (
                <TagRulesSection key={tag.id} tag={tag} node={node} tagPath={group.tagPath} parentLabel={label} />
            ))}
        </EntityInfoCollapsibleSection>
    );
};

export const getPrivilegeZoneTables = (nodeId: string, tags: AssetGroupTag[] | undefined): EntityTables =>
    tagGroups
        .filter((group) => group.getTags(tags ?? []).length > 0)
        .map((group) => ({
            sectionProps: { id: nodeId, label: group.label },
            TableComponent: EntityPrivilegeZoneSection,
        }));
