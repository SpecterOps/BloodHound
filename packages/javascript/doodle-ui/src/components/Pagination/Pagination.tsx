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

import { forwardRef } from 'react';

import { faChevronLeft, faChevronRight } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { SelectValueProps } from '@radix-ui/react-select';
import { Slot } from '@radix-ui/react-slot';
import { Select, SelectContent, SelectItem, SelectPortal, SelectTrigger, SelectValue } from '../Select';
import { cn } from '../utils';
import {
    paginationContentClasses,
    paginationControlsClasses,
    paginationDisabledControlClasses,
    paginationEllipsisClasses,
    paginationLinkClasses,
    paginationNavClasses,
    paginationPageSizeClasses,
    paginationStyles,
} from './Pagination.styles';

const PaginationNav = ({ className, ...props }: React.ComponentProps<'nav'>) => (
    <nav role='navigation' aria-label='pagination' className={cn(paginationNavClasses, className)} {...props} />
);
PaginationNav.displayName = 'PaginationNav';

const PaginationContent = forwardRef<HTMLDivElement, React.ComponentProps<'div'>>(({ className, ...props }, ref) => (
    <div ref={ref} className={cn(paginationContentClasses, className)} {...props} />
));
PaginationContent.displayName = 'PaginationContent';

type PaginationLinkProps = {
    isActive?: boolean;
    asChild?: boolean;
} & React.ComponentProps<'button'>;

const PaginationItem = forwardRef<HTMLDivElement, React.ComponentProps<'div'>>(({ className, ...props }, ref) => (
    <div ref={ref} className={cn(className)} {...props} />
));
PaginationItem.displayName = 'PaginationItem';

const PaginationLink = ({ className, isActive, asChild, ...props }: PaginationLinkProps) => {
    const Comp = asChild ? Slot : 'button';

    return (
        <Comp
            aria-current={isActive ? 'page' : undefined}
            className={cn(paginationLinkClasses, className)}
            {...props}
        />
    );
};
PaginationLink.displayName = 'PaginationLink';

const PaginationPrevious = ({ onClick, className, ...props }: React.ComponentProps<typeof PaginationLink>) => (
    <PaginationLink
        onClick={onClick}
        aria-label='Go to previous page'
        className={cn(paginationStyles.previous, className)}
        {...props}>
        <FontAwesomeIcon icon={faChevronLeft} />
    </PaginationLink>
);
PaginationPrevious.displayName = 'PaginationPrevious';

const PaginationNext = ({ onClick, className, ...props }: React.ComponentProps<typeof PaginationLink>) => (
    <PaginationLink
        onClick={onClick}
        aria-label='Go to next page'
        className={cn(paginationStyles.next, className)}
        {...props}>
        <FontAwesomeIcon icon={faChevronRight} />
    </PaginationLink>
);
PaginationNext.displayName = 'PaginationNext';

const PaginationEllipsis = ({ className, ...props }: React.ComponentProps<'span'>) => (
    <span aria-hidden className={cn(paginationEllipsisClasses, className)} {...props}></span>
);
PaginationEllipsis.displayName = 'PaginationEllipsis';

interface PaginationSelectProps extends React.ComponentProps<typeof Select> {
    options: string[];
    placeholder?: SelectValueProps['placeholder'];
}
const PaginationSelect = (props: PaginationSelectProps) => {
    const { options, placeholder, ...rest } = props;

    const selectItems = options.map((value) => ({ value, display: value }));

    return (
        <Select {...rest}>
            <SelectTrigger className={paginationStyles.selectTrigger}>
                <SelectValue placeholder={placeholder} />
            </SelectTrigger>
            <SelectPortal>
                <SelectContent>
                    {selectItems.map((option) => (
                        <SelectItem key={option.value} value={option.value}>
                            {option.display}
                        </SelectItem>
                    ))}
                </SelectContent>
            </SelectPortal>
        </Select>
    );
};

export interface PaginationProps extends React.ComponentProps<'nav'> {
    page: number;
    rowsPerPage: number;
    count: number;
    paginationOptions?: string[];
    defaultPaginationValue?: string;
    onPageChange: (page: number) => void;
    onRowsPerPageChange: (rowsPerPage: number) => void;
}

const Pagination: React.FC<PaginationProps> = (props) => {
    const {
        page,
        rowsPerPage,
        count,
        paginationOptions,
        defaultPaginationValue,
        onPageChange,
        onRowsPerPageChange,
        className,
        ...rest
    } = props;

    const handlePageChange = (incrementor: number) => () => {
        onPageChange(page + incrementor);
    };

    const handleValueChange = (value: string) => {
        if (isNaN(Number(value))) return;
        onPageChange(1);
        onRowsPerPageChange(Number(value));
    };

    const lowerBoundary = count === 0 ? 0 : rowsPerPage * page + 1;
    const upperBoundary = rowsPerPage * (page + 1) > count ? count : rowsPerPage * (page + 1);

    const selectItems = paginationOptions ?? ['5', '10', '25', '100'];

    return (
        <PaginationNav className={cn(paginationStyles.tableNav, className)} {...rest}>
            <PaginationContent>
                <PaginationItem className={paginationPageSizeClasses}>
                    Rows per page:
                    <PaginationSelect
                        options={selectItems}
                        defaultValue={defaultPaginationValue ?? selectItems[0]}
                        onValueChange={handleValueChange}
                    />
                </PaginationItem>
                <PaginationItem className={paginationControlsClasses}>
                    {lowerBoundary} - {upperBoundary} of {count}
                </PaginationItem>
                <PaginationItem>
                    <PaginationPrevious
                        onClick={handlePageChange(-1)}
                        disabled={lowerBoundary <= 1}
                        className={paginationDisabledControlClasses}
                    />
                    <PaginationNext
                        onClick={handlePageChange(1)}
                        disabled={upperBoundary >= count}
                        className={paginationDisabledControlClasses}
                    />
                </PaginationItem>
            </PaginationContent>
        </PaginationNav>
    );
};

export {
    Pagination,
    PaginationContent,
    PaginationEllipsis,
    PaginationLink,
    PaginationNav,
    PaginationNext,
    PaginationPrevious,
};
