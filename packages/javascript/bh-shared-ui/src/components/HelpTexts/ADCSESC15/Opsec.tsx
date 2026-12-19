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

const Opsec: FC = () => {
    return (
        <Typography variant='body2'>
            When the affected certificate authority issues the certificate to the attacker, it will retain a local copy
            of that certificate in its issued certificates database, including the injected Application Policies and
            Subject Alternative Name extensions. Defenders can inspect issued certificates and audit enrollment events
            for anomalous Schema Version 1 requests containing Client Authentication or Certificate Request Agent
            application policies.
        </Typography>
    );
};

export default Opsec;
