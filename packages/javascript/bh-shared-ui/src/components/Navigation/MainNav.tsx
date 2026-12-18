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

import { faCaretRight, faExternalLink } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { IconButton, Tooltip, Typography } from 'doodle-ui';
import { FC, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { useLocation } from 'react-router-dom';
import { useApiVersion, useKeybindings, useNavExpanded } from '../../hooks';
import { privilegeZonesPath } from '../../routes';
import { cn, useAppNavigate } from '../../utils';
import { adaptClickHandlerToKeyDown } from '../../utils/adaptClickHandlerToKeyDown';
import { AppLink } from './AppLink';
import { navHoverClasses } from './Navigation.styles';
import { SkipLink } from './SkipLink';
import SubNav from './SubNav';
import type { MainNavData, MainNavDataListItem, MainNavLogoDataObject, NavActionItem, NavLinkItem } from './types';
import { isRouteActive } from './utils';

const MainNavLogo: FC<{ project: MainNavLogoDataObject['project']; isExpanded: boolean }> = ({
    project,
    isExpanded,
}) => {
    return (
        <div
            className='flex h-[72px] flex-none items-center border-b border-primary px-1 dark:border-neutral-4'
            data-testid='global_nav-home'>
            <AppLink
                aria-label='BloodHound home'
                className={cn(
                    'flex w-fit min-w-0 rounded p-1',
                    'focus-visible:outline-none focus-visible:focus-ring-inset focus-visible:[--focus-ring:var(--common-white)]'
                )}
                to={project.route}>
                <span className={cn('h-[30px] overflow-hidden', !isExpanded && 'w-10')} data-testid='global_nav-logo'>
                    {project.icon}
                </span>
            </AppLink>
        </div>
    );
};

const MainNavListItem: FC<{
    /** Whether the main nav is in its expanded (wide) state; controls tooltip visibility */
    isExpanded: boolean;
    /** Typography variant applied to the item label */
    labelVariant: 'h5' | 'body1';
    /** The navigation item data to render, either a link, action, or subnav trigger */
    item: MainNavDataListItem;
}> = ({ isExpanded, item, labelVariant }) => {
    const location = useLocation();
    const [isSubNavOpen, setIsSubNavOpen] = useState(false);
    const navItemRef = useRef<HTMLLIElement>(null);
    const subNavTriggerRef = useRef<HTMLDivElement>(null);
    const { control, icon, label, route, subNav, target, testId } = item;

    const isOutline = item.variant === 'outline';
    const isOutlinedIconOnly = isOutline && !isExpanded;
    const isActiveRoute = isRouteActive(location.pathname, route);
    const activeSubNavItem = subNav
        ?.flatMap((section) => section.items)
        .find((item) => isRouteActive(location.pathname, item.path));
    const isActiveSubNavRoute = !!activeSubNavItem;
    const isSubNavVisible = subNav && isSubNavOpen;

    // Handles nav item text color and background with hover/active interactions
    const navItemContainerClasses = cn(
        'rounded flex items-center cursor-pointer focus-within:focus-ring-inset focus-within:[--focus-ring:var(--common-white)]',
        {
            'border border-secondary dark:border-interactive': isOutline,
            'text-common-white bg-primary dark:text-interactive dark:bg-neutral-4':
                isActiveRoute || isActiveSubNavRoute,
        },
        !isActiveRoute && !isActiveSubNavRoute && `group ${navHoverClasses}`
    );

    // Full width ensures that even clicking white space activates menu item
    const navItemClasses = cn(
        'w-full min-w-0 overflow-hidden px-2 py-1 flex items-center gap-2 outline-none group-hover:cursor-pointer',
        {
            'h-10': isOutline,
            'h-8': !isOutline,
            'px-0': isOutlinedIconOnly,
        }
    );

    const navLabelClasses = cn('block min-w-0 truncate text-inherit', {
        'text-sm': isOutline,
        'px-0': isOutlinedIconOnly,
    });

    const labelElement = (
        <span
            className={cn('min-w-0 flex flex-1 items-center gap-2 overflow-hidden whitespace-nowrap', {
                'justify-center': isOutlinedIconOnly,
            })}>
            <span
                aria-hidden='true'
                className={cn('flex shrink-0 items-center justify-center', {
                    'h-7 w-8': isOutline,
                    'size-6': !isOutline,
                })}
                data-testid='global_nav-item-label-icon'>
                {icon}
            </span>
            {!isOutlinedIconOnly && (
                <Typography
                    className={navLabelClasses}
                    component='span'
                    data-testid='global_nav-item-label-text'
                    variant={labelVariant}>
                    {label}
                </Typography>
            )}
        </span>
    );

    const handleClickSubNav = () => {
        setIsSubNavOpen(!isSubNavOpen);
    };

    const closeSubNav = () => setIsSubNavOpen(false);

    const onClick = subNav ? handleClickSubNav : item.onClick;
    const onKeyDown = adaptClickHandlerToKeyDown(subNav ? handleClickSubNav : item.onClick);

    // If route is defined, render a link otherwise item is an action or subnav item
    const navItem = route ? (
        <AppLink
            aria-current={isActiveRoute ? 'page' : undefined}
            aria-label={isOutlinedIconOnly ? label : undefined}
            className={navItemClasses}
            data-testid={testId}
            // PZ pages discard environment query params so all Zone Objects are counted
            // Some Objects do not have an environmentId (domain sid or tenant id)
            // As such, even using the "all" environments param does not capture everything
            discardQueryParams={route.includes(privilegeZonesPath)}
            target={target}
            to={route}>
            {labelElement}
            {target === '_blank' && isExpanded && (
                <span aria-hidden='true' className='shrink-0'>
                    <FontAwesomeIcon icon={faExternalLink} size='xs' />
                </span>
            )}
        </AppLink>
    ) : (
        <div
            aria-current={isActiveSubNavRoute ? 'page' : undefined}
            aria-expanded={subNav ? isSubNavOpen : undefined}
            className={navItemClasses}
            data-testid={testId}
            onClick={onClick}
            onKeyDown={onKeyDown}
            ref={subNavTriggerRef}
            role='button'
            tabIndex={0}>
            {labelElement}
            {/* The current page link is unmounted while the subnav is closed. */}
            {activeSubNavItem && !isSubNavOpen && <span className='sr-only'>: {activeSubNavItem.label}</span>}
            {control && isExpanded && <span className='ml-1 shrink-0'>{control}</span>}
        </div>
    );

    return (
        <>
            <Tooltip
                contentProps={{ className: 'z-navToggle' }}
                rootProps={{ disabled: isExpanded || isSubNavOpen }}
                tooltip={label}
                tooltipPosition='right'>
                <li className={navItemContainerClasses} ref={subNav && navItemRef}>
                    {navItem}
                </li>
            </Tooltip>

            {isSubNavVisible &&
                navItemRef.current?.closest('nav') &&
                createPortal(
                    <SubNav
                        close={closeSubNav}
                        isExpanded={isExpanded}
                        sections={subNav}
                        triggerRef={subNavTriggerRef}
                    />,
                    navItemRef.current.closest('nav')!
                )}
        </>
    );
};

const MainNavFooter: FC<{
    /** Object containing image props */
    image: MainNavLogoDataObject['specterOps']['image'];
    isExpanded: boolean;
}> = ({ image, isExpanded }) => {
    const { data: apiVersionResponse, isSuccess } = useApiVersion();
    const apiVersion = isSuccess && apiVersionResponse?.server_version;

    return (
        <div
            className={cn(
                'w-[264px] shrink-0 overflow-hidden border-primary pl-4 pr-2 text-left dark:border-neutral-4',
                'transition-all duration-300 ease-in',
                {
                    'h-[58px] py-2 border-t opacity-100 visible': isExpanded,
                    'h-0 py-0 border-t-0 opacity-0 invisible': !isExpanded,
                }
            )}
            data-testid='global_nav-footer'>
            {/* App version */}
            <Typography
                className='text-palette-deep-purple-100'
                data-testid='global_nav-version-number'
                variant='subtitle2'>
                BloodHound: {apiVersion}
            </Typography>

            {/* SpecterOps logo */}
            <Typography
                className='flex items-center gap-1 text-inherit'
                component='div'
                data-testid='global_nav-powered-by'
                variant='caption'>
                Powered by
                <img
                    src={image.imageUrl}
                    alt={image.altText}
                    height={image.dimensions.height}
                    width={image.dimensions.width}
                    className={image.classes}
                />
            </Typography>
        </div>
    );
};

const MainNav: FC<{ mainNavData: MainNavData }> = ({ mainNavData }) => {
    const [isExpanded, setIsExpanded] = useNavExpanded();
    const navigate = useAppNavigate();

    const keybindings = useMemo(
        () =>
            [...mainNavData.primaryList, ...mainNavData.secondaryList]
                .filter((navItem): navItem is NavLinkItem | NavActionItem => !!navItem.route || !!navItem.onClick)
                .reduce((acc, curr, index) => {
                    return {
                        ...acc,
                        [`Digit${index + 1}`]:
                            'route' in curr
                                ? curr.target === '_blank'
                                    ? () => window.open(curr.route, '_blank')
                                    : () => navigate(curr.route)
                                : () => curr.onClick?.(),
                    };
                }, {}),
        [mainNavData, navigate]
    );

    useKeybindings(keybindings);

    const handleToggleNav = () => setIsExpanded(!isExpanded);

    return (
        <>
            <SkipLink href='#content-wrapper'>Skip to main content</SkipLink>
            {/* Nav expand/collapse button */}
            <IconButton
                aria-expanded={isExpanded}
                aria-label='Toggle Navigation'
                className={cn(
                    'h-6 w-6 rounded-full p-1',
                    'text-common-white bg-primary dark:text-main dark:bg-neutral-5',
                    'hover:text-common-white hover:bg-secondary dark:hover:text-main dark:hover:bg-neutral-3',
                    'active:text-common-white active:bg-primary-variant dark:active:text-main dark:active:bg-neutral-2',
                    'focus-visible:text-common-white focus-visible:bg-secondary focus-visible:focus-ring-inset focus-visible:[--focus-ring:var(--common-white)]',
                    'dark:focus-visible:text-white dark:focus-visible:bg-neutral-3'
                )}
                onClick={handleToggleNav}
                size={16}
                tooltipPosition='right'
                // Negative right margin allows button to hover outside nav bar bounds
                triggerClassName={cn('absolute top-14 z-navToggle transition-all duration-300 ease-in', {
                    'rotate-180 left-[15.5rem]': isExpanded,
                    'left-10': !isExpanded,
                })}>
                <FontAwesomeIcon icon={faCaretRight} />
            </IconButton>

            <nav
                id='global-navigation'
                aria-label='Global navigation'
                tabIndex={-1}
                className={cn(
                    'flex flex-col flex-none font-medium z-nav print:hidden overflow-hidden',
                    'transition-all duration-300 ease-in',
                    'text-common-white bg-primary-variant dark:text-main dark:bg-[var(--nav-dark-fill)] dark:border-r dark:border-r-[var(--nav-dark-divider)]',
                    { 'basis-nav-width': !isExpanded, 'basis-nav-width-expanded': isExpanded }
                )}>
                {/* Bloodhound logo */}
                <MainNavLogo project={mainNavData.logo.project} isExpanded={isExpanded} />

                <div className='flex flex-col h-full overflow-x-hidden overflow-y-auto'>
                    {/* Nav menu top and bottom lists of items */}
                    <ul className='flex flex-col flex-grow gap-4 px-2 py-4' data-testid='global_nav-primary-list'>
                        {mainNavData.primaryList.map((item: MainNavDataListItem) => (
                            <MainNavListItem item={item} isExpanded={isExpanded} key={item.testId} labelVariant='h5' />
                        ))}
                    </ul>

                    <ul className='flex flex-col gap-2 px-2 py-4' data-testid='global_nav-secondary-list'>
                        {mainNavData.secondaryList.map((item: MainNavDataListItem) => (
                            <MainNavListItem
                                item={item}
                                isExpanded={isExpanded}
                                key={item.testId}
                                labelVariant='body1'
                            />
                        ))}
                    </ul>

                    <MainNavFooter image={mainNavData.logo.specterOps.image} isExpanded={isExpanded} />
                </div>
            </nav>
        </>
    );
};

export default MainNav;
