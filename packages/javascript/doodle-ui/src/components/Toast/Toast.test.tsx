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

import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useEffect } from 'react';
import { Toaster, type ToasterProps } from './Toast';
import { toast, type ToastActionProps, type ToastOptions } from './toastManager';

const renderToaster = (props: ToasterProps = {}) => render(<Toaster {...props} />);

const addToast = (options: Parameters<typeof toast.add>[0]) => {
    let id = '';
    act(() => {
        id = toast.add(options);
    });
    return id;
};

const advance = (milliseconds: number) =>
    act(() => {
        vi.advanceTimersByTime(milliseconds);
    });

const getToasts = () => screen.queryAllByRole('dialog');

describe('Toast', () => {
    beforeEach(() => {
        vi.useFakeTimers({ shouldAdvanceTime: true });
    });

    afterEach(() => {
        vi.useRealTimers();
    });

    it('renders the title and description', () => {
        renderToaster();

        addToast({ title: 'Event created', description: 'Sunday at 9:00 AM' });

        const toastElement = screen.getByRole('dialog', { name: 'Event created' });
        expect(toastElement).toHaveTextContent('Sunday at 9:00 AM');
        expect(toastElement).toHaveAccessibleDescription('Sunday at 9:00 AM');
    });

    it.each([
        ['success', 'bg-success-fill', 'text-success', 'app-icon-circle-check'],
        ['info', 'bg-info-fill', 'text-info', 'app-icon-info'],
        ['warning', 'bg-warning-fill', 'text-warning', 'app-icon-warning'],
        ['error', 'bg-error-fill', 'text-error-strong', 'app-icon-error'],
        [undefined, 'bg-indeterminate-fill', 'text-inverse', 'app-icon-info'],
    ] as const)('renders the %s type with its Alert styling and icon', (type, fillClass, textClass, iconName) => {
        renderToaster();

        addToast({ type, description: 'Message' });

        // Error toasts are alertdialogs, hidden from assistive tech until focused (see the announcements tests).
        const toastElement = screen.getByRole(type === 'error' ? 'alertdialog' : 'dialog', { hidden: true });
        expect(toastElement).toHaveClass(fillClass);
        expect(toastElement.querySelector(`.${fillClass}`)).toHaveClass(textClass);
        expect(toastElement).toHaveTextContent(iconName);
    });

    it('renders a loading spinner for the loading type', () => {
        renderToaster();

        addToast({ type: 'loading', description: 'Saving' });

        expect(screen.getByRole('dialog').querySelector('.LoadingSpinner svg.animate-loading-spinner')).not.toBeNull();
    });

    it('does not give the toast content a second alert role', () => {
        renderToaster();

        addToast({ description: 'Message' });

        expect(screen.getByRole('dialog').querySelector('[role="alert"]')).toBeNull();
    });

    describe('duration', () => {
        it('closes after 5 seconds by default', async () => {
            renderToaster();

            addToast({ description: 'Message' });
            advance(4900);
            expect(getToasts()).toHaveLength(1);

            advance(200);
            await waitFor(() => expect(getToasts()).toHaveLength(0));
        });

        it.each([
            ['default', 5000],
            ['long', 15_000],
        ] as const)('closes a %s toast after %i ms', async (duration, milliseconds) => {
            renderToaster();

            addToast({ description: 'Message', duration });
            advance(milliseconds - 100);
            expect(getToasts()).toHaveLength(1);

            advance(200);
            await waitFor(() => expect(getToasts()).toHaveLength(0));
        });

        it('keeps a persistent toast open until it is dismissed', async () => {
            const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
            renderToaster();

            addToast({ description: 'Message', duration: 'persistent' });
            advance(60_000);
            expect(getToasts()).toHaveLength(1);

            await user.click(screen.getByRole('button', { name: 'Dismiss notification' }));
            await waitFor(() => expect(getToasts()).toHaveLength(0));
        });

        it('defaults a toast with an action to long', async () => {
            renderToaster();

            addToast({ description: 'Deleted', actionProps: { children: 'Undo', onClick: vi.fn() } });
            advance(14_900);
            expect(getToasts()).toHaveLength(1);

            advance(200);
            await waitFor(() => expect(getToasts()).toHaveLength(0));
        });

        it('lets a toast with an action use another duration', async () => {
            renderToaster();

            addToast({
                description: 'Deleted',
                duration: 'default',
                actionProps: { children: 'Undo', onClick: vi.fn() },
            });
            advance(5100);

            await waitFor(() => expect(getToasts()).toHaveLength(0));
        });

        it('changes the duration with update', async () => {
            renderToaster();

            const id = addToast({ description: 'Message' });
            act(() => toast.update(id, { duration: 'persistent' }));
            advance(60_000);

            expect(getToasts()).toHaveLength(1);
        });
    });

    describe('announcements', () => {
        it('gives an error toast the alertdialog role and announces it assertively', () => {
            renderToaster();

            addToast({ type: 'error', title: 'Upload failed', description: 'The file is too large.' });

            // Base UI announces a high-priority toast through a visually hidden alert, and hides the alertdialog
            // itself from assistive tech until the toasts have focus, so it is not read twice.
            expect(screen.getByRole('alert')).toHaveTextContent('Upload failedThe file is too large.');
            const errorToast = screen.getByRole('alertdialog', { hidden: true });
            expect(errorToast).toHaveTextContent('Upload failed');
            expect(errorToast).toHaveAttribute('aria-hidden', 'true');
            expect(screen.queryByRole('dialog', { hidden: true })).not.toBeInTheDocument();
        });

        it('exposes an error toast to assistive tech once the toasts have focus', async () => {
            const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
            renderToaster();

            addToast({ type: 'error', title: 'Upload failed', description: 'The file is too large.' });
            await user.keyboard('{F6}');

            expect(screen.getByRole('alertdialog', { name: 'Upload failed' })).toBeInTheDocument();
        });

        it.each([['success'], ['info'], ['warning'], [undefined]] as const)(
            'announces a %s toast politely with the dialog role',
            (type) => {
                renderToaster();

                addToast({ type, description: 'Message' });

                expect(screen.getByRole('dialog')).toBeInTheDocument();
                expect(screen.queryByRole('alertdialog', { hidden: true })).not.toBeInTheDocument();
                expect(screen.queryByRole('alert')).not.toBeInTheDocument();
                expect(screen.getByRole('region', { name: 'Notifications' })).toHaveAttribute('aria-live', 'polite');
            }
        );

        it('switches to the alertdialog role when a toast is updated to an error', () => {
            renderToaster();

            const id = addToast({ type: 'info', description: 'Uploading' });
            act(() => toast.update(id, { type: 'error', description: 'Upload failed' }));

            expect(screen.getByRole('alertdialog', { hidden: true })).toHaveTextContent('Upload failed');
            expect(screen.getByRole('alert')).toHaveTextContent('Upload failed');
        });
    });

    it('drops slide transitions when the user prefers reduced motion', () => {
        renderToaster();

        addToast({ description: 'Message' });

        expect(screen.getByRole('dialog')).toHaveClass(
            'motion-reduce:[transition:opacity_200ms]',
            'motion-reduce:data-[starting-style]:opacity-0',
            'motion-reduce:data-[ending-style]:opacity-0'
        );
    });

    it('updates a toast in place when added again with the same id', () => {
        renderToaster();

        addToast({ id: 'upload', description: 'First' });
        addToast({ id: 'upload', description: 'Second' });

        expect(getToasts()).toHaveLength(1);
        expect(getToasts()[0]).toHaveTextContent('Second');
    });

    it('closes one toast by id', async () => {
        renderToaster();

        const firstId = addToast({ title: 'First' });
        addToast({ title: 'Second' });
        act(() => toast.close(firstId));

        await waitFor(() => expect(getToasts()).toHaveLength(1));
        expect(screen.getByRole('dialog', { name: 'Second' })).toBeInTheDocument();
    });

    it('closes every toast when close is called without an id', async () => {
        renderToaster();

        addToast({ title: 'First' });
        addToast({ title: 'Second' });
        act(() => toast.close());

        await waitFor(() => expect(getToasts()).toHaveLength(0));
    });

    it('calls onClose when closing starts and onRemove once the toast is removed', async () => {
        const onClose = vi.fn();
        const onRemove = vi.fn();
        renderToaster();

        const id = addToast({ description: 'Message', onClose, onRemove });
        act(() => toast.close(id));

        expect(onClose).toHaveBeenCalledTimes(1);
        await waitFor(() => expect(onRemove).toHaveBeenCalledTimes(1));
        expect(getToasts()).toHaveLength(0);
    });

    it('updates a toast', () => {
        renderToaster();

        const id = addToast({ type: 'info', description: 'Uploading' });
        act(() => toast.update(id, { type: 'success', description: 'Uploaded' }));

        const toastElement = screen.getByRole('dialog');
        expect(toastElement).toHaveTextContent('Uploaded');
        expect(toastElement).toHaveClass('bg-success-fill');
    });

    it('moves a promise toast from loading to success', async () => {
        renderToaster();
        let resolvePromise: (value: string) => void = () => undefined;
        const pending = new Promise<string>((resolve) => {
            resolvePromise = resolve;
        });

        act(() => {
            void toast.promise(pending, {
                loading: 'Saving',
                success: (result) => ({ description: `Saved ${result}` }),
                error: 'Failed',
            });
        });
        expect(screen.getByRole('dialog')).toHaveTextContent('Saving');

        await act(async () => {
            resolvePromise('report');
            await pending;
        });

        await waitFor(() => expect(screen.getByRole('dialog')).toHaveTextContent('Saved report'));
        expect(screen.getByRole('dialog')).toHaveClass('bg-success-fill');
    });

    describe('promise toasts', () => {
        const deferred = <Value,>() => {
            let resolve: (value: Value) => void = () => undefined;
            let reject: (reason: unknown) => void = () => undefined;
            const promise = new Promise<Value>((resolvePromise, rejectPromise) => {
                resolve = resolvePromise;
                reject = rejectPromise;
            });
            return { promise, resolve, reject };
        };

        it('keeps the loading toast open until the promise settles', async () => {
            renderToaster();
            const { promise, resolve } = deferred<string>();

            act(() => {
                void toast.promise(promise, { loading: 'Saving', success: 'Saved', error: 'Failed' });
            });
            advance(60_000);
            expect(screen.getByRole('dialog')).toHaveTextContent('Saving');

            await act(async () => {
                resolve('done');
                await promise;
            });
            await waitFor(() => expect(screen.getByRole('dialog')).toHaveTextContent('Saved'));
        });

        it('applies duration to the success toast', async () => {
            renderToaster();
            const { promise, resolve } = deferred<string>();

            act(() => {
                void toast.promise(promise, {
                    loading: 'Saving',
                    success: () => ({ description: 'Saved', duration: 'long' }),
                    error: 'Failed',
                });
            });
            await act(async () => {
                resolve('done');
                await promise;
            });

            advance(14_900);
            expect(screen.getByRole('dialog')).toHaveTextContent('Saved');
            advance(200);
            await waitFor(() => expect(getToasts()).toHaveLength(0));
        });

        it('closes the success toast after 5 seconds when no duration is given', async () => {
            renderToaster();
            const { promise, resolve } = deferred<string>();

            act(() => {
                void toast.promise(promise, { loading: 'Saving', success: 'Saved', error: 'Failed' });
            });
            await act(async () => {
                resolve('done');
                await promise;
            });

            advance(5100);
            await waitFor(() => expect(getToasts()).toHaveLength(0));
        });

        it('applies duration to the error toast and announces it assertively', async () => {
            renderToaster();
            const { promise, reject } = deferred<string>();

            act(() => {
                toast
                    .promise(promise, {
                        loading: 'Saving',
                        success: 'Saved',
                        error: { title: 'Save failed', description: 'Try again.', duration: 'persistent' },
                    })
                    .catch(() => undefined);
            });
            await act(async () => {
                reject(new Error('Network'));
                await promise.catch(() => undefined);
            });

            await waitFor(() =>
                expect(screen.getByRole('alertdialog', { hidden: true })).toHaveTextContent('Save failed')
            );
            advance(60_000);
            expect(screen.getByRole('alertdialog', { hidden: true })).toBeInTheDocument();
        });
    });

    it('rejects an action without an accessible name and a toast without content at compile time', () => {
        const onClick = vi.fn();
        // @ts-expect-error A non-string action label needs an aria-label.
        const unnamedAction: ToastActionProps = { children: <span>Undo</span>, onClick };
        const namedAction: ToastActionProps = { children: <span>Undo</span>, onClick, 'aria-label': 'Undo' };
        // @ts-expect-error A toast needs a title or a description.
        const emptyToast: ToastOptions = { type: 'success' };

        expect([unnamedAction, namedAction, emptyToast]).toHaveLength(3);
    });

    it('renders an action button', async () => {
        const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
        const onClick = vi.fn();
        renderToaster();

        addToast({ description: 'Deleted', actionProps: { children: 'Undo', onClick } });
        await user.click(screen.getByRole('button', { name: 'Undo' }));

        expect(onClick).toHaveBeenCalledTimes(1);
    });

    it('shows toasts added from a plain function outside React', () => {
        const notifySaved = () => toast.add({ description: 'Saved' });
        renderToaster();

        act(() => {
            notifySaved();
        });

        expect(screen.getByRole('dialog')).toHaveTextContent('Saved');
    });

    it('drops a toast that was added while no Toaster was mounted', () => {
        addToast({ description: 'Early toast', duration: 'persistent' });

        renderToaster();

        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });

    describe('toasts added while the Toaster is mounting', () => {
        const AddsToastOnMount = ({ options }: { options: Parameters<typeof toast.add>[0] }) => {
            useEffect(() => {
                toast.add(options);
            }, [options]);
            return null;
        };
        const earlyToast: ToastOptions = {
            title: 'From effect',
            description: 'Added on mount',
            duration: 'persistent',
        };

        it('shows a toast added by a mount effect of a component rendered before the Toaster', () => {
            render(
                <>
                    <AddsToastOnMount options={earlyToast} />
                    <Toaster />
                </>
            );

            expect(screen.getByRole('dialog', { name: 'From effect' })).toBeInTheDocument();
        });

        it('shows a toast added by a mount effect of a component rendered after the Toaster', () => {
            render(
                <>
                    <Toaster />
                    <AddsToastOnMount options={earlyToast} />
                </>
            );

            expect(screen.getByRole('dialog', { name: 'From effect' })).toBeInTheDocument();
        });

        it('keeps the id of a buffered toast so it can be closed afterwards', () => {
            let id = '';
            const AddsAndRemembers = () => {
                useEffect(() => {
                    id = toast.add(earlyToast);
                }, []);
                return null;
            };
            render(
                <>
                    <AddsAndRemembers />
                    <Toaster />
                </>
            );
            expect(screen.getByRole('dialog')).toBeInTheDocument();

            act(() => toast.close(id));

            return waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
        });
    });

    describe('Toaster props', () => {
        const getViewport = () => screen.getByRole('region', { name: 'Notifications' });

        it('places the viewport at the top-right above other overlays by default', () => {
            renderToaster();
            addToast({ description: 'Hello' });

            expect(getViewport()).toHaveClass('fixed', 'top-4', 'right-4', 'z-[1601]');
        });

        it('merges className into the viewport', () => {
            renderToaster({ className: 'z-[2000]' });
            addToast({ description: 'Hello' });

            expect(getViewport()).toHaveClass('z-[2000]');
            expect(getViewport()).not.toHaveClass('z-[1601]');
        });

        it('limits how many toasts show at once with limit', () => {
            renderToaster({ limit: 2 });
            for (let index = 0; index < 4; index++) addToast({ description: `Toast ${index}`, duration: 'persistent' });

            const limitedToasts = screen
                .queryAllByRole('dialog', { hidden: true })
                .filter((element) => element.hasAttribute('data-limited'));
            expect(limitedToasts).toHaveLength(2);
        });
    });
});
