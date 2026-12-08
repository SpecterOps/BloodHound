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

import { useExploreParams } from './useExploreParams';

/**
 * Identifies the Explore query whose results are on the graph: it changes when the search changes, not when the
 * selection or other view state does. Graph views use it to tell a new query from a refetch of the same one.
 */
export const useExploreGraphQueryKey = (): string => {
    const {
        searchType,
        primarySearch,
        secondarySearch,
        tertiarySearch,
        quaternarySearch,
        cypherSearch,
        relationshipQueryType,
        relationshipQueryItemId,
        pathFilters,
    } = useExploreParams();

    // A string compares by value, so this is stable across renders for the same search.
    return JSON.stringify({
        searchType,
        primarySearch,
        secondarySearch,
        tertiarySearch,
        quaternarySearch,
        cypherSearch,
        relationshipQueryType,
        relationshipQueryItemId,
        pathFilters,
    });
};
