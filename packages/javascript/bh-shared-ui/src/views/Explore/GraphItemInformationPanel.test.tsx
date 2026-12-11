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

import { GraphProjectionProvider } from '../../hooks/useGraphProjection';
import { render, screen } from '../../test-utils';
import { GraphProjectionController } from '../../utils/graphProjection';
import { MEMBER_OF_GROUP_ID, memberOfInput } from '../../utils/graphProjection/mocks';
import GraphItemInformationPanel from './GraphItemInformationPanel';

const renderPanel = (selectedItem: string, withProvider = true) => {
    const controller = new GraphProjectionController();
    controller.setGraph(memberOfInput(), 'query');
    const panel = <GraphItemInformationPanel />;

    return render(
        withProvider ? (
            <GraphProjectionProvider value={{ controller, snapshot: controller.getSnapshot() }}>
                {panel}
            </GraphProjectionProvider>
        ) : (
            panel
        ),
        { route: `/?selectedItem=${encodeURIComponent(selectedItem)}` }
    );
};

describe('GraphItemInformationPanel with collapsed groups', () => {
    it('shows the group summary when a representative is selected', () => {
        renderPanel(MEMBER_OF_GROUP_ID);

        expect(screen.getByRole('heading', { name: '3 × User' })).toBeInTheDocument();
    });

    it('shows the group summary when a representative edge is selected', () => {
        renderPanel(`${MEMBER_OF_GROUP_ID}|edge`);

        expect(screen.getByRole('heading', { name: '3 × User' })).toBeInTheDocument();
    });

    it('renders nothing for a group that is not in the current graph', () => {
        renderPanel('collapsed:leaf:missing:out:MemberOf:User');

        expect(screen.queryByRole('heading')).not.toBeInTheDocument();
        expect(screen.queryByTestId('explore_collapsed-group-information-pane')).not.toBeInTheDocument();
    });

    it('renders nothing without a projection provider', () => {
        renderPanel(MEMBER_OF_GROUP_ID, false);

        expect(screen.queryByRole('heading')).not.toBeInTheDocument();
        expect(screen.queryByTestId('explore_collapsed-group-information-pane')).not.toBeInTheDocument();
    });
});
