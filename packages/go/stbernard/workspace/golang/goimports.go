// Copyright 2025 Specter Ops, Inc.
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
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/specterops/bloodhound/packages/go/stbernard/cmdrunner"
	"github.com/specterops/bloodhound/packages/go/stbernard/environment"
)

// RunGoImports formats Go files under the current directory, excluding installed Node dependencies.
func RunGoImports(env environment.Environment) error {
	rootDir, err := os.Getwd()
	if err != nil {
		return err
	}

	var (
		filePaths []string
		errs      []error
	)
	err = filepath.WalkDir(rootDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			errs = append(errs, walkErr)
			return nil
		}
		if entry.IsDir() {
			if path != rootDir && entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
		} else if strings.HasSuffix(entry.Name(), ".go") && !strings.HasPrefix(entry.Name(), ".") {
			relativePath, err := filepath.Rel(rootDir, path)
			if err != nil {
				return err
			}
			filePaths = append(filePaths, relativePath)
		}
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}

	maxArgumentBytes := 128 * 1024
	if runtime.GOOS == "windows" {
		maxArgumentBytes = 16 * 1024
	}
	for len(filePaths) > 0 {
		batchSize := 1
		argumentBytes := len(filePaths[0]) + 1
		for batchSize < len(filePaths) && argumentBytes+len(filePaths[batchSize])+1 <= maxArgumentBytes {
			argumentBytes += len(filePaths[batchSize]) + 1
			batchSize++
		}
		executionPlan := cmdrunner.ExecutionPlan{
			Command: "go",
			Args:    append([]string{"tool", "goimports", "-w", "--"}, filePaths[:batchSize]...),
			Path:    rootDir,
			Env:     env.Slice(),
		}
		if _, err := cmdrunner.Run(context.TODO(), executionPlan); err != nil {
			errs = append(errs, err)
		}
		filePaths = filePaths[batchSize:]
	}

	return errors.Join(errs...)
}
