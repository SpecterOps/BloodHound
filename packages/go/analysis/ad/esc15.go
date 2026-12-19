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
	"errors"
	"log/slog"
	"sync"

	"github.com/specterops/bloodhound/packages/go/analysis/post"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	"github.com/specterops/bloodhound/packages/go/graphschema/ad"
	"github.com/specterops/dawgs/cardinality"
	"github.com/specterops/dawgs/graph"
	"github.com/specterops/dawgs/ops"
	"github.com/specterops/dawgs/query"
	"github.com/specterops/dawgs/traversal"
)

func PostADCSESC15(ctx context.Context, tx graph.Transaction, sink *post.FilteredRelationshipSink, localGroupData *LocalGroupData, certChains *EnterpriseCAChainedDomains, cache *ADCSCache) error {
	var (
		publishedCertTemplates = cache.GetPublishedTemplateCache(certChains.EnterpriseCA.ID)
		results                = cardinality.NewBitmap64()
		submissionErr          error
	)

	if len(publishedCertTemplates) == 0 {
		return nil
	}

	enterpriseCAEnrollers := cache.GetEnterpriseCAEnrollers(certChains.EnterpriseCA.ID)
	for _, certTemplate := range publishedCertTemplates {
		if valid, err := isCertTemplateValidForESC15(certTemplate); err != nil {
			slog.WarnContext(
				ctx,
				"Error validating cert template for ADCSESC15",
				slog.Uint64("cert_template_id", uint64(certTemplate.ID)),
				attr.Error(err),
			)
			continue
		} else if !valid {
			continue
		} else {
			results.Or(CalculateCrossProductNodeSets(localGroupData, cache.GetCertTemplateEnrollers(certTemplate.ID), enterpriseCAEnrollers))
		}
	}

	results.Each(func(source uint64) bool {
		for _, domain := range certChains.Domains.Slice() {
			if !sink.Submit(ctx, post.EnsureRelationshipJob{
				FromID: graph.ID(source),
				ToID:   graph.ID(domain),
				Kind:   ad.ADCSESC15,
			}) {
				submissionErr = errors.Join(ctx.Err(), errors.New("ADCSESC15 sink stopped accepting relationships"))
				return false
			}
		}
		return true
	})

	return submissionErr
}

// isCertTemplateValidForESC15 verifies whether a certificate template satisfies ESC15 (EKUwu / CVE-2024-49019):
// Schema Version 1 with enrollee-supplied subject enabled, manager approval disabled, and authentication disabled
// (templates with AuthenticationEnabled already match ADCSESC1). Schema Version 1 templates do not enforce authorized signatures.
func isCertTemplateValidForESC15(certTemplate *graph.Node) (bool, error) {
	if reqManagerApproval, err := certTemplate.Properties.Get(ad.RequiresManagerApproval.String()).Bool(); err != nil {
		return false, err
	} else if reqManagerApproval {
		return false, nil
	} else if enrolleeSuppliesSubject, err := certTemplate.Properties.Get(ad.EnrolleeSuppliesSubject.String()).Bool(); err != nil {
		return false, err
	} else if !enrolleeSuppliesSubject {
		return false, nil
	} else if authenticationEnabled, err := certTemplate.Properties.Get(ad.AuthenticationEnabled.String()).Bool(); err != nil {
		return false, err
	} else if authenticationEnabled {
		return false, nil
	} else if schemaVersion, err := certTemplate.Properties.Get(ad.SchemaVersion.String()).Float64(); err != nil {
		return false, err
	} else {
		return schemaVersion == 1, nil
	}
}

func ADCSESC15Path1Pattern(domainID graph.ID) traversal.PatternContinuation {
	return enterpriseCAChainToDomainPattern(traversal.NewPattern().OutboundWithDepth(0, 0, query.And(
		query.Kind(query.Relationship(), ad.MemberOf),
		query.Kind(query.End(), ad.Group),
	)).
		Outbound(query.And(
			query.KindIn(query.Relationship(), ad.GenericAll, ad.Enroll, ad.AllExtendedRights),
			query.Kind(query.End(), ad.CertTemplate),
			query.And(
				query.Equals(query.EndProperty(ad.RequiresManagerApproval.String()), false),
				query.Equals(query.EndProperty(ad.SchemaVersion.String()), 1),
				query.Equals(query.EndProperty(ad.AuthenticationEnabled.String()), false),
				query.Equals(query.EndProperty(ad.EnrolleeSuppliesSubject.String()), true),
			),
		)).
		Outbound(query.And(
			query.KindIn(query.Relationship(), ad.PublishedTo),
			query.Kind(query.End(), ad.EnterpriseCA),
		)), domainID)
}

