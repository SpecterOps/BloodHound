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

import { render, screen } from '../../../test-utils';
import { FocusableHighlightCode } from './FocusableCodePlugin';

const HighlightCode = ({ value }: { value: string }) => (
    <div className='highlight-code'>
        <pre className='microlight'>{value}</pre>
    </div>
);

describe('FocusableHighlightCode', () => {
    it('makes the scrollable code block keyboard focusable', () => {
        render(<FocusableHighlightCode Original={HighlightCode} value='{"data": {}}' />);

        expect(screen.getByText('{"data": {}}')).toHaveAttribute('tabindex', '0');
    });

    it('keeps the code block focusable when the value changes', () => {
        const { rerender } = render(<FocusableHighlightCode Original={HighlightCode} value='first' />);

        rerender(<FocusableHighlightCode Original={HighlightCode} value='second' />);

        expect(screen.getByText('second')).toHaveAttribute('tabindex', '0');
    });
});
