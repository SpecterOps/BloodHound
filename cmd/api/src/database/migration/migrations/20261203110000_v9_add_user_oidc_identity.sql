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
-- +goose Up
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS oidc_issuer TEXT,
    ADD COLUMN IF NOT EXISTS oidc_subject TEXT;

-- Existing OIDC sessions were issued before any identity was bound to a user, so expire them and require users to log
-- in again. auth_provider_type 2 is model.SessionAuthProviderOIDC.
UPDATE user_sessions
SET expires_at = NOW(), updated_at = NOW()
WHERE auth_provider_type = 2
  AND expires_at > NOW();

-- +goose Down
ALTER TABLE users
    DROP COLUMN IF EXISTS oidc_subject,
    DROP COLUMN IF EXISTS oidc_issuer;
