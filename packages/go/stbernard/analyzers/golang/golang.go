// Copyright 2024 Specter Ops, Inc.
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

package golang

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/specterops/bloodhound/packages/go/stbernard/analyzers/codeclimate"
	"github.com/specterops/bloodhound/packages/go/stbernard/cmdrunner"
	"github.com/specterops/bloodhound/packages/go/stbernard/environment"
)

const (
	customGolangCILintName = "bloodhound-golangci-lint"
	customGolangCILintDir  = "tmp/golangci-lint"
)

// Run golangci-lint for all module paths passed to it
//
// This is a single runner that accepts the paths for all passed modules, rather than separate runs for each path
func Run(cwd string, modPath string, env environment.Environment, fix bool) (codeclimate.SeverityMap, error) {
	if err := buildCustomGolangCILint(cwd, env); err != nil {
		return nil, err
	}

	return runGolangCILint(cmdrunner.ExecutionPlan{
		Command:        customGolangCILintPath(cwd),
		Args:           golangCILintArgs(modPath, fix),
		Path:           cwd,
		Env:            env.Slice(),
		SuppressErrors: true,
	})
}

func runGolangCILint(executionPlan cmdrunner.ExecutionPlan) (codeclimate.SeverityMap, error) {
	result, err := cmdrunner.Run(context.TODO(), executionPlan)
	// Exit code 1 with a valid report represents lint findings.
	if err != nil && (!errors.Is(err, cmdrunner.ErrCmdExecutionFailed) || result.ReturnCode != 1) {
		return nil, withLinterDiagnostics(fmt.Errorf("golangci-lint execution: %w", err), result)
	}

	var lintEntries []codeclimate.Entry
	if err := json.NewDecoder(result.StandardOutput).Decode(&lintEntries); err != nil {
		return nil, withLinterDiagnostics(fmt.Errorf("golangci-lint decoding output (exit code %d): %w", result.ReturnCode, err), result)
	}

	return codeclimate.NewSeverityMap(lintEntries), nil
}

func withLinterDiagnostics(err error, result *cmdrunner.ExecutionResult) error {
	if stderr := strings.TrimSpace(result.ErrorOutput.String()); stderr != "" {
		return fmt.Errorf("%w: %s", err, stderr)
	}
	return err
}

func golangCILintArgs(modPath string, fix bool) []string {
	args := []string{"run", "--config", ".golangci.json", "--output.code-climate.path", "stdout"}
	if fix {
		args = append(args, "--fix")
	}

	return append(args, "--", filepath.Join(modPath, "..."))
}

func buildCustomGolangCILint(cwd string, env environment.Environment) error {
	// Overwriting the binary in place causes macOS to kill it with an invalid code signature
	if err := os.Remove(customGolangCILintPath(cwd)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing previous custom golangci-lint: %w", err)
	}

	executionPlan := cmdrunner.ExecutionPlan{
		Command:        "go",
		Args:           []string{"tool", "golangci-lint", "custom"},
		Path:           cwd,
		Env:            env.Slice(),
		SuppressErrors: true,
	}

	if result, err := cmdrunner.Run(context.TODO(), executionPlan); err != nil {
		return withLinterDiagnostics(fmt.Errorf("building custom golangci-lint: %w", err), result)
	}

	return nil
}

func customGolangCILintPath(cwd string) string {
	return filepath.Join(cwd, customGolangCILintDir, customGolangCILintName)
}
