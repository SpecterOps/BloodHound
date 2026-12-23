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

import { Link } from 'doodle-ui';
import { FC } from 'react';

const References: FC = () => {
    return (
        <div className='overflow-x-auto'>
            <Link href='https://labs.withsecure.com/publications/ou-having-a-laugh'>
                https://labs.withsecure.com/publications/ou-having-a-laugh
            </Link>
            <br />
            <Link href='https://www.synacktiv.com/publications/ounedpy-exploiting-hidden-organizational-units-acl-attack-vectors-in-active-directory'>
                https://www.synacktiv.com/publications/ounedpy-exploiting-hidden-organizational-units-acl-attack-vectors-in-active-directory
            </Link>
            <br />
            <Link href='https://www.synacktiv.com/publications/site-unseen-enumerating-and-attacking-active-directory-sites'>
                https://www.synacktiv.com/publications/site-unseen-enumerating-and-attacking-active-directory-sites
            </Link>
        </div>
    );
};

export default References;
