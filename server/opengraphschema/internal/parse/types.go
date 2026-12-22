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

package parse

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
)

// ExtensionPayload is the JSON format for graph extension upserts,
// shared by both the HTTP upload handler (api/v2) and the filesystem-based embedded
// extension loader. It deserializes snake_case JSON and converts into the service-layer
// GraphExtensionInput via ToGraphExtensionInput.
type ExtensionPayload struct {
	GraphSchemaExtension         GraphSchemaExtensionPayload           `json:"schema"`
	GraphSchemaRelationshipKinds []GraphSchemaRelationshipKindsPayload `json:"relationship_kinds"`
	GraphSchemaNodeKinds         []GraphSchemaNodeKindsPayload         `json:"node_kinds"`
	GraphEnvironments            []EnvironmentPayload                  `json:"environments"`
	GraphRelationshipFindings    []RelationshipFindingsPayload         `json:"relationship_findings"`
	SavedQueries                 *SavedQueriesPayload                  `json:"queries,omitempty"`
	PZRules                      *PZRulesPayload                       `json:"pz_rules,omitempty"`
}

type SelectorType int

// SelectorSeedPayload is the JSON shape of a single privilege-zone selector seed within pz_rules.
type SelectorSeedPayload struct {
	Type  SelectorType `json:"type"`
	Value string       `json:"value"`
}

// PZRulePayload is the JSON shape of a single privilege-zone rule (asset group tag selector) within pz_rules.
type PZRulePayload struct {
	Name         string                `json:"name"`
	Description  string                `json:"description,omitempty"`
	Seeds        []SelectorSeedPayload `json:"seeds"`
	RuleKey      string                `json:"key"`
	Enabled      *bool                 `json:"enabled,omitempty"`
	AllowDisable *bool                 `json:"allow_disable,omitempty"`
}

// PZRulesPayload is the list of privilege-zone rules in the pz_rules component.
type PZRulesPayload []PZRulePayload

type GraphSchemaExtensionPayload struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Version     string `json:"version"`
	Namespace   string `json:"namespace"`
}

type GraphSchemaRelationshipKindsPayload struct {
	Name          string                     `json:"name"`
	Description   string                     `json:"description"`
	IsTraversable bool                       `json:"is_traversable"` // indicates whether the edge-kind is a traversable path
	Info          map[string]KindInfoPayload `json:"info"`
}

type GraphSchemaNodeKindsPayload struct {
	Name          string                     `json:"name"`
	DisplayName   string                     `json:"display_name"`    // can be different from name but usually isn't other than Base/Entity
	Description   string                     `json:"description"`     // human-readable description of the node kind
	IsDisplayKind bool                       `json:"is_display_kind"` // indicates if this kind should supersede others and be displayed
	Icon          string                     `json:"icon"`            // font-awesome icon for the registered node kind
	IconColor     string                     `json:"color"`           // icon hex color
	Info          map[string]KindInfoPayload `json:"info"`
}

type KindInfoPayload struct {
	Title    string          `json:"title"`
	Position int             `json:"position"`
	Markdown json.RawMessage `json:"markdown"` // Raw: {"content": "..."}
}

type EnvironmentPayload struct {
	EnvironmentKind string   `json:"environment_kind"`
	SourceKind      string   `json:"source_kind"`
	PrincipalKinds  []string `json:"principal_kinds"`
}

type RelationshipFindingsPayload struct {
	Name             string             `json:"name"`
	DisplayName      string             `json:"display_name"`
	RelationshipKind string             `json:"relationship_kind"`
	EnvironmentKind  string             `json:"environment_kind"`
	Remediation      RemediationPayload `json:"remediation"`
}

type RemediationPayload struct {
	ShortDescription string `json:"short_description"`
	LongDescription  string `json:"long_description"`
	ShortRemediation string `json:"short_remediation"`
	LongRemediation  string `json:"long_remediation"`
}

type SavedQueryPayload struct {
	QueryKey    string `json:"query_key"`
	Name        string `json:"name"`
	Query       string `json:"query"`
	Description string `json:"description"`
	Category    string `json:"category"`
}

type SavedQueriesPayload []SavedQueryPayload

// parseInfoPayload converts the typed KindInfoPayload map to a KindInfoInputs slice
func parseInfoPayload(infoPayload map[string]KindInfoPayload) (services.KindInfoInputs, error) {
	var (
		wrappedContent map[string]json.RawMessage
		contentBytes   []byte
		markdown       json.RawMessage
		err            error
	)

	if len(infoPayload) == 0 {
		return make(services.KindInfoInputs, 0), nil
	}

	result := make(services.KindInfoInputs, 0, len(infoPayload))

	for key, payload := range infoPayload {
		// Guard against int32 overflow before the cast below; a position outside the
		// int32 range would silently wrap and corrupt the stored value.
		if payload.Position > math.MaxInt32 || payload.Position < math.MinInt32 {
			return nil, fmt.Errorf("%w: position %d for info key %q is outside the int32 range", services.ErrInvalidKindInfoPosition, payload.Position, key)
		}

		// Handle empty markdown by providing empty content structure
		if len(payload.Markdown) == 0 {
			markdown = []byte(`{"content":""}`)
		} else {
			markdown = payload.Markdown
		}

		wrappedContent = map[string]json.RawMessage{
			"markdown": markdown,
		}

		if contentBytes, err = json.Marshal(wrappedContent); err != nil {
			return nil, fmt.Errorf("failed to wrap markdown content for info key %s: %w", key, err)
		}

		result = append(result, services.KindInfoInput{
			InfoKey:  key,
			Title:    payload.Title,
			Position: int32(payload.Position),
			Content:  contentBytes,
		})
	}

	return result, nil
}

