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

//go:build integration

package ad_test

import (
	"testing"

	adAnalysis "github.com/specterops/bloodhound/packages/go/analysis/ad"
	"github.com/specterops/bloodhound/packages/go/graphschema/ad"
	"github.com/specterops/bloodhound/packages/go/graphschema/common"
	"github.com/specterops/dawgs/graph"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGPOBlockInheritance verifies which objects a GPO affects, and which GPOs affect an object, when an OU blocks
// inheritance. The graph used by the test is:
//
//	Domain
//	├── DomainComputer
//	└── BlockingOU (blocks inheritance)
//	    ├── BlockedComputer
//	    └── ChildOU
//	        └── ChildComputer
//
// One unenforced and one enforced GPO are linked to the domain. A third, unenforced GPO is linked to the blocking OU.
func TestGPOBlockInheritance(t *testing.T) {
	suite := setupIntegrationTestSuite(t)
	defer teardownIntegrationTestSuite(t, &suite)

	var (
		domainSID = RandomDomainSID()

		newEntity = func(name string, kind graph.Kind, blocksInheritance bool) *graph.Node {
			return NewNode(t, &suite, graph.AsProperties(graph.PropertyMap{
				common.Name:          name,
				common.ObjectID:      newRandomObjectID(t),
				ad.DomainSID:         domainSID,
				ad.BlocksInheritance: blocksInheritance,
			}), ad.Entity, kind)
		}

		domain          = NewActiveDirectoryDomain(t, &suite, "Domain", domainSID, false, true)
		blockingOU      = newEntity("BlockingOU", ad.OU, true)
		childOU         = newEntity("ChildOU", ad.OU, false)
		domainComputer  = NewActiveDirectoryComputer(t, &suite, "DomainComputer", domainSID)
		blockedComputer = NewActiveDirectoryComputer(t, &suite, "BlockedComputer", domainSID)
		childComputer   = NewActiveDirectoryComputer(t, &suite, "ChildComputer", domainSID)

		unenforcedGPO = newEntity("UnenforcedGPO", ad.GPO, false)
		enforcedGPO   = newEntity("EnforcedGPO", ad.GPO, false)
		ouLinkedGPO   = newEntity("OULinkedGPO", ad.GPO, false)

		unenforced = graph.AsProperties(graph.PropertyMap{ad.Enforced: false})
		enforced   = graph.AsProperties(graph.PropertyMap{ad.Enforced: true})
	)

	NewRelationship(t, &suite, domain, domainComputer, ad.Contains)
	NewRelationship(t, &suite, domain, blockingOU, ad.Contains)
	NewRelationship(t, &suite, blockingOU, blockedComputer, ad.Contains)
	NewRelationship(t, &suite, blockingOU, childOU, ad.Contains)
	NewRelationship(t, &suite, childOU, childComputer, ad.Contains)

	NewRelationship(t, &suite, unenforcedGPO, domain, ad.GPLink, unenforced)
	NewRelationship(t, &suite, enforcedGPO, domain, ad.GPLink, enforced)
	NewRelationship(t, &suite, ouLinkedGPO, blockingOU, ad.GPLink, unenforced)

	affectedObjects := []struct {
		name       string
		gpo        *graph.Node
		containers []graph.ID
		computers  []graph.ID
	}{
		{
			name:       "unenforced GPO stops at the blocking OU",
			gpo:        unenforcedGPO,
			containers: []graph.ID{domain.ID},
			computers:  []graph.ID{domainComputer.ID},
		},
		{
			name:       "enforced GPO ignores the blocking OU",
			gpo:        enforcedGPO,
			containers: []graph.ID{domain.ID, blockingOU.ID, childOU.ID},
			computers:  []graph.ID{domainComputer.ID, blockedComputer.ID, childComputer.ID},
		},
		{
			name:       "GPO linked to the blocking OU applies to it and below",
			gpo:        ouLinkedGPO,
			containers: []graph.ID{blockingOU.ID, childOU.ID},
			computers:  []graph.ID{blockedComputer.ID, childComputer.ID},
		},
	}

	for _, testCase := range affectedObjects {
		t.Run(testCase.name, func(t *testing.T) {
			require.NoError(t, suite.GraphDB.ReadTransaction(suite.Context, func(tx graph.Transaction) error {
				containers, err := adAnalysis.CreateGPOAffectedIntermediariesListDelegate(adAnalysis.SelectGPOContainerCandidateFilter)(tx, testCase.gpo, 0, 0)
				require.NoError(t, err)
				assert.ElementsMatch(t, testCase.containers, containers.IDs())

				computers, err := adAnalysis.CreateGPOAffectedIntermediariesListDelegate(adAnalysis.SelectComputersCandidateFilter)(tx, testCase.gpo, 0, 0)
				require.NoError(t, err)
				assert.ElementsMatch(t, testCase.computers, computers.IDs())

				computerPaths, err := adAnalysis.CreateGPOAffectedIntermediariesPathDelegate(ad.Computer)(tx, testCase.gpo)
				require.NoError(t, err)
				assert.ElementsMatch(t, testCase.computers, computerPaths.AllNodes().ContainingNodeKinds(ad.Computer).IDs())

				return nil
			}))
		})
	}

	affectingGPOs := []struct {
		name   string
		target *graph.Node
		gpos   []graph.ID
	}{
		{
			name:   "computer outside of the blocking OU",
			target: domainComputer,
			gpos:   []graph.ID{unenforcedGPO.ID, enforcedGPO.ID},
		},
		{
			name:   "blocking OU",
			target: blockingOU,
			gpos:   []graph.ID{enforcedGPO.ID, ouLinkedGPO.ID},
		},
		{
			name:   "computer directly in the blocking OU",
			target: blockedComputer,
			gpos:   []graph.ID{enforcedGPO.ID, ouLinkedGPO.ID},
		},
		{
			name:   "computer in a child of the blocking OU",
			target: childComputer,
			gpos:   []graph.ID{enforcedGPO.ID, ouLinkedGPO.ID},
		},
	}

	for _, testCase := range affectingGPOs {
		t.Run(testCase.name, func(t *testing.T) {
			require.NoError(t, suite.GraphDB.ReadTransaction(suite.Context, func(tx graph.Transaction) error {
				gpos, err := adAnalysis.FetchEnforcedGPOs(tx, testCase.target, 0, 0)
				require.NoError(t, err)
				assert.ElementsMatch(t, testCase.gpos, gpos.IDs())

				return nil
			}))

			gpoPaths, err := adAnalysis.FetchEnforcedGPOsPaths(suite.Context, suite.GraphDB, testCase.target)
			require.NoError(t, err)
			assert.ElementsMatch(t, testCase.gpos, gpoPaths.AllNodes().ContainingNodeKinds(ad.GPO).IDs())
		})
	}
}
