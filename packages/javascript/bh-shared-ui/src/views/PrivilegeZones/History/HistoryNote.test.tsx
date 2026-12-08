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
import { DataTable } from 'doodle-ui';
import { render, screen, waitFor } from '../../../test-utils';
import HistoryNote from './HistoryNote';
import HistoryTableProvider from './HistoryTableProvider';
import { NoteCell } from './NoteCell';
import { columns } from './columns';

vi.mock('../../../components', () => ({
    AppIcon: {
        LinedPaper: (props: any) => <svg data-testid='lined-paper-icon' {...props} />,
    },
}));

describe('HistoryNotes Component', () => {
    const originalAnnouncement = Object.getOwnPropertyDescriptor(document, 'ariaNotify');
    const announce = vi.fn();
    const noteText = 'Reason for the certification decision.\n\nAdditional review details.';
    const item = {
        id: 132,
        created_at: '2026-12-07T11:00:00.000000Z',
        actor: 'some-user',
        email: 'spam@example.com',
        action: 'CreateSelector',
        target: '6546',
        asset_group_tag_id: 5,
        environment_id: null,
        note: noteText,
        tagName: 'foo',
    };

    afterEach(() => {
        if (originalAnnouncement) {
            Object.defineProperty(document, 'ariaNotify', originalAnnouncement);
        } else {
            Reflect.deleteProperty(document, 'ariaNotify');
        }
        announce.mockClear();
    });

    it('renders note header correctly', () => {
        render(<HistoryNote />, { wrapper: HistoryTableProvider });

        expect(screen.getByText('Note')).toBeInTheDocument();
        expect(screen.getByTestId('lined-paper-icon')).toBeInTheDocument();
    });

    it('keeps the announcement region empty before a note is selected', () => {
        render(<HistoryNote />, { wrapper: HistoryTableProvider });

        const panel = screen.getByRole('region', { name: 'History note' });
        const noteText = panel.querySelector('[aria-live="polite"]');
        expect(noteText).toBeEmptyDOMElement();
        expect(noteText).toHaveAttribute('aria-atomic', 'true');
    });

    it('uses spoken and numeric date labels when navigating the History table', async () => {
        const user = userEvent.setup();
        render(<DataTable columns={columns} data={[item]} />, { wrapper: HistoryTableProvider });

        const action = screen.getByRole('cell', { name: 'Create Rule' });
        const spokenDate = 'December 7th, two thousand twenty six';
        const date = screen.getByRole('cell', { name: spokenDate });
        await user.tab();
        expect(screen.getByRole('cell', { name: '6546' })).toHaveFocus();
        await user.keyboard('{ArrowRight}');
        await waitFor(() => expect(action).toHaveFocus());
        await user.keyboard('{ArrowRight}');

        await waitFor(() => expect(date).toHaveFocus());
        expect(date).toHaveAttribute('aria-braillelabel', 'December 7th, 2026');
        expect(date.querySelector('[aria-hidden="true"]')).toHaveTextContent('2026-12-07');
        expect(date.querySelector('.sr-only')).toHaveTextContent(spokenDate);
        expect(date).not.toHaveAttribute('aria-label');
    });

    it('announces the full note and spoken date on open and exposes them again on refocus', async () => {
        Object.defineProperty(document, 'ariaNotify', { configurable: true, value: announce });

        const user = userEvent.setup();

        render(
            <>
                <NoteCell row={{ original: item }} />
                <button>Next control</button>
                <HistoryNote />
            </>,
            { wrapper: HistoryTableProvider }
        );

        const noteButton = screen.getByRole('button', { name: 'Note for 6546' });
        await user.tab();
        await user.keyboard('{Enter}');
        expect(noteButton).toHaveFocus();

        expect(announce).toHaveBeenCalledExactlyOnceWith(
            `${noteText}\n\nBy spam@example.com on December 7th, two thousand twenty six`
        );

        await user.tab();
        expect(noteButton).not.toHaveFocus();
        await user.tab({ shift: true });
        expect(noteButton).toHaveFocus();
        expect(noteButton).toHaveAccessibleDescription(
            `${noteText.replace(/\s+/g, ' ')} By spam@example.com on December 7th, 2026`
        );
    });
});
