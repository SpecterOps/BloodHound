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

package redoc

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/specterops/bloodhound/packages/go/stbernard/cmdrunner"
	"github.com/specterops/bloodhound/packages/go/stbernard/environment"
	"gopkg.in/yaml.v3"
)

const redoclyCLI = "@redocly/cli@1.18.1"

func GenerateOpenAPIDoc(projectPath string, submodules []string, env environment.Environment) error {

	// Either we are in the `bhce` submodule or we must find it
	var basePath = projectPath
	for _, submodule := range submodules {
		if filepath.Base(submodule) == "bhce" {
			basePath = submodule
			break
		}
	}

	var (
		openAPIDir       = filepath.Join(basePath, "packages", "go", "openapi")
		inputPath        = filepath.Join(openAPIDir, "src", "openapi.yaml")
		outputPath       = filepath.Join(openAPIDir, "doc", "openapi.json")
		stampPath        = env[environment.OpenAPIBundleStampVarName]
		inputFingerprint string
	)

	if stampPath != "" {
		inputFingerprint = bundleInputFingerprint(openAPIDir)
		if stamp, err := os.ReadFile(stampPath); err == nil && len(stamp) > 0 && inputFingerprint != "" {
			if string(stamp) == bundleStamp(inputFingerprint, outputPath) {
				slog.Info("Reusing OpenAPI bundle from this run", slog.String("path", outputPath))
				return nil
			}
		}
	}

	executionPlan := cmdrunner.ExecutionPlan{
		Command: "npx",
		Args:    []string{redoclyCLI, "bundle", inputPath, "--output", outputPath},
		Path:    openAPIDir,
		Env:     env.Slice(),
	}
	if _, err := cmdrunner.Run(context.TODO(), executionPlan); err != nil {
		return fmt.Errorf("generate openapi docs: %w", err)
	}

	if inputFingerprint != "" && inputFingerprint == bundleInputFingerprint(openAPIDir) {
		if stamp := bundleStamp(inputFingerprint, outputPath); stamp != "" {
			if err := os.WriteFile(stampPath, []byte(stamp), 0o600); err != nil {
				slog.Debug("Could not record OpenAPI bundle for this run", slog.Any("error", err))
			}
		}
	}

	return nil
}

func bundleStamp(inputFingerprint string, outputPath string) string {
	output, err := os.ReadFile(outputPath)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("Could not read OpenAPI output for bundle reuse",
				slog.String("path", outputPath),
				slog.Any("error", err),
			)
		}
		return ""
	}
	return fmt.Sprintf("%s %x", inputFingerprint, sha256.Sum256(output))
}

// Reuse is limited to bundles whose inputs are local to the source directory.
func bundleInputFingerprint(openAPIDir string) string {
	for _, name := range []string{"redocly.yaml", "redocly.yml", ".redocly.yaml", ".redocly.yml", ".redocly.lint-ignore.yaml"} {
		if _, err := os.Lstat(filepath.Join(openAPIDir, name)); !errors.Is(err, fs.ErrNotExist) {
			return ""
		}
	}

	hash := sha256.New()
	sourceDir := filepath.Join(openAPIDir, "src")
	fmt.Fprintf(hash, "%q %q\n", redoclyCLI, sourceDir)
	err := filepath.WalkDir(sourceDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("could not access %s: %w", path, walkErr)
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			// A reference may follow a symlink to a file outside the source tree.
			return fmt.Errorf("cannot track non-regular OpenAPI bundle input %s", path)
		}
		extension := filepath.Ext(path)
		isStructuredDocument := extension == ".yaml" || extension == ".yml" || extension == ".json"
		// References can also include assets such as Markdown descriptions.
		contents, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading OpenAPI bundle input %s: %w", path, err)
		}
		if isStructuredDocument {
			var document yaml.Node
			if err := yaml.Unmarshal(contents, &document); err != nil {
				return fmt.Errorf("parsing OpenAPI bundle input %s: %w", path, err)
			}
			if !hasLocalReferences(&document, sourceDir, filepath.Dir(path)) {
				return fmt.Errorf("cannot verify local references in %s", path)
			}
		}
		fmt.Fprintf(hash, "%q %x\n", path, sha256.Sum256(contents))
		return nil
	})
	if err != nil {
		slog.Debug("Could not fingerprint OpenAPI bundle inputs", slog.Any("error", err))
		return ""
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func hasLocalReferences(node *yaml.Node, sourceDir, fileDir string) bool {
	if node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if key.Kind != yaml.ScalarNode {
				// Redocly can resolve an alias key to $ref.
				return false
			}
			switch key.Value {
			case "$ref", "$dynamicRef", "$recursiveRef", "externalValue":
				if !isLocalReference(value, sourceDir, fileDir) {
					return false
				}
			case "mapping":
				// Redocly also resolves discriminator mapping values as references.
				switch value.Kind {
				case yaml.MappingNode:
					for i := 1; i < len(value.Content); i += 2 {
						if !isLocalReference(value.Content[i], sourceDir, fileDir) {
							return false
						}
					}
				case yaml.AliasNode:
					return false
				}
			}
		}
	}
	for _, child := range node.Content {
		if !hasLocalReferences(child, sourceDir, fileDir) {
			return false
		}
	}
	return true
}

func isLocalReference(node *yaml.Node, sourceDir, fileDir string) bool {
	if node.Kind != yaml.ScalarNode {
		return false
	}
	path, _, _ := strings.Cut(node.Value, "#")
	if filepath.IsAbs(path) || strings.ContainsAny(path, `:\`) {
		return false
	}
	relativePath, err := filepath.Rel(sourceDir, filepath.Join(fileDir, path))
	return err == nil && filepath.IsLocal(relativePath)
}
