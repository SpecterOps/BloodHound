-- Copyright 2026 Specter Ops, Inc.
--
-- Licensed under the Apache License, Version 2.0 (the "License");
-- you may not use this file except in compliance with the License.
-- You may obtain a copy of the License at
--
--     http://www.apache.org/licenses/LICENSE-2.0
--
-- Unless required by applicable law or agreed to in writing, software
-- distributed under the License is distributed on an "AS IS" BASIS,
-- WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
-- See the License for the specific language governing permissions and
-- limitations under the License.
--
-- SPDX-License-Identifier: Apache-2.0

-- +goose Up
DELETE FROM feature_flags
WHERE key IN (
    'adcs',
    'azure_support',
    'back_button_support',
    'butterfly_analysis',
    'dark_mode',
    'enable_saml_sso',
    'explore_table_view',
    'finished_jobs_log_v2',
    'opengraph_entity_panel',
    'pg_migration_dual_ingest',
    'scope_collection_by_ou'
);

-- +goose Down
-- Restores the flags in their final BHCE state.
INSERT INTO feature_flags (created_at, updated_at, key, name, description, enabled, user_updatable)
VALUES
    (current_timestamp, current_timestamp, 'butterfly_analysis', 'Enhanced Asset Inbound-Outbound Exposure Analysis', 'Enables more extensive analysis of attack path findings that allows BloodHound to help the user prioritize remediation of the most exposed assets.', false, false),
    (current_timestamp, current_timestamp, 'enable_saml_sso', 'SAML Single Sign-On Support', 'Enables SSO authentication flows and administration panels to third party SAML identity providers.', true, false),
    (current_timestamp, current_timestamp, 'scope_collection_by_ou', 'Enable SharpHound OU Scoped Collections', 'Enables scoping SharpHound collections to specific lists of OUs.', true, false),
    (current_timestamp, current_timestamp, 'azure_support', 'Enable Azure Support', 'Enables Azure support.', true, false),
    (current_timestamp, current_timestamp, 'adcs', 'Enable collection and processing of Active Directory Certificate Services Data', 'Enables the ability to collect, analyze, and explore Active Directory Certificate Services data and previews new attack paths.', false, false),
    (current_timestamp, current_timestamp, 'dark_mode', 'Dark Mode', 'Allows users to enable or disable dark mode via a toggle in the settings menu', true, false),
    (current_timestamp, current_timestamp, 'pg_migration_dual_ingest', 'PostgreSQL Migration Dual Ingest', 'Enables dual ingest pathing for both Neo4j and PostgreSQL.', false, false),
    (current_timestamp, current_timestamp, 'back_button_support', 'Back Button Support', 'Enable users to quickly navigate between views in a wider range of scenarios by utilizing the browser navigation buttons. Currently for BloodHound Community Edition users only.', true, false),
    (current_timestamp, current_timestamp, 'explore_table_view', 'Explore Table View', 'Adds a layout option to the Explore page that will display all nodes in a table view. It also will automatically display the table when a cypher query returned only nodes.', true, false),
    (current_timestamp, current_timestamp, 'finished_jobs_log_v2', 'Finished Jobs Log Update', 'An updated Finished Jobs Log with filtering and more info.', false, false),
    (current_timestamp, current_timestamp, 'opengraph_entity_panel', 'OpenGraph Entity Panel', 'Enable/Disable Customized Entity Panel Support for OpenGraph Extensions', false, false)
ON CONFLICT DO NOTHING;
