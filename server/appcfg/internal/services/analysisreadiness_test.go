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

package services_test

import (
	"encoding/json"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/database/types"
	legacyappcfg "github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	"github.com/specterops/bloodhound/server/appcfg/internal/services"
	"github.com/specterops/bloodhound/server/appcfg/internal/services/mocks"
	"github.com/stretchr/testify/require"
)

// TestAnalysisReadinessParameterValidation checks that both parameter registries accept the defaults and
// boundary values, and reject out-of-range, mistyped, unknown and missing fields the same way.
func TestAnalysisReadinessParameterValidation(t *testing.T) {
	t.Parallel()

	var service = services.NewService(mocks.NewMockDatabase(t), mocks.NewMockAuditor(t))

	require.True(t, service.IsAPIAllowedKey(services.AnalysisReadinessKey))
	require.Equal(t, string(legacyappcfg.AnalysisReadinessKey), string(services.AnalysisReadinessKey))

	for _, test := range []struct {
		name  string
		field string
		value any
		valid bool
	}{
		{name: "defaults", valid: true},
		{name: "both steps disabled", field: "recheck_enabled", value: false, valid: true},
		{name: "minimum passes", field: "recheck_max_passes", value: 1, valid: true},
		{name: "maximum passes", field: "recheck_max_passes", value: 10, valid: true},
		{name: "zero recheck budget", field: "recheck_max_seconds", value: 0, valid: true},
		{name: "maximum recheck budget", field: "recheck_max_seconds", value: 1800, valid: true},
		{name: "maximum settle cap", field: "settle_max_seconds", value: 600, valid: true},
		{name: "zero ratio", field: "settle_analysis_ratio", value: 0, valid: true},
		{name: "whole ratio", field: "recheck_analysis_ratio", value: 1, valid: true},
		{name: "zero passes", field: "recheck_max_passes", value: 0},
		{name: "too many passes", field: "recheck_max_passes", value: 11},
		{name: "negative recheck budget", field: "recheck_max_seconds", value: -1},
		{name: "large recheck budget", field: "recheck_max_seconds", value: 1801},
		{name: "negative settle cap", field: "settle_max_seconds", value: -1},
		{name: "settle cap above hard limit", field: "settle_max_seconds", value: 601},
		{name: "negative recheck ratio", field: "recheck_analysis_ratio", value: -0.1},
		{name: "settle ratio above one", field: "settle_analysis_ratio", value: 1.5},
		{name: "string ratio", field: "recheck_analysis_ratio", value: "0.25"},
		{name: "fractional passes", field: "recheck_max_passes", value: 1.5},
		{name: "string seconds", field: "settle_max_seconds", value: "300"},
		{name: "string enabled", field: "settle_enabled", value: "true"},
		{name: "unknown", field: "unknown", value: 1},
		{name: "missing", field: "settle_max_seconds", value: "remove"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var (
				fields = map[string]any{
					"recheck_enabled":        true,
					"recheck_max_passes":     3,
					"recheck_max_seconds":    900,
					"recheck_analysis_ratio": 0.25,
					"settle_enabled":         true,
					"settle_max_seconds":     300,
					"settle_analysis_ratio":  0.25,
				}
				object types.JSONBObject
			)

			if test.field != "" {
				fields[test.field] = test.value
			}

			if test.name == "missing" {
				delete(fields, test.field)
			}

			encoded, err := json.Marshal(fields)
			require.NoError(t, err)
			require.NoError(t, json.Unmarshal(encoded, &object))

			legacyParameter := legacyappcfg.Parameter{Key: legacyappcfg.AnalysisReadinessKey, Value: object}
			if test.valid {
				require.Nil(t, service.ValidateValue(services.AnalysisReadinessKey, object))
				require.Nil(t, legacyParameter.Validate())
			} else {
				require.NotEmpty(t, service.ValidateValue(services.AnalysisReadinessKey, object))
				require.NotEmpty(t, legacyParameter.Validate())
			}
		})
	}
}
