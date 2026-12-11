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

import { faRemove } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { IconButton } from 'doodle-ui';
import { FC, HTMLProps, PropsWithChildren, useMemo } from 'react';
import VirtualizedNodeList, { NormalizedNodeItem } from '../../../components/VirtualizedNodeList';
import { useExploreSelectedItem } from '../../../hooks/useExploreSelectedItem';
import { cn } from '../../../utils';
import {
    formatCollapsedCount,
    formatCollapsedLabel,
    LeafNodeGroup,
    ProjectionEdge,
    ProjectionNode,
    RelationshipGroup,
} from '../../../utils/graphProjection';
import { commaSeparatedNumber } from '../../../utils/numberFormatting';

export interface LeafGroupInfoPaneProps {
    className?: HTMLProps<HTMLDivElement>['className'];
    group: LeafNodeGroup;
    anchor?: ProjectionNode;
    members: ProjectionNode[];
    onSelectMember: (nodeId: string) => void;
}

export interface RelationshipGroupInfoPaneProps {
    className?: HTMLProps<HTMLDivElement>['className'];
    group: RelationshipGroup;
    source?: ProjectionNode;
    target?: ProjectionNode;
    relationships: ProjectionEdge[];
    onSelectRelationship: (edgeId: string) => void;
}

const Field: FC<{ label: string; value: string }> = ({ label, value }) => (
    <div className='flex justify-between gap-4 py-1 text-sm'>
        <dt className='font-bold'>{label}</dt>
        <dd className='truncate text-right'>{value}</dd>
    </div>
);

const GroupInfoPaneShell: FC<PropsWithChildren<{ className?: string; title: string; testId: string }>> = ({
    className,
    title,
    testId,
    children,
}) => {
    const { clearSelectedItem } = useExploreSelectedItem();

    return (
        <div
            className={cn(
                'flex flex-col rounded-lg pointer-events-none overflow-y-hidden h-full min-w-[400px] w-[400px] max-w-[400px] gap-2',
                className
            )}
            data-testid={testId}>
            <div className='flex min-h-0 flex-col overflow-hidden pointer-events-auto rounded-lg bg-neutral-1 border border-solid border-neutral-light-4 dark:border-neutral-900'>
                <div className='shrink-0 bg-neutral-2 text-main flex justify-between items-center gap-2 mx-2'>
                    <h2 className='truncate pl-2 leading-10 grow text-sm font-bold'>{title}</h2>
                    <IconButton aria-label='Clear selected item' onClick={clearSelectedItem}>
                        <FontAwesomeIcon icon={faRemove} />
                    </IconButton>
                </div>
                <div className='min-h-0 overflow-x-hidden overflow-y-auto py-1 px-4'>{children}</div>
            </div>
        </div>
    );
};

/** Entity panel content for a collapsed group's representative node. */
export const LeafGroupInfoPane: FC<LeafGroupInfoPaneProps> = ({
    className,
    group,
    anchor,
    members,
    onSelectMember,
}) => {
    const anchorLabel = anchor?.label || group.anchorId;
    const relationship =
        group.direction === 'out'
            ? `${group.edgeKind} (members → ${anchorLabel})`
            : `${group.edgeKind} (${anchorLabel} → members)`;

    const memberItems: NormalizedNodeItem[] = useMemo(
        () =>
            members.map((member) => ({
                name: member.label,
                objectId: member.objectId,
                kind: member.kind,
                graphId: member.id,
                onClick: () => onSelectMember(member.id),
            })),
        [members, onSelectMember]
    );

    return (
        <GroupInfoPaneShell
            className={className}
            title={formatCollapsedLabel(members.length, group.nodeKind)}
            testId='explore_collapsed-group-information-pane'>
            <dl>
                <Field label='Members' value={commaSeparatedNumber(members.length)} />
                <Field label='Node Type' value={group.nodeKind} />
                <Field label='Relationship' value={relationship} />
                <Field label='Common Neighbor' value={anchorLabel} />
            </dl>
            <h3 className='text-sm font-bold pt-2 pb-1'>Members</h3>
            <VirtualizedNodeList nodes={memberItems} />
        </GroupInfoPaneShell>
    );
};

/** Entity panel content for collapsed relationships between two nodes. */
export const RelationshipGroupInfoPane: FC<RelationshipGroupInfoPaneProps> = ({
    className,
    group,
    source,
    target,
    relationships,
    onSelectRelationship,
}) => {
    const direction = `${source?.label || group.sourceId} → ${target?.label || group.targetId}`;

    return (
        <GroupInfoPaneShell
            className={className}
            title={`${formatCollapsedCount(relationships.length)} relationships`}
            testId='explore_relationship-group-information-pane'>
            <dl>
                <Field label='Relationships' value={commaSeparatedNumber(relationships.length)} />
                <Field label='Direction' value={direction} />
            </dl>
            <h3 className='text-sm font-bold pt-2 pb-1'>Relationships</h3>
            <ul>
                {relationships.map((relationship) => (
                    <li key={relationship.id}>
                        <button
                            type='button'
                            className='w-full truncate rounded py-1 px-2 text-left text-sm hover:bg-neutral-3'
                            onClick={() => onSelectRelationship(relationship.id)}>
                            {relationship.label}
                        </button>
                    </li>
                ))}
            </ul>
        </GroupInfoPaneShell>
    );
};
