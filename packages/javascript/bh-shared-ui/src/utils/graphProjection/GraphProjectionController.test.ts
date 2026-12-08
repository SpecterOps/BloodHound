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

import { GraphProjectionController } from './GraphProjectionController';
import { createGroupEdgeId } from './ids';
import {
    AB_GROUP_ID,
    MEMBER_OF_GROUP_ID,
    memberOfInput,
    parallelEdgesInput,
    testEdge,
    testInput,
    testNode,
} from './mocks';

const gid = MEMBER_OF_GROUP_ID;
const computerGroupId = 'collapsed:leaf:g:in:AdminTo:Computer';
const QUERY = 'query-a';

/** u1-u3 MemberOf g, and g AdminTo c1, c2: two groups. */
const twoGroupInput = () => {
    const input = memberOfInput();
    return testInput(
        [...Object.values(input.nodes), testNode('c1', 'Computer'), testNode('c2', 'Computer')],
        [...Object.values(input.edges), testEdge('e4', 'g', 'c1', 'AdminTo'), testEdge('e5', 'g', 'c2', 'AdminTo')]
    );
};

const loaded = (input = memberOfInput()) => {
    const controller = new GraphProjectionController();
    controller.setGraph(input, QUERY);
    return controller;
};

const visibleNodeIds = (controller: GraphProjectionController) =>
    Object.keys(controller.getSnapshot()!.view.nodes).sort();

