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

import { Typography } from 'doodle-ui';
import { FC } from 'react';

const WindowsAbuse: FC = () => {
    return (
        <>
            <Typography variant='body2'>An attacker may perform this attack in the following steps:</Typography>
            <Typography variant='body2'>
                <b>Step 1</b>: Request a certificate from the affected Schema Version 1 template against an unpatched
                enterprise CA, including both a privileged target principal in the Subject Alternative Name (SAN) and an
                injected Application Policies extension (<code>1.3.6.1.4.1.311.21.10</code>) specifying Client
                Authentication (<code>1.3.6.1.5.5.7.3.2</code>).
            </Typography>
            <Typography variant='body2'>
                When using custom CSR generation or ADCS tooling, supply the target principal UPN/SID in the SAN and
                add the Client Authentication application policy OID before submitting the request to the enterprise CA.
            </Typography>
            <Typography variant='body2'>
                <b>Step 2</b>: Authenticate as the target principal over Schannel against an LDAPS-enabled Domain
                Controller using the issued PFX certificate (PKINIT fails when the template retains a non-authentication
                EKU such as Server Authentication, whereas Schannel honors the injected Client Authentication
                application policy):
            </Typography>
            <Typography component={'pre'}>
                {'Certipy.exe auth -pfx administrator.pfx -dc-ip 10.0.0.100 -ldap-shell'}
            </Typography>
        </>
    );
};

export default WindowsAbuse;
