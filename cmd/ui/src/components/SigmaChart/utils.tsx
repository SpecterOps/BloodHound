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

import AbstractGraph, { Attributes } from 'graphology-types';
import type Sigma from 'sigma';
import type { Coordinates, EdgeDisplayData } from 'sigma/types';
import { getControlPointsFromGroupSize } from 'src/rendering/programs/edge.self';
import { bezier } from 'src/rendering/utils/bezier';

// Number of straight segments used to approximate a curve when measuring distance to it.
const CURVE_HIT_SEGMENTS = 24;
// Smallest pick distance in viewport pixels, so thin edges stay clickable.
const MIN_EDGE_HIT_RADIUS_PX = 4;

const distanceToSegmentSquared = (point: Coordinates, start: Coordinates, end: Coordinates) => {
    const dx = end.x - start.x;
    const dy = end.y - start.y;
    const lengthSquared = dx * dx + dy * dy;
    if (!lengthSquared) return bezier.getDistanceSquared(point, start);

    const position = ((point.x - start.x) * dx + (point.y - start.y) * dy) / lengthSquared;
    const t = Math.max(0, Math.min(1, position));
    return bezier.getDistanceSquared(point, { x: start.x + t * dx, y: start.y + t * dy });
};

const distanceToCurveSquared = (point: Coordinates, evaluate: (t: number) => Coordinates) => {
    let distance = Infinity;
    let start = evaluate(0);
    for (let index = 1; index <= CURVE_HIT_SEGMENTS; index++) {
        const end = evaluate(index / CURVE_HIT_SEGMENTS);
        distance = Math.min(distance, distanceToSegmentSquared(point, start, end));
        start = end;
    }
    return distance;
};

type RenderedEdge = EdgeDisplayData & { framedGraphNodeRadius?: number; controlInViewport?: Coordinates };

// Sigma 2's built-in picker tests straight lines; use the rendered control points for our curves and self-loops.
export const findEdgeAtPosition = (
    sigma: Pick<
        Sigma,
        'getGraph' | 'getEdgeDisplayData' | 'getNodeDisplayData' | 'framedGraphToViewport' | 'scaleSize'
    >,
    point: Coordinates
) => {
    let closest: { id: string; kind: string; distance: number } | undefined;
    sigma.getGraph().forEachEdge((id, attributes, sourceId, targetId) => {
        const edge = sigma.getEdgeDisplayData(id) as RenderedEdge | undefined;
        const source = sigma.getNodeDisplayData(sourceId);
        const target = sigma.getNodeDisplayData(targetId);
        if (!edge || !source || !target || edge.hidden || source.hidden || target.hidden) return;

        const start = sigma.framedGraphToViewport(source);
        const end = sigma.framedGraphToViewport(target);
        const { controlInViewport } = edge;
        let distance: number;
        if (edge.type === 'self' && edge.framedGraphNodeRadius) {
            const { control2, control3 } = getControlPointsFromGroupSize(
                attributes.groupPosition,
                edge.framedGraphNodeRadius * 3,
                source,
                true,
                true
            );
            const firstControl = sigma.framedGraphToViewport(control2);
            const secondControl = sigma.framedGraphToViewport(control3);
            distance = distanceToCurveSquared(point, (t) =>
                bezier.getCoordinatesAlongCubicBezier(start, firstControl, secondControl, end, t)
            );
        } else if (edge.type === 'curved' && controlInViewport) {
            distance = distanceToCurveSquared(point, (t) =>
                bezier.getCoordinatesAlongQuadraticBezier(start, end, controlInViewport, t)
            );
        } else {
            distance = distanceToSegmentSquared(point, start, end);
        }

        const hitRadius = Math.max(MIN_EDGE_HIT_RADIUS_PX, sigma.scaleSize(edge.size));
        if (distance <= hitRadius ** 2 && (!closest || distance <= closest.distance)) {
            closest = { id, kind: attributes.kind, distance };
        }
    });
    return closest;
};

export const getIsHighlightedItemInGraph = (
    graph: AbstractGraph<Attributes, Attributes, Attributes>,
    highlightedItem: string | null
) => {
    if (!highlightedItem) return;
    return graph.hasNode(highlightedItem) || graph.hasEdge(highlightedItem);
};

// Compute which nodes and edges should remain fully visible when an item is selected.
// Nodes: two independent directional BFS passes from the selected node —
//   outbound (follows edges pointing away) and inbound (follows edges pointing toward).
//   This highlights the whole directed path in both directions without mixing traversal directions.
// Edges: all edges directly connected to above nodes.

export const getFullPathHighlightedEntities = (
    graph: AbstractGraph<Attributes, Attributes, Attributes>,
    highlightedItem: string | null
) => {
    const highlightedNodeIds = new Set<string>();
    const highlightedEdgeIds = new Set<string>();

    if (highlightedItem) {
        if (graph.hasNode(highlightedItem)) {
            highlightedNodeIds.add(highlightedItem);

            // Outbound BFS: follow edges pointing away (source → target).
            const outboundQueue: string[] = [highlightedItem];
            while (outboundQueue.length > 0) {
                const current = outboundQueue.shift()!;
                graph.outEdges(current).forEach((edge) => {
                    highlightedEdgeIds.add(edge);
                    const neighbor = graph.target(edge);
                    if (!highlightedNodeIds.has(neighbor)) {
                        highlightedNodeIds.add(neighbor);
                        outboundQueue.push(neighbor);
                    }
                });
            }

            // Inbound BFS: follow edges pointing toward (target → source).
            // Uses its own visited set so outbound discoveries don't cause early stops.
            const inboundVisited = new Set<string>([highlightedItem]);
            const inboundQueue: string[] = [highlightedItem];
            while (inboundQueue.length > 0) {
                const current = inboundQueue.shift()!;
                graph.inEdges(current).forEach((edge) => {
                    highlightedEdgeIds.add(edge);
                    const neighbor = graph.source(edge);
                    if (!inboundVisited.has(neighbor)) {
                        inboundVisited.add(neighbor);
                        highlightedNodeIds.add(neighbor);
                        inboundQueue.push(neighbor);
                    }
                });
            }
        } else if (graph.hasEdge(highlightedItem)) {
            highlightedEdgeIds.add(highlightedItem);
            graph.extremities(highlightedItem).forEach((directNodes) => highlightedNodeIds.add(directNodes));
        }
    }

    return { highlightedNodeIds, highlightedEdgeIds };
};
