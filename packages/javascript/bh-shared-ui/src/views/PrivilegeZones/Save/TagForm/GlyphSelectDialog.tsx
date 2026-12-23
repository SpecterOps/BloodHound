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

import { IconName, faClose } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import clsx from 'clsx';
import {
    Button,
    Card,
    CardContent,
    Dialog,
    DialogActions,
    DialogContent,
    DialogDescription,
    DialogPortal,
    DialogTitle,
    IconButton,
    Input,
    TextButton,
} from 'doodle-ui';
import React, { FC, forwardRef, useEffect, useRef, useState } from 'react';
import { FixedSizeList, ListChildComponentProps } from 'react-window';
import { AppIcon, DebouncedAnnouncement } from '../../../../components';
import { IconList, freeIconsList } from '../../../../utils';

const InnerElement = forwardRef<HTMLUListElement, any>(({ style, ...rest }, ref) => (
    <ul
        aria-label='Glyphs'
        ref={ref}
        style={{ ...style, overflowX: 'hidden', marginTop: 0, overflowY: 'auto' }}
        {...rest}
    />
));

InnerElement.displayName = 'IconListUnorderedList';

const IconCard: FC<{
    iconName: IconName | undefined;
    isSelected: boolean;
    onClick: (iconName: IconName) => void;
    position: number;
    total: number;
}> = ({ iconName, isSelected, onClick, position, total }) => (
    <div
        role='listitem'
        aria-hidden={!iconName || undefined}
        aria-posinset={iconName ? position : undefined}
        aria-setsize={iconName ? total : undefined}
        className='flex h-36 w-40 flex-col items-center justify-start'>
        <TextButton
            aria-label={`${iconName}-glyph`}
            aria-pressed={iconName ? isSelected : undefined}
            className={clsx(
                ['relative', !iconName && 'invisible'],
                'flex size-24 shrink-0 flex-col justify-center !p-0 focus-visible:rounded-sm focus-visible:text-primary dark:focus-visible:text-primary'
            )}
            onClick={() => {
                iconName && onClick(iconName);
            }}>
            <Card className='flex items-center justify-center h-24 w-24'>
                <CardContent className='first:pt-0'>
                    {iconName && <FontAwesomeIcon icon={iconName} size='2xl' />}
                </CardContent>
            </Card>
        </TextButton>
        <p className='mt-4 h-5 w-full whitespace-nowrap text-center'>{iconName}</p>
    </div>
);

type VirtualizedIconListProps = {
    filteredList: IconList;
    selectedIcon?: IconName;
    onClick: (iconName: IconName) => void;
};

const Row = ({ data, index: row, style }: ListChildComponentProps<VirtualizedIconListProps>) => {
    const { filteredList, selectedIcon, onClick } = data;
    const length = 5;

    return (
        <li role='presentation' className={'flex justify-evenly items-center'} style={{ ...style }}>
            {Array.from({ length }, (_, index) => {
                const icon = filteredList[row * length + index];
                return (
                    <IconCard
                        key={row * length + index}
                        iconName={icon?.id}
                        isSelected={icon?.id === selectedIcon}
                        onClick={onClick}
                        position={row * length + index + 1}
                        total={filteredList.length}
                    />
                );
            })}
        </li>
    );
};

export const VirtualizedIconList = ({ filteredList, selectedIcon, onClick }: VirtualizedIconListProps) => {
    return (
        <FixedSizeList
            height={64 * 9}
            itemCount={Math.ceil(filteredList.length / 5)}
            itemData={{ filteredList, selectedIcon, onClick }}
            itemSize={64 * 3}
            innerElementType={InnerElement}
            width='100%'
            className='rounded-md bg-elevation-3'
            initialScrollOffset={0}>
            {Row}
        </FixedSizeList>
    );
};

