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

import { lightTheme } from 'bh-shared-ui';
import { commonColors, neutralColors } from 'doodle-ui';
import { GlyphLocation } from 'src/rendering/programs/node.glyphs';
import * as dagre from 'src/rendering/utils/dagre';
import {
    createMockLoadedController,
    mockAliceToWorkstationEdgeId,
    mockMemberOfGraphData,
    mockParallelGraphData,
    mockUsersGroupEdgeId,
    mockUsersGroupId,
} from './mocks';
import { projectedViewToGraphData } from './projection';
import { getCountGlyphImage, getNodeGlyphs, initGraph } from './utils';

const layoutDagreSpy = vi.spyOn(dagre, 'setDagreLayout');

const testNodes = {
    '1': {
        label: 'User 1',
        kind: 'User',
        kinds: ['User', 'Tag_Tier_Zero'],
        objectId: 'test-user-1',
        lastSeen: '',
        isTierZero: true,
        isOwnedObject: false,
    },
    '2': {
        label: 'Group 1',
        kind: 'Group',
        kinds: ['Group', 'Tag_Owned'],
        objectId: 'test-group-1',
        lastSeen: '',
        isTierZero: false,
        isOwnedObject: true,
    },
};

const testEdgesWithDuplicate = [
    {
        id: 1,
        source: '1',
        target: '2',
        label: 'MemberOf',
        kind: 'MemberOf',
        lastSeen: '',
    },
    {
        id: 1,
        source: '1',
        target: '2',
        label: 'MemberOf',
        kind: 'MemberOf',
        lastSeen: '',
    },
    {
        id: 2,
        source: '2',
        target: '1',
        label: 'MemberOf',
        kind: 'MemberOf',
        lastSeen: '',
    },
    {
        id: 3,
        source: '1',
        target: '2',
        label: 'GetChangesAll',
        kind: 'GetChangesAll',
        lastSeen: '',
    },
];

const pzFeatureFlagEnabled = true;

describe('Explore utils', () => {
    describe('initGraph', () => {
        it('uses sequentialLayout by default', () => {
            initGraph(
                { nodes: {}, edges: [] },
                {
                    theme: lightTheme,
                    hideNodes: false,
                    customIcons: {},
                    darkMode: false,
                    tagGlyphs: {},
                    pzFeatureFlagEnabled,
                }
            );

            expect(layoutDagreSpy).toBeCalled();
        });
        it('dedupes edges before adding them to the graph', () => {
            const graph = initGraph(
                { nodes: testNodes, edges: testEdgesWithDuplicate },
                {
                    theme: lightTheme,
                    hideNodes: false,
                    customIcons: {},
                    darkMode: false,
                    tagGlyphs: {},
                    pzFeatureFlagEnabled,
                }
            );

            expect(graph.edges().length).toEqual(3);
            expect(graph.hasEdge('rel_1')).toBeTruthy();
            expect(graph.hasEdge('rel_2')).toBeTruthy();
            expect(graph.hasEdge('rel_3')).toBeTruthy();
        });

        describe('collapsed groups', () => {
            const collapsedGraph = (darkMode = false) => {
                const view = createMockLoadedController(mockMemberOfGraphData()).getSnapshot()!.view;

                return initGraph(projectedViewToGraphData(view), {
                    theme: lightTheme,
                    hideNodes: false,
                    customIcons: {},
                    darkMode,
                    tagGlyphs: { Tag_Tier_Zero: 'zero-glyph', Tag_Tier_One: 'one-glyph' },
                    tagPriority: { Tag_Tier_Zero: 1, Tag_Tier_One: 2 },
                    pzFeatureFlagEnabled,
                });
            };

            it('renders the representative with its label, count glyph and group attributes', () => {
                const attributes = collapsedGraph().getNodeAttributes(mockUsersGroupId);

                expect(attributes).toMatchObject({
                    label: '3 × User',
                    type: 'glyphs',
                });
                expect(attributes.glyphs).toContainEqual(
                    expect.objectContaining({ location: GlyphLocation.TOP_LEFT, image: getCountGlyphImage('3', false) })
                );
            });

            it('shows the highest-priority zone glyph of any member', () => {
                const glyphs = collapsedGraph().getNodeAttribute(mockUsersGroupId, 'glyphs');

                expect(glyphs).toContainEqual(
                    expect.objectContaining({ location: GlyphLocation.TOP_RIGHT, image: 'zero-glyph' })
                );
            });

            it('keys the group edge by its own id and keeps the original label', () => {
                const graph = collapsedGraph();

                expect(graph.hasEdge(mockUsersGroupEdgeId)).toBe(true);
                expect(graph.hasEdge(`rel_${mockUsersGroupEdgeId}`)).toBe(false);
                expect(graph.getEdgeAttribute(mockUsersGroupEdgeId, 'label')).toBe('MemberOf');
            });
        });

        describe('collapsed relationships', () => {
            const parallelGraph = (traversableKinds: string[]) => {
                const view = createMockLoadedController(mockParallelGraphData()).getSnapshot()!.view;

                return initGraph(projectedViewToGraphData(view), {
                    theme: lightTheme,
                    hideNodes: false,
                    customIcons: {},
                    darkMode: false,
                    tagGlyphs: {},
                    pzFeatureFlagEnabled,
                    edgeTraversability: new Map(
                        ['AdminTo', 'CanRDP', 'HasSession'].map((kind) => [kind, traversableKinds.includes(kind)])
                    ),
                });
            };

            it('draws the aggregate with a badge in the count badge colors', () => {
                const attributes = parallelGraph([]).getEdgeAttributes(mockAliceToWorkstationEdgeId);

                expect(attributes).toMatchObject({
                    label: '3',
                    labelStyle: 'badge',
                    badgeBackground: lightTheme.contrast,
                    badgeText: lightTheme.neutral.primary,
                });
            });

            it('draws the aggregate solid when any relationship is traversable', () => {
                expect(parallelGraph(['CanRDP']).getEdgeAttribute(mockAliceToWorkstationEdgeId, 'dashed')).toBe(false);
            });

            it('draws the aggregate dashed when no relationship is traversable', () => {
                expect(parallelGraph([]).getEdgeAttribute(mockAliceToWorkstationEdgeId, 'dashed')).toBe(true);
            });
        });
    });
});

