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
    CollapsedEdgeInfo,
    CollapsedNodeInfo,
    diffViews,
    ProjectedGraph,
    ProjectionInput,
    REL_ID_PREFIX,
} from 'bh-shared-ui';
import { MultiDirectedGraph } from 'graphology';
import { random } from 'graphology-layout';
import { GraphData, GraphEdge, GraphNode } from 'js-client-library';
import uniqBy from 'lodash/uniqBy';
import {
    addGraphEdges,
    addGraphNodes,
    getEdgeKey,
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
export type ExploreGraphEdge = Omit<GraphEdge, 'id'> & {
    id: number | string;
    key?: string;
    collapsed?: CollapsedEdgeInfo;
};
export type ExploreGraphData = { nodes: Record<string, ExploreGraphNode>; edges: ExploreGraphEdge[] };
export type ExploreProjectedGraph = ProjectedGraph<GraphNode, GraphEdge>;

/**
 * The projection input for a query's graph data. Edges are identified by their graphology keys. Of several edges with
 * the same source, kind and target only the first is kept, as the chart draws only that one, so a group counts only
 * what it can draw.
 */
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
        uniqBy(data.edges, getEdgeKey).map((edge) => {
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
                  collapsed: {
                      groupId: edge.groupId,
                      count: edge.count,
                      labelStyle: edge.labelStyle,
                      memberKinds: edge.members.map((member) => member.kind),
                  },
              }
    );

    return { nodes, edges };
};

export type ExpansionGraphLayout = 'sequential' | 'standard';

/** Edges between the same two nodes are drawn as a set (curved apart), so they are added and removed as one. */
const getPairKey = (source: string, target: string) => [source, target].sort().join('\u0000');

/**
 * Bring the graph Sigma is rendering from the drawn view to the next one, in place so Sigma keeps its camera. When
 * the visible nodes change, the graph is laid out again. When only relationships change, the node pairs whose edges
 * changed are redrawn and nothing moves.
 */
export const applyViewChange = (
    graph: MultiDirectedGraph,
    drawnView: ExploreProjectedGraph,
    nextView: ExploreProjectedGraph,
    options: GraphOptions & { layout: ExpansionGraphLayout }
): void => {
    const themedOptions = { ...options, themedOptions: getThemedOptions(options.theme) };
    const data = projectedViewToGraphData(nextView);
    const diff = diffViews(drawnView, nextView);

    if (diff.addedNodeIds.length > 0 || diff.removedNodeIds.length > 0) {
        graph.clear();
        addGraphNodes(graph, data.nodes, themedOptions);
        addGraphEdges(graph, data.edges, themedOptions);
        random.assign(graph, { scale: 1000 });
        if (options.layout === 'sequential') sequentialLayout(graph);
        else standardLayout(graph);
        return;
    }

    // Every node pair that gains or loses an edge is redrawn whole, so its edges are curved apart again.
    const changedPairKeys = new Set<string>();
    for (const edgeId of diff.removedEdgeIds) {
        if (graph.hasEdge(edgeId)) changedPairKeys.add(getPairKey(graph.source(edgeId), graph.target(edgeId)));
    }
    const addedEdgeIds = new Set(diff.addedEdgeIds);
    for (const edge of data.edges) {
        if (edge.key !== undefined && addedEdgeIds.has(edge.key)) {
            changedPairKeys.add(getPairKey(edge.source, edge.target));
        }
    }

    graph
        .filterEdges((_edgeId, _attributes, source, target) => changedPairKeys.has(getPairKey(source, target)))
        .forEach((edgeId) => graph.dropEdge(edgeId));
    addGraphEdges(
        graph,
        data.edges.filter((edge) => changedPairKeys.has(getPairKey(edge.source, edge.target))),
        themedOptions
    );
};
