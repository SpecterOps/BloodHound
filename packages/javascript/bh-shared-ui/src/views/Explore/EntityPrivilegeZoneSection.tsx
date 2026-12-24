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

import { Typography } from 'doodle-ui';
import { AssetGroupTag, isAxiosError, NodeDetails } from 'js-client-library';
import React, { useId } from 'react';
import EntityInfoCollapsibleSection from '../../components/EntityInfo/EntityInfoCollapsibleSection';
import { EntityTables } from '../../components/EntityInfo/EntityInfoPanel';
import { AppLink } from '../../components/Navigation';
import {
    isNodeResponse,
    isTaggedObject,
    selectLabels,
    selectOrderedZones,
    useExploreParams,
    useExploreSelectedItem,
    useListDisplayRoles,
    useMemberInfo,
    usePZPathParams,
    useRoleBasedFiltering,
    useSelf,
    useTagsQuery,
} from '../../hooks';
import { labelsPath, zonesPath } from '../../routes';
import { cn, EntityInfoDataTableProps } from '../../utils';

type TagGroup = {
    label: string;
    tagPath: typeof zonesPath | typeof labelsPath;
    getTags: (tags: AssetGroupTag[]) => AssetGroupTag[];
};

const byName = (a: AssetGroupTag, b: AssetGroupTag) => a.name.localeCompare(b.name);

export const PrivilegeZonesSectionLabel = 'Privilege Zones & Labels';

const tagGroups: TagGroup[] = [
    {
        label: 'Zones',
        tagPath: zonesPath,
        getTags: selectOrderedZones,
    },
    {
        label: 'Labels',
        tagPath: labelsPath,
        getTags: (tags) => selectLabels(tags).sort(byName),
    },
];

const hasStatus = (error: unknown, status: number) => isAxiosError(error) && error.response?.status === status;

// Retry transient failures as usual, but not a 404 (no rule currently selects the node) or a 403 (no access)
const retryTransientErrors = (failureCount: number, error: unknown) =>
    !hasStatus(error, 404) && !hasStatus(error, 403) && failureCount < 3;

const TagRulesSection: React.FC<{
    tag: AssetGroupTag;
    node: NodeDetails;
    tagPath: TagGroup['tagPath'];
    parentLabel: string;
}> = ({ tag, node, tagPath, parentLabel }) => {
    const { expandedPanelSections, setExploreParams } = useExploreParams();
    const { ruleDetailsLink } = usePZPathParams();
    // Rule membership requires access to all environments, so environment-restricted users only see tag membership
    const isRoleBasedFiltering = useRoleBasedFiltering();
    // useRoleBasedFiltering reports false until both of these load, so wait for them before requesting rules
    const { isSuccess: isSelfLoaded } = useSelf();
    const { isSuccess: areRolesLoaded } = useListDisplayRoles();
    const isAccessKnown = isSelfLoaded && areRolesLoaded;
    const isMatched = isTaggedObject(node, tag);
    const canFetchRules = isMatched && isAccessKnown && !isRoleBasedFiltering;
    const memberInfoQuery = useMemberInfo(
        canFetchRules ? tag.id.toString() : '',
        canFetchRules ? node.node_id.toString() : '',
        { retry: retryTransientErrors }
    );
    // A stale tag kind with no remaining rule selections returns 404; show it as no rules rather than an error
    const isNotFound = hasStatus(memberInfoQuery.error, 404);
    const rules = memberInfoQuery.data?.selectors ?? [];

    let count: number | undefined = undefined;
    if (!isMatched || isNotFound) count = 0;
    else if (memberInfoQuery.isSuccess) count = rules.length;

    // Namespaced so a tag named like another panel section (e.g. "Sessions") does not expand that section too
    const sectionKey = `${parentLabel}:${tag.name}`;
    const isExpanded = !!expandedPanelSections?.includes(sectionKey);

    const handleChange = (isOpen: boolean) => {
        setExploreParams({ expandedPanelSections: isOpen ? [parentLabel, sectionKey] : [parentLabel] });
    };

    return (
        <EntityInfoCollapsibleSection
            label={tag.name}
            count={count}
            isLoading={isMatched && (!isAccessKnown || memberInfoQuery.isLoading)}
            isError={memberInfoQuery.isError && !isNotFound}
            error={memberInfoQuery.error}
            isDisabled={isMatched && isRoleBasedFiltering ? false : undefined}
            isExpanded={isExpanded}
            onChange={handleChange}>
            {isMatched && isRoleBasedFiltering && (
                <Typography variant='body2' className='p-2'>
                    Viewing the rules for this object requires access to all environments.
                </Typography>
            )}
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
                            to={ruleDetailsLink(tag.id, rule.id, tagPath)}>
                            {rule.name}
                        </AppLink>
                    </li>
                ))}
            </ul>
        </EntityInfoCollapsibleSection>
    );
};

const TagGroupRules: React.FC<{ group: TagGroup; tags: AssetGroupTag[]; node: NodeDetails }> = ({
    group,
    tags,
    node,
}) => {
    const headingId = useId();

    return (
        <div role='group' aria-labelledby={headingId}>
            <Typography id={headingId} component='h6' variant='subtitle2' className='px-4 pt-3 pb-1 uppercase'>
                {group.label}
            </Typography>
            {tags.map((tag) => (
                <TagRulesSection
                    key={tag.id}
                    tag={tag}
                    node={node}
                    tagPath={group.tagPath}
                    parentLabel={PrivilegeZonesSectionLabel}
                />
            ))}
        </div>
    );
};

/**
 * Cascading Explore entity panel section listing every zone, then every label, with each child showing the rules
 * that selected the currently selected node. Unmatched tags remain listed with a zero count.
 *
 * Its props exist only to satisfy the EntityTables contract; the node comes from the Explore selection instead.
 */
export const EntityPrivilegeZoneSection: React.FC<EntityInfoDataTableProps> = () => {
    const { expandedPanelSections, setExploreParams } = useExploreParams();
    const { selectedItemQuery } = useExploreSelectedItem();
    const tagsQuery = useTagsQuery();

    const node = selectedItemQuery.data;

    if (!isNodeResponse(node)) return null;

    const groups = tagGroups
        .map((group) => ({ group, tags: group.getTags(tagsQuery.data ?? []) }))
        .filter(({ tags }) => tags.length > 0);
    const matchedCount = groups.reduce(
        (total, { tags }) => total + tags.filter((tag) => isTaggedObject(node, tag)).length,
        0
    );
    const isExpanded = !!expandedPanelSections?.includes(PrivilegeZonesSectionLabel);

    const handleChange = (isOpen: boolean) => {
        setExploreParams({ expandedPanelSections: isOpen ? [PrivilegeZonesSectionLabel] : [] });
    };

    return (
        <EntityInfoCollapsibleSection
            label={PrivilegeZonesSectionLabel}
            count={matchedCount}
            isDisabled={false}
            isExpanded={isExpanded}
            onChange={handleChange}>
            {groups.map(({ group, tags }) => (
                <TagGroupRules key={group.label} group={group} tags={tags} node={node} />
            ))}
        </EntityInfoCollapsibleSection>
    );
};

export const getPrivilegeZoneTables = (nodeId: string, tags: AssetGroupTag[] | undefined): EntityTables =>
    tags && tags.length > 0
        ? [
              {
                  sectionProps: { id: nodeId, label: PrivilegeZonesSectionLabel },
                  TableComponent: EntityPrivilegeZoneSection,
              },
          ]
        : [];
