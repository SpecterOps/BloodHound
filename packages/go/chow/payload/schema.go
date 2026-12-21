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
package payload

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed jsonschema
var schemaFiles embed.FS

type Schema struct {
	NodeSchema *jsonschema.Schema
	EdgeSchema *jsonschema.Schema
	MetaSchema *jsonschema.Schema

	// embeddedNodeSchema and embeddedEdgeSchema are set only by LoadSchema, to the schemas it compiled from the embedded
	// node.json and edge.json. The native OpenGraph rules mirror those files, so they run only while NodeSchema and
	// EdgeSchema still hold those exact schemas. A Schema built any other way, or one whose NodeSchema or EdgeSchema was
	// replaced, validates those OpenGraph items against its own JSON Schemas.
	embeddedNodeSchema *jsonschema.Schema
	embeddedEdgeSchema *jsonschema.Schema
}

// openGraphNodeRule returns the native rule for OpenGraph nodes, or nil when NodeSchema is not the embedded node.json
// that the rule mirrors.
func (s Schema) openGraphNodeRule() openGraphItemRule {
	if s.NodeSchema == nil || s.NodeSchema != s.embeddedNodeSchema {
		return nil
	}

	return acceptsOpenGraphNode
}

// openGraphEdgeRule returns the native rule for OpenGraph edges, or nil when EdgeSchema is not the embedded edge.json
// that the rule mirrors.
func (s Schema) openGraphEdgeRule() openGraphItemRule {
	if s.EdgeSchema == nil || s.EdgeSchema != s.embeddedEdgeSchema {
		return nil
	}

	return acceptsOpenGraphEdge
}

func LoadSchema() (Schema, error) {
	var schema Schema
	if nodeSchema, err := loadSchema("node.json"); err != nil {
		return schema, err
	} else if edgeSchema, err := loadSchema("edge.json"); err != nil {
		return schema, err
	} else if metaSchema, err := loadSchema("metadata.json"); err != nil {
		return schema, err
	} else {
		schema.NodeSchema = nodeSchema
		schema.EdgeSchema = edgeSchema
		schema.MetaSchema = metaSchema
		schema.embeddedNodeSchema = nodeSchema
		schema.embeddedEdgeSchema = edgeSchema
		return schema, nil
	}
}

func loadSchema(filename string) (*jsonschema.Schema, error) {
	return loadSchemaFromFS(schemaFiles, filename)
}

func loadSchemaFromFS(schemaFS fs.FS, filename string) (*jsonschema.Schema, error) {
	var (
		schemaDir = "jsonschema"
		compiler  = jsonschema.NewCompiler()
	)

	// Read the raw JSON schema file from embed.FS
	path := fmt.Sprintf("%s/%s", schemaDir, filename)
	if data, err := fs.ReadFile(schemaFS, path); err != nil {
		return nil, fmt.Errorf("failed to read schema %q: %w", path, err)
	} else if document, err := jsonschema.UnmarshalJSON(bytes.NewReader(data)); err != nil {
		return nil, fmt.Errorf("failed to unmarshal schema %q: %w", path, err)
	} else if err := compiler.AddResource(filename, document); err != nil {
		return nil, fmt.Errorf("failed to add resource for schema %q: %w", filename, err)
	} else if schema, err := compiler.Compile(filename); err != nil {
		return nil, fmt.Errorf("failed to compile schema %q: %w", filename, err)
	} else {
		return schema, nil
	}

}
