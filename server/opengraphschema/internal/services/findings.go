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

package services

import (
	"errors"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/dawgs/graph"
)

var (
	ErrDuplicateSchemaFindingName = errors.New("duplicate schema finding name")
	ErrFindingNotFound            = errors.New("finding not found")
)

type FindingType int

const (
	FindingTypeRelationship FindingType = 1
	FindingTypeList         FindingType = 2
)

// Finding represents an individual finding (e.g., T0WriteOwner, T0ADCSESC1, T0DCSync)
type Finding struct {
	ID                int32
	Type              FindingType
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
	Kind graph.Kind
	// This is the subtypes a finding is associated with, it is enriched by the db getters
	Subtypes []string
	// This is the extension a finding is associated with, it is enriched by the db getters
	Extension Extension
}

// FindingInput represents updatable fields of a finding
type FindingInput struct {
	Type FindingType
	// EnvironmentKindName names the environment kind (DAWGs `kind` table)
	EnvironmentKindName  string
	RelationshipKindName string
	DisplayName          string
	// PZ Variant Display Title
	PZDisplayName null.String
}

// RelationshipFindingInput represents a finding in an extension upload, using kind and environment names before they are resolved to IDs.
type RelationshipFindingInput struct {
	Name                 string
	DisplayName          string
	PZDisplayName        string
	RelationshipKindName string // edge kind
	EnvironmentKindName  string
	RemediationInput     RemediationInput
}
