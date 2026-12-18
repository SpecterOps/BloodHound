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

// The collapse state of an Explore graph, held as React state: which groups are expanded, and where the camera should
// go next. Each renderer compares the view it drew with the next one (nodes changed: lay out again; only relationships
// changed: update in place) and applies `fitTarget` once it has drawn.

import {
    createContext,
    FC,
    PropsWithChildren,
    useCallback,
    useContext,
    useEffect,
    useMemo,
    useRef,
    useState,
} from 'react';
import { isCollapsedItemId } from '../../utils/graphProjection/ids';
import { leafNodeRule } from '../../utils/graphProjection/leafNodeRule';
import { planCollapse, project, ResolvedId, resolveId } from '../../utils/graphProjection/plan';
import { relationshipRule } from '../../utils/graphProjection/relationshipRule';
import {
    CollapsePlan,
    ProjectedGraph,
    ProjectionEdge,
    ProjectionInput,
    ProjectionNode,
} from '../../utils/graphProjection/types';

const RULES = [leafNodeRule, relationshipRule];
const NO_GROUPS: ReadonlySet<string> = new Set();

/**
 * Where the camera should go once the renderer has drawn the current view. `items` frames the given node ids after the
 * layout runs (an expanded group with its neighbour, or a revealed item whose group just opened); with `unlessInView`
 * (an expanded group) the camera stays if every one of them is already in view. `node` zooms to an item that was
 * already drawn; `all` fits the whole graph.
 */
export type CollapsedGraphFitTarget =
    | { type: 'all' }
    | { type: 'items'; ids: string[]; unlessInView?: boolean }
    | { type: 'node'; id: string };

/** What the info panel needs to show a selected group. */
export interface CollapsedGraphLookup {
    resolve: (id: string) => ResolvedId;
    getNode: (id: string) => ProjectionNode | undefined;
    getEdge: (id: string) => ProjectionEdge | undefined;
}

/** The expand all and collapse all controls a graph view hands to its toolbar. */
export interface GraphCollapseControlOptions {
    canExpandAll: boolean;
    canCollapseAll: boolean;
    onExpandAll: () => void;
    onCollapseAll: () => void;
}

export interface CollapsedGraph<TNode, TEdge> {
    plan: CollapsePlan<TNode, TEdge> | undefined;
    view: ProjectedGraph<TNode, TEdge> | undefined;
    fitTarget: CollapsedGraphFitTarget | null;
    setFitTarget: (target: CollapsedGraphFitTarget | null) => void;
    /** Single click: selects the item, or clears the selection when nothing was hit. */
    click: (id?: string | null) => void;
    activate: (id: string) => void;
    reveal: (id: string) => void;
    collapseControls: GraphCollapseControlOptions;
    lookup: CollapsedGraphLookup;
}

interface CollapseState<TNode, TEdge> {
    /** The plan the expanded ids belong to. New data starts collapsed. */
    plan: CollapsePlan<TNode, TEdge> | undefined;
    expandedGroupIds: ReadonlySet<string>;
    fitTarget: CollapsedGraphFitTarget | null;
    /** The selection last seen, so that selecting a hidden item opens its group once, when it is selected. */
    selectedId: string | null;
}

const hasOwn = (record: object, key: string) => Object.prototype.hasOwnProperty.call(record, key);

/** Whether expanding or collapsing these groups changes the visible nodes (and so the layout). */
const changesNodes = (plan: CollapsePlan, from: ReadonlySet<string>, to: ReadonlySet<string>) =>
    Object.values(plan.groups).some(
        (group) => group.hiddenNodeIds.length > 0 && from.has(group.id) !== to.has(group.id)
    );

/**
 * Where the camera goes once a hidden item's group opens. Targets hold node ids only, since nodes are what both
 * renderers can frame: an edge in a leaf group frames its two end nodes, because the graph is laid out again; an edge
 * in a relationship group moves no node, so the camera stays.
 */
const getRevealFitTarget = (
    plan: CollapsePlan,
    hidden: Extract<ResolvedId, { type: 'hiddenItem' }>
): CollapsedGraphFitTarget | null => {
    if (hidden.itemType === 'node') return { type: 'items', ids: [hidden.id] };
    if (hidden.group.type !== 'leafNodes') return null;
    const edge = plan.input.edges[hidden.id];
    return { type: 'items', ids: [edge.source, edge.target] };
};

