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
import '@neo4j-cypher/codemirror/css/cypher-codemirror.css';
import { CypherEditor } from '@neo4j-cypher/react-codemirror';
import { Button, Card, CardContent, CardHeader, CardTitle } from 'doodle-ui';
import { SeedTypeCypher } from 'js-client-library';
import { FC, useCallback, useEffect, useRef, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { cypherEditorSurfaceClasses } from '../../../components/Navigation/Navigation.styles';
import { TagLabelPrefix } from '../../../constants';
import { useCypherSchema } from '../../../hooks/useGraphKinds';
import { usePZPathParams } from '../../../hooks/usePZParams';
import { cn } from '../../../utils';
import { adaptClickHandlerToKeyDown } from '../../../utils/adaptClickHandlerToKeyDown';
import { useRuleFormContext } from '../Save/RuleForm/RuleFormContext';

const hasTagLabel = (value: string) => {
    const tagLabel = `:${TagLabelPrefix}`;
    return value.includes(tagLabel);
};

export const PrivilegeZonesCypherEditor: FC<{
    preview?: boolean;
    initialInput?: string;
    onChange?: (content: string) => void;
}> = ({ preview = true, initialInput = '', onChange }) => {
    const [cypherQuery, setCypherQuery] = useState(initialInput);
    const [showLabelWarning, setShowLabelWarning] = useState(hasTagLabel(initialInput));

    const cypherEditorRef = useRef<CypherEditor | null>(null);

    const { dispatch, cypherQueryYieldsNoResults, staleCypherPreview } = useRuleFormContext();

    const setStalePreview = useCallback(
        (isStale: boolean) => dispatch({ type: 'set-stale-cypher-preview', staleCypherPreview: isStale }),
        [dispatch]
    );

    const { hasZoneId } = usePZPathParams();

    const location = useLocation();
    const receivedQuery = location.state?.query;

    useEffect(() => {
        if (!preview && typeof receivedQuery === 'string' && receivedQuery.length) {
            setCypherQuery(receivedQuery);
        }
    }, [preview, receivedQuery]);

    const cypherSchema = useCypherSchema();

    const handleCypherSearch = useCallback(() => {
        if (preview) return;

        if (cypherQuery) {
            setStalePreview(false);
            dispatch({ type: 'set-seeds', seeds: [{ type: SeedTypeCypher, value: cypherQuery }] });
        }
    }, [cypherQuery, preview, dispatch, setStalePreview]);

    const onValueChanged = useCallback(
        (value: string) => {
            if (preview) return;

            setCypherQuery(value);
            setStalePreview(true);

            if (hasZoneId && hasTagLabel(value)) setShowLabelWarning(true);
            else setShowLabelWarning(false);
        },
        [preview, setCypherQuery, hasZoneId, setStalePreview]
    );

    const setFocusOnCypherEditor = () => cypherEditorRef.current?.cypherEditor.focus();

    useEffect(() => {
        if (typeof onChange === 'function') {
            onChange(cypherQuery);
        }
    }, [cypherQuery, onChange]);

    return (
        <Card className='mb-8'>
            <CardHeader>
                <div className='flex justify-between items-center px-6 pt-3'>
                    <CardTitle>{preview ? 'Cypher Preview' : 'Cypher Rule'}</CardTitle>
                </div>
                {!preview && (
                    <p className='px-6 pt-3'>
                        Run your Cypher query first to check results. Once it's run successfully, you’ll be able to save
                        this selector.
                    </p>
                )}
                <div className='px-5 py-2 text-sm'>
                    <p>
                        <strong>Direct Objects</strong> are returned by the Cypher query.{' '}
                        <strong>Expanded Objects</strong> are related objects BloodHound adds when it evaluates the
                        rule.
                    </p>
                    <p className='mt-2'>
                        For example, if your query returns an <strong>Azure resource group</strong>, the group appears
                        under <strong>Direct Objects</strong>. Resources inside it, such as virtual machines, can appear
                        under <strong>Expanded Objects</strong>.
                    </p>
                    {!preview && (
                        <p className='mt-2'>
                            <strong>View in Explore</strong> will only return <strong>Direct Objects</strong>.
                        </p>
                    )}
                </div>
            </CardHeader>
            <CardContent className='px-6' data-testid='privilege-zones_cypher-container'>
                <div
                    onClick={setFocusOnCypherEditor}
                    onKeyDown={adaptClickHandlerToKeyDown(setFocusOnCypherEditor)}
                    tabIndex={0}
                    className='flex-1'
                    role='textbox'>
                    <CypherEditor
                        className={cn(
                            cypherEditorSurfaceClasses,
                            '[&_.cm-content]:saturate-200 flex flex-col border-solid border border-elevation-5 rounded-lg min-h-64 overflow-auto grow-1',
                            {
                                'bg-transparent [&_.cm-editor]:bg-transparent [&_.cm-editor_.cm-gutters]:bg-transparent [&_.cm-editor_.cm-gutters]:border-transparent dark:bg-transparent dark:[&_.cm-editor]:bg-transparent dark:[&_.cm-editor_.cm-gutters]:bg-transparent dark:[&_.cm-editor_.cm-gutters]:border-transparent':
                                    preview,
                                'md:min-h-[16rem] md:max-h-[16rem] h-[24rem] max-h-[24rem]': !preview,
                                'border-error border-2': cypherQueryYieldsNoResults,
                            }
                        )}
                        ref={cypherEditorRef}
                        value={preview ? initialInput : cypherQuery}
                        onValueChanged={onValueChanged}
                        theme={document.documentElement.classList.contains('dark') ? 'dark' : 'light'}
                        schema={cypherSchema}
                        readOnly={preview}
                        autofocus={false}
                        placeholder='Cypher Query'
                        tooltipAbsolute={false}
                        lineWrapping
                        lint
                    />
                </div>
                {showLabelWarning && (
                    <p className='text-error text-sm p-2'>
                        Privilege Zone labels should only be used in cypher within the Explore page. Utilizing Privilege
                        Zone labels in a cypher based Rule seed may result in incomplete data.
                    </p>
                )}
                <div className='flex justify-end items-center'>
                    {!preview && (
                        <Button
                            disabled={!cypherQuery}
                            data-testid='privilege-zones_save_selector-form_update-results-button'
                            className={cn('mt-3', {
                                'animate-pulse': staleCypherPreview,
                            })}
                            onClick={handleCypherSearch}>
                            Run
                        </Button>
                    )}
                </div>
            </CardContent>
        </Card>
    );
};