describe('GraphProjectionController', () => {
    describe('graph lifecycle', () => {
        it('has no snapshot before a graph is set', () => {
            expect(new GraphProjectionController().getSnapshot()).toBeUndefined();
        });

        it('collapses everything for a new query and fits', () => {
            const snapshot = loaded().getSnapshot()!;

            expect(Object.keys(snapshot.view.nodes).sort()).toEqual([gid, 'g'].sort());
            expect(snapshot.intent).toEqual({ layout: 'reload', camera: { type: 'fit' }, expansions: [] });
        });

        it('returns the same snapshot object until something changes', () => {
            const controller = loaded();

            expect(controller.getSnapshot()).toBe(controller.getSnapshot());
        });

        it('collapses everything again for a different query', () => {
            const controller = loaded();
            controller.expand(gid);

            controller.setGraph(memberOfInput(), 'query-b');

            expect(controller.resolve(gid)).toMatchObject({ type: 'group', visible: true });
        });

        it('keeps expansions that still exist when the same query reloads', () => {
            const controller = loaded();
            controller.expand(gid);

            controller.setGraph(memberOfInput(), QUERY);

            expect(visibleNodeIds(controller)).toContain('u1');
            expect(controller.getSnapshot()!.intent).toEqual({
                layout: 'reload',
                camera: { type: 'preserve' },
                expansions: [],
            });
        });

        it('drops expansions whose group no longer exists on reload', () => {
            const controller = loaded();
            controller.expand(gid);

            controller.setGraph(
                testInput([testNode('u1', 'User'), testNode('g', 'Group')], [testEdge('e1', 'u1', 'g', 'MemberOf')]),
                QUERY
            );

            expect(visibleNodeIds(controller)).toEqual(['g', 'u1']);
            expect(controller.canCollapseAll()).toBe(false);
        });

        it('keeps group ids stable for reordered input', () => {
            const input = memberOfInput();
            const controller = loaded(
                testInput([...Object.values(input.nodes)].reverse(), [...Object.values(input.edges)].reverse())
            );

            expect(controller.resolve(gid)).toMatchObject({
                type: 'group',
                group: { hiddenNodeIds: ['u1', 'u2', 'u3'] },
            });
        });
    });

    describe('actions', () => {
        it('expands one group with an incremental intent and a placement', () => {
            const controller = loaded();
            const before = controller.getSnapshot()!;

            controller.expand(gid);

            const snapshot = controller.getSnapshot()!;
            expect(snapshot.version).toBe(before.version + 1);
            expect(visibleNodeIds(controller)).toEqual(['g', 'u1', 'u2', 'u3']);
            expect(snapshot.intent).toEqual({
                layout: 'incremental',
                camera: { type: 'preserve' },
                expansions: [{ groupId: gid, anchorId: 'g', representativeId: gid, memberIds: ['u1', 'u2', 'u3'] }],
            });
        });

        it('notifies subscribers once per effective change and stops after unsubscribe', () => {
            const controller = loaded();
            const listener = vi.fn();
            const unsubscribe = controller.subscribe(listener);

            controller.expand(gid);
            controller.expand(gid);
            controller.expand('collapsed:missing');
            expect(listener).toHaveBeenCalledTimes(1);

            unsubscribe();
            controller.collapseAll();
            expect(listener).toHaveBeenCalledTimes(1);
        });

        it('activates only visible groups', () => {
            const controller = loaded();
            const listener = vi.fn();
            controller.subscribe(listener);

            controller.activate('u1');
            controller.activate('g');
            controller.activate('collapsed:leaf:x:out:A:B');
            expect(listener).not.toHaveBeenCalled();

            controller.activate(`${gid}|edge`);
            expect(visibleNodeIds(controller)).toContain('u1');
        });

        // Everything is laid out again, but the camera stays put: refitting is jarring, and Reset Graph refits on request.
        it('expands all and collapses all with a relayout that keeps the camera', () => {
            const controller = loaded(twoGroupInput());
            expect(controller.canExpandAll()).toBe(true);
            expect(controller.canCollapseAll()).toBe(false);

            controller.expandAll();
            expect(controller.getSnapshot()!.intent).toEqual({
                layout: 'relayout',
                camera: { type: 'preserve' },
                expansions: [],
            });
            expect(controller.canExpandAll()).toBe(false);
            expect(controller.canCollapseAll()).toBe(true);

            controller.collapseAll();
            expect(controller.getSnapshot()!.intent).toEqual({
                layout: 'relayout',
                camera: { type: 'preserve' },
                expansions: [],
            });
            expect(visibleNodeIds(controller)).toEqual([computerGroupId, gid, 'g'].sort());
        });

        it('ignores expandAll and collapseAll when they would change nothing', () => {
            const controller = loaded();
            const listener = vi.fn();
            controller.subscribe(listener);

            controller.collapseAll();
            controller.expandAll();
            controller.expandAll();

            expect(listener).toHaveBeenCalledTimes(1);
        });

        it('reveals a hidden member by expanding its group and focusing the camera', () => {
            const controller = loaded();

            controller.reveal('u1');

            expect(visibleNodeIds(controller)).toContain('u1');
            expect(controller.getSnapshot()!.intent).toEqual({
                layout: 'incremental',
                camera: { type: 'focus', id: 'u1' },
                expansions: [{ groupId: gid, anchorId: 'g', representativeId: gid, memberIds: ['u1', 'u2', 'u3'] }],
            });
        });

        it('reveals a drawn node without changing the view', () => {
            const controller = loaded();
            const before = controller.getSnapshot()!;

            controller.reveal('g');

            const snapshot = controller.getSnapshot()!;
            expect(snapshot.version).toBe(before.version + 1);
            expect(snapshot.view).toBe(before.view);
            expect(snapshot.intent).toEqual({
                layout: 'incremental',
                camera: { type: 'focus', id: 'g' },
                expansions: [],
            });
        });

        it('ignores reveal of unknown ids', () => {
            const controller = loaded();
            const listener = vi.fn();
            controller.subscribe(listener);

            controller.reveal('nope');

            expect(listener).not.toHaveBeenCalled();
        });
    });

    describe('focus', () => {
        it('expands the group of a focused hidden member', () => {
            const controller = loaded();

            controller.setFocus('u2');

            expect(visibleNodeIds(controller)).toContain('u2');
            expect(controller.getSnapshot()!.intent.layout).toBe('incremental');
        });

        it('expands the group of a focused hidden member edge', () => {
            const controller = loaded();

            controller.setFocus('e2');

            expect(visibleNodeIds(controller)).toContain('u2');
        });

        it('applies a focus set before the graph within the first snapshot', () => {
            const controller = new GraphProjectionController();
            controller.setFocus('u2');

            controller.setGraph(memberOfInput(), QUERY);

            expect(controller.getSnapshot()!.version).toBe(1);
            expect(visibleNodeIds(controller)).toContain('u2');
            expect(controller.getSnapshot()!.intent.layout).toBe('reload');
        });

        it('keeps the focused member visible across a new query load', () => {
            const controller = loaded();
            controller.setFocus('u2');

            controller.setGraph(memberOfInput(), 'query-b');

            expect(visibleNodeIds(controller)).toContain('u2');
        });

        it("keeps the focused member's group expanded on collapseAll", () => {
            const controller = loaded(twoGroupInput());
            controller.expandAll();
            controller.setFocus('u1');

            controller.collapseAll();

            expect(visibleNodeIds(controller)).toContain('u1');
            expect(controller.resolve(computerGroupId)).toMatchObject({ visible: true });
        });

        it("cannot collapse all when only the focused member's group is expanded", () => {
            const controller = loaded();
            controller.setFocus('u1');
            const listener = vi.fn();
            controller.subscribe(listener);

            expect(controller.canCollapseAll()).toBe(false);
            controller.collapseAll();
            expect(listener).not.toHaveBeenCalled();
        });

        it('publishes a snapshot that keeps the view when the focus changes without expanding', () => {
            const controller = loaded();
            controller.setFocus('u1');
            const { version, view } = controller.getSnapshot()!;

            controller.setFocus(null);

            expect(controller.getSnapshot()!.version).toBe(version + 1);
            expect(controller.getSnapshot()!.view).toBe(view);
            expect(controller.getSnapshot()!.intent).toEqual({
                layout: 'incremental',
                camera: { type: 'preserve' },
                expansions: [],
            });
            expect(controller.canCollapseAll()).toBe(true);
        });

        it('does not publish when the focus is set to the same item', () => {
            const controller = loaded();
            controller.setFocus('g');
            const listener = vi.fn();
            controller.subscribe(listener);

            controller.setFocus('g');

            expect(listener).not.toHaveBeenCalled();
        });

        it('ignores ids that match inherited property names', () => {
            const controller = loaded();

            expect(() => controller.activate('constructor')).not.toThrow();
            expect(() => controller.setFocus('toString')).not.toThrow();
            expect(controller.resolve('constructor')).toEqual({ type: 'unknown', id: 'constructor' });
            expect(controller.canCollapseAll()).toBe(false);
        });

        it('reports focus lost for a representative that was expanded or belongs to another graph', () => {
            const controller = loaded();

            controller.setFocus(gid);
            expect(controller.isFocusLost()).toBe(false);

            controller.expand(gid);
            expect(controller.isFocusLost()).toBe(true);

            controller.setFocus('collapsed:leaf:other:out:MemberOf:User');
            expect(controller.isFocusLost()).toBe(true);

            controller.setFocus('g');
            expect(controller.isFocusLost()).toBe(false);
            controller.setFocus(null);
            expect(controller.isFocusLost()).toBe(false);
        });
    });

    describe('getIntentSince', () => {
        it('merges intents since the applied version', () => {
            const controller = loaded(twoGroupInput());
            const loadVersion = controller.getSnapshot()!.version;
            controller.expand(gid);
            const firstExpandVersion = controller.getSnapshot()!.version;
            controller.expand(computerGroupId);

            expect(controller.getIntentSince(loadVersion)).toEqual({
                layout: 'incremental',
                camera: { type: 'preserve' },
                expansions: [
                    expect.objectContaining({ groupId: gid }),
                    expect.objectContaining({ groupId: computerGroupId }),
                ],
            });
            expect(controller.getIntentSince(firstExpandVersion).expansions).toEqual([
                expect.objectContaining({ groupId: computerGroupId }),
            ]);
        });

        it('promotes merged intents to the strongest layout and takes the latest camera request', () => {
            const controller = loaded(twoGroupInput());
            const loadVersion = controller.getSnapshot()!.version;
            controller.reveal('u1');
            controller.expand(computerGroupId);

            // An expand keeps the camera, so the earlier focus still stands.
            expect(controller.getIntentSince(loadVersion).camera).toEqual({ type: 'focus', id: 'u1' });

            controller.collapseAll();
            expect(controller.getIntentSince(loadVersion)).toEqual({
                layout: 'relayout',
                camera: { type: 'focus', id: 'u1' },
                expansions: [],
            });
        });

        it('returns the reload intent for an unknown applied version', () => {
            const controller = loaded();
            controller.expand(gid);

            expect(controller.getIntentSince(undefined)).toEqual({
                layout: 'reload',
                camera: { type: 'fit' },
                expansions: [],
            });
        });

        it('returns nothing to do when the latest version is applied', () => {
            const controller = loaded();

            expect(controller.getIntentSince(controller.getSnapshot()!.version)).toEqual({
                layout: 'incremental',
                camera: { type: 'preserve' },
                expansions: [],
            });
        });
    });

    describe('queries', () => {
        it('looks up groups and raw nodes', () => {
            const controller = loaded();

            expect(controller.resolve(gid)).toMatchObject({ type: 'group', group: { type: 'leafNodes' } });
            expect(controller.getNode('u1')?.label).toBe('U1@CORP');
            expect(controller.getNode(gid)).toBeUndefined();
            expect(controller.resolve('u1')).toMatchObject({ type: 'hiddenItem' });
            expect(new GraphProjectionController().resolve('u1')).toEqual({ type: 'unknown', id: 'u1' });
        });
    });

    describe('relationship groups', () => {
        const abEdgeId = createGroupEdgeId(AB_GROUP_ID);
        const incrementalInPlace = { layout: 'incremental', camera: { type: 'preserve' }, expansions: [] };
        /** Only relationship groups: a -> b has three edges, b -> a one. */
        const aggregatesOnlyInput = () => {
            const input = parallelEdgesInput();
            return testInput(
                [input.nodes.a, input.nodes.b],
                [input.edges.ab1, input.edges.ab2, input.edges.ab3, input.edges.ba1]
            );
        };

        it('collapses parallel relationships by default', () => {
            const controller = loaded(parallelEdgesInput());

            expect(controller.resolve(abEdgeId)).toMatchObject({ type: 'group', visible: true });
            expect(controller.resolve('ab1')).toMatchObject({ type: 'hiddenItem' });
        });

        it('expands an aggregate in place', () => {
            const controller = loaded(parallelEdgesInput());

            controller.activate(abEdgeId);

            expect(controller.getSnapshot()!.intent).toEqual(incrementalInPlace);
            expect(Object.keys(controller.getSnapshot()!.view.edges)).toEqual(
                expect.arrayContaining(['ab1', 'ab2', 'ab3'])
            );
        });

        it('expands all and collapses all in place when only aggregates change', () => {
            const controller = loaded(aggregatesOnlyInput());

            controller.expandAll();
            expect(controller.getSnapshot()!.intent).toEqual(incrementalInPlace);

            controller.collapseAll();
            expect(controller.getSnapshot()!.intent).toEqual(incrementalInPlace);
        });

        it('relayouts without moving the camera when node groups change along with aggregates', () => {
            const input = memberOfInput();
            const controller = loaded(
                testInput(
                    [...Object.values(input.nodes), testNode('h', 'Computer')],
                    [
                        ...Object.values(input.edges),
                        testEdge('x1', 'g', 'h', 'AdminTo'),
                        testEdge('x2', 'g', 'h', 'CanRDP'),
                    ]
                )
            );

            controller.expandAll();
            expect(controller.getSnapshot()!.intent).toEqual({
                layout: 'relayout',
                camera: { type: 'preserve' },
                expansions: [],
            });

            controller.collapseAll();
            expect(controller.getSnapshot()!.intent).toEqual({
                layout: 'relayout',
                camera: { type: 'preserve' },
                expansions: [],
            });
        });

        it('loses the focus on an aggregate once it expands', () => {
            const controller = loaded(parallelEdgesInput());
            controller.setFocus(abEdgeId);

            controller.activate(abEdgeId);

            expect(controller.isFocusLost()).toBe(true);
        });

        it('expands the aggregate of a focused relationship', () => {
            const controller = loaded(parallelEdgesInput());

            controller.setFocus('ab2');

            expect(controller.resolve('ab2')).toEqual({ type: 'item', id: 'ab2', itemType: 'edge' });
            expect(controller.getSnapshot()!.intent).toEqual(incrementalInPlace);
        });

        it('keeps an expanded aggregate expanded when the same query reloads', () => {
            const controller = loaded(parallelEdgesInput());
            controller.expand(AB_GROUP_ID);

            controller.setGraph(parallelEdgesInput(), QUERY);

            expect(controller.resolve('ab1')).toEqual({ type: 'item', id: 'ab1', itemType: 'edge' });
        });

        it('looks up input edges', () => {
            const controller = loaded(parallelEdgesInput());

            expect(controller.getEdge('ab1')?.kind).toBe('AdminTo');
            expect(controller.getEdge(abEdgeId)).toBeUndefined();
        });
    });
});
