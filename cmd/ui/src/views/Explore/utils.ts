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

import { faGem, faSkull } from '@fortawesome/free-solid-svg-icons';
import {
    EdgeTraversability,
    GLYPH_SCALE,
    GetIconInfo,
    IconDictionary,
    REL_ID_PREFIX,
    TagGlyphs,
    Theme,
    getGlyphFromKinds,
    getModifiedSvgUrlFromIcon,
    getNodeSource,
    getRepresentativeGlyphKinds,
} from 'bh-shared-ui';
import { commonColors, darkThemeColors, lightThemeColors } from 'doodle-ui';
import { MultiDirectedGraph } from 'graphology';
import { random } from 'graphology-layout';
import forceAtlas2 from 'graphology-layout-forceatlas2';
import { GraphNode } from 'js-client-library';
import { Glyph, GlyphLocation } from 'src/rendering/programs/node.glyphs';
import { RankDirection, setDagreLayout } from 'src/rendering/utils/dagre';
import { EdgeDirection, EdgeParams, NodeParams, ThemedOptions } from 'src/utils';
import type { ExploreGraphData, ExploreGraphEdge, ExploreGraphNode } from './projection';

export const standardLayout = (graph: MultiDirectedGraph) => {
    forceAtlas2.assign(graph, {
        iterations: 128,
        settings: {
            scalingRatio: 1000,
            barnesHutOptimize: true,
        },
    });
};

export const sequentialLayout = (graph: MultiDirectedGraph) => {
    const { assign: assignDagre } = setDagreLayout(
        {
            graph: {
                rankdir: RankDirection.LEFT_RIGHT,
                ranksep: 500,
            },
        },
        graph
    );

    assignDagre();
};

export type GraphOptions = {
    theme: Theme;
    darkMode: boolean;
    customIcons: IconDictionary;
    hideNodes: boolean;
    tagGlyphs: TagGlyphs;
    pzFeatureFlagEnabled: boolean | undefined;
    themedOptions?: ThemedOptions;
    edgeTraversability?: EdgeTraversability;
    /** Tag kind -> priority (lower wins), used to pick a collapsed group's zone glyph. */
    tagPriority?: Record<string, number>;
};

export type ThemedGraphOptions = GraphOptions & { themedOptions: ThemedOptions };

export const getThemedOptions = (theme: Theme): ThemedOptions => ({
    labels: {
        labelColor: theme.contrast,
        backgroundColor: theme.neutral.primary,
        highlightedBackground: theme.link,
        highlightedText: theme.neutral.primary,
    },
    nodeBorderColor: theme.contrast,
    glyph: {
        colors: {
            backgroundColor: theme.contrast,
            color: theme.neutral.primary, //border
        },
    },
});

export const initGraph = (items: ExploreGraphData, options: GraphOptions) => {
    const graph = new MultiDirectedGraph();

    const { nodes, edges } = items;
    const themedOptions = getThemedOptions(options.theme);

    addGraphNodes(graph, nodes, { ...options, themedOptions });
    addGraphEdges(graph, edges, { ...options, themedOptions });

    random.assign(graph, { scale: 1000 });

    // RUN DEFAULT LAYOUT
    sequentialLayout(graph);

    return graph;
};

const GLYPHS = {
    TIER_ZERO: getModifiedSvgUrlFromIcon(faGem, {
        styles: { color: commonColors.white, scale: GLYPH_SCALE },
    }),
    TIER_ZERO_DARK: getModifiedSvgUrlFromIcon(faGem, {
        styles: { color: commonColors.black, scale: GLYPH_SCALE },
    }),
    OWNED_OBJECT: getModifiedSvgUrlFromIcon(faSkull, {
        styles: { color: commonColors.white, scale: GLYPH_SCALE },
    }),
    OWNED_OBJECT_DARK: getModifiedSvgUrlFromIcon(faSkull, {
        styles: { color: commonColors.black, scale: GLYPH_SCALE },
    }),
};

