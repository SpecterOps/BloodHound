// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0

package parse_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/specterops/bloodhound/server/opengraphschema/internal/parse"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	componentBytesLimit = 1024

	validSchemaBaseJSON = `{
	"schema": {
		"name": "TestExtension",
		"display_name": "Test Extension",
		"version": "v1.0.0",
		"namespace": "test"
	},
	"node_kinds": [],
	"relationship_kinds": [],
	"environments": []`

	validPZRulesJSON = `[
		{
			"name": "Tier Zero Admins",
			"description": "seeds for tier zero",
			"seeds": [
				{"type": 1, "value": "match (n:OG_Kind) return n"}
			]
		}
	]`

	validPZRulesComponentJSON = `{
	"pz_rules": ` + validPZRulesJSON + `
}`

	validSavedQueryJSON = `{
	"query_key": "all-domain-admins",
	"name": "All Domain Admins",
	"query": "MATCH (n) RETURN n LIMIT 1",
	"description": "example",
	"category": "administration"
}`

	validSavedQueriesJSON = `{
	"queries": [` + validSavedQueryJSON + `]
}`

	validSchemaJSON = validSchemaBaseJSON + `,
	"relationship_findings": []
}`

	validSchemaWithFindingsJSON = validSchemaBaseJSON + `,
	"relationship_findings": [
		{"name": "T0Example"}
	]
}`

	validSchemaWithEmbeddedSavedQueriesJSON = validSchemaBaseJSON + `,
	"relationship_findings": [],
	"queries": [` + validSavedQueryJSON + `]
}`

	validSchemaWithEmbeddedPZRulesJSON = validSchemaBaseJSON + `,
	"relationship_findings": [],
	"pz_rules": ` + validPZRulesJSON + `
}`

	validSchemaWithEmbeddedOptionalComponentsJSON = validSchemaBaseJSON + `,
	"relationship_findings": [],
	"pz_rules": ` + validPZRulesJSON + `,
	"queries": [` + validSavedQueryJSON + `]
}`

	outOfRangeKindInfoPositionJSON = `{
	"schema": {
		"name": "TestExtension",
		"display_name": "Test Extension",
		"version": "v1.0.0",
		"namespace": "test"
	},
	"node_kinds": [{
		"name": "TEST_Node",
		"info": {
			"overview": {
				"position": 2147483648
			}
		}
	}],
	"relationship_kinds": [],
	"environments": [],
	"relationship_findings": []
}`
)

func newExtensionZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()

	var (
		buffer    bytes.Buffer
		zipWriter = zip.NewWriter(&buffer)
	)

	for name, content := range entries {
		entryWriter, err := zipWriter.Create(name)
		require.NoError(t, err)
		_, err = entryWriter.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, zipWriter.Close())

	return buffer.Bytes()
}

func newExtensionZipWithDuplicate(t *testing.T, name, content string) []byte {
	t.Helper()

	var (
		buffer    bytes.Buffer
		zipWriter = zip.NewWriter(&buffer)
	)

	for range 2 {
		entryWriter, err := zipWriter.Create(name)
		require.NoError(t, err)
		_, err = entryWriter.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, zipWriter.Close())

	return buffer.Bytes()
}

func newOversizedExtensionZip(t *testing.T, name, content string) []byte {
	t.Helper()

	return newExtensionZip(t, map[string]string{
		name: content + strings.Repeat(" ", componentBytesLimit+1),
	})
}

func expectedSchemaOnlyInput() services.GraphExtensionInput {
	return services.GraphExtensionInput{
		ExtensionInput: services.ExtensionInput{
			Name:        "TestExtension",
			DisplayName: "Test Extension",
			Version:     "v1.0.0",
			Namespace:   "test",
		},
		NodeKindsInput:         services.NodesInput{},
		RelationshipKindsInput: []services.RelationshipKindInput{},
		EnvironmentsInput:      services.EnvironmentsInput{},
		SavedQueriesInput:      services.SavedQueriesInput{},
	}
}

