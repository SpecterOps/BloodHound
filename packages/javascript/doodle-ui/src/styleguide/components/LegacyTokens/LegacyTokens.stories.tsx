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
import { LegacyTokens } from './LegacyTokens';

const meta = {
    title: 'Styleguide/Colors/Legacy tokens',
    component: LegacyTokens,
    parameters: {
        layout: 'fullscreen',
        docs: {
            description: {
                component:
                    'Each swatch shows light mode on the left and dark mode on the right. Before values are what the name resolved to before BED-11018 removed it. After values are read from the current tokens.',
            },
        },
    },
    // The args only seed the initial state, so remount when a control changes them.
    render: (args) => <LegacyTokens key={`${args.initialGroup}-${args.initialDifferencesOnly}`} {...args} />,
    argTypes: {
        initialGroup: {
            control: 'select',
            options: [
                'All',
                'Utility class',
                'Theme variable',
                'Component variable',
                'Never generated CSS',
                'Kept name, new color',
            ],
        },
    },
} satisfies Meta<typeof LegacyTokens>;

export default meta;
type Story = StoryObj<typeof meta>;

export const AllLegacyNames: Story = {};

export const UtilityClasses: Story = {
    args: { initialGroup: 'Utility class' },
};

export const ThemeVariables: Story = {
    args: { initialGroup: 'Theme variable' },
};

export const ComponentVariables: Story = {
    args: { initialGroup: 'Component variable' },
};

export const OnlyChanges: Story = {
    name: 'Only what changed',
    args: { initialDifferencesOnly: true },
};
