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
import type { Meta, StoryObj } from '@storybook/react-vite';
import { TokenReference } from '../TokenReference';
import { ColorPalette } from './ColorPalette';

const meta = {
    title: 'Styleguide/Colors/Palette and presets',
    component: ColorPalette,
    parameters: { layout: 'fullscreen' },
} satisfies Meta<typeof ColorPalette>;

export default meta;
type Story = StoryObj<typeof meta>;

/** The sections most code needs, for the Docs page summary. Hidden from the sidebar. */
export const Essentials: Story = {
    tags: ['!dev'],
    args: { sections: ['Brand', 'Surfaces and elevation', 'Status'] },
};

export const PresetUtilities: Story = {
    name: 'All preset utilities',
    parameters: {
        docs: {
            description: {
                story: 'Every color utility the Doodle preset generates. A swatch split in two shows light mode on the left and dark mode on the right.',
            },
        },
    },
};

export const TokenReferenceTable: Story = {
    name: 'Token reference',
    render: () => <TokenReference />,
    parameters: {
        docs: {
            description: {
                story: 'Every CSS variable the plugin defines and the components that read it, in two tables: tokens that change with the theme, and tokens that are the same in both.',
            },
        },
    },
};
