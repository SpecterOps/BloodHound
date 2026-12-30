// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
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

package opengraphschema

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validSchemaBaseJSON = `{
	"schema": {
		"name": "TestExtension",
		"display_name": "Test Extension",
		"version": "v1.0.0",
		"namespace": "test"
	},
	"node_kinds": [],
	"relationship_kinds": [],
	"environments": []`

// validPZRulesJSON is a minimal inline privilege zone rules payload.
const validPZRulesJSON = `[
	{
		"name": "Tier Zero Admins",
		"description": "seeds for tier zero",
		"seeds": [
			{"type": 1, "value": "match (n:OG_Kind) return n"}
		]
	}
]`

// validPZRulesComponentJSON is a minimal privilege zone rules component.
const validPZRulesComponentJSON = `{
	"pz_rules": ` + validPZRulesJSON + `
}`

// validSavedQueryJSON is a minimal saved query definition.
const validSavedQueryJSON = `{
	"query_key": "all-domain-admins",
	"name": "All Domain Admins",
	"query": "MATCH (n) RETURN n LIMIT 1",
	"description": "example",
	"category": "administration"
}`

// validSavedQueriesJSON is a minimal saved queries component.
const validSavedQueriesJSON = `{
	"queries": [` + validSavedQueryJSON + `]
}`

// validSchemaJSON is a minimal extension definition schema used to exercise the ZIP ingest path.
const validSchemaJSON = validSchemaBaseJSON + `,
	"relationship_findings": []
}`

const validSchemaWithFindingsJSON = validSchemaBaseJSON + `,
	"relationship_findings": [
		{"name": "T0Example"}
	]
}`

const validSchemaWithEmbeddedPZRulesJSON = validSchemaBaseJSON + `,
	"relationship_findings": [],
	"pz_rules": ` + validPZRulesJSON + `
}`

const validSchemaWithEmbeddedSavedQueriesJSON = validSchemaBaseJSON + `,
	"relationship_findings": [],
	"queries": [` + validSavedQueryJSON + `]
}`

const validSchemaWithEmbeddedOptionalComponentsJSON = validSchemaBaseJSON + `,
	"relationship_findings": [],
	"pz_rules": ` + validPZRulesJSON + `,
	"queries": [` + validSavedQueryJSON + `]
}`

// newExtensionZip builds an in-memory ZIP archive from the given file name -> content map.
func newExtensionZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()

	var buf bytes.Buffer

	zipWriter := zip.NewWriter(&buf)
	for name, content := range entries {
		entryWriter, err := zipWriter.Create(name)
		require.NoError(t, err)
		_, err = entryWriter.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, zipWriter.Close())

	return buf.Bytes()
}

// newExtensionZipWithDuplicate builds an in-memory ZIP archive containing two entries with the same name and content.
func newExtensionZipWithDuplicate(t *testing.T, name, content string) []byte {
	t.Helper()

	var buf bytes.Buffer

	zipWriter := zip.NewWriter(&buf)
	for i := 0; i < 2; i++ {
		entryWriter, err := zipWriter.Create(name)
		require.NoError(t, err)
		_, err = entryWriter.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, zipWriter.Close())

	return buf.Bytes()
}

func newOversizedExtensionZip(t *testing.T, name, baseContent string) []byte {
	t.Helper()

	var (
		buf              bytes.Buffer
		whitespaceChunk  = bytes.Repeat([]byte(" "), 4*1024)
		uncompressedSize int
	)

	zipWriter := zip.NewWriter(&buf)
	entryWriter, err := zipWriter.Create(name)
	require.NoError(t, err)

	bytesWritten, err := entryWriter.Write([]byte(baseContent))
	require.NoError(t, err)
	uncompressedSize += bytesWritten

	for uncompressedSize <= bundleComponentDecompressedReadLimitBytes {
		bytesWritten, err = entryWriter.Write(whitespaceChunk)
		require.NoError(t, err)
		uncompressedSize += bytesWritten
	}

	require.NoError(t, zipWriter.Close())

	archive := buf.Bytes()
	require.Less(t, len(archive), bundleComponentDecompressedReadLimitBytes)

	return archive
}

