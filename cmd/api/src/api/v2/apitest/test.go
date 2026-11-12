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

package apitest

import (
	"context"
	"log/slog"
	"os"

	"github.com/open-feature/go-sdk/openfeature"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	apimocks "github.com/specterops/bloodhound/cmd/api/src/api/mocks"
	"github.com/specterops/bloodhound/cmd/api/src/api/v2/auth"
	authPkg "github.com/specterops/bloodhound/cmd/api/src/auth"
	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/specterops/bloodhound/cmd/api/src/database/mocks"
	mocks_graph "github.com/specterops/bloodhound/cmd/api/src/queries/mocks"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	"github.com/specterops/bloodhound/server/alerts"
	"go.uber.org/mock/gomock"
)

type defaultFeatureFlags struct{}

func (s defaultFeatureFlags) BooleanValue(_ context.Context, _ string, defaultValue bool, _ openfeature.EvaluationContext, _ ...openfeature.Option) (bool, error) {
	return defaultValue, nil
}

func NewAuthManagementResource(mockCtrl *gomock.Controller) (auth.ManagementResource, *mocks.MockDatabase, *mocks_graph.MockGraph) {
	cfg, err := config.NewDefaultConfiguration()
	if err != nil {
		slog.Error("Failed to create default configuration", attr.Error(err))
		os.Exit(1)
	}

	cfg.Crypto.Argon2.NumIterations = 1
	cfg.Crypto.Argon2.NumThreads = 1

	mockDB := mocks.NewMockDatabase(mockCtrl)
	mockGraphDB := mocks_graph.NewMockGraph(mockCtrl)
	mockAlertPublisher := alerts.NewAlertEventPublisher()
	resources := auth.NewManagementResource(cfg, mockDB, authPkg.NewAuthorizer(mockDB), api.NewAuthenticator(cfg, mockDB, apimocks.NewMockAuthExtensions(mockCtrl)), mockGraphDB, defaultFeatureFlags{}, mockAlertPublisher)

	return resources, mockDB, mockGraphDB
}
