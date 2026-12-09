// Copyright 2024 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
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

package golang

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/specterops/bloodhound/packages/go/stbernard/environment"
	"github.com/stretchr/testify/require"
)

func TestGolangCILintArgs(t *testing.T) {
	testCases := []struct {
		name     string
		fix      bool
		expected []string
	}{
		{
			name: "without fixes",
			expected: []string{
				"run",
				"--config",
				".golangci.json",
				"--output.code-climate.path",
				"stdout",
				"--",
				"module/...",
			},
		},
		{
			name: "with fixes",
			fix:  true,
			expected: []string{
				"run",
				"--config",
				".golangci.json",
				"--output.code-climate.path",
				"stdout",
				"--fix",
				"--",
				"module/...",
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			actual := golangCILintArgs("module", testCase.fix)
			if !reflect.DeepEqual(actual, testCase.expected) {
				t.Errorf("golangCILintArgs() = %q, want %q", actual, testCase.expected)
			}
		})
	}
}

func TestRunExitHandling(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the go tool fixture is a POSIX shell script")
	}

	directory := t.TempDir()
	script := `#!/bin/sh
set -eu
printf '%s' "$LINT_OUTPUT"
printf '%s' "$LINT_STDERR" >&2
exit "$LINT_EXIT_CODE"
`
	require.NoError(t, os.WriteFile(filepath.Join(directory, "go"), []byte(script), 0o700))
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	testCases := []struct {
		name      string
		exitCode  string
		output    string
		stderr    string
		wantError string
	}{
		{
			name:      "build failure before the report",
			exitCode:  "1",
			stderr:    "main.go:4:1: undefined: missingSymbol\n",
			wantError: "undefined: missingSymbol",
		},
		{
			name:      "fatal linter error",
			exitCode:  "3",
			output:    "[]",
			stderr:    "could not load linter configuration\n",
			wantError: "could not load linter configuration",
		},
		{
			name:     "lint findings",
			exitCode: "1",
			output:   `[{"description":"example finding","severity":"major","location":{"path":"main.go","lines":{"begin":4}}}]`,
			stderr:   "linter warning\n",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			env := environment.Environment{
				"LINT_EXIT_CODE": testCase.exitCode,
				"LINT_OUTPUT":    testCase.output,
				"LINT_STDERR":    testCase.stderr,
			}
			results, err := Run(directory, directory, env, false)
			if testCase.wantError != "" {
				require.ErrorContains(t, err, testCase.wantError)
				require.Nil(t, results)
				return
			}

			require.NoError(t, err)
			entries := results["major"]["main.go"]
			require.Len(t, entries, 1)
			require.Equal(t, "example finding", entries[0].Description)
		})
	}
}
