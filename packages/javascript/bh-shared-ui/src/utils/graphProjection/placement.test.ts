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

import { placeExpansions, PlacementLayout, Point } from './placement';

interface PlacementCase {
    positions: Record<string, Point>;
    anchorId: string;
    representativeId: string;
    memberIds: string[];
    layout: PlacementLayout;
    spacing: number;
}

const placeOneGroup = ({ positions, anchorId, representativeId, memberIds, layout, spacing }: PlacementCase) => {
    const { memberPositions, displacedPositions } = placeExpansions(
        positions,
        [{ groupId: 'g', anchorId, representativeId, memberIds }],
        layout,
        spacing
    );

    return { memberPositions, displacedPositions };
};

const distance = (left: Point, right: Point) => Math.hypot(left.x - right.x, left.y - right.y);
const angle = (from: Point, to: Point) => Math.atan2(to.y - from.y, to.x - from.x);

describe('placeExpansions for one group (hierarchical)', () => {
    const input = (overrides: Partial<PlacementCase> = {}): PlacementCase => ({
        positions: {
            a: { x: 0, y: 0 },
            rep: { x: 500, y: 0 },
            n1: { x: 500, y: 150 },
            n2: { x: 500, y: -150 },
            n3: { x: 0, y: 150 },
        },
        anchorId: 'a',
        representativeId: 'rep',
        memberIds: ['m1', 'm2', 'm3'],
        layout: { family: 'hierarchical', rankAxis: 'x' },
        spacing: 100,
        ...overrides,
    });

    it('places members in the representative rank, centered on it', () => {
        expect(placeOneGroup(input()).memberPositions).toEqual({
            m1: { x: 500, y: -100 },
            m2: { x: 500, y: 0 },
            m3: { x: 500, y: 100 },
        });
    });

    it('shifts only same-rank nodes outward to make room', () => {
        expect(placeOneGroup(input()).displacedPositions).toEqual({
            n1: { x: 500, y: 250 },
            n2: { x: 500, y: -250 },
        });
    });

    it('places a single member on the representative and moves nothing', () => {
        expect(placeOneGroup(input({ memberIds: ['m1'] }))).toEqual({
            memberPositions: { m1: { x: 500, y: 0 } },
            displacedPositions: {},
        });
    });

    it('spreads along x when ranks progress along y', () => {
        const result = placeOneGroup(
            input({
                positions: { a: { x: 0, y: 0 }, rep: { x: 0, y: 500 }, n1: { x: 150, y: 500 } },
                layout: { family: 'hierarchical', rankAxis: 'y' },
            })
        );

        expect(result.memberPositions).toEqual({
            m1: { x: -100, y: 500 },
            m2: { x: 0, y: 500 },
            m3: { x: 100, y: 500 },
        });
        expect(result.displacedPositions).toEqual({ n1: { x: 250, y: 500 } });
    });
});

describe('placeExpansions for one group (hierarchical) with occupied destinations', () => {
    it('shifts a displaced node further when a node outside the rank sits at its destination', () => {
        const { displacedPositions } = placeOneGroup({
            positions: {
                a: { x: 0, y: 0 },
                rep: { x: 100, y: 0 },
                inRank: { x: 100, y: 60 },
                blocker: { x: 130, y: 110 },
            },
            anchorId: 'a',
            representativeId: 'rep',
            memberIds: ['m1', 'm2', 'm3'],
            layout: { family: 'hierarchical', rankAxis: 'x' },
            spacing: 50,
        });

        // `inRank` would shift by half the members' width to y=110, within one spacing of `blocker`.
        expect(Object.keys(displacedPositions)).toEqual(['inRank']);
        expect(displacedPositions.inRank).toEqual({ x: 100, y: 160 });
    });
});

