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

package openapi_test

import (
	"net/http"
	"testing"

	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/packages/go/openapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpecRouteFromTemplate(t *testing.T) {
	testCases := []struct {
		name          string
		routeTemplate string
		want          string
	}{
		{
			name:          "Template without variables is unchanged",
			routeTemplate: "/api/v2/self",
			want:          "/api/v2/self",
		},
		{
			name:          "Variable without a pattern is unchanged",
			routeTemplate: "/api/v2/sso-providers/{sso_provider_id}",
			want:          "/api/v2/sso-providers/{sso_provider_id}",
		},
		{
			name:          "Pattern is removed from a variable",
			routeTemplate: "/api/v2/collectors/{collector_type}/{release_tag:v[0-9]+.[0-9]+.[0-9]+|latest}/checksum",
			want:          "/api/v2/collectors/{collector_type}/{release_tag}/checksum",
		},
		{
			name:          "Pattern containing braces is removed whole",
			routeTemplate: "/api/v2/things/{thing_id:[0-9]{3}}/parts",
			want:          "/api/v2/things/{thing_id}/parts",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, openapi.SpecRouteFromTemplate(testCase.routeTemplate))
		})
	}
}

func TestUndocumentedRoutes(t *testing.T) {
	var (
		noopHandler   = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
		noneExcluded  = func(string) bool { return false }
		healthExclude = func(routeTemplate string) bool { return routeTemplate == "/health" }
	)

	testCases := []struct {
		name            string
		register        func(muxRouter *mux.Router)
		isAuditExcluded func(routeTemplate string) bool
		want            []string
	}{
		{
			name: "Documented route is not reported",
			register: func(muxRouter *mux.Router) {
				muxRouter.Handle("/api/v2/sso-providers/{sso_provider_id}", noopHandler).Methods(http.MethodPatch)
			},
			isAuditExcluded: noneExcluded,
			want:            []string{},
		},
		{
			name: "Undocumented method on a documented path is reported",
			register: func(muxRouter *mux.Router) {
				muxRouter.Handle("/api/v2/sso-providers/{sso_provider_id}", noopHandler).Methods(http.MethodPut)
			},
			isAuditExcluded: noneExcluded,
			want:            []string{"PUT /api/v2/sso-providers/{sso_provider_id}"},
		},
		{
			name: "Undocumented route is reported",
			register: func(muxRouter *mux.Router) {
				muxRouter.Handle("/health", noopHandler).Methods(http.MethodGet)
			},
			isAuditExcluded: noneExcluded,
			want:            []string{"GET /health"},
		},
		{
			name: "Excluded route is not reported",
			register: func(muxRouter *mux.Router) {
				muxRouter.Handle("/health", noopHandler).Methods(http.MethodGet)
			},
			isAuditExcluded: healthExclude,
			want:            []string{},
		},
		{
			name: "Route with a variable pattern matches its documented path",
			register: func(muxRouter *mux.Router) {
				muxRouter.Handle("/api/v2/collectors/{collector_type}/{release_tag:v[0-9]+.[0-9]+.[0-9]+|latest}", noopHandler).Methods(http.MethodGet)
			},
			isAuditExcluded: noneExcluded,
			want:            []string{},
		},
		{
			name: "Route without a method is documented by any method on its path",
			register: func(muxRouter *mux.Router) {
				muxRouter.PathPrefix("/api/v2/sso/{sso_provider_slug}/callback").Handler(noopHandler)
			},
			isAuditExcluded: noneExcluded,
			want:            []string{},
		},
		{
			name: "Undocumented route without a method is reported as ANY",
			register: func(muxRouter *mux.Router) {
				muxRouter.PathPrefix("/ui").Handler(noopHandler)
			},
			isAuditExcluded: noneExcluded,
			want:            []string{"ANY /ui"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			muxRouter := mux.NewRouter()
			testCase.register(muxRouter)

			undocumented, err := openapi.UndocumentedRoutes(muxRouter, testCase.isAuditExcluded)
			require.NoError(t, err)

			if len(testCase.want) == 0 {
				assert.Empty(t, undocumented)
			} else {
				assert.Equal(t, testCase.want, undocumented)
			}
		})
	}
}
