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
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gofrs/uuid"
	"github.com/specterops/bloodhound/packages/go/slicesext"
	"github.com/specterops/bloodhound/packages/go/stbernard/cmdrunner"
	"github.com/specterops/bloodhound/packages/go/stbernard/environment"
	"golang.org/x/mod/modfile"
)

const (
	// CoverageManifest is the manifest filename
	CoverageManifest = "manifest.json"
	// CoverageExt is the file extension used by coverage files
	CoverageExt = ".coverage"
	// CombinedCoverage is the combined coverage report filename
	CombinedCoverage = "combined" + CoverageExt
)

var (
	ErrTotalCoverageNotFound = errors.New("total coverage not found")
)

var (
	// Default path to store Go coverage
	DefaultCoveragePath          = filepath.Join("tmp", "coverage")
	defaultIntegrationConfigPath = filepath.Join("local-harnesses", "integration.config.json")
)

// TestWorkspace runs all Go tests for a given workspace. Setting integration to true will run integration tests, otherwise we only run unit tests
func TestWorkspace(cwd string, modPath string, profileDir string, env environment.Environment, integration bool, tags string, goReporting bool) error {
	var (
		manifest = make(map[string]string, len(modPath))
		command  = "go"
		args     = []string{"test"}
	)

	if integration {
		if integrationConfigPath, ok := env["INTEGRATION_CONFIG_PATH"]; !ok || integrationConfigPath == "" {
			env["INTEGRATION_CONFIG_PATH"] = filepath.Join(cwd, defaultIntegrationConfigPath)
		} else if !filepath.IsAbs(integrationConfigPath) {
			env["INTEGRATION_CONFIG_PATH"] = filepath.Join(cwd, integrationConfigPath)
		}

		args = append(args, []string{"-tags", tags}...)
	}

	if goReporting {
		args = append(args, []string{"-json"}...)
	}

	modName, err := getModuleName(modPath)
	if err != nil {
		return err
	}

	fileUUID, err := uuid.NewV4()
	if err != nil {
		return fmt.Errorf("create uuid for coverfile: %w", err)
	}

	coverFile := filepath.Join(profileDir, fileUUID.String()+".coverage")
	manifest[modName] = coverFile
	testArgs := slicesext.Concat(args, []string{"-coverprofile", coverFile, "./..."})

	executionPlan := cmdrunner.ExecutionPlan{
		Command: command,
		Args:    testArgs,
		Path:    modPath,
		Env:     env.Slice(),
	}

	// A non-zero exit from go test (e.g. failing tests) still produces JSON output and a coverage profile,
	// so only bail out early if the command could not be executed at all.
	output, testErr := cmdrunner.Run(context.TODO(), executionPlan)
	if testErr != nil && !errors.Is(testErr, cmdrunner.ErrCmdExecutionFailed) {
		return fmt.Errorf("go test at %v: %w", modPath, testErr)
	}

	if goReporting {
		if err := os.WriteFile(filepath.Join(cwd, "go-test-results.json"), output.StandardOutput.Bytes(), 0644); err != nil {
			return fmt.Errorf("error writing test results: %w", err)
		}
	}

	if err := writeCoverageManifest(profileDir, manifest); err != nil {
		return err
	}

	if testErr != nil {
		return fmt.Errorf("go test at %v: %w", modPath, testErr)
	}

	return nil
}

func writeCoverageManifest(profileDir string, manifest map[string]string) error {
	if manifestFile, err := os.Create(filepath.Join(profileDir, CoverageManifest)); err != nil {
		return fmt.Errorf("create manifest file: %w", err)
	} else if marshaledManifest, err := json.Marshal(manifest); err != nil {
		manifestFile.Close()
		return fmt.Errorf("marshal manifest: %w", err)
	} else if _, err := manifestFile.Write(marshaledManifest); err != nil {
		manifestFile.Close()
		return fmt.Errorf("writing manifest to file: %w", err)
	} else if err := manifestFile.Close(); err != nil {
		return fmt.Errorf("closing manifest file: %w", err)
	} else {
		return nil
	}
}

var (
	combinedCoverageRegex = regexp.MustCompile(`total:\s+\(.*?\)\s+(\d+(?:.\d+)?%)`)
)

type Package struct {
	Path       string
	Function   string
	Percentage string
}

// GetCombinedCoverage takes a coverage file and returns a string representation of percentage of statements covered
func GetCombinedCoverage(coverFile string, env environment.Environment) (string, error) {
	var (
		args = []string{"tool", "cover", "-func", filepath.Base(coverFile)}
	)

	executionPlan := cmdrunner.ExecutionPlan{
		Command: "go",
		Args:    args,
		Path:    filepath.Dir(coverFile),
		Env:     env.Slice(),
	}
	if result, err := cmdrunner.Run(context.TODO(), executionPlan); err != nil {
		return "", fmt.Errorf("combined coverage: %w", err)
	} else {
		var Pkgs []Package
		matches := combinedCoverageRegex.FindStringSubmatch(result.StandardOutput.String())
		fileReader := bufio.NewReader(result.StandardOutput)
		fileScanner := bufio.NewScanner(fileReader)

		for fileScanner.Scan() {
			// Skip the total line - it's already captured by the regex
			if strings.HasPrefix(fileScanner.Text(), "total:") {
				continue
			}

			list := strings.Fields(fileScanner.Text())
			if len(list) < 3 {
				continue
			}
			Pkg := Package{
				Path:       list[0],
				Function:   list[1],
				Percentage: list[2],
			}
			Pkgs = append(Pkgs, Pkg)
		}

		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("get working directory: %w", err)
		}

		coverageDir := filepath.Join(cwd, "tmp", "coverage")
		file, err := os.Create(filepath.Join(coverageDir, "code_coverage.json"))
		if err != nil {
			return "", fmt.Errorf("error creating a file: %w", err)
		}

		defer file.Close()

		content, err := json.Marshal(Pkgs)
		if err != nil {
			return "", fmt.Errorf("marshal coverage data: %w", err)
		}
		// Capture Coverage for Golang Packages
		_, err = file.Write(content)
		if err != nil {
			return "", fmt.Errorf("error writing content error: %w", err)
		}
		slog.Info("Code coverage file created successfully")

		// This regex has only one capture group, so we expect the percentage to be in the capture group portion of the matches
		// There should be two matches since the first match result is the full string that was matched, and the second is the result of our capture group
		if len(matches) == 2 {
			return matches[1], nil
		}

		return "", ErrTotalCoverageNotFound
	}
}

func getModuleName(modPath string) (string, error) {
	if modFile, err := os.ReadFile(filepath.Join(modPath, "go.mod")); err != nil {
		return "", fmt.Errorf("reading go.mod file for %s: %w", modPath, err)
	} else {
		return modfile.ModulePath(modFile), nil
	}
}
