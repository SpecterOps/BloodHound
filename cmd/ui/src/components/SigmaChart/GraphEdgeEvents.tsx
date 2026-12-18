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

import { useSigma } from '@react-sigma/core';
import { useCreateDisableZoomRef } from 'bh-shared-ui';
import { FC, useCallback, useMemo } from 'react';
import {
    calculateEdgeDistanceForLabel,
    getEdgeLabelTextLength,
    getEdgeSourceAndTargetDisplayData,
} from 'src/ducks/graph/utils';
import { measureEdgeCountGlyph } from 'src/rendering/programs/edge-count-glyph';
import { getBackgroundBoundInfo, getSelfEdgeStartingPoint } from 'src/rendering/programs/edge-label';
import { getControlPointsFromGroupSize } from 'src/rendering/programs/edge.self';
import { bezier } from 'src/rendering/utils/bezier';
import handleWheelFromSigma from './sigma-functions';
import { createEdgeClickClassifier } from './utils';

interface GraphEdgeEventProps {
    onClickEdge?: (id: string) => void;
    onDoubleClickEdge?: (id: string) => void;
}

export const GraphEdgeEvents: FC<GraphEdgeEventProps> = ({ onClickEdge, onDoubleClickEdge }) => {
    const sigma = useSigma();
    const edgeClicks = useMemo(() => createEdgeClickClassifier(), []);
    const canvases = sigma.getCanvases();
    const sigmaContainer = document.getElementById('sigma-container');
    const mouseCanvas = canvases.mouse;
    const edgeLabelsCanvas = canvases.edgeLabels;
    const { height, width } = mouseCanvas.style;

    const handleEdgeEvents = useCallback(
        (event: any) => {
            const context = edgeLabelsCanvas.getContext('2d');
            if (!context) return;
            if (event.type === 'click' || event.type === 'mousemove') {
                const camera = sigma.getCamera();
                const ratio = camera.getState().ratio;
                const inverseSqrtZoomRatio = 1 / Math.sqrt(ratio);
                const size = sigma.getSettings().edgeLabelSize;
                const graph = sigma.getGraph();
                // Badges first: a label box is hit-tested even while labels are hidden, and must not take a click
                // on a badge it overlaps.
                const isBadge = (attributes: Record<string, any>) => attributes.labelStyle === 'badge';
                const edges = [
                    ...graph.filterEdges((_edge, attributes) => isBadge(attributes)),
                    ...graph.filterEdges((_edge, attributes) => !isBadge(attributes)),
                ];
                // The label bounds are in canvas coordinates.
                const canvasBounds = edgeLabelsCanvas.getBoundingClientRect();
                const viewportX = event.clientX - canvasBounds.left;
                const viewportY = event.clientY - canvasBounds.top;

                for (const edge of edges) {
                    const attributes = graph.getEdgeAttributes(edge);
                    const [sourceId, targetId] = graph.extremities(edge);
                    const nodeDisplayData = getEdgeSourceAndTargetDisplayData(sourceId, targetId, sigma);
                    if (nodeDisplayData === null) continue;

                    const { source, target } = nodeDisplayData;
                    const sourceCoordinates = { x: source.x, y: source.y };
                    const targetCoordinates = { x: target.x, y: target.y };
                    const sourceCoordinatesViewport = sigma.framedGraphToViewport(sourceCoordinates);
                    const targetCoordinatesViewport = sigma.framedGraphToViewport(targetCoordinates);

                    const edgeDistance = calculateEdgeDistanceForLabel(
                        { ...sourceCoordinatesViewport, size: source.size },
                        { ...targetCoordinatesViewport, size: target.size }
                    );
                    // A count glyph (collapsed relationships) is drawn whole on any edge, so it is clicked whole.
                    const isCountGlyph = isBadge(attributes);
                    const textLength = isCountGlyph
                        ? 0
                        : getEdgeLabelTextLength(context, attributes.label, edgeDistance.distance);
                    if (!isCountGlyph && !textLength) continue;

                    let point = { x: edgeDistance.cx, y: edgeDistance.cy };
                    if (attributes.type === 'curved') {
                        const curveHeight = bezier.calculateCurveHeight(
                            attributes.groupSize,
                            attributes.groupPosition,
                            attributes.direction
                        );
                        const control = sigma.framedGraphToViewport(
                            bezier.getControlAtMidpoint(curveHeight, sourceCoordinates, targetCoordinates)
                        );

                        point = bezier.getCoordinatesAlongQuadraticBezier(
                            sourceCoordinatesViewport,
                            targetCoordinatesViewport,
                            control,
                            0.5
                        );
                    } else if (attributes.type === 'self') {
                        const radius = bezier.getLineLength(
                            { x: 0, y: 0 },
                            {
                                x: source.size * Math.pow(inverseSqrtZoomRatio, 3),
                                y: target.size * Math.pow(inverseSqrtZoomRatio, 3),
                            }
                        );

                        const { control2, control3 } = getControlPointsFromGroupSize(
                            attributes.groupPosition,
                            radius * 3,
                            sourceCoordinatesViewport,
                            false,
                            true
                        );

                        point = getSelfEdgeStartingPoint(
                            sourceCoordinatesViewport,
                            control2,
                            control3,
                            sourceCoordinatesViewport
                        );
                    }

                    let x1, y1, x2, y2;
                    if (isCountGlyph) {
                        const glyph = measureEdgeCountGlyph(
                            context,
                            attributes.label,
                            point,
                            size * inverseSqrtZoomRatio,
                            sigma.getSettings().labelFont
                        );
                        [x1, y1, x2, y2] = [glyph.x, glyph.y, glyph.x + glyph.width, glyph.y + glyph.height];
                    } else {
                        const { deltaX, deltaY, width, height } = getBackgroundBoundInfo(
                            inverseSqrtZoomRatio,
                            textLength,
                            attributes.size * inverseSqrtZoomRatio,
                            size
                        );
                        x1 = point.x + deltaX;
                        y1 = point.y + deltaY;
                        x2 = x1 + width;
                        y2 = y1 + height;
                    }

                    //Check if the click happened within the bounds of the label
                    if (viewportX > x1 && viewportX < x2 && viewportY > y1 && viewportY < y2) {
                        if (event.type === 'click') {
                            if (edgeClicks.classify(edge, event.timeStamp) === 'doubleClick') onDoubleClickEdge?.(edge);
                            else onClickEdge?.(edge);
                        } else {
                            //Hover the edge label
                            if (sigmaContainer) sigmaContainer.style.cursor = 'pointer';
                        }
                        //Return early so as not to propagate the event to sigma handlers
                        return;
                    }
                }
            }

            // The click missed every edge label, so the next edge click is a single click.
            if (event.type === 'click') edgeClicks.reset();
            if (sigmaContainer && sigmaContainer.style.cursor === 'pointer') sigmaContainer.style.cursor = 'default';

            const customEvent = new Event(event.type, { bubbles: true });
            Object.assign(customEvent, {
                clientX: event.clientX,
                clientY: event.clientY,
                deltaY: event.deltaY, // Needed for wheel events
                button: event.button, // Needed for mousedown/dragging events
            });

            mouseCanvas.dispatchEvent(customEvent);
            sigma.scheduleRefresh();
        },
        [edgeLabelsCanvas, sigmaContainer, mouseCanvas, sigma, onClickEdge, onDoubleClickEdge, edgeClicks]
    );

    const edgeEventsRef = useCreateDisableZoomRef<HTMLCanvasElement>((e) => {
        handleWheelFromSigma.call(sigma.getMouseCaptor(), e);
        handleEdgeEvents(e);
    });

    return (
        <canvas
            ref={edgeEventsRef}
            id='edge-events'
            width={parseInt(width)}
            height={parseInt(height)}
            style={{ position: 'absolute', height: height, width: width, inset: 0 }}
            onClick={handleEdgeEvents}
            onContextMenu={handleEdgeEvents}
            onMouseDown={handleEdgeEvents}
            onWheel={handleEdgeEvents}
            onMouseOut={handleEdgeEvents}
            onBlur={handleEdgeEvents}
            onMouseMove={handleEdgeEvents}
            onMouseUp={handleEdgeEvents}></canvas>
    );
};