func TestParseExtensionJSON(t *testing.T) {
	tests := []struct {
		name       string
		payload    string
		wantError  string
		wantOutput services.GraphExtensionInput
	}{
		{
			name:       "valid schema json yields a schema-only input",
			payload:    validSchemaJSON,
			wantOutput: expectedSchemaOnlyInput(),
		},
		{
			name:    "schema with saved queries preserves every query field",
			payload: validSchemaWithEmbeddedSavedQueriesJSON,
			wantOutput: func() services.GraphExtensionInput {
				graphExtension := expectedSchemaOnlyInput()
				graphExtension.SavedQueriesInput = services.SavedQueriesInput{{
					QueryKey:    "all-domain-admins",
					Name:        "All Domain Admins",
					Query:       "MATCH (n) RETURN n LIMIT 1",
					Description: "example",
					Category:    "administration",
				}}
				return graphExtension
			}(),
		},
		{
			name:    "schema with pz rules preserves every rule field",
			payload: validSchemaWithEmbeddedPZRulesJSON,
			wantOutput: func() services.GraphExtensionInput {
				graphExtension := expectedSchemaOnlyInput()
				graphExtension.PZRulesInput = services.PZRulesInput{{
					Name:        "Tier Zero Admins",
					Description: "seeds for tier zero",
					Seeds: []services.SelectorSeedInput{{
						Type:  services.SelectorType(1),
						Value: "match (n:OG_Kind) return n",
					}},
					Enabled:      true,
					AllowDisable: true,
				}}
				return graphExtension
			}(),
		},
		{
			name:    "schema with findings is valid without pz_rules",
			payload: validSchemaWithFindingsJSON,
			wantOutput: func() services.GraphExtensionInput {
				graphExtension := expectedSchemaOnlyInput()
				graphExtension.RelationshipFindingsInput = []services.RelationshipFindingInput{{
					Name: "T0Example",
				}}
				return graphExtension
			}(),
		},
		{
			name:       "invalid json returns a decode error",
			payload:    "{ not valid json",
			wantError:  "unable to decode graph extension payload: invalid character 'n' looking for beginning of object key string",
			wantOutput: services.GraphExtensionInput{},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			extension, err := parse.ParseExtension(
				strings.NewReader(testCase.payload),
				false,
				componentBytesLimit,
			)

			if testCase.wantError != "" {
				require.EqualError(t, err, testCase.wantError)
			} else {
				require.NoError(t, err)
			}

			require.Equal(t, testCase.wantOutput, extension)
		})
	}
}

func TestParseExtensionPropagatesKindInfoConversionErrors(t *testing.T) {
	tests := []struct {
		name  string
		data  []byte
		isZip bool
	}{
		{
			name: "json input",
			data: []byte(outOfRangeKindInfoPositionJSON),
		},
		{
			name: "zip input",
			data: newExtensionZip(t, map[string]string{
				"schema.json": outOfRangeKindInfoPositionJSON,
			}),
			isZip: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			extension, err := parse.ParseExtension(
				bytes.NewReader(testCase.data),
				testCase.isZip,
				componentBytesLimit,
			)

			require.ErrorIs(t, err, services.ErrInvalidKindInfoPosition)
			assert.ErrorContains(t, err, "position 2147483648 for info key \"overview\" is outside the int32 range")
			assert.Equal(t, services.GraphExtensionInput{}, extension)
		})
	}
}

