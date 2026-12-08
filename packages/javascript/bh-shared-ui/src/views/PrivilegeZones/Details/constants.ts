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
import { optionStyles } from '../../../components/DropdownSelector/constants';
import { cn } from '../../../utils';

export const accordionOptionStyles = cn(optionStyles, 'block h-10 px-1 text-left');
export const disabledStylesOverride = 'disabled:!text-main disabled:dark:!text-common-white disabled:!opacity-100';
