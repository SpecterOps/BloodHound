// Copyright 2023 Specter Ops, Inc.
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

import { SigmaContainer } from '@react-sigma/core';
import '@react-sigma/core/lib/react-sigma.min.css';
import { useTheme } from 'bh-shared-ui';
import { MultiDirectedGraph } from 'graphology';
import { Attributes } from 'graphology-types';
import { forwardRef, RefAttributes } from 'react';
import { SigmaNodeEventPayload } from 'sigma/sigma';
import { MAX_CAMERA_RATIO, MIN_CAMERA_RATIO } from 'src/ducks/graph/utils';
import { getEdgeLabelRenderer } from 'src/rendering/programs/edge-label';
import EdgeArrowProgram from 'src/rendering/programs/edge.arrow';
import CurvedEdgeArrowProgram from 'src/rendering/programs/edge.curvedArrow';
import SelfEdgeArrowProgram from 'src/rendering/programs/edge.selfArrow';
import drawHover from 'src/rendering/programs/node-hover';
import drawLabel from 'src/rendering/programs/node-label';
import getNodeCombinedProgram from 'src/rendering/programs/node.combined';
import getNodeGlyphsProgram from 'src/rendering/programs/node.glyphs';
import { GraphEdgeEvents } from './GraphEdgeEvents';
import { GraphEvents } from './GraphEvents';

interface SigmaChartProps {
    graph?: MultiDirectedGraph<Attributes, Attributes, Attributes>;
    highlightedItem: string | null;
    onClickNode: (id: string) => void;
    onDoubleClickNode?: (id: string) => void;
    onClickEdge: (id: string) => void;
    onDoubleClickEdge?: (id: string) => void;
    onClickStage: () => void;
    handleContextMenu: (event: SigmaNodeEventPayload) => void;
    showNodeLabels?: boolean;
    showEdgeLabels?: boolean;
    graphVersion?: number;
}

const SigmaChart = forwardRef<RefAttributes<HTMLDivElement>, SigmaChartProps>(function SigmaChart(
    {
        graph,
        highlightedItem,
        onClickNode,
        onDoubleClickNode,
        onClickEdge,
        onDoubleClickEdge,
        onClickStage,
        handleContextMenu,
        showNodeLabels = true,
        showEdgeLabels = true,
        graphVersion,
    }: SigmaChartProps,
    ref
) {
    const theme = useTheme();

    return (
        <div
            data-testid='sigma-container-wrapper'
            // prevent browser's default right-click behavior
            onContextMenu={(e) => e.preventDefault()}>
            <SigmaContainer
                id='sigma-container'
                style={{
                    position: 'absolute',
                    top: 0,
                    left: 0,
                    height: '100%',
                    width: '100%',
                    background: theme.neutral.primary,
                }}
                graph={graph}
                settings={{
                    nodeProgramClasses: {
                        combined: getNodeCombinedProgram(),
                        glyphs: getNodeGlyphsProgram(),
                    },
                    edgeProgramClasses: {
                        curved: CurvedEdgeArrowProgram,
                        self: SelfEdgeArrowProgram,
                        arrow: EdgeArrowProgram,
                    },
                    // On from the first frame so collapsed relationship badges draw; GraphEvents turns edge labels
                    // off when nothing would draw, and the renderer skips plain labels while they are hidden.
                    renderEdgeLabels: true,
                    renderLabels: showNodeLabels,
                    hoverRenderer: drawHover,
                    edgeLabelRenderer: getEdgeLabelRenderer(showEdgeLabels),
                    edgeLabelSize: 12,
                    labelSize: 12,
                    labelFont: 'Figtree',
                    labelColor: { color: theme.contrast },
                    labelRenderer: drawLabel,
                    maxCameraRatio: MAX_CAMERA_RATIO,
                    minCameraRatio: MIN_CAMERA_RATIO,
                }}>
                <GraphEdgeEvents onClickEdge={onClickEdge} onDoubleClickEdge={onDoubleClickEdge} />

                <GraphEvents
                    highlightedItem={highlightedItem ?? null}
                    onClickNode={onClickNode}
                    onDoubleClickNode={onDoubleClickNode}
                    onClickStage={onClickStage}
                    onRightClickNode={handleContextMenu}
                    showNodeLabels={showNodeLabels}
                    showEdgeLabels={showEdgeLabels}
                    graphVersion={graphVersion}
                    ref={ref}
                />
            </SigmaContainer>
        </div>
    );
});

export default SigmaChart;
