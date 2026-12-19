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

package ad

import (
	"context"
	"testing"

	"github.com/specterops/bloodhound/packages/go/analysis/post"
	adSchema "github.com/specterops/bloodhound/packages/go/graphschema/ad"
	"github.com/specterops/dawgs/algo"
	"github.com/specterops/dawgs/cardinality"
	"github.com/specterops/dawgs/graph"
	"github.com/stretchr/testify/require"
)

type esc15SinkTestDatabase struct {
	graph.Database
	graph.Batch
	created []post.EnsureRelationshipJob
}

func (s *esc15SinkTestDatabase) BatchOperation(_ context.Context, delegate graph.BatchDelegate, _ ...graph.BatchOption) error {
	return delegate(s)
}

func (s *esc15SinkTestDatabase) CreateRelationshipByIDs(fromID, toID graph.ID, kind graph.Kind, properties *graph.Properties) error {
	s.created = append(s.created, post.EnsureRelationshipJob{
		FromID:        fromID,
		ToID:          toID,
		Kind:          kind,
		RelProperties: properties.Map,
	})
	return nil
}

type esc15DirectedGraph struct {
	nodes    []uint64
	inbound  map[uint64][]uint64
	outbound map[uint64][]uint64
}

func (s *esc15DirectedGraph) NumNodes() uint64 {
	return uint64(len(s.nodes))
}

func (s *esc15DirectedGraph) EachNode(delegate func(node uint64) bool) {
	for _, node := range s.nodes {
		if !delegate(node) {
			return
		}
	}
}

func (s *esc15DirectedGraph) EachAdjacentNode(node uint64, direction graph.Direction, delegate func(adjacent uint64) bool) {
	var adjacent []uint64
	if direction == graph.DirectionInbound {
		adjacent = s.inbound[node]
	} else {
		adjacent = s.outbound[node]
	}

	for _, next := range adjacent {
		if !delegate(next) {
			return
		}
	}
}

func newESC15TestLocalGroupData(ctx context.Context, groupNodes ...*graph.Node) *LocalGroupData {
	var (
		groups  = cardinality.NewBitmap64()
		digraph = &esc15DirectedGraph{
			inbound:  make(map[uint64][]uint64),
			outbound: make(map[uint64][]uint64),
		}
	)

	for _, groupNode := range groupNodes {
		id := groupNode.ID.Uint64()
		groups.Add(id)
		digraph.nodes = append(digraph.nodes, id)
	}

	return &LocalGroupData{
		Groups:                 groups,
		ExcludedShortcutGroups: cardinality.NewBitmap64(),
		GroupMembershipCache:   algo.NewReachabilityCache(ctx, digraph, 1000),
	}
}

