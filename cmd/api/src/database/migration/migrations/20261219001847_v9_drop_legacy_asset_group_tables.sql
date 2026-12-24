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
-- Children are dropped before parents so no CASCADE is needed. Owned id sequences are dropped with their tables.
DROP TABLE IF EXISTS asset_group_collection_entries;
DROP TABLE IF EXISTS asset_group_collections;
DROP TABLE IF EXISTS asset_group_selectors;
DROP TABLE IF EXISTS asset_groups;

-- +goose Down
-- Recreates the schema and the system asset groups seeded by the baseline. Dropped rows are not restored.
CREATE TABLE asset_groups (
    name text NOT NULL,
    tag text NOT NULL,
    system_group boolean,
    id serial NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT asset_groups_pkey PRIMARY KEY (id),
    CONSTRAINT asset_groups_name_key UNIQUE (name),
    CONSTRAINT asset_groups_tag_key UNIQUE (tag)
);
CREATE INDEX idx_ad_asset_groups_created_at ON asset_groups USING btree (created_at);
CREATE INDEX idx_ad_asset_groups_updated_at ON asset_groups USING btree (updated_at);

CREATE TABLE asset_group_selectors (
    asset_group_id integer,
    name text,
    selector text,
    system_selector boolean,
    id serial NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT asset_group_selectors_pkey PRIMARY KEY (id),
    CONSTRAINT asset_group_selectors_name_assetgroupid_key UNIQUE (name, asset_group_id),
    CONSTRAINT fk_asset_groups_selectors FOREIGN KEY (asset_group_id) REFERENCES asset_groups (id) ON DELETE CASCADE
);

CREATE TABLE asset_group_collections (
    asset_group_id integer,
    id bigserial NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT asset_group_collections_pkey PRIMARY KEY (id),
    CONSTRAINT fk_asset_groups_collections FOREIGN KEY (asset_group_id) REFERENCES asset_groups (id) ON DELETE CASCADE
);
CREATE INDEX idx_asset_group_collections_asset_group_id ON asset_group_collections USING btree (asset_group_id);
CREATE INDEX idx_asset_group_collections_created_at ON asset_group_collections USING btree (created_at);
CREATE INDEX idx_asset_group_collections_updated_at ON asset_group_collections USING btree (updated_at);

CREATE TABLE asset_group_collection_entries (
    asset_group_collection_id bigint,
    object_id text,
    node_label text,
    properties jsonb,
    id bigserial NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    CONSTRAINT asset_group_collection_entries_pkey PRIMARY KEY (id),
    CONSTRAINT fk_asset_group_collections_entries FOREIGN KEY (asset_group_collection_id) REFERENCES asset_group_collections (id) ON DELETE CASCADE
);
CREATE INDEX idx_asset_group_collection_entries_asset_group_collection_id ON asset_group_collection_entries USING btree (asset_group_collection_id);
CREATE INDEX idx_asset_group_collection_entries_created_at ON asset_group_collection_entries USING btree (created_at);
CREATE INDEX idx_asset_group_collection_entries_updated_at ON asset_group_collection_entries USING btree (updated_at);

INSERT INTO asset_groups (name, tag, system_group, created_at, updated_at)
VALUES ('Admin Tier Zero', 'admin_tier_0', true, current_timestamp, current_timestamp),
       ('Owned', 'owned', true, current_timestamp, current_timestamp);
