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

package openapi

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gorilla/mux"
)

// SpecRouteFromTemplate returns the OpenAPI path for a mux route template by removing each path variable's
// pattern, so that /api/v2/collectors/{release_tag:v[0-9]+|latest} becomes /api/v2/collectors/{release_tag}.
func SpecRouteFromTemplate(routeTemplate string) string {
	var (
		specRoute strings.Builder

		braceDepth int
		inPattern  bool
	)

	for _, character := range routeTemplate {
		switch character {
		case '{':
			braceDepth++
		case '}':
			braceDepth--
		}

		if inPattern {
			// A pattern may contain its own braces, such as [0-9]{3}, so only the brace that closes the variable
			// ends it.
			if character == '}' && braceDepth == 0 {
				inPattern = false
				specRoute.WriteRune(character)
			}
		} else if character == ':' && braceDepth == 1 {
			inPattern = true
		} else {
			specRoute.WriteRune(character)
		}
	}

	return specRoute.String()
}

// UndocumentedRoutes returns every route registered on muxRouter that has no operation in the embedded OpenAPI
// document and is not excluded from audit, as "METHOD route" strings sorted for stable output. A route registered
// without a method, such as a path prefix, counts as documented when any method is documented for its path.
// isAuditExcluded reports whether a route template opted out of endpoint auditing.
func UndocumentedRoutes(muxRouter *mux.Router, isAuditExcluded func(routeTemplate string) bool) ([]string, error) {
	var (
		undocumented []string

		documentedKeys   = map[string]struct{}{}
		documentedRoutes = map[string]struct{}{}
	)

	if operations, err := Operations(); err != nil {
		return nil, err
	} else {
		for _, operation := range operations {
			documentedKeys[operation.Key()] = struct{}{}
			documentedRoutes[operation.Route] = struct{}{}
		}
	}

	walkErr := muxRouter.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		routeTemplate, err := route.GetPathTemplate()
		if err != nil {
			// Routes without a path template, such as subrouter roots, cannot be matched to the spec.
			return nil
		} else if isAuditExcluded(routeTemplate) {
			return nil
		}

		var specRoute = SpecRouteFromTemplate(routeTemplate)

		if methods, err := route.GetMethods(); err != nil || len(methods) == 0 {
			if _, isDocumented := documentedRoutes[specRoute]; !isDocumented {
				undocumented = append(undocumented, "ANY "+specRoute)
			}
		} else {
			for _, method := range methods {
				if _, isDocumented := documentedKeys[method+" "+specRoute]; !isDocumented {
					undocumented = append(undocumented, method+" "+specRoute)
				}
			}
		}

		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("walking registered routes: %w", walkErr)
	}

	sort.Strings(undocumented)
	return undocumented, nil
}
