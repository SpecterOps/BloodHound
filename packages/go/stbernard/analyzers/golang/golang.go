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
	"path/filepath"
	"strings"

	"github.com/specterops/bloodhound/packages/go/stbernard/analyzers/codeclimate"
	"github.com/specterops/bloodhound/packages/go/stbernard/cmdrunner"
	"github.com/specterops/bloodhound/packages/go/stbernard/environment"
)

// Run golangci-lint for all module paths passed to it
//
// This is a single runner that accepts the paths for all passed modules, rather than separate runs for each path
func Run(cwd string, modPath string, env environment.Environment, fix bool) (codeclimate.SeverityMap, error) {
	var lintEntries []codeclimate.Entry

	// The Go tool cache rebuilds the custom linter when its build inputs change.
	executionPlan := cmdrunner.ExecutionPlan{
		Command:        "go",
		Args:           append([]string{"tool", "bloodhound-golangci-lint"}, golangCILintArgs(modPath, fix)...),
		Path:           cwd,
		Env:            env.Slice(),
		SuppressErrors: true,
	}

	result, runError := cmdrunner.Run(context.TODO(), executionPlan)
	if runError != nil {
		if stderr := strings.TrimSpace(result.ErrorOutput.String()); stderr != "" {
			runError = fmt.Errorf("%w: %s", runError, stderr)
		}

		// Exit code 1 with a valid report represents lint findings.
		if !errors.Is(runError, cmdrunner.ErrCmdExecutionFailed) || result.ReturnCode != 1 {
			return nil, fmt.Errorf("golangci-lint execution: %w", runError)
		}
	}

	if decodeError := json.NewDecoder(result.StandardOutput).Decode(&lintEntries); decodeError != nil {
		if runError != nil {
			return nil, fmt.Errorf("golangci-lint execution: %w", runError)
		}
		return nil, fmt.Errorf("golangci-lint decoding output: %w", decodeError)
	}

	return codeclimate.NewSeverityMap(lintEntries), nil
}

func golangCILintArgs(modPath string, fix bool) []string {
	args := []string{"run", "--config", ".golangci.json", "--output.code-climate.path", "stdout"}
	if fix {
		args = append(args, "--fix")
	}

	return append(args, "--", filepath.Join(modPath, "..."))
}
