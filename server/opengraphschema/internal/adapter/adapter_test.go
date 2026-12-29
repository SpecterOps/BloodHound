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

package adapter_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/adapter"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/adapter/mocks"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newExtensionZip returns a ZIP archive holding the given files.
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

// TestExtensionAdapter_ParseExtension checks both file formats and the size limits.
func TestExtensionAdapter_ParseExtension(t *testing.T) {
	t.Parallel()

	const minimalSchemaJSON = `{"schema": {"name": "TestExtension", "display_name": "Test Extension", "version": "v1.0.0", "namespace": "TST"}}`

	var (
		extensionInput = services.ExtensionInput{
			Name:        "TestExtension",
			DisplayName: "Test Extension",
			Version:     "v1.0.0",
			Namespace:   "TST",
		}
		oversizedPart = newExtensionZip(t, map[string]string{"schema.json": minimalSchemaJSON + strings.Repeat(" ", api.DefaultAPIPayloadReadLimitBytes)})
	)

	extensionJSON, err := os.ReadFile("../../testdata/extension.json")
	require.NoError(t, err)
	require.Less(t, len(oversizedPart), api.DefaultAPIPayloadReadLimitBytes)

	// testData is one file to parse and what parsing it should give.
	type testData struct {
		// name describes the outcome.
		name string
		// payload is the content of the file.
		payload []byte
		// isZip marks the payload as a ZIP bundle.
		isZip bool
		// expected is the extension read from the file.
		expected services.ExtensionInput
		// wantErr is the error message, empty when parsing should succeed.
		wantErr string
	}

	var tests = []testData{
		{
			name:     "success_-_json",
			payload:  extensionJSON,
			expected: extensionInput,
		},
		{
			name:     "success_-_zip",
			payload:  newExtensionZip(t, map[string]string{"schema.json": minimalSchemaJSON}),
			isZip:    true,
			expected: extensionInput,
		},
		{
			name:    "error_-_json_over_limit",
			payload: []byte(minimalSchemaJSON + strings.Repeat(" ", api.DefaultAPIPayloadReadLimitBytes)),
			wantErr: "unable to decode graph extension payload: http: request body too large",
		},
		{
			name:    "error_-_zip_over_limit",
			payload: bytes.Repeat([]byte(" "), api.DefaultAPIPayloadReadLimitBytes+1),
			isZip:   true,
			wantErr: "failed to read zip payload: http: request body too large",
		},
		{
			name:    "error_-_zip_part_over_limit",
			payload: oversizedPart,
			isZip:   true,
			wantErr: fmt.Sprintf(`unable to open schema.json in zip archive: component "schema.json" exceeds decompressed size limit of %d bytes`, api.DefaultAPIPayloadReadLimitBytes),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var extensionAdapter = adapter.NewExtensionAdapter(mocks.NewMockService(t))

			actual, err := extensionAdapter.ParseExtension(bytes.NewReader(testCase.payload), testCase.isZip)

			assert.Equal(t, testCase.expected, actual.ExtensionInput)
			if testCase.wantErr != "" {
				assert.EqualError(t, err, testCase.wantErr)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestExtensionAdapter_ListExtensions checks that the query and its result pass through unchanged.
func TestExtensionAdapter_ListExtensions(t *testing.T) {
	t.Parallel()

	var (
		filters = params.Filters{"name": {{Field: "name", Operator: params.Equals, Value: "TestExtension"}}}
		sort    = params.SortItems{{Field: "display_name", Direction: params.Ascending}}
	)

	// testData is what the service returns for one list call.
	type testData struct {
		// name describes the outcome.
		name string
		// extensions is the page the service returns.
		extensions []services.Extension
		// total is the count the service returns.
		total int
		// wantErr is the error the service returns.
		wantErr error
	}

	var tests = []testData{
		{
			name: "success_-_returns_page",
			extensions: []services.Extension{
				{
					ID:   1,
					Name: "TestExtension",
				},
			},
			total: 3,
		},
		{
			name:    "error_-_list_fails",
			wantErr: errors.New("database unavailable"),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				ctx              = t.Context()
				serviceMock      = mocks.NewMockService(t)
				extensionAdapter = adapter.NewExtensionAdapter(serviceMock)
			)

			serviceMock.EXPECT().ListExtensions(ctx, filters, sort, 5, 10).Return(testCase.extensions, testCase.total, testCase.wantErr)

			actual, total, err := extensionAdapter.ListExtensions(ctx, filters, sort, 5, 10)

			assert.ErrorIs(t, err, testCase.wantErr)
			assert.Equal(t, testCase.extensions, actual)
			assert.Equal(t, testCase.total, total)
		})
	}
}

// TestExtensionAdapter_UpsertExtension checks that the input and its result pass through unchanged.
func TestExtensionAdapter_UpsertExtension(t *testing.T) {
	t.Parallel()

	var graphExtensionInput = services.GraphExtensionInput{
		ExtensionInput: services.ExtensionInput{
			Name: "TestExtension",
		},
	}

	// testData is what the service returns for one upsert call.
	type testData struct {
		// name describes the outcome.
		name string
		// expected is the result the service returns.
		expected services.GraphExtensionUpsertResult
		// wantErr is the error the service returns.
		wantErr error
	}

	var tests = []testData{
		{
			name: "success_-_returns_result",
			expected: services.GraphExtensionUpsertResult{
				ExtensionExisted: true,
				Extension: services.Extension{
					ID:   1,
					Name: "TestExtension",
				},
			},
		},
		{
			name:    "error_-_upsert_fails",
			wantErr: errors.New("database unavailable"),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var (
				ctx              = t.Context()
				serviceMock      = mocks.NewMockService(t)
				extensionAdapter = adapter.NewExtensionAdapter(serviceMock)
			)

			serviceMock.EXPECT().UpsertExtension(ctx, graphExtensionInput).Return(testCase.expected, testCase.wantErr)

			actual, err := extensionAdapter.UpsertExtension(ctx, graphExtensionInput)

			assert.ErrorIs(t, err, testCase.wantErr)
			assert.Equal(t, testCase.expected, actual)
		})
	}
}
