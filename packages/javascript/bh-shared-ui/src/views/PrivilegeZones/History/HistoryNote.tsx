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
import { Card, CardContent, CardFooter, CardTitle, formatSpokenDate } from 'doodle-ui';
import { DateTime } from 'luxon';
import { Fragment, useEffect } from 'react';
import { LuxonFormat } from '../../..';
import { AppIcon } from '../../../components';
import { useHistoryTableContext } from './HistoryTableContext';

type AnnouncementDocument = Document & { ariaNotify?: (text: string) => void };

const HistoryNote = () => {
    const { notePanelId, selected } = useHistoryTableContext();
    const announcementDocument: AnnouncementDocument | undefined =
        typeof document === 'undefined' ? undefined : document;
    const hasNativeAnnouncement = typeof announcementDocument?.ariaNotify === 'function';
    const createdAt = selected ? DateTime.fromISO(selected.created_at, { locale: 'en' }) : null;
    const displayDate = createdAt?.toFormat(LuxonFormat.ISO_8601);
    const date = createdAt?.isValid ? createdAt.toJSDate() : undefined;
    const accessibleDate = date ? formatSpokenDate(date, undefined, 'numeric') : displayDate;
    const announcedDate = date ? formatSpokenDate(date, undefined, 'words') : displayDate;
    const attributionPrefix = selected ? `By ${selected.email || selected.actor} on ` : '';
    const noteId = selected?.id;
    const announcementText = selected?.note ? `${selected.note}\n\n${attributionPrefix}${announcedDate}` : undefined;

    useEffect(() => {
        if (noteId !== undefined && announcementText) announcementDocument?.ariaNotify?.(announcementText);
    }, [announcementDocument, noteId, announcementText]);

    return (
        <section aria-label='History note'>
            <Card className='flex justify-center mb-4 p-4 h-14'>
                <CardTitle className='flex items-center gap-2'>
                    <AppIcon.LinedPaper aria-hidden='true' size={24} className='-mb-[3px]' />
                    Note
                </CardTitle>
            </Card>

            <Card
                id={notePanelId}
                className={selected ? 'p-4' : 'border-0'}
                aria-live={hasNativeAnnouncement ? undefined : 'polite'}
                aria-atomic={hasNativeAnnouncement ? undefined : true}>
                {selected && (
                    <Fragment key={selected.id}>
                        <CardContent>
                            <p className='whitespace-pre-wrap break-words text-xl'>{selected.note}</p>
                        </CardContent>
                        <CardFooter>
                            <p>
                                {attributionPrefix}
                                <time dateTime={createdAt?.toISODate() ?? undefined}>
                                    <span aria-hidden='true'>{displayDate}</span>
                                    <span className='sr-only'>{accessibleDate}</span>
                                </time>
                            </p>
                        </CardFooter>
                    </Fragment>
                )}
            </Card>
        </section>
    );
};

export default HistoryNote;
