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
import { useLayoutEffect } from 'react';
import { Alert } from '../Alert';
import { alertTitleClasses } from '../Alert/Alert.styles';
import { cn } from '../utils';
import { toastAlertClasses, toastContentClasses, toastRootVariants, toastViewportClasses } from './Toast.styles';
import {
    DEFAULT_TOAST_TIMEOUT,
    isToastType,
    registerRenderedToaster,
    toastManager,
    type ToastActionProps,
} from './toastManager';

const toAlertAction = (actionProps: ToastActionProps | undefined) => {
    if (!actionProps) return undefined;

    const { children, onClick, disabled } = actionProps;
    const ariaLabel = actionProps['aria-label'] ?? (typeof children === 'string' ? children : 'Notification action');

    return { label: children, onClick, isDisabled: disabled, ariaLabel };
};

const ToastList = () => {
    const { toasts, close } = BaseUIToast.useToastManager();

    return toasts.map((toastObject) => {
        const variant = isToastType(toastObject.type) ? toastObject.type : 'default';

        return (
            <BaseUIToast.Root
                key={toastObject.id}
                toast={toastObject}
                swipeDirection={['up', 'right']}
                className={toastRootVariants({ variant })}>
                <BaseUIToast.Content className={toastContentClasses}>
                    {/* The viewport already announces toasts, so the Alert drops its own alert role. */}
                    <Alert
                        role={undefined}
                        variant={variant}
                        className={toastAlertClasses}
                        action={toAlertAction(toastObject.actionProps as ToastActionProps | undefined)}
                        onClose={() => close(toastObject.id)}
                        closeAlertAriaLabel='Dismiss notification'>
                        <BaseUIToast.Title
                            className={alertTitleClasses}
                            render={(props) => <h5 {...props}>{props.children}</h5>}
                        />
                        <BaseUIToast.Description render={(props) => <div {...props} />} />
                    </Alert>
                </BaseUIToast.Content>
            </BaseUIToast.Root>
        );
    });
};

export type ToasterProps = {
    /** Default milliseconds before a toast closes on its own. `0` keeps toasts open until dismissed. */
    timeout?: number;
    /** Maximum number of toasts shown at once. */
    limit?: number;
    /** Extra classes for the toast viewport, for example to change its z-index. */
    className?: string;
};

/**
 * Renders the toasts created with `toast`, at the top-right of the screen.
 * Mount it once, at the top level of the app: every mounted `Toaster` shows every toast.
 */
export const Toaster = ({ className, limit, timeout = DEFAULT_TOAST_TIMEOUT }: ToasterProps) => {
    useLayoutEffect(registerRenderedToaster, []);

    return (
        <BaseUIToast.Provider toastManager={toastManager} timeout={timeout} limit={limit}>
            <BaseUIToast.Portal>
                <BaseUIToast.Viewport className={cn(toastViewportClasses, className)}>
                    <ToastList />
                </BaseUIToast.Viewport>
            </BaseUIToast.Portal>
        </BaseUIToast.Provider>
    );
};
