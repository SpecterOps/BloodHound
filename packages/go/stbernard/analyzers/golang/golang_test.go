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
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/specterops/bloodhound/packages/go/stbernard/cmdrunner"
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

func TestBuildCustomGolangCILintReportsBuildFailure(t *testing.T) {
	root := t.TempDir()
	module := "module example.com/lintbuild\n\ngo 1.25.0\n\ntool example.com/lintbuild/golangci-lint\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte(module), 0o600))
	toolDir := filepath.Join(root, "golangci-lint")
	require.NoError(t, os.Mkdir(toolDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(toolDir, "main.go"), []byte("package main\n\nfunc main() { missingSymbol() }\n"), 0o600))

	err := buildCustomGolangCILint(root, environment.Environment{
		"PATH":        os.Getenv("PATH"),
		"GOCACHE":     t.TempDir(),
		"GOTOOLCHAIN": "local",
		"GOWORK":      "off",
	})
	require.ErrorContains(t, err, "building custom golangci-lint")
	require.ErrorContains(t, err, "undefined: missingSymbol")
}

func TestRunExitHandling(t *testing.T) {
	directory := t.TempDir()
	source := `package main

import (
	"fmt"
	"os"
	"strconv"
)

func main() {
	status, err := strconv.Atoi(os.Args[1])
	if err != nil {
		panic(err)
	}
	fmt.Fprint(os.Stdout, os.Args[2])
	fmt.Fprint(os.Stderr, os.Args[3])
	os.Exit(status)
}
`
	sourcePath := filepath.Join(directory, "main.go")
	require.NoError(t, os.WriteFile(sourcePath, []byte(source), 0o600))
	executable := filepath.Join(directory, "linter")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	buildFixture := exec.Command("go", "build", "-o", executable, sourcePath)
	buildFixture.Dir = directory
	buildFixture.Env = append(os.Environ(), "GOWORK=off")
	output, err := buildFixture.CombinedOutput()
	require.NoError(t, err, "%s", output)

	testCases := []struct {
		name      string
		exitCode  string
		output    string
		stderr    string
		wantError string
	}{
		{
			name:     "clean report",
			exitCode: "0",
			output:   "[]",
		},
		{
			name:      "exit one without a report",
			exitCode:  "1",
			stderr:    "could not load packages\n",
			wantError: "could not load packages",
		},
		{
			name:      "fatal linter exit despite valid JSON",
			exitCode:  "3",
			output:    "[]",
			wantError: "exit status 3",
		},
		{
			name:     "lint findings",
			exitCode: "1",
			output:   `[{"description":"example finding","severity":"major","location":{"path":"main.go","lines":{"begin":4}}}]`,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			results, err := runGolangCILint(cmdrunner.ExecutionPlan{
				Command:        executable,
				Args:           []string{testCase.exitCode, testCase.output, testCase.stderr},
				Path:           directory,
				SuppressErrors: true,
			})
			if testCase.wantError != "" {
				require.ErrorContains(t, err, testCase.wantError)
				require.Nil(t, results)
				return
			}

			require.NoError(t, err)
			if testCase.exitCode == "0" {
				require.Empty(t, results)
				return
			}

			entries := results["major"]["main.go"]
			require.Len(t, entries, 1)
			require.Equal(t, "example finding", entries[0].Description)
		})
	}
}
