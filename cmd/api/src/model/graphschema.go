// Copyright 2023 Specter Ops, Inc.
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

package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/dawgs/graph"
)

var (
	ErrGraphExtensionBuiltIn = errors.New("cannot modify a built-in graph extension")
	ErrGraphDBRefreshKinds   = errors.New("error refreshing graph db kinds")

	ErrDuplicateGraphSchemaExtensionName         = errors.New("duplicate graph schema extension name")
	ErrDuplicateGraphSchemaExtensionNamespace    = errors.New("duplicate graph schema extension namespace")
	ErrDuplicateSchemaNodeKindName               = errors.New("duplicate schema node kind name")
	ErrDuplicateGraphSchemaExtensionPropertyName = errors.New("duplicate graph schema extension property name")
	ErrDuplicateSchemaRelationshipKindName       = errors.New("duplicate schema relationship kind name")
	ErrDuplicateSchemaEnvironment                = errors.New("duplicate schema environment")
	ErrDuplicateSchemaFindingName                = errors.New("duplicate schema finding name")
	ErrDuplicatePrincipalKind                    = errors.New("duplicate principal kind")

	// entity panel db errors
	ErrKindInfoKindNotFound = errors.New("kind info references a kind that does not exist")

	// entity panel duplicate errors, enforced by uniqueness constraints in the database
	ErrKindInfoDuplicatePosition = errors.New("kind info position already in use for this kind")
	ErrKindInfoDuplicateInfoKey  = errors.New("kind info key already in use for this kind")
)

// reservedGraphKindNamespaces lists namespaces that cannot be used in custom
// graph extensions or ingest payloads. These are owned by internal subsystems
// (e.g., "tag" is reserved for asset tagging). Comparisons are case-insensitive.
var reservedGraphKindNamespaces = []string{"tag"}

// MatchReservedGraphKindNamespace reports whether a kind either exactly
// matches a reserved namespace or uses one as its "namespace_" prefix. The
// matched namespace is returned (in its canonical lowercase form) for use in
// error messages. Comparisons are case-insensitive.
func MatchReservedGraphKindNamespace(candidate string) (string, bool) {
	for _, reserved := range reservedGraphKindNamespaces {
		if strings.EqualFold(candidate, reserved) {
			return reserved, true
		}
		if len(candidate) > len(reserved) && candidate[len(reserved)] == '_' && strings.EqualFold(candidate[:len(reserved)], reserved) {
			return reserved, true
		}
	}
	return "", false
}

// ReservedKindError indicates that a node or edge kind uses a namespace that
// is reserved for internal use. Callers can render it as a string via Error()
// or type-assert to inspect the offending kind and namespace.
type ReservedKindError struct {
	KindName  string
	Namespace string
}

func (s *ReservedKindError) Error() string {
	return fmt.Sprintf("kind '%s' uses reserved namespace '%s'", s.KindName, s.Namespace)
}

type GraphSchemaExtensions []GraphSchemaExtension

type GraphSchemaExtension struct {
	Serial

	Name        string
	DisplayName string
	Version     string
	IsBuiltin   bool
	Namespace   string
}

func (GraphSchemaExtension) TableName() string {
	return "schema_extensions"
}

func (s GraphSchemaExtension) AuditData() AuditData {
	return AuditData{
		"id":           s.ID,
		"name":         s.Name,
		"display_name": s.DisplayName,
		"version":      s.Version,
		"is_builtin":   s.IsBuiltin,
		"namespace":    s.Namespace,
	}
}

// GraphSchemaNodeKinds - slice of node kinds
type GraphSchemaNodeKinds []GraphSchemaNodeKind

// GraphSchemaNodeKind - represents a node kind for an extension
type GraphSchemaNodeKind struct {
	Serial
	KindId            int32 // DAWGS kind table ID
	Name              string
	SchemaExtensionId int32  // indicates which extension this node kind belongs to
	DisplayName       string // can be different from name but usually isn't other than Base/Entity
	Description       string // human-readable description of the node kind
	IsDisplayKind     bool   // indicates if this kind should supersede others and be displayed
	Icon              string // font-awesome icon for the registered node kind
	IconColor         string // icon hex color
}

