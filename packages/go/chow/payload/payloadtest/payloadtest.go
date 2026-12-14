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

// Package payloadtest loads collector payloads from a directory outside the repository so that
// benchmarks and parity tests can run against real data without that data ever being committed.
//
// Point BH_INGEST_PAYLOADS at a directory holding collector output. Every .json file, and every .json
// entry inside a .zip file, is loaded (recursively). Each payload is classified by collector and
// presented in two shapes:
//
//   - full: the file exactly as found on disk.
//   - production: the file re-chunked into the object counts collectors actually upload per file
//     (SharpHound 100, AzureHound 300, OpenGraph 1000), keeping the collector's key layout with the
//     bulk array first and its metadata last. Large sources are sampled evenly down to
//     BH_INGEST_PAYLOADS_MAX_FILES files per source (default 200, 0 means no limit).
//
// When BH_INGEST_PAYLOADS is unset, LoadCollectorPayloads skips the calling test or benchmark.
package payloadtest

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	// EnvDirectory names the directory of collector payloads. Tests and benchmarks skip when it is unset.
	EnvDirectory = "BH_INGEST_PAYLOADS"
	// EnvMaxFiles caps the number of production-shaped files taken from each source payload.
	EnvMaxFiles = "BH_INGEST_PAYLOADS_MAX_FILES"

	defaultMaxProductionFiles = 200
)

// Collector identifies which collector format a payload follows.
type Collector string

const (
	CollectorSharpHound Collector = "sharphound"
	CollectorAzureHound Collector = "azurehound"
	CollectorOpenGraph  Collector = "opengraph"
)

// ProductionObjectsPerFile is the number of objects each collector writes per uploaded file.
var ProductionObjectsPerFile = map[Collector]int{
	CollectorSharpHound: 100,
	CollectorAzureHound: 300,
	CollectorOpenGraph:  1000,
}

// Shape describes how a payload was derived from its source file.
type Shape string

const (
	ShapeFull       Shape = "full"
	ShapeProduction Shape = "production"
)

// File is a single payload ready to hand to ingest code.
type File struct {
	Name      string
	Collector Collector
	Shape     Shape
	Objects   int
	Content   []byte
}

// PayloadSet groups every file of one collector and shape.
type PayloadSet struct {
	Collector Collector
	Shape     Shape
	Files     []File
	Bytes     int64
	Objects   int
}

// Name returns a benchmark-friendly name such as "sharphound/production".
func (s PayloadSet) Name() string {
	return string(s.Collector) + "/" + string(s.Shape)
}

type sourcePayload struct {
	name    string
	content []byte
}

// originalLayout matches SharpHound and AzureHound files: {"data": [...], "meta": {...}}.
type originalLayout struct {
	Data []json.RawMessage `json:"data"`
	Meta json.RawMessage   `json:"meta"`
}

// openGraphLayout matches OpenGraph files: {"graph": {"nodes": [...], "edges": [...]}, "metadata": {...}}.
type openGraphLayout struct {
	Graph struct {
		Nodes []json.RawMessage `json:"nodes"`
		Edges []json.RawMessage `json:"edges"`
	} `json:"graph"`
	Metadata json.RawMessage `json:"metadata"`
}

var (
	loadOnce   sync.Once
	loadedSets []PayloadSet
	loadErr    error
)

// LoadCollectorPayloads returns every payload set, sorted by collector then shape. The directory is read once per process.
// It skips tb when BH_INGEST_PAYLOADS is unset and fails tb when the directory cannot be read.
func LoadCollectorPayloads(tb testing.TB) []PayloadSet {
	tb.Helper()

	directory := os.Getenv(EnvDirectory)
	if directory == "" {
		tb.Skipf("%s is not set; skipping collector payload test", EnvDirectory)
	}

	loadOnce.Do(func() {
		loadedSets, loadErr = loadDirectory(directory)
	})

	if loadErr != nil {
		tb.Fatalf("loading collector payloads from %s: %v", directory, loadErr)
	}

	if len(loadedSets) == 0 {
		tb.Skipf("no .json payloads found under %s", directory)
	}

	return loadedSets
}

