-- Copyright 2026 Specter Ops, Inc.
--
-- Licensed under the Apache License, Version 2.0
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

-- audit_events holds one row per audited API request (BHADR-0056). It sits alongside the legacy audit_logs table,
-- which is left unchanged until the legacy audit code is removed.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'audit_event_status') THEN
        CREATE TYPE audit_event_status AS ENUM ('started', 'success', 'failure', 'incomplete');
    END IF;
END $$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS audit_events (
    id                BIGSERIAL          NOT NULL,
    created_at        TIMESTAMPTZ        NOT NULL DEFAULT now(),
    request_id        TEXT               NOT NULL DEFAULT '',
    actor_id          TEXT               NOT NULL DEFAULT '',
    actor_name        TEXT               NOT NULL DEFAULT '',
    actor_email       TEXT               NOT NULL DEFAULT '',
    source_ip_address TEXT               NOT NULL DEFAULT '',
    method            TEXT               NOT NULL,
    route_template    TEXT               NOT NULL,
    action            TEXT               NOT NULL,
    status            audit_event_status NOT NULL DEFAULT 'started',
    status_code       INTEGER,
    fields            JSONB              NOT NULL DEFAULT '{}'::jsonb,
    PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);

-- Monthly partitions for the current month and the next two. The GC daemon creates later months and drops expired ones.
-- +goose StatementBegin
DO $$
DECLARE
    partition_month DATE := date_trunc('month', CURRENT_TIMESTAMP)::date;
    partition_end   DATE := (date_trunc('month', CURRENT_TIMESTAMP) + interval '3 months')::date;
BEGIN
    WHILE partition_month < partition_end LOOP
        EXECUTE format(
            'CREATE TABLE IF NOT EXISTS %I PARTITION OF audit_events FOR VALUES FROM (%L) TO (%L)',
            'audit_events_' || to_char(partition_month, 'YYYY_MM'),
            partition_month,
            (partition_month + interval '1 month')::date
        );
        partition_month := (partition_month + interval '1 month')::date;
    END LOOP;
END $$;
-- +goose StatementEnd

-- Catches rows for any month whose partition does not exist yet, so an audit insert never fails for lack of a partition.
-- The GC daemon moves these rows into their monthly partition when it creates it.
CREATE TABLE IF NOT EXISTS audit_events_default PARTITION OF audit_events DEFAULT;

CREATE INDEX IF NOT EXISTS idx_audit_events_created_at ON audit_events (created_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_actor_id ON audit_events (actor_id);
CREATE INDEX IF NOT EXISTS idx_audit_events_action ON audit_events (action);

-- Supports the GC sweep that marks old started rows as incomplete without scanning finished rows.
CREATE INDEX IF NOT EXISTS idx_audit_events_started_created_at ON audit_events (created_at) WHERE status = 'started';

-- +goose Down
DROP TABLE IF EXISTS audit_events;
DROP TYPE IF EXISTS audit_event_status;
