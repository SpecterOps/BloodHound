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

package router

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/cmd/api/src/api/middleware"
	"github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/services/dogtags"
	"github.com/specterops/bloodhound/packages/go/params"
)

// With takes a function returning a mux.MiddlewareFunc type and applies it the to variadic list of routes
// passed in.
func With(limiterFactory func() mux.MiddlewareFunc, routes ...*Route) {
	for _, route := range routes {
		route.Use(limiterFactory())
	}
}

// Router is a wrapper for the mux.Router type. It adds service-specific functionality to HTTP handler routes created.
type Router struct {
	globalMiddleware         []mux.MiddlewareFunc
	routeMiddlewareFactories []func() mux.MiddlewareFunc
	postroutingMiddleware    *postroutingMiddlewareStack
	mux                      *mux.Router
	authorizer               auth.Authorizer

	// auditExclusions holds the route templates that opted out of endpoint auditing.
	auditExclusions *auditExclusions
}

// auditExclusions is the set of route templates that opted out of endpoint auditing (BHADR-0056). Routes add to it
// while they are registered at startup, and the audit middleware reads it on every request.
type auditExclusions struct {
	// mutex guards routeTemplates.
	mutex sync.RWMutex

	// routeTemplates holds each excluded route template.
	routeTemplates map[string]struct{}
}

// add marks routeTemplate as excluded from endpoint auditing.
func (s *auditExclusions) add(routeTemplate string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.routeTemplates[routeTemplate] = struct{}{}
}

// contains reports whether routeTemplate is excluded from endpoint auditing.
func (s *auditExclusions) contains(routeTemplate string) bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	_, isExcluded := s.routeTemplates[routeTemplate]
	return isExcluded
}

type postroutingMiddlewareStack struct {
	mutex                    sync.RWMutex
	recoveryMiddleware       []mux.MiddlewareFunc
	beforeAuthentication     []mux.MiddlewareFunc
	authenticationMiddleware []mux.MiddlewareFunc
	afterAuthentication      []mux.MiddlewareFunc
	rateLimitInstalled       bool
}

func (s *postroutingMiddlewareStack) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		s.mutex.RLock()
		middleware := make([]mux.MiddlewareFunc, 0, len(s.recoveryMiddleware)+len(s.beforeAuthentication)+len(s.authenticationMiddleware)+len(s.afterAuthentication))
		middleware = append(middleware, s.recoveryMiddleware...)
		middleware = append(middleware, s.beforeAuthentication...)
		middleware = append(middleware, s.authenticationMiddleware...)
		middleware = append(middleware, s.afterAuthentication...)
		s.mutex.RUnlock()

		handler := next
		for index := len(middleware) - 1; index >= 0; index-- {
			handler = middleware[index](handler)
		}
		handler.ServeHTTP(response, request)
	})
}

func (s *postroutingMiddlewareStack) AppendAfterAuthentication(middleware ...mux.MiddlewareFunc) {
	s.mutex.Lock()
	s.afterAuthentication = append(s.afterAuthentication, middleware...)
	s.mutex.Unlock()
}

func (s *postroutingMiddlewareStack) AppendRecovery(middleware ...mux.MiddlewareFunc) {
	s.mutex.Lock()
	s.recoveryMiddleware = append(s.recoveryMiddleware, middleware...)
	s.mutex.Unlock()
}

func (s *postroutingMiddlewareStack) AppendAuthentication(middleware ...mux.MiddlewareFunc) {
	s.mutex.Lock()
	s.authenticationMiddleware = append(s.authenticationMiddleware, middleware...)
	s.mutex.Unlock()
}