func loadDirectory(directory string) ([]PayloadSet, error) {
	var (
		maxProductionFiles = defaultMaxProductionFiles
		setsByKey          = map[string]*PayloadSet{}
	)

	if rawMax := os.Getenv(EnvMaxFiles); rawMax != "" {
		if parsedMax, err := strconv.Atoi(rawMax); err != nil || parsedMax < 0 {
			return nil, fmt.Errorf("%s must be a non-negative integer, got %q", EnvMaxFiles, rawMax)
		} else {
			maxProductionFiles = parsedMax
		}
	}

	sources, err := readSources(directory)
	if err != nil {
		return nil, err
	}

	for _, source := range sources {
		files, err := deriveFiles(source, maxProductionFiles)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", source.name, err)
		}

		for _, file := range files {
			key := string(file.Collector) + "/" + string(file.Shape)
			set, found := setsByKey[key]
			if !found {
				set = &PayloadSet{Collector: file.Collector, Shape: file.Shape}
				setsByKey[key] = set
			}

			set.Files = append(set.Files, file)
			set.Bytes += int64(len(file.Content))
			set.Objects += file.Objects
		}
	}

	sets := make([]PayloadSet, 0, len(setsByKey))
	for _, set := range setsByKey {
		sets = append(sets, *set)
	}

	sort.Slice(sets, func(left, right int) bool {
		return sets[left].Name() < sets[right].Name()
	})

	return sets, nil
}

func readSources(directory string) ([]sourcePayload, error) {
	var sources []sourcePayload

	walkErr := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		name := entry.Name()
		if entry.IsDir() {
			if path != directory && (strings.HasPrefix(name, ".") || name == "__MACOSX") {
				return filepath.SkipDir
			}
			return nil
		}

		relativeName, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}

		switch strings.ToLower(filepath.Ext(name)) {
		case ".json":
			if strings.HasPrefix(name, ".") {
				return nil
			}

			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}

			sources = append(sources, sourcePayload{name: relativeName, content: content})
		case ".zip":
			zipSources, err := readZip(path, relativeName)
			if err != nil {
				return err
			}

			sources = append(sources, zipSources...)
		}

		return nil
	})

	sort.Slice(sources, func(left, right int) bool {
		return sources[left].name < sources[right].name
	})

	return sources, walkErr
}

func readZip(path, relativeName string) ([]sourcePayload, error) {
	var sources []sourcePayload

	archive, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer archive.Close()

	for _, entry := range archive.File {
		baseName := filepath.Base(entry.Name)
		if entry.FileInfo().IsDir() || strings.HasPrefix(baseName, ".") || strings.HasPrefix(entry.Name, "__MACOSX") || !strings.EqualFold(filepath.Ext(baseName), ".json") {
			continue
		}

		entryReader, err := entry.Open()
		if err != nil {
			return nil, fmt.Errorf("%s!%s: %w", relativeName, entry.Name, err)
		}

		content, err := io.ReadAll(entryReader)
		entryReader.Close()
		if err != nil {
			return nil, fmt.Errorf("%s!%s: %w", relativeName, entry.Name, err)
		}

		sources = append(sources, sourcePayload{name: relativeName + "!" + entry.Name, content: content})
	}

	return sources, nil
}

func deriveFiles(source sourcePayload, maxProductionFiles int) ([]File, error) {
	var topLevel map[string]json.RawMessage

	if err := json.Unmarshal(source.content, &topLevel); err != nil {
		return nil, fmt.Errorf("decoding top level object: %w", err)
	}

	if _, isOpenGraph := topLevel["graph"]; isOpenGraph {
		return deriveOpenGraphFiles(source, maxProductionFiles)
	} else if _, isOriginal := topLevel["data"]; isOriginal {
		return deriveOriginalFiles(source, maxProductionFiles)
	}

	return nil, errors.New("unrecognized payload: expected a top level \"data\" or \"graph\" key")
}

func deriveOriginalFiles(source sourcePayload, maxProductionFiles int) ([]File, error) {
	var (
		layout    originalLayout
		meta      map[string]json.RawMessage
		metaType  string
		collector = CollectorSharpHound
	)

	if err := json.Unmarshal(source.content, &layout); err != nil {
		return nil, err
	} else if err := json.Unmarshal(layout.Meta, &meta); err != nil {
		return nil, fmt.Errorf("decoding meta: %w", err)
	}

	if err := json.Unmarshal(meta["type"], &metaType); err == nil && metaType == "azure" {
		collector = CollectorAzureHound
	}

	files := []File{{
		Name:      source.name,
		Collector: collector,
		Shape:     ShapeFull,
		Objects:   len(layout.Data),
		Content:   source.content,
	}}

	for _, window := range sampleWindows(len(layout.Data), ProductionObjectsPerFile[collector], maxProductionFiles) {
		var (
			items  = layout.Data[window.start:window.end]
			buffer bytes.Buffer
		)

		chunkMeta, err := metaWithCount(meta, "count", len(items))
		if err != nil {
			return nil, err
		}

		buffer.WriteString(`{"data":[`)
		writeJoined(&buffer, items)
		buffer.WriteString(`],"meta":`)
		buffer.Write(chunkMeta)
		buffer.WriteString("}\n")

		files = append(files, File{
			Name:      fmt.Sprintf("%s#%06d", source.name, window.start),
			Collector: collector,
			Shape:     ShapeProduction,
			Objects:   len(items),
			Content:   buffer.Bytes(),
		})
	}

	return files, nil
}

