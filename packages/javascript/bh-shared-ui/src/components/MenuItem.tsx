// Copyright 2023 Specter Ops, Inc.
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

import { Box } from '@mui/material';
import makeStyles from '@mui/styles/makeStyles';
import clsx from 'clsx';
import React, { DataHTMLAttributes } from 'react';
import { adaptClickHandlerToKeyDown } from '../utils/adaptClickHandlerToKeyDown';

const useStyles = makeStyles((theme) => ({
    container: {
        display: 'flex',
        flexDirection: 'row',
        alignItems: 'center',
        borderBottom: '3px solid transparent',
        cursor: 'pointer',
        marginRight: theme.spacing(4),
        whiteSpace: 'nowrap',
        '&:hover': {
            borderBottom: `3px solid var(--menu-item-hover-border)`,
        },
        '&.active': {
            color: theme.palette.color.links,
            borderBottom: `3px solid ${theme.palette.color.links}`,
            '&:hover': {
                borderBottom: `3px solid ${theme.palette.color.links}`,
            },
            '& svg': {
                color: theme.palette.color.links,
            },
        },
    },
    icon: {
        marginRight: theme.spacing(1),
    },
    title: {
        textTransform: 'uppercase',
        fontSize: '0.875rem',
        lineHeight: 1.5,
        fontWeight: 500,
        letterSpacing: '0.0075em',
    },
}));

interface MenuItemProps extends DataHTMLAttributes<HTMLDivElement> {
    title: string;
    active: boolean;
    icon?: React.ReactElement;
    onClick: () => void;
}

const MenuItem: React.FC<MenuItemProps> = ({ title, active, icon, onClick, className, ...rest }) => {
    const classes = useStyles();

    return (
        <div
            tabIndex={0}
            role='button'
            className={clsx(classes.container, { active }, className)}
            onClick={onClick}
            onKeyDown={adaptClickHandlerToKeyDown(onClick)}
            {...rest}>
            {icon && <Box className={classes.icon}>{icon}</Box>}
            <Box className={clsx(classes.title, 'noselect menu-item-title')}>{title}</Box>
        </div>
    );
};

export default MenuItem;
