// Copyright 2026 Specter Ops, Inc.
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
//go:build integration

package services_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/server/assetgrouptags"
	"github.com/specterops/bloodhound/server/internal/servertest"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/appdb"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/specterops/bloodhound/server/savedqueries"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const upsertExtensionName = "IntegrationExt"

// upsertSchemaInput builds an upload with references between the records it creates.
func upsertSchemaInput() services.GraphExtensionInput {
	return services.GraphExtensionInput{
		ExtensionInput: services.ExtensionInput{Name: upsertExtensionName, DisplayName: "Integration Extension", Version: "1.0.0", Namespace: "INT"},
		NodeKindsInput: services.NodesInput{{
			Name: "INT_Node", DisplayName: "Integration Node", Description: "An integration node", Icon: "user", IconColor: "#112233",
			Info: services.KindInfoInputs{{InfoKey: "details", Title: "Node details",
				Content: json.RawMessage(`{"markdown":{"content":"Integration node details"}}`)}},
		}},
		RelationshipKindsInput: []services.RelationshipKindInput{{
			Name: "INT_Edge", Description: "An integration edge", IsTraversable: true,
			Info: services.KindInfoInputs{{InfoKey: "details", Title: "Relationship details",
				Content: json.RawMessage(`{"markdown":{"content":"Integration relationship details"}}`)}},
		}},
		EnvironmentsInput: services.EnvironmentsInput{{EnvironmentKindName: "INT_Node", SourceKindName: "INT_Source"}},
		RelationshipFindingsInput: []services.RelationshipFindingInput{{
			Name: "INT_Finding", DisplayName: "Integration Finding", PZDisplayName: "Integration PZ Finding",
			RelationshipKindName: "INT_Edge", EnvironmentKindName: "INT_Node",
		}},
		SavedQueriesInput: services.SavedQueriesInput{{
			QueryKey: "int-query", Name: "Integration Query", Query: "MATCH (n:INT_Node) RETURN n",
			Description: "An integration query", Category: "Integration",
		}},
		PZRulesInput: services.PZRulesInput{{
			ExtensionRuleId: "int-rule", Name: "Integration Rule", Description: "An integration rule", Enabled: true,
			AllowDisable: true, Seeds: []services.SelectorSeedInput{{Type: services.SelectorTypeCypher, Value: "MATCH (n:INT_Node) RETURN n"}},
		}},
	}
}

// upsertPayload contains the records whose payload fields are compared by the integration test.
type upsertPayload struct {
	Extension         services.Extension
	NodeKinds         []services.NodeKind
	RelationshipKinds []services.RelationshipKind
	KindInfos         []services.KindInfo
	Environments      []services.Environment
	Findings          []services.Finding
	SavedQueries      []savedqueries.SavedQuery
	PZRules           []assetgrouptags.AssetGroupTagSelector
	KindIDs           map[string]int32
}

type upsertTestData struct {
	input       services.GraphExtensionInput
	want        services.GraphExtensionInput
	extensionID int32
}

