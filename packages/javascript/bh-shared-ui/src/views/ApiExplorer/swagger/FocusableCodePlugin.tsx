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

import { ComponentType, useEffect, useRef } from 'react';

type FocusableHighlightCodeProps = {
    Original: ComponentType<any>;
    [prop: string]: any;
};

// swagger-ui's HighlightCode caps code blocks (example values, responses) at 400px and scrolls the overflow,
// but the scrolling element cannot take focus, so keyboard users cannot scroll it (WCAG 2.1.1, axe rule
// scrollable-region-focusable). HighlightCode does not pass extra props through to that element, so it is
// made focusable after each render instead.
export const FocusableHighlightCode = ({ Original, ...props }: FocusableHighlightCodeProps) => {
    const containerRef = useRef<HTMLDivElement>(null);

    useEffect(() => {
        containerRef.current?.querySelectorAll('.highlight-code > .microlight').forEach((codeBlock) => {
            codeBlock.setAttribute('tabindex', '0');
        });
    });

    return (
        <div ref={containerRef} className='contents'>
            <Original {...props} />
        </div>
    );
};

export const FocusableCodePlugin = () => {
    return {
        wrapComponents: {
            highlightCode: (Original: ComponentType<any>) => (props: any) => (
                <FocusableHighlightCode Original={Original} {...props} />
            ),
        },
    };
};
