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
import { invalidControlClasses, outlinedControlClasses } from '../formControl.styles';
import { cn } from '../utils';

export const textareaStyles = cn(
    'w-full resize-none',
    outlinedControlClasses,
    'text-main',
    'placeholder:text-form-placeholder',
    'enabled:hover:border-secondary',
    'focus:outline-none focus:focus-ring focus:border-control enabled:hover:focus:border-[var(--textarea-hover-focus-border)]',
    'disabled:cursor-not-allowed disabled:border-input-disabled disabled:bg-[var(--textarea-disabled-fill)] disabled:text-disabled disabled:placeholder:text-disabled disabled:opacity-100',
    'transition-[color,box-shadow] md:text-sm',
    invalidControlClasses
);