// TestService_UpsertExtension_Integration compares the uploaded payload with the result and stored data.
func TestService_UpsertExtension_Integration(t *testing.T) {
	type upsertAssertion func(t *testing.T, data upsertTestData, result services.GraphExtensionUpsertResult, stored upsertPayload, err error)
	type testCase struct {
		name   string
		setup  func(t *testing.T, service *services.Service) upsertTestData
		assert upsertAssertion
	}

	tests := []testCase{
		{
			name: "success_-_commits_every_slice",
			setup: func(_ *testing.T, _ *services.Service) upsertTestData {
				return upsertTestData{input: upsertSchemaInput(), want: upsertSchemaInput()}
			},
			assert: assertUpsertSucceeded,
		},
		{
			name: "success_-_reuploads_extension",
			setup: func(t *testing.T, service *services.Service) upsertTestData {
				t.Helper()
				seeded, err := service.UpsertExtension(t.Context(), upsertSchemaInput())
				require.NoError(t, err)
				return upsertTestData{input: reuploadSchemaInput(), want: reuploadSchemaInput(), extensionID: seeded.Extension.ID}
			},
			assert: assertUpsertSucceeded,
		},
		{
			name: "error_-_rolls_back_on_rule_conflict",
			setup: func(_ *testing.T, _ *services.Service) upsertTestData {
				input := upsertSchemaInput()
				duplicateRule := input.PZRulesInput[0]
				duplicateRule.ExtensionRuleId = "int-rule-duplicate"
				input.PZRulesInput = append(input.PZRulesInput, duplicateRule)
				return upsertTestData{input: input}
			},
			assert: assertUpsertRuleConflict,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			database := servertest.NewDatabase(t)
			require.NoError(t, database.PopulateExtensionData(t.Context()))

			pool := database.Pool()
			service := services.NewService(
				appdb.NewStore(pool),
				savedqueries.NewExtensionSavedQueriesAdapterGenerator(),
				assetgrouptags.NewExtensionPZRulesAdapterGenerator(),
			)
			data := testCase.setup(t, service)
			result, err := service.UpsertExtension(t.Context(), data.input)
			stored := readUpsertPayload(t, pool)
			testCase.assert(t, data, result, stored, err)
		})
	}
}

// reuploadSchemaInput changes the saved query and drops the finding and rule.
func reuploadSchemaInput() services.GraphExtensionInput {
	input := upsertSchemaInput()
	input.RelationshipFindingsInput, input.PZRulesInput = nil, nil
	input.SavedQueriesInput[0].Description = "Updated integration query"
	return input
}

// assertUpsertSucceeded compares both returned and stored records with the upload expectations.
func assertUpsertSucceeded(t *testing.T, data upsertTestData, result services.GraphExtensionUpsertResult, stored upsertPayload, err error) {
	t.Helper()
	require.NoError(t, err)
	reupload := data.extensionID != 0
	assert.Equal(t, reupload, result.ExtensionExisted)
	if reupload {
		assert.Equal(t, data.extensionID, result.Extension.ID)
		require.Len(t, result.RelationshipFindingsResult.Deleted, 1)
		assert.Equal(t, "INT_Finding", result.RelationshipFindingsResult.Deleted[0].Name)
		require.Len(t, result.PZRulesResult.Deleted, 1)
		assert.Equal(t, null.StringFrom("int-rule"), result.PZRulesResult.Deleted[0].RuleKey)
	}
	assertExtensionPayload(t, data.want, upsertPayload{
		Extension:         result.Extension,
		NodeKinds:         slices.Concat(result.NodeKindsResult.Created, result.NodeKindsResult.Updated),
		RelationshipKinds: slices.Concat(result.RelationshipKindsResult.Created, result.RelationshipKindsResult.Updated),
		KindInfos:         slices.Concat(result.KindInfosResult.Created, result.KindInfosResult.Updated),
		Environments:      slices.Concat(result.EnvironmentsResult.Created, result.EnvironmentsResult.Updated),
		Findings:          slices.Concat(result.RelationshipFindingsResult.Created, result.RelationshipFindingsResult.Updated),
		SavedQueries:      slices.Concat(result.SavedQueriesResult.Created, result.SavedQueriesResult.Updated),
		PZRules:           slices.Concat(result.PZRulesResult.Created, result.PZRulesResult.Updated),
		KindIDs:           stored.KindIDs,
	})
	assertExtensionPayload(t, data.want, stored)
}

// assertUpsertRuleConflict checks that a conflict returns no result and leaves no fixture kinds.
func assertUpsertRuleConflict(t *testing.T, data upsertTestData, result services.GraphExtensionUpsertResult, stored upsertPayload, err error) {
	t.Helper()
	assert.ErrorContains(t, err, "reconciling PZ rules")
	assert.ErrorContains(t, err, "duplicate asset group tag selector name")
	assert.Equal(t, services.GraphExtensionUpsertResult{}, result)
	assert.Empty(t, stored.KindIDs)
	assertExtensionPayload(t, data.want, stored)
}

