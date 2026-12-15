// Copyright 2024 Specter Ops, Inc.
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

export const addOpacityToHex = (hex: string, percent: number): string => {
    if (percent > 100) percent = 100;
    if (percent < 0) percent = 0;

    return `${hex}${Math.floor((percent / 100) * 255)
        .toString(16)
        .padStart(2, '0')}`;
};

// TODO BED-10952
export const graphLinkColors = {
    // BED-10952 follow-up. No exact palette match.
    default: '#444',
    // BED-10952 follow-up. No exact palette match.
    warning: '#faf263',
    // BED-10952 follow-up. No exact palette match.
    error: '#e84a49',
} as const;

export const graphLabelFill = 'rgba(255,255,255,0.9)';

export const statusIconColors = {
    error: 'red',
    success: 'green',
    inactive: 'gray',
} as const;
