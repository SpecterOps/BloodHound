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

import { isCollapsedItemId } from './ids';
import { leafNodeRule } from './leafNodeRule';
import { planCollapse, project, ResolvedId, resolveId } from './plan';
import { relationshipRule } from './relationshipRule';
import {
    CameraIntent,
    CollapsePlan,
    CollapseRule,
    ExpansionPlacement,
    LayoutIntent,
    ProjectedGraph,
    ProjectionEdge,
    ProjectionInput,
    ProjectionIntent,
    ProjectionNode,
    ProjectionSnapshot,
} from './types';

const LAYOUT_STRENGTH: Record<LayoutIntent, number> = { incremental: 0, relayout: 1, reload: 2 };
const PRESERVE: CameraIntent = { type: 'preserve' };
const FIT: CameraIntent = { type: 'fit' };
const NOTHING_TO_DO: ProjectionIntent = { layout: 'incremental', camera: PRESERVE, expansions: [] };

interface HistoryEntry {
    version: number;
    intent: ProjectionIntent;
}

/**
 * Owns one Explore graph's collapse state and the policy around it, independent of any renderer or framework:
 *
 * - The focus (the selected item) is always visible: focusing a hidden item expands its group, and loads and
 *   collapse all keep that group expanded. A focused group that is no longer drawn is reported by isFocusLost.
 * - Every change is published as an immutable snapshot with an intent saying how to lay out and where to point the
 *   camera. Adapters that apply snapshots late merge what they missed with getIntentSince.
 */
export class GraphProjectionController<TNode = unknown, TEdge = unknown> {
    private readonly rules: CollapseRule[];
    private readonly listeners = new Set<() => void>();
    private plan: CollapsePlan<TNode, TEdge> | undefined;
    private queryKey = '';
    private expandedGroupIds: ReadonlySet<string> = new Set();
    private focusId: string | null = null;
    private snapshot: ProjectionSnapshot<TNode, TEdge> | undefined;
    private history: HistoryEntry[] = [];

    constructor(rules: CollapseRule[] = [leafNodeRule, relationshipRule]) {
        this.rules = rules;
    }

    /**
     * Replace the graph. A new query collapses every group; the same query (a refetch) keeps the groups that are
     * still there expanded. Either way the focused item's group is expanded.
     */
    setGraph(input: ProjectionInput<TNode, TEdge>, queryKey: string): void {
        const isSameQuery = this.plan !== undefined && queryKey === this.queryKey;
        const plan = planCollapse(input, this.rules);
        const expanded = new Set(
            isSameQuery ? [...this.expandedGroupIds].filter((groupId) => plan.groups[groupId]) : []
        );

        this.plan = plan;
        this.queryKey = queryKey;
        this.expandedGroupIds = expanded;
        const focusGroupId = this.getHiddenFocusGroupId();
        if (focusGroupId) this.expandedGroupIds = new Set([...expanded, focusGroupId]);

        this.history = [];
        this.publish({ layout: 'reload', camera: isSameQuery ? PRESERVE : FIT, expansions: [] });
    }

    /**
     * Set the selected item. A hidden item's group expands so that it is drawn. Any other change is still published,
     * with the view unchanged, because the focus decides which group collapse all keeps.
     */
    setFocus(id: string | null | undefined): void {
        const focusId = id || null;
        if (focusId === this.focusId) return;

        this.focusId = focusId;
        const focusGroupId = this.getHiddenFocusGroupId();
        if (focusGroupId) this.expandGroups([focusGroupId], PRESERVE);
        else this.publish({ layout: 'incremental', camera: PRESERVE, expansions: [] }, false);
    }

    /** The focus is a group's node or edge that is not drawn: its group was expanded, or it is from another graph. */
    isFocusLost(): boolean {
        if (!this.focusId || !isCollapsedItemId(this.focusId)) return false;

        const resolved = this.resolve(this.focusId);
        return resolved.type !== 'group' || !resolved.visible;
    }

    expand(groupId: string): void {
        if (!this.plan?.groups[groupId] || this.expandedGroupIds.has(groupId)) return;

        this.expandGroups([groupId], PRESERVE);
    }

    /** Double-click policy: a drawn group expands; anything else is ignored. */
    activate(id: string): void {
        const resolved = this.resolve(id);
        if (resolved.type === 'group' && resolved.visible) this.expand(resolved.group.id);
    }

    /** Make an item visible, expanding its group if it is hidden, and ask the camera to focus on it. */
    reveal(id: string): void {
        const resolved = this.resolve(id);
        const camera: CameraIntent = { type: 'focus', id };

        if (resolved.type === 'hiddenItem') this.expandGroups([resolved.group.id], camera);
        else if (resolved.type === 'item') this.publish({ layout: 'incremental', camera, expansions: [] }, false);
    }

    expandAll(): void {
        if (!this.plan || !this.canExpandAll()) return;

        this.replaceExpandedGroups(new Set(Object.keys(this.plan.groups)));
    }

