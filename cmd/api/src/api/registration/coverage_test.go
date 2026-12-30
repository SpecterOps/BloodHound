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

package registration_test

import (
	"net/http"
	"testing"

	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/specterops/bloodhound/cmd/api/src/api/registration"
	"github.com/specterops/bloodhound/cmd/api/src/api/router"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	databaseMocks "github.com/specterops/bloodhound/cmd/api/src/database/mocks"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/packages/go/cache"
	"github.com/specterops/bloodhound/packages/go/chow/payload"
	"github.com/specterops/bloodhound/packages/go/openapi"
	"github.com/specterops/bloodhound/server/modules"
	"github.com/specterops/dawgs/graph"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// TestRegisteredRoutesAreDocumented fails when a registered route has no operation in the OpenAPI document and is
// not excluded from audit. The audit middleware records each request's action from its route's OpenAPI summary
// (BHADR-0056), so a route missing from the spec would be audited without a readable action. Document the route,
// or, if BHADR-0056 excludes it, call ExcludeFromAudit where it is registered.
func TestRegisteredRoutesAreDocumented(t *testing.T) {
	var (
		cfg          = config.Configuration{}
		mockDatabase = databaseMocks.NewMockDatabase(gomock.NewController(t))
		routerInst   = router.NewRouter(cfg, auth.NewAuthorizer(nil), "")
		passThrough  = func() mux.MiddlewareFunc {
			return func(next http.Handler) http.Handler { return next }
		}
	)

	// Only route registration runs, so the handlers' dependencies are never used. pgxpool.New does not connect
	// until a query runs, so the pool needs no database.
	pool, err := pgxpool.New(t.Context(), "postgres://unused:unused@127.0.0.1:1/unused")
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	registration.RegisterFossRoutes(&routerInst, cfg, mockDatabase, &graph.DatabaseSwitch{}, nil, cache.Cache{}, nil, nil, auth.NewAuthorizer(nil), payload.Schema{}, nil, nil, nil, nil)
	modules.Register(modules.Deps{
		Router:                  &routerInst,
		Pool:                    pool,
		Graph:                   &graph.DatabaseSwitch{},
		DogTags:                 dogtags.NewTestService(dogtags.TestOverrides{}),
		Config:                  cfg,
		ConfigUpdateSideEffects: mockDatabase,
		IdentityResolver:        auth.NewIdentityResolver(),
		RateLimitMiddleware:     passThrough,
	})

	undocumented, err := openapi.UndocumentedRoutes(routerInst.MuxRouter(), routerInst.IsAuditExcluded)
	require.NoError(t, err)

	for _, route := range undocumented {
		t.Errorf("%s is registered but has no OpenAPI operation; document it in packages/go/openapi/src, or call ExcludeFromAudit if BHADR-0056 excludes it", route)
	}
}
