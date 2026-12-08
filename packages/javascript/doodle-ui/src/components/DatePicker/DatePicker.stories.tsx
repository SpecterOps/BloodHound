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
import InputMask from '@mona-health/react-input-mask';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { DateTime } from 'luxon';
import { type ChangeEvent, forwardRef, useState } from 'react';
import { useForm } from 'react-hook-form';
import { Button } from '../Button';
import { Dialog, DialogContent, DialogDescription, DialogPortal, DialogTitle, DialogTrigger } from '../Dialog';
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '../Form';
import { Input, InputProps } from '../Input';
import { DatePicker } from './DatePicker';

// More on how to set up stories at: https://storybook.js.org/docs/writing-stories#default-export
const meta = {
    title: 'Components/DatePicker',
    component: DatePicker,
    parameters: {
        layout: 'centered',
    },
    // This component will have an automatically generated Autodocs entry: https://storybook.js.org/docs/writing-docs/autodocs
    tags: ['autodocs'],
    // More on argTypes: https://storybook.js.org/docs/api/argtypes
    argTypes: {},
    args: {},
} satisfies Meta<typeof DatePicker>;

export default meta;
type Story = StoryObj<typeof meta>;

const formatString = 'yyyy-MM-dd';
const now = new Date();
const fromDate = new Date(now);
fromDate.setFullYear(now.getFullYear() - 1);

function useTypedDatePicker(initialValue = '') {
    const [value, setValue] = useState(initialValue);
    const [month, setMonth] = useState(now);
    const parsedDate = DateTime.fromFormat(value, formatString);

    return {
        value,
        onChange: (event: ChangeEvent<HTMLInputElement>) => {
            const inputValue = event.target.value;
            const inputDate = DateTime.fromFormat(inputValue, formatString);
            setValue(inputValue);
            if (inputDate.isValid) {
                setMonth(inputDate.toJSDate());
            }
        },
        calendarProps: {
            mode: 'single' as const,
            selected: parsedDate.isValid ? parsedDate.toJSDate() : undefined,
            month,
            onMonthChange: setMonth,
            onSelect: (date: Date | undefined) =>
                setValue(date ? DateTime.fromJSDate(date).toFormat(formatString) : ''),
        },
    };
}

export const Default: Story = {
    render: function Render(args) {
        const datePickerProps = useTypedDatePicker();

        return <DatePicker {...args} {...datePickerProps} placeholder='yyyy-mm-dd' />;
    },
};

export const InputVariantUnderlined: Story = {
    args: { variant: 'underlined' },
    render: Default.render,
};

export const BasicSingle = () => {
    const datePickerProps = useTypedDatePicker(DateTime.fromJSDate(now).toFormat(formatString));

    return (
        <DatePicker
            {...datePickerProps}
            placeholder='yyyy-mm-dd'
            calendarProps={{
                ...datePickerProps.calendarProps,
                fromDate,
                toDate: now,
            }}
        />
    );
};

export const SingleMasked = () => {
    const form = useForm<{ date: string }>({ defaultValues: { date: DateTime.local().toFormat(formatString) } });

    const InputElement = forwardRef<HTMLInputElement, InputProps>((props, ref) => {
        return (
            <InputMask
                {...props}
                id={props.name}
                mask='9999-99-99'
                maskPlaceholder=''
                placeholder='yyyy-mm-dd'
                ref={ref}>
                <Input
                    id={props.name}
                    variant={'outlined'}
                    className='rounded bg-neutral-light-1 dark:bg-neutral-dark-1'
                />
            </InputMask>
        );
    });

    return (
        <Form {...form}>
            <form
                onSubmit={form.handleSubmit(() => {
                    alert('this is your date: ' + form.getValues('date'));
                })}
                className='space-y-8'>
                <FormField
                    control={form.control}
                    name='date'
                    rules={{ required: 'No date selected. Please select a date' }}
                    render={({ field }) => (
                        <FormItem>
                            <FormLabel>Date</FormLabel>
                            <FormControl>
                                <DatePicker
                                    {...field}
                                    InputElement={InputElement}
                                    calendarProps={{
                                        fromDate: fromDate,
                                        toDate: now,
                                        mode: 'single',
                                        selected: DateTime.fromFormat(field.value, formatString).toJSDate(),
                                        onSelect: (value: Date | undefined) => {
                                            form.setValue(
                                                'date',
                                                value ? DateTime.fromJSDate(value).toFormat(formatString) : ''
                                            );
                                        },
                                    }}
                                />
                            </FormControl>
                            <FormDescription>Select a Date</FormDescription>
                            <FormMessage />
                        </FormItem>
                    )}
                />
                <Button type='submit'>Submit</Button>
            </form>
        </Form>
    );
};

export const InDialog: Story = {
    render: () => (
        <Dialog>
            <DialogTrigger asChild>
                <Button>Choose a date</Button>
            </DialogTrigger>
            <DialogPortal>
                <DialogContent>
                    <DialogTitle>Choose a date</DialogTitle>
                    <DialogDescription>Select a date from the calendar.</DialogDescription>
                    <BasicSingle />
                </DialogContent>
            </DialogPortal>
        </Dialog>
    ),
};
