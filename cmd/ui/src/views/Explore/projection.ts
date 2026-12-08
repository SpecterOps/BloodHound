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
    CollapsedNodeInfo,
    diffViews,
    placeExpansions,
    PlacementLayout,
    Point,
    ProjectedGraph,
    ProjectionInput,
    ProjectionIntent,
    REL_ID_PREFIX,
} from 'bh-shared-ui';
import { MultiDirectedGraph } from 'graphology';
import { random } from 'graphology-layout';
import { GraphData, GraphEdge, GraphNode } from 'js-client-library';
import {
    addGraphEdges,
    addGraphNodes,
    getThemedOptions,
    GraphOptions,
    sequentialLayout,
    standardLayout,
} from './utils';

export type ExploreGraphNode = GraphNode & { collapsed?: CollapsedNodeInfo };
/**
 * `key` is the graphology edge key, which is also the edge's id in the projection; it defaults to `rel_<id>`. Group
 * edges have string ids; raw API edges have numeric ids.
 */
export type ExploreGraphEdge = Omit<GraphEdge, 'id'> & { id: number | string; key?: string };
export type ExploreGraphData = { nodes: Record<string, ExploreGraphNode>; edges: ExploreGraphEdge[] };
export type ExploreProjectedGraph = ProjectedGraph<GraphNode, GraphEdge>;

/** The projection input for a query's graph data. Edges are identified by their graphology keys. */
export const graphDataToProjectionInput = (data: GraphData): ProjectionInput<GraphNode, GraphEdge> => ({
    nodes: Object.fromEntries(
        Object.entries(data.nodes).map(([id, node]) => [
            id,
            {
                id,
                kind: node.kind,
                kinds: node.kinds ?? [],
                label: node.label,
                objectId: node.objectId,
                isTierZero: node.isTierZero,
                isOwnedObject: node.isOwnedObject,
                item: node,
            },
        ])
    ),
    edges: Object.fromEntries(
        data.edges.map((edge) => {
            const id = `${REL_ID_PREFIX}${edge.id}`;
            return [
                id,
                { id, source: edge.source, target: edge.target, kind: edge.kind, label: edge.label, item: edge },
            ];
        })
    ),
});

/** Sigma graph data for a projected view: raw objects for raw items, built objects for collapsed groups. */
export const projectedViewToGraphData = (view: ExploreProjectedGraph): ExploreGraphData => {
    const nodes: Record<string, ExploreGraphNode> = {};

    for (const [id, node] of Object.entries(view.nodes)) {
        nodes[id] =
            node.type === 'node'
                ? node.node.item
                : {
                      label: node.label,
                      kind: node.kind,
                      kinds: node.kinds,
                      objectId: '',
                      lastSeen: '',
                      isTierZero: node.isTierZero,
                      isOwnedObject: node.isOwnedObject,
                      collapsed: { groupId: node.groupId, count: node.count, countLabel: node.countLabel },
                  };
    }

    const edges: ExploreGraphEdge[] = Object.values(view.edges).map((edge) =>
        edge.type === 'edge'
            ? { ...edge.edge.item, key: edge.id }
            : {
                  id: edge.id,
                  key: edge.id,
                  source: edge.source,
                  target: edge.target,
                  label: edge.label,
                  kind: edge.kind,
                  lastSeen: '',
              }
    );

    return { nodes, edges };
};

/** Distance between expanded members; dagre's nodesep (140) plus the default node size (25). */
export const CE_EXPANSION_SPACING = 165;

export type ExpansionGraphLayout = 'sequential' | 'standard';

const getPlacementLayout = (layout: ExpansionGraphLayout): PlacementLayout =>
    layout === 'sequential' ? { family: 'hierarchical', rankAxis: 'x' } : { family: 'force' };

const getPositions = (graph: MultiDirectedGraph): Record<string, Point> => {
    const positions: Record<string, Point> = {};
    graph.forEachNode((nodeId, attributes) => {
        positions[nodeId] = { x: attributes.x, y: attributes.y };
    });
    return positions;
};

const pickNodes = (nodes: Record<string, ExploreGraphNode>, nodeIds: string[]) =>
    Object.fromEntries(nodeIds.filter((nodeId) => nodes[nodeId]).map((nodeId) => [nodeId, nodes[nodeId]]));

/**
 * Bring the graph Sigma is rendering from the drawn view to the next one, in place so Sigma keeps its camera.
 * `incremental`: drop and add the difference, placing expanded members where their group was drawn.
 * `relayout`: replace the contents and run the current layout. `reload` needs a new graph and is rejected.
 */
export const applyProjectionChanges = (
    graph: MultiDirectedGraph,
    drawnView: ExploreProjectedGraph,
    nextView: ExploreProjectedGraph,
    intent: ProjectionIntent,
    options: GraphOptions & { layout: ExpansionGraphLayout }
): void => {
    if (intent.layout === 'reload') throw new Error('Reload intents require building a new graph');

    const themedOptions = { ...options, themedOptions: getThemedOptions(options.theme) };
    const data = projectedViewToGraphData(nextView);

    if (intent.layout === 'relayout') {
        graph.clear();
        addGraphNodes(graph, data.nodes, themedOptions);
        addGraphEdges(graph, data.edges, themedOptions);
        random.assign(graph, { scale: 1000 });
        if (options.layout === 'sequential') sequentialLayout(graph);
        else standardLayout(graph);
        return;
    }

    const diff = diffViews(drawnView, nextView);
    const { memberPositions, displacedPositions } = placeExpansions(
        getPositions(graph),
        intent.expansions,
        getPlacementLayout(options.layout),
        CE_EXPANSION_SPACING
    );

    for (const [nodeId, position] of Object.entries(displacedPositions)) {
        if (graph.hasNode(nodeId)) graph.mergeNodeAttributes(nodeId, position);
    }
    for (const edgeId of diff.removedEdgeIds) {
        if (graph.hasEdge(edgeId)) graph.dropEdge(edgeId);
    }
    for (const nodeId of diff.removedNodeIds) {
        if (graph.hasNode(nodeId)) graph.dropNode(nodeId);
    }

    addGraphNodes(graph, pickNodes(data.nodes, diff.addedNodeIds), themedOptions, memberPositions);

    const addedEdgeIds = new Set(diff.addedEdgeIds);
    addGraphEdges(
        graph,
        data.edges.filter((edge) => edge.key !== undefined && addedEdgeIds.has(edge.key)),
        themedOptions
    );
};
