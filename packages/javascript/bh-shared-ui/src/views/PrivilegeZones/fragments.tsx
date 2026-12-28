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
import { FC, useContext } from 'react';
import { PrivilegeZonesContext } from './PrivilegeZonesContext';

import { Button, ButtonVariants, Link } from 'doodle-ui';
import { AppLink } from '../../components';
import { usePZPathParams } from '../../hooks';

const docsBasePath = 'bloodhound.specterops.io/analyze-data';
const pzPath = 'privilege-zones';

export const RulesLink: FC = () => {
    return <Link href={`https://${docsBasePath}/${pzPath}/selectors`}>Learn more about Rules</Link>;
};

export const ZonesLink: FC = () => {
    return <Link href={`https://${docsBasePath}/${pzPath}/zones`}>Learn more about Zones</Link>;
};

export const LabelsLink: FC = () => {
    return <Link href={`https://${docsBasePath}/${pzPath}/labels`}>Learn more about Labels</Link>;
};

export const EditTagButtonLink: FC = () => {
    const { tagId, tagType, tagTypeDisplay, tagEditLink } = usePZPathParams();
    if (!tagId) {
        return (
            <Button variant='secondary' disabled>
                Edit {tagTypeDisplay}
            </Button>
        );
    }

    return (
        <AppLink
            data-testid='privilege-zones_edit-tag-link'
            aria-label={`Edit ${tagTypeDisplay}`}
            to={tagEditLink(tagId, tagType)}
            className={ButtonVariants({
                variant: 'secondary',
            })}>
            Edit {tagTypeDisplay}
        </AppLink>
    );
};

export const CreateRuleButtonLink: FC = () => {
    const { tagId, ruleCreateLink } = usePZPathParams();
    if (!tagId) {
        return (
            <Button variant='secondary' disabled>
                Create Rule
            </Button>
        );
    }

    return (
        <AppLink
            data-testid='privilege-zones_create-rule-link'
            aria-label='Create Rule'
            to={ruleCreateLink(tagId)}
            className={ButtonVariants({
                variant: 'secondary',
            })}>
            Create Rule
        </AppLink>
    );
};

export const EditRuleButtonLink: FC = () => {
    const { tagId, ruleEditLink, ruleId } = usePZPathParams();
    if (!tagId || !ruleId) {
        return (
            <Button variant='secondary' disabled>
                Edit Rule
            </Button>
        );
    }

    return (
        <AppLink
            data-testid='privilege-zones_edit-rule-link'
            aria-label='Edit Rule'
            to={ruleEditLink(tagId, ruleId)}
            className={ButtonVariants({
                variant: 'secondary',
            })}>
            Edit Rule
        </AppLink>
    );
};

export const PageDescription: FC = () => {
    const { SupportLink } = useContext(PrivilegeZonesContext);

    return (
        <p className='mt-6'>
            Use Privilege Zones to segment and organize Objects based on sensitivity and access level.
            <br />
            Learn about <Link href={`https://${docsBasePath}/${pzPath}/overview`}>setup and best practices</Link>.{' '}
            <span>{SupportLink && <SupportLink />}</span>
        </p>
    );
};
