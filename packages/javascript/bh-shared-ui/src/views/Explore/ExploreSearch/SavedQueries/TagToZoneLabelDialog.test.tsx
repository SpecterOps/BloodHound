// Copyright 2025 Specter Ops, Inc.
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
import userEvent from '@testing-library/user-event';

import TagToZoneLabelDialog from './TagToZoneLabelDialog';

import { rest } from 'msw';
import { setupServer } from 'msw/node';
import { vi } from 'vitest';
import { render, screen } from '../../../../test-utils';

const handlers = [
    rest.get('/api/v2/asset-group-tags', (req, res, ctx) => {
        return res(
            ctx.json({
                data: {},
            })
        );
    }),
];

const server = setupServer(...handlers);

beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('TagToZoneLabelDialog', () => {
    it('should render a TagToZoneLabelDialog component', () => {
        const testHandleSetOpen = vi.fn();

        render(
            <TagToZoneLabelDialog
                dialogOpen={true}
                setDialogOpen={testHandleSetOpen}
                isLabel={false}
                selectedQuery={undefined}
                cypherQuery={''}
            />
        );

        expect(screen.getByText(/Tag Results to Zone/i)).toBeInTheDocument();
        expect(screen.queryByText(/Tag Results to Label/i)).not.toBeInTheDocument();
    });

    it('should render tag to Label content', () => {
        const testHandleSetOpen = vi.fn();

        render(
            <TagToZoneLabelDialog
                dialogOpen={true}
                setDialogOpen={testHandleSetOpen}
                isLabel={true}
                selectedQuery={undefined}
                cypherQuery={''}
            />
        );

        expect(screen.getByText(/Tag Results to Label/i)).toBeInTheDocument();
        expect(screen.queryByText(/Tag Results to Zone/i)).not.toBeInTheDocument();
    });

    it('should handle close event', async () => {
        const user = userEvent.setup();
        const testHandleSetOpen = vi.fn();

        render(
            <TagToZoneLabelDialog
                dialogOpen={true}
                setDialogOpen={testHandleSetOpen}
                isLabel={true}
                selectedQuery={undefined}
                cypherQuery={''}
            />
        );

        await user.click(screen.getByRole('button', { name: /cancel/i }));
        expect(testHandleSetOpen).toHaveBeenCalled();
        expect(testHandleSetOpen).toHaveBeenCalledTimes(1);
    });

    it('should have a disabled continue button', async () => {
        const testHandleSetOpen = vi.fn();
        render(
            <TagToZoneLabelDialog
                dialogOpen={true}
                setDialogOpen={testHandleSetOpen}
                isLabel={true}
                selectedQuery={undefined}
                cypherQuery={''}
            />
        );
        const testContinue = screen.getByRole('button', { name: /continue/i });
        expect(testContinue).toBeInTheDocument();
        expect(testContinue).toBeDisabled();
    });
});
