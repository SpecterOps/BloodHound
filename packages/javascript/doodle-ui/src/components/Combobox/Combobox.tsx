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

import { Combobox as BaseCombobox } from '@base-ui/react/combobox';
import { faCheck, faMagnifyingGlass } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { useEffect, useRef, useState } from 'react';
import { Input } from '../Input';
import type { MultiSelectOption, MultiSelectVariant } from '../MultiSelect/MultiSelect';
import { MultiSelectTrigger } from '../MultiSelect/MultiSelect';
import { ScrollArea } from '../ScrollArea';
import { Skeleton } from '../Skeleton';
import { Typography } from '../Typography';
import { cn } from '../utils';
import { comboboxStyles } from './Combobox.styles';

type ComboboxOption = MultiSelectOption;
type ComboboxVariant = MultiSelectVariant;

interface ComboboxProps {
    'data-analytics'?: string;
    /** Id of the trigger, for association with an external `<label htmlFor>`. */
    id?: string;
    /** Accessible name of the field. Defaults to `placeholder` when no other label is given. */
    'aria-label'?: string;
    /** Id of an element that labels the field. Takes precedence over `aria-label`. */
    'aria-labelledby'?: string;
    options: ComboboxOption[];
    value?: string | null;
    /**
     * Label for `value` when that option is not in `options`, e.g. before an external search has loaded it.
     * Takes precedence over the label of the option the user last picked, so keep it in step with `value`.
     */
    selectedLabel?: string;
    onValueChange: (value: string) => void;
    onSearchValueChange?: (value: string) => void;
    /** Set to false when options are already filtered by an external search. Defaults to true. */
    shouldFilter?: boolean;
    placeholder?: string;
    disabled?: boolean;
    error?: boolean;
    className?: string;
    isLoading?: boolean;
    searchPlaceholder?: string;
    loadingText?: string;
    emptyText?: string;
    noResultsText?: string;
    /** Displays a search failure while keeping the supplied options available. */
    searchError?: string;
    /** Overrides the trigger appearance based on the current selection. */
    variant?: ComboboxVariant;
}

const isSameOption = (item: ComboboxOption, selection: ComboboxOption) => item.value === selection.value;

const resolveSelection = (
    value: string | null | undefined,
    options: ComboboxOption[],
    lastSelection: ComboboxOption | null,
    selectedLabel: string | undefined
): ComboboxOption | null => {
    if (value == null) return null;
    const match = options.find((option) => option.value === value);
    if (match) return match;
    if (selectedLabel !== undefined) return { value, label: selectedLabel };
    if (lastSelection?.value === value) return lastSelection;
    return { value, label: value };
};

// Radix dialog content (Base UI dialogs and drawers use data-open, not data-state).
const RADIX_DIALOG_SELECTOR = '[role="dialog"][data-state]';

/**
 * A modal Radix Dialog blocks pointer events and traps focus outside its content, so a popup portaled to
 * `document.body` cannot be clicked or typed into. Returns the dialog content to portal into instead.
 */
const findRadixDialog = (element: Element | null): HTMLElement | undefined =>
    element?.closest<HTMLElement>(RADIX_DIALOG_SELECTOR) ?? undefined;

