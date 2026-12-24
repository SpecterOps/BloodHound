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

import { AxiosRequestConfig } from 'axios';
import {
    AlertsSortBy,
    AssetGroupTagSelector,
    AssetGroupTagSelectorAutoCertifyType,
    AssetGroupTagSelectorSeed,
    AssetGroupTagType,
    AuthenticationMethod,
    CertificationManual,
    CertificationRevoked,
    CollectorJobOutcome,
    CollectorJobSecret,
    CollectorJobSecretType,
    JobHistorySortBy,
    SeedExpansionMethod,
    type SortBy,
    SSOProviderConfiguration,
    WebhookType,
} from './types';
import { ConfigurationPayload, RequireAtLeastOne } from './utils';

export type RequestOptions<D = any> = AxiosRequestConfig<D>;

export type EqualityOperator = 'eq' | 'neq';
export type ComparisonOperator = EqualityOperator | 'gt' | 'gte' | 'lt' | 'lte';

export type FilterExpression<
    Value extends string | number | boolean,
    Operator extends string = EqualityOperator,
> = `${Operator}:${Value}`;

export type NumberFilter = FilterExpression<number, ComparisonOperator>;
export type EqualityFilter<Value extends string | boolean> = FilterExpression<Value>;

export interface LoginRequest {
    login_method: string;
    secret: string;
    username: string;
    otp?: string;
}

export type CreateAssetGroupTagRequest = {
    name: string;
    description: string;
    type: AssetGroupTagType;
    glyph?: string;
    position?: number | null;
    require_certify?: boolean | null;
};

export type UpdateAssetGroupTagRequest = Partial<
    Partial<CreateAssetGroupTagRequest> & { analysis_enabled?: boolean | undefined }
>;

export type UpdateCertificationRequest = {
    member_ids: number[];
    action: typeof CertificationRevoked | typeof CertificationManual;
    note?: string;
};

export type PreviewSelectorsRequest = { seeds: SelectorSeedRequest[]; expansion: SeedExpansionMethod };

export type SelectorSeedRequest = Pick<AssetGroupTagSelectorSeed, 'type' | 'value'>;

export type CreateSelectorRequest = {
    name: string;
    description?: string;
    auto_certify?: AssetGroupTagSelectorAutoCertifyType | null;
} & { seeds: SelectorSeedRequest[] };

export type UpdateSelectorRequest = Partial<CreateSelectorRequest & { disabled: boolean }> &
    Pick<AssetGroupTagSelector, 'id'>;

export interface CreateAssetGroupRequest {
    name: string;
    tag: string;
}

export interface UpdateAssetGroupRequest {
    name: string;
}

export interface CreateAssetGroupSelectorRequest {
    node_label: string;
    selector_name: string;
    sid: string;
}

export interface UpdateAssetGroupSelectorRequest {
    selector_name: string;
    sid: string;
    action: 'add' | 'remove';
}

export interface CreateSharpHoundClientRequest {
    domain_controller: string;
    name: string;
    events?: any[];
    type: 'sharphound';
    auth_type?: AuthenticationMethod;
    issuer_address?: string;
    issuer_address_override?: string;
    provided_identifier?: string;
}

export interface CreateAzureHoundClientRequest {
    name: string;
    events?: any[];
    type: 'azurehound';
}

export interface CreateOpenHoundClientRequest {
    name: string;
    events?: any[];
    type: 'openhound';
}

export interface UpdateSharpHoundClientRequest {
    domain_controller: string;
    name: string;
    auth_type?: AuthenticationMethod;
    issuer_address?: string;
    issuer_address_override?: string;
    provided_identifier?: string;
    automatic_updates?: boolean;
}

// Queues an update of a SharpHound Enterprise client to target_version (major.minor.patch).
export interface QueueClientUpdateRequest {
    target_version: string;
    // when the update may start; left out, it is due at once
    execution_time?: string;
    // the update is not started at or after this time; the server defaults it to 30 days after it is due
    expires_at?: string;
}

export interface UpdateAzureHoundClientRequest {
    name: string;
}

export interface UpdateOpenHoundClientRequest {
    name: string;
}

