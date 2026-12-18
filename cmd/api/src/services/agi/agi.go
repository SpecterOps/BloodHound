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

package agi

import (
	"slices"
	"strings"

	"github.com/specterops/bloodhound/packages/go/graphschema/ad"
	"github.com/specterops/bloodhound/packages/go/graphschema/azure"
	"github.com/specterops/bloodhound/packages/go/graphschema/common"
	"github.com/specterops/dawgs/graph"
	"github.com/specterops/dawgs/ops"
	"github.com/specterops/dawgs/query"
)

func FetchAssetGroupNodes(tx graph.Transaction, assetGroupTag string, isSystemGroup bool) (graph.NodeSet, error) {
	var (
		assetGroupNodes graph.NodeSet
		tagPropertyStr  = common.SystemTags.String()
		err             error
	)

	if !isSystemGroup {
		tagPropertyStr = common.UserTags.String()
	}

	if assetGroupNodes, err = ops.FetchNodeSet(tx.Nodes().Filterf(func() graph.Criteria {
		return query.And(
			query.KindIn(query.Node(), ad.Entity, azure.Entity),
			query.StringContains(query.NodeProperty(tagPropertyStr), assetGroupTag),
		)
	})); err != nil {
		return graph.NodeSet{}, err
	} else {
		// tags are space seperated, so we have to loop and remove any that are not exact matches
		for _, node := range assetGroupNodes {
			tags, _ := node.Properties.Get(tagPropertyStr).String()
			if !slices.Contains(strings.Split(tags, " "), assetGroupTag) {
				assetGroupNodes.Remove(node.ID)
			}
		}
	}

	return assetGroupNodes, err
}
