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

import { fromJS, List } from 'immutable';
import { render, screen } from '../../../test-utils';
import { OperationSummaryWithEdition } from './OperationsEditionPlugin';

const getComponent = (name: string) => {
    const components: Record<string, React.FC<any>> = {
        authorizeOperationBtn: () => null,
        OperationSummaryMethod: ({ method }) => <span>{method}</span>,
        OperationSummaryPath: () => <span>/api/v2/test</span>,
        JumpToPath: () => null,
    };

    return components[name];
};

const baseOperationProps = {
    summary: 'Test endpoint',
    isAuthorized: false,
    method: 'get',
    op: { summary: 'Test endpoint' },
    showSummary: true,
    path: '/api/v2/test',
    displayOperationId: false,
};

const renderOperationSummary = ({
    isCommunity = true,
    isEnterprise = true,
    deprecated = false,
}: {
    isCommunity?: boolean;
    isEnterprise?: boolean;
    deprecated?: boolean;
} = {}) =>
    render(
        <OperationSummaryWithEdition
            isShown={false}
            toggleShown={vi.fn()}
            getComponent={getComponent}
            authActions={{}}
            authSelectors={{}}
            operationProps={fromJS({ ...baseOperationProps, deprecated })}
            specPath={List()}
            isCommunity={isCommunity}
            isEnterprise={isEnterprise}
        />
    );

describe('OperationSummaryWithEdition', () => {
    it('shows the Enterprise BloodHound dog logo in the Enterprise brand color when the endpoint is available', () => {
        renderOperationSummary({ isEnterprise: true });

        const [, enterpriseLogoLabel] = screen.getAllByText('app-icon-bh-logo');
        const enterpriseLogo = enterpriseLogoLabel.closest('svg');

        expect(enterpriseLogo).toHaveAttribute('aria-hidden', 'true');
        expect(enterpriseLogo).toHaveStyle({ color: 'var(--bhe-main)' });
    });

    it('shows the Community BloodHound dog logo in the Community brand color when the endpoint is available', () => {
        renderOperationSummary({ isCommunity: true });
        const [communityLogoLabel] = screen.getAllByText('app-icon-bh-logo');
        const communityLogo = communityLogoLabel.closest('svg');

        expect(communityLogo).toHaveAttribute('aria-hidden', 'true');
        expect(communityLogo).toHaveStyle({ color: 'var(--bhce-main)' });
    });

    it('shows the Enterprise BloodHound dog logo in the disabled color when the endpoint is unavailable', () => {
        renderOperationSummary({ isEnterprise: false });

        const [, enterpriseLogoLabel] = screen.getAllByText('app-icon-bh-logo');
        const enterpriseLogo = enterpriseLogoLabel.closest('svg');

        expect(enterpriseLogo).toHaveClass('text-disabled');
        expect(enterpriseLogo?.style.color).toBe('');
    });

    it('includes edition availability in the operation button name', () => {
        renderOperationSummary({ isCommunity: true, isEnterprise: false });

        expect(screen.getByRole('button')).toHaveAccessibleName(
            'get /api/v2/test. Available in BloodHound Community Edition. Not available in BloodHound Enterprise'
        );
    });

    it('marks deprecated operations in the button name and with a visible badge', () => {
        renderOperationSummary({ deprecated: true });

        expect(screen.getByRole('button')).toHaveAccessibleName(
            'get /api/v2/test. Deprecated. Available in BloodHound Community Edition. Available in BloodHound Enterprise'
        );
        expect(screen.getByText('Deprecated')).toBeVisible();
    });

    it('does not show the deprecated badge for operations that are not deprecated', () => {
        renderOperationSummary();

        expect(screen.queryByText('Deprecated')).not.toBeInTheDocument();
    });

    it('shows the Community BloodHound dog logo in the disabled color when the endpoint is unavailable', () => {
        renderOperationSummary({ isCommunity: false });

        const [communityLogoLabel] = screen.getAllByText('app-icon-bh-logo');
        const communityLogo = communityLogoLabel.closest('svg');

        expect(communityLogo).toHaveClass('text-disabled');
        expect(communityLogo?.style.color).toBe('');
    });
});
