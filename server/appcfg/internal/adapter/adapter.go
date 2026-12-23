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

package adapter

import (
	"context"

	"github.com/specterops/bloodhound/server/appcfg/internal/services"
)

type ConfigurationAdapter struct {
	reader *services.Reader
}

func NewConfigurationAdapter(reader *services.Reader) *ConfigurationAdapter {
	if reader == nil {
		panic("appcfg: adapter requires a non-nil configuration reader")
	}

	return &ConfigurationAdapter{reader: reader}
}

func (s *ConfigurationAdapter) GetConfigScheduledAnalysis(ctx context.Context) (services.ScheduledAnalysisParameter, error) {
	return s.reader.GetConfig[services.ScheduledAnalysisParameter](ctx, services.ScheduledAnalysis)
}

func (s *ConfigurationAdapter) GetConfigAPITokens(ctx context.Context) (services.APITokensParameter, error) {
	return s.reader.GetConfig[services.APITokensParameter](ctx, services.APITokens)
}

func (s *ConfigurationAdapter) GetConfigAPITokenExpiration(ctx context.Context) (services.APITokenExpirationParameter, error) {
	return s.reader.GetConfig[services.APITokenExpirationParameter](ctx, services.APITokenExpiration)
}

// GetConfigSelfUpdate returns the tenant's self-update setting, or the default (manual) and an error when it
// cannot be read.
func (s *ConfigurationAdapter) GetConfigSelfUpdate(ctx context.Context) (services.SelfUpdateParameter, error) {
	return s.reader.GetConfig[services.SelfUpdateParameter](ctx, services.SelfUpdateKey)
}
