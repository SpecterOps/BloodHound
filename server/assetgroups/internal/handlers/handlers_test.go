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

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/server/assetgroups/internal/handlers"
	"github.com/specterops/bloodhound/server/assetgroups/internal/handlers/mocks"
	"github.com/specterops/bloodhound/server/assetgroups/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withAssetGroupIDVar attaches the {asset_group_id} mux path variable to the supplied
// request so the handler under test can resolve it via mux.Vars.
func withAssetGroupIDVar(request *http.Request, assetGroupID string) *http.Request {
	return mux.SetURLVars(request, map[string]string{api.URIPathVariableAssetGroupID: assetGroupID})
}

// assertErrorMessage returns a body assertion for the single message in an error envelope.
func assertErrorMessage(message string) func(t *testing.T, recorder *httptest.ResponseRecorder) {
	return func(t *testing.T, recorder *httptest.ResponseRecorder) {
		var envelope struct {
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &envelope))
		require.Len(t, envelope.Errors, 1)
		assert.Equal(t, message, envelope.Errors[0].Message)
	}
}

func TestAssetGroupView_JSONView(t *testing.T) {
	t.Parallel()

	type args struct {
		assetGroup services.AssetGroup
	}
	type want struct {
		json string
	}

	var (
		createdAt = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		updatedAt = time.Date(2026, 1, 3, 4, 5, 6, 0, time.UTC)
	)

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "Success: group with selectors keeps the legacy key names",
			args: args{assetGroup: services.AssetGroup{
				ID: 4, Name: "rich-group", Tag: "rich_tag", SystemGroup: false, MemberCount: 3, CreatedAt: createdAt, UpdatedAt: updatedAt,
				Selectors: []services.AssetGroupSelector{
					{ID: 1, AssetGroupID: 4, Name: "selector-one", Selector: "S-1-5-21-1", SystemSelector: true, CreatedAt: createdAt, UpdatedAt: updatedAt},
				},
			}},
			want: want{json: `{"name":"rich-group","tag":"rich_tag","system_group":false,"Selectors":[{"asset_group_id":4,"name":"selector-one","selector":"S-1-5-21-1","system_selector":true,"id":1,"created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-03T04:05:06Z","deleted_at":{"Time":"0001-01-01T00:00:00Z","Valid":false}}],"member_count":3,"id":4,"created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-03T04:05:06Z","deleted_at":{"Time":"0001-01-01T00:00:00Z","Valid":false}}`},
		},
		{
			name: "Success: nil selectors are written as an empty array, not null",
			args: args{assetGroup: services.AssetGroup{ID: 3, Name: "test-group", Tag: "test_tag", CreatedAt: createdAt, UpdatedAt: updatedAt}},
			want: want{json: `{"name":"test-group","tag":"test_tag","system_group":false,"Selectors":[],"member_count":0,"id":3,"created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-03T04:05:06Z","deleted_at":{"Time":"0001-01-01T00:00:00Z","Valid":false}}`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := handlers.BuildAssetGroupView(tt.args.assetGroup).JSONView()
			require.NoError(t, err)
			// Compared as a string so key order and key casing are both pinned.
			require.Equal(t, tt.want.json, string(got))
		})
	}
}

