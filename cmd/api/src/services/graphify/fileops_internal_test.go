// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
package graphify

import (
	jsonv2 "encoding/json/v2"
	"fmt"
	"testing"

	"github.com/specterops/bloodhound/packages/go/ein"
	"github.com/stretchr/testify/assert"
)

// assertFastPathAccepts requires encoding/json/v2 to decode into T with ingestFastOptions. A type it rejects (a
// struct with conflicting field names, for one) would make IngestDecoder fall back to encoding/json for every
// object of that type, silently losing the fast path.
func assertFastPathAccepts[T any](t *testing.T) {
	t.Helper()

	var target T
	assert.NoError(t, jsonv2.Unmarshal([]byte(`{}`), &target, ingestFastOptions), fmt.Sprintf("%T", target))
}

func TestIngestFastOptionsAcceptIngestTypes(t *testing.T) {
	t.Parallel()

	assertFastPathAccepts[ein.Computer](t)
	assertFastPathAccepts[ein.User](t)
	assertFastPathAccepts[ein.Group](t)
	assertFastPathAccepts[ein.Domain](t)
	assertFastPathAccepts[ein.GPO](t)
	assertFastPathAccepts[ein.OU](t)
	assertFastPathAccepts[ein.Container](t)
	assertFastPathAccepts[ein.Session](t)
	assertFastPathAccepts[ein.AIACA](t)
	assertFastPathAccepts[ein.RootCA](t)
	assertFastPathAccepts[ein.EnterpriseCA](t)
	assertFastPathAccepts[ein.NTAuthStore](t)
	assertFastPathAccepts[ein.CertTemplate](t)
	assertFastPathAccepts[ein.IssuancePolicy](t)
	assertFastPathAccepts[ein.Site](t)
	assertFastPathAccepts[ein.SiteServer](t)
	assertFastPathAccepts[ein.SiteSubnet](t)
	assertFastPathAccepts[ein.GenericNode](t)
	assertFastPathAccepts[ein.GenericEdge](t)
	assertFastPathAccepts[AzureBase](t)
}
