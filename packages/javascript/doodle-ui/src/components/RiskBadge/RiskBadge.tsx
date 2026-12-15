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

import { type VariantProps } from 'class-variance-authority';
import { ColorOptions } from '../../types';
import { cn, getConditionalStyles, getCssColor } from '../utils';
import { RiskBadgeContentVariants, riskBadgeLabelClasses, RiskBadgePropVariants } from './RiskBadge.styles';

export interface RiskBadgeProps
    extends Omit<React.HTMLAttributes<HTMLDivElement>, 'color'>,
        VariantProps<typeof RiskBadgePropVariants> {
    /** Pass null to set the fill and border through labelClassName. */
    color?: ColorOptions | null;
    outlined: boolean;
    label?: React.ReactNode;
    labelClassName?: string;
}

function RiskBadge(props: RiskBadgeProps) {
    const {
        className,
        labelClassName,
        color = 'secondary',
        outlined = false,
        type,
        label = 'md-circle',
        ...rest
    } = props;

    const cssColor = color === null ? undefined : getCssColor(color);
    const labeled = type === 'labeled' || type === 'sm-labeled';

    const riskBadgeStyle = getConditionalStyles(
        [!outlined && cssColor !== undefined, { backgroundColor: cssColor }],
        [!!outlined && cssColor !== undefined, { borderColor: cssColor }],
        [
            !!(outlined && labeled) && cssColor !== undefined,
            { boxShadow: `inset 0 0 0 2px ${cssColor}` }, // rather than shifting the elements sizing to account for the border, we can use inner shadow
        ]
    );

    return (
        <div role='status' className={cn(RiskBadgePropVariants({ type }), className)} {...rest}>
            <div
                style={riskBadgeStyle}
                className={cn(RiskBadgeContentVariants({ outlined, type }), riskBadgeLabelClasses, labelClassName)}>
                <span>{labeled ? label : null}</span>
            </div>
        </div>
    );
}

export { RiskBadge };