export interface UseCollapsedGraphOptions {
    selectedId?: string | null;
    select: (id: string) => void;
    clearSelection: () => void;
    /** The renderer's double-click window: how long a click on a group waits before selecting it. */
    doubleClickMs: number;
}

export const useCollapsedGraph = <TNode, TEdge>(
    input: ProjectionInput<TNode, TEdge> | undefined,
    options: UseCollapsedGraphOptions
): CollapsedGraph<TNode, TEdge> => {
    const selection = options.selectedId || null;
    const plan = useMemo(() => (input ? planCollapse(input, RULES) : undefined), [input]);
    const [state, setState] = useState<CollapseState<TNode, TEdge>>({
        plan: undefined,
        expandedGroupIds: NO_GROUPS,
        fitTarget: null,
        selectedId: null,
    });

    // Adjusted while rendering, so a renderer never draws the view this replaces. A newly selected item that a group
    // hides opens that group. New data starts collapsed and fits the whole graph, as without groups, even when the
    // selection opens a group; a selection within the same data frames the item if nodes move.
    if (plan && (state.plan !== plan || state.selectedId !== selection)) {
        const isNewData = state.plan !== plan;
        const expandedGroupIds = isNewData ? NO_GROUPS : state.expandedGroupIds;
        const resolved = selection ? resolveId(plan, expandedGroupIds, selection) : undefined;
        const hidden = resolved?.type === 'hiddenItem' ? resolved : undefined;
        const revealFitTarget = hidden ? getRevealFitTarget(plan, hidden) : null;

        setState({
            plan,
            selectedId: selection,
            expandedGroupIds: hidden ? new Set([...expandedGroupIds, hidden.group.id]) : expandedGroupIds,
            fitTarget: isNewData ? { type: 'all' } : revealFitTarget ?? state.fitTarget,
        });
    }

    const expandedGroupIds = state.plan === plan ? state.expandedGroupIds : NO_GROUPS;
    const view = useMemo(() => (plan ? project(plan, expandedGroupIds) : undefined), [plan, expandedGroupIds]);

    const resolve = useCallback(
        (id: string): ResolvedId => (plan ? resolveId(plan, expandedGroupIds, id) : { type: 'unknown', id }),
        [plan, expandedGroupIds]
    );

    // A selected group that isn't drawn any more (it was expanded, or it belongs to other data) can't stay selected.
    const clearSelectionRef = useRef(options.clearSelection);
    clearSelectionRef.current = options.clearSelection;
    const selectedGroup = plan && selection && isCollapsedItemId(selection) ? resolve(selection) : undefined;
    const isSelectionLost = selectedGroup !== undefined && (selectedGroup.type !== 'group' || !selectedGroup.visible);
    useEffect(() => {
        if (isSelectionLost) clearSelectionRef.current();
    }, [isSelectionLost]);

    /** Apply a change to the expanded groups of the current plan; `undefined` from `update` means no change. */
    const changeGroups = useCallback(
        (
            update: (
                plan: CollapsePlan<TNode, TEdge>,
                expanded: ReadonlySet<string>
            ) => Pick<CollapseState<TNode, TEdge>, 'expandedGroupIds' | 'fitTarget'> | undefined
        ) =>
            setState((current) => {
                if (!current.plan) return current;
                const next = update(current.plan, current.expandedGroupIds);
                return next ? { ...current, ...next } : current;
            }),
        []
    );

    // A drawn group is selected only once the double-click window has passed. Otherwise the first click of a
    // double-click would select the group the second click expands, and the info panel would open and close again.
    const selectRef = useRef(options.select);
    selectRef.current = options.select;
    const pendingSelectionRef = useRef<ReturnType<typeof setTimeout>>();
    const cancelPendingSelection = useCallback(() => clearTimeout(pendingSelectionRef.current), []);
    useEffect(() => cancelPendingSelection, [cancelPendingSelection]);

    const { doubleClickMs } = options;
    const click = useCallback(
        (id?: string | null) => {
            cancelPendingSelection();
            if (!id) return clearSelectionRef.current();

            // A clicked group is always a drawn one, so it can expand.
            if (resolve(id).type === 'group') {
                pendingSelectionRef.current = setTimeout(() => selectRef.current(id), doubleClickMs);
            } else {
                selectRef.current(id);
            }
        },
        [cancelPendingSelection, resolve, doubleClickMs]
    );

    /** Double-click: a drawn group expands. Its members and their neighbour are framed; relationships move nothing. */
    const activate = useCallback(
        (id: string) => {
            cancelPendingSelection();
            changeGroups((currentPlan, expanded) => {
                const resolved = resolveId(currentPlan, expanded, id);
                if (resolved.type !== 'group' || !resolved.visible) return undefined;

                const { group } = resolved;
                return {
                    expandedGroupIds: new Set([...expanded, group.id]),
                    fitTarget:
                        group.type === 'leafNodes'
                            ? { type: 'items', ids: [group.anchorId, ...group.memberIds], unlessInView: true }
                            : null,
                };
            });
        },
        [cancelPendingSelection, changeGroups]
    );

    /** Search result: open the item's group if it is hidden, then bring it into view. */
    const reveal = useCallback(
        (id: string) =>
            changeGroups((currentPlan, expanded) => {
                const resolved = resolveId(currentPlan, expanded, id);
                if (resolved.type === 'hiddenItem') {
                    return {
                        expandedGroupIds: new Set([...expanded, resolved.group.id]),
                        fitTarget: getRevealFitTarget(currentPlan, resolved),
                    };
                }
                if (resolved.type === 'item') return { expandedGroupIds: expanded, fitTarget: { type: 'node', id } };
                return undefined;
            }),
        [changeGroups]
    );

    const setFitTarget = useCallback(
        (fitTarget: CollapsedGraphFitTarget | null) =>
            setState((current) => (current.fitTarget === fitTarget ? current : { ...current, fitTarget })),
        []
    );

    const groupIds = useMemo(() => (plan ? Object.keys(plan.groups) : []), [plan]);
    const canExpandAll = groupIds.some((groupId) => !expandedGroupIds.has(groupId));
    const canCollapseAll = expandedGroupIds.size > 0;

    const collapseControls = useMemo<GraphCollapseControlOptions>(
        () => ({
            canExpandAll,
            canCollapseAll,
            onExpandAll: () =>
                changeGroups((currentPlan, expanded) => {
                    const all = new Set(Object.keys(currentPlan.groups));
                    return {
                        expandedGroupIds: all,
                        fitTarget: changesNodes(currentPlan, expanded, all) ? { type: 'all' } : null,
                    };
                }),
            // Collapse All clears the selection rather than keeping the selected item's group open.
            onCollapseAll: () => {
                changeGroups((currentPlan, expanded) => ({
                    expandedGroupIds: NO_GROUPS,
                    fitTarget: changesNodes(currentPlan, expanded, NO_GROUPS) ? { type: 'all' } : null,
                }));
                clearSelectionRef.current();
            },
        }),
        [canExpandAll, canCollapseAll, changeGroups]
    );

    const lookup = useMemo<CollapsedGraphLookup>(
        () => ({
            resolve,
            getNode: (id) => (plan && hasOwn(plan.input.nodes, id) ? plan.input.nodes[id] : undefined),
            getEdge: (id) => (plan && hasOwn(plan.input.edges, id) ? plan.input.edges[id] : undefined),
        }),
        [plan, resolve]
    );

    return {
        plan,
        view,
        fitTarget: state.plan === plan ? state.fitTarget : null,
        setFitTarget,
        click,
        activate,
        reveal,
        collapseControls,
        lookup,
    };
};

const CollapsedGraphLookupContext = createContext<CollapsedGraphLookup | null>(null);

export const CollapsedGraphLookupProvider: FC<PropsWithChildren<{ value: CollapsedGraphLookup }>> = ({
    value,
    children,
}) => <CollapsedGraphLookupContext.Provider value={value}>{children}</CollapsedGraphLookupContext.Provider>;

export const useCollapsedGraphLookup = (): CollapsedGraphLookup | null => useContext(CollapsedGraphLookupContext);
