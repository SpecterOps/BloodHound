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
	"encoding/json"
	"flag"
	"net/http"
	"os"
	"testing"

	"github.com/specterops/bloodhound/packages/go/openapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// auditActionsSnapshotPath is the checked-in file listing the audit action of every documented operation.
const auditActionsSnapshotPath = "audit_actions.snapshot.json"

// updateSnapshot rewrites the audit actions snapshot from the current spec instead of comparing against it.
var updateSnapshot = flag.Bool("update", false, "rewrite "+auditActionsSnapshotPath+" from the current OpenAPI document")

func TestActionFromSummary(t *testing.T) {
	assert.Equal(t, "UpdateSSOProvider", openapi.ActionFromSummary("Update SSO Provider"))
}

func TestCheckSummary(t *testing.T) {
	testCases := []struct {
		name      string
		operation openapi.Operation
		wantValid bool
	}{
		{
			name:      "valid write summary",
			operation: openapi.Operation{Method: http.MethodPatch, Route: "/api/v2/sso-providers/{sso_provider_id}", Summary: "Update SSO Provider"},
			wantValid: true,
		},
		{
			name:      "read verb on POST is allowed",
			operation: openapi.Operation{Method: http.MethodPost, Route: "/api/v2/asset-group-tags/search", Summary: "Search Asset Group Tags"},
			wantValid: true,
		},
		{
			name:      "action verb on DELETE is allowed",
			operation: openapi.Operation{Method: http.MethodDelete, Route: "/api/v2/bloodhound-users/{user_id}/secret", Summary: "Expire User Secret"},
			wantValid: true,
		},
		{
			name:      "empty summary",
			operation: openapi.Operation{Method: http.MethodGet, Route: "/api/v2/self", Summary: ""},
		},
		{
			name:      "verb not in list",
			operation: openapi.Operation{Method: http.MethodPost, Route: "/api/v2/jobs/start", Summary: "Notify Job Start"},
		},
		{
			name:      "write verb on GET",
			operation: openapi.Operation{Method: http.MethodGet, Route: "/api/v2/self", Summary: "Update Self"},
		},
		{
			name:      "read verb on DELETE",
			operation: openapi.Operation{Method: http.MethodDelete, Route: "/api/v2/self", Summary: "Get Self"},
		},
		{
			name:      "lower case word",
			operation: openapi.Operation{Method: http.MethodGet, Route: "/api/v2/self", Summary: "Get self"},
		},
		{
			name:      "article",
			operation: openapi.Operation{Method: http.MethodGet, Route: "/api/v2/users/{user_id}", Summary: "Get A User"},
		},
		{
			name:      "punctuation",
			operation: openapi.Operation{Method: http.MethodGet, Route: "/api/v2/self", Summary: "Get Self."},
		},
		{
			name:      "double space",
			operation: openapi.Operation{Method: http.MethodGet, Route: "/api/v2/self", Summary: "Get  Self"},
		},
		{
			name:      "too many words",
			operation: openapi.Operation{Method: http.MethodGet, Route: "/api/v2/self", Summary: "Get One Two Three Four Five Six Seven Eight"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			problems := openapi.CheckSummary(testCase.operation)

			if testCase.wantValid {
				assert.Empty(t, problems)
			} else {
				assert.NotEmpty(t, problems)
			}
		})
	}
}

func TestCheckSummariesRejectsDuplicateActions(t *testing.T) {
	operations := []openapi.Operation{
		{Method: http.MethodPut, Route: "/api/v2/analysis", Summary: "Start Analysis"},
		{Method: http.MethodPut, Route: "/api/v2/attack-paths", Summary: "Start Analysis"},
	}

	assert.Len(t, openapi.CheckSummaries(operations), 1)
}

// TestDocumentedSummaries checks every summary in the embedded OpenAPI document against the summary rules.
func TestDocumentedSummaries(t *testing.T) {
	operations, err := openapi.Operations()
	require.NoError(t, err)
	require.NotEmpty(t, operations)

	for _, problem := range openapi.CheckSummaries(operations) {
		t.Error(problem)
	}
}

// TestAuditActionsSnapshot fails when an operation's audit action differs from the checked-in snapshot, so that a
// renamed action is a deliberate, reviewed change. Run with -update to rewrite the snapshot.
func TestAuditActionsSnapshot(t *testing.T) {
	var (
		actionsByKey  = map[string]string{}
		snapshotByKey = map[string]string{}
	)

	operations, err := openapi.Operations()
	require.NoError(t, err)

	for _, operation := range operations {
		actionsByKey[operation.Key()] = operation.Action()
	}

	if *updateSnapshot {
		content, err := json.MarshalIndent(actionsByKey, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(auditActionsSnapshotPath, append(content, '\n'), 0o644))

		return
	}

	content, err := os.ReadFile(auditActionsSnapshotPath)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(content, &snapshotByKey))

	for key, action := range actionsByKey {
		if snapshotAction, isInSnapshot := snapshotByKey[key]; !isInSnapshot {
			t.Errorf("%s: new action %q is not in the snapshot", key, action)
		} else if snapshotAction != action {
			t.Errorf("%s: action changed from %q to %q", key, snapshotAction, action)
		}
	}

	for key, snapshotAction := range snapshotByKey {
		if _, isDocumented := actionsByKey[key]; !isDocumented {
			t.Errorf("%s: action %q is in the snapshot but no longer documented", key, snapshotAction)
		}
	}

	if t.Failed() {
		t.Log("If these changes are intended, run `go test ./packages/go/openapi -run TestAuditActionsSnapshot -update`, commit " + auditActionsSnapshotPath + " and add a changelog entry for each changed action.")
	}
}
