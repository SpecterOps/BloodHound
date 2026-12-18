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
import { useState } from 'react';
import { Combobox, type ComboboxProps } from './Combobox';

const itemOptions = [
    { value: 'a', label: 'Menu Item A' },
    { value: 'b', label: 'Menu Item B' },
    { value: 'c', label: 'Menu Item C' },
    { value: 'd', label: 'Menu Item D' },
    { value: 'e', label: 'Menu Item E' },
    { value: 'f', label: 'Menu Item F' },
    { value: 'g', label: 'Menu Item G' },
    { value: 'h', label: 'Menu Item H' },
];

const ComboboxExample = (args: ComboboxProps) => {
    const [value, setValue] = useState(args.value);

    return (
        <div className='w-60'>
            <Combobox
                {...args}
                value={value}
                onValueChange={(nextValue) => {
                    setValue(nextValue);
                    args.onValueChange(nextValue);
                }}
            />
        </div>
    );
};

const meta = {
    title: 'Components/Combobox',
    component: Combobox,
    parameters: { layout: 'centered' },
    tags: ['autodocs'],
    argTypes: {
        variant: { control: 'radio', options: ['outlined', 'filled'] },
    },
    args: {
        options: itemOptions,
        value: null,
        onValueChange: () => {},
        placeholder: 'Select an item',
        searchPlaceholder: 'Search options',
    },
    render: (args) => <ComboboxExample {...args} />,
} satisfies Meta<typeof Combobox>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

const ExternalSearchExample = (args: ComboboxProps) => {
    const [query, setQuery] = useState('');
    const searchError = query.toLowerCase() === 'error' ? 'Search failed. Try again.' : undefined;
    const options = searchError
        ? args.options
        : args.options.filter((option) => option.label.toLowerCase().startsWith(query.toLowerCase()));

    return (
        <ComboboxExample
            {...args}
            options={options}
            onSearchValueChange={setQuery}
            shouldFilter={false}
            searchError={searchError}
        />
    );
};

export const ExternalSearch: Story = {
    parameters: {
        docs: {
            description: {
                story: 'Search matches from the start of the label. Enter “error” to see a failed search.',
            },
        },
    },
    render: (args) => <ExternalSearchExample {...args} />,
};

export const Error: Story = { args: { error: true } };

export const Disabled: Story = { args: { disabled: true } };

export const WithDisabledOption: Story = {
    args: { options: [{ value: 'disabled', label: 'Menu Item Disabled', disabled: true }, ...itemOptions] },
};

export const Loading: Story = { args: { isLoading: true } };

export const Empty: Story = { args: { options: [] } };

export const Variants: Story = {
    args: { value: 'a' },
    parameters: { controls: { exclude: ['variant'] } },
    render: (args) => (
        <div className='flex flex-col gap-4'>
            <ComboboxExample {...args} variant='outlined' />
            <ComboboxExample {...args} variant='filled' />
        </div>
    ),
};
