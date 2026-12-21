// Copyright 2025 Specter Ops, Inc.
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

import { useRegisterEvents, useSetSettings, useSigma } from '@react-sigma/core';
import { useTheme } from 'bh-shared-ui';
import type { Attributes } from 'graphology-types';
import { forwardRef, useCallback, useEffect, useImperativeHandle, useLayoutEffect, useMemo, useState } from 'react';
import type { SigmaNodeEventPayload } from 'sigma/sigma';
import type { Coordinates } from 'sigma/types';
import {
    DRAG_THRESHOLD,
    MOUSE_BUTTON_PRIMARY,
    getDistanceBetween,
    getEdgeSourceAndTargetDisplayData,
    getNodeOffset,
    graphToFramedGraph,
    resetCamera,
} from 'src/ducks/graph/utils';
import { getEdgeLabelRenderer } from 'src/rendering/programs/edge-label';
import { bezier } from 'src/rendering/utils/bezier';
import { blendHexColors, getNodeRadius } from 'src/rendering/utils/utils';
import { useAppSelector } from 'src/store';
import { preventAllDefaults } from 'src/utils';
import { sequentialLayout, standardLayout } from 'src/views/Explore/utils';
import { getFullPathHighlightedEntities, getIsHighlightedItemInGraph } from './utils';

interface SigmaChartRef {
    resetCamera: () => void;
    zoomTo: (id: string) => void;
    /** With `unlessInView`, the camera stays if every node is already inside the frame the fit would give it. */
    fitToNodes: (ids: string[], options?: { unlessInView?: boolean }) => void;
    runSequentialLayout: () => void;
    runStandardLayout: () => void;
}

interface GraphEventProps {
    highlightedItem: string | null;
    onClickNode?: (id: string) => void;
    onDoubleClickNode?: (id: string) => void;
    onClickStage?: () => void;
    onRightClickNode?: (event: SigmaNodeEventPayload) => void;
    showNodeLabels?: boolean;
    showEdgeLabels?: boolean;
    /** Increments when the graph is mutated in place, so memoized graph reads recompute. */
    graphVersion?: number;
}

/** Meta info about the currently dragged node */
type DragMetadata = {
    /**
     * If node has been dragged outside of threshold, then click is cancelled
     * so node is not selected.
     */
    cancelNextClick: boolean;

    /** Id of the dragged graph node. */
    id: string | null;

    /**
     * Vector from node's center to cusor position at mouse down. Used to
     * prevent the node from jumping to the cursor at drag start.
     */
    offset: Coordinates | null;

    /** Node's original position, for determining how far it's been dragged. */
    origin: Coordinates | null;
};

const DEFAULT_DRAGGED_META = {
    id: null,
    cancelNextClick: false,
    offset: null,
    origin: null,
};