func TestParseExtensionZip(t *testing.T) {
	var (
		missingSchemaError = `required component "schema.json" not found in extension bundle`
		validPZRules       = services.PZRulesInput{{
			Name:        "Tier Zero Admins",
			Description: "seeds for tier zero",
			Seeds: []services.SelectorSeedInput{{
				Type:  services.SelectorType(1),
				Value: "match (n:OG_Kind) return n",
			}},
			Enabled:      true,
			AllowDisable: true,
		}}
		validSavedQueries = services.SavedQueriesInput{{
			QueryKey:    "all-domain-admins",
			Name:        "All Domain Admins",
			Query:       "MATCH (n) RETURN n LIMIT 1",
			Description: "example",
			Category:    "administration",
		}}
		tests = []struct {
			name             string
			archive          []byte
			noComponentLimit bool
			wantErrors       []string
			wantSchemaName   string
			wantFindings     int
			wantPZRules      services.PZRulesInput
			wantSavedQueries services.SavedQueriesInput
		}{
			{
				name:             "valid zip with only schema.json yields a schema-only input",
				archive:          newExtensionZip(t, map[string]string{"schema.json": validSchemaJSON}),
				wantSchemaName:   "TestExtension",
				wantSavedQueries: services.SavedQueriesInput{},
			},
			{
				name:             "zero component limit allows unbounded component reads",
				archive:          newExtensionZip(t, map[string]string{"schema.json": validSchemaJSON}),
				noComponentLimit: true,
				wantSchemaName:   "TestExtension",
				wantSavedQueries: services.SavedQueriesInput{},
			},
			{
				name:    "schema.json exceeding decompressed component limit is rejected",
				archive: newOversizedExtensionZip(t, "schema.json", validSchemaJSON),
				wantErrors: []string{
					fmt.Sprintf("unable to open schema.json in zip archive: component %q exceeds decompressed size limit of %d bytes", "schema.json", componentBytesLimit),
				},
			},
			{
				name:    "zip schema with findings requires pz_rules.json",
				archive: newExtensionZip(t, map[string]string{"schema.json": validSchemaWithFindingsJSON}),
				wantErrors: []string{
					`extension declares relationship findings and requires a "pz_rules.json" component`,
				},
			},
			{
				name: "zip schema with findings requires at least one pz rule",
				archive: newExtensionZip(t, map[string]string{
					"schema.json":   validSchemaWithFindingsJSON,
					"pz_rules.json": `{"pz_rules": []}`,
				}),
				wantErrors: []string{
					`extension declares relationship findings and "pz_rules.json" must contain at least one rule`,
				},
			},
			{
				name: "zip schema with findings and pz_rules.json is valid",
				archive: newExtensionZip(t, map[string]string{
					"schema.json":   validSchemaWithFindingsJSON,
					"pz_rules.json": validPZRulesComponentJSON,
				}),
				wantSchemaName:   "TestExtension",
				wantFindings:     1,
				wantPZRules:      validPZRules,
				wantSavedQueries: services.SavedQueriesInput{},
			},
			{
				name: "filenames containing __MACOSX are unexpected files",
				archive: newExtensionZip(t, map[string]string{
					"schema.json":       validSchemaJSON,
					"notes__MACOSX.txt": "not a component",
				}),
				wantErrors: []string{`unexpected file "notes__MACOSX.txt" in zip archive`},
			},
			{
				name: "ordinary directories and nested metadata are rejected",
				archive: newExtensionZip(t, map[string]string{
					"schema.json":                 validSchemaJSON,
					"folder/":                     "",
					"folder/nested/":              "",
					"folder/__MACOSX/schema.json": "{ not valid json",
				}),
				wantErrors: []string{
					`unexpected directory "folder/nested/" in zip archive`,
					`unexpected file "folder/__MACOSX/schema.json" in zip archive`,
				},
			},
			{
				name: "valid zip with all three components ignores saved-query ZIP exclusions",
				archive: newExtensionZip(t, map[string]string{
					"folder/":                   "",
					"folder/schema.json":        validSchemaJSON,
					"folder/pz_rules.json":      validPZRulesComponentJSON,
					"folder/saved_queries.json": validSavedQueriesJSON,
					"__MACOSX/":                 "",
					"__MACOSX/schema.json":      "{ not valid json",
					".DS_Store":                 "{ not valid json",
				}),
				wantSchemaName:   "TestExtension",
				wantPZRules:      validPZRules,
				wantSavedQueries: validSavedQueries,
			},
			{
				name: "misplaced components and unexpected files report full paths",
				archive: newExtensionZip(t, map[string]string{
					"schema.json":                      validSchemaJSON,
					"pz_rules.json":                    validPZRulesComponentJSON,
					"saved_queries.json":               validSavedQueriesJSON,
					"folder/nested/schema.json":        "{ not valid json",
					"folder/nested/pz_rules.json":      "{ not valid json",
					"folder/nested/saved_queries.json": "{ not valid json",
					"folder/README.md":                 "{ not valid json",
				}),
				wantErrors: []string{
					`unexpected file "folder/nested/schema.json" in zip archive`,
					`unexpected file "folder/nested/pz_rules.json" in zip archive`,
					`unexpected file "folder/nested/saved_queries.json" in zip archive`,
					`unexpected file "folder/README.md" in zip archive`,
				},
			},
			{
				name:    "misplaced schema reports its placement error",
				archive: newExtensionZip(t, map[string]string{"folder/nested/schema.json": "{ not valid json"}),
				wantErrors: []string{
					`unexpected file "folder/nested/schema.json" in zip archive`,
				},
			},
			{
				name:       "missing schema.json is an extractor error",
				archive:    newExtensionZip(t, map[string]string{"pz_rules.json": validPZRulesComponentJSON}),
				wantErrors: []string{missingSchemaError},
			},
			{
				name:    "malformed archive returns an open error",
				archive: []byte("this is not a zip archive"),
				wantErrors: []string{
					"unable to open zip archive: zip: not a valid zip file",
				},
			},
			{
				name:    "invalid json in schema.json returns a decode error",
				archive: newExtensionZip(t, map[string]string{"schema.json": "{ not valid json"}),
				wantErrors: []string{
					"unable to decode graph extension payload: invalid character 'n' looking for beginning of object key string",
				},
			},
			{
				name: "metadata is ignored while an unexpected file errors",
				archive: newExtensionZip(t, map[string]string{
					"folder/schema.json":   validSchemaJSON,
					"__MACOSX/schema.json": "{ not valid json",
					".DS_Store":            "{ not valid json",
					"folder/README.md":     "not a component",
				}),
				wantErrors: []string{`unexpected file "folder/README.md" in zip archive`},
			},
			{
				name: "single top-level folder layout reports only unexpected files",
				archive: newExtensionZip(t, map[string]string{
					"cat-cafe-extension_2/schema.json":                    validSchemaWithFindingsJSON,
					"cat-cafe-extension_2/pz_rules.json":                  validPZRulesComponentJSON,
					"cat-cafe-extension_2/saved_queries.json":             validSavedQueriesJSON,
					"cat-cafe-extension_2/Super-Sub Test.json":            "not a component",
					"__MACOSX/cat-cafe-extension 2/._Super-Sub Test.json": "{ not valid json",
				}),
				wantErrors: []string{`unexpected file "cat-cafe-extension_2/Super-Sub Test.json" in zip archive`},
			},
			{
				name: "nested hidden files report full paths while root metadata is ignored",
				archive: newExtensionZip(t, map[string]string{
					"schema.json":          validSchemaJSON,
					"__MACOSX/schema.json": "{ not valid json",
					".DS_Store":            "{ not valid json",
					"folder/.custom.json":  "{ not valid json",
				}),
				wantErrors: []string{`unexpected file "folder/.custom.json" in zip archive`},
			},
			{
				name:    "duplicate schema component returns an error",
				archive: newExtensionZipWithDuplicate(t, "schema.json", validSchemaJSON),
				wantErrors: []string{
					`duplicate component "schema.json" in zip archive`,
				},
			},
			{
				name:    "duplicate null saved query components are rejected",
				archive: newExtensionZipWithDuplicate(t, "saved_queries.json", `{"queries": null}`),
				wantErrors: []string{
					`duplicate component "saved_queries.json" in zip archive`,
					missingSchemaError,
				},
			},
			{
				name:    "duplicate empty saved query components are rejected",
				archive: newExtensionZipWithDuplicate(t, "saved_queries.json", `{"queries": []}`),
				wantErrors: []string{
					`duplicate component "saved_queries.json" in zip archive`,
					missingSchemaError,
				},
			},
			{
				name:    "duplicate saved query components with missing queries are rejected",
				archive: newExtensionZipWithDuplicate(t, "saved_queries.json", `{}`),
				wantErrors: []string{
					`duplicate component "saved_queries.json" in zip archive`,
					missingSchemaError,
				},
			},
			{
				name:    "schema.json embedding pz_rules is rejected in a bundle",
				archive: newExtensionZip(t, map[string]string{"schema.json": validSchemaWithEmbeddedPZRulesJSON}),
				wantErrors: []string{
					"schema.json must not embed optional components: pz_rules.json",
				},
			},
			{
				name:    "schema.json embedding saved_queries is rejected in a bundle",
				archive: newExtensionZip(t, map[string]string{"schema.json": validSchemaWithEmbeddedSavedQueriesJSON}),
				wantErrors: []string{
					"schema.json must not embed optional components: saved_queries.json",
				},
			},
			{
				name:    "schema.json embedding both optional components is rejected in a bundle",
				archive: newExtensionZip(t, map[string]string{"schema.json": validSchemaWithEmbeddedOptionalComponentsJSON}),
				wantErrors: []string{
					"schema.json must not embed optional components: pz_rules.json, saved_queries.json",
				},
			},
		}
	)

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			componentLimit := componentBytesLimit
			if testCase.noComponentLimit {
				componentLimit = 0
			}

			extension, err := parse.ParseExtension(
				bytes.NewReader(testCase.archive),
				true,
				componentLimit,
			)

			if len(testCase.wantErrors) > 0 {
				require.Error(t, err)
				assert.ElementsMatch(t, testCase.wantErrors, strings.Split(err.Error(), "\n"))
				assert.Equal(t, services.GraphExtensionInput{}, extension)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, testCase.wantSchemaName, extension.ExtensionInput.Name)
			assert.Len(t, extension.RelationshipFindingsInput, testCase.wantFindings)
			assert.Equal(t, testCase.wantPZRules, extension.PZRulesInput)
			assert.Equal(t, testCase.wantSavedQueries, extension.SavedQueriesInput)
		})
	}
}