export const getNodeGlyphs = (
    node: GraphNode,
    options: GraphOptions & { themedOptions: ThemedOptions },
    standardGlyphs: typeof GLYPHS
) => {
    const { themedOptions, pzFeatureFlagEnabled, tagGlyphs } = options;
    const glyphs: Glyph[] = [];

    if (pzFeatureFlagEnabled) {
        if (node.kinds.includes(tagGlyphs.owned)) {
            glyphs.push({
                location: GlyphLocation.BOTTOM_RIGHT,
                image: tagGlyphs.ownedGlyph,
                ...themedOptions.glyph.colors,
            });
        }

        const glyphImage = getGlyphFromKinds(node.kinds, tagGlyphs);
        if (glyphImage) {
            glyphs.push({
                location: GlyphLocation.TOP_RIGHT,
                image: glyphImage,
                ...themedOptions.glyph.colors,
            });
        }
    } else {
        if (node.isOwnedObject) {
            glyphs.push({
                location: GlyphLocation.BOTTOM_RIGHT,
                image: options.darkMode ? standardGlyphs.OWNED_OBJECT_DARK : standardGlyphs.OWNED_OBJECT,
                ...themedOptions.glyph.colors,
            });
        }

        if (node.isTierZero) {
            glyphs.push({
                location: GlyphLocation.TOP_RIGHT,
                image: options.darkMode ? standardGlyphs.TIER_ZERO_DARK : standardGlyphs.TIER_ZERO,
                ...themedOptions.glyph.colors,
            });
        }
    }

    return glyphs;
};

const COUNT_GLYPH_SIZE = 64;
const countGlyphCache = new Map<string, string>();

const fontSizeFor = (text: string) => (text.length <= 2 ? 36 : text.length === 3 ? 30 : 24);

/**
 * SVG image for the count badge drawn in a node glyph slot. Text is white on light backgrounds and black in dark
 * mode, matching the other glyph images.
 */
export const getCountGlyphImage = (countLabel: string, darkMode: boolean): string => {
    const cacheKey = `${darkMode}:${countLabel}`;
    const cached = countGlyphCache.get(cacheKey);
    if (cached) return cached;

    const color = darkMode ? '#000000' : '#FFFFFF';
    const svg =
        `<svg xmlns="http://www.w3.org/2000/svg" width="${COUNT_GLYPH_SIZE}" height="${COUNT_GLYPH_SIZE}" viewBox="0 0 ${COUNT_GLYPH_SIZE} ${COUNT_GLYPH_SIZE}">` +
        `<text x="50%" y="50%" dominant-baseline="central" text-anchor="middle" font-family="Figtree, Arial, sans-serif" font-weight="700" font-size="${fontSizeFor(countLabel)}" fill="${color}">${countLabel}</text>` +
        `</svg>`;
    const image = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;

    countGlyphCache.set(cacheKey, image);
    return image;
};

/** Glyphs for a collapsed group's representative: its members' glyphs reduced to one of each, plus the count. */
const getRepresentativeGlyphs = (node: ExploreGraphNode, options: ThemedGraphOptions): Glyph[] => {
    const { themedOptions, tagGlyphs, tagPriority = {}, darkMode } = options;
    const glyphNode: GraphNode = {
        ...node,
        kinds: getRepresentativeGlyphKinds(node, { tagPriority, tagGlyphs, ownedKind: tagGlyphs.owned }),
    };

    return [
        ...getNodeGlyphs(glyphNode, options, GLYPHS),
        {
            location: GlyphLocation.TOP_LEFT,
            image: getCountGlyphImage(node.collapsed?.countLabel ?? '', darkMode),
            ...themedOptions.glyph.colors,
        },
    ];
};

export const addGraphNodes = (
    graph: MultiDirectedGraph,
    nodes: Record<string, ExploreGraphNode>,
    options: ThemedGraphOptions,
    positions: Record<string, { x: number; y: number }> = {}
) => {
    const { themedOptions, customIcons, hideNodes } = options;

    Object.keys(nodes).forEach((key: string) => {
        const node = nodes[key];
        // Set default node parameters
        const nodeParams: Partial<NodeParams> = {
            type: 'combined',
            label: node.label,
            source: getNodeSource(node.kinds),
            kind: node.kind,
            forceLabel: true,
            hidden: hideNodes,
            ...themedOptions.labels,
        };

        const iconInfo = GetIconInfo(node.kind, customIcons);
        nodeParams.color = iconInfo.color;
        nodeParams.image = iconInfo.url || '';

        const glyphs = node.collapsed ? getRepresentativeGlyphs(node, options) : getNodeGlyphs(node, options, GLYPHS);
        if (glyphs.length > 0) {
            nodeParams.glyphs = glyphs;
            nodeParams.type = 'glyphs';
        }

        graph.addNode(key, {
            size: 25,
            borderColor: themedOptions.nodeBorderColor,
            ...positions[key],
            ...nodeParams,
        });
    });
};