export const GraphEvents = forwardRef(function GraphEvents(
    {
        highlightedItem,
        onClickNode,
        onDoubleClickNode,
        onClickStage,
        onRightClickNode,
        showNodeLabels = true,
        showEdgeLabels = true,
        graphVersion = 0,
    }: GraphEventProps,
    ref
) {
    const exploreLayout = useAppSelector((state) => state.global.view.exploreLayout);
    const darkMode = useAppSelector((state) => state.global.view.darkMode);
    const theme = useTheme();
    const isExploreGraphHighlight = useAppSelector((state) => state.global.view.isExploreGraphHighlight);
    const isExploreGraphLabelClip = useAppSelector((state) => state.global.view.isExploreGraphLabelClip);

    const sigma = useSigma();
    const graph = sigma.getGraph();

    const registerEvents = useRegisterEvents();
    const setSettings = useSetSettings();

    const [draggedMeta, setDraggedMeta] = useState<DragMetadata>(DEFAULT_DRAGGED_META);
    // A double-click can remove the node its first click started dragging (expanding a collapsed group), and the drag
    // is only cleared after a timeout, so the node may already be gone.
    const draggedNode = draggedMeta.id && graph.hasNode(draggedMeta.id) && graph.getNodeAttributes(draggedMeta.id);

    const sigmaChartRef = ref as React.MutableRefObject<SigmaChartRef | null>;

    useImperativeHandle(sigmaChartRef, () => {
        return {
            zoomTo: (id: string) => {
                const node = sigma.getNodeDisplayData(id);

                if (node) {
                    sigma.getCamera().animate(
                        {
                            x: node?.x,
                            y: node?.y,
                            ratio: 1,
                        },
                        {
                            easing: 'quadraticOut',
                        },
                        () => {
                            sigma.scheduleRefresh();
                        }
                    );
                }
            },
            resetCamera: () => {
                resetCamera(sigma);
            },
            // Frame a set of nodes, leaving room for their labels. Sigma 2 has no fit-to-nodes of its own.
            fitToNodes: (ids, options) => {
                sigma.refresh();
                const points = ids
                    .filter((id) => graph.hasNode(id))
                    .map((id) =>
                        sigma.graphToViewport({
                            x: graph.getNodeAttribute(id, 'x'),
                            y: graph.getNodeAttribute(id, 'y'),
                        })
                    );
                if (points.length === 0) return;

                // Screen pixels kept clear around the node centres: labels are drawn below nodes, centred on them, and
                // keep roughly the same pixel size whatever the zoom.
                const [paddingX, paddingTop, paddingBottom] = [120, 50, 100];
                const xs = points.map((point) => point.x);
                const ys = points.map((point) => point.y);
                const [minX, maxX, minY, maxY] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)];
                const { width, height } = sigma.getDimensions();
                const inView =
                    minX >= paddingX &&
                    maxX <= width - paddingX &&
                    minY >= paddingTop &&
                    maxY <= height - paddingBottom;
                if (options?.unlessInView && inView) return;

                const zoomIn = Math.min(
                    (width - 2 * paddingX) / Math.max(maxX - minX, 1),
                    (height - paddingTop - paddingBottom) / Math.max(maxY - minY, 1),
                    3
                );
                // A canvas no bigger than the padding has no room to frame the nodes in, so the camera stays.
                if (zoomIn <= 0) return;

                // Shift the centre down so the extra room below the nodes (for labels) is inside the frame.
                const center = sigma.viewportToFramedGraph({
                    x: (minX + maxX) / 2,
                    y: (minY + maxY) / 2 + (paddingBottom - paddingTop) / 2 / zoomIn,
                });
                const camera = sigma.getCamera();

                camera.animate({ x: center.x, y: center.y, ratio: camera.ratio / zoomIn }, { duration: 300 }, () =>
                    sigma.scheduleRefresh()
                );
            },

            runSequentialLayout: () => {
                sequentialLayout(graph);
                resetCamera(sigma);
            },
            runStandardLayout: () => {
                standardLayout(graph);
                resetCamera(sigma);
            },
        };
    }, [sigma, graph]);

    const sigmaContainer = document.getElementById('sigma-container');
    const { getControlAtMidpoint, getLineLength, calculateCurveHeight } = bezier;

    const curvedEdgeReducer = useCallback(
        (edge: string, data: Attributes, newData: Attributes) => {
            // We calculate control points for all curved edges here and pass those along as edge attributes in both viewport and framed graph
            // coordinates. We can then use those control points in our edge, edge label, and edge arrow programs.
            // Endpoints come from the graph rather than the edge key: keys are `rel_<id>`, which carries no source or target.
            const [source, target] = graph.extremities(edge);
            const nodeDisplayData = getEdgeSourceAndTargetDisplayData(source, target, sigma);
            if (nodeDisplayData !== null) {
                const sourceCoordinates = { x: nodeDisplayData.source.x, y: nodeDisplayData.source.y };
                const targetCoordinates = { x: nodeDisplayData.target.x, y: nodeDisplayData.target.y };

                const height = calculateCurveHeight(data.groupSize, data.groupPosition, data.direction);
                const control = getControlAtMidpoint(height, sourceCoordinates, targetCoordinates);

                newData.control = control;
                newData.controlInViewport = sigma.framedGraphToViewport(control);
            }
        },
        [sigma, graph, calculateCurveHeight, getControlAtMidpoint]
    );

    const selfEdgeReducer = useCallback(
        (edge: string, newData: Attributes) => {
            const [source, target] = graph.extremities(edge);
            const nodeDisplayData = getEdgeSourceAndTargetDisplayData(source, target, sigma);
            if (nodeDisplayData !== null) {
                const nodeRadius = getNodeRadius(false, newData.inverseSqrtZoomRatio, nodeDisplayData.source.size);

                const framedGraphNodeRadius = getLineLength(
                    graphToFramedGraph(sigma, { x: 0, y: 0 }),
                    graphToFramedGraph(sigma, { x: nodeRadius, y: nodeRadius })
                );

                newData.framedGraphNodeRadius = framedGraphNodeRadius;
            }
        },
        [sigma, graph, getLineLength]
    );

    useEffect(() => {
        registerEvents({
            enterNode: () => {
                if (sigmaContainer) sigmaContainer.style.cursor = 'grab';
            },
            leaveNode: () => {
                if (sigmaContainer) sigmaContainer.style.cursor = 'default';
            },
            downNode: (event) => {
                if (event.event.original.button === MOUSE_BUTTON_PRIMARY) {
                    const node = graph.getNodeAttributes(event.node);
                    setDraggedMeta({
                        cancelNextClick: false,
                        id: event.node,
                        offset: getNodeOffset(node, sigma.viewportToGraph(event.event)),
                        origin: { x: node.x, y: node.y },
                    });
                }
            },
            mouseup: () => {
                if (draggedNode) {
                    // Timeout prevents state update race conditions between this an mousemovebody.
                    setTimeout(() => setDraggedMeta(DEFAULT_DRAGGED_META), 10);
                }
            },
            mousemovebody: (event) => {
                if (draggedNode && draggedMeta.offset) {
                    // Get new position of node
                    const position = sigma.viewportToGraph(event);

                    // Prevent Sigma from moving camera
                    preventAllDefaults(event);

                    // DRAG_THRESHOLD
                    const newPosition = {
                        x: position.x - draggedMeta.offset.x,
                        y: position.y - draggedMeta.offset.y,
                    };

                    // Determine if node has been dragged past click-cancel threshold
                    if (!draggedMeta.cancelNextClick && draggedMeta.origin) {
                        const dragDistance = getDistanceBetween(draggedMeta.origin, newPosition);
                        if (dragDistance > DRAG_THRESHOLD) {
                            setDraggedMeta({ ...draggedMeta, cancelNextClick: true });
                        }
                    }

                    graph.setNodeAttribute(draggedMeta.id, 'x', newPosition.x);
                    graph.setNodeAttribute(draggedMeta.id, 'y', newPosition.y);
                }
            },
            doubleClickNode: (event) => {
                // Prevent zoom when node is double clicked
                preventAllDefaults(event);
                setDraggedMeta(DEFAULT_DRAGGED_META);
                onDoubleClickNode?.(event.node);
            },
            doubleClick: (event) => {
                // Prevent zoom when graph is double clicked
                preventAllDefaults(event);
            },
            clickNode: (event) => {
                if (draggedMeta.cancelNextClick) {
                    // Click handler is skipped, canceling the click. State is unset
                    setDraggedMeta({ ...draggedMeta, cancelNextClick: false });
                } else {
                    onClickNode?.(event.node);
                }
            },
            rightClickNode: (event) => {
                preventAllDefaults(event);
                onRightClickNode?.(event);
            },
            // Reducers must run again on camera state update to position edge labels correctly
            // Despite the name, this event only triggers on camera update, not any Sigma update
            updated: () => sigma.refresh(),
            clickStage: () => onClickStage?.(),
        });
    }, [
        draggedMeta,
        draggedMeta.id,
        draggedMeta.offset,
        draggedNode,
        graph,
        onClickNode,
        onDoubleClickNode,
        onClickStage,
        onRightClickNode,
        registerEvents,
        sigma,
        sigmaContainer,
    ]);

    // The graph is mutated in place (group expand/collapse), so memoized reads depend on this wrapper, which changes
    // with `graphVersion`. A bare `graphVersion` dependency is rejected by the linter because the memo bodies don't
    // read it.
    const versionedGraph = useMemo(() => ({ graph, version: graphVersion }), [graph, graphVersion]);

    const isHighlightedItemInGraph = useMemo(
        () => getIsHighlightedItemInGraph(versionedGraph.graph, highlightedItem),
        [versionedGraph, highlightedItem]
    );

    const { highlightedNodeIds, highlightedEdgeIds } = useMemo(
        () => getFullPathHighlightedEntities(versionedGraph.graph, highlightedItem),
        [versionedGraph, highlightedItem]
    );

    const hasBadges = useMemo(
        () => versionedGraph.graph.someEdge((_edge, attributes) => attributes.labelStyle === 'badge'),
        [versionedGraph]
    );

    useEffect(() => {
        const bgColor = theme.neutral.primary;
        // dimFactor is how much of the original color shows through (1 = full, 0 = fully hidden).
        // Equivalent to 1 - nodeBlend from the old CPU-blend approach: dark 1-0.5=0.5, light 1-0.8=0.2.
        const nodeDimFactor = darkMode ? 0.5 : 0.2;
        const edgeBlend = darkMode ? 0.6 : 0.9;
        const labelDimFactor = darkMode ? 0.3 : 0.1;

        setSettings({
            nodeReducer: (node, data) => {
                const camera = sigma.getCamera();
                const isDimmed =
                    isExploreGraphHighlight !== false &&
                    !!highlightedItem &&
                    !highlightedNodeIds.has(node) &&
                    isHighlightedItemInGraph;

                return {
                    ...data,
                    highlighted: node === highlightedItem,
                    isExploreGraphLabelClip,
                    inverseSqrtZoomRatio: 1 / Math.sqrt(camera.ratio),
                    isDimmed,
                    // Always pass the canvas background color so the shader can dim toward it.
                    graphBgColor: bgColor,
                    ...(isDimmed && {
                        labelDimFactor,
                        dimFactor: nodeDimFactor,
                        // Keep label background dimmed — labels are rendered on canvas 2D, not by the shader.
                        backgroundColor: blendHexColors(data.backgroundColor ?? bgColor, bgColor, 1 - nodeDimFactor),
                    }),
                };
            },
            edgeReducer: (edge, data) => {
                const camera = sigma.getCamera();
                const isDimmed =
                    isExploreGraphHighlight !== false &&
                    !!highlightedItem &&
                    !highlightedEdgeIds.has(edge) &&
                    isHighlightedItemInGraph;

                const newData: Attributes = {
                    ...data,
                    hidden: false,
                    highlighted: edge === highlightedItem,
                    inverseSqrtZoomRatio: 1 / Math.sqrt(camera.ratio),
                    isDimmed,
                    backgroundColor: bgColor,
                    ...(isDimmed && {
                        labelDimFactor,
                        color: blendHexColors(data.color, bgColor, edgeBlend),
                    }),
                };

                if (data.type === 'curved') {
                    curvedEdgeReducer(edge, data, newData);
                } else if (data.type === 'self') {
                    selfEdgeReducer(edge, newData);
                }

                return newData;
            },
        });
    }, [
        curvedEdgeReducer,
        darkMode,
        highlightedEdgeIds,
        highlightedItem,
        highlightedNodeIds,
        selfEdgeReducer,
        setSettings,
        sigma,
        theme.neutral.primary,
        isHighlightedItemInGraph,
        isExploreGraphHighlight,
        isExploreGraphLabelClip,
    ]);

    useLayoutEffect(() => {
        if (sigmaChartRef?.current) {
            if (exploreLayout === 'sequential') {
                sigmaChartRef?.current?.runSequentialLayout();
            } else if (exploreLayout === 'standard') {
                sigmaChartRef?.current?.runStandardLayout();
            } else {
                resetCamera(sigma);
            }
        } else {
            resetCamera(sigma);
        }
    }, [sigma, exploreLayout, sigmaChartRef]);

    useLayoutEffect(() => {
        // Plain edge labels are hidden while dragging a node to avoid a performance hit. Collapsed relationship badges
        // always draw. With neither to draw, Sigma skips edge labels entirely, as it did before badges.
        const drawPlainLabels = showEdgeLabels && !draggedNode;
        setSettings({
            renderLabels: showNodeLabels,
            renderEdgeLabels: drawPlainLabels || hasBadges,
            edgeLabelRenderer: getEdgeLabelRenderer(drawPlainLabels),
        });
    }, [setSettings, showNodeLabels, showEdgeLabels, draggedNode, hasBadges]);

    return null;
});