func TestIsCertTemplateValidForESC15(t *testing.T) {
	var (
		testCases = []struct {
			name                    string
			schemaVersion           any
			authorizedSignatures    any
			enrolleeSuppliesSubject any
			authenticationEnabled   any
			requiresApproval        any
			expected                bool
			expectError             bool
		}{
			{
				name:                    "valid schema one template without authentication enabled",
				schemaVersion:           float64(1),
				enrolleeSuppliesSubject: true,
				authenticationEnabled:   false,
				requiresApproval:        false,
				expected:                true,
			},
			{
				name:                    "schema one ignores authorized signatures",
				schemaVersion:           float64(1),
				authorizedSignatures:    float64(2),
				enrolleeSuppliesSubject: true,
				authenticationEnabled:   false,
				requiresApproval:        false,
				expected:                true,
			},
			{
				name:                    "rejects schema one when authentication enabled (covered by ESC1)",
				schemaVersion:           float64(1),
				enrolleeSuppliesSubject: true,
				authenticationEnabled:   true,
				requiresApproval:        false,
			},
			{
				name:                    "rejects schema two even when other conditions match",
				schemaVersion:           float64(2),
				enrolleeSuppliesSubject: true,
				authenticationEnabled:   false,
				requiresApproval:        false,
			},
			{
				name:                    "rejects schema three even when other conditions match",
				schemaVersion:           float64(3),
				enrolleeSuppliesSubject: true,
				authenticationEnabled:   false,
				requiresApproval:        false,
			},
			{
				name:                    "rejects when enrollee supplies subject is false",
				schemaVersion:           float64(1),
				enrolleeSuppliesSubject: false,
				authenticationEnabled:   false,
				requiresApproval:        false,
			},
			{
				name:                    "rejects when manager approval is required",
				schemaVersion:           float64(1),
				enrolleeSuppliesSubject: true,
				authenticationEnabled:   false,
				requiresApproval:        true,
			},
			{
				name:                    "missing requires manager approval property",
				schemaVersion:           float64(1),
				enrolleeSuppliesSubject: true,
				authenticationEnabled:   false,
				expectError:             true,
			},
			{
				name:                  "missing enrollee supplies subject property",
				schemaVersion:         float64(1),
				authenticationEnabled: false,
				requiresApproval:      false,
				expectError:           true,
			},
			{
				name:                    "missing authentication enabled property",
				schemaVersion:           float64(1),
				enrolleeSuppliesSubject: true,
				requiresApproval:        false,
				expectError:             true,
			},
			{
				name:                    "missing schema version property",
				enrolleeSuppliesSubject: true,
				authenticationEnabled:   false,
				requiresApproval:        false,
				expectError:             true,
			},
			{
				name:                    "zero schema version is invalid",
				schemaVersion:           float64(0),
				enrolleeSuppliesSubject: true,
				authenticationEnabled:   false,
				requiresApproval:        false,
			},
		}
	)

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var (
				properties = graph.NewProperties()
			)
			if testCase.schemaVersion != nil {
				properties.Set(adSchema.SchemaVersion.String(), testCase.schemaVersion)
			}
			if testCase.authorizedSignatures != nil {
				properties.Set(adSchema.AuthorizedSignatures.String(), testCase.authorizedSignatures)
			}
			if testCase.enrolleeSuppliesSubject != nil {
				properties.Set(adSchema.EnrolleeSuppliesSubject.String(), testCase.enrolleeSuppliesSubject)
			}
			if testCase.authenticationEnabled != nil {
				properties.Set(adSchema.AuthenticationEnabled.String(), testCase.authenticationEnabled)
			}
			if testCase.requiresApproval != nil {
				properties.Set(adSchema.RequiresManagerApproval.String(), testCase.requiresApproval)
			}

			valid, err := isCertTemplateValidForESC15(graph.NewNode(1, properties, adSchema.CertTemplate))
			if testCase.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, testCase.expected, valid)
		})
	}
}

