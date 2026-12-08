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

package golang_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/specterops/bloodhound/packages/go/stbernard/environment"
	"github.com/specterops/bloodhound/packages/go/stbernard/workspace/golang"
	"github.com/stretchr/testify/require"
)

func TestRunGoImportsPrunesOnlyNodeDependencies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the go tool fixture is a POSIX shell script")
	}

	root := t.TempDir()
	t.Chdir(root)
	for _, path := range []string{"new.go", "bhce/testdata/a file.go", "node_modules/vendor.go", "bhce/node_modules/vendor.go", ".hidden.go", "file.txt"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.Dir(path)), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(root, path), nil, 0o600))
	}
	logPath := filepath.Join(root, "goimports.log")
	require.NoError(t, os.WriteFile(filepath.Join(root, "go"), []byte("#!/bin/sh\nset -eu\nprintf '%s\\n' \"$@\" >> \"$GOIMPORTS_TEST_LOG\"\n"), 0o700))
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))

	require.NoError(t, golang.RunGoImports(environment.Environment{"GOIMPORTS_TEST_LOG": logPath}))
	log, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Equal(t, []string{"tool", "goimports", "-w", "--", "bhce/testdata/a file.go", "new.go"}, strings.Split(strings.TrimSpace(string(log)), "\n"))
}
