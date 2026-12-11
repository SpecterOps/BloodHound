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
    createContext,
    FC,
    PropsWithChildren,
    useCallback,
    useContext,
    useEffect,
    useLayoutEffect,
    useMemo,
    useRef,
    useState,
    useSyncExternalStore,
} from 'react';
import { GraphProjectionController, ProjectionInput, ProjectionSnapshot } from '../../utils/graphProjection';

export interface GraphProjectionOptions {
    /** Identifies the query that produced `input`: a new key collapses everything, the same key keeps expansions. */
    queryKey: string;
    /** The selected item. It is kept visible: if it is hidden in a collapsed group, that group expands. */
    focusId?: string | null;
    /** Called when the focus is a group's node or edge that is no longer drawn. Views clear their selection. */
    onFocusLost?: () => void;
}

/** The expand all and collapse all controls a graph view hands to its toolbar. */
export interface GraphCollapseControlOptions {
    canExpandAll: boolean;
    canCollapseAll: boolean;
    onExpandAll: () => void;
    onCollapseAll: () => void;
}

export interface GraphProjection<TNode = unknown, TEdge = unknown> {
    controller: GraphProjectionController<TNode, TEdge>;
    snapshot: ProjectionSnapshot<TNode, TEdge> | undefined;
    activate: (id: string) => void;
    reveal: (id: string) => void;
    collapseControls: GraphCollapseControlOptions;
}

/**
 * What the info panels read from the projection. `snapshot` is there so that consumers re-render when the projection
 * changes: the controller itself is stable.
 */
export type GraphProjectionContextValue = Pick<GraphProjection, 'controller' | 'snapshot'>;

const GraphProjectionContext = createContext<GraphProjectionContextValue | null>(null);

export const GraphProjectionProvider: FC<PropsWithChildren<{ value: GraphProjectionContextValue }>> = ({
    value,
    children,
}) => <GraphProjectionContext.Provider value={value}>{children}</GraphProjectionContext.Provider>;

export const useGraphProjectionContext = (): GraphProjectionContextValue | null => useContext(GraphProjectionContext);

/**
 * Owns one GraphProjectionController for a graph view and exposes its latest snapshot to React. `input` must be
 * referentially stable (memoize it): every new object is handed to the controller as a new version of the graph.
 */
export const useGraphProjection = <TNode, TEdge>(
    input: ProjectionInput<TNode, TEdge> | undefined,
    options: GraphProjectionOptions
): GraphProjection<TNode, TEdge> => {
    const { queryKey, focusId, onFocusLost } = options;
    const [controller] = useState(() => new GraphProjectionController<TNode, TEdge>());
    const latestSnapshot = useSyncExternalStore(controller.subscribe, controller.getSnapshot);
    // The controller takes new input in a layout effect, so on the render that receives it the controller still
    // holds the previous graph. Hide that snapshot until the controller has this input.
    const snapshot = input !== undefined && latestSnapshot?.input === input ? latestSnapshot : undefined;

    const queryKeyRef = useRef(queryKey);
    queryKeyRef.current = queryKey;
    const onFocusLostRef = useRef(onFocusLost);
    onFocusLostRef.current = onFocusLost;

    // Focus first, so that on mount the graph loads with the focused item's group already expanded.
    useLayoutEffect(() => {
        controller.setFocus(focusId);
    }, [controller, focusId]);

    // Keyed on input only: search params change before their data arrives, and the old data must not be reloaded
    // under the new key.
    useLayoutEffect(() => {
        if (input) controller.setGraph(input, queryKeyRef.current);
    }, [controller, input]);

    useEffect(() => {
        if (snapshot && controller.isFocusLost()) onFocusLostRef.current?.();
    }, [controller, snapshot, focusId]);

    const activate = useCallback((id: string) => controller.activate(id), [controller]);
    const reveal = useCallback((id: string) => controller.reveal(id), [controller]);

    // Recomputed every render; snapshot and focus changes re-render, so these stay current.
    const canExpandAll = snapshot !== undefined && controller.canExpandAll();
    const canCollapseAll = snapshot !== undefined && controller.canCollapseAll();

    const collapseControls = useMemo<GraphCollapseControlOptions>(
        () => ({
            canExpandAll,
            canCollapseAll,
            onExpandAll: () => controller.expandAll(),
            onCollapseAll: () => controller.collapseAll(),
        }),
        [controller, canExpandAll, canCollapseAll]
    );

    return useMemo(
        () => ({ controller, snapshot, activate, reveal, collapseControls }),
        [controller, snapshot, activate, reveal, collapseControls]
    );
};
