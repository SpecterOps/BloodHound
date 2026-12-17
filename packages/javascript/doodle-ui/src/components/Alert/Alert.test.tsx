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

import { render, screen } from '@testing-library/react';
import { Alert } from './Alert';

describe('Alert', () => {
    it('renders a loading spinner with the default fill for the loading variant', () => {
        render(<Alert variant='loading'>Saving</Alert>);

        const alert = screen.getByRole('alert');
        expect(alert).toHaveClass('bg-status-indeterminate-fill');
        expect(alert.querySelector('.LoadingSpinner svg.animate-loading-spinner')).not.toBeNull();
    });
});
