// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
package payloadtest

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func originalPayload(objectCount int, metaType string) string {
	var objects []string

	for index := 0; index < objectCount; index++ {
		objects = append(objects, fmt.Sprintf(`{"ObjectIdentifier":"S-1-5-21-%d"}`, index))
	}

	return fmt.Sprintf("{\n  \"data\": [%s],\n  \"meta\": {\"type\": %q, \"count\": %d, \"version\": 6}\n}", strings.Join(objects, ","), metaType, objectCount)
}

func openGraphPayload(nodeCount, edgeCount int) string {
	var (
		nodes []string
		edges []string
	)

	for index := 0; index < nodeCount; index++ {
		nodes = append(nodes, fmt.Sprintf(`{"id":"n%d","kinds":["Base"]}`, index))
	}

	for index := 0; index < edgeCount; index++ {
		edges = append(edges, fmt.Sprintf(`{"start":{"value":"n0"},"end":{"value":"n%d"},"kind":"Edge"}`, index))
	}

	return fmt.Sprintf(`{"graph":{"nodes":[%s],"edges":[%s]},"metadata":{"source_kind":"Test"}}`, strings.Join(nodes, ","), strings.Join(edges, ","))
}

func writeZip(t *testing.T, path, entryName, content string) {
	t.Helper()

	output, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()

	archive := zip.NewWriter(output)
	if entry, err := archive.Create(entryName); err != nil {
		t.Fatal(err)
	} else if _, err := entry.Write([]byte(content)); err != nil {
		t.Fatal(err)
	} else if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
}

func setByName(t *testing.T, sets []PayloadSet, name string) PayloadSet {
	t.Helper()

	for _, set := range sets {
		if set.Name() == name {
			return set
		}
	}

	t.Fatalf("set %s not found", name)
	return PayloadSet{}
}

func TestLoadDirectory(t *testing.T) {
	var directory = t.TempDir()

	// Zero removes the file cap, so a cap configured in the environment cannot change the expected file counts.
	// Setenv rules out t.Parallel for this test; its subtests only read the loaded sets and run in parallel.
	t.Setenv(EnvMaxFiles, "0")

	if err := os.WriteFile(filepath.Join(directory, "users.json"), []byte(originalPayload(250, "users")), 0o600); err != nil {
		t.Fatal(err)
	} else if err := os.WriteFile(filepath.Join(directory, ".DS_Store"), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	writeZip(t, filepath.Join(directory, "azure.zip"), "azurehound.json", originalPayload(301, "azure"))
	writeZip(t, filepath.Join(directory, "opengraph.zip"), "opengraph.json", openGraphPayload(1500, 700))

	sets, err := loadDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}

	if len(sets) != 6 {
		t.Fatalf("expected 6 sets, got %d", len(sets))
	}

	t.Run("SharpHound files are cut into 100 object chunks with meta count rewritten", func(t *testing.T) {
		t.Parallel()

		var (
			production = setByName(t, sets, "sharphound/production")
			full       = setByName(t, sets, "sharphound/full")
		)

		if len(full.Files) != 1 || full.Objects != 250 {
			t.Fatalf("unexpected full set: %d files, %d objects", len(full.Files), full.Objects)
		}

		if len(production.Files) != 3 || production.Objects != 250 {
			t.Fatalf("unexpected production set: %d files, %d objects", len(production.Files), production.Objects)
		}

		for _, file := range production.Files {
			var (
				decoded originalLayout
				meta    struct {
					Count int `json:"count"`
				}
			)

			if err := json.Unmarshal(file.Content, &decoded); err != nil {
				t.Fatalf("%s: %v", file.Name, err)
			} else if err := json.Unmarshal(decoded.Meta, &meta); err != nil {
				t.Fatalf("%s: %v", file.Name, err)
			} else if meta.Count != file.Objects || len(decoded.Data) != file.Objects {
				t.Fatalf("%s: meta count %d, data length %d, objects %d", file.Name, meta.Count, len(decoded.Data), file.Objects)
			} else if !strings.HasPrefix(string(file.Content), `{"data":`) {
				t.Fatalf("%s: data must stay the first key", file.Name)
			}
		}
	})

	t.Run("AzureHound files are detected from meta type and cut into 300 object chunks", func(t *testing.T) {
		t.Parallel()

		production := setByName(t, sets, "azurehound/production")

		if len(production.Files) != 2 || production.Files[1].Objects != 1 {
			t.Fatalf("unexpected production set: %+v", production.Files)
		}
	})

	t.Run("OpenGraph chunks split across the node and edge boundary", func(t *testing.T) {
		t.Parallel()

		var (
			production  = setByName(t, sets, "opengraph/production")
			nodesSeen   = 0
			edgesSeen   = 0
			mixedChunks = 0
		)

		if len(production.Files) != 3 {
			t.Fatalf("expected 3 production files, got %d", len(production.Files))
		}

		for _, file := range production.Files {
			var decoded openGraphLayout

			if err := json.Unmarshal(file.Content, &decoded); err != nil {
				t.Fatalf("%s: %v", file.Name, err)
			} else if string(decoded.Metadata) != `{"source_kind":"Test"}` {
				t.Fatalf("%s: metadata not preserved: %s", file.Name, decoded.Metadata)
			}

			nodesSeen += len(decoded.Graph.Nodes)
			edgesSeen += len(decoded.Graph.Edges)

			if len(decoded.Graph.Nodes) > 0 && len(decoded.Graph.Edges) > 0 {
				mixedChunks++
			}
		}

		if nodesSeen != 1500 || edgesSeen != 700 || mixedChunks != 1 {
			t.Fatalf("nodes %d, edges %d, mixed chunks %d", nodesSeen, edgesSeen, mixedChunks)
		}
	})
}

func TestSampleWindows(t *testing.T) {
	t.Parallel()

	t.Run("keeps every window when under the cap", func(t *testing.T) {
		t.Parallel()

		windows := sampleWindows(1050, 100, 200)

		if len(windows) != 11 || windows[10] != (objectWindow{start: 1000, end: 1050}) {
			t.Fatalf("unexpected windows: %+v", windows)
		}
	})

	t.Run("samples evenly across the source when over the cap", func(t *testing.T) {
		t.Parallel()

		windows := sampleWindows(100_000, 100, 4)

		expected := []objectWindow{{0, 100}, {25_000, 25_100}, {50_000, 50_100}, {75_000, 75_100}}
		for index, window := range windows {
			if window != expected[index] {
				t.Fatalf("window %d: expected %+v, got %+v", index, expected[index], window)
			}
		}
	})

	t.Run("zero cap means no limit", func(t *testing.T) {
		t.Parallel()

		if windows := sampleWindows(1000, 100, 0); len(windows) != 10 {
			t.Fatalf("expected 10 windows, got %d", len(windows))
		}
	})
}
