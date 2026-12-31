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
import { CSSProperties } from 'react';
import {
    swatchCheckerboardStyle,
    swatchChipVariants,
    swatchEmptyClasses,
    swatchHalfClasses,
    swatchPairClasses,
    swatchThemeLabelClasses,
    swatchValueClasses,
    swatchValueListClasses,
} from './ColorSwatch.styles';

/** True for a value the browser can paint, such as `#2C2677` or `rgb(0 0 0 / 0.4)`. */
const isPaintable = (value: string) => /^(#|rgb|hsl)/i.test(value);

type Half = {
    /** The color to show. A value with no color, such as `inherit` or an empty string, shows a dash; the value is written beside the chip. */
    color: string;
    /** Draw `Aa` in this color on `background`, for text colors. */
    background?: string;
};

const SwatchHalf = ({ color, background }: Half) => {
    if (!isPaintable(color)) return <span className={swatchEmptyClasses}>—</span>;
    const style: CSSProperties = background ? { color, backgroundColor: background } : { backgroundColor: color };
    return (
        <span className={swatchHalfClasses} style={style}>
            {background ? 'Aa' : null}
        </span>
    );
};

export type ColorSwatchProps = {
    light: string;
    /** Omit for a color that is the same in both themes. */
    dark?: string;
    /** Draw the colors as text on these backgrounds instead of as fills. */
    textOn?: { light: string; dark: string };
    size?: 'sm' | 'md' | 'lg';
    title?: string;
};

/**
 * A color chip. When the light and dark values differ, the left half shows light mode and the right half shows dark
 * mode, so both themes are visible at once whatever the Storybook theme toolbar is set to.
 */
export const ColorSwatch = ({ light, dark = light, textOn, size, title }: ColorSwatchProps) => (
    <span className={swatchChipVariants({ size })} style={swatchCheckerboardStyle} title={title} aria-hidden='true'>
        <SwatchHalf color={light} background={textOn?.light} />
        {(dark !== light || textOn) && <SwatchHalf color={dark} background={textOn?.dark} />}
    </span>
);

/** The light and dark values written out, collapsed to one line when they match. */
export const SwatchValues = ({ light, dark = light }: { light: string; dark?: string }) => (
    <span className={swatchValueListClasses}>
        {light.toUpperCase() === dark.toUpperCase() ? (
            <code className={swatchValueClasses}>{light || 'none'}</code>
        ) : (
            <>
                <code className={swatchValueClasses}>
                    <span className={swatchThemeLabelClasses}>L </span>
                    {light || 'none'}
                </code>
                <code className={swatchValueClasses}>
                    <span className={swatchThemeLabelClasses}>D </span>
                    {dark || 'none'}
                </code>
            </>
        )}
    </span>
);

/** A small chip with its values beside it, for table cells. */
export const InlineSwatch = ({ light, dark }: { light: string; dark: string }) => (
    <span className={swatchPairClasses}>
        <ColorSwatch light={light} dark={dark} size='sm' />
        <SwatchValues light={light} dark={dark} />
    </span>
);