describe('placeExpansions for one group (force)', () => {
    const anchor = { x: 0, y: 0 };

    it('places members on an arc around the anchor centered on the representative', () => {
        const { memberPositions } = placeOneGroup({
            positions: { a: anchor, rep: { x: 100, y: 0 } },
            anchorId: 'a',
            representativeId: 'rep',
            memberIds: ['m1', 'm2', 'm3'],
            layout: { family: 'force' },
            spacing: 50,
        });

        for (const position of Object.values(memberPositions)) expect(distance(position, anchor)).toBeCloseTo(100);
        expect(memberPositions.m2.x).toBeCloseTo(100);
        expect(memberPositions.m2.y).toBeCloseTo(0);
        expect(angle(anchor, memberPositions.m3) - angle(anchor, memberPositions.m2)).toBeCloseTo(0.5);
        expect(angle(anchor, memberPositions.m2) - angle(anchor, memberPositions.m1)).toBeCloseTo(0.5);
    });

    it('moves to the next ring when an arc is full', () => {
        const memberIds = ['m1', 'm2', 'm3', 'm4', 'm5', 'm6', 'm7', 'm8'];
        const { memberPositions } = placeOneGroup({
            positions: { a: anchor, rep: { x: 100, y: 0 } },
            anchorId: 'a',
            representativeId: 'rep',
            memberIds,
            layout: { family: 'force' },
            spacing: 100,
        });
        const radii = memberIds.map((memberId) => Math.round(distance(memberPositions[memberId], anchor)));

        expect(radii).toEqual([100, 100, 100, 100, 100, 100, 200, 200]);
    });

    it('pushes nodes that collide with members outward from the anchor', () => {
        const other = { x: 100, y: 10 };
        const { displacedPositions } = placeOneGroup({
            positions: { a: anchor, rep: { x: 100, y: 0 }, other, far: { x: -500, y: 0 } },
            anchorId: 'a',
            representativeId: 'rep',
            memberIds: ['m1', 'm2', 'm3'],
            layout: { family: 'force' },
            spacing: 50,
        });

        expect(Object.keys(displacedPositions)).toEqual(['other']);
        expect(distance(displacedPositions.other, anchor)).toBeCloseTo(150);
        expect(angle(anchor, displacedPositions.other)).toBeCloseTo(angle(anchor, other));
    });

    it('pushes nodes on the same ray to separate positions', () => {
        const { displacedPositions } = placeOneGroup({
            positions: { a: anchor, rep: { x: 100, y: 0 }, n1: { x: 100, y: 10 }, n2: { x: 110, y: 11 } },
            anchorId: 'a',
            representativeId: 'rep',
            memberIds: ['m1', 'm2', 'm3'],
            layout: { family: 'force' },
            spacing: 50,
        });

        expect(distance(displacedPositions.n1, displacedPositions.n2)).toBeGreaterThanOrEqual(50);
        expect(distance(displacedPositions.n1, anchor)).toBeCloseTo(150);
        expect(distance(displacedPositions.n2, anchor)).toBeCloseTo(200);
    });

    it('pushes a node past an existing node that sits where it would land', () => {
        const { displacedPositions } = placeOneGroup({
            positions: { a: anchor, rep: { x: 100, y: 0 }, other: { x: 100, y: 0 }, outer: { x: 150, y: 0 } },
            anchorId: 'a',
            representativeId: 'rep',
            memberIds: ['m1', 'm2', 'm3'],
            layout: { family: 'force' },
            spacing: 50,
        });

        expect(Object.keys(displacedPositions)).toEqual(['other']);
        expect(distance(displacedPositions.other, anchor)).toBeCloseTo(200);
    });
});

describe('placeExpansions', () => {
    const layout = { family: 'hierarchical', rankAxis: 'x' } as const;

    it('places several expansions, each seeing the previous placements', () => {
        const result = placeExpansions(
            { a: { x: 0, y: 0 }, r1: { x: 500, y: 0 }, r2: { x: 500, y: 300 }, n: { x: 500, y: -500 } },
            [
                { groupId: 'r1', anchorId: 'a', representativeId: 'r1', memberIds: ['m1', 'm2', 'm3'] },
                { groupId: 'r2', anchorId: 'a', representativeId: 'r2', memberIds: ['p1', 'p2', 'p3'] },
            ],
            layout,
            100
        );

        expect(result.memberPositions).toEqual({
            m1: { x: 500, y: -200 },
            m2: { x: 500, y: -100 },
            m3: { x: 500, y: 0 },
            // The first expansion pushed r2 (same rank, below r1) down by half its width, so p is centered at 400.
            p1: { x: 500, y: 300 },
            p2: { x: 500, y: 400 },
            p3: { x: 500, y: 500 },
        });
        expect(result.displacedPositions.r2).toEqual({ x: 500, y: 400 });
        expect(result.displacedPositions.n).toEqual({ x: 500, y: -700 });
        expect(result.displacedPositions.m1).toBeUndefined();
        // r1 is not drawn once its group expands, so the second expansion leaves it where it was.
        expect(result.displacedPositions.r1).toBeUndefined();
        expect(result.positions.m1).toEqual({ x: 500, y: -200 });
        expect(result.positions.a).toEqual({ x: 0, y: 0 });
    });

    it('returns the input positions unchanged for no expansions', () => {
        const positions = { a: { x: 1, y: 2 } };

        expect(placeExpansions(positions, [], layout, 100)).toEqual({
            positions,
            memberPositions: {},
            displacedPositions: {},
        });
    });
});