func (s *postroutingMiddlewareStack) EnsureMatchedRouteRateLimit(factory func() mux.MiddlewareFunc) error {
	if factory == nil {
		return fmt.Errorf("rate limit middleware factory is nil")
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.rateLimitInstalled {
		return nil
	}

	rateLimitMiddleware := factory()
	if rateLimitMiddleware == nil {
		return fmt.Errorf("rate limit middleware factory returned nil")
	}
	s.beforeAuthentication = append(s.beforeAuthentication, rateLimitMiddleware)

	s.rateLimitInstalled = true
	return nil
}

// Route represents a route to a http.Handler. The handler is stored, wrapped by a middleware.Wrapper struct to allow
// for easier middleware registration that may be unique for each route.
type Route struct {
	handler    *middleware.Wrapper
	mux        *mux.Route
	authorizer auth.Authorizer

	// auditExclusions is the router's set of route templates excluded from endpoint auditing.
	auditExclusions *auditExclusions
}

// ExcludeFromAudit opts this route out of endpoint auditing. Use it only for the routes BHADR-0056 lists as excluded:
// high-frequency polling, collector traffic and non-API routes. Every other route is audited.
func (s *Route) ExcludeFromAudit() *Route {
	if routeTemplate, err := s.mux.GetPathTemplate(); err != nil {
		panic(fmt.Sprintf("router: excluding a route from audit requires a path template: %v", err))
	} else {
		s.auditExclusions.add(routeTemplate)
	}

	return s
}

func (s *Route) Queries(pairs ...string) *Route {
	s.mux.Queries(pairs...)
	return s
}

func (s *Route) Methods(methods ...string) *Route {
	s.mux.Methods(methods...)
	return s
}

func (s *Route) Use(middleware ...mux.MiddlewareFunc) {
	s.handler.Use(middleware...)
}

// TrackMetrics marks the route for per-handler API request metrics.
func (s *Route) TrackMetrics() *Route {
	s.mux.Handler(middleware.TrackMetrics(s.mux.GetHandler()))
	return s
}

func (s *Route) RequireAuth() *Route {
	return s.RequirePermissions()
}

// Ensure that the requestor has all of the listed permissions
func (s *Route) RequirePermissions(permissions ...model.Permission) *Route {
	s.handler.Use(middleware.PermissionsCheckAll(s.authorizer, permissions...))
	return s
}

// Ensure that the requestor has at least one of the listed permissions
func (s *Route) RequireAtLeastOnePermission(permissions ...model.Permission) *Route {
	s.handler.Use(middleware.PermissionsCheckAtLeastOne(s.authorizer, permissions...))
	return s
}

func (s *Route) AuthorizeUserManagementAccess() *Route {
	s.handler.Use(middleware.AuthorizeAuthManagementAccess(auth.Permissions(), s.authorizer))
	return s
}

func (s *Route) RequireUserId() *Route {
	s.handler.Use(middleware.RequireUserId())
	return s
}

// SupportsETAC wraps the ETAC middleware which allows or denies a user access to an environment (domainid, tenantid), when it is used in a route's path parameter
func (s *Route) SupportsETAC(db database.Database, dogTagsService dogtags.Service) *Route {
	s.handler.Use(middleware.SupportsETACMiddleware(db, dogTagsService))
	return s
}

func (s *Route) RequireAllEnvironmentAccess(dogTagsService dogtags.Service) *Route {
	s.handler.Use(middleware.RequireAllEnvironmentAccessMiddleware(dogTagsService))
	return s
}

// featureFlag is the minimal interface for a feature flag, it is not to be exported from this pkg
type featureFlag interface {
	IsEnabled(ctx context.Context, key string) (bool, error)
}

func (s *Route) CheckFeatureFlag(ff featureFlag, flagKey string) *Route {
	s.handler.Use(middleware.FeatureFlagMiddleware(ff, flagKey))
	return s
}

// WithFilters wires the query parameter filter middleware onto the route, validating any filters against
// the supplied params.Filterable definition and enriching the request context with the parsed filters.
// Query parameters named in additionalIgnoredParameters are skipped during filter parsing.
func (s *Route) WithFilters(filterable params.Filterable, additionalIgnoredParameters ...string) *Route {
	s.handler.Use(middleware.FilterMiddleware(filterable, additionalIgnoredParameters...))
	return s
}

// WithSort wires the query parameter sort middleware onto the route, validating any sort columns against
// the supplied params.Sortable definition and enriching the request context with the parsed sort items.
func (s *Route) WithSort(sortable params.Sortable) *Route {
	s.handler.Use(middleware.SortMiddleware(sortable))
	return s
}

// WithPaging wires the paging middleware onto the route, parsing the skip and limit query parameters
// according to the supplied params.PagingConfig and enriching the request context with the parsed values.
func (s *Route) WithPaging(config params.PagingConfig) *Route {
	s.handler.Use(middleware.PagingMiddleware(config))
	return s
}

func NewRouter(cfg config.Configuration, authorizer auth.Authorizer, contentSecurityPolicy string) Router {
	muxRouter := mux.NewRouter()
	muxRouter.Use(middleware.EnsureRequestBodyClosed())
	muxRouter.Use(middleware.SecureHandlerMiddleware(cfg, contentSecurityPolicy))
	postroutingMiddleware := &postroutingMiddlewareStack{}
	muxRouter.Use(postroutingMiddleware.Middleware)

	return Router{
		mux:                   muxRouter,
		authorizer:            authorizer,
		postroutingMiddleware: postroutingMiddleware,
		auditExclusions:       &auditExclusions{routeTemplates: map[string]struct{}{}},
	}
}

// IsAuditExcluded reports whether the route registered with routeTemplate opted out of endpoint auditing with
// ExcludeFromAudit.
func (s Router) IsAuditExcluded(routeTemplate string) bool {
	return s.auditExclusions.contains(routeTemplate)
}

// UsePostrouting appends middleware after authentication in the matched-route
// chain. It only runs when a registered route matches the request.
func (s Router) UsePostrouting(middleware ...mux.MiddlewareFunc) {
	s.postroutingMiddleware.AppendAfterAuthentication(middleware...)
}

// Authorizer returns the configured authorization policy.
func (s Router) Authorizer() auth.Authorizer {
	return s.authorizer
}

// UsePanicRecovery registers post-routing middleware that wraps all subsequent
// post-routing stages, including rate limiting and authentication.
func (s Router) UsePanicRecovery(middleware ...mux.MiddlewareFunc) {
	s.postroutingMiddleware.AppendRecovery(middleware...)
}

// UseAuthenticationMiddleware registers post-routing authentication middleware.
func (s Router) UseAuthenticationMiddleware(middleware ...mux.MiddlewareFunc) {
	s.postroutingMiddleware.AppendAuthentication(middleware...)
}

// EnsureMatchedRouteRateLimit installs a single matched-route rate limiter
// before authentication. Repeated calls are safe so shared registries can
// enforce the same invariant without stacking duplicate limiters.
func (s Router) EnsureMatchedRouteRateLimit(factory func() mux.MiddlewareFunc) error {
	if s.postroutingMiddleware == nil {
		return fmt.Errorf("router is not initialized")
	}

	return s.postroutingMiddleware.EnsureMatchedRouteRateLimit(factory)
}

// UsePrerouting appends all of the given mux.MiddlewareFunc instances to this router's pre-route middleware execution
// chain. Pre-route means that this middleware will only be executed for each request regardless of whether or not it
// matches to a valid route.
func (s *Router) UsePrerouting(middleware ...mux.MiddlewareFunc) {
	s.globalMiddleware = append(s.globalMiddleware, middleware...)
}

// WithRouteMiddleware registers a middleware factory that is invoked once per
// route created by register, so each route receives its own middleware
// instance (e.g. an independent rate-limit bucket) rather than a shared one.
func (s *Router) WithRouteMiddleware(middlewareFactory func() mux.MiddlewareFunc, register func() error) error {
	previousFactories := s.routeMiddlewareFactories
	s.routeMiddlewareFactories = append(append([]func() mux.MiddlewareFunc{}, previousFactories...), middlewareFactory)
	defer func() {
		s.routeMiddlewareFactories = previousFactories
	}()

	return register()
}

func (s Router) buildRouteMiddleware() []mux.MiddlewareFunc {
	instances := make([]mux.MiddlewareFunc, 0, len(s.routeMiddlewareFactories))
	for _, factory := range s.routeMiddlewareFactories {
		instances = append(instances, factory())
	}
	return instances
}

// MuxRouter returns the underlying *mux.Router. It is intended for pre-route middleware that needs to resolve the
// matched route template without dispatching the request, e.g. the Prometheus metrics middleware.
func (s Router) MuxRouter() *mux.Router {
	return s.mux
}

func (s Router) Handler() http.Handler {
	var handlerCursor http.Handler = s.mux

	// Wrap the cursor with the middleware in reverse
	for idx := len(s.globalMiddleware) - 1; idx >= 0; idx-- {
		handlerCursor = s.globalMiddleware[idx](handlerCursor)
	}

	return handlerCursor
}

func (s Router) PathPrefix(template string, handler http.Handler) *Route {
	middlewareWrapper := middleware.NewWrapper(handler)
	middlewareWrapper.UseBefore(s.buildRouteMiddleware()...)

	return &Route{
		handler:         middlewareWrapper,
		mux:             s.mux.PathPrefix(template).Handler(middlewareWrapper),
		auditExclusions: s.auditExclusions,
	}
}

func (s Router) HandleFunc(template string, handlerFunc func(http.ResponseWriter, *http.Request)) *Route {
	middlewareWrapper := middleware.NewWrapper(http.HandlerFunc(handlerFunc))
	middlewareWrapper.UseBefore(s.buildRouteMiddleware()...)

	return &Route{
		handler:         middlewareWrapper,
		mux:             s.mux.Handle(template, middlewareWrapper),
		authorizer:      s.authorizer,
		auditExclusions: s.auditExclusions,
	}
}

func (s Router) GET(template string, handlerFunc func(http.ResponseWriter, *http.Request)) *Route {
	return s.HandleFunc(template, handlerFunc).Methods(http.MethodGet)
}

func (s Router) PUT(template string, handlerFunc func(http.ResponseWriter, *http.Request)) *Route {
	return s.HandleFunc(template, handlerFunc).Methods(http.MethodPut)
}

func (s Router) POST(template string, handlerFunc func(http.ResponseWriter, *http.Request)) *Route {
	return s.HandleFunc(template, handlerFunc).Methods(http.MethodPost)
}

func (s Router) DELETE(template string, handlerFunc func(http.ResponseWriter, *http.Request)) *Route {
	return s.HandleFunc(template, handlerFunc).Methods(http.MethodDelete)
}

func (s Router) PATCH(template string, handlerFunc func(http.ResponseWriter, *http.Request)) *Route {
	return s.HandleFunc(template, handlerFunc).Methods(http.MethodPatch)
}

func (s *Route) Name(name string) *Route {
	s.mux.Name(name)
	return s
}