// BED-10952 updates the glyph and highlight color expectations to use Doodle tokens.
describe('getNodeGlyphs', () => {
    const themedOptions = {
        labels: {
            labelColor: '#1D1B20',
            backgroundColor: neutralColors.light[100],
            highlightedBackground: '#1A30FF',
            highlightedText: commonColors.white,
        },
        nodeBorderColor: '#1D1B20',
        glyph: {
            colors: {
                backgroundColor: '#1D1B20',
                color: commonColors.white,
            },
        },
    };

    const standardGlyphs = {
        TIER_ZERO: 'tierZero',
        TIER_ZERO_DARK: 'tierZeroDark',
        OWNED_OBJECT: 'owned',
        OWNED_OBJECT_DARK: 'ownedDark',
    };

    const tagGlyphs = { Tag_Tier_Zero: 'gem', owned: 'Tag_Owned', ownedGlyph: 'skull' };

    it('determines glyphs with the tier_managent_engine feature flag disabled', () => {
        const firstNodeGlyphs = getNodeGlyphs(
            testNodes[1],
            {
                theme: lightTheme,
                hideNodes: false,
                customIcons: {},
                darkMode: false,
                themedOptions,
                tagGlyphs,
                pzFeatureFlagEnabled: false,
            },
            standardGlyphs
        );

        expect(firstNodeGlyphs).toHaveLength(1);

        const firstNodeGlyph = firstNodeGlyphs[0];

        expect(firstNodeGlyph.location).toBe(GlyphLocation.TOP_RIGHT);
        expect(firstNodeGlyph.backgroundColor).toBe(themedOptions.glyph.colors.backgroundColor);
        expect(firstNodeGlyph.color).toBe(themedOptions.glyph.colors.color);
        expect(firstNodeGlyph.image).toBe('tierZero');

        const secondNodeGlyphs = getNodeGlyphs(
            testNodes[2],
            {
                theme: lightTheme,
                hideNodes: false,
                customIcons: {},
                darkMode: false,
                themedOptions,
                tagGlyphs,
                pzFeatureFlagEnabled: false,
            },
            standardGlyphs
        );

        expect(secondNodeGlyphs).toHaveLength(1);

        const secondNodeGlyph = secondNodeGlyphs[0];

        expect(secondNodeGlyph.location).toBe(GlyphLocation.BOTTOM_RIGHT);
        expect(secondNodeGlyph.backgroundColor).toBe(themedOptions.glyph.colors.backgroundColor);
        expect(secondNodeGlyph.color).toBe(themedOptions.glyph.colors.color);
        expect(secondNodeGlyph.image).toBe('owned');
    });

    it('determines glyphs with the tier_managent_engine feature flag enabled', () => {
        const firstNodeGlyphs = getNodeGlyphs(
            testNodes[1],
            {
                theme: lightTheme,
                hideNodes: false,
                customIcons: {},
                darkMode: false,
                themedOptions,
                tagGlyphs,
                pzFeatureFlagEnabled: true,
            },
            standardGlyphs
        );

        expect(firstNodeGlyphs).toHaveLength(1);

        const firstNodeGlyph = firstNodeGlyphs[0];

        expect(firstNodeGlyph.location).toBe(GlyphLocation.TOP_RIGHT);
        expect(firstNodeGlyph.backgroundColor).toBe(themedOptions.glyph.colors.backgroundColor);
        expect(firstNodeGlyph.color).toBe(themedOptions.glyph.colors.color);
        expect(firstNodeGlyph.image).toBe('gem');

        const secondNodeGlyphs = getNodeGlyphs(
            testNodes[2],
            {
                theme: lightTheme,
                hideNodes: false,
                customIcons: {},
                darkMode: false,
                themedOptions,
                tagGlyphs,
                pzFeatureFlagEnabled: true,
            },
            standardGlyphs
        );

        expect(secondNodeGlyphs).toHaveLength(1);

        const secondNodeGlyph = secondNodeGlyphs[0];

        expect(secondNodeGlyph.location).toBe(GlyphLocation.BOTTOM_RIGHT);
        expect(secondNodeGlyph.backgroundColor).toBe(themedOptions.glyph.colors.backgroundColor);
        expect(secondNodeGlyph.color).toBe(themedOptions.glyph.colors.color);
        expect(secondNodeGlyph.image).toBe('skull');
    });
});

describe('getCountGlyphImage', () => {
    it('renders the count text into an SVG data URL', () => {
        const image = getCountGlyphImage('10.1k', true);

        expect(image.startsWith('data:image/svg+xml')).toBe(true);
        expect(decodeURIComponent(image)).toContain('>10.1k</text>');
    });

    it('uses black text in dark mode and white text in light mode', () => {
        expect(decodeURIComponent(getCountGlyphImage('3', true))).toContain('fill="#000000"');
        expect(decodeURIComponent(getCountGlyphImage('3', false))).toContain('fill="#FFFFFF"');
    });

    it('returns the same string for the same arguments', () => {
        expect(getCountGlyphImage('300k', false)).toBe(getCountGlyphImage('300k', false));
    });
});
