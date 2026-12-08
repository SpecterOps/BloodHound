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
import { ProjectionInput } from '../../utils/graphProjection';
import { MEMBER_OF_GROUP_ID, memberOfInput, testInput, testNode } from '../../utils/graphProjection/mocks';
import { useGraphProjection } from './useGraphProjection';

const gid = MEMBER_OF_GROUP_ID;
const QUERY = 'query-a';

describe('useGraphProjection', () => {
    it('has no snapshot without input', () => {
        const { result } = renderHook(() => useGraphProjection(undefined, { queryKey: QUERY }));

        expect(result.current.snapshot).toBeUndefined();
        expect(result.current.collapseControls.canExpandAll).toBe(false);
    });

    it('loads input and exposes the collapsed view', () => {
        const input = memberOfInput();
        const { result } = renderHook(() => useGraphProjection(input, { queryKey: QUERY }));

        expect(result.current.snapshot?.intent.layout).toBe('reload');
        expect(result.current.snapshot?.view.nodes[gid]).toBeDefined();
        expect(result.current.collapseControls.canExpandAll).toBe(true);
    });

    it('expands the group containing the focus', () => {
        const input = memberOfInput();
        const { result, rerender } = renderHook(
            ({ focusId }) => useGraphProjection(input, { queryKey: QUERY, focusId }),
            { initialProps: { focusId: null as string | null } }
        );

        rerender({ focusId: 'u2' });

        expect(result.current.snapshot?.intent.layout).toBe('incremental');
        expect(result.current.snapshot?.view.nodes.u2).toBeDefined();
    });

    it('expands a focus that is present on first load within the load snapshot', () => {
        const input = memberOfInput();
        const { result } = renderHook(() => useGraphProjection(input, { queryKey: QUERY, focusId: 'u1' }));

        expect(result.current.snapshot?.version).toBe(1);
        expect(result.current.snapshot?.view.nodes.u1).toBeDefined();
    });

    it('collapses everything when a new query arrives', () => {
        const { result, rerender } = renderHook(({ input, queryKey }) => useGraphProjection(input, { queryKey }), {
            initialProps: { input: memberOfInput(), queryKey: QUERY },
        });

        act(() => result.current.collapseControls.onExpandAll());
        expect(result.current.collapseControls.canCollapseAll).toBe(true);

        rerender({ input: memberOfInput(), queryKey: 'query-b' });

        expect(result.current.snapshot?.intent.camera).toEqual({ type: 'fit' });
        expect(result.current.collapseControls.canCollapseAll).toBe(false);
    });

    it('keeps expansions across a refetch with the same query key', () => {
        const { result, rerender } = renderHook(({ input }) => useGraphProjection(input, { queryKey: QUERY }), {
            initialProps: { input: memberOfInput() },
        });

        act(() => result.current.activate(gid));
        rerender({ input: memberOfInput() });

        expect(result.current.snapshot?.view.nodes.u1).toBeDefined();
    });

    it('returns a stable object while nothing changes', () => {
        const input = memberOfInput();
        const { result, rerender } = renderHook(() => useGraphProjection(input, { queryKey: QUERY }));
        const previous = result.current;

        rerender();

        expect(result.current).toBe(previous);
    });

    it('does not reload old data when only the query key changes', () => {
        const input = memberOfInput();
        const { result, rerender } = renderHook(({ queryKey }) => useGraphProjection(input, { queryKey }), {
            initialProps: { queryKey: QUERY },
        });
        const version = result.current.snapshot?.version;

        rerender({ queryKey: 'query-b' });

        expect(result.current.snapshot?.version).toBe(version);
    });

    it('keeps the focus visible when collapsing all', () => {
        const input = memberOfInput();
        const { result } = renderHook(() => useGraphProjection(input, { queryKey: QUERY, focusId: 'u1' }));

        expect(result.current.collapseControls.canCollapseAll).toBe(false);
        act(() => result.current.collapseControls.onCollapseAll());

        expect(result.current.snapshot?.view.nodes.u1).toBeDefined();
    });

    it('calls onFocusLost when the focused representative is expanded', () => {
        const input = memberOfInput();
        const onFocusLost = vi.fn();
        const { result } = renderHook(() => useGraphProjection(input, { queryKey: QUERY, focusId: gid, onFocusLost }));
        expect(onFocusLost).not.toHaveBeenCalled();

        act(() => result.current.collapseControls.onExpandAll());

        expect(onFocusLost).toHaveBeenCalledTimes(1);
    });

    it('calls onFocusLost for a representative from another query', () => {
        const onFocusLost = vi.fn();
        const input = memberOfInput();
        renderHook(() =>
            useGraphProjection(input, {
                queryKey: QUERY,
                focusId: 'collapsed:leaf:other:out:MemberOf:User',
                onFocusLost,
            })
        );

        expect(onFocusLost).toHaveBeenCalledTimes(1);
    });

    it('does not call onFocusLost for raw items', () => {
        const onFocusLost = vi.fn();
        const input = memberOfInput();
        const { result } = renderHook(() => useGraphProjection(input, { queryKey: QUERY, focusId: 'g', onFocusLost }));

        act(() => result.current.collapseControls.onExpandAll());

        expect(onFocusLost).not.toHaveBeenCalled();
    });

    it('reveals and activates through the controller', () => {
        const input = memberOfInput();
        const { result } = renderHook(() => useGraphProjection(input, { queryKey: QUERY }));

        act(() => result.current.activate(gid));
        expect(result.current.snapshot?.view.nodes.u3).toBeDefined();

        act(() => result.current.reveal('g'));
        expect(result.current.snapshot?.intent.camera).toEqual({ type: 'focus', id: 'g' });
    });

    it('never returns a snapshot that belongs to a previous input', () => {
        const first = memberOfInput();
        const second = testInput([testNode('x', 'Computer')], []);
        const mismatches: string[] = [];

        const { rerender } = renderHook(
            ({ input }: { input: ProjectionInput }) => {
                const projection = useGraphProjection(input, { queryKey: QUERY });
                if (projection.snapshot && projection.snapshot.input !== input) {
                    mismatches.push(Object.keys(projection.snapshot.view.nodes).join(','));
                }
                return projection;
            },
            { initialProps: { input: first as ProjectionInput } }
        );

        rerender({ input: second });

        expect(mismatches).toEqual([]);
    });

    it('re-enables collapse all when the focus leaves the only expanded group', () => {
        const input = memberOfInput();
        const { result, rerender } = renderHook(
            ({ focusId }: { focusId: string | null }) => useGraphProjection(input, { queryKey: QUERY, focusId }),
            { initialProps: { focusId: 'u1' as string | null } }
        );
        expect(result.current.collapseControls.canCollapseAll).toBe(false);

        rerender({ focusId: null });

        expect(result.current.collapseControls.canCollapseAll).toBe(true);
    });
});