func TestDecodeExtensionBundle(t *testing.T) {
	type expectedResults struct {
		errorText    string
		schemaName   string
		hasPZRules   bool
		savedQueries *model.SavedQueriesPayload
	}

	var tests = []struct {
		name     string
		archive  []byte
		expected expectedResults
	}{
		{
			name:    "valid zip with only schema.json yields a schema-only bundle",
			archive: newExtensionZip(t, map[string]string{"schema.json": validSchemaJSON}),
			expected: expectedResults{
				schemaName: "TestExtension",
			},
		},
		{
			name:    "schema.json exceeding decompressed component limit is rejected",
			archive: newOversizedExtensionZip(t, bundleFileNameSchema, validSchemaJSON),
			expected: expectedResults{
				errorText: fmt.Sprintf("unable to open schema.json in zip archive: component %q exceeds decompressed size limit of %d bytes", bundleFileNameSchema, bundleComponentDecompressedReadLimitBytes),
			},
		},
		{
			name:    "zip schema with findings requires pz_rules.json",
			archive: newExtensionZip(t, map[string]string{"schema.json": validSchemaWithFindingsJSON}),
			expected: expectedResults{
				errorText: "extension declares relationship findings and requires a \"pz_rules.json\" component",
			},
		},
		{
			name: "zip schema with findings requires at least one pz rule",
			archive: newExtensionZip(t, map[string]string{
				"schema.json":   validSchemaWithFindingsJSON,
				"pz_rules.json": `{"pz_rules": []}`,
			}),
			expected: expectedResults{
				errorText: "extension declares relationship findings and \"pz_rules.json\" must contain at least one rule",
			},
		},
		{
			name: "zip schema with findings and pz_rules.json is valid",
			archive: newExtensionZip(t, map[string]string{
				"schema.json":   validSchemaWithFindingsJSON,
				"pz_rules.json": validPZRulesComponentJSON,
			}),
			expected: expectedResults{
				schemaName: "TestExtension",
				hasPZRules: true,
			},
		},
		{
			name: "filenames containing __MACOSX are unexpected files",
			archive: newExtensionZip(t, map[string]string{
				"schema.json":       validSchemaJSON,
				"notes__MACOSX.txt": "not a component",
			}),
			expected: expectedResults{
				errorText: `unexpected file "notes__MACOSX.txt" in zip archive`,
			},
		},
		{
			name: "ordinary directories and nested metadata are rejected",
			archive: newExtensionZip(t, map[string]string{
				"schema.json":                 validSchemaJSON,
				"folder/":                     "",
				"folder/nested/":              "",
				"folder/__MACOSX/schema.json": "{ not valid json",
			}),
			expected: expectedResults{
				errorText: strings.Join([]string{
					`unexpected directory "folder/nested/" in zip archive`,
					`unexpected file "folder/__MACOSX/schema.json" in zip archive`,
				}, "\n"),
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
			expected: expectedResults{
				schemaName: "TestExtension",
				hasPZRules: true,
				savedQueries: &model.SavedQueriesPayload{
					{
						QueryKey:    "all-domain-admins",
						Name:        "All Domain Admins",
						Query:       "MATCH (n) RETURN n LIMIT 1",
						Description: "example",
						Category:    "administration",
					},
				},
			},
		},
		{
			name: "misplaced components and unexpected files report full paths and preserve root components",
			archive: newExtensionZip(t, map[string]string{
				"schema.json":                      validSchemaJSON,
				"pz_rules.json":                    validPZRulesComponentJSON,
				"saved_queries.json":               validSavedQueriesJSON,
				"folder/nested/schema.json":        "{ not valid json",
				"folder/nested/pz_rules.json":      "{ not valid json",
				"folder/nested/saved_queries.json": "{ not valid json",
				"folder/README.md":                 "{ not valid json",
			}),
			expected: expectedResults{
				errorText: strings.Join([]string{
					`unexpected file "folder/nested/schema.json" in zip archive`,
					`unexpected file "folder/nested/pz_rules.json" in zip archive`,
					`unexpected file "folder/nested/saved_queries.json" in zip archive`,
					`unexpected file "folder/README.md" in zip archive`,
				}, "\n"),
			},
		},
		{
			name:    "misplaced schema reports its placement error",
			archive: newExtensionZip(t, map[string]string{"folder/nested/schema.json": "{ not valid json"}),
			expected: expectedResults{
				errorText: `unexpected file "folder/nested/schema.json" in zip archive`,
			},
		},
		{
			name:    "missing schema.json is an extractor error",
			archive: newExtensionZip(t, map[string]string{"pz_rules.json": validPZRulesComponentJSON}),
			expected: expectedResults{
				errorText: "required component \"schema.json\" not found in extension bundle",
			},
		},
		{
			name:    "malformed archive returns an open error",
			archive: []byte("this is not a zip archive"),
			expected: expectedResults{
				errorText: "unable to open zip archive: zip: not a valid zip file",
			},
		},
		{
			name:    "invalid json in schema.json returns a decode error",
			archive: newExtensionZip(t, map[string]string{"schema.json": "{ not valid json"}),
			expected: expectedResults{
				errorText: "unable to decode graph extension payload: invalid character 'n' looking for beginning of object key string",
			},
		},
		{
			name: "metadata is ignored while an unexpected file errors and the schema still populates",
			archive: newExtensionZip(t, map[string]string{
				"folder/schema.json":   validSchemaJSON,
				"__MACOSX/schema.json": "{ not valid json",
				".DS_Store":            "{ not valid json",
				"folder/README.md":     "not a component",
			}),
			expected: expectedResults{
				errorText: "unexpected file \"folder/README.md\" in zip archive",
			},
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
			expected: expectedResults{
				errorText: `unexpected file "cat-cafe-extension_2/Super-Sub Test.json" in zip archive`,
			},
		},
		{
			name: "nested hidden files report full paths while root metadata is ignored",
			archive: newExtensionZip(t, map[string]string{
				"schema.json":          validSchemaJSON,
				"__MACOSX/schema.json": "{ not valid json",
				".DS_Store":            "{ not valid json",
				"folder/.custom.json":  "{ not valid json",
			}),
			expected: expectedResults{
				errorText: `unexpected file "folder/.custom.json" in zip archive`,
			},
		},
		{
			name:    "duplicate component (same file name twice) returns an error",
			archive: newExtensionZipWithDuplicate(t, "schema.json", validSchemaJSON),
			expected: expectedResults{
				errorText: "duplicate component \"schema.json\" in zip archive",
			},
		},
		{
			name:    "duplicate null saved query components are rejected",
			archive: newExtensionZipWithDuplicate(t, "saved_queries.json", `{"queries": null}`),
			expected: expectedResults{
				errorText: "duplicate component \"saved_queries.json\" in zip archive\nrequired component \"schema.json\" not found in extension bundle",
			},
		},
		{
			name:    "duplicate empty saved query components are rejected",
			archive: newExtensionZipWithDuplicate(t, "saved_queries.json", `{"queries": []}`),
			expected: expectedResults{
				errorText: "duplicate component \"saved_queries.json\" in zip archive\nrequired component \"schema.json\" not found in extension bundle",
			},
		},
		{
			name:    "duplicate saved query components with missing queries are rejected",
			archive: newExtensionZipWithDuplicate(t, "saved_queries.json", `{}`),
			expected: expectedResults{
				errorText: "duplicate component \"saved_queries.json\" in zip archive\nrequired component \"schema.json\" not found in extension bundle",
			},
		},
		{
			name:    "schema.json embedding pz_rules is rejected in a bundle",
			archive: newExtensionZip(t, map[string]string{"schema.json": validSchemaWithEmbeddedPZRulesJSON}),
			expected: expectedResults{
				errorText: "schema.json must not embed optional components: pz_rules.json",
			},
		},
		{
			name:    "schema.json embedding saved_queries is rejected in a bundle",
			archive: newExtensionZip(t, map[string]string{"schema.json": validSchemaWithEmbeddedSavedQueriesJSON}),
			expected: expectedResults{
				errorText: "schema.json must not embed optional components: saved_queries.json",
			},
		},
		{
			name:    "schema.json embedding both optional components is rejected in a bundle",
			archive: newExtensionZip(t, map[string]string{"schema.json": validSchemaWithEmbeddedOptionalComponentsJSON}),
			expected: expectedResults{
				errorText: "schema.json must not embed optional components: pz_rules.json, saved_queries.json",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			extension, err := DecodeExtensionBundle(bytes.NewReader(tt.archive))
			if tt.expected.errorText != "" {
				if assert.Error(t, err) {
					assert.ElementsMatch(t, strings.Split(tt.expected.errorText, "\n"), strings.Split(err.Error(), "\n"))
				}
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected.schemaName, extension.GraphSchemaExtension.Name)
				assert.Equal(t, tt.expected.hasPZRules, extension.PZRules != nil)
				assert.Equal(t, tt.expected.savedQueries, extension.SavedQueries)
			}
		})
	}
}