func (s GraphSchemaNodeKind) ToKind() graph.Kind {
	return graph.StringKind(s.Name)
}

// TableName - Retrieve table name
func (GraphSchemaNodeKind) TableName() string {
	return "schema_node_kinds"
}

// GraphSchemaProperties - slice of graph schema properties.
type GraphSchemaProperties []GraphSchemaProperty

// GraphSchemaProperty - represents a property that an relationship or node kind can have. Grouped by schema extension.
type GraphSchemaProperty struct {
	Serial

	SchemaExtensionId int32
	Name              string
	DisplayName       string
	DataType          string
	Description       string
}

func (GraphSchemaProperty) TableName() string {
	return "schema_properties"
}

// GraphSchemaRelationshipKinds - slice of model.GraphSchemaRelationshipKind
type GraphSchemaRelationshipKinds []GraphSchemaRelationshipKind

// GraphSchemaRelationshipKind - represents an relationship kind for an extension
type GraphSchemaRelationshipKind struct {
	Serial
	SchemaExtensionId int32 // indicates which extension this relationship kind belongs to
	KindId            int32
	Name              string
	Description       string
	IsTraversable     bool // indicates whether the relationship-kind is a traversable path
}

func (s GraphSchemaRelationshipKind) ToKind() graph.Kind {
	return graph.StringKind(s.Name)
}

func (GraphSchemaRelationshipKind) TableName() string {
	return "schema_relationship_kinds"
}

type SchemaEnvironment struct {
	Serial
	SchemaExtensionId          int32
	SchemaExtensionDisplayName string
	EnvironmentKindId          int32
	EnvironmentKindName        string
	EnvironmentKindDisplayName string
	SourceKindId               int32
}

type EnvironmentKindsToEnvironment map[string]SchemaEnvironment

func (SchemaEnvironment) TableName() string {
	return "schema_environments"
}

type SchemaFindingType int

const (
	SchemaFindingTypeRelationship SchemaFindingType = 1
	SchemaFindingTypeList         SchemaFindingType = 2
)

func (s SchemaFindingType) String() string {
	switch s {
	case SchemaFindingTypeRelationship:
		return "relationship"
	case SchemaFindingTypeList:
		return "list"
	default:
		return "invalid enumeration case: " + strconv.Itoa(int(s))
	}
}

// SchemaFinding represents an individual finding (e.g., T0WriteOwner, T0ADCSESC1, T0DCSync)
type SchemaFinding struct {
	ID                int32
	Type              SchemaFindingType
	SchemaExtensionId int32
	// EnvironmentId stores the environment kind ID (DAWGs `kind` table)
	EnvironmentId int32
	KindId        int32
	Name          string
	DisplayName   string
	// PZ Variant Display Title
	PZDisplayName null.String
	CreatedAt     time.Time

	// This is the kind that the finding is associated with based on the kind_id, it is enriched by db getters
	Kind graph.Kind `gorm:"-"`
	// This is the subtypes a finding is associated with, it is enriched by the db getters
	Subtypes []string `gorm:"-"`
	// This is the extension a finding is associated with, it is enriched by the db getters
	Extension GraphSchemaExtension `gorm:"-"`
}

func (s SchemaFinding) GetType() SchemaFindingType {
	return s.Type
}

func (s SchemaFinding) IsType(findingType SchemaFindingType) bool {
	return s.Type == findingType
}

func (s SchemaFinding) String() string {
	return s.Name
}

func (s SchemaFinding) FindingKind() graph.Kind {
	return s.Kind
}

func (s SchemaFinding) GetDisplayName() string {
	return s.DisplayName
}

func (s SchemaFinding) GetPZDisplayName() string {
	return s.PZDisplayName.String
}

func (s SchemaFinding) GetExtensionName() string {
	return s.Extension.Name
}

func (s SchemaFinding) GetSubtypes() []string {
	return s.Subtypes
}

func (s SchemaFinding) Is(others ...graph.Kind) bool {
	for _, other := range others {
		if other.String() == s.String() {
			return true
		}
	}
	return false
}

