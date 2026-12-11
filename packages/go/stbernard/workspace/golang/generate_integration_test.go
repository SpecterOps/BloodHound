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

//go:build integration

package golang_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/specterops/bloodhound/packages/go/stbernard/environment"
	"github.com/specterops/bloodhound/packages/go/stbernard/workspace/golang"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceGenerateDrainsJobs(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		workers int
	}{
		{name: "one worker", workers: 1},
		{name: "multiple workers", workers: 2},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			previous := runtime.GOMAXPROCS(testCase.workers)
			t.Cleanup(func() { runtime.GOMAXPROCS(previous) })

			root := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/generation\n\ngo 1.25.0\n"), 0o600))
			for packageName, source := range map[string]string{
				"brokena":   "package brokena\n\n//go:generate go tool stbernard-fixture-missing-a\n",
				"brokenb":   "package brokenb\n\n//go:generate go tool stbernard-fixture-missing-b\n",
				"generated": "package generated\n\n//go:generate go fmt .\n\nvar value=1\n",
				"skipped":   "package skipped\n\nvar value=1\n",
			} {
				path := filepath.Join(root, packageName)
				require.NoError(t, os.Mkdir(path, 0o700))
				require.NoError(t, os.WriteFile(filepath.Join(path, "fixture.go"), []byte(source), 0o600))
			}

			env := environment.Environment{
				"PATH":        os.Getenv("PATH"),
				"GOCACHE":     t.TempDir(),
				"GOTOOLCHAIN": "local",
				"GOWORK":      "off",
			}
			err := golang.WorkspaceGenerate(root, env)
			var failures interface{ Unwrap() []error }
			require.ErrorAs(t, err, &failures)
			require.Len(t, failures.Unwrap(), 2)

			generated, err := os.ReadFile(filepath.Join(root, "generated", "fixture.go"))
			require.NoError(t, err)
			require.Contains(t, string(generated), "var value = 1")

			skipped, err := os.ReadFile(filepath.Join(root, "skipped", "fixture.go"))
			require.NoError(t, err)
			require.Contains(t, string(skipped), "var value=1")
		})
	}
}