const GlyphSelectDialog: React.FC<{
    open: boolean;
    selected: IconName | undefined;
    onCancel: () => void;
    onSelect: (selectedGlyph?: IconName) => void;
}> = ({ open, onCancel, onSelect, selected }) => {
    const [selectedIcon, setSelectedIcon] = useState<IconName | undefined>(selected);
    const [query, setQuery] = useState('');
    const searchInputRef = useRef<HTMLInputElement>(null);
    const filteredList = freeIconsList.filter(
        (icon) => icon.id.includes(query) || icon.label.toLowerCase().includes(query)
    );

    const handleChange: React.ChangeEventHandler<HTMLInputElement> | undefined = (e) =>
        setQuery(e.target.value.toLowerCase());
    const handleConfirm = () => {
        onSelect(selectedIcon);
        setQuery('');
    };
    const handleClear = () => setSelectedIcon(undefined);
    const handleCancel = () => {
        setSelectedIcon(selected);
        setQuery('');
        onCancel();
    };

    useEffect(() => {
        setSelectedIcon(selected);
    }, [selected]);

    return (
        <Dialog open={open} data-testid='confirmation-dialog'>
            <DialogPortal>
                <DialogContent
                    maxWidth='lg'
                    onOpenAutoFocus={(event) => {
                        event.preventDefault();
                        searchInputRef.current?.focus();
                    }}>
                    <DialogTitle className='text-lg'>Select a Glyph</DialogTitle>
                    <DialogDescription className='text-lg'>
                        The selected glyph will apply to all nodes tagged in this Zone for displaying in the Explore
                        graph.
                    </DialogDescription>
                    <div className='flex flex-col gap-6 justify-between items-center'>
                        <div className='flex items-center w-full justify-between px-4'>
                            <div className='flex items-end gap-6 h-20'>
                                <div className='flex flex-col items-start justify-end w-44'>
                                    <span className='font-bold'>Current Selection:</span>
                                    <p>{selectedIcon || 'None Selected'}</p>
                                </div>
                                {selectedIcon && (
                                    <Card className='flex size-16 items-center justify-center relative'>
                                        <div className='flex size-full items-center justify-center'>
                                            <IconButton
                                                aria-label='Clear selection'
                                                triggerClassName='absolute inset-0 size-full'
                                                className='size-full p-0 focus-visible:rounded-lg'
                                                onClick={handleClear}
                                                size={64}>
                                                <span className='relative'>
                                                    <FontAwesomeIcon
                                                        icon={faClose}
                                                        className='absolute right-1 top-1 !size-4'
                                                    />
                                                </span>
                                            </IconButton>
                                            <FontAwesomeIcon icon={selectedIcon} size='2xl' />
                                        </div>
                                    </Card>
                                )}
                            </div>

                            <span className='relative flex items-center w-64 self-end'>
                                <AppIcon.MagnifyingGlass className='absolute left-2 top-[50%] -mt-[8px] pointer-events-none' />
                                <Input
                                    ref={searchInputRef}
                                    aria-label='Filter glyphs'
                                    placeholder='Search'
                                    variant='outlined'
                                    onChange={handleChange}
                                    className='pl-8'
                                />
                            </span>
                        </div>

                        <DebouncedAnnouncement
                            announcementKey={query}
                            message={
                                filteredList.length === 0
                                    ? 'No results found'
                                    : `${filteredList.length} matching ${filteredList.length === 1 ? 'result' : 'results'}`
                            }
                        />
                        <div className='p-2 size-full bg-elevation-3 rounded-md'>
                            <VirtualizedIconList
                                filteredList={filteredList}
                                selectedIcon={selectedIcon}
                                onClick={(iconName) => {
                                    setSelectedIcon(iconName);
                                }}
                            />
                        </div>
                    </div>
                    <DialogActions>
                        <Button variant='secondary' onClick={handleCancel} data-testid='confirmation-dialog_button-no'>
                            Cancel
                        </Button>
                        <Button onClick={handleConfirm} data-testid='confirmation-dialog_button-yes'>
                            Confirm
                        </Button>
                    </DialogActions>
                </DialogContent>
            </DialogPortal>
        </Dialog>
    );
};

export default GlyphSelectDialog;