func ADCSESC15Path2Pattern(domainID graph.ID, enterpriseCAs cardinality.Duplex[uint64]) traversal.PatternContinuation {
	return adcsCAEnrollmentPathPattern(graph.DuplexToGraphIDs(enterpriseCAs), domainID)
}

func GetADCSESC15EdgeComposition(ctx context.Context, db graph.Database, edge *graph.Relationship) (graph.PathSet, error) {
	var (
		startNode               *graph.Node
		startNodes              = graph.NodeSet{}
		traversalInst           = traversal.New(db, post.MaximumDatabaseParallelWorkers)
		paths                   = graph.PathSet{}
		candidateSegments       = map[graph.ID][]*graph.PathSegment{}
		path1EnterpriseCAs      = cardinality.NewBitmap64()
		path2EnterpriseCAs      = cardinality.NewBitmap64()
		hostPathsByEnterpriseCA map[graph.ID]graph.PathSet
		lock                    = &sync.Mutex{}
	)

	if err := db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		var err error
		if startNode, err = ops.FetchNode(tx, edge.StartID); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// Add startNode, Authenticated Users, and Everyone to start nodes
	if err := db.ReadTransaction(ctx, func(tx graph.Transaction) error {
		if nodeSet, err := FetchAuthUsersAndEveryoneGroups(tx); err != nil {
			return err
		} else {
			startNodes.AddSet(nodeSet)
			return nil
		}
	}); err != nil {
		return nil, err
	}
	startNodes.Add(startNode)

	// P1
	for _, n := range startNodes.Slice() {
		if err := traversalInst.BreadthFirst(ctx, traversal.Plan{
			Root: n,
			Driver: ADCSESC15Path1Pattern(edge.EndID).Do(func(terminal *graph.PathSegment) error {
				var enterpriseCANode *graph.Node
				terminal.WalkReverse(func(nextSegment *graph.PathSegment) bool {
					if nextSegment.Node.Kinds.ContainsOneOf(ad.EnterpriseCA) {
						enterpriseCANode = nextSegment.Node
					}
					return true
				})

				lock.Lock()
				candidateSegments[enterpriseCANode.ID] = append(candidateSegments[enterpriseCANode.ID], terminal)
				path1EnterpriseCAs.Add(enterpriseCANode.ID.Uint64())
				lock.Unlock()

				return nil
			}),
		}); err != nil {
			return nil, err
		}
	}

	if path1EnterpriseCAs.Cardinality() == 0 {
		return paths, nil
	}

	// P2
	for _, n := range startNodes.Slice() {
		if err := traversalInst.BreadthFirst(ctx, traversal.Plan{
			Root: n,
			Driver: ADCSESC15Path2Pattern(edge.EndID, path1EnterpriseCAs).Do(func(terminal *graph.PathSegment) error {
				enterpriseCANode := terminal.Search(func(nextSegment *graph.PathSegment) bool {
					return nextSegment.Node.Kinds.ContainsOneOf(ad.EnterpriseCA)
				})

				lock.Lock()
				candidateSegments[enterpriseCANode.ID] = append(candidateSegments[enterpriseCANode.ID], terminal)
				path2EnterpriseCAs.Add(enterpriseCANode.ID.Uint64())
				lock.Unlock()

				return nil
			}),
		}); err != nil {
			return nil, err
		}
	}

	// Intersect CAs seen on both template and CA enrollment paths and verify qualifying host
	path1EnterpriseCAs.And(path2EnterpriseCAs)
	if qualifyingHostPaths, err := fetchQualifyingEnterpriseCAHostPaths(ctx, db, path1EnterpriseCAs); err != nil {
		return nil, err
	} else {
		hostPathsByEnterpriseCA = qualifyingHostPaths
	}

	path1EnterpriseCAs.Each(func(value uint64) bool {
		hostPaths, hasQualifyingHost := hostPathsByEnterpriseCA[graph.ID(value)]
		if !hasQualifyingHost {
			return true
		}

		for _, segment := range candidateSegments[graph.ID(value)] {
			paths.AddPath(segment.Path())
		}
		paths.AddPathSet(hostPaths)

		return true
	})

	return paths, nil
}