export interface CreateScheduledSharpHoundJobRequest {
    session_collection: boolean;
    ad_structure_collection: boolean;
    local_group_collection: boolean;
    cert_services_collection: boolean;
    ca_registry_collection: boolean;
    dc_registry_collection: boolean;
    domain_controller?: string;
    ous: string[];
    domains: string[];
    all_trusted_domains: boolean;
}

export type CreateScheduledAzureHoundJobRequest = Record<string, never>;

export type CreateScheduledJobRequest = CreateScheduledSharpHoundJobRequest | CreateScheduledAzureHoundJobRequest;

export interface ClientStartJobRequest {
    id: number;
    start_time: string;
}

export interface ClientEndJobRequest {
    end_time: string;
    id: number;
    log: string;
}

export interface CreateSharpHoundEventRequest {
    client_id: string;
    rrule: string;
    session_collection: boolean;
    ad_structure_collection: boolean;
    local_group_collection: boolean;
    cert_services_collection: boolean;
    ca_registry_collection: boolean;
    dc_registry_collection: boolean;
    ous: string[];
    domains: string[];
    all_trusted_domains: boolean;
}

export interface CreateAzureHoundEventRequest {
    client_id: string;
    rrule: string;
}

export interface CreateOpenHoundEventRequest {
    client_id: string;
    rrule: string;
}

export interface UpdateSharpHoundEventRequest {
    client_id: string;
    rrule: string;
    session_collection: boolean;
    ad_structure_collection: boolean;
    local_group_collection: boolean;
    cert_services_collection: boolean;
    ca_registry_collection: boolean;
    dc_registry_collection: boolean;
    ous: string[];
    domains: string[];
    all_trusted_domains: boolean;
}

export interface UpdateAzureHoundEventRequest {
    client_id: string;
    rrule: string;
}

export interface UpdateOpenHoundEventRequest {
    client_id: string;
    rrule: string;
}

export interface PutUserAuthSecretRequest {
    currentSecret?: string;
    secret: string;
    needsPasswordReset: boolean;
}

export interface CreateOIDCProviderRequest extends SSOProviderConfiguration {
    name: string;
    client_id: string;
    issuer: string;
}
export type UpdateOIDCProviderRequest = Partial<CreateOIDCProviderRequest>;
export type UpsertOIDCProviderRequest = CreateOIDCProviderRequest | UpdateOIDCProviderRequest;

export type PostureRequest = {
    from: string;
    to: string;
    domain_sid?: string;
    sort_by?: string;
};

export type RiskDetailsRequest = {
    finding: string;
    skip: number;
    limit: number;
    sort_by?: string;
    Accepted?: string;
};

export enum QueryScope {
    ALL = 'all',
    OWNED = 'owned',
    PUBLIC = 'public',
    SHARED = 'shared',
}

export interface CreateUserQueryRequest {
    name: string;
    description?: string;
    query: string;
}

export interface UpdateUserQueryRequest {
    id: number;
    name: string;
    description?: string;
    query: string;
}
export interface UpdateUserQueryPermissionsRequest {
    user_ids: string[];
    public: boolean;
}

export interface DeleteUserQueryPermissionsRequest {
    user_ids: string[];
}

export interface ClearDatabaseRequest {
    deleteAssetGroupSelectors: number[];
    deleteCollectedGraphData: boolean;
    deleteDataQualityHistory: boolean;
    deleteFileIngestHistory: boolean;
    deleteSourceKinds: number[];
    deleteRelationships: string[];
}

export interface EnvironmentRequest {
    environment_id?: string;
}

export interface UpdateUserRequest {
    first_name: string;
    last_name: string;
    email_address: string;
    principal: string;
    roles: number[];
    sso_provider_id?: number;
    is_disabled?: boolean;
    all_environments?: boolean;
    environment_targeted_access_control?: {
        environments?: EnvironmentRequest[] | null;
    };
    /** @deprecated: this is left to maintain backwards compatability, please use SSOProviderId instead */
    SAMLProviderId?: string;
}
export interface CreateUserRequest extends Omit<UpdateUserRequest, 'is_disabled'> {
    secret?: string;
    needs_password_reset?: boolean;
}