// assertExtensionPayload compares the known fields in each component of the upload.
func assertExtensionPayload(t *testing.T, want services.GraphExtensionInput, actual upsertPayload) {
	t.Helper()
	assert.Equal(t, want.ExtensionInput.Name, actual.Extension.Name)
	assert.Equal(t, want.ExtensionInput.GetDisplayName(), actual.Extension.DisplayName)
	assert.Equal(t, want.ExtensionInput.Version, actual.Extension.Version)
	assert.Equal(t, want.ExtensionInput.Namespace, actual.Extension.Namespace)
	assert.False(t, actual.Extension.IsBuiltin)
	var infoCount int
	for _, kind := range want.NodeKindsInput {
		infoCount += len(kind.Info)
	}
	for _, kind := range want.RelationshipKindsInput {
		infoCount += len(kind.Info)
	}
	assert.Len(t, actual.KindInfos, infoCount)
	assertUpsertNodeKinds(t, want.NodeKindsInput, actual.NodeKinds, actual.KindInfos)
	assertUpsertRelationshipKinds(t, want.RelationshipKindsInput, actual.RelationshipKinds, actual.KindInfos)
	assertUpsertEnvironments(t, want.EnvironmentsInput, actual.Environments, actual.KindIDs)
	assertUpsertFindings(t, want.RelationshipFindingsInput, actual.Findings, actual.KindIDs)
	assertUpsertSavedQueries(t, want.SavedQueriesInput, actual.SavedQueries)
	assertUpsertPZRules(t, want.PZRulesInput, actual.PZRules)
}

// assertUpsertNodeKinds checks node fields and the info attached to each node kind.
func assertUpsertNodeKinds(t *testing.T, want services.NodesInput, actual []services.NodeKind, infos []services.KindInfo) {
	t.Helper()
	var (
		wantNames    []string
		actualNames  []string
		actualByName = make(map[string]services.NodeKind, len(actual))
	)
	for _, expected := range want {
		wantNames = append(wantNames, expected.Name)
	}
	for _, node := range actual {
		actualNames = append(actualNames, node.Name)
		actualByName[node.Name] = node
	}
	if !assert.ElementsMatch(t, wantNames, actualNames) {
		return
	}

	for _, expected := range want {
		node := actualByName[expected.Name]
		assert.Equal(t, expected.DisplayName, node.DisplayName)
		assert.Equal(t, expected.Description, node.Description)
		assert.Equal(t, expected.IsDisplayKind, node.IsDisplayKind)
		assert.Equal(t, expected.Icon, node.Icon)
		assert.Equal(t, expected.IconColor, node.Color)
		assertUpsertKindInfo(t, expected.Info, infos, &node.ID, nil)
	}
}

// assertUpsertRelationshipKinds checks edge fields and the info attached to each relationship kind.
func assertUpsertRelationshipKinds(t *testing.T, want []services.RelationshipKindInput, actual []services.RelationshipKind, infos []services.KindInfo) {
	t.Helper()
	require.Len(t, actual, len(want))
	for index, expected := range want {
		relationship := actual[index]
		assert.Equal(t, expected.Name, relationship.Name)
		assert.Equal(t, expected.Description, relationship.Description)
		assert.Equal(t, expected.IsTraversable, relationship.IsTraversable)
		assertUpsertKindInfo(t, expected.Info, infos, nil, &relationship.ID)
	}
}

