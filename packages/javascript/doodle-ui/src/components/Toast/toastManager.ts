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

const TOAST_TYPES = ['success', 'info', 'warning', 'error', 'loading'] as const;

/** Sets the toast's icon and colors. Omit it for a default toast. */
export type ToastType = (typeof TOAST_TYPES)[number];

/**
 * How long the toast stays open before it closes on its own. Timers pause while the pointer is over the toasts,
 * while they have focus and while the window is unfocused.
 * - `default`: about 5 seconds.
 * - `long`: about 15 seconds. The default for a toast with an action, so users have time to reach it.
 * - `persistent`: stays open until it is dismissed.
 */
export type ToastDuration = 'default' | 'long' | 'persistent';

/** Milliseconds for each duration. `0` keeps the toast open until it is dismissed. */
export const TOAST_DURATION_MS = {
    default: 5000,
    long: 15_000,
    persistent: 0,
} as const satisfies Record<ToastDuration, number>;

type ToastActionBaseProps = {
    onClick: VoidFunction;
    disabled?: boolean;
};

/**
 * An optional button rendered in the toast, such as "Undo". When `children` is not a string, `aria-label` is
 * required so the button has an accessible name.
 */
export type ToastActionProps = ToastActionBaseProps &
    ({ children: string; 'aria-label'?: string } | { children: ReactNode; 'aria-label': string });

/** A toast needs a title, a description or both. */
type ToastContent =
    | { title: NonNullable<ReactNode>; description?: ReactNode }
    | { title?: ReactNode; description: NonNullable<ReactNode> };

type ToastSharedOptions = {
    /** An optional button rendered in the toast, such as "Undo". */
    actionProps?: ToastActionProps;
    /** Defaults to `long` when the toast has an action, otherwise to `default`. */
    duration?: ToastDuration;
    /** Called when the toast starts closing. */
    onClose?: VoidFunction;
    /** Called once the toast has been removed, after its exit animation. */
    onRemove?: VoidFunction;
    /** Sets the toast's icon and colors. Omit it for a default toast. */
    type?: ToastType;
};

/** Options for a toast. Its `type` defaults to `info`. Its `duration` defaults to `long` when it has an action, otherwise to `default`. */
export type ToastOptions = ToastContent &
    ToastSharedOptions & {
        /** Identifies the toast. Adding a toast with the id of one already showing updates it instead of adding a second. */
        id?: string;
    };

/** Changes to a toast. Its timer changes only when `duration` is given. */
export type ToastUpdateOptions = ToastSharedOptions & {
    title?: ReactNode;
    description?: ReactNode;
};

/** The loading toast stays open until the promise settles, so it takes no `type` or `duration`. */
export type ToastPromiseLoadingOptions = Omit<ToastUpdateOptions, 'type' | 'duration'>;

/** The toast shown once the promise settles. Its `type` is set to `success` or `error`. */
export type ToastPromiseResultOptions = Omit<ToastUpdateOptions, 'type'>;

/** Options for a toast shown while a promise is pending, and for the toast shown once it settles. */
export type ToastPromiseOptions<Value> = {
    loading: string | ToastPromiseLoadingOptions;
    success: string | ToastPromiseResultOptions | ((result: Value) => string | ToastPromiseResultOptions);
    error: string | ToastPromiseResultOptions | ((error: unknown) => string | ToastPromiseResultOptions);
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

type BaseAddOptions = Parameters<typeof baseManager.add>[0];
type BaseUpdateOptions = Parameters<typeof baseManager.update>[1];
type BasePromiseOptions<Value> = Parameters<typeof baseManager.promise<Value>>[1];
type BasePromiseResult = string | BaseUpdateOptions;

/** Error toasts announce immediately and use the `alertdialog` role; the other types announce politely. */
const toPriority = (type: ToastType | undefined): 'high' | 'low' => (type === 'error' ? 'high' : 'low');

/** Returns the timeout for a toast, defaulting to `long` when it has an action. */
const toTimeout = (duration: ToastDuration | undefined, actionProps: ToastActionProps | undefined) =>
    TOAST_DURATION_MS[duration ?? (actionProps ? 'long' : 'default')];

/** Maps Doodle add options onto Base UI's `timeout` and `priority`. */
const toBaseAddOptions = ({ duration, ...options }: ToastOptions): BaseAddOptions => ({
    ...options,
    timeout: toTimeout(duration, options.actionProps),
    priority: toPriority(options.type),
});

/** Like `toBaseAddOptions`, but leaves the timer and priority alone unless `duration` or `type` is given. */
const toBaseUpdateOptions = ({ duration, ...options }: ToastUpdateOptions): BaseUpdateOptions => ({
    ...options,
    ...(duration !== undefined && { timeout: TOAST_DURATION_MS[duration] }),
    ...('type' in options && { priority: toPriority(options.type) }),
});

/** Maps Doodle promise result options onto Base UI's `timeout` and `priority`. */
const toBaseResultOptions = (
    result: string | ToastPromiseResultOptions,
    type: 'success' | 'error'
): BaseUpdateOptions => {
    const { duration, ...options } = typeof result === 'string' ? { description: result } : result;
    return { ...options, timeout: toTimeout(duration, options.actionProps), priority: toPriority(type) };
};

/** Maps Doodle promise result options onto Base UI's `timeout` and `priority`. */
const toBasePromiseResult = <Arg>(
    result: string | ToastPromiseResultOptions | ((arg: Arg) => string | ToastPromiseResultOptions),
    type: 'success' | 'error'
): BasePromiseResult | ((arg: Arg) => BasePromiseResult) =>
    typeof result === 'function'
        ? (arg: Arg) => toBaseResultOptions(result(arg), type)
        : toBaseResultOptions(result, type);

/** Maps Doodle promise options, applying `duration` to the result toast. */
const toBasePromiseOptions = <Value>({
    loading,
    success,
    error,
}: ToastPromiseOptions<Value>): BasePromiseOptions<Value> => ({
    loading,
    success: toBasePromiseResult(success, 'success'),
    error: toBasePromiseResult(error, 'error'),
});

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
        const baseOptions = toBaseAddOptions(options);
        if (!isAwaitingSubscription()) return baseManager.add(baseOptions);
        const id = options.id ?? `doodle-toast-pending-${pendingIdCounter++}`;
        pendingCalls.push(() => baseManager.add({ ...baseOptions, id }));
        return id;
    },
    close: (id) => {
        if (!isAwaitingSubscription()) return baseManager.close(id);
        pendingCalls.push(() => baseManager.close(id));
    },
    update: (id, options) => {
        const baseOptions = toBaseUpdateOptions(options);
        if (!isAwaitingSubscription()) return baseManager.update(id, baseOptions);
        pendingCalls.push(() => baseManager.update(id, baseOptions));
    },
    promise: (promise, options) => {
        const baseOptions = toBasePromiseOptions(options);
        if (!isAwaitingSubscription()) return baseManager.promise(promise, baseOptions);
        pendingCalls.push(() => baseManager.promise(promise, baseOptions));
        return promise;
    },
};

export const isToastType = (type: string | undefined): type is ToastType =>
    TOAST_TYPES.some((toastType) => toastType === type);