export type UpdateConfigurationRequest = ConfigurationPayload;

// ---------------------------------------------------------------------------
//  Alert - Webhooks
// ---------------------------------------------------------------------------
export interface CreateWebhookRequest {
    type: WebhookType;
    name: string;
    description: string;
    url: string;
}

export interface UpdateWebhookRequest {
    type?: WebhookType;
    name?: string;
    description?: string;
    url?: string;
    disabled?: boolean;
}

export interface GetWebhookRequest {
    id: string;
}

export interface WebhookTestRequest {
    event_type: string;
    version: number | null;
}

// ---------------------------------------------------------------------------
//  Alert - Events
// ---------------------------------------------------------------------------
export interface GetAlertEventRequest {
    id: string;
}

// ---------------------------------------------------------------------------
//  Alert - Alerts
// ---------------------------------------------------------------------------

export interface AlertSubscription {
    channel_id: string;
    event_type: string;
    version: number;
    disabled: boolean;
}

export interface CreateAlertForm {
    name: string;
    description: string;
    channelId: string;
}

export interface CreateAlertRequest {
    name: string;
    description: string;
    subscriptions: AlertSubscription[] | [];
}

export interface GetAlertRequest {
    id: string;
}

export type GetAlertsParams = {
    skip?: number;
    limit?: number;
    sort_by?: AlertsSortBy;
    name?: string;
};

export interface UpdateAlertRequest {
    name?: string;
    description?: string;
    disabled?: boolean;
    subscriptions?: AlertSubscription[];
}

export interface DeleteAlertRequest {
    id: string;
}

export interface AlertRetryRequest {
    alert_id: string;
    channel_id: string;
    event_id: string;
}

export interface UpdateCollectorJobProfileRequest {
    name?: string;
    params?: Record<string, unknown>;
    scope_client_id?: string;
    secret_id?: string;
    schedule_ids?: string[];
}

// ---------------------------------------------------------------------------
//  Collectors - Cloud Collector
// ---------------------------------------------------------------------------
export type CreateCollectorJobSecretRequest = Pick<CollectorJobSecret, 'type' | 'external_key_id' | 'name'> & {
    value: string;
};

export type UpdateCollectorJobSecretRequest = RequireAtLeastOne<
    Pick<CreateCollectorJobSecretRequest, 'value' | 'external_key_id' | 'name'>
>;

export interface CreateCollectorJobScheduleRequest {
    name: string;
    rrule: string;
    priority?: number;
    disabled?: boolean;
    profile_ids?: string[];
}

export type UpdateCollectorJobScheduleRequest = Partial<CreateCollectorJobScheduleRequest>;

export interface CreateCollectorJobProfileRequest {
    name: string;
    job_type_id: number;
    params: Record<string, unknown>;
    scope_client_id?: string;
    secret_id?: string;
    schedule_ids?: string[];
}

export interface GetCollectorJobHistoryOptions extends Omit<RequestOptions, 'params'> {
    params?: {
        sort_by?: JobHistorySortBy | JobHistorySortBy[];
        outcome?: EqualityFilter<CollectorJobOutcome>;
    };
}

export interface GetCollectorJobSecretsOptions extends Omit<RequestOptions, 'params'> {
    params?: {
        type?: CollectorJobSecretType | EqualityFilter<CollectorJobSecretType>;
        external_key_id?: EqualityFilter<string>;
        name?: FilterExpression<string, EqualityOperator | '~eq'>;
        created_at?: string;
    };
}

export type CollectorJobSchedulesSortBy = SortBy<'name' | 'next_run_at' | 'created_at'>;

export interface GetCollectorJobSchedulesOptions extends Omit<RequestOptions, 'params'> {
    params?: {
        sort_by?: CollectorJobSchedulesSortBy | CollectorJobSchedulesSortBy[];
        name?: string;
        priority?: NumberFilter;
        disabled?: EqualityFilter<boolean>;
        next_run_at?: string;
        created_at?: string;
        updated_at?: string;
    };
}
