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

import { faEyeSlash } from '@fortawesome/free-solid-svg-icons';
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome';
import { Box } from '@mui/material';
import { Tooltip } from 'doodle-ui';

const HiddenEntityIconRootStyles = 'inline-block relative';

const HiddenEntityIconContainerStyles =
    'flex border border-common-dark rounded-full p-1 w-[22px] h-[22px] items-center justify-center text-sm text-common-dark bg-common-white ';

const HiddenEntityIcon: React.FC = () => {
    return (
        <Tooltip tooltip='Hidden'>
            <Box className={HiddenEntityIconRootStyles}>
                <Box className={HiddenEntityIconContainerStyles}>
                    <FontAwesomeIcon icon={faEyeSlash} transform='shrink-2' />
                </Box>
            </Box>
        </Tooltip>
    );
};

export default HiddenEntityIcon;
