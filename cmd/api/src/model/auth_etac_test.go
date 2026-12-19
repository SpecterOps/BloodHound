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

package model_test

import (
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/stretchr/testify/require"
)

func TestUser_HasAllEnvironments(t *testing.T) {
	testCases := []struct {
		name     string
		user     model.User
		expected bool
	}{
		{name: "no roles and all environments disabled", user: model.User{}, expected: false},
		{name: "no roles and all environments enabled", user: model.User{AllEnvironments: true}, expected: true},
		{name: "Read-Only and all environments disabled", user: model.User{Roles: model.Roles{{Name: model.RoleReadOnly}}}, expected: false},
		{name: "User and all environments disabled", user: model.User{Roles: model.Roles{{Name: model.RoleUser}}}, expected: false},
		{name: "User and all environments enabled", user: model.User{Roles: model.Roles{{Name: model.RoleUser}}, AllEnvironments: true}, expected: true},
		{name: "Administrator and all environments disabled", user: model.User{Roles: model.Roles{{Name: model.RoleAdministrator}}}, expected: true},
		{name: "Power User and all environments disabled", user: model.User{Roles: model.Roles{{Name: model.RolePowerUser}}}, expected: true},
		{name: "Auditor and all environments disabled", user: model.User{Roles: model.Roles{{Name: model.RoleAuditor}}}, expected: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.expected, testCase.user.HasAllEnvironments())
		})
	}
}