func TestPostADCSESC15(t *testing.T) {
	var (
		attacker1    = graph.NewNode(10, graph.NewProperties(), adSchema.User)
		attacker2    = graph.NewNode(11, graph.NewProperties(), adSchema.User)
		templateOnly = graph.NewNode(12, graph.NewProperties(), adSchema.User)
		caOnly       = graph.NewNode(13, graph.NewProperties(), adSchema.User)
		domain1      = graph.NewNode(20, graph.NewProperties(), adSchema.Domain)
		domain2      = graph.NewNode(21, graph.NewProperties(), adSchema.Domain)
		enterpriseCA = graph.NewNode(30, graph.NewProperties(), adSchema.EnterpriseCA)

		validESC15Template = graph.NewNode(40, graph.NewProperties().
					Set(adSchema.SchemaVersion.String(), float64(1)).
					Set(adSchema.EnrolleeSuppliesSubject.String(), true).
					Set(adSchema.AuthenticationEnabled.String(), false).
					Set(adSchema.RequiresManagerApproval.String(), false),
			adSchema.CertTemplate,
		)
		esc1Template = graph.NewNode(41, graph.NewProperties().
				Set(adSchema.SchemaVersion.String(), float64(1)).
				Set(adSchema.EnrolleeSuppliesSubject.String(), true).
				Set(adSchema.AuthenticationEnabled.String(), true).
				Set(adSchema.RequiresManagerApproval.String(), false),
			adSchema.CertTemplate,
		)
		schemaTwoTemplate = graph.NewNode(42, graph.NewProperties().
					Set(adSchema.SchemaVersion.String(), float64(2)).
					Set(adSchema.EnrolleeSuppliesSubject.String(), true).
					Set(adSchema.AuthenticationEnabled.String(), false).
					Set(adSchema.RequiresManagerApproval.String(), false),
			adSchema.CertTemplate,
		)
		missingPropTemplate = graph.NewNode(43, graph.NewProperties(), adSchema.CertTemplate)

		database       = &esc15SinkTestDatabase{}
		tracker        = post.NewTrackerBuilder().Build()
		sink           = post.NewFilteredRelationshipSink(t.Context(), "TestPostADCSESC15", database, tracker)
		cache          = NewADCSCache()
		certChains     = NewEnterpriseCAChainedDomains(enterpriseCA)
		localGroupData = newESC15TestLocalGroupData(t.Context())
		domainTargets  = map[graph.ID]bool{}
	)

	certChains.AddDomain(domain1.ID.Uint64())
	certChains.AddDomain(domain2.ID.Uint64())

	cache.publishedTemplateCache[enterpriseCA.ID] = []*graph.Node{
		validESC15Template,
		esc1Template,
		schemaTwoTemplate,
		missingPropTemplate,
	}
	cache.enterpriseCAEnrollers[enterpriseCA.ID] = NewCachedPrincipalSet([]*graph.Node{attacker1, attacker2, caOnly})
	cache.certTemplateEnrollers[validESC15Template.ID] = NewCachedPrincipalSet([]*graph.Node{attacker1, templateOnly})
	cache.certTemplateEnrollers[esc1Template.ID] = NewCachedPrincipalSet([]*graph.Node{attacker2})
	cache.certTemplateEnrollers[schemaTwoTemplate.ID] = NewCachedPrincipalSet([]*graph.Node{attacker2})

	require.NoError(t, PostADCSESC15(t.Context(), nil, sink, localGroupData, certChains, cache))
	require.NoError(t, sink.Done())

	// Only attacker1 holds enroll rights on both validESC15Template and enterpriseCA -> emits edges to both chained domains
	require.Len(t, database.created, 2)
	for _, job := range database.created {
		require.Equal(t, attacker1.ID, job.FromID)
		require.Equal(t, adSchema.ADCSESC15, job.Kind)
		domainTargets[job.ToID] = true
	}
	require.True(t, domainTargets[domain1.ID])
	require.True(t, domainTargets[domain2.ID])
}

func TestPostADCSESC15_SinkAbortReturnsError(t *testing.T) {
	var (
		attacker     = graph.NewNode(10, graph.NewProperties(), adSchema.User)
		domain       = graph.NewNode(20, graph.NewProperties(), adSchema.Domain)
		enterpriseCA = graph.NewNode(30, graph.NewProperties(), adSchema.EnterpriseCA)
		template     = graph.NewNode(40, graph.NewProperties().
				Set(adSchema.SchemaVersion.String(), float64(1)).
				Set(adSchema.EnrolleeSuppliesSubject.String(), true).
				Set(adSchema.AuthenticationEnabled.String(), false).
				Set(adSchema.RequiresManagerApproval.String(), false),
			adSchema.CertTemplate,
		)

		database       = &esc15SinkTestDatabase{}
		tracker        = post.NewTrackerBuilder().Build()
		sink           = post.NewFilteredRelationshipSink(t.Context(), "TestPostADCSESC15_Abort", database, tracker)
		cache          = NewADCSCache()
		certChains     = NewEnterpriseCAChainedDomains(enterpriseCA)
		localGroupData = newESC15TestLocalGroupData(t.Context())
	)

	certChains.AddDomain(domain.ID.Uint64())
	cache.publishedTemplateCache[enterpriseCA.ID] = []*graph.Node{template}
	cache.enterpriseCAEnrollers[enterpriseCA.ID] = NewCachedPrincipalSet([]*graph.Node{attacker})
	cache.certTemplateEnrollers[template.ID] = NewCachedPrincipalSet([]*graph.Node{attacker})

	require.NoError(t, sink.Abort())

	err := PostADCSESC15(t.Context(), nil, sink, localGroupData, certChains, cache)
	require.ErrorContains(t, err, "ADCSESC15 sink stopped accepting relationships")
}
