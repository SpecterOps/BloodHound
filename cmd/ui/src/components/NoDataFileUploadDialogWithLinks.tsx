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

import { FileUploadDialog, QuickUploadExclusionIds } from 'bh-shared-ui';
import { Link, linkClasses } from 'doodle-ui';
import { useEffect, useState } from 'react';
import { Link as RouterLink } from 'react-router-dom';

type NoDataFileUploadDialogWithLinksProps = {
    open: boolean;
};

export const NoDataFileUploadDialogWithLinks: React.FC<NoDataFileUploadDialogWithLinksProps> = ({ open }) => {
    const [showDialog, setShowDialog] = useState(open);

    useEffect(() => setShowDialog(open), [open]);

    return (
        <FileUploadDialog
            open={showDialog}
            onClose={() => setShowDialog(false)}
            headerText='Upload Data to Start Mapping Your Environment'
            description={
                // This id prevents the drag event from triggering a second quick upload dialog (see getExcludedIds function)
                <div className='font-normal' id={QuickUploadExclusionIds.DefaultNoDataDialog}>
                    <p className='pb-3'>
                        Easily upload data by dragging and dropping files anywhere in the interface, or use the upload
                        button in the main navigation.
                    </p>
                    <p className='pb-3'>
                        If you&apos;re just exploring, you can use the{' '}
                        <Link href='https://bloodhound.specterops.io/get-started/quickstart/ce-ingest-sample-data'>
                            sample dataset
                        </Link>{' '}
                        to get a quick sense of how the platform works.
                    </p>
                    <p className='pb-3'>
                        To get started with collecting data,{' '}
                        <RouterLink className={linkClasses} to='/download-collectors'>
                            download a collector
                        </RouterLink>
                        .
                    </p>
                    <p className='pb-3'>
                        If you&apos;re having any difficulty, we have a{' '}
                        <Link href='https://bloodhound.specterops.io/collect-data/ce-collection/overview'>
                            Getting Started Guide
                        </Link>
                    </p>
                </div>
            }
        />
    );
};
