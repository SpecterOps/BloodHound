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

package services

import (
	"context"
	"errors"
	"time"

	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/dawgs/graph"
)

// ErrEnvironmentNotFound identifies a missing schema environment.
var ErrEnvironmentNotFound = errors.New("environment not found")

// ErrDuplicateSchemaEnvironment indicates that the environment kind is already configured.
var ErrDuplicateSchemaEnvironment = errors.New("duplicate schema environment")

// ErrEnvironmentKindNotFound indicates that no environment kind exists for the requested id.
var ErrEnvironmentKindNotFound = errors.New("environment kind not found")

// ErrSourceKindNotFound indicates that no source kind exists for the requested id.
var ErrSourceKindNotFound = errors.New("source kind not found")

// ErrDuplicatePrincipalKind indicates the environment principal kind already exists.
var ErrDuplicatePrincipalKind = errors.New("duplicate environment principal kind")

// ErrPrincipalKindNotFound identifies a missing principal kind.
var ErrPrincipalKindNotFound = errors.New("principal kind not found")

// ErrEnvironmentPrincipalKindNotFound identifies a missing environment principal kind.
var ErrEnvironmentPrincipalKindNotFound = errors.New("environment principal kind not found")

type (
	EnvironmentsInput []EnvironmentInput
	EnvironmentInput  struct {
		EnvironmentKindName string
		SourceKindName      string
		PrincipalKinds      []string
	}
)

// EnvironmentPrincipalKind describes a principal kind configured for an environment.
type EnvironmentPrincipalKind struct {
	EnvironmentID     int32
	PrincipalKindID   int32
	PrincipalKindName string
	CreatedAt         time.Time
}

// Environment describes a schema environment and its owning extension.
type Environment struct {
	ID                         int32
	SchemaExtensionID          int32
	SchemaExtensionDisplayName string
	EnvironmentKindID          int32
	EnvironmentKindName        string
	EnvironmentKindDisplayName string
	SourceKindID               int32
	CreatedAt                  time.Time
	UpdatedAt                  time.Time
	DeletedAt                  *time.Time
}

type EnvironmentByEnvironmentKinds map[string]Environment

// GetEnvironmentKindsAndSchemaEnvironmentData returns all environment kinds as
// graph.Kinds and a map of their schema environments. When onlyBuiltin is true
// only builtin environment kinds are returned.
func (s *Service) GetEnvironmentKindsAndSchemaEnvironmentData(ctx context.Context, onlyBuiltin bool) (graph.Kinds, EnvironmentByEnvironmentKinds, error) {
	var filters params.Filters
	if onlyBuiltin {
		filters = params.Filters{"is_builtin": {{Operator: params.Equals, Value: "true"}}}
	}
	if environments, _, err := s.db.ListEnvironments(ctx, filters, nil, 0, 0); err != nil {
		return nil, nil, err
	} else {
		var (
			environmentKinds     = make([]graph.Kind, 0, len(environments))
			envKindToEnvironment = make(EnvironmentByEnvironmentKinds, len(environments))
		)

		for _, env := range environments {
			environmentKinds = append(environmentKinds, graph.StringKind(env.EnvironmentKindName))
			envKindToEnvironment[env.EnvironmentKindName] = env
		}

		return environmentKinds, envKindToEnvironment, nil
	}
}
