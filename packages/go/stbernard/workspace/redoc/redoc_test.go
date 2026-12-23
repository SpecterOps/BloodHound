// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0

package redoc_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/specterops/bloodhound/packages/go/stbernard/environment"
	"github.com/specterops/bloodhound/packages/go/stbernard/workspace/redoc"
	"github.com/stretchr/testify/require"
)

func TestGenerateOpenAPIDocReusesOnlyUnchangedLocalBundle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the npx fixture is a POSIX shell script")
	}

	root := t.TempDir()
	bhce := filepath.Join(root, "bhce")
	openAPIDir := filepath.Join(bhce, "packages", "go", "openapi")
	sourceDir := filepath.Join(openAPIDir, "src")
	outputDir := filepath.Join(openAPIDir, "doc")
	outputPath := filepath.Join(outputDir, "openapi.json")
	inputPath := filepath.Join(sourceDir, "openapi.yaml")
	refPath := filepath.Join(sourceDir, "schema.yaml")
	callsPath := filepath.Join(root, "calls")
	require.NoError(t, os.MkdirAll(sourceDir, 0o700))
	require.NoError(t, os.MkdirAll(outputDir, 0o700))
	require.NoError(t, os.WriteFile(inputPath, []byte("$ref: ./schema.yaml\n"), 0o600))
	require.NoError(t, os.WriteFile(refPath, []byte("type: string\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "npx"), []byte("#!/bin/sh\nset -eu\nprintf x >> \"$BUNDLE_CALLS\"\nprintf '{}' > \"$5\"\n"), 0o700))
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	env := environment.Environment{
		environment.OpenAPIBundleStampVarName: filepath.Join(root, "stamp"),
		"BUNDLE_CALLS":                        callsPath,
	}

	assertCalls := func(count int) {
		t.Helper()
		calls, err := os.ReadFile(callsPath)
		require.NoError(t, err)
		require.Len(t, calls, count)
	}

	require.NoError(t, redoc.GenerateOpenAPIDoc(bhce, nil, env))
	require.NoError(t, redoc.GenerateOpenAPIDoc(root, []string{bhce}, env))
	assertCalls(1)

	require.NoError(t, os.WriteFile(refPath, []byte("type: integer\n"), 0o600))
	require.NoError(t, redoc.GenerateOpenAPIDoc(root, []string{bhce}, env))
	assertCalls(2)

	require.NoError(t, os.WriteFile(outputPath, []byte("invalid"), 0o600))
	require.NoError(t, redoc.GenerateOpenAPIDoc(root, []string{bhce}, env))
	assertCalls(3)

	require.NoError(t, os.WriteFile(inputPath, []byte("$ref: ../external.yaml\n"), 0o600))
	require.NoError(t, redoc.GenerateOpenAPIDoc(bhce, nil, env))
	require.NoError(t, redoc.GenerateOpenAPIDoc(root, []string{bhce}, env))
	assertCalls(5)

	aliasedReference := `x-ref-key: &refKey '$ref'
schema:
  *refKey : ../external.yaml
`
	require.NoError(t, os.WriteFile(inputPath, []byte(aliasedReference), 0o600))
	require.NoError(t, redoc.GenerateOpenAPIDoc(bhce, nil, env))
	require.NoError(t, redoc.GenerateOpenAPIDoc(root, []string{bhce}, env))
	assertCalls(7)

	require.NoError(t, os.WriteFile(inputPath, []byte("$ref: ./schema.yaml\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(openAPIDir, "redocly.yaml"), []byte("extends: recommended\n"), 0o600))
	require.NoError(t, redoc.GenerateOpenAPIDoc(bhce, nil, env))
	require.NoError(t, redoc.GenerateOpenAPIDoc(root, []string{bhce}, env))
	assertCalls(9)

	delete(env, environment.OpenAPIBundleStampVarName)
	require.NoError(t, os.Remove(filepath.Join(openAPIDir, "redocly.yaml")))
	require.NoError(t, redoc.GenerateOpenAPIDoc(bhce, nil, env))
	require.NoError(t, redoc.GenerateOpenAPIDoc(bhce, nil, env))
	assertCalls(11)
}
