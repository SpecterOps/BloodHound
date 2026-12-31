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
DELETE FROM parameters WHERE key = 'neo4j.configuration';

-- +goose Down
-- Restores the parameter with its original baseline values.
INSERT INTO parameters (key, name, description, value, created_at, updated_at)
VALUES ('neo4j.configuration',
        'Neo4j Configuration Parameters',
        'This configuration parameter sets the BatchWriteSize and the BatchFlushSize for Neo4J.',
        '{"batch_write_size": 20000, "write_flush_size": 100000}',
        current_timestamp,
        current_timestamp)
ON CONFLICT DO NOTHING;
