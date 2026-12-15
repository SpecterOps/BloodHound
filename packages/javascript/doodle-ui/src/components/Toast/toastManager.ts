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
    onClick: () => void;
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
    onClose?: () => void;
    /** Called once the toast has been removed, after its exit animation. */
    onRemove?: () => void;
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

/** Internal: the queue shared by `toast` and `Toaster`. */
export const toastManager = BaseUIToast.createToastManager();

/**
 * Shows, updates and closes toasts. Works anywhere, including outside React components.
 * Toasts appear while a `Toaster` is mounted; toasts added with none mounted are dropped.
 */
export const toast: ToastManager = toastManager;

export const isToastType = (type: string | undefined): type is ToastType =>
    TOAST_TYPES.some((toastType) => toastType === type);
