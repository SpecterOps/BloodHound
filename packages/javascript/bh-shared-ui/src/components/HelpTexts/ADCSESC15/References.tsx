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

import { Link } from 'doodle-ui';
import { FC } from 'react';

const References: FC = () => {
    return (
        <div className='overflow-x-auto'>
            <Link href='https://trustedsec.com/blog/ekuwu-not-just-another-ad-cs-esc'>
                TrustedSec - EKUwu: Not Just Another AD CS ESC (ESC15)
            </Link>
            <br />
            <Link href='https://msrc.microsoft.com/update-guide/vulnerability/CVE-2024-49019'>
                Microsoft Security Response Center - CVE-2024-49019
            </Link>
            <br />
            <Link href='https://github.com/ly4k/Certipy'>Certipy</Link>
            <br />
            <Link href='https://github.com/GhostPack/Rubeus'>Rubeus</Link>
        </div>
    );
};

export default References;
