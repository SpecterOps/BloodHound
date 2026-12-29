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
import { Fragment } from 'react';
import { resolveThemeValue } from '../../tokenRows';
import { ColorSwatch, SwatchValues } from '../ColorSwatch';
import {
    tokenFlowArrowClasses,
    tokenFlowClasses,
    tokenFlowCodeClasses,
    tokenFlowFileClasses,
    tokenFlowLaneClasses,
    tokenFlowLaneTitleClasses,
    tokenFlowResultClasses,
    tokenFlowStepVariants,
    tokenFlowStepsClasses,
} from './TokenFlow.styles';

type Step = { file: string; code: string; skipped?: boolean };
type Lane = { title: string; token: string; steps: Step[] };

/** Two real tokens traced from raw value to rendered class. Keep these in step with the source files they quote. */
const lanes: Lane[] = [
    {
        title: 'A shared token: secondary',
        token: '--secondary',
        steps: [
            { file: 'colors.ts', code: "light.secondary.main = '#4A3BD7'\ndark.secondary.main = '#66A3FF'" },
            {
                file: 'plugin.ts',
                code: "lightTokens: '--secondary': light.secondary.main\ndarkTokens: '--secondary': dark.secondary.main",
            },
            { file: 'preset.ts', code: "colors: { secondary: 'var(--secondary)' }\n→ bg-, text-, border-secondary …" },
            { file: 'Button.styles.ts', code: "'hover:bg-secondary'" },
        ],
    },
    {
        title: 'A component token: tooltip fill',
        token: '--tooltip-fill',
        steps: [
            { file: 'colors.ts', code: 'palette.neutral.light[100]\npalette.neutral.dark[700]' },
            {
                file: 'plugin.ts',
                code: "lightTokens: '--tooltip-fill': palette.neutral.light[100]\ndarkTokens: '--tooltip-fill': palette.neutral.dark[700]",
            },
            { file: 'preset.ts', code: 'Not registered. No other component\nneeds this color.', skipped: true },
            { file: 'Tooltip.styles.ts', code: "'bg-[var(--tooltip-fill)]'" },
        ],
    },
];

/** How a Doodle color travels from `colors.ts` to a class on an element, with the color it renders in each theme. */
export const TokenFlow = () => (
    <div className={tokenFlowClasses}>
        {lanes.map(({ title, token, steps }) => {
            const light = resolveThemeValue(token, 'light');
            const dark = resolveThemeValue(token, 'dark');
            return (
                <section key={token} className={tokenFlowLaneClasses} aria-label={title}>
                    <h3 className={tokenFlowLaneTitleClasses}>{title}</h3>
                    <ol className={tokenFlowStepsClasses}>
                        {steps.map((step, index) => (
                            <Fragment key={step.file}>
                                {index > 0 && (
                                    <li className={tokenFlowArrowClasses} aria-hidden='true'>
                                        <span>→</span>
                                    </li>
                                )}
                                <li className={tokenFlowStepVariants({ skipped: step.skipped })}>
                                    <span className={tokenFlowFileClasses}>{step.file}</span>
                                    <code className={tokenFlowCodeClasses}>{step.code}</code>
                                </li>
                            </Fragment>
                        ))}
                        <li className={tokenFlowArrowClasses} aria-hidden='true'>
                            <span>→</span>
                        </li>
                        <li className={tokenFlowStepVariants()}>
                            <span className={tokenFlowFileClasses}>On screen</span>
                            <span className={tokenFlowResultClasses}>
                                <ColorSwatch light={light} dark={dark} />
                                <SwatchValues light={light} dark={dark} />
                            </span>
                        </li>
                    </ol>
                </section>
            );
        })}
    </div>
);
