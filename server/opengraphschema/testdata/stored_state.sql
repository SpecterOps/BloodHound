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
-- Everything an upload saves for each extension, as one JSON array. Database IDs and timestamps are left out.
SELECT COALESCE(jsonb_agg(jsonb_build_object(
    'name', x.name,
    'display_name', x.display_name,
    'version', x.version,
    'namespace', x.namespace,
    'node_kinds', (SELECT jsonb_agg(jsonb_build_object('name', k.name, 'display_name', n.display_name, 'description', n.description,
            'is_display_kind', n.is_display_kind, 'icon', n.icon, 'color', n.icon_color) ORDER BY k.name)
        FROM schema_node_kinds n JOIN kind k ON k.id = n.kind_id WHERE n.schema_extension_id = x.id),
    'custom_node_kinds', (SELECT jsonb_agg(jsonb_build_object('name', k.name, 'config', c.config,
            'linked_to_node_kind', c.schema_node_kind_id IS NOT DISTINCT FROM n.id) ORDER BY k.name)
        FROM schema_node_kinds n JOIN custom_node_kinds c ON c.kind_id = n.kind_id JOIN kind k ON k.id = n.kind_id
        WHERE n.schema_extension_id = x.id),
    'relationship_kinds', (SELECT jsonb_agg(jsonb_build_object('name', k.name, 'description', r.description,
            'is_traversable', r.is_traversable) ORDER BY k.name)
        FROM schema_relationship_kinds r JOIN kind k ON k.id = r.kind_id WHERE r.schema_extension_id = x.id),
    'kind_info', (SELECT jsonb_agg(jsonb_build_object('kind', k.name, 'key', i.info_key, 'title', i.title,
            'position', i.position, 'content', i.content) ORDER BY k.name, i.info_key)
        FROM schema_kind_info i JOIN kind k ON k.id = i.kind_id
        WHERE i.node_kind_id IN (SELECT id FROM schema_node_kinds WHERE schema_extension_id = x.id)
           OR i.relationship_kind_id IN (SELECT id FROM schema_relationship_kinds WHERE schema_extension_id = x.id)),
    'environments', (SELECT jsonb_agg(jsonb_build_object('environment_kind', k.name, 'source_kind', s.name,
            'principal_kinds', (SELECT jsonb_agg(pk.name ORDER BY pk.name)
                FROM schema_environments_principal_kinds p JOIN kind pk ON pk.id = p.principal_kind
                WHERE p.environment_id = e.id)) ORDER BY k.name)
        FROM schema_environments e JOIN kind k ON k.id = e.environment_kind_id JOIN kind s ON s.id = e.source_kind_id
        WHERE e.schema_extension_id = x.id),
    'findings', (SELECT jsonb_agg(jsonb_build_object('name', f.name, 'type', f.type, 'display_name', f.display_name,
            'pz_display_name', f.pz_display_name, 'relationship_kind', rk.name, 'environment_kind', ek.name,
            'remediation', (SELECT jsonb_object_agg(m.content_type, m.content) FROM schema_remediations m WHERE m.finding_id = f.id))
            ORDER BY f.name)
        FROM schema_findings f JOIN kind rk ON rk.id = f.kind_id JOIN kind ek ON ek.id = f.environment_id
        WHERE f.schema_extension_id = x.id),
    'saved_queries', (SELECT jsonb_agg(jsonb_build_object('query_key', q.query_key, 'name', q.name, 'query', q.query,
            'description', q.description, 'category', q.category, 'owner', q.user_id,
            'permissions', (SELECT jsonb_agg(jsonb_build_object('shared_to_user_id', p.shared_to_user_id, 'public', p.public))
                FROM saved_queries_permissions p WHERE p.query_id = q.id))
            ORDER BY q.query_key)
        FROM saved_queries q WHERE q.schema_extension_id = x.id),
    'pz_rules', (SELECT jsonb_agg(jsonb_build_object('key', a.rule_key, 'name', a.name, 'description', a.description,
            'tier', t.name, 'is_default', a.is_default, 'auto_certify', a.auto_certify,
            'disabled', a.disabled_at IS NOT NULL, 'allow_disable', a.allow_disable,
            'created_by', a.created_by, 'updated_by', a.updated_by,
            'seeds', (SELECT jsonb_agg(jsonb_build_object('type', d.type, 'value', d.value) ORDER BY d.value)
                FROM asset_group_tag_selector_seeds d WHERE d.selector_id = a.id)) ORDER BY a.rule_key)
        FROM asset_group_tag_selectors a JOIN asset_group_tags t ON t.id = a.asset_group_tag_id
        WHERE a.extension_id = x.id)
) ORDER BY x.name), '[]')
FROM schema_extensions x
WHERE NOT x.is_builtin
