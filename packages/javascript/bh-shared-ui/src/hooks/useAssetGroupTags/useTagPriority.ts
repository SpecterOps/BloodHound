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

import { AssetGroupTag, AssetGroupTagTypeOwned } from 'js-client-library';
import { useMemo } from 'react';
import { TagLabelPrefix } from '../../constants';
import { useTagsQuery } from './useAssetGroupTags';

/** Map each tag's node kind to its priority (position); lower wins, tags without a position rank last. */
export const createTagPriorityMap = (tags: AssetGroupTag[] | undefined): Record<string, number> => {
    const priorityByKind: Record<string, number> = {};

    tags?.forEach((tag) => {
        if (tag.type === AssetGroupTagTypeOwned) return;

        priorityByKind[`${TagLabelPrefix}${tag.name.split(' ').join('_')}`] = tag.position ?? Number.MAX_SAFE_INTEGER;
    });

    return priorityByKind;
};

export const useTagPriority = (): Record<string, number> => {
    const tagsQuery = useTagsQuery();

    return useMemo(() => createTagPriorityMap(tagsQuery.data), [tagsQuery.data]);
};