const Combobox = ({
    'data-analytics': dataAnalytics,
    id,
    'aria-label': ariaLabel,
    'aria-labelledby': ariaLabelledBy,
    options,
    value,
    selectedLabel,
    onValueChange,
    onSearchValueChange,
    shouldFilter = true,
    placeholder = 'Select an option',
    disabled,
    error,
    className,
    isLoading = false,
    searchPlaceholder = 'Search',
    loadingText = 'Loading options',
    emptyText = 'No options available',
    noResultsText = 'No matches',
    searchError,
    variant,
}: ComboboxProps) => {
    const [searchValue, setSearchValue] = useState('');
    const inputRef = useRef<HTMLInputElement>(null);
    const triggerRef = useRef<HTMLButtonElement>(null);
    const [dialogContainer, setDialogContainer] = useState<HTMLElement | undefined>(undefined);
    const [open, setOpen] = useState(false);

    // Radix closes its dialog on Escape from a document capture listener unless the event is already
    // defaultPrevented. A window capture listener runs first, so Escape closes only the open popup.
    useEffect(() => {
        if (!open || !dialogContainer) return;
        const keepDialogOpen = (event: KeyboardEvent) => {
            if (event.key === 'Escape') event.preventDefault();
        };
        window.addEventListener('keydown', keepDialogOpen, { capture: true });
        return () => window.removeEventListener('keydown', keepDialogOpen, { capture: true });
    }, [open, dialogContainer]);
    // Remembers the chosen option so its label survives when an external search drops it from `options`.
    const lastSelectionRef = useRef<ComboboxOption | null>(null);

    const selection = resolveSelection(value, options, lastSelectionRef.current, selectedLabel);
    const triggerLabel = selection?.label ?? placeholder;
    const fieldLabel = ariaLabel ?? placeholder;
    const triggerVariant = variant ?? (selection ? 'filled' : 'outlined');
    const query = searchValue.trim().toLowerCase();
    // Local filtering can still narrow stale options while loading; an external search cannot, so it shows loading rows.
    const showLoading = isLoading && (!query || !shouldFilter);
    const matches =
        !shouldFilter || !query || searchError
            ? options
            : options.filter((option) => option.label.toLowerCase().includes(query));
    const visibleOptions = showLoading ? [] : matches;
    const emptyMessage = query && (options.length > 0 || !shouldFilter) ? noResultsText : emptyText;

    const handleSearchChange = (nextSearch: string) => {
        if (nextSearch !== searchValue) {
            setSearchValue(nextSearch);
            onSearchValueChange?.(nextSearch);
        }
    };

    return (
        <BaseCombobox.Root
            items={options}
            filteredItems={visibleOptions}
            value={selection}
            isItemEqualToValue={isSameOption}
            disabled={disabled}
            inputValue={searchValue}
            onInputValueChange={(nextSearch, { reason }) => {
                if (reason === 'input-change') handleSearchChange(nextSearch);
            }}
            onOpenChange={(nextOpen) => {
                setOpen(nextOpen);
                if (nextOpen) setDialogContainer(findRadixDialog(triggerRef.current));
                if (!nextOpen) handleSearchChange('');
            }}
            onValueChange={(option, eventDetails) => {
                // A typed key on the closed trigger can invoke Base UI's selection typeahead.
                if (eventDetails.reason !== 'item-press' || !option) {
                    eventDetails.cancel();
                    return;
                }
                lastSelectionRef.current = option;
                // Re-pressing the current option only closes the popup.
                if (option.value !== value) onValueChange(option.value);
            }}>
            <BaseCombobox.Trigger
                ref={triggerRef}
                data-analytics={dataAnalytics}
                id={id}
                // The visible text is the field's value; the accessible name describes the field (APG select-only combobox).
                aria-label={ariaLabel ?? (ariaLabelledBy || id ? undefined : placeholder)}
                aria-labelledby={ariaLabelledBy}
                aria-invalid={error || undefined}
                className={cn(comboboxStyles.trigger, className)}
                render={(triggerProps, { open }) => (
                    <MultiSelectTrigger
                        {...triggerProps}
                        data-state={open ? 'open' : 'closed'}
                        open={open}
                        variant={triggerVariant}
                    />
                )}>
                {triggerLabel}
            </BaseCombobox.Trigger>
            <BaseCombobox.Portal
                container={dialogContainer}
                // The portal's wrapper div would otherwise be a flex item of the dialog content, and its `gap`
                // would grow (and re-center) the dialog while the popup is open.
                className={dialogContainer ? comboboxStyles.dialogPortal : undefined}>
                <BaseCombobox.Positioner
                    align='start'
                    sideOffset={4}
                    // The dialog content clips overflow, so flip and shift the popup to stay inside it.
                    collisionBoundary={dialogContainer}
                    className={comboboxStyles.positioner}>
                    <BaseCombobox.Popup
                        aria-label={fieldLabel}
                        initialFocus={inputRef}
                        className={comboboxStyles.popup}>
                        <div className={comboboxStyles.searchRow}>
                            <FontAwesomeIcon
                                icon={faMagnifyingGlass}
                                className={comboboxStyles.searchIcon}
                                aria-hidden='true'
                            />
                            <BaseCombobox.Input
                                ref={inputRef}
                                aria-label={searchPlaceholder}
                                placeholder={searchPlaceholder}
                                render={<Input className={comboboxStyles.searchInput} />}
                            />
                        </div>
                        {searchError && (
                            <div role='alert' className={comboboxStyles.error}>
                                {searchError}
                            </div>
                        )}

                        <ScrollArea
                            thumbColor='var(--multiselect-scrollbar-thumb)'
                            className={comboboxStyles.scrollArea}>
                            {/* Empty is the popup's single live region; the list is always empty while loading. */}
                            <BaseCombobox.Empty>
                                {showLoading && (
                                    <>
                                        <span className='sr-only'>{loadingText}</span>
                                        {Array.from({ length: 6 }, (_, index) => (
                                            <div key={index} aria-hidden='true' className={comboboxStyles.loadingRow}>
                                                <Skeleton className={comboboxStyles.loadingSkeleton} />
                                            </div>
                                        ))}
                                    </>
                                )}
                                {!showLoading && !searchError && (
                                    <Typography variant='body1' component='div' className={comboboxStyles.stateRow}>
                                        {emptyMessage}
                                    </Typography>
                                )}
                            </BaseCombobox.Empty>
                            <BaseCombobox.List
                                aria-label={fieldLabel}
                                aria-busy={isLoading || undefined}
                                className={comboboxStyles.list}>
                                {(option: ComboboxOption) => (
                                    <BaseCombobox.Item
                                        key={option.value}
                                        value={option}
                                        disabled={option.disabled}
                                        className={comboboxStyles.option}>
                                        <Typography
                                            variant='caption'
                                            component='span'
                                            className={comboboxStyles.optionLabel}>
                                            {option.label}
                                        </Typography>
                                        <BaseCombobox.ItemIndicator className={comboboxStyles.check}>
                                            <FontAwesomeIcon icon={faCheck} aria-hidden='true' />
                                        </BaseCombobox.ItemIndicator>
                                    </BaseCombobox.Item>
                                )}
                            </BaseCombobox.List>
                        </ScrollArea>
                    </BaseCombobox.Popup>
                </BaseCombobox.Positioner>
            </BaseCombobox.Portal>
        </BaseCombobox.Root>
    );
};

export { Combobox };
export type { ComboboxOption, ComboboxProps, ComboboxVariant };
