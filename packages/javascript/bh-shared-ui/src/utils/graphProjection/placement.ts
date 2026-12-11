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

import { ExpansionPlacement } from './types';

export interface Point {
    x: number;
    y: number;
}

/** `rankAxis` is the axis ranks progress along; nodes in one rank share that coordinate. */
export type PlacementLayout = { family: 'hierarchical'; rankAxis: 'x' | 'y' } | { family: 'force' };

interface PlacementInput {
    positions: Record<string, Point>;
    anchorId: string;
    representativeId: string;
    memberIds: string[];
    layout: PlacementLayout;
    spacing: number;
}

interface PlacementResult {
    memberPositions: Record<string, Point>;
    displacedPositions: Record<string, Point>;
}

const ORIGIN: Point = { x: 0, y: 0 };

/**
 * Move each displaced node to the first free spot along its own path, where `destination(nodeId, step)` is the spot
 * `step` places past its first choice. A spot is free when nothing in `occupied` (members, nodes that stay, nodes
 * already moved) is within `spacing` of it, so a node keeps its first choice whenever that is free.
 */
const settleDisplacedNodes = (
    displacedIds: string[],
    occupied: Point[],
    spacing: number,
    destination: (nodeId: string, step: number) => Point
): Record<string, Point> => {
    const settled: Record<string, Point> = {};
    const isTaken = (point: Point) =>
        occupied.some((other) => Math.hypot(other.x - point.x, other.y - point.y) < spacing);

    for (const nodeId of displacedIds) {
        let step = 0;
        while (isTaken(destination(nodeId, step))) step += 1;

        settled[nodeId] = destination(nodeId, step);
        occupied.push(settled[nodeId]);
    }

    return settled;
};

/** Where everything that is not moving sits: the members and every node except the representative and `movingIds`. */
const getOccupiedPositions = (
    positions: Record<string, Point>,
    memberPositions: Record<string, Point>,
    representativeId: string,
    movingIds: ReadonlySet<string>
): Point[] => [
    ...Object.values(memberPositions),
    ...Object.entries(positions)
        .filter(([nodeId]) => nodeId !== representativeId && !movingIds.has(nodeId))
        .map(([, position]) => position),
];

const placeHierarchical = (input: PlacementInput, representative: Point, rankAxis: 'x' | 'y'): PlacementResult => {
    const { positions, anchorId, representativeId, memberIds, spacing } = input;
    const spreadAxis = rankAxis === 'x' ? 'y' : 'x';
    const center = (memberIds.length - 1) / 2;
    const halfWidth = center * spacing;
    const memberPositions: Record<string, Point> = {};

    memberIds.forEach((memberId, index) => {
        memberPositions[memberId] = {
            ...representative,
            [spreadAxis]: representative[spreadAxis] + (index - center) * spacing,
        };
    });

    if (halfWidth === 0) return { memberPositions, displacedPositions: {} };

    const displacedIds = Object.keys(positions).filter(
        (nodeId) =>
            nodeId !== anchorId &&
            nodeId !== representativeId &&
            Math.abs(positions[nodeId][rankAxis] - representative[rankAxis]) < spacing / 2
    );
    const occupied = getOccupiedPositions(positions, memberPositions, representativeId, new Set(displacedIds));
    const displacedPositions = settleDisplacedNodes(displacedIds, occupied, spacing, (nodeId, step) => {
        const position = positions[nodeId];
        const direction = position[spreadAxis] > representative[spreadAxis] ? 1 : -1;
        return { ...position, [spreadAxis]: position[spreadAxis] + direction * (halfWidth + step * spacing) };
    });

    return { memberPositions, displacedPositions };
};

