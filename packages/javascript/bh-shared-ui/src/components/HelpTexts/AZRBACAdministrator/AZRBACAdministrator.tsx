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

const General = () => (
    <p>
        The principal holds the Azure Role Based Access Control Administrator role at the target scope. The role can
        manage Azure role assignments within its scope, including assignments on descendant resources.
    </p>
);

const Abuse = () => (
    <p>Control of the principal can grant access to resources within the effective scope of the role assignment.</p>
);

const Opsec = () => <p>Azure Activity Log records changes to role assignments.</p>;

const References = () => (
    <ul>
        <li>
            <a href='https://bloodhound.specterops.io/resources/edges/az-rbac-administrator'>AZRBACAdministrator</a>
        </li>
        <li>
            <a href='https://learn.microsoft.com/en-us/azure/role-based-access-control/built-in-roles/privileged#role-based-access-control-administrator'>
                Role Based Access Control Administrator
            </a>
        </li>
    </ul>
);

const AZRBACAdministrator = {
    general: General,
    abuse: Abuse,
    opsec: Opsec,
    references: References,
};

export default AZRBACAdministrator;
