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

import { icon, IconParams, library } from '@fortawesome/fontawesome-svg-core';
import {
    faArrowsLeftRightToLine,
    faBolt,
    faBox,
    faBoxOpen,
    faBuilding,
    faClipboardCheck,
    faClipboardList,
    faCloud,
    faCog,
    faCube,
    faCubes,
    faDesktop,
    faGlobe,
    faIdCard,
    faKey,
    faLandmark,
    faList,
    faLock,
    faMap,
    faMapMarker,
    faMapSigns,
    faObjectGroup,
    faQuestion,
    faRobot,
    fas,
    faServer,
    faSitemap,
    faStore,
    faUser,
    faUsers,
    faWindowRestore,
    IconDefinition,
} from '@fortawesome/free-solid-svg-icons';
import { commonColors } from 'doodle-ui';
import tailwindColors from 'tailwindcss/colors.js';
import { ActiveDirectoryNodeKind, AzureNodeKind } from '../graphSchema';

library.add(fas);

export type IconInfo = {
    icon: IconDefinition;
    color: string;
    url?: string;
};

export type IconDictionary = {
    [index: string]: IconInfo;
};

export const NODE_SCALE = '0.6';
export const GLYPH_SCALE = '0.5';

export const DEFAULT_ICON_COLOR = commonColors.black;
export const DEFAULT_ICON_BACKGROUND_COLOR = commonColors.white;

export const DEFAULT_GLYPH_BACKGROUND_COLOR = DEFAULT_ICON_COLOR;
export const DEFAULT_GLYPH_COLOR = DEFAULT_ICON_BACKGROUND_COLOR;