// ToGraphExtensionInput converts the ExtensionPayload model to the service-layer GraphExtensionInput.
func (s ExtensionPayload) ToGraphExtensionInput() (services.GraphExtensionInput, error) {
	var (
		graphExtension = services.GraphExtensionInput{
			ExtensionInput: services.ExtensionInput{
				Name:        s.GraphSchemaExtension.Name,
				DisplayName: s.GraphSchemaExtension.DisplayName,
				Version:     s.GraphSchemaExtension.Version,
				Namespace:   s.GraphSchemaExtension.Namespace,
			},
			NodeKindsInput:         make(services.NodesInput, 0),
			RelationshipKindsInput: make([]services.RelationshipKindInput, 0),
			EnvironmentsInput:      make(services.EnvironmentsInput, 0),
			SavedQueriesInput:      make(services.SavedQueriesInput, 0),
		}
		infoInputs    services.KindInfoInputs
		selectorSeeds []services.SelectorSeedInput
		err           error
	)

	for _, nodeKindPayload := range s.GraphSchemaNodeKinds {
		if infoInputs, err = parseInfoPayload(nodeKindPayload.Info); err != nil {
			return services.GraphExtensionInput{}, fmt.Errorf("error parsing node kind %s info: %w", nodeKindPayload.Name, err)
		}

		graphExtension.NodeKindsInput = append(graphExtension.NodeKindsInput,
			services.NodeInput{
				Name:          nodeKindPayload.Name,
				DisplayName:   nodeKindPayload.DisplayName,
				Description:   nodeKindPayload.Description,
				IsDisplayKind: nodeKindPayload.IsDisplayKind,
				Icon:          nodeKindPayload.Icon,
				IconColor:     nodeKindPayload.IconColor,
				Info:          infoInputs,
			})
	}
	for _, edgeKindPayload := range s.GraphSchemaRelationshipKinds {
		if infoInputs, err = parseInfoPayload(edgeKindPayload.Info); err != nil {
			return services.GraphExtensionInput{}, fmt.Errorf("error parsing relationship kind %s info: %w", edgeKindPayload.Name, err)
		}

		graphExtension.RelationshipKindsInput = append(graphExtension.RelationshipKindsInput,
			services.RelationshipKindInput{
				Name:          edgeKindPayload.Name,
				Description:   edgeKindPayload.Description,
				IsTraversable: edgeKindPayload.IsTraversable,
				Info:          infoInputs,
			})
	}
	for _, environmentPayload := range s.GraphEnvironments {
		graphExtension.EnvironmentsInput = append(graphExtension.EnvironmentsInput,
			services.EnvironmentInput{
				EnvironmentKindName: environmentPayload.EnvironmentKind,
				SourceKindName:      environmentPayload.SourceKind,
				PrincipalKinds:      environmentPayload.PrincipalKinds,
			})
	}
	for _, findingPayload := range s.GraphRelationshipFindings {
		graphExtension.RelationshipFindingsInput = append(graphExtension.RelationshipFindingsInput, services.RelationshipFindingInput{
			Name:                 findingPayload.Name,
			DisplayName:          findingPayload.DisplayName,
			RelationshipKindName: findingPayload.RelationshipKind,
			EnvironmentKindName:  findingPayload.EnvironmentKind,
			RemediationInput: services.RemediationInput{
				ShortDescription: findingPayload.Remediation.ShortDescription,
				LongDescription:  findingPayload.Remediation.LongDescription,
				ShortRemediation: findingPayload.Remediation.ShortRemediation,
				LongRemediation:  findingPayload.Remediation.LongRemediation,
			},
		})
	}

	// Optional components are only mapped when present
	if s.PZRules != nil {
		graphExtension.PZRulesInput = make(services.PZRulesInput, 0, len(*s.PZRules))
		for _, rulePayload := range *s.PZRules {
			selectorSeeds = make([]services.SelectorSeedInput, 0, len(rulePayload.Seeds))
			for _, seedPayload := range rulePayload.Seeds {
				selectorSeeds = append(selectorSeeds, services.SelectorSeedInput{
					Type:  services.SelectorType(seedPayload.Type),
					Value: seedPayload.Value,
				})
			}

			ruleEnabled := true
			if rulePayload.Enabled != nil {
				ruleEnabled = *rulePayload.Enabled
			}

			ruleAllowDisable := true
			if rulePayload.AllowDisable != nil {
				ruleAllowDisable = *rulePayload.AllowDisable
			}

			graphExtension.PZRulesInput = append(graphExtension.PZRulesInput, services.PZRuleInput{
				ExtensionRuleId: rulePayload.RuleKey,
				Name:            rulePayload.Name,
				Description:     rulePayload.Description,
				Seeds:           selectorSeeds,
				Enabled:         ruleEnabled,
				AllowDisable:    ruleAllowDisable,
			})
		}
	}

	if s.SavedQueries != nil {
		graphExtension.SavedQueriesInput = make(services.SavedQueriesInput, 0, len(*s.SavedQueries))
		for _, savedQueryPayload := range *s.SavedQueries {
			graphExtension.SavedQueriesInput = append(graphExtension.SavedQueriesInput, services.SavedQueryInput{
				QueryKey:    savedQueryPayload.QueryKey,
				Name:        savedQueryPayload.Name,
				Query:       savedQueryPayload.Query,
				Description: savedQueryPayload.Description,
				Category:    savedQueryPayload.Category,
			})
		}
	}
	return graphExtension, nil
}
