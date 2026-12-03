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

import { Alert, Box, Link, Paper, Skeleton } from '@mui/material';
import { CollectorCardList, DocumentationLinks, PageWithTitle, apiClient, useFeatureFlag } from 'bh-shared-ui';
import { Typography } from 'doodle-ui';
import { CommunityCollectorType } from 'js-client-library';
import fileDownload from 'js-file-download';
import { addSnackbar } from 'src/ducks/global/actions';
import { useGetCollectorsByType } from 'src/hooks/useCollectors';
import { useAppDispatch } from 'src/store';

const collectorGitHubReleaseUrls: Record<CommunityCollectorType, string> = {
    sharphound: 'https://github.com/SpecterOps/SharpHound/releases/latest',
    azurehound: 'https://github.com/SpecterOps/AzureHound/releases/latest',
};

const GitHubReleaseLink = ({ collectorType, label }: { collectorType: CommunityCollectorType; label: string }) => (
    <Paper>
        <Box p={2}>
            <Typography variant='body1'>
                <Link
                    href={collectorGitHubReleaseUrls[collectorType]}
                    target='_blank'
                    rel='noopener noreferrer'
                    data-testid={`download-collectors-${collectorType}-github-link`}>
                    Download {label} from GitHub releases
                </Link>
            </Typography>
        </Box>
    </Paper>
);