const placeForce = (input: PlacementInput, representative: Point): PlacementResult => {
    const { positions, anchorId, representativeId, memberIds, spacing } = input;
    const anchor = positions[anchorId] ?? ORIGIN;
    const representativeDistance = Math.hypot(representative.x - anchor.x, representative.y - anchor.y);
    const baseRadius = representativeDistance > 0 ? representativeDistance : spacing;
    const centerAngle = Math.atan2(representative.y - anchor.y, representative.x - anchor.x);
    const memberPositions: Record<string, Point> = {};

    let placed = 0;
    let ring = 0;
    let outermostRadius = baseRadius;

    while (placed < memberIds.length) {
        const radius = baseRadius + ring * spacing;
        const capacity = Math.max(1, Math.floor((2 * Math.PI * radius) / spacing));
        const ringMemberIds = memberIds.slice(placed, placed + capacity);
        const angleStep = spacing / radius;
        const center = (ringMemberIds.length - 1) / 2;

        ringMemberIds.forEach((memberId, index) => {
            const memberAngle = centerAngle + (index - center) * angleStep;
            memberPositions[memberId] = {
                x: anchor.x + radius * Math.cos(memberAngle),
                y: anchor.y + radius * Math.sin(memberAngle),
            };
        });

        outermostRadius = radius;
        placed += ringMemberIds.length;
        ring += 1;
    }

    const members = Object.values(memberPositions);
    const displacedIds = Object.keys(positions).filter(
        (nodeId) =>
            nodeId !== anchorId &&
            nodeId !== representativeId &&
            members.some(
                (member) => Math.hypot(member.x - positions[nodeId].x, member.y - positions[nodeId].y) < spacing
            )
    );
    const occupied = getOccupiedPositions(positions, memberPositions, representativeId, new Set(displacedIds));
    const displacedPositions = settleDisplacedNodes(displacedIds, occupied, spacing, (nodeId, step) => {
        const position = positions[nodeId];
        const nodeAngle = Math.atan2(position.y - anchor.y, position.x - anchor.x);
        const pushedRadius = outermostRadius + (step + 1) * spacing;
        return { x: anchor.x + pushedRadius * Math.cos(nodeAngle), y: anchor.y + pushedRadius * Math.sin(nodeAngle) };
    });

    return { memberPositions, displacedPositions };
};

/**
 * Decide where the members of an expanded group go, and which existing nodes move to make room, so that the rest of
 * the graph stays where it is. Hierarchical layouts expand within the representative's rank; force layouts expand
 * on an arc around the common neighbor.
 */
const planExpansionPlacement = (input: PlacementInput): PlacementResult => {
    const { positions, anchorId, representativeId, layout, spacing } = input;
    const anchor = positions[anchorId] ?? ORIGIN;
    const representative = positions[representativeId] ?? { x: anchor.x + spacing, y: anchor.y };

    return layout.family === 'hierarchical'
        ? placeHierarchical(input, representative, layout.rankAxis)
        : placeForce(input, representative);
};

export interface ExpansionsPlacementResult {
    /** The input positions with every member placed and every displaced node moved. */
    positions: Record<string, Point>;
    /** Final positions of the expanded members. */
    memberPositions: Record<string, Point>;
    /** Final positions of existing nodes that moved to make room. */
    displacedPositions: Record<string, Point>;
}

/** Place the members of several expanded groups in order; each placement sees the ones before it. */
export const placeExpansions = (
    positions: Record<string, Point>,
    expansions: ExpansionPlacement[],
    layout: PlacementLayout,
    spacing: number
): ExpansionsPlacementResult => {
    const placed: Record<string, Point> = { ...positions };
    const memberIds = new Set<string>();
    const movedIds = new Set<string>();
    const expandedRepresentativeIds = new Set<string>();

    for (const expansion of expansions) {
        // A representative is not drawn once its group expands, so later expansions neither move it nor avoid it.
        const drawnPositions = Object.fromEntries(
            Object.entries(placed).filter(([nodeId]) => !expandedRepresentativeIds.has(nodeId))
        );
        const { memberPositions, displacedPositions } = planExpansionPlacement({
            positions: drawnPositions,
            anchorId: expansion.anchorId,
            representativeId: expansion.representativeId,
            memberIds: expansion.memberIds,
            layout,
            spacing,
        });

        Object.assign(placed, displacedPositions, memberPositions);
        Object.keys(memberPositions).forEach((memberId) => memberIds.add(memberId));
        Object.keys(displacedPositions).forEach((nodeId) => movedIds.add(nodeId));
        expandedRepresentativeIds.add(expansion.representativeId);
    }

    const pick = (ids: Iterable<string>) => Object.fromEntries([...ids].map((id) => [id, placed[id]]));

    return {
        positions: expansions.length === 0 ? positions : placed,
        memberPositions: pick(memberIds),
        displacedPositions: pick([...movedIds].filter((nodeId) => !memberIds.has(nodeId))),
    };
};
