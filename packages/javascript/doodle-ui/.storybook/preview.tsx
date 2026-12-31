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
import '@fontsource/figtree/400.css';
import '@fontsource/figtree/500.css';
import '@fontsource/nunito-sans/600.css';
import '@fontsource/nunito-sans/700.css';
import { withThemeByClassName } from '@storybook/addon-themes';
import type { Preview, ReactRenderer } from '@storybook/react-vite';
import '../src/input.css';

const preview: Preview & {
    parameters: {
        options: {
            storySort: (a: { title: string }, b: { title: string }) => number;
        };
    };
} = {
    parameters: {
        controls: {
            matchers: {
                date: /Date$/i,
            },
        },
        docs: {
            codePanel: true,
        },
        options: {
            // Storybook evaluates this callback as JavaScript when building the story index.
            // Only reorders the Styleguide/Colors pages; every other entry keeps its default order.
            storySort: (a, b) => {
                const colorsOrder = ['Palette and presets', 'Preset and plugin guide', 'Legacy tokens'];
                const prefix = 'Styleguide/Colors/';
                if (!a.title.startsWith(prefix) || !b.title.startsWith(prefix)) return 0;
                return (
                    colorsOrder.indexOf(a.title.slice(prefix.length)) -
                    colorsOrder.indexOf(b.title.slice(prefix.length))
                );
            },
        },
    },
    decorators: [
        withThemeByClassName<ReactRenderer>({
            themes: {
                light: '',
                dark: 'dark',
            },
            defaultTheme: 'light',
        }),
    ],
};

export default preview;
