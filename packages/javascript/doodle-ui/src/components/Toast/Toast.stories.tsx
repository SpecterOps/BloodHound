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
import { Button } from '../Button';
import { Toaster } from './Toast';
import { toast, type ToastOptions } from './toastManager';

type ToastStoryArgs = ToastOptions & { label: string };

const ToastTrigger = ({ label, ...options }: ToastStoryArgs) => (
    <Button type='button' onClick={() => toast.add(options)}>
        {label}
    </Button>
);

const meta = {
    title: 'Components/Toast',
    component: ToastTrigger,
    decorators: [
        (Story) => (
            <>
                <Toaster />
                <Story />
            </>
        ),
    ],
    parameters: {
        layout: 'centered',
        docs: {
            // Each story gets its own iframe: toasts share one queue, so inline stories would each show every toast.
            story: { inline: false, iframeHeight: 240 },
            description: {
                component: [
                    'A short message that appears at the top-right of the screen and closes on its own.',
                    '',
                    'Mount `<Toaster />` once, at the top level of the app. Then call `toast.add(options)` from anywhere, including components and plain functions outside React. The toast queue lives in Doodle, so no Redux store, actions or reducer are needed. Mount only one `Toaster`: every mounted `Toaster` shows every toast. Toasts added while no `Toaster` is mounted are dropped, not queued.',
                    '',
                    '```tsx',
                    "import { Toaster, toast } from 'doodle-ui';",
                    '',
                    '<>',
                    '    <Toaster />',
                    '    <App />',
                    '</>;',
                    '',
                    "const id = toast.add({ type: 'success', title: 'Saved', description: 'Your changes were saved.' });",
                    'toast.close(id);',
                    '```',
                    '',
                    '**Auto-close timers pause while the window is unfocused**',
                    '',
                    "Toast timers pause when the window loses focus, so a toast never closes while nobody is looking at it. Each story on this page runs in its own iframe: after you click a button in one story, the toasts in the other stories stay open until you click back into them. Only the story you used last keeps counting down. A real app has a single window, so it isn't affected.",
                    '',
                    '**Migrating from notistack**',
                    '',
                    '| notistack / Redux | Doodle |',
                    '| --- | --- |',
                    '| `enqueueSnackbar(message, options)`, `addNotification`, `dispatch(addSnackbar(...))` | `toast.add({ description: message, ... })` |',
                    '| `key` | `id` |',
                    '| `variant` | `type` |',
                    '| `title` | `title` |',
                    '| `autoHideDuration` | `timeout` |',
                    '| `persist: true`, `autoHideDuration: null` | `timeout: 0` |',
                    '| `closeSnackbar(key)`, `dismissNotification(key)` | `toast.close(id)` |',
                    '| `onExited` | `onRemove` |',
                    '| `anchorOrigin` | Removed. Toasts always show at the top-right. |',
                    '| `SnackbarKey`, `OptionsObject` | `string`, `ToastOptions` |',
                ].join('\n'),
            },
        },
    },
    tags: ['autodocs'],
    argTypes: {
        label: { control: 'text', description: 'Story only: the text of the button that shows the toast.' },
        id: {
            control: 'text',
            description:
                'Identifies the toast. Adding a toast with the id of one already showing updates it instead of adding a second. Generated when omitted.',
        },
        type: {
            control: 'select',
            options: [undefined, 'success', 'info', 'warning', 'error', 'loading'],
            description: 'Sets the icon and colors, matching the Alert variants. Omit it for a default toast.',
        },
        title: { control: 'text', description: 'Optional heading.' },
        description: { control: 'text', description: 'The message.' },
        timeout: {
            control: 'number',
            description: 'Milliseconds before the toast closes on its own. `0` keeps it open until dismissed.',
            table: { defaultValue: { summary: '5000' } },
        },
        onClose: { control: false, description: 'Called when the toast starts closing.' },
        onRemove: { control: false, description: 'Called once the toast has been removed, after its exit animation.' },
        actionProps: {
            control: false,
            description: 'Optional action button: `{ children, onClick, disabled?, aria-label? }`.',
        },
    },
    args: {
        label: 'Show toast',
        description: 'Your changes were saved.',
    },
} satisfies Meta<typeof ToastTrigger>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const Success: Story = {
    args: { label: 'Show success', type: 'success', description: 'The report was generated.' },
};

export const Info: Story = {
    args: { label: 'Show info', type: 'info', description: 'A new version is available.' },
};

export const Warning: Story = {
    args: { label: 'Show warning', type: 'warning', description: 'Your session expires in 5 minutes.' },
};