export const NODE_ICONS: IconDictionary = {
    [ActiveDirectoryNodeKind.User]: {
        icon: faUser,
        // BED-10952 follow-up. No exact palette match.
        color: '#17E625',
    },

    [ActiveDirectoryNodeKind.Group]: {
        icon: faUsers,
        // BED-10952 follow-up. No exact palette match.
        color: '#DBE617',
    },

    [ActiveDirectoryNodeKind.Computer]: {
        icon: faDesktop,
        // BED-10952 follow-up. No exact palette match.
        color: '#E67873',
    },

    [ActiveDirectoryNodeKind.Domain]: {
        icon: faGlobe,
        // BED-10952 follow-up. No exact palette match.
        color: '#17E6B9',
    },

    [ActiveDirectoryNodeKind.GPO]: {
        icon: faList,
        // BED-10952 follow-up. No exact palette match.
        color: '#998EFD',
    },

    [ActiveDirectoryNodeKind.AIACA]: {
        icon: faArrowsLeftRightToLine,
        // BED-10952 follow-up. No exact palette match.
        color: '#9769F0',
    },

    [ActiveDirectoryNodeKind.RootCA]: {
        icon: faLandmark,
        // BED-10952 follow-up. No exact palette match.
        color: '#6968E8',
    },

    [ActiveDirectoryNodeKind.EnterpriseCA]: {
        icon: faBuilding,
        // BED-10952 follow-up. No exact palette match.
        color: '#4696E9',
    },

    [ActiveDirectoryNodeKind.NTAuthStore]: {
        icon: faStore,
        // BED-10952 follow-up. No exact palette match.
        color: '#D575F5',
    },

    [ActiveDirectoryNodeKind.CertTemplate]: {
        icon: faIdCard,
        // BED-10952 follow-up. No exact palette match.
        color: '#B153F3',
    },

    [ActiveDirectoryNodeKind.IssuancePolicy]: {
        icon: faClipboardCheck,
        // BED-10952 follow-up. No exact palette match.
        color: '#99B2DD',
    },

    [ActiveDirectoryNodeKind.Site]: {
        icon: faMapSigns,
        color: tailwindColors.teal[400].toUpperCase(),
    },

    [ActiveDirectoryNodeKind.SiteServer]: {
        icon: faMapMarker,
        color: tailwindColors.blue[400].toUpperCase(),
    },

    [ActiveDirectoryNodeKind.SiteSubnet]: {
        icon: faMap,
        color: tailwindColors.amber[500].toUpperCase(),
    },

    [ActiveDirectoryNodeKind.OU]: {
        icon: faSitemap,
        // BED-10952 follow-up. No exact palette match.
        color: '#FFAA00',
    },

    [ActiveDirectoryNodeKind.Container]: {
        icon: faBox,
        // BED-10952 follow-up. No exact palette match.
        color: '#F79A78',
    },

    [AzureNodeKind.User]: {
        icon: faUser,
        // BED-10952 follow-up. No exact palette match.
        color: '#34D2EB',
    },

    [AzureNodeKind.Group]: {
        icon: faUsers,
        // BED-10952 follow-up. No exact palette match.
        color: '#F57C9B',
    },

    [AzureNodeKind.Tenant]: {
        icon: faCloud,
        // BED-10952 follow-up. No exact palette match.
        color: '#54F2F2',
    },

    [AzureNodeKind.Subscription]: {
        icon: faKey,
        // BED-10952 follow-up. No exact palette match.
        color: '#D2CCA1',
    },

    [AzureNodeKind.ResourceGroup]: {
        icon: faCube,
        // BED-10952 follow-up. No exact palette match.
        color: '#89BD9E',
    },

    [AzureNodeKind.VM]: {
        icon: faDesktop,
        // BED-10952 follow-up. No exact palette match.
        color: '#F9ADA0',
    },
    [AzureNodeKind.WebApp]: {
        icon: faObjectGroup,
        // BED-10952 follow-up. No exact palette match.
        color: '#4696E9',
    },
    [AzureNodeKind.LogicApp]: {
        icon: faSitemap,
        // BED-10952 follow-up. No exact palette match.
        color: '#9EE047',
    },

    [AzureNodeKind.AutomationAccount]: {
        icon: faCog,
        // BED-10952 follow-up. No exact palette match.
        color: '#F4BA44',
    },

    [AzureNodeKind.FunctionApp]: {
        icon: faBolt,
        // BED-10952 follow-up. No exact palette match.
        color: '#F4BA44',
    },

    [AzureNodeKind.ContainerRegistry]: {
        icon: faBoxOpen,
        // BED-10952 follow-up. No exact palette match.
        color: '#0885D7',
    },

    [AzureNodeKind.ManagedCluster]: {
        icon: faCubes,
        // BED-10952 follow-up. No exact palette match.
        color: '#326CE5',
    },

    [AzureNodeKind.Device]: {
        icon: faDesktop,
        // BED-10952 follow-up. No exact palette match.
        color: '#B18FCF',
    },

    [AzureNodeKind.KeyVault]: {
        icon: faLock,
        // BED-10952 follow-up. No exact palette match.
        color: '#ED658C',
    },

    [AzureNodeKind.App]: {
        icon: faWindowRestore,
        // BED-10952 follow-up. No exact palette match.
        color: '#03FC84',
    },

    [AzureNodeKind.VMScaleSet]: {
        icon: faServer,
        // BED-10952 follow-up. No exact palette match.
        color: '#007CD0',
    },

    [AzureNodeKind.ServicePrincipal]: {
        icon: faRobot,
        // BED-10952 follow-up. No exact palette match.
        color: '#C1D6D6',
    },

    [AzureNodeKind.Role]: {
        icon: faClipboardList,
        // BED-10952 follow-up. No exact palette match.
        color: '#ED8537',
    },

    [AzureNodeKind.ManagementGroup]: {
        icon: faSitemap,
        // BED-10952 follow-up. No exact palette match.
        color: '#BD93D8',
    },

    [AzureNodeKind.FederatedIdentityCredential]: {
        icon: faKey,
        // BED-10952 follow-up. No exact palette match.
        color: '#FFEE8C',
    },
};

export const UNKNOWN_ICON: IconInfo = {
    icon: faQuestion,
    color: DEFAULT_ICON_BACKGROUND_COLOR,
};

/**
 * Returns icon metadata for a given icon name.
 *
 * This function checks the user-provided customIcons dictionary first,
 * allowing users to override the default icon definitions. If no override
 * is found, it falls back to the built-in NODE_ICON map. If the icon name
 * is unrecognized, a question-mark fallback icon is returned.
 */
export const GetIconInfo = (iconName: string, customIcons: IconDictionary): IconInfo => {
    if (iconName in customIcons) {
        return customIcons[iconName];
    }

    if (iconName in NODE_ICONS) {
        return NODE_ICONS[iconName];
    }

    return UNKNOWN_ICON;
};

export const getModifiedSvgUrlFromIcon = (iconDefinition: IconDefinition, iconParams?: IconParams): string => {
    const params = iconParams ?? { styles: { 'transform-origin': 'center' } };

    const modifiedIcon = icon(iconDefinition, {
        styles: { 'transform-origin': 'center', ...params.styles },
    });

    const svg = modifiedIcon.html[0];

    const amendedSvg = svg.replace(/<svg/, '<svg width="200" height="200"');

    const blob = new Blob([amendedSvg], { type: 'image/svg+xml' });

    return URL.createObjectURL(blob);
};