    /** Collapse every group except the focused item's. */
    collapseAll(): void {
        if (!this.canCollapseAll()) return;

        const focusGroupId = this.getExpandedFocusGroupId();
        this.replaceExpandedGroups(new Set(focusGroupId ? [focusGroupId] : []));
    }

    canExpandAll(): boolean {
        return Object.keys(this.plan?.groups ?? {}).some((groupId) => !this.expandedGroupIds.has(groupId));
    }

    canCollapseAll(): boolean {
        const keptGroupCount = this.getExpandedFocusGroupId() ? 1 : 0;
        return this.expandedGroupIds.size > keptGroupCount;
    }

    resolve(id: string): ResolvedId {
        return this.plan ? resolveId(this.plan, this.expandedGroupIds, id) : { type: 'unknown', id };
    }

    getNode(nodeId: string): ProjectionNode<TNode> | undefined {
        const nodes = this.plan?.input.nodes;
        return nodes && Object.prototype.hasOwnProperty.call(nodes, nodeId) ? nodes[nodeId] : undefined;
    }

    getEdge(edgeId: string): ProjectionEdge<TEdge> | undefined {
        const edges = this.plan?.input.edges;
        return edges && Object.prototype.hasOwnProperty.call(edges, edgeId) ? edges[edgeId] : undefined;
    }

    /**
     * Everything published after `appliedVersion`, merged: the strongest layout, the last camera that isn't
     * preserve, and the expansions when the result is incremental. `undefined` means nothing was applied yet.
     */
    getIntentSince(appliedVersion: number | undefined): ProjectionIntent {
        const pending = this.history.filter((entry) => appliedVersion === undefined || entry.version > appliedVersion);
        if (pending.length === 0) return NOTHING_TO_DO;

        const layout = pending.reduce<LayoutIntent>(
            (strongest, { intent }) =>
                LAYOUT_STRENGTH[intent.layout] > LAYOUT_STRENGTH[strongest] ? intent.layout : strongest,
            'incremental'
        );
        const camera =
            [...pending].reverse().find(({ intent }) => intent.camera.type !== 'preserve')?.intent.camera ?? PRESERVE;
        const expansions = layout === 'incremental' ? pending.flatMap(({ intent }) => intent.expansions) : [];

        return { layout, camera, expansions };
    }

    getSnapshot = (): ProjectionSnapshot<TNode, TEdge> | undefined => this.snapshot;

    subscribe = (listener: () => void): (() => void) => {
        this.listeners.add(listener);
        return () => {
            this.listeners.delete(listener);
        };
    };

    private expandGroups(groupIds: string[], camera: CameraIntent): void {
        this.expandedGroupIds = new Set([...this.expandedGroupIds, ...groupIds]);
        const expansions = groupIds
            .map((groupId) => this.plan?.placements[groupId])
            .filter((placement): placement is ExpansionPlacement => placement !== undefined);
        this.publish({ layout: 'incremental', camera, expansions });
    }

    /**
     * Expand all / collapse all. When groups that hide nodes change, the visible nodes change, so everything is laid
     * out again. When only groups that hide edges change, nothing moves: the update is in place. Either way the camera
     * stays where the user left it; refitting is jarring, and the graph's reset button refits on request.
     */
    private replaceExpandedGroups(nextExpandedGroupIds: ReadonlySet<string>): void {
        const nodeGroupsChange = Object.values(this.plan?.groups ?? {}).some(
            (group) =>
                group.hiddenNodeIds.length > 0 &&
                this.expandedGroupIds.has(group.id) !== nextExpandedGroupIds.has(group.id)
        );

        this.expandedGroupIds = nextExpandedGroupIds;
        this.publish(
            nodeGroupsChange
                ? { layout: 'relayout', camera: PRESERVE, expansions: [] }
                : { layout: 'incremental', camera: PRESERVE, expansions: [] }
        );
    }

    /** The group hiding the focused node or edge, if it is collapsed. */
    private getHiddenFocusGroupId(): string | undefined {
        if (!this.focusId) return undefined;

        const resolved = this.resolve(this.focusId);
        return resolved.type === 'hiddenItem' ? resolved.group.id : undefined;
    }

    /** The expanded group the focused node or edge belongs to, if any. */
    private getExpandedFocusGroupId(): string | undefined {
        if (!this.focusId || !this.plan) return undefined;

        const groupId = this.plan.groupIdByHiddenNodeId[this.focusId] ?? this.plan.groupIdByHiddenEdgeId[this.focusId];
        return groupId && this.expandedGroupIds.has(groupId) ? groupId : undefined;
    }

    /** Publish a snapshot. `reproject: false` keeps the current view object (camera-only changes). */
    private publish(intent: ProjectionIntent, reproject = true): void {
        if (!this.plan) return;

        const view: ProjectedGraph<TNode, TEdge> =
            reproject || !this.snapshot ? project(this.plan, this.expandedGroupIds) : this.snapshot.view;
        const version = (this.snapshot?.version ?? 0) + 1;

        this.snapshot = { version, input: this.plan.input, view, intent };
        this.history.push({ version, intent });
        this.listeners.forEach((listener) => listener());
    }
}
