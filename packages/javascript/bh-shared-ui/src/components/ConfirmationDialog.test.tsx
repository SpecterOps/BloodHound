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

import { act, fireEvent } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { cleanup, render, screen, waitFor } from '../test-utils';
import ConfirmationDialog from './ConfirmationDialog';

describe('ConfirmationDialog', () => {
    const user = userEvent.setup();
    const testonCancel = vi.fn();
    const testOnConfirm = vi.fn();

    beforeEach(async () => {
        vi.clearAllMocks();
        render(
            <ConfirmationDialog
                open={true}
                onConfirm={testOnConfirm}
                onCancel={testonCancel}
                text='text-test'
                title='title-test'
            />
        );
        await waitFor(() => expect(screen.queryByRole('progressbar')).not.toBeInTheDocument());
    });

    it('should display correctly', () => {
        expect(screen.queryByText('text-test')).toBeInTheDocument();
        expect(screen.queryByText('title-test')).toBeInTheDocument();
        expect(screen.getByRole('dialog', { name: 'title-test' })).toHaveAccessibleDescription('text-test');
        expect(screen.getByRole('button', { name: /cancel/i })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: /confirm/i })).toBeInTheDocument();
    });

    it('should fire Cancel once with false', async () => {
        await user.click(screen.getByRole('button', { name: /cancel/i }));

        expect(testonCancel).toHaveBeenCalledTimes(1);
        expect(testOnConfirm).toHaveBeenCalledTimes(0);
    });

    it('should fire Confirm once with true', async () => {
        await user.click(screen.getByRole('button', { name: /confirm/i }));

        expect(testonCancel).toHaveBeenCalledTimes(0);
        expect(testOnConfirm).toHaveBeenCalledTimes(1);
    });

    it('cancels from the backdrop when idle', async () => {
        cleanup();
        const props = {
            onConfirm: testOnConfirm,
            onCancel: testonCancel,
            text: 'text-test',
            title: 'title-test',
        };
        const { rerender } = render(<ConfirmationDialog {...props} open isLoading />);
        const backdrop = screen.getByRole('dialog', { name: 'title-test' }).previousElementSibling!;

        await user.click(backdrop);
        expect(testonCancel).not.toHaveBeenCalled();

        rerender(<ConfirmationDialog {...props} open />);
        await user.click(backdrop);
        expect(testonCancel).toHaveBeenCalledTimes(1);
        expect(testOnConfirm).not.toHaveBeenCalled();
    });

    it('keeps the dialog open when Escape dismissal is disabled', async () => {
        cleanup();
        render(
            <ConfirmationDialog
                open
                onConfirm={testOnConfirm}
                onCancel={testonCancel}
                text='text-test'
                title='title-test'
                canDismissOnEscape={false}
            />
        );
        await user.keyboard('{Escape}');

        expect(testonCancel).not.toHaveBeenCalled();
        expect(screen.getByRole('dialog', { name: 'title-test' })).toBeVisible();
    });

    it('uses a custom accessible description when provided', () => {
        cleanup();
        render(
            <ConfirmationDialog
                open
                onConfirm={testOnConfirm}
                onCancel={testonCancel}
                text={
                    <>
                        <p id='schedule-warning'>A short description</p>
                        <button type='button'>Retry</button>
                    </>
                }
                title='Delete schedule?'
                aria-describedby='schedule-warning'
            />
        );

        expect(screen.getByRole('dialog', { name: 'Delete schedule?' })).toHaveAccessibleDescription(
            'A short description'
        );
        expect(screen.getByRole('button', { name: 'Retry' })).toBeVisible();
    });

    it('dismisses on Escape by default when idle and restores focus on close', async () => {
        cleanup();
        const restoreFocus = vi.fn();
        const props = {
            title: 'Delete schedule?',
            text: 'A short description',
            onConfirm: testOnConfirm,
            onCancel: testonCancel,
            onRestoreFocus: restoreFocus,
        };
        const { rerender } = render(<ConfirmationDialog {...props} open isLoading />);

        await user.keyboard('{Escape}');
        expect(testonCancel).not.toHaveBeenCalled();

        rerender(<ConfirmationDialog {...props} open />);
        await user.keyboard('{Escape}');
        expect(testonCancel).toHaveBeenCalledTimes(1);

        rerender(<ConfirmationDialog {...props} open={false} />);
        await waitFor(() => expect(restoreFocus).toHaveBeenCalledTimes(1));
    });

    it.each(['cancel', 'confirm'])('cancels the %s reset timer on unmount', (action) => {
        vi.useFakeTimers();
        try {
            const setTimeoutSpy = vi.spyOn(globalThis, 'setTimeout');
            const clearTimeoutSpy = vi.spyOn(globalThis, 'clearTimeout');
            fireEvent.click(screen.getByRole('button', { name: new RegExp(action, 'i') }));
            const resetCall = setTimeoutSpy.mock.calls.findIndex(([, delay]) => delay === 1000);
            expect(resetCall).toBeGreaterThanOrEqual(0);
            const timer = setTimeoutSpy.mock.results[resetCall].value;

            cleanup();
            expect(clearTimeoutSpy).toHaveBeenCalledWith(timer);
        } finally {
            vi.restoreAllMocks();
            vi.useRealTimers();
        }
    });

    it('does not clear a new reply when reopened before the reset timer fires', () => {
        cleanup();
        const props = {
            open: true,
            onConfirm: testOnConfirm,
            onCancel: testonCancel,
            text: 'text-test',
            title: 'title-test',
            challengeText: 'delete',
        };
        const { rerender } = render(<ConfirmationDialog {...props} />);
        fireEvent.change(screen.getByTestId('confirmation-dialog_challenge-text'), { target: { value: 'delete' } });
        vi.useFakeTimers();
        try {
            fireEvent.click(screen.getByRole('button', { name: /cancel/i }));
            rerender(<ConfirmationDialog {...props} open={false} />);
            rerender(<ConfirmationDialog {...props} />);
            const input = screen.getByTestId('confirmation-dialog_challenge-text');
            expect(input).toHaveValue('');
            fireEvent.change(input, { target: { value: 'new reply' } });
            act(() => vi.advanceTimersByTime(1000));
            expect(input).toHaveValue('new reply');
        } finally {
            cleanup();
            vi.useRealTimers();
        }
    });

    it('should disable confirmation while keeping Cancel available when isConfirmDisabled is true', async () => {
        cleanup();
        render(
            <ConfirmationDialog
                open={true}
                onConfirm={testOnConfirm}
                onCancel={testonCancel}
                text='text-test'
                title='title-test'
                isConfirmDisabled={true}
            />
        );

        const confirmButton = screen.getByTestId('confirmation-dialog_button-yes');
        const cancelButton = screen.getByTestId('confirmation-dialog_button-no');

        expect(confirmButton).toBeDisabled();
        await user.click(confirmButton);
        expect(testOnConfirm).not.toHaveBeenCalled();

        expect(cancelButton).toBeEnabled();
        await user.click(cancelButton);
        expect(testonCancel).toHaveBeenCalledTimes(1);
    });

    it.each([
        { reply: 'DELETE', matches: true },
        { reply: 'incorrect', matches: false },
    ])(
        'should require a matching challenge after enabling confirmation (reply: $reply)',
        async ({ reply, matches }) => {
            cleanup();
            const props = {
                open: true,
                onConfirm: testOnConfirm,
                onCancel: testonCancel,
                text: 'text-test',
                title: 'title-test',
                challengeText: 'delete',
            };
            const { rerender } = render(<ConfirmationDialog {...props} isConfirmDisabled={true} />);
            const confirmButton = screen.getByTestId('confirmation-dialog_button-yes');

            await user.type(screen.getByTestId('confirmation-dialog_challenge-text'), reply);
            expect(confirmButton).toBeDisabled();
            await user.click(confirmButton);
            expect(testOnConfirm).not.toHaveBeenCalled();

            rerender(<ConfirmationDialog {...props} isConfirmDisabled={false} />);

            if (matches) expect(confirmButton).toBeEnabled();
            else expect(confirmButton).toBeDisabled();
            await user.click(confirmButton);
            expect(testOnConfirm).toHaveBeenCalledTimes(matches ? 1 : 0);
        }
    );

    it('should render custom button text and icons on the left', async () => {
        cleanup();
        render(
            <ConfirmationDialog
                open={true}
                onConfirm={testOnConfirm}
                onCancel={testonCancel}
                text='text-test'
                title='title-test'
                cancelText='Go back'
                confirmText='Continue'
                cancelIcon={<svg data-testid='cancel-icon' />}
                confirmIcon={<svg data-testid='confirm-icon' />}
            />
        );
        await waitFor(() => expect(screen.queryByRole('progressbar')).not.toBeInTheDocument());

        const cancelButton = screen.getByTestId('confirmation-dialog_button-no');
        const confirmButton = screen.getByTestId('confirmation-dialog_button-yes');

        expect(cancelButton).toHaveTextContent('Go back');
        expect(confirmButton).toHaveTextContent('Continue');
        expect(cancelButton.firstChild).toHaveAttribute('data-testid', 'cancel-icon');
        expect(confirmButton.firstChild).toHaveAttribute('data-testid', 'confirm-icon');
    });

    it('should render custom button icons on the right', async () => {
        cleanup();
        render(
            <ConfirmationDialog
                open={true}
                onConfirm={testOnConfirm}
                onCancel={testonCancel}
                text='text-test'
                title='title-test'
                cancelIcon={<svg data-testid='cancel-icon' />}
                confirmIcon={<svg data-testid='confirm-icon' />}
                iconPosition='right'
            />
        );
        await waitFor(() => expect(screen.queryByRole('progressbar')).not.toBeInTheDocument());

        const cancelButton = screen.getByTestId('confirmation-dialog_button-no');
        const confirmButton = screen.getByTestId('confirmation-dialog_button-yes');

        expect(cancelButton.lastChild).toHaveAttribute('data-testid', 'cancel-icon');
        expect(confirmButton.lastChild).toHaveAttribute('data-testid', 'confirm-icon');
    });
});
