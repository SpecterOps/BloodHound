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

import { faTrashCan, IconName } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { Link } from '@mui/material';
import clsx from 'clsx';
import {
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    Form,
    FormControl,
    FormField,
    FormItem,
    FormLabel,
    FormMessage,
    Input,
    Label,
    Skeleton,
    Switch,
    Textarea,
    TextButton,
    Tooltip,
} from 'doodle-ui';
import {
    AssetGroupTag,
    AssetGroupTagTypeLabel,
    AssetGroupTagTypeZone,
    CreateAssetGroupTagRequest,
    UpdateAssetGroupTagRequest,
} from 'js-client-library';
import isEmpty from 'lodash/isEmpty';
import { FC, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { SubmitHandler, useForm } from 'react-hook-form';
import DeleteConfirmationDialog from '../../../../components/DeleteConfirmationDialog';
import { useTagLimits } from '../../../../hooks';
import {
    useAllAssetGroupTagRules,
    useAssetGroupTagInfo,
    useCreateAssetGroupTag,
    useDeleteAssetGroupTag,
    usePatchAssetGroupTag,
    useSetAllRulesEnabled,
    useTagsQuery,
} from '../../../../hooks/useAssetGroupTags';
import { useNotifications } from '../../../../providers';
import { useAppNavigate } from '../../../../utils';
import { PrivilegeZonesContext } from '../../PrivilegeZonesContext';
import { LabelsLink, ZonesLink } from '../../fragments';
import { handleError } from '../utils';
import GlyphSelectDialog from './GlyphSelectDialog';
import { useTagFormUtils } from './utils';

const MAX_NAME_LENGTH = 250;

type TagFormValues = UpdateAssetGroupTagRequest & { enable_all_rules?: boolean };

export const TagForm: FC = () => {
    const [glyphDialogOpen, setGlyphDialogOpen] = useState(false);
    const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);

    const navigate = useAppNavigate();
    const { addNotification } = useNotifications();

    const {
        tagId,
        privilegeZoneAnalysisEnabled,
        disableNameInput,
        isLabelPage,
        isUpdateZoneLocation,
        isUpdateLabelLocation,
        isZonePage,
        showAnalysisToggle,
        showDeleteButton,
        formTitle,
        tagType: tagTypePlural,
        tagTypeDisplay,
        handleCreateNavigate,
        handleUpdateNavigate,
        handleDeleteNavigate,
    } = useTagFormUtils();
    const tagType = tagTypePlural.slice(0, -1) as 'label' | 'zone';

    const tagsQuery = useTagsQuery();
    const tagQuery = useAssetGroupTagInfo(tagId);
    const rulesQuery = useAllAssetGroupTagRules(tagId, isUpdateLabelLocation);
    const anyRulesEnabled = rulesQuery.data?.some((rule) => rule.disabled_at === null) ?? false;

    const { remainingZonesAvailable, remainingLabelsAvailable } = useTagLimits();
    const { ZoneList, SalesMessage, Certification } = useContext(PrivilegeZonesContext);
    const showSalesMessage = isUpdateZoneLocation && SalesMessage;
    const showZoneList = isUpdateZoneLocation && ZoneList;

    const remainingZonesOrLabels = isZonePage ? remainingZonesAvailable : remainingLabelsAvailable;

    const diffValues = (
        data: AssetGroupTag | undefined,
        formValues: UpdateAssetGroupTagRequest,
        isLabelPage: boolean
    ): Partial<UpdateAssetGroupTagRequest> => {
        if (data === undefined) return formValues;
        const workingCopy = { ...formValues };
        const diffed: Partial<UpdateAssetGroupTagRequest> = {};

        if (data.name !== workingCopy.name) diffed.name = workingCopy.name;
        if (data.description !== workingCopy.description) diffed.description = workingCopy.description;

        // return early so as not to set values specific to zones
        if (isLabelPage) return diffed;

        if (data.position !== workingCopy.position) diffed.position = workingCopy.position;
        if (data.require_certify != workingCopy.require_certify) diffed.require_certify = workingCopy.require_certify;
        if (data.analysis_enabled !== workingCopy.analysis_enabled)
            diffed.analysis_enabled = workingCopy.analysis_enabled;
        if (data.glyph != workingCopy.glyph) diffed.glyph = workingCopy.glyph;

        return diffed;
    };

    const form = useForm<TagFormValues>({
        defaultValues: {
            name: '',
            description: '',
            position: -1,
            require_certify: false,
            analysis_enabled: false,
            glyph: '',
        },
    });

    const { control, getValues, handleSubmit, reset, setValue } = form;
    const previousTagId = useRef(tagId);

    const createTagMutation = useCreateAssetGroupTag();
    const updateTagMutation = usePatchAssetGroupTag(tagId);
    const setAllRulesEnabledMutation = useSetAllRulesEnabled(tagId);
    const deleteTagMutation = useDeleteAssetGroupTag();

    const handleCreateTag = useCallback(
        async (formData: CreateAssetGroupTagRequest) => {
            try {
                const requestValues: CreateAssetGroupTagRequest = {
                    name: formData.name,
                    description: formData.description,
                    require_certify: isZonePage ? formData.require_certify : null,
                    position: null,
                    type: isLabelPage ? AssetGroupTagTypeLabel : AssetGroupTagTypeZone,
                };
                if (formData.glyph !== '') requestValues.glyph = formData.glyph;

                const response = await createTagMutation.mutateAsync({
                    values: requestValues,
                });

                addNotification(`${tagTypeDisplay} was created successfully!`, undefined, {
                    anchorOrigin: { vertical: 'top', horizontal: 'right' },
                });

                handleCreateNavigate(response.id);
            } catch (error) {
                handleError(error, 'creating', tagType, addNotification);
            }
        },
        [isZonePage, isLabelPage, createTagMutation, addNotification, tagTypeDisplay, handleCreateNavigate, tagType]
    );

    const handleUpdateTag = useCallback(
        async (formData: TagFormValues) => {
            try {
                if (!tagId) return;

                const diffedValues = diffValues(tagQuery.data, formData, isLabelPage);
                const enableAllRules = isLabelPage ? formData.enable_all_rules : undefined;
                if (isEmpty(diffedValues) && enableAllRules === undefined) {
                    addNotification('No changes detected', `privilege-zones_update-tag_no-changes-warn_${tagId}`, {
                        anchorOrigin: { vertical: 'top', horizontal: 'right' },
                    });
                    return;
                }

                const updatedValues = { ...diffedValues };

                if (!privilegeZoneAnalysisEnabled) delete updatedValues.analysis_enabled;

                if (!isEmpty(updatedValues)) {
                    await updateTagMutation.mutateAsync({
                        updatedValues,
                        tagId,
                    });
                }

                if (enableAllRules !== undefined) {
                    const { failedCount } = await setAllRulesEnabledMutation.mutateAsync(enableAllRules);
                    if (failedCount > 0) {
                        addNotification(
                            `Failed to ${enableAllRules ? 'enable' : 'disable'} ${failedCount} ${failedCount === 1 ? 'rule' : 'rules'}. Please try again.`,
                            `privilege-zones_update-label-rules-error_${tagId}`,
                            {
                                variant: 'error',
                                anchorOrigin: { vertical: 'top', horizontal: 'right' },
                            }
                        );
                        return;
                    }
                }

                addNotification(
                    `${tagTypeDisplay} was updated successfully!`,
                    `privilege-zones_update-${tagType}_success_${tagId}`,
                    {
                        anchorOrigin: { vertical: 'top', horizontal: 'right' },
                    }
                );

                handleUpdateNavigate(tagId);
            } catch (error) {
                handleError(error, 'updating', tagType, addNotification);
            }
        },
        [
            tagQuery.data,
            privilegeZoneAnalysisEnabled,
            isLabelPage,
            updateTagMutation,
            setAllRulesEnabledMutation,
            tagId,
            addNotification,
            tagTypeDisplay,
            tagType,
            handleUpdateNavigate,
        ]
    );

    const handleDeleteTag = useCallback(async () => {
        try {
            await deleteTagMutation.mutateAsync(tagId);

            addNotification(
                `${tagTypeDisplay} was deleted successfully!`,
                `privilege-zones_delete-${tagType}_success_${tagId}`,
                {
                    anchorOrigin: { vertical: 'top', horizontal: 'right' },
                }
            );

            setDeleteDialogOpen(false);
            handleDeleteNavigate();
        } catch (error) {
            handleError(error, 'deleting', tagType, addNotification);
        }
    }, [tagId, deleteTagMutation, addNotification, handleDeleteNavigate, tagType, tagTypeDisplay]);

    const onSubmit: SubmitHandler<TagFormValues | CreateAssetGroupTagRequest> = useCallback(
        (formData) => {
            if (tagId === '') {
                handleCreateTag(formData as CreateAssetGroupTagRequest);
            } else {
                handleUpdateTag(formData);
            }
        },
        [tagId, handleCreateTag, handleUpdateTag]
    );

    const handleDeleteCancel = useCallback(() => setDeleteDialogOpen(false), []);

    const handleGlyphCancel = useCallback(() => setGlyphDialogOpen(false), []);
    const handleGlyphSelect = useCallback(
        (iconName?: IconName) => {
            if (iconName) setValue('glyph', iconName, { shouldDirty: true });
            else setValue('glyph', '', { shouldDirty: true });

            setGlyphDialogOpen(false);
        },
        [setValue]
    );

    useEffect(() => {
        const isSameTag = previousTagId.current === tagId;
        previousTagId.current = tagId;

        if (tagQuery.data) {
            reset({
                name: tagQuery.data.name,
                description: tagQuery.data.description,
                position: tagQuery.data.position,
                require_certify: tagQuery.data.require_certify || false,
                analysis_enabled: tagQuery.data.analysis_enabled || false,
                glyph: tagQuery.data.glyph === null ? '' : tagQuery.data.glyph,
                enable_all_rules: isSameTag ? getValues('enable_all_rules') : undefined,
            });
        } else if (!isSameTag) {
            reset({ ...getValues(), enable_all_rules: undefined });
        }
    }, [tagId, tagQuery.data, getValues, reset]);

    if (tagQuery.isLoading)
        return (
            <form className='flex gap-x-6 mt-6'>
                <div className='flex flex-col justify-between min-w-96 w-[672px]'>
                    <Card className='p-3 mb-4'>
                        <CardHeader>
                            <CardTitle>{formTitle}</CardTitle>
                        </CardHeader>
                        <Skeleton />
                        <CardContent>
                            <div className='flex justify-between'>
                                <span>{`${tagTypeDisplay} Information`}</span>
                            </div>
                            <div className='flex flex-col gap-6 mt-6'>
                                <div className='grid gap-2'>
                                    <Label>Name</Label>
                                    <Skeleton className='h-10 w-full' />
                                </div>
                                <div className='grid gap-2'>
                                    <Label>Description</Label>
                                    <Skeleton className='h-16 w-full' />
                                </div>
                                {isZonePage && Certification && (
                                    <div className='grid gap-2'>
                                        <Label>Require Certification</Label>
                                        <Skeleton className='h-3 w-6' />
                                    </div>
                                )}
                                {showAnalysisToggle && (
                                    <div className='grid gap-2'>
                                        <Label>Enable Analysis</Label>
                                        <Skeleton className='h-3 w-6' />
                                    </div>
                                )}
                                {isZonePage && (
                                    <div className='grid gap-2'>
                                        <Label>Apply Custom Glyph</Label>
                                        <Skeleton className='h-20 w-full' />
                                    </div>
                                )}
                            </div>
                        </CardContent>
                    </Card>
                    {showSalesMessage && <SalesMessage />}
                    <div className='flex justify-end gap-2 mt-4 min-w-96 max-w-[672px]'>
                        {showDeleteButton() && (
                            <TextButton
                                data-testid='privilege-zones_save_tag-form_delete-button'
                                fontColor='primary'
                                className='p-0'
                                onClick={() => {
                                    setDeleteDialogOpen(true);
                                }}>
                                <span>
                                    <FontAwesomeIcon icon={faTrashCan} className='mr-2' />
                                    {`Delete ${tagTypeDisplay}`}
                                </span>
                            </TextButton>
                        )}
                        <Button
                            data-testid='privilege-zones_save_tag-form_cancel-button'
                            variant='secondary'
                            onClick={() => {
                                navigate(-1);
                            }}>
                            Cancel
                        </Button>
                        <Button data-testid='privilege-zones_save_tag-form_save-button'>
                            {tagId === '' ? 'Define Rule' : 'Save Edits'}
                        </Button>
                    </div>
                </div>

                <Skeleton className='w-[28rem] p-3' />
            </form>
        );

    if (tagQuery.isError) return <div>There was an error fetching the tag information.</div>;

    const glyph = getValues('glyph');

    const isUpdate = tagId !== '';

    const zoneCreate = (
        <p>
            Create a new Zone to group and manage related Objects. Add a name and description, then configure analysis
            settings or apply a custom glyph.
            <br />
            <ZonesLink />.
        </p>
    );

    const zoneUpdate = (
        <p>
            Update this Zone's details. You can adjust its name, description, analysis settings, or glyph.
            <br />
            <ZonesLink />.
        </p>
    );
    const labelCreate = (
        <p>
            Create a new Label to group and filter Objects.
            <br />
            <LabelsLink />.
        </p>
    );
    const labelUpdate = (
        <p>
            Update this Label's details. You can manage this label’s rules, name, and description.
            <br />
            <LabelsLink />.
        </p>
    );

    let description: JSX.Element;
    if (isZonePage) {
        description = isUpdate ? zoneUpdate : zoneCreate;
    } else if (isLabelPage) {
        description = isUpdate ? labelUpdate : labelCreate;
    } else {
        description = <></>;
    }

    return (
        <>
            <div className='mt-6'>{description}</div>
            <Form {...form}>
                <form className='flex gap-x-6 mt-6'>
                    <div className='flex flex-col justify-between min-w-96 w-[672px]'>
                        <Card className='p-3 mb-4'>
                            <div className='flex flex-wrap justify-between items-center'>
                                <CardHeader>
                                    <CardTitle>{formTitle}</CardTitle>
                                </CardHeader>
                            </div>
                            {/* Checks if Certification is truthy since it is only available on BHE and we want to display this message only on BHE */}
                            {Certification && (
                                <CardDescription className='pb-3 pl-3'>
                                    Currently there are (<span className='font-bold'>{remainingZonesOrLabels}</span>){' '}
                                    available {tagTypePlural}.{' '}
                                    <Link href='https://support.bloodhoundenterprise.io/hc/en-us/requests/new'>
                                        Contact sales
                                    </Link>{' '}
                                    to increase the limit.
                                </CardDescription>
                            )}
                            <CardContent>
                                {isUpdateLabelLocation && (
                                    <FormField
                                        control={control}
                                        name='enable_all_rules'
                                        render={({ field }) => (
                                            <FormItem>
                                                <FormLabel htmlFor='enable_rules'>Enable Rules</FormLabel>
                                                <div className='mb-4'>
                                                    <FormControl>
                                                        <Switch
                                                            id='enable_rules'
                                                            {...field}
                                                            value={''}
                                                            label={
                                                                field.value ?? anyRulesEnabled ? 'Enabled' : 'Disabled'
                                                            }
                                                            labelClassName='text-sm'
                                                            data-testid='privilege-zones_save_tag-form_enable-rules-toggle'
                                                            checked={field.value ?? anyRulesEnabled}
                                                            disabled={
                                                                !rulesQuery.data?.length ||
                                                                rulesQuery.isError ||
                                                                setAllRulesEnabledMutation.isLoading
                                                            }
                                                            onCheckedChange={field.onChange}
                                                        />
                                                    </FormControl>
                                                </div>
                                            </FormItem>
                                        )}
                                    />
                                )}

                                {showAnalysisToggle && (
                                    <FormField
                                        control={control}
                                        name='analysis_enabled'
                                        render={({ field }) => (
                                            <FormItem>
                                                <div className='flex gap-2 items-center'>
                                                    <FormLabel htmlFor='analysis_enabled'>Enable Analysis</FormLabel>
                                                    <Tooltip
                                                        contentProps={{
                                                            align: 'end',
                                                            className: 'max-w-80',
                                                        }}
                                                        tooltip='Enables Analysis to produce Attack Path Findings for the Zone.'
                                                        tooltipPosition='right'
                                                    />
                                                </div>
                                                <div className='mb-4'>
                                                    <FormControl>
                                                        <Switch
                                                            id='analysis_enabled'
                                                            {...field}
                                                            value={''}
                                                            label={field.value ? 'Enabled' : 'Disabled'}
                                                            labelClassName='text-sm'
                                                            data-testid='privilege-zones_save_tag-form_enable-analysis-toggle'
                                                            checked={field.value || false}
                                                            onCheckedChange={field.onChange}
                                                        />
                                                    </FormControl>
                                                </div>
                                            </FormItem>
                                        )}
                                    />
                                )}
                                <div className='flex flex-col gap-6 mt-1'>
                                    <FormField
                                        control={control}
                                        name='name'
                                        rules={{
                                            required: `Please provide a name for the ${tagTypeDisplay}`,
                                            maxLength: {
                                                value: MAX_NAME_LENGTH,
                                                message: `Name cannot exceed ${MAX_NAME_LENGTH} characters. Please provide a shorter name`,
                                            },
                                        }}
                                        render={({ field }) => (
                                            <FormItem>
                                                <FormLabel required>{`${tagTypeDisplay} Information`}</FormLabel>
                                                <FormControl aria-required='true'>
                                                    <Input
                                                        {...field}
                                                        placeholder='Name'
                                                        variant='outlined'
                                                        type='text'
                                                        autoComplete='off'
                                                        disabled={disableNameInput}
                                                        data-testid='privilege-zones_save_tag-form_name-input'
                                                    />
                                                </FormControl>
                                                <FormMessage />
                                            </FormItem>
                                        )}
                                    />
                                    <FormField
                                        control={control}
                                        name='description'
                                        render={({ field }) => (
                                            <FormItem>
                                                <FormLabel>Description</FormLabel>
                                                <FormControl>
                                                    <Textarea
                                                        onChange={field.onChange}
                                                        value={field.value}
                                                        data-testid='privilege-zones_save_tag-form_description-input'
                                                        placeholder='Description Input'
                                                        rows={3}
                                                    />
                                                </FormControl>
                                                <FormMessage />
                                            </FormItem>
                                        )}
                                    />
                                    {isZonePage && Certification && (
                                        <FormField
                                            control={control}
                                            name='require_certify'
                                            render={({ field }) => (
                                                <FormItem className='gap-2'>
                                                    <div className='flex gap-2 items-center'>
                                                        <FormLabel htmlFor='enable-certification'>
                                                            Enable Certification
                                                        </FormLabel>
                                                        <Tooltip
                                                            contentProps={{
                                                                align: 'end',
                                                                className:
                                                                    'max-w-80 dark:bg-neutral-dark-5 dark:text-neutral-light-1 border-0',
                                                            }}
                                                            tooltip='Require manual review and approval of object membership in the Zone.'
                                                            tooltipPosition='right'
                                                        />
                                                    </div>
                                                    <div>
                                                        <FormControl>
                                                            <Switch
                                                                {...field}
                                                                id='enable-certification'
                                                                label={field.value ? 'Enabled' : 'Disabled'}
                                                                labelClassName='text-sm'
                                                                value={field.value?.toString()}
                                                                data-testid='privilege-zones_save_tag-form_require-certify-toggle'
                                                                checked={field.value || false}
                                                                onCheckedChange={field.onChange}></Switch>
                                                        </FormControl>
                                                    </div>
                                                </FormItem>
                                            )}
                                        />
                                    )}
                                    {isZonePage && getValues('position') !== 1 && (
                                        <FormField
                                            control={control}
                                            name='glyph'
                                            render={({ field }) => (
                                                <FormItem>
                                                    <div className='flex gap-2 items-center'>
                                                        <FormLabel>Apply Custom Glyph</FormLabel>
                                                        <Tooltip
                                                            contentProps={{
                                                                align: 'end',
                                                                className:
                                                                    'max-w-80 dark:bg-neutral-dark-5 dark:text-neutral-light-1 border-0',
                                                            }}
                                                            tooltip='Custom glyphs visually mark nodes in the graph for quick context.'
                                                            tooltipPosition='right'
                                                        />
                                                    </div>
                                                    <FormControl>
                                                        <Input
                                                            data-testid='privilege-zones_save_tag-form_glyph-input'
                                                            type='text'
                                                            className='hidden'
                                                            {...field}
                                                        />
                                                    </FormControl>
                                                    <div className='w-full flex items-end justify-between'>
                                                        <div className='flex gap-4 text-sm'>
                                                            <div>
                                                                <p className='font-medium'>Selected Glyph:</p>
                                                                <p className={clsx(glyph && 'italic')}>
                                                                    {glyph || 'None Selected'}
                                                                </p>
                                                            </div>

                                                            <Card
                                                                className={clsx([
                                                                    'flex items-center justify-center size-12',
                                                                    !glyph && 'invisible',
                                                                ])}>
                                                                <CardContent className='rounded-sm'>
                                                                    {glyph && (
                                                                        <FontAwesomeIcon
                                                                            icon={glyph as IconName}
                                                                            size='lg'
                                                                        />
                                                                    )}
                                                                </CardContent>
                                                            </Card>
                                                        </div>
                                                        <Button
                                                            onClick={() => {
                                                                setGlyphDialogOpen(true);
                                                            }}
                                                            className='w-48'
                                                            variant='secondary'>
                                                            <span>Select Glyph</span>
                                                        </Button>
                                                    </div>
                                                    <FormMessage />
                                                </FormItem>
                                            )}
                                        />
                                    )}
                                    <div className='hidden'>
                                        <FormField
                                            control={control}
                                            name='position'
                                            render={({ field }) => (
                                                <FormItem>
                                                    <FormLabel>Position</FormLabel>
                                                    <FormControl>
                                                        <Input
                                                            data-testid='privilege-zones_save_tag-form_position-input'
                                                            type='number'
                                                            {...field}
                                                            value={field.value || -1}
                                                        />
                                                    </FormControl>
                                                    <FormMessage />
                                                </FormItem>
                                            )}
                                        />
                                    </div>
                                </div>
                            </CardContent>
                        </Card>
                        {showSalesMessage && <SalesMessage />}
                        <div className='flex justify-end gap-6 mt-4 min-w-96 max-w-[672px]'>
                            {showDeleteButton() && (
                                <TextButton
                                    fontColor='primary'
                                    data-testid='privilege-zones_save_tag-form_delete-button'
                                    className='p-0'
                                    onClick={() => {
                                        setDeleteDialogOpen(true);
                                    }}>
                                    <span>
                                        <FontAwesomeIcon icon={faTrashCan} className='mr-2' />
                                        {`Delete ${tagTypeDisplay}`}
                                    </span>
                                </TextButton>
                            )}
                            <Button
                                data-testid='privilege-zones_save_tag-form_cancel-button'
                                variant='secondary'
                                onClick={() => {
                                    navigate(-1);
                                }}>
                                Cancel
                            </Button>
                            <Button
                                data-testid='privilege-zones_save_tag-form_save-button'
                                variant='primary'
                                disabled={updateTagMutation.isLoading || setAllRulesEnabledMutation.isLoading}
                                onClick={handleSubmit(onSubmit)}>
                                {tagId === '' ? 'Define Rule' : 'Save Edits'}
                            </Button>
                        </div>
                    </div>

                    {showZoneList && (
                        <ZoneList
                            zones={tagsQuery.data?.filter((tag) => tag.type === AssetGroupTagTypeZone) || []}
                            setPosition={(position: number | undefined) => {
                                setValue('position', position, { shouldDirty: true });
                            }}
                            name={tagQuery.data?.name || 'New Zone'}
                        />
                    )}
                </form>

                <GlyphSelectDialog
                    open={glyphDialogOpen}
                    selected={glyph as IconName}
                    onCancel={handleGlyphCancel}
                    onSelect={handleGlyphSelect}
                />

                <DeleteConfirmationDialog
                    isLoading={tagQuery.isLoading}
                    itemName={tagQuery.data?.name || tagType}
                    itemType={tagType}
                    onCancel={handleDeleteCancel}
                    onConfirm={handleDeleteTag}
                    open={deleteDialogOpen}
                />
            </Form>
        </>
    );
};