const DownloadCollectors = () => {
    /* Hooks */
    const dispatch = useAppDispatch();
    const sharpHoundCollectorsQuery = useGetCollectorsByType('sharphound');
    const azureHoundCollectorsQuery = useGetCollectorsByType('azurehound');
    const { data: openHoundEnabled } = useFeatureFlag('openhound_support');

    // Collectors are not shipped with the bloodhound-slim image; link to their GitHub releases instead
    const sharpHoundIsExternal = sharpHoundCollectorsQuery.data?.data.embedded === false;
    const azureHoundIsExternal = azureHoundCollectorsQuery.data?.data.embedded === false;

    const openHoundHref = 'https://hub.docker.com/r/specterops/openhound';

    /* Event Handlers */
    const downloadCollector = (collectorType: CommunityCollectorType, version: string) => {
        apiClient
            .downloadCollector(collectorType, version)
            .then((res) => {
                const filename =
                    res.headers['content-disposition']?.match(/^.*filename="(.*)"$/)?.[1] ||
                    `${collectorType}-${version}.zip`;
                fileDownload(res.data, filename);
            })
            .catch((err) => {
                console.error(err);
                dispatch(
                    addSnackbar('This file could not be downloaded. Please try again.', 'downloadCollectorFailure', {
                        autoHideDuration: null,
                    })
                );
            });
    };

    const downloadCollectorChecksum = (collectorType: CommunityCollectorType, version: string) => {
        apiClient
            .downloadCollectorChecksum(collectorType, version)
            .then((res) => {
                const filename =
                    res.headers['content-disposition']?.match(/^.*filename="(.*)"$/)?.[1] ||
                    `${collectorType}-${version}.zip.sha256`;
                fileDownload(res.data, filename);
            })
            .catch((err) => {
                console.error(err);
                dispatch(
                    addSnackbar(
                        'This file could not be downloaded. Please try again.',
                        'downloadCollectorChecksumFailure',
                        { autoHideDuration: null }
                    )
                );
            });
    };

    /* Implementation */
    return (
        <PageWithTitle
            title='Download Collectors'
            data-testid='download-collectors'
            pageDescription={
                openHoundEnabled?.enabled ? (
                    <Typography variant='body2'>
                        To get started, collect data using SharpHound, AzureHound, or OpenHound.
                        <br />
                        BloodHound CE supports {DocumentationLinks.sharpHoundCELink},{' '}
                        {DocumentationLinks.azureHoundCELink}, and{' '}
                        <Link target='_blank' data-testid='download-collectors-openhound-link' href={openHoundHref}>
                            OpenHound
                        </Link>
                        .
                    </Typography>
                ) : (
                    <Typography variant='body2'>
                        To get started, collect data using SharpHound or AzureHound.
                        <br />
                        BloodHound CE supports both {DocumentationLinks.sharpHoundCELink} and{' '}
                        {DocumentationLinks.azureHoundCELink} collectors.
                    </Typography>
                )
            }>
            <div className='grid gap-8 py-4'>
                {(sharpHoundCollectorsQuery.isError ||
                    azureHoundCollectorsQuery.isError ||
                    (!sharpHoundIsExternal && sharpHoundCollectorsQuery.data?.data.versions.length === 0)) && (
                    <Alert severity='warning'>
                        A browser extension (such as an ad blocker or other privacy extension) may prevent download
                        links on this page from being displayed. Pause or disable your browser extensions and then
                        refresh this page.
                    </Alert>
                )}
                <Box>
                    <Typography variant='h2'>SharpHound</Typography>
                    {sharpHoundCollectorsQuery.isLoading ? (
                        <div className='rounded bg-neutral-1 border border-solid border-neutral-light-4 dark:border-neutral-900'>
                            <Box p={2}>
                                <Typography variant='h6' component='div'>
                                    <Skeleton variant='text' />
                                </Typography>
                                <Typography variant='body1'>
                                    <Skeleton variant='text' />
                                </Typography>
                            </Box>
                        </div>
                    ) : sharpHoundIsExternal ? (
                        <GitHubReleaseLink collectorType='sharphound' label='SharpHound' />
                    ) : sharpHoundCollectorsQuery.isError ||
                      sharpHoundCollectorsQuery.data?.data.versions.length === 0 ? (
                        <Typography variant='body1'>
                            There are currently no versions of SharpHound available for download
                        </Typography>
                    ) : (
                        <CollectorCardList
                            collectors={sharpHoundCollectorsQuery
                                .data!.data.versions.map((collector) => ({
                                    collectorType: 'sharphound' as const,
                                    version: collector.version,
                                    checksum: collector.sha256sum,
                                    isLatest: collector.version === sharpHoundCollectorsQuery.data!.data.latest,
                                    isDeprecated: collector.deprecated,
                                    onClickDownload: downloadCollector,
                                    onClickDownloadChecksum: downloadCollectorChecksum,
                                }))
                                .sort((a, b) => b.version.localeCompare(a.version))}
                        />
                    )}
                </Box>
                <Box>
                    <Typography variant='h2'>AzureHound</Typography>
                    {azureHoundCollectorsQuery.isLoading ? (
                        <Paper>
                            <Box p={2}>
                                <Typography variant='h6' component='div'>
                                    <Skeleton variant='text' />
                                </Typography>
                                <Typography variant='body1'>
                                    <Skeleton variant='text' />
                                </Typography>
                            </Box>
                        </Paper>
                    ) : azureHoundIsExternal ? (
                        <GitHubReleaseLink collectorType='azurehound' label='AzureHound' />
                    ) : azureHoundCollectorsQuery.isError ||
                      azureHoundCollectorsQuery.data!.data.versions.length === 0 ? (
                        <Typography variant='body1'>
                            There are currently no versions of AzureHound available for download
                        </Typography>
                    ) : (
                        <CollectorCardList
                            collectors={azureHoundCollectorsQuery
                                .data!.data.versions.map((collector) => ({
                                    collectorType: 'azurehound' as const,
                                    version: collector.version,
                                    checksum: collector.sha256sum,
                                    isLatest: collector.version === azureHoundCollectorsQuery.data!.data.latest,
                                    isDeprecated: collector.deprecated,
                                    onClickDownload: downloadCollector,
                                    onClickDownloadChecksum: downloadCollectorChecksum,
                                }))
                                .sort((a, b) => b.version.localeCompare(a.version))}
                        />
                    )}
                </Box>
                {openHoundEnabled?.enabled && (
                    <Box>
                        <Typography variant='h2'>OpenHound</Typography>
                        <Paper>
                            <Box p={2}>
                                <Typography variant='body1'>
                                    <Link href={openHoundHref} target='_blank'>
                                        Download OpenHound on Docker Hub
                                    </Link>
                                </Typography>
                            </Box>
                        </Paper>
                    </Box>
                )}
            </div>
        </PageWithTitle>
    );
};

export default DownloadCollectors;
