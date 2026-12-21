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

import React from 'react';
import { BasePath, BaseSVG, BaseSVGProps } from './utils';

export const Sidebar: React.FC<BaseSVGProps> = (props) => {
    return (
        <BaseSVG name='sidebar' xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16' fill='none' {...props}>
            <BasePath d='M1.59998 4.00432C1.59998 2.67619 2.67623 1.6 4.0043 1.6H11.9949C13.3236 1.6 14.3998 2.67625 14.3998 4.00432V11.9949C14.3998 13.3236 13.3236 14.3998 11.9955 14.3998H4.0043C2.67617 14.3998 1.59998 13.3236 1.59998 11.9955V4.00432ZM3.19998 4.00432V11.9949C3.19998 12.4399 3.55998 12.7999 4.00434 12.7999H11.9949C12.4399 12.7999 12.7999 12.4399 12.7999 11.9955V4.0043C12.7999 3.55993 12.4399 3.19993 11.9955 3.19993H4.00433C3.55996 3.19993 3.19998 3.55995 3.19998 4.00432ZM5.59998 3.19995H7.19998V12.8H5.59998V3.19995Z' />
        </BaseSVG>
    );
};
