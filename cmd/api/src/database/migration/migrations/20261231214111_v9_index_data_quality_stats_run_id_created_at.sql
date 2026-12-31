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

-- Serves the data quality counts queries: run grouping with MIN(created_at) and the metric join on run_id.
-- The included columns keep run selection index-only when environment or extension filters apply.
CREATE INDEX IF NOT EXISTS idx_data_quality_stats_run_id_created_at
ON data_quality_stats (run_id, created_at)
INCLUDE (environment_id, schema_extension_id)
WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_data_quality_stats_run_id_created_at;
