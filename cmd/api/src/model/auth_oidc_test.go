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

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/stretchr/testify/require"
)

func TestUser_OIDCIdentityIsBound(t *testing.T) {
	var (
		issuer  = null.StringFrom("https://idp.example")
		subject = null.StringFrom("subject")
	)

	require.False(t, model.User{}.OIDCIdentityIsBound())
	require.False(t, model.User{OIDCIssuer: issuer}.OIDCIdentityIsBound())
	require.False(t, model.User{OIDCSubject: subject}.OIDCIdentityIsBound())
	require.True(t, model.User{OIDCIssuer: issuer, OIDCSubject: subject}.OIDCIdentityIsBound())
}

func TestUser_OIDCIdentityMatches(t *testing.T) {
	var (
		issuer  = null.StringFrom("https://idp.example")
		subject = null.StringFrom("subject")
		bound   = model.User{OIDCIssuer: issuer, OIDCSubject: subject}
	)

	for _, test := range []struct {
		name     string
		user     model.User
		issuer   null.String
		subject  null.String
		expected bool
	}{
		{name: "unbound user accepts a verified pair", user: model.User{}, issuer: issuer, subject: subject, expected: true},
		{name: "bound user accepts the same pair", user: bound, issuer: issuer, subject: subject, expected: true},
		{name: "bound user rejects a different subject", user: bound, issuer: issuer, subject: null.StringFrom("other"), expected: false},
		{name: "bound user rejects a different issuer", user: bound, issuer: null.StringFrom("https://other.example"), subject: subject, expected: false},
		{name: "partially bound user rejects a conflicting value", user: model.User{OIDCIssuer: issuer}, issuer: null.StringFrom("https://other.example"), subject: subject, expected: false},
		{name: "partially bound user accepts a matching value", user: model.User{OIDCIssuer: issuer}, issuer: issuer, subject: subject, expected: true},
		{name: "missing verified subject is rejected", user: model.User{}, issuer: issuer, subject: null.String{}, expected: false},
		{name: "empty verified issuer is rejected", user: model.User{}, issuer: null.StringFrom(""), subject: subject, expected: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.expected, test.user.OIDCIdentityMatches(test.issuer, test.subject))
		})
	}
}
