// Copyright 2024 Specter Ops, Inc.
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

import { ConfigurationWithMetadata, GetConfigurationResponse } from '../responses';

/*
A collection of types and helper functions for working with values from the config endpoint.

Intended Usage:

const { data } = useGetConfiguration();                   // get data from query as <GetConfigurationResponse | undefined>
const neo4jConfig = parseNeo4jConfiguration(data);        // narrow to <ConfigurationWithMetadata<Neo4jConfiguration> | undefined>

if (neo4jConfig) {
    console.log(neo4jConfig.key)                          // ok
    console.log(neo4jConfig.value.batch_write_size)       // ok
    console.log(neo4jConfig.value.enabled)                // type error
}
*/
export enum ConfigurationKey {
    PasswordExpiration = 'auth.password_expiration_window',
    Neo4j = 'neo4j.configuration',
    Citrix = 'analysis.citrix_rdp_support',
    Reconciliation = 'analysis.reconciliation',
    PruneTTL = 'prune.ttl',
    Tiering = 'analysis.tiering',
    TimeoutLimit = 'api.timeout_limit',
    APITokens = 'auth.api_tokens',
    APITokenExpiration = 'auth.api_token_expiration',
    ScheduledAnalysis = 'analysis.scheduled',
    SupportAccountProvisioning = 'auth.support_account_provisioning',
    SelfUpdate = 'clients.self_update',
}

export type PasswordExpirationConfiguration = {
    key: ConfigurationKey.PasswordExpiration;
    value: {
        duration: string;
    };
};

export type Neo4jConfiguration = {
    key: ConfigurationKey.Neo4j;
    value: {
        batch_write_size: number;
        write_flush_size: number;
    };
};

export type CitrixConfiguration = {
    key: ConfigurationKey.Citrix;
    value: {
        enabled: boolean;
    };
};

export type ReconciliationConfiguration = {
    key: ConfigurationKey.Reconciliation;
    value: {
        enabled: boolean;
    };
};

export type TieringConfiguration = {
    key: ConfigurationKey.Tiering;
    value: {
        tier_limit: number;
        label_limit: number;
        multi_tier_analysis_enabled: boolean;
    };
};

export type ScheduledAnalysisConfiguration = {
    key: ConfigurationKey.ScheduledAnalysis;
    value: {
        rrule: string;
        enabled: boolean;
    };
};

export type PruneTTLConfiguration = {
    key: ConfigurationKey.PruneTTL;
    value: {
        has_session_edge_ttl: string;
        base_ttl: string;
    };
};

export type TimeoutLimitConfiguration = {
    key: ConfigurationKey.TimeoutLimit;
    value: {
        enabled: boolean;
    };
};

export type APITokensConfiguration = {
    key: ConfigurationKey.APITokens;
    value: {
        enabled: boolean;
    };
};

export type APITokenExpirationConfiguration = {
    key: ConfigurationKey.APITokenExpiration;
    value: {
        enabled: boolean;
        expiration_period: number;
    };
};

export type SupportAccountConfiguration = {
    key: ConfigurationKey.SupportAccountProvisioning;
    value: {
        enabled: boolean;
    };
};

// How BloodHound may update SharpHound Enterprise clients. It only restricts updates: a host that has not opted in is
// never updated, whatever the mode.
export enum SelfUpdateMode {
    // no update may be queued for any client
    Disabled = 'disabled',
    // operators queue each update themselves (the default)
    Manual = 'manual',
    // BloodHound also queues new releases for the clients opted in to automatic updates
    Automatic = 'automatic',
}

export type SelfUpdateConfiguration = {
    key: ConfigurationKey.SelfUpdate;
    value: {
        mode: SelfUpdateMode;
    };
};

export type ConfigurationPayload =
    | PasswordExpirationConfiguration
    | Neo4jConfiguration
    | CitrixConfiguration
    | ReconciliationConfiguration
    | PruneTTLConfiguration
    | TieringConfiguration
    | APITokensConfiguration
    | APITokenExpirationConfiguration
    | ScheduledAnalysisConfiguration
    | TimeoutLimitConfiguration
    | SupportAccountConfiguration
    | SelfUpdateConfiguration;

export const getConfigurationFromKey = (config: GetConfigurationResponse | undefined, key: ConfigurationKey) => {
    return config?.data.find((c) => c.key === key);
};

export const parsePasswordExpirationConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<PasswordExpirationConfiguration> | undefined => {
    const key = ConfigurationKey.PasswordExpiration;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parseNeo4jConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<Neo4jConfiguration> | undefined => {
    const key = ConfigurationKey.Neo4j;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parseCitrixConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<CitrixConfiguration> | undefined => {
    const key = ConfigurationKey.Citrix;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parseReconciliationConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<ReconciliationConfiguration> | undefined => {
    const key = ConfigurationKey.Reconciliation;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parsePruneTTLConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<PruneTTLConfiguration> | undefined => {
    const key = ConfigurationKey.PruneTTL;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parseTieringConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<TieringConfiguration> | undefined => {
    const key = ConfigurationKey.Tiering;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parseTimeoutLimitConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<TimeoutLimitConfiguration> | undefined => {
    const key = ConfigurationKey.TimeoutLimit;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parseAPITokensConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<APITokensConfiguration> | undefined => {
    const key = ConfigurationKey.APITokens;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parseAPITokenExpirationConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<APITokenExpirationConfiguration> | undefined => {
    const key = ConfigurationKey.APITokenExpiration;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parseScheduledAnalysisConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<ScheduledAnalysisConfiguration> | undefined => {
    const key = ConfigurationKey.ScheduledAnalysis;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};

export const parseSupportAccountConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<SupportAccountConfiguration> | undefined => {
    const key = ConfigurationKey.SupportAccountProvisioning;
    const config = getConfigurationFromKey(response, key);

    return config?.key == key ? config : undefined;
};

export const parseSelfUpdateConfiguration = (
    response: GetConfigurationResponse | undefined
): ConfigurationWithMetadata<SelfUpdateConfiguration> | undefined => {
    const key = ConfigurationKey.SelfUpdate;
    const config = getConfigurationFromKey(response, key);

    return config?.key === key ? config : undefined;
};