export const ErrorType: Story = {
    name: 'Error',
    args: { label: 'Show error', type: 'error', description: 'The file could not be uploaded.' },
};

export const Types: Story = {
    parameters: {
        docs: {
            description: {
                story: 'Each `type` shows its own icon and Alert colors. Omit `type` for a default toast. Hover the stack to expand it.',
            },
        },
    },
    render: () => (
        <div className='flex flex-wrap gap-2'>
            <Button type='button' onClick={() => toast.add({ description: 'A default message.' })}>
                Default
            </Button>
            {(['success', 'info', 'warning', 'error'] as const).map((type) => (
                <Button key={type} type='button' onClick={() => toast.add({ type, description: `A ${type} message.` })}>
                    {type}
                </Button>
            ))}
        </div>
    ),
};

export const WithTitle: Story = {
    args: {
        label: 'Show toast with title',
        type: 'success',
        title: 'Event created',
        description: 'Sunday, December 3 at 9:00 AM',
    },
};

export const Persistent: Story = {
    args: {
        label: 'Show persistent toast',
        type: 'warning',
        title: 'Persistent',
        description: 'This toast stays open until you dismiss it.',
        timeout: 0,
    },
    parameters: {
        docs: { description: { story: 'A `timeout` of `0` keeps the toast open until it is dismissed.' } },
    },
};

export const Stacked: Story = {
    parameters: {
        docs: {
            description: {
                story: 'Toasts stack into a deck with the newest in front. Hover or focus the stack to expand it. Up to three show at once; older ones are hidden until the newer ones close.',
            },
        },
    },
    render: () => (
        <Button
            type='button'
            onClick={() => {
                toast.add({ type: 'info', description: 'First toast' });
                toast.add({ type: 'success', description: 'Second toast' });
                toast.add({ type: 'warning', description: 'Third toast' });
                toast.add({ type: 'error', title: 'Fourth toast', description: 'This one is the newest.' });
            }}>
            Show four toasts
        </Button>
    ),
};

export const DuplicateId: Story = {
    args: {
        label: 'Show toast with id "sync"',
        id: 'sync',
        type: 'info',
        description: 'Syncing. Click again: only one toast appears.',
    },
    parameters: {
        docs: {
            description: {
                story: 'Adding a toast with the id of one already showing updates it and restarts its timeout instead of adding a second toast.',
            },
        },
    },
};

export const WithAction: Story = {
    parameters: {
        docs: { description: { story: 'Use `actionProps` to render a button, such as "Undo".' } },
    },
    render: () => (
        <Button
            type='button'
            onClick={() => {
                const id = toast.add({
                    title: 'Rule deleted',
                    description: 'The rule was removed from the zone.',
                    actionProps: {
                        children: 'Undo',
                        onClick: () => {
                            toast.close(id);
                            toast.add({ type: 'success', description: 'Rule restored.' });
                        },
                    },
                });
            }}>
            Delete rule
        </Button>
    ),
};

const wait = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds));

export const PromiseToast: Story = {
    name: 'Promise',
    parameters: {
        docs: {
            description: {
                story: '`toast.promise` shows a loading toast, then updates the same toast with the success or error result.',
            },
        },
    },
    render: () => (
        <div className='flex gap-2'>
            <Button
                type='button'
                onClick={() =>
                    toast
                        .promise(
                            wait(2000).then(() => 'Quarterly report'),
                            {
                                loading: { title: 'Creating report', description: 'This can take a moment.' },
                                success: (name) => ({ title: 'Report created', description: `${name} is ready.` }),
                                error: 'The report could not be created.',
                            }
                        )
                        .catch(() => undefined)
                }>
                Create report
            </Button>
            <Button
                type='button'
                variant='secondary'
                onClick={() =>
                    toast
                        .promise(
                            wait(2000).then(() => {
                                throw new Error('Network error');
                            }),
                            {
                                loading: 'Uploading file',
                                success: 'File uploaded',
                                error: (error) => ({
                                    title: 'Upload failed',
                                    description: error instanceof Error ? error.message : 'Unknown error',
                                }),
                            }
                        )
                        .catch(() => undefined)
                }>
                Upload (fails)
            </Button>
        </div>
    ),
};

export const CloseAll: Story = {
    parameters: {
        docs: {
            description: {
                story: 'Calling `toast.close()` with no id closes every toast.',
            },
        },
    },
    render: () => (
        <div className='flex items-center gap-2'>
            <Button type='button' onClick={() => toast.add({ description: 'Persistent toast', timeout: 0 })}>
                Add persistent toast
            </Button>
            <Button type='button' variant='secondary' onClick={() => toast.close()}>
                Close all
            </Button>
        </div>
    ),
};
