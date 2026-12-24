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

// These cover the Radix Dialog integration in Combobox.tsx, which depends on Radix internals
// (its dialog markup and its Escape handling) that a Radix or Base UI upgrade could change.

import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '../Dialog';
import { Combobox } from './Combobox';

const options = [
    { value: 'alpha', label: 'Alpha' },
    { value: 'beta', label: 'Beta' },
];

vi.stubGlobal(
    'ResizeObserver',
    class ResizeObserver {
        observe() {}
        unobserve() {}
        disconnect() {}
    }
);

afterEach(cleanup);

const getTrigger = () => screen.getByRole('combobox', { name: 'Select an option' });
const getSearch = () => screen.getByRole('combobox', { name: 'Search' });
const getDialog = () => screen.getByRole('dialog', { name: 'Pick a value' });

const renderInDialog = () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    const onDialogOpenChange = vi.fn();

    const Example = () => {
        const [value, setValue] = useState<string | null>(null);
        return (
            <Dialog open onOpenChange={onDialogOpenChange}>
                <DialogContent>
                    <DialogTitle>Pick a value</DialogTitle>
                    <DialogDescription>Choose one option.</DialogDescription>
                    <Combobox
                        options={options}
                        value={value}
                        onValueChange={(nextValue) => {
                            onValueChange(nextValue);
                            setValue(nextValue);
                        }}
                    />
                </DialogContent>
            </Dialog>
        );
    };

    render(<Example />);
    return { user, onValueChange, onDialogOpenChange };
};

describe('Combobox in a modal Radix Dialog', () => {
    it('mounts the popup inside the dialog content', async () => {
        const { user } = renderInDialog();
        await user.click(getTrigger());
        const listbox = await screen.findByRole('listbox');
        expect(getDialog()).toContainElement(listbox);
    });

    it('keeps the portal wrapper out of the dialog layout so the dialog does not resize', async () => {
        const { user } = renderInDialog();
        await user.click(getTrigger());
        const listbox = await screen.findByRole('listbox');
        const portalWrapper = [...getDialog().children].find((child) => child.contains(listbox));
        expect(portalWrapper).toHaveClass('contents');
    });

    it('takes focus and typing in the search box, and selects an option by click', async () => {
        const { user, onValueChange, onDialogOpenChange } = renderInDialog();
        await user.click(getTrigger());
        await waitFor(() => expect(getSearch()).toHaveFocus());

        await user.type(getSearch(), 'be');
        expect(screen.getAllByRole('option')).toHaveLength(1);
        await user.click(screen.getByRole('option', { name: 'Beta' }));

        expect(onValueChange).toHaveBeenCalledExactlyOnceWith('beta');
        expect(getTrigger()).toHaveTextContent('Beta');
        expect(getTrigger()).toHaveAttribute('aria-expanded', 'false');
        expect(onDialogOpenChange).not.toHaveBeenCalled();
    });

    it('closes only the combobox on Escape, then the dialog on a second Escape', async () => {
        const { user, onDialogOpenChange } = renderInDialog();
        await user.click(getTrigger());
        await waitFor(() => expect(getSearch()).toHaveFocus());

        await user.keyboard('{Escape}');
        expect(getTrigger()).toHaveAttribute('aria-expanded', 'false');
        expect(onDialogOpenChange).not.toHaveBeenCalled();

        await user.keyboard('{Escape}');
        expect(onDialogOpenChange).toHaveBeenCalledWith(false);
    });
});

describe('Combobox outside a dialog', () => {
    it('mounts the popup outside the trigger subtree', async () => {
        const user = userEvent.setup();
        const { container } = render(<Combobox options={options} onValueChange={vi.fn()} />);
        await user.click(getTrigger());
        const listbox = await screen.findByRole('listbox');
        expect(container).not.toContainElement(listbox);
        expect(listbox.closest('[role="dialog"][data-state]')).toBeNull();
    });
});
