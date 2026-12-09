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

import { IconButton, Tooltip } from 'doodle-ui';
import { BloodHoundString } from 'js-client-library';
import { AppIcon } from '../../../components/AppIcon';
import { useHistoryTableContext } from './HistoryTableContext';
import { HistoryItem } from './types';

export const NoteCell = ({ row }: { row: { original: HistoryItem } }) => {
    const { notePanelId, selected, setSelected, clearSelected } = useHistoryTableContext();
    const { note, id, actor, target } = row.original;

    const noteIsActive = selected?.id === id;
    const noteAction = noteIsActive ? 'Hide note' : 'Show note';
    const noteSystemToolTip = actor === BloodHoundString ? `No notes for ${BloodHoundString} history` : 'No notes';

    const handleClick = () => (noteIsActive ? clearSelected() : setSelected(row.original));

    return (
        <div className='w-full flex justify-center'>
            {!note ? (
                <>
                    <Tooltip tooltip={noteSystemToolTip}>
                        <p aria-hidden='true'>-</p>
                    </Tooltip>
                    <span className='sr-only'>{noteSystemToolTip}</span>
                </>
            ) : (
                <Tooltip tooltip={noteAction} tooltipPosition='bottom'>
                    <span>
                        <IconButton
                            aria-label={`Note for ${target}`}
                            aria-expanded={noteIsActive}
                            aria-controls={notePanelId}
                            aria-describedby={noteIsActive ? notePanelId : undefined}
                            hideTooltip
                            onClick={handleClick}>
                            <AppIcon.LinedPaper size={24} className='-mb-[3px]' />
                        </IconButton>
                    </span>
                </Tooltip>
            )}
        </div>
    );
};