func TestHandlers_GetAssetGroup(t *testing.T) {
	t.Parallel()

	type mock struct {
		assetGroups *mocks.MockAssetGroups
		ctx         context.Context
	}
	type args struct {
		buildRequest func() *http.Request
	}
	type want struct {
		responseCode int
		assertBody   func(t *testing.T, recorder *httptest.ResponseRecorder)
	}

	var (
		unexpectedErr = errors.New("unexpected database failure")
		createdAt     = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		expectedGroup = services.AssetGroup{
			ID:          3,
			Name:        "Tier Zero",
			Tag:         "admin_tier_0",
			SystemGroup: true,
			MemberCount: 2,
			CreatedAt:   createdAt,
			UpdatedAt:   createdAt,
			Selectors: []services.AssetGroupSelector{
				{ID: 11, AssetGroupID: 3, Name: "domain admins", Selector: "S-1-5-21-1-512", SystemSelector: true, CreatedAt: createdAt, UpdatedAt: createdAt},
			},
		}
		buildRequest = func(rawID string) func() *http.Request {
			return func() *http.Request {
				return withAssetGroupIDVar(httptest.NewRequest(http.MethodGet, "/api/v2/asset-groups/"+rawID, nil), rawID)
			}
		}
	)

	tests := []struct {
		name       string
		args       args
		setupMocks func(t *testing.T, m *mock)
		want       want
	}{
		{
			name: "Success: asset group view is returned - 200",
			args: args{buildRequest: buildRequest("3")},
			setupMocks: func(t *testing.T, m *mock) {
				m.assetGroups.EXPECT().GetAssetGroup(m.ctx, int32(3)).Return(expectedGroup, nil)
			},
			want: want{
				responseCode: http.StatusOK,
				assertBody: func(t *testing.T, recorder *httptest.ResponseRecorder) {
					expectedBody, err := json.Marshal(map[string]json.RawMessage{"data": mustJSONView(t, expectedGroup)})
					require.NoError(t, err)
					assert.Equal(t, string(expectedBody), recorder.Body.String())
				},
			},
		},
		{
			name: "Success: out-of-range id wraps around to an int32 like legacy - 200",
			args: args{buildRequest: buildRequest("4294967299")},
			setupMocks: func(t *testing.T, m *mock) {
				m.assetGroups.EXPECT().GetAssetGroup(m.ctx, int32(3)).Return(expectedGroup, nil)
			},
			want: want{responseCode: http.StatusOK},
		},
		{
			name:       "Error: id is not an integer - 400",
			args:       args{buildRequest: buildRequest("not-an-int")},
			setupMocks: func(t *testing.T, m *mock) {},
			want:       want{responseCode: http.StatusBadRequest, assertBody: assertErrorMessage(api.ErrorResponseDetailsIDMalformed)},
		},
		{
			name: "Error: asset group does not exist - 404",
			args: args{buildRequest: buildRequest("3")},
			setupMocks: func(t *testing.T, m *mock) {
				m.assetGroups.EXPECT().GetAssetGroup(m.ctx, int32(3)).Return(services.AssetGroup{}, services.ErrNotFound)
			},
			want: want{responseCode: http.StatusNotFound, assertBody: assertErrorMessage(api.ErrorResponseDetailsResourceNotFound)},
		},
		{
			name: "Error: request times out - 500",
			args: args{buildRequest: buildRequest("3")},
			setupMocks: func(t *testing.T, m *mock) {
				m.assetGroups.EXPECT().GetAssetGroup(m.ctx, int32(3)).Return(services.AssetGroup{}, context.DeadlineExceeded)
			},
			want: want{responseCode: http.StatusInternalServerError, assertBody: assertErrorMessage(api.ErrorResponseRequestTimeout)},
		},
		{
			name: "Error: service fails - 500",
			args: args{buildRequest: buildRequest("3")},
			setupMocks: func(t *testing.T, m *mock) {
				m.assetGroups.EXPECT().GetAssetGroup(m.ctx, int32(3)).Return(services.AssetGroup{}, unexpectedErr)
			},
			want: want{responseCode: http.StatusInternalServerError, assertBody: assertErrorMessage(api.ErrorResponseDetailsInternalServerError)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var (
				request = tt.args.buildRequest()
				m       = &mock{
					assetGroups: mocks.NewMockAssetGroups(t),
					ctx:         request.Context(),
				}
				handler  = handlers.NewHandlersContainer(m.assetGroups)
				recorder = httptest.NewRecorder()
			)
			tt.setupMocks(t, m)
			handler.GetAssetGroup(recorder, request)
			assert.Equal(t, tt.want.responseCode, recorder.Code)
			assert.Equal(t, "application/json", recorder.Header().Get("Content-Type"))
			if tt.want.assertBody != nil {
				tt.want.assertBody(t, recorder)
			}
		})
	}
}

func mustJSONView(t *testing.T, assetGroup services.AssetGroup) []byte {
	t.Helper()

	content, err := handlers.BuildAssetGroupView(assetGroup).JSONView()
	require.NoError(t, err)
	return content
}