// assertUpsertKindInfo compares the info attached to the specified node or relationship kind.
func assertUpsertKindInfo(t *testing.T, want services.KindInfoInputs, infos []services.KindInfo, nodeID, relationshipID *int32) {
	t.Helper()
	var matching []services.KindInfo
	for _, info := range infos {
		if nodeID != nil && info.NodeKindID != nil && *info.NodeKindID == *nodeID ||
			relationshipID != nil && info.RelationshipKindID != nil && *info.RelationshipKindID == *relationshipID {
			matching = append(matching, info)
		}
	}
	require.Len(t, matching, len(want))
	for index, expected := range want {
		info := matching[index]
		assert.Equal(t, nodeID, info.NodeKindID)
		assert.Equal(t, relationshipID, info.RelationshipKindID)
		assert.Equal(t, expected.InfoKey, info.InfoKey)
		assert.Equal(t, expected.Title, info.Title)
		assert.Equal(t, expected.Position, info.Position)
		assert.JSONEq(t, string(expected.Content), string(info.Content))
	}
}

// assertUpsertEnvironments compares the environment and source kinds against the upload.
func assertUpsertEnvironments(t *testing.T, want services.EnvironmentsInput, actual []services.Environment, kindIDs map[string]int32) {
	t.Helper()
	require.Len(t, actual, len(want))
	for index, expected := range want {
		assert.Equal(t, expected.EnvironmentKindName, actual[index].EnvironmentKindName)
		assert.Equal(t, kindIDs[expected.SourceKindName], actual[index].SourceKindID)
	}
}

// assertUpsertFindings compares the finding metadata and its kind references.
func assertUpsertFindings(t *testing.T, want []services.RelationshipFindingInput, actual []services.Finding, kindIDs map[string]int32) {
	t.Helper()
	require.Len(t, actual, len(want))
	for index, expected := range want {
		finding := actual[index]
		assert.Equal(t, expected.Name, finding.Name)
		assert.Equal(t, expected.DisplayName, finding.DisplayName)
		assert.Equal(t, null.NewString(expected.PZDisplayName, expected.PZDisplayName != ""), finding.PZDisplayName)
		assert.Equal(t, kindIDs[expected.RelationshipKindName], finding.KindId)
		assert.Equal(t, kindIDs[expected.EnvironmentKindName], finding.EnvironmentId)
	}
}

// assertUpsertSavedQueries compares the saved query identity and content.
func assertUpsertSavedQueries(t *testing.T, want services.SavedQueriesInput, actual []savedqueries.SavedQuery) {
	t.Helper()
	require.Len(t, actual, len(want))
	for index, expected := range want {
		query := actual[index]
		assert.Equal(t, &expected.QueryKey, query.QueryKey)
		assert.Equal(t, expected.Name, query.Name)
		assert.Equal(t, expected.Query, query.Query)
		assert.Equal(t, expected.Description, query.Description)
		assert.Equal(t, expected.Category, query.Category)
	}
}

// assertUpsertPZRules checks selector fields and their seeds.
func assertUpsertPZRules(t *testing.T, want services.PZRulesInput, actual []assetgrouptags.AssetGroupTagSelector) {
	t.Helper()
	require.Len(t, actual, len(want))
	for index, expected := range want {
		rule := actual[index]
		assert.Equal(t, null.StringFrom(expected.ExtensionRuleId), rule.RuleKey)
		assert.Equal(t, expected.Name, rule.Name)
		assert.Equal(t, expected.Description, rule.Description)
		assert.Equal(t, expected.Enabled, !rule.DisabledAt.Valid)
		assert.Equal(t, expected.AllowDisable, rule.AllowDisable)
		require.Len(t, rule.Seeds, len(expected.Seeds))
		for seedIndex, expectedSeed := range expected.Seeds {
			assert.Equal(t, assetgrouptags.SelectorType(expectedSeed.Type), rule.Seeds[seedIndex].Type)
			assert.Equal(t, expectedSeed.Value, rule.Seeds[seedIndex].Value)
		}
	}
}