func (s SchemaFinding) IsSubtype(subtype string) bool {
	return slices.Contains(s.Subtypes, subtype)
}

func (SchemaFinding) TableName() string {
	return "schema_findings"
}

func (s SchemaFinding) IsSortable(column string) bool {
	switch column {
	case "name",
		"display_name",
		"pz_display_name",
		"type",
		"id",
		"created_at":
		return true
	default:
		return false
	}
}

func (SchemaFinding) ValidFilters() map[string][]FilterOperator {
	return map[string][]FilterOperator{
		"name":            {Equals, NotEquals, ApproximatelyEquals},
		"display_name":    {Equals, NotEquals, ApproximatelyEquals},
		"pz_display_name": {Equals, NotEquals, ApproximatelyEquals},
		"id":              {Equals, GreaterThan, GreaterThanOrEquals, LessThan, LessThanOrEquals, NotEquals},
		"created_at":      {Equals, GreaterThan, GreaterThanOrEquals, LessThan, LessThanOrEquals, NotEquals},
		"extension_name":  {Equals, NotEquals, ApproximatelyEquals},
		"extension_id":    {Equals, NotEquals},
		"is_builtin":      {Equals, NotEquals},
		"kind":            {Equals, NotEquals},
	}
}

type SchemaFindingsSubtype struct {
	SchemaFindingId int32
	Subtype         string
}

func (SchemaFindingsSubtype) TableName() string {
	return "schema_findings_subtypes"
}

type Remediation struct {
	FindingID        int32
	DisplayName      string
	ShortDescription string
	LongDescription  string
	ShortRemediation string
	LongRemediation  string
}

func (Remediation) TableName() string {
	return "schema_remediations"
}

type SchemaEnvironmentPrincipalKinds []SchemaEnvironmentPrincipalKind

type SchemaEnvironmentPrincipalKind struct {
	EnvironmentId int32
	PrincipalKind int32
	CreatedAt     time.Time
}

func (SchemaEnvironmentPrincipalKind) TableName() string {
	return "schema_environments_principal_kinds"
}

func (GraphSchemaRelationshipKind) ValidFilters() map[string][]FilterOperator {
	return ValidFilters{
		"is_traversable": {Equals, NotEquals},
		"schema_names":   {Equals, NotEquals, ApproximatelyEquals},
	}
}

func (GraphSchemaRelationshipKind) IsStringColumn(filter string) bool {
	return filter == "schema_names"
}

type GraphSchemaRelationshipKindWithNamedSchema struct {
	ID            int32  `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	IsTraversable bool   `json:"is_traversable"`
	SchemaName    string `json:"schema_name"`
	IsBuiltin     bool   `json:"is_builtin"`
}

type GraphSchemaRelationshipKindsWithNamedSchema []GraphSchemaRelationshipKindWithNamedSchema

// EnvironmentInput is one schema environment to create, with its kinds by name.
type EnvironmentInput struct {
	EnvironmentKindName string
	SourceKindName      string
	PrincipalKinds      []string
}

// RelationshipFindingInput is one relationship finding to store, with its kinds by name.
type RelationshipFindingInput struct {
	Name                 string
	DisplayName          string
	PZDisplayName        string
	RelationshipKindName string // edge kind
	EnvironmentKindName  string
	RemediationInput     RemediationInput
}

// RemediationInput is the remediation text of a relationship finding.
type RemediationInput struct {
	ShortDescription string
	LongDescription  string
	ShortRemediation string
	LongRemediation  string
}

// KindInfoInput is one entity panel definition to store against a kind.
type KindInfoInput struct {
	InfoKey  string
	Title    string
	Position int32
	Content  json.RawMessage
}

// GraphSchemaKindInfo is the storage-layer shape of an entity panel
type GraphSchemaKindInfo struct {
	ID                 int32
	KindID             int32
	NodeKindID         *int32
	RelationshipKindID *int32
	InfoKey            string
	Title              string
	Position           int32
	Content            json.RawMessage
	CreatedAt          null.Time
	UpdatedAt          null.Time
}
