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

import { faClose } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { type VariantProps } from 'class-variance-authority';
import { forwardRef, HTMLAttributes, ReactNode } from 'react';
import { AppIcon } from '../../styleguide/components/AppIcons/AppIcons';
import { LoadingSpinner } from '../LoadingSpinner/LoadingSpinner';
import { cn } from '../utils';
import {
    alertActionClasses,
    alertActionsClasses,
    alertBodyClasses,
    alertDismissClasses,
    alertDismissIconClasses,
    alertIconClasses,
    alertTitleClasses,
    alertVariants,
} from './Alert.styles';

const iconMap = {
    default: <AppIcon.Info />,
    error: <AppIcon.Error className='text-error-icon' />,
    info: <AppIcon.Info className='text-info-icon' />,
    success: <AppIcon.CircleCheck className='text-success-icon' />,
    warning: <AppIcon.Warning className='text-warning-icon' />,
    loading: <LoadingSpinner className='size-4 text-inverse' aria-hidden='true' />,
};

type AlertActionStringLabel = {
    label: string;
    ariaLabel?: string;
};

type AlertActionNodeLabel = {
    label: ReactNode;
    ariaLabel: string;
};

type AlertAction = { onClick: () => void; isDisabled?: boolean } & (AlertActionStringLabel | AlertActionNodeLabel);

type AlertProps = Omit<HTMLAttributes<HTMLDivElement>, 'children'> &
    VariantProps<typeof alertVariants> & {
        action?: AlertAction;
        children: ReactNode;
        onClose?: () => void;
        closeAlertAriaLabel?: string;
        title?: string;
    };

const Alert = forwardRef<HTMLDivElement, AlertProps>(
    (
        {
            action,
            children,
            className,
            onClose,
            title,
            closeAlertAriaLabel = 'Dismiss alert',
            variant = 'default',
            ...props
        },
        ref
    ) => {
        const alertActionAriaLabel =
            action?.ariaLabel ?? (typeof action?.label === 'string' ? action?.label : 'Alert action');
        return (
            <div ref={ref} role='alert' className={cn(alertVariants({ variant }), className)} {...props}>
                <div className={alertIconClasses}>{iconMap[variant ?? 'default']}</div>

                <div className={alertBodyClasses}>
                    {title && <h5 className={alertTitleClasses}>{title}</h5>}
                    {children}
                </div>

                <div className={alertActionsClasses}>
                    {action && (
                        <button
                            disabled={action.isDisabled}
                            aria-label={alertActionAriaLabel}
                            className={alertActionClasses}
                            onClick={action.onClick}
                            type='button'>
                            {action.label}
                        </button>
                    )}

                    {onClose && (
                        <button
                            aria-label={closeAlertAriaLabel}
                            className={alertDismissClasses}
                            onClick={onClose}
                            type='button'>
                            <FontAwesomeIcon icon={faClose} className={alertDismissIconClasses} />
                        </button>
                    )}
                </div>
            </div>
        );
    }
);

Alert.displayName = 'Alert';

export { Alert };
