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

import {
    BaseExploreLayoutOptions,
    baseGraphLayouts,
    CameraIntent,
    ContextMenuPrivilegeZonesEnabled,
    DEFAULT_PINNED_COLUMN_KEYS,
    defaultGraphLayout,
    EdgeTraversability,
    ExploreTable,
    FeatureFlag,
    glyphUtils,
    GraphControls,
    GraphItemInformationPanel,
    GraphProjectionProvider,
    GraphViewErrorAlert,
    isNodeResponse,
    isWebGLEnabled,
    makeStoreMapFromColumnOptions,
    ManageColumnsComboBoxOption,
    NodeClickInfo,
    useAppName,
    useAutomaticGraphActions,
    useCustomNodeKinds,
    useEdgeTraversability,
    useExploreGraphQueryKey,
    useExploreParams,
    useExploreSelectedItem,
    useExploreTableAutoDisplay,
    useFeatureFlag,
    useGraphHasData,
    useGraphProjection,
    useKeybindings,
    useTagGlyphs,
    useTagPriority,
    useTheme,
    useToggle,
    WebGLDisabledAlert,
} from 'bh-shared-ui';
import { ProgressBar } from 'doodle-ui';
import { MultiDirectedGraph } from 'graphology';
import { Attributes } from 'graphology-types';
import { FC, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Helmet } from 'react-helmet-async';
import { SigmaNodeEventPayload } from 'sigma/sigma';
import { NoDataFileUploadDialogWithLinks } from 'src/components/NoDataFileUploadDialogWithLinks';
import SigmaChart from 'src/components/SigmaChart';
import {
    setExploreLayout,
    setIsExploreLayoutSelected,
    setIsExploreTableSelected,
    setPinnedExploreTableColumns,
    setSelectedExploreTableColumns,
} from 'src/ducks/global/actions';
import { useSigmaExploreGraph } from 'src/hooks/useSigmaExploreGraph';
import { useAppDispatch, useAppSelector } from 'src/store';
import { initGraph, isEdgeDashed } from 'src/views/Explore/utils';
import ContextMenu from './ContextMenu/ContextMenu';
import ExploreSearch from './ExploreSearch/ExploreSearch';
import {
    applyProjectionChanges,
    ExploreProjectedGraph,
    graphDataToProjectionInput,
    projectedViewToGraphData,
} from './projection';
import { transformIconDictionary } from './svgIcons';