// readUpsertPayload retrieves the fixture's records from all three slices in one readback.
func readUpsertPayload(t *testing.T, pool *pgxpool.Pool) upsertPayload {
	t.Helper()
	var stored upsertPayload
	require.NoError(t, pool.QueryRow(t.Context(), `
		WITH ext AS (SELECT * FROM schema_extensions WHERE name = $1)
		SELECT jsonb_build_object(
		    'Extension', (SELECT jsonb_build_object('ID', id, 'Name', name, 'DisplayName', display_name,
		                     'Version', version, 'Namespace', namespace, 'IsBuiltin', is_builtin) FROM ext),
		    'NodeKinds', (SELECT jsonb_agg(jsonb_build_object('ID', n.id, 'Name', k.name, 'DisplayName', n.display_name,
		                     'Description', n.description, 'IsDisplayKind', n.is_display_kind, 'Icon', n.icon, 'Color', n.icon_color) ORDER BY k.name)
		                  FROM schema_node_kinds n JOIN kind k ON k.id = n.kind_id
		                  WHERE k.name = $2 OR n.schema_extension_id IN (SELECT id FROM ext)),
		    'RelationshipKinds', (SELECT jsonb_agg(jsonb_build_object('ID', r.id, 'Name', k.name,
		                             'Description', r.description, 'IsTraversable', r.is_traversable) ORDER BY k.name)
		                          FROM schema_relationship_kinds r JOIN kind k ON k.id = r.kind_id
		                          WHERE k.name = $3 OR r.schema_extension_id IN (SELECT id FROM ext)),
		    'KindInfos', (SELECT jsonb_agg(jsonb_build_object('NodeKindID', i.node_kind_id,
		                     'RelationshipKindID', i.relationship_kind_id, 'InfoKey', i.info_key,
		                     'Title', i.title, 'Position', i.position, 'Content', i.content) ORDER BY i.position, i.info_key)
		                  FROM schema_kind_info i JOIN kind k ON k.id = i.kind_id WHERE k.name IN ($2, $3)),
		    'Environments', (SELECT jsonb_agg(jsonb_build_object('EnvironmentKindName', k.name, 'SourceKindID', e.source_kind_id) ORDER BY k.name)
		                     FROM schema_environments e JOIN kind k ON k.id = e.environment_kind_id
		                     WHERE k.name = $2 OR e.schema_extension_id IN (SELECT id FROM ext)),
		    'Findings', (SELECT jsonb_agg(jsonb_build_object('Name', f.name, 'DisplayName', f.display_name,
		                    'PZDisplayName', f.pz_display_name, 'KindId', f.kind_id, 'EnvironmentId', f.environment_id) ORDER BY f.name)
		                 FROM schema_findings f WHERE f.name = $4 OR f.schema_extension_id IN (SELECT id FROM ext)),
		    'SavedQueries', (SELECT jsonb_agg(jsonb_build_object('QueryKey', q.query_key, 'Name', q.name,
		                        'Query', q.query, 'Description', q.description, 'Category', q.category) ORDER BY q.query_key)
		                     FROM saved_queries q WHERE q.query_key = $5 OR q.schema_extension_id IN (SELECT id FROM ext)),
		    'PZRules', (SELECT jsonb_agg(jsonb_build_object('RuleKey', p.rule_key, 'Name', p.name,
		                   'Description', p.description, 'DisabledAt', p.disabled_at, 'AllowDisable', p.allow_disable,
		                   'Seeds', (SELECT jsonb_agg(jsonb_build_object('Type', s.type, 'Value', s.value) ORDER BY s.type, s.value)
		                             FROM asset_group_tag_selector_seeds s WHERE s.selector_id = p.id)) ORDER BY p.rule_key)
		                FROM asset_group_tag_selectors p WHERE p.name = $6 OR p.extension_id IN (SELECT id FROM ext)),
		    'KindIDs', (SELECT jsonb_object_agg(name, id) FROM kind WHERE name IN ($2, $3, $7))
		)
	`, upsertExtensionName, "INT_Node", "INT_Edge", "INT_Finding", "int-query", "Integration Rule", "INT_Source").Scan(&stored))
	return stored
}