// deriveOpenGraphFiles treats nodes followed by edges as one stream of objects and cuts it into
// production-sized windows; a window that spans the boundary carries both nodes and edges.
func deriveOpenGraphFiles(source sourcePayload, maxProductionFiles int) ([]File, error) {
	var layout openGraphLayout

	if err := json.Unmarshal(source.content, &layout); err != nil {
		return nil, err
	}

	var (
		nodeCount    = len(layout.Graph.Nodes)
		totalObjects = nodeCount + len(layout.Graph.Edges)
		files        = []File{{
			Name:      source.name,
			Collector: CollectorOpenGraph,
			Shape:     ShapeFull,
			Objects:   totalObjects,
			Content:   source.content,
		}}
	)

	for _, window := range sampleWindows(totalObjects, ProductionObjectsPerFile[CollectorOpenGraph], maxProductionFiles) {
		var (
			nodes  = layout.Graph.Nodes[min(window.start, nodeCount):min(window.end, nodeCount)]
			edges  = layout.Graph.Edges[max(window.start-nodeCount, 0):max(window.end-nodeCount, 0)]
			buffer bytes.Buffer
		)

		buffer.WriteString(`{"graph":{`)
		if len(nodes) > 0 {
			buffer.WriteString(`"nodes":[`)
			writeJoined(&buffer, nodes)
			buffer.WriteString(`]`)
		}
		if len(edges) > 0 {
			if len(nodes) > 0 {
				buffer.WriteByte(',')
			}
			buffer.WriteString(`"edges":[`)
			writeJoined(&buffer, edges)
			buffer.WriteString(`]`)
		}
		buffer.WriteString(`}`)

		if len(layout.Metadata) > 0 {
			buffer.WriteString(`,"metadata":`)
			buffer.Write(layout.Metadata)
		}
		buffer.WriteString("}\n")

		files = append(files, File{
			Name:      fmt.Sprintf("%s#%06d", source.name, window.start),
			Collector: CollectorOpenGraph,
			Shape:     ShapeProduction,
			Objects:   len(nodes) + len(edges),
			Content:   buffer.Bytes(),
		})
	}

	return files, nil
}

type objectWindow struct {
	start int
	end   int
}

// sampleWindows cuts [0, total) into windows of size objectsPerFile, then keeps at most maxFiles of
// them, spaced evenly so a sample covers the whole source rather than only its beginning.
func sampleWindows(total, objectsPerFile, maxFiles int) []objectWindow {
	var (
		windowCount = (total + objectsPerFile - 1) / objectsPerFile
		keep        = windowCount
		windows     []objectWindow
	)

	if maxFiles > 0 && keep > maxFiles {
		keep = maxFiles
	}

	for sampleIndex := 0; sampleIndex < keep; sampleIndex++ {
		windowIndex := sampleIndex * windowCount / keep
		start := windowIndex * objectsPerFile
		windows = append(windows, objectWindow{start: start, end: min(start+objectsPerFile, total)})
	}

	return windows
}

func writeJoined(buffer *bytes.Buffer, items []json.RawMessage) {
	for index, item := range items {
		if index > 0 {
			buffer.WriteByte(',')
		}
		buffer.Write(item)
	}
}

func metaWithCount(meta map[string]json.RawMessage, key string, count int) ([]byte, error) {
	chunkMeta := make(map[string]json.RawMessage, len(meta))
	for metaKey, value := range meta {
		chunkMeta[metaKey] = value
	}

	if _, found := chunkMeta[key]; found {
		chunkMeta[key] = json.RawMessage(strconv.Itoa(count))
	}

	return json.Marshal(chunkMeta)
}