/**
 * Whether an edge is drawn dashed (not traversable). A group edge (`memberKinds`) is dashed only when none of its
 * relationships is traversable.
 */
export const isEdgeDashed = (edgeTraversability: EdgeTraversability, kind: string, memberKinds?: string[]): boolean =>
    !(memberKinds ?? [kind]).some((memberKind) => edgeTraversability.get(memberKind));

export const addGraphEdges = (graph: MultiDirectedGraph, edges: ExploreGraphEdge[], options: ThemedGraphOptions) => {
    const { themedOptions, edgeTraversability } = options;

    // Group edges with the same start and end nodes into arrays. Should be grouped regardless of direction
    const lookupSet = new Set<string>();
    const groupedEdges = edges.reduce<Record<string, ExploreGraphEdge[]>>((groups, edge) => {
        const groupKey = getEdgeGroupKey(edge);
        const edgeKey = getEdgeKey(edge);

        if (!groups[groupKey]) {
            groups[groupKey] = [];
        }

        // Dedupe edges before they are added to groups so that curved edges get counted and rendered correctly
        if (!lookupSet.has(edgeKey)) {
            lookupSet.add(edgeKey);
            groups[groupKey].push(edge);
        }

        return groups;
    }, {});

    // Loop through our group arrays
    for (const group in groupedEdges) {
        const groupSize = groupedEdges[group].length;

        for (const [i, edge] of groupedEdges[group].entries()) {
            const key = getEdgeKey(edge);

            // Set default values for single edges
            const edgeParams: Partial<EdgeParams> = {
                size: 4,
                color: options.darkMode ? darkThemeColors.edge.color : lightThemeColors.edge.color,
                type: 'arrow',
                label: edge.label,
                kind: edge.kind,
                dashed: edgeTraversability
                    ? isEdgeDashed(edgeTraversability, edge.kind, edge.collapsed?.memberKinds)
                    : false,
                groupPosition: 0,
                groupSize: 1,
                exploreGraphId: key,
                forceLabel: true,
                ...themedOptions.labels,
                ...(edge.collapsed && { memberKinds: edge.collapsed.memberKinds }),
                ...(edge.collapsed?.labelStyle === 'badge' && {
                    labelStyle: 'badge',
                    badgeBackground: themedOptions.glyph.colors.backgroundColor,
                    badgeText: themedOptions.glyph.colors.color,
                }),
            };

            // Groups with odd-numbered totals should have a straight edge first, then curve the rest
            const edgeShouldBeCurved = groupSize > 1;
            const isSelfEdge = edge.source === edge.target;

            // Handle edge groups that have a mix of directions that edges travel between source and target.
            // We can use the value of the enum to indicate which direction the curve should bend
            const groupStart = group.split('_')[0];
            const edgeDirection = groupStart === edge.source ? EdgeDirection.FORWARDS : EdgeDirection.BACKWARDS;

            if (edgeShouldBeCurved) {
                edgeParams.type = 'curved';
                edgeParams.groupPosition = i;
                edgeParams.groupSize = groupSize;
                edgeParams.direction = edgeDirection;
            }
            if (isSelfEdge) {
                edgeParams.type = 'self';
                edgeParams.groupPosition = i;
                edgeParams.groupSize = groupSize;
            }

            graph.addEdgeWithKey(edge.key ?? `${REL_ID_PREFIX}${edge.id}`, edge.source, edge.target, edgeParams);
        }
    }
};

const getEdgeKey = (edge: ExploreGraphEdge) => {
    return `${edge.source}_${edge.kind}_${edge.target}`;
};

const getEdgeGroupKey = (edge: ExploreGraphEdge) => {
    const identifiers = [edge.source, edge.target].sort();
    return `${identifiers[0]}_${identifiers[1]}`;
};
