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

import { Toast as BaseUIToast } from '@base-ui/react/toast';
import type { ReactNode } from 'react';

export const DEFAULT_TOAST_TIMEOUT = 5000;

const TOAST_TYPES = ['success', 'info', 'warning', 'error', 'loading'] as const;

/** Sets the toast's icon and colors. Omit it for a default toast. */
export type ToastType = (typeof TOAST_TYPES)[number];

/** An optional button rendered in the toast, such as "Undo". */
export type ToastActionProps = {
    children: ReactNode;
    onClick: VoidFunction;
    disabled?: boolean;
    /** Accessible name for the button. Required in practice when `children` is not a string. */
    'aria-label'?: string;
};

export type ToastOptions = {
    /** Identifies the toast. Adding a toast with the id of one already showing updates it instead of adding a second. */
    id?: string;
    type?: ToastType;
    title?: ReactNode;
    description?: ReactNode;
    /** Milliseconds before the toast closes on its own. `0` keeps it open until it is dismissed. */
    timeout?: number;
    /** Called when the toast starts closing. */
    onClose?: VoidFunction;
    /** Called once the toast has been removed, after its exit animation. */
    onRemove?: VoidFunction;
    actionProps?: ToastActionProps;
};

export type ToastUpdateOptions = Partial<Omit<ToastOptions, 'id'>>;

export type ToastPromiseOptions<Value> = {
    loading: string | ToastUpdateOptions;
    success: string | ToastUpdateOptions | ((result: Value) => string | ToastUpdateOptions);
    error: string | ToastUpdateOptions | ((error: unknown) => string | ToastUpdateOptions);
};

export type ToastManager = {
    /** Shows a toast and returns its id. */
    add: (options: ToastOptions) => string;
    /** Closes the toast with this id, or every toast when no id is given. */
    close: (id?: string) => void;
    update: (id: string, options: ToastUpdateOptions) => void;
    /** Shows a loading toast that turns into a success or error toast when the promise settles. */
    promise: <Value>(promise: Promise<Value>, options: ToastPromiseOptions<Value>) => Promise<Value>;
};

const baseManager = BaseUIToast.createToastManager();

/**
 * Base UI subscribes in a passive effect, which runs after the effects of components rendered before the `Toaster`.
 * A toast added from such an effect would be dropped, so calls made while a `Toaster` has rendered but not yet
 * subscribed are held here and replayed on subscribe. With no `Toaster` mounted, toasts are still dropped.
 */
const pendingCalls: VoidFunction[] = [];
let renderedToasters = 0;
let subscribedToasters = 0;
let pendingIdCounter = 0;

const isAwaitingSubscription = () => renderedToasters > 0 && subscribedToasters === 0;

/** Internal: the queue shared by `toast` and `Toaster`. Pass it to the Base UI provider. */
export const toastManager: typeof baseManager = {
    ...baseManager,
    ' subscribe': (listener) => {
        const unsubscribe = baseManager[' subscribe'](listener);
        subscribedToasters += 1;
        pendingCalls.splice(0).forEach((call) => call());
        return () => {
            subscribedToasters -= 1;
            unsubscribe();
        };
    },
};

/** Internal: call from a layout effect of `Toaster`, which runs before any passive effect. Returns the cleanup. */
export const registerRenderedToaster = (): VoidFunction => {
    renderedToasters += 1;
    return () => {
        renderedToasters -= 1;
        if (renderedToasters === 0) pendingCalls.length = 0;
    };
};

/**
 * Shows, updates and closes toasts. Works anywhere, including outside React components.
 * Toasts appear while a `Toaster` is mounted; toasts added with none mounted are dropped.
 */
export const toast: ToastManager = {
    add: (options) => {
        if (!isAwaitingSubscription()) return baseManager.add(options);
        const id = options.id ?? `doodle-toast-pending-${pendingIdCounter++}`;
        pendingCalls.push(() => baseManager.add({ ...options, id }));
        return id;
    },
    close: (id) => {
        if (!isAwaitingSubscription()) return baseManager.close(id);
        pendingCalls.push(() => baseManager.close(id));
    },
    update: (id, options) => {
        if (!isAwaitingSubscription()) return baseManager.update(id, options);
        pendingCalls.push(() => baseManager.update(id, options));
    },
    promise: (promise, options) => {
        if (!isAwaitingSubscription()) return baseManager.promise(promise, options);
        pendingCalls.push(() => baseManager.promise(promise, options));
        return promise;
    },
};

export const isToastType = (type: string | undefined): type is ToastType =>
    TOAST_TYPES.some((toastType) => toastType === type);
