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

export type IconStatus = 'error' | 'info' | 'success' | 'warning';

/**
 * Status colors for icons and other graphics. Prefer `<AppIcon.X status='warning' />`; use these classes for icons
 * that are not AppIcons, such as FontAwesome icons. They are too light for body text in light mode: use the plain
 * `text-{status}` colors for text.
 */
export const statusIconClasses: Record<IconStatus, string> = {
    error: 'text-error-icon',
    info: 'text-info-icon',
    success: 'text-success-icon',
    warning: 'text-warning-icon',
};