func TestDecodeExtensionJSON(t *testing.T) {
	t.Run("valid schema json yields a schema-only payload", func(t *testing.T) {
		extension, err := DecodeExtensionJSON(bytes.NewReader([]byte(validSchemaJSON)))
		require.NoError(t, err)
		assert.Equal(t, "TestExtension", extension.GraphSchemaExtension.Name)
		assert.Nil(t, extension.PZRules)
		assert.Nil(t, extension.SavedQueries)
	})

	t.Run("schema with saved queries preserves every query field", func(t *testing.T) {
		extension, err := DecodeExtensionJSON(bytes.NewReader([]byte(validSchemaWithEmbeddedSavedQueriesJSON)))
		require.NoError(t, err)
		require.NotNil(t, extension.SavedQueries)
		require.Len(t, *extension.SavedQueries, 1)
		assert.Equal(t, model.SavedQueryPayload{
			QueryKey:    "all-domain-admins",
			Name:        "All Domain Admins",
			Query:       "MATCH (n) RETURN n LIMIT 1",
			Description: "example",
			Category:    "administration",
		}, (*extension.SavedQueries)[0])
	})

	t.Run("schema with findings is valid without pz_rules", func(t *testing.T) {
		extension, err := DecodeExtensionJSON(bytes.NewReader([]byte(validSchemaWithFindingsJSON)))
		require.NoError(t, err)
		assert.Len(t, extension.GraphRelationshipFindings, 1)
		assert.Nil(t, extension.PZRules)
	})

	t.Run("invalid json returns a decode error", func(t *testing.T) {
		_, err := DecodeExtensionJSON(bytes.NewReader([]byte("{ not valid json")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unable to decode graph extension payload")
	})
}
func TestDecodeExtensionFile(t *testing.T) {
	var tests = []struct {
		name         string
		fileName     string
		content      []byte
		expectedName string
		expectedErr  error
	}{
		{
			name:         "json extension decodes as a single document",
			fileName:     "TestExtension-v1.0.0.json",
			content:      []byte(validSchemaJSON),
			expectedName: "TestExtension",
		},
		{
			name:         "zip extension decodes as a bundle",
			fileName:     "TestExtension-v1.0.0.zip",
			content:      newExtensionZip(t, map[string]string{"schema.json": validSchemaJSON}),
			expectedName: "TestExtension",
		},
		{
			name:         "file extension matching is case-insensitive",
			fileName:     "TestExtension-v1.0.0.ZIP",
			content:      newExtensionZip(t, map[string]string{"schema.json": validSchemaJSON}),
			expectedName: "TestExtension",
		},
		{
			name:        "other file extensions are unsupported",
			fileName:    "TestExtension-v1.0.0.tar.gz",
			content:     []byte(validSchemaJSON),
			expectedErr: ErrUnsupportedExtensionFileType,
		},
		{
			name:        "file names without an extension are unsupported",
			fileName:    "TestExtension",
			content:     []byte(validSchemaJSON),
			expectedErr: ErrUnsupportedExtensionFileType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			extension, err := DecodeExtensionFile(tt.fileName, bytes.NewReader(tt.content))
			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expectedName, extension.GraphSchemaExtension.Name)
			}
		})
	}
}

func TestValidateZipBundle(t *testing.T) {
	var (
		schemaWithFindings = model.GraphExtensionPayload{
			GraphRelationshipFindings: []model.RelationshipFindingsPayload{
				{Name: "T0Example"},
			},
		}
		tests = []struct {
			name        string
			payload     model.GraphExtensionPayload
			wantErrText string
		}{
			{
				name:    "community extension (no findings) is valid without pz_rules",
				payload: model.GraphExtensionPayload{},
			},
			{
				name:        "enterprise extension (findings) without pz_rules is rejected",
				payload:     schemaWithFindings,
				wantErrText: "requires a \"pz_rules.json\" component",
			},
			{
				name: "enterprise extension (findings) with pz_rules is valid",
				payload: func() model.GraphExtensionPayload {
					var payload = schemaWithFindings
					payload.PZRules = &model.PZRulesPayload{{Name: "Test rule"}}
					return payload
				}(),
			},
		}
	)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateZipBundle(tt.payload)
			if tt.wantErrText != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErrText)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