const GraphView: FC = () => {
    /* Hooks */
    const theme = useTheme();
    const dispatch = useAppDispatch();
    const appName = useAppName();
    const title = (
        <Helmet>
            <title>Explore | {appName}</title>
        </Helmet>
    );
    // For Screen Readers
    const hiddenHeading = <h1 className='sr-only'>Explore</h1>;

    const { selectedItem, setSelectedItem, selectedItemQuery, previousSelectedItem, clearSelectedItem } =
        useExploreSelectedItem();
    const { searchType, setExploreParams, exploreSearchTab } = useExploreParams();

    const graphQuery = useSigmaExploreGraph();
    const { data: edgeTraversability } = useEdgeTraversability();
    // Read at graph build time so traversability updates do not rebuild the graph or rerun its layout.
    const edgeTraversabilityRef = useRef(edgeTraversability);
    edgeTraversabilityRef.current = edgeTraversability;
    // The traversability map whose dashed edge styles are applied to the most recently built graph.
    const appliedEdgeTraversabilityRef = useRef<EdgeTraversability>();

    // Automatically select the first node when performing a node search, or clear selection for pathfinding searches
    useAutomaticGraphActions(graphQuery.data);

    const graphHasDataQuery = useGraphHasData();

    const [graphologyGraph, setGraphologyGraph] = useState<MultiDirectedGraph<Attributes, Attributes, Attributes>>();
    // Increments when the graph is mutated in place (group expand/collapse) instead of replaced.
    const [graphVersion, setGraphVersion] = useState(0);
    // The graph Sigma renders, the options it was built with, and the projection view and version drawn into it.
    const appliedProjectionRef = useRef<{
        graph: MultiDirectedGraph;
        graphOptions: typeof graphOptions;
        view: ExploreProjectedGraph;
        version: number;
    }>();
    // The last projection version drawn into any graph. Unlike appliedProjectionRef it survives rebuilds and table
    // mode, so a rebuilt graph only takes camera requests made after it, not ones an earlier graph already handled.
    const lastDrawnVersionRef = useRef<number>();
    // A camera move the projection asked for, applied once Sigma has drawn the update: zoom to a focused node, or
    // re-centre on the whole graph.
    const pendingCameraRef = useRef<Exclude<CameraIntent, { type: 'preserve' }> | null>(null);
    const [contextMenu, setContextMenu] = useState<{ mouseX: number; mouseY: number } | null>(null);

    const sigmaChartRef = useRef<any>(null);

    const darkMode = useAppSelector((state) => state.global.view.darkMode);
    const exploreLayout = useAppSelector((state) => state.global.view.exploreLayout);
    const selectedColumns = useAppSelector((state) => state.global.view.selectedExploreTableColumns);
    const pinnedColumns = useAppSelector((state) => state.global.view.pinnedExploreTableColumns);
    const isExploreTableSelected = useAppSelector((state) => state.global.view.isExploreTableSelected);
    const isExploreLayoutSelected = useAppSelector((state) => state.global.view.isExploreLayoutSelected);

    const customIconsQuery = useCustomNodeKinds({ select: transformIconDictionary });

    const { data: pzFeatureFlag } = useFeatureFlag('tier_management_engine');
    const tagGlyphs = useTagGlyphs(glyphUtils, darkMode);
    const tagPriority = useTagPriority();

    const projectionInput = useMemo(
        () => (graphQuery.data ? graphDataToProjectionInput(graphQuery.data) : undefined),
        [graphQuery.data]
    );
    const projection = useGraphProjection(projectionInput, {
        queryKey: useExploreGraphQueryKey(),
        focusId: selectedItem,
        onFocusLost: clearSelectedItem,
    });
    const { controller: projectionController, snapshot: projectionSnapshot, activate, reveal } = projection;

    const autoDisplayTableEnabled = !isExploreLayoutSelected && !isExploreTableSelected;
    const [autoDisplayTable, setAutoDisplayTable] = useExploreTableAutoDisplay(autoDisplayTableEnabled);
    // TODO: incorporate into larger hook with auto display table logic
    const displayTable = searchType === 'cypher' && (isExploreTableSelected || autoDisplayTable);

    const [showNodeLabels, toggleShowNodeLabels] = useToggle(true);
    const [showEdgeLabels, toggleShowEdgeLabels] = useToggle(true);

    const isWebGLEnabledMemo = useMemo(() => isWebGLEnabled(), []);

    const graphOptions = useMemo(() => {
        return {
            theme,
            darkMode,
            customIcons: customIconsQuery?.data ?? {},
            hideNodes: displayTable,
            tagGlyphs,
            tagPriority,
            pzFeatureFlagEnabled: pzFeatureFlag?.enabled,
        };
    }, [theme, darkMode, customIconsQuery.data, displayTable, tagGlyphs, tagPriority, pzFeatureFlag?.enabled]);

    // Initialize graph data for rendering with sigmajs. Everything the projection published since the drawn version is
    // merged into one intent: unless it asks for a reload, the current graph is updated in place so Sigma keeps its
    // camera. A reload, new options or no drawn graph builds a new graph.
    useEffect(() => {
        if (!projectionSnapshot) return;

        const currentEdgeTraversability = edgeTraversabilityRef.current;

        if (graphOptions.hideNodes) {
            appliedProjectionRef.current = undefined;
            setGraphologyGraph(undefined);
            return;
        }

        const applied = appliedProjectionRef.current;
        const isSameGraph = applied !== undefined && applied.graphOptions === graphOptions;
        if (isSameGraph && applied.version === projectionSnapshot.version) return;

        const intent = projectionController.getIntentSince(isSameGraph ? applied.version : undefined);
        const camera = projectionController.getIntentSince(lastDrawnVersionRef.current).camera;
        if (camera.type === 'focus') pendingCameraRef.current = camera;
        lastDrawnVersionRef.current = projectionSnapshot.version;

        if (isSameGraph && intent.layout !== 'reload') {
            // A new graph starts centred; one updated in place keeps Sigma's frame, so a fit re-centres it explicitly.
            if (camera.type === 'fit') pendingCameraRef.current = camera;
            applyProjectionChanges(applied.graph, applied.view, projectionSnapshot.view, intent, {
                ...graphOptions,
                edgeTraversability: currentEdgeTraversability,
                layout: exploreLayout === 'standard' ? 'standard' : 'sequential',
            });
            appliedProjectionRef.current = {
                ...applied,
                view: projectionSnapshot.view,
                version: projectionSnapshot.version,
            };
            setGraphVersion((version) => version + 1);
            return;
        }

        const graph = initGraph(projectedViewToGraphData(projectionSnapshot.view), {
            ...graphOptions,
            edgeTraversability: currentEdgeTraversability,
        });
        appliedEdgeTraversabilityRef.current = currentEdgeTraversability;
        appliedProjectionRef.current = {
            graph,
            graphOptions,
            view: projectionSnapshot.view,
            version: projectionSnapshot.version,
        };
        setGraphologyGraph(graph);
    }, [graphOptions, projectionController, projectionSnapshot, exploreLayout]);

    // Apply the pending camera move once Sigma has drawn the update (and, for a focus, the node). The request is kept
    // until the move runs, so a rerender that cancels the frame schedules it again.
    useEffect(() => {
        const camera = pendingCameraRef.current;
        if (!camera || !graphologyGraph) return;
        if (camera.type === 'focus' && !graphologyGraph.hasNode(camera.id)) return;

        const frame = requestAnimationFrame(() => {
            pendingCameraRef.current = null;
            if (camera.type === 'focus') sigmaChartRef.current?.zoomTo(camera.id);
            else sigmaChartRef.current?.resetCamera();
        });
        return () => cancelAnimationFrame(frame);
    }, [graphologyGraph, graphVersion]);

    // Update styles when schema metadata arrives without rebuilding the graph or its layout.
    useEffect(() => {
        if (!graphologyGraph || appliedEdgeTraversabilityRef.current === edgeTraversability) return;

        graphologyGraph.updateEachEdgeAttributes(
            (_edgeId, attributes) => ({
                ...attributes,
                dashed: isEdgeDashed(edgeTraversability, attributes.kind, attributes.memberKinds),
            }),
            { attributes: ['dashed'] }
        );
        appliedEdgeTraversabilityRef.current = edgeTraversability;
    }, [graphologyGraph, edgeTraversability]);

    /* useCallback Event Handlers must appear before return statement */
    const handleContextMenu = useCallback(
        (event: SigmaNodeEventPayload) => {
            // Node actions apply only to the graph's own nodes, not to a collapsed group.
            if (projectionController.resolve(event.node).type !== 'item') return;
            setSelectedItem(event.node);
            setContextMenu({ mouseX: event.event.original.clientX, mouseY: event.event.original.clientY });
        },
        [projectionController, setContextMenu, setSelectedItem]
    );

    const handleKebabMenuClick = useCallback(
        (nodeInfo: NodeClickInfo) => {
            if (!nodeInfo.id) return;
            setSelectedItem(nodeInfo.id);
            setContextMenu({ mouseX: nodeInfo.x, mouseY: nodeInfo.y });
        },
        [setSelectedItem, setContextMenu]
    );

    useKeybindings({
        KeyC: () => {
            if (exploreSearchTab !== 'cypher') {
                setExploreParams({
                    exploreSearchTab: 'cypher',
                });
            }
        },
        Slash: () => {
            if (exploreSearchTab !== 'node') {
                setExploreParams({ exploreSearchTab: 'node' });
            }
        },
        KeyP: () => {
            if (exploreSearchTab !== 'pathfinding') {
                setExploreParams({ exploreSearchTab: 'pathfinding' });
            }
        },
        KeyT: () => {
            dispatch(setIsExploreTableSelected(!isExploreTableSelected));
        },
        KeyI: () => {
            const entries = Object.entries(graphQuery?.data || {});
            const onlyOneNodeInResults = entries.length === 1;

            if (selectedItem) {
                setSelectedItem('');
                // If there is exactly one node and no curretly selected it, select this node
            } else if (onlyOneNodeInResults) {
                const onlyNodeKey = entries?.[0]?.[0];

                setSelectedItem(onlyNodeKey);
            } else {
                setSelectedItem(previousSelectedItem || '');
            }
        },
    });

    const resetLayoutToDefault = useCallback(() => {
        dispatch(setExploreLayout(defaultGraphLayout));
        dispatch(setIsExploreLayoutSelected(false));
        dispatch(setIsExploreTableSelected(false));
    }, [dispatch]);

    const setLayout = useCallback(
        (layout: BaseExploreLayoutOptions) => {
            const isDeselectingTable = layout === 'table' && isExploreTableSelected;
            const isDeselectingLayout = layout !== 'table' && exploreLayout === layout && isExploreLayoutSelected;

            if (isDeselectingTable || isDeselectingLayout) {
                resetLayoutToDefault();
                return;
            }

            if (layout === 'table') {
                dispatch(setIsExploreTableSelected(true));
            } else {
                dispatch(setExploreLayout(layout));
                dispatch(setIsExploreLayoutSelected(true));
                dispatch(setIsExploreTableSelected(false));

                if (layout === 'standard') sigmaChartRef.current?.runStandardLayout();

                if (layout === 'sequential') sigmaChartRef.current?.runSequentialLayout();
            }
        },
        [exploreLayout, dispatch, isExploreTableSelected, isExploreLayoutSelected, resetLayoutToDefault]
    );

    const handleCloseTableView = useCallback(() => {
        setAutoDisplayTable(false);
        dispatch(setIsExploreTableSelected(false));
        if (!isExploreLayoutSelected || !exploreLayout) {
            dispatch(setExploreLayout(defaultGraphLayout));
        }
    }, [setAutoDisplayTable, dispatch, isExploreLayoutSelected, exploreLayout]);

    if (graphHasDataQuery.isLoading) {
        return (
            <div className='relative h-full w-full overflow-hidden' data-testid='explore'>
                {hiddenHeading}
                <ProgressBar value={null} aria-label='Loading Explore graph' className='absolute inset-x-0 top-0' />
            </div>
        );
    }

    if (graphHasDataQuery.isError)
        return (
            <>
                {hiddenHeading}
                <GraphViewErrorAlert />
            </>
        );

    if (!isWebGLEnabledMemo)
        return (
            <>
                {hiddenHeading}
                <WebGLDisabledAlert />
            </>
        );

    /* Event Handlers */
    const handleCloseContextMenu = () => {
        setContextMenu(null);
    };

    const handleManageColumnsChange = (columnOptions: ManageColumnsComboBoxOption[]) => {
        const newItems = makeStoreMapFromColumnOptions(columnOptions);

        dispatch(setSelectedExploreTableColumns(newItems));
    };

    const handleChangePinnedColumns = (columns: string[]) => {
        if (columns.includes('action-menu')) {
            columns = columns.filter((item) => item !== 'action-menu');
        }
        dispatch(setPinnedExploreTableColumns(['action-menu', ...columns]));
    };

    return (
        <div
            className='relative h-full w-full overflow-hidden'
            data-testid='explore'
            onContextMenu={(e) => e.preventDefault()}>
            {title}
            {hiddenHeading}
            <SigmaChart
                graph={graphologyGraph}
                highlightedItem={selectedItem}
                onClickEdge={setSelectedItem}
                onClickNode={setSelectedItem}
                onDoubleClickNode={activate}
                onDoubleClickEdge={activate}
                onClickStage={clearSelectedItem}
                handleContextMenu={handleContextMenu}
                showNodeLabels={showNodeLabels}
                showEdgeLabels={showEdgeLabels}
                graphVersion={graphVersion}
                ref={sigmaChartRef}
            />

            <div className='absolute top-0 h-full p-4 flex gap-2 justify-between flex-col pointer-events-none'>
                <ExploreSearch />
                <GraphControls
                    isExploreTableSelected={isExploreTableSelected}
                    isExploreLayoutSelected={isExploreLayoutSelected}
                    layoutOptions={baseGraphLayouts}
                    selectedLayout={exploreLayout ?? defaultGraphLayout}
                    onLayoutChange={setLayout}
                    showNodeLabels={showNodeLabels}
                    onToggleNodeLabels={toggleShowNodeLabels}
                    showEdgeLabels={showEdgeLabels}
                    onToggleEdgeLabels={toggleShowEdgeLabels}
                    jsonData={graphQuery.data}
                    onReset={() => sigmaChartRef.current?.resetCamera()}
                    currentNodes={graphQuery.data?.nodes}
                    onSearchedNodeClick={(node) => {
                        if (!node.id) return;
                        setSelectedItem(node.id);
                        reveal(node.id);
                    }}
                    collapseControls={projection.collapseControls}
                />
            </div>
            <GraphProjectionProvider value={projection}>
                <GraphItemInformationPanel />
            </GraphProjectionProvider>
            <FeatureFlag
                flagKey='tier_management_engine'
                enabled={
                    <ContextMenuPrivilegeZonesEnabled
                        contextMenu={isNodeResponse(selectedItemQuery.data) ? contextMenu : null}
                        onClose={handleCloseContextMenu}
                    />
                }
                disabled={
                    <ContextMenu
                        contextMenu={isNodeResponse(selectedItemQuery.data) ? contextMenu : null}
                        handleClose={handleCloseContextMenu}
                    />
                }
            />

            {graphQuery.isLoading && (
                <ProgressBar value={null} aria-label='Loading Explore graph' className='absolute inset-x-0 top-0' />
            )}
            <NoDataFileUploadDialogWithLinks open={!graphHasDataQuery.data} />
            {displayTable && (
                <ExploreTable
                    selectedColumns={selectedColumns}
                    pinnedColumns={pinnedColumns ?? DEFAULT_PINNED_COLUMN_KEYS}
                    onManageColumnsChange={handleManageColumnsChange}
                    onKebabMenuClick={handleKebabMenuClick}
                    onChangePinnedColumns={handleChangePinnedColumns}
                    onClose={handleCloseTableView}
                />
            )}
        </div>
    );
};

export default GraphView;
