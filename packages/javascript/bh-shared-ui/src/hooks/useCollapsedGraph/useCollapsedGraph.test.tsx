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

import { act, renderHook } from '@testing-library/react';
import { createGroupEdgeId, createLeafGroupId, ProjectionInput } from '../../utils/graphProjection';
import {
    AB_GROUP_ID,
    MEMBER_OF_GROUP_ID,
    memberOfInput,
    parallelEdgesInput,
    testEdge,
    testInput,
    testNode,
} from '../../utils/graphProjection/mocks';
import { useCollapsedGraph } from './useCollapsedGraph';

const gid = MEMBER_OF_GROUP_ID;

type Props = { input: ProjectionInput | undefined; selectedId?: string | null };

const renderCollapsedGraph = (initialProps: Props) => {
    const clearSelection = vi.fn();
    const hook = renderHook(
        ({ input, selectedId }: Props) => useCollapsedGraph(input, { selectedId, clearSelection }),
        { initialProps }
    );
    return { ...hook, clearSelection };
};

describe('useCollapsedGraph', () => {
    it('has no view without input', () => {
        const { result } = renderCollapsedGraph({ input: undefined });

        expect(result.current.view).toBeUndefined();
        expect(result.current.fitTarget).toBeNull();
        expect(result.current.collapseControls.canExpandAll).toBe(false);
    });

    it('starts collapsed and fits the whole graph', () => {
        const { result } = renderCollapsedGraph({ input: memberOfInput() });

        expect(result.current.view?.nodes[gid]).toBeDefined();
        expect(result.current.view?.nodes.u1).toBeUndefined();
        expect(result.current.fitTarget).toEqual({ type: 'all' });
        expect(result.current.collapseControls).toMatchObject({ canExpandAll: true, canCollapseAll: false });
    });

    describe('activate', () => {
        it('expands a leaf group and frames its members with their neighbor unless all are in view', () => {
            const { result } = renderCollapsedGraph({ input: memberOfInput() });

            act(() => result.current.activate(gid));

            expect(result.current.view?.nodes[gid]).toBeUndefined();
            expect(Object.keys(result.current.view?.nodes ?? {}).sort()).toEqual(['g', 'u1', 'u2', 'u3']);
            expect(result.current.fitTarget).toEqual({
                type: 'items',
                ids: ['g', 'u1', 'u2', 'u3'],
                unlessInView: true,
            });
        });

        it('expands relationships without moving the camera', () => {
            const { result } = renderCollapsedGraph({ input: parallelEdgesInput() });

            act(() => result.current.activate(createGroupEdgeId(AB_GROUP_ID)));

            expect(result.current.view?.edges[createGroupEdgeId(AB_GROUP_ID)]).toBeUndefined();
            for (const edgeId of ['ab1', 'ab2', 'ab3']) expect(result.current.view?.edges[edgeId]).toBeDefined();
            expect(result.current.fitTarget).toBeNull();
        });

        it.each([
            ['a raw node', 'g'],
            ['an unknown id', 'missing'],
        ])('changes nothing for %s', (_name, id) => {
            const { result } = renderCollapsedGraph({ input: memberOfInput() });
            const view = result.current.view;

            act(() => result.current.activate(id));

            expect(result.current.view).toBe(view);
        });

        it('changes nothing for a group that is already expanded', () => {
            const { result } = renderCollapsedGraph({ input: memberOfInput() });
            act(() => result.current.activate(gid));
            act(() => result.current.setFitTarget(null));
            const view = result.current.view;

            act(() => result.current.activate(gid));

            expect(result.current.view).toBe(view);
            expect(result.current.fitTarget).toBeNull();
        });
    });

    describe('expand all and collapse all', () => {
        it('shows every member and fits the graph, then restores the groups and clears the selection', () => {
            const { result, clearSelection } = renderCollapsedGraph({ input: memberOfInput() });

            act(() => result.current.collapseControls.onExpandAll());

            expect(result.current.view?.nodes.u1).toBeDefined();
            expect(result.current.fitTarget).toEqual({ type: 'all' });
            expect(result.current.collapseControls).toMatchObject({ canExpandAll: false, canCollapseAll: true });

            act(() => result.current.setFitTarget(null));
            act(() => result.current.collapseControls.onCollapseAll());

            expect(result.current.view?.nodes[gid]).toBeDefined();
            expect(result.current.fitTarget).toEqual({ type: 'all' });
            expect(clearSelection).toHaveBeenCalledTimes(1);
        });

        it('hides the relationship badge on expand all and brings it back on collapse all, keeping the camera', () => {
            const { result } = renderCollapsedGraph({ input: parallelEdgesInput() });
            const badgeId = createGroupEdgeId(AB_GROUP_ID);
            expect(result.current.view?.edges[badgeId]).toBeDefined();

            act(() => result.current.collapseControls.onExpandAll());
            expect(result.current.view?.edges[badgeId]).toBeUndefined();
            expect(result.current.fitTarget).toBeNull();

            act(() => result.current.collapseControls.onCollapseAll());
            expect(result.current.view?.edges[badgeId]).toBeDefined();
            expect(result.current.fitTarget).toBeNull();
        });
    });

    describe('new data', () => {
        it('starts collapsed again and fits the graph', () => {
            const { result, rerender } = renderCollapsedGraph({ input: memberOfInput() });
            act(() => result.current.collapseControls.onExpandAll());
            act(() => result.current.setFitTarget(null));

            rerender({ input: memberOfInput() });

            expect(result.current.view?.nodes[gid]).toBeDefined();
            expect(result.current.collapseControls.canCollapseAll).toBe(false);
            expect(result.current.fitTarget).toEqual({ type: 'all' });
        });

        it('keeps expansions when a refetch returns the same data object', () => {
            const input = memberOfInput();
            const { result, rerender } = renderCollapsedGraph({ input });
            act(() => result.current.activate(gid));

            rerender({ input });

            expect(result.current.view?.nodes.u1).toBeDefined();
        });

        // Equal data has the same group ids, so an expansion carried over from the previous data would show. Every
        // render is recorded, including the one React discards when the hook updates its state while rendering.
        it("never returns a view with the previous data's expansions", () => {
            const memberShown: boolean[] = [];
            const { result, rerender } = renderHook(
                ({ input }: { input: ProjectionInput }) => {
                    const collapsedGraph = useCollapsedGraph(input, { clearSelection: () => {} });
                    memberShown.push(collapsedGraph.view?.nodes.u1 !== undefined);
                    return collapsedGraph;
                },
                { initialProps: { input: memberOfInput() as ProjectionInput } }
            );
            act(() => result.current.activate(gid));
            expect(result.current.view?.nodes.u1).toBeDefined();
            const rendersBefore = memberShown.length;

            rerender({ input: memberOfInput() });

            expect(memberShown.length).toBeGreaterThan(rendersBefore);
            expect(memberShown.slice(rendersBefore)).not.toContain(true);
        });
    });

    describe('selection', () => {
        it('opens the group of a selected hidden item and frames the item', () => {
            const { result, rerender } = renderCollapsedGraph({ input: memberOfInput(), selectedId: null });

            rerender({ input: result.current.plan?.input, selectedId: 'u2' });

            expect(result.current.view?.nodes.u2).toBeDefined();
            expect(result.current.fitTarget).toEqual({ type: 'items', ids: ['u2'] });
        });

        // A fresh load fits the whole graph, as it does without groups, even when the selection opens a group.
        it.each([
            ['a member', memberOfInput, 'u1'],
            ['a relationship that a leaf group hides', memberOfInput, 'e1'],
            ['a relationship that a relationship group hides', parallelEdgesInput, 'ab2'],
        ])('opens the group of %s selected on first load and fits the whole graph', (_name, createInput, itemId) => {
            const { result } = renderCollapsedGraph({ input: createInput(), selectedId: itemId });

            expect(result.current.view?.nodes[itemId] ?? result.current.view?.edges[itemId]).toBeDefined();
            expect(result.current.fitTarget).toEqual({ type: 'all' });
        });

        it('frames the end nodes of a selected relationship that a leaf group hides', () => {
            const { result, rerender } = renderCollapsedGraph({ input: memberOfInput(), selectedId: null });

            rerender({ input: result.current.plan?.input, selectedId: 'e2' });

            expect(result.current.view?.edges.e2).toBeDefined();
            expect(result.current.fitTarget).toEqual({ type: 'items', ids: ['u2', 'g'] });
        });

        it('keeps the camera for a selected relationship that a relationship group hides', () => {
            const { result, rerender } = renderCollapsedGraph({ input: parallelEdgesInput(), selectedId: null });
            act(() => result.current.setFitTarget(null));

            rerender({ input: result.current.plan?.input, selectedId: 'ab2' });

            expect(result.current.view?.edges.ab2).toBeDefined();
            expect(result.current.fitTarget).toBeNull();
        });

        // The selection and the data can change in the same render, e.g. a search that runs a new query and selects
        // its result. The group to open must come from the new data, and the new data fits the whole graph.
        it('opens the group from the new data when new data and a new selection arrive together', () => {
            const second = testInput(
                [testNode('u1', 'User'), testNode('u2', 'User'), testNode('h', 'Group')],
                [testEdge('f1', 'u1', 'h', 'MemberOf'), testEdge('f2', 'u2', 'h', 'MemberOf')]
            );
            const secondGroupId = createLeafGroupId({
                anchorId: 'h',
                direction: 'out',
                edgeKind: 'MemberOf',
                nodeKind: 'User',
            });
            const { result, rerender } = renderCollapsedGraph({ input: memberOfInput(), selectedId: null });

            rerender({ input: second, selectedId: 'u1' });

            expect(result.current.plan?.input).toBe(second);
            expect(result.current.view?.nodes.u1).toBeDefined();
            expect(result.current.view?.nodes[secondGroupId]).toBeUndefined();
            expect(result.current.fitTarget).toEqual({ type: 'all' });
        });

        it('leaves the view alone when the selected item is already drawn', () => {
            const { result, rerender } = renderCollapsedGraph({ input: memberOfInput(), selectedId: null });
            act(() => result.current.setFitTarget(null));
            const view = result.current.view;

            rerender({ input: result.current.plan?.input, selectedId: 'g' });

            expect(result.current.view).toBe(view);
            expect(result.current.fitTarget).toBeNull();
        });

        it('clears a selected group once it is expanded', () => {
            const { result, clearSelection } = renderCollapsedGraph({ input: memberOfInput(), selectedId: gid });
            expect(clearSelection).not.toHaveBeenCalled();

            act(() => result.current.activate(gid));

            expect(clearSelection).toHaveBeenCalledTimes(1);
        });

        it('clears a selected group that belongs to other data', () => {
            const { clearSelection } = renderCollapsedGraph({
                input: memberOfInput(),
                selectedId: 'collapsed:leaf:other:out:MemberOf:User',
            });

            expect(clearSelection).toHaveBeenCalledTimes(1);
        });

        it('keeps a selected raw item when groups expand', () => {
            const { result, clearSelection } = renderCollapsedGraph({ input: memberOfInput(), selectedId: 'g' });

            act(() => result.current.collapseControls.onExpandAll());

            expect(clearSelection).not.toHaveBeenCalled();
        });
    });

    describe('reveal', () => {
        it('opens the group of a hidden item and frames the item', () => {
            const { result } = renderCollapsedGraph({ input: memberOfInput() });

            act(() => result.current.reveal('u3'));

            expect(result.current.view?.nodes.u3).toBeDefined();
            expect(result.current.fitTarget).toEqual({ type: 'items', ids: ['u3'] });
        });

        it('frames the end nodes of a relationship that a leaf group hides', () => {
            const { result } = renderCollapsedGraph({ input: memberOfInput() });

            act(() => result.current.reveal('e3'));

            expect(result.current.view?.edges.e3).toBeDefined();
            expect(result.current.fitTarget).toEqual({ type: 'items', ids: ['u3', 'g'] });
        });

        it('keeps the camera for a relationship that a relationship group hides', () => {
            const { result } = renderCollapsedGraph({ input: parallelEdgesInput() });

            act(() => result.current.reveal('ab1'));

            expect(result.current.view?.edges.ab1).toBeDefined();
            expect(result.current.fitTarget).toBeNull();
        });

        it('zooms to an item that is already drawn', () => {
            const { result } = renderCollapsedGraph({ input: memberOfInput() });

            act(() => result.current.reveal('g'));

            expect(result.current.fitTarget).toEqual({ type: 'node', id: 'g' });
        });
    });

    it('drops the fit target once the renderer has applied it', () => {
        const { result } = renderCollapsedGraph({ input: memberOfInput() });

        act(() => result.current.setFitTarget(null));

        expect(result.current.fitTarget).toBeNull();
    });

    it('looks up groups, nodes and relationships for the info panel', () => {
        const { result } = renderCollapsedGraph({ input: memberOfInput() });
        const { lookup } = result.current;

        expect(lookup.resolve(gid)).toMatchObject({ type: 'group', visible: true });
        expect(lookup.resolve('u1')).toMatchObject({ type: 'hiddenItem' });
        expect(lookup.getNode('u1')?.label).toBe('U1@CORP');
        expect(lookup.getEdge('e1')?.kind).toBe('MemberOf');
        expect(lookup.getNode('missing')).toBeUndefined();
        expect(lookup.getNode('toString')).toBeUndefined();
    });

    it('returns the same view, controls and lookup while nothing changes', () => {
        const { result, rerender } = renderCollapsedGraph({ input: memberOfInput() });
        const previous = result.current;

        rerender({ input: previous.plan?.input });

        expect(result.current.view).toBe(previous.view);
        expect(result.current.collapseControls).toBe(previous.collapseControls);
        expect(result.current.lookup).toBe(previous.lookup);
    });
});
