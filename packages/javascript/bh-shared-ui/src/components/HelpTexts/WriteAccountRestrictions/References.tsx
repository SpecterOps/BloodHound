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
            <Link href='https://dirkjanm.io/abusing-forgotten-permissions-on-precreated-computer-objects-in-active-directory/'>
                https://dirkjanm.io/abusing-forgotten-permissions-on-precreated-computer-objects-in-active-directory/
            </Link>
            <Link href='https://eladshamir.com/2019/01/28/Wagging-the-Dog.html'>
                https://eladshamir.com/2019/01/28/Wagging-the-Dog.html
            </Link>
            <br />
            <Link href='https://github.com/GhostPack/Rubeus#s4u'>https://github.com/GhostPack/Rubeus#s4u</Link>
            <br />
            <Link href='https://gist.github.com/HarmJ0y/224dbfef83febdaf885a8451e40d52ff'>
                https://gist.github.com/HarmJ0y/224dbfef83febdaf885a8451e40d52ff
            </Link>
            <br />
            <Link href='https://blog.harmj0y.net/redteaming/another-word-on-delegation/'>
                https://blog.harmj0y.net/redteaming/another-word-on-delegation/
            </Link>
            <br />
            <Link href='https://github.com/PowerShellMafia/PowerSploit/blob/dev/Recon/PowerView.ps1'>
                https://github.com/PowerShellMafia/PowerSploit/blob/dev/Recon/PowerView.ps1
            </Link>
            <br />
            <Link href='https://github.com/Kevin-Robertson/Powermad#new-machineaccount'>
                https://github.com/Kevin-Robertson/Powermad#new-machineaccount
            </Link>
            <br />
            <Link href='https://www.thehacker.recipes/ad/movement/dacl'>
                https://www.thehacker.recipes/ad/movement/dacl
            </Link>
            <br />
            <Link href='https://www.thehacker.recipes/ad/movement/domain-settings/machineaccountquota'>
                https://www.thehacker.recipes/ad/movement/domain-settings/machineaccountquota
            </Link>
            <br />
            <Link href='https://www.thehacker.recipes/ad/movement/kerberos/delegations/rbcd'>
                https://www.thehacker.recipes/ad/movement/kerberos/delegations/rbcd
            </Link>
        </div>
    );
};

export default References;
