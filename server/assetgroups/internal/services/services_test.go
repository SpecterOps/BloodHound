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
	"context"
	"errors"
	"testing"
	"time"

	"github.com/specterops/bloodhound/server/assetgroups/internal/services"
	"github.com/specterops/bloodhound/server/assetgroups/internal/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serviceMocks bundles the generated mocks the Service depends on so tests can
// construct a service and set expectations through a single value.
type serviceMocks struct {
	database *mocks.MockDatabase
}

// newServiceUnderTest builds a Service backed by freshly-created mocks, returning
// both so callers can wire expectations on the mocks and exercise the service.
func newServiceUnderTest(t *testing.T) (*services.Service, serviceMocks) {
	t.Helper()
	var (
		m = serviceMocks{
			database: mocks.NewMockDatabase(t),
		}
		svc = services.NewService(m.database)
	)
	return svc, m
}

func TestNewService(t *testing.T) {
	t.Parallel()

	svc, _ := newServiceUnderTest(t)
	assert.NotNil(t, svc)
}

func TestNewService_NilDatabasePanic(t *testing.T) {
	t.Parallel()

	assert.PanicsWithValue(t, "asset-groups: service requires a non-nil Database", func() {
		services.NewService(nil)
	})
}

func TestService_GetAssetGroup(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx context.Context
		id  int32
	}
	type want struct {
		assetGroup services.AssetGroup
		err        error
	}

	var (
		unexpectedErr = errors.New("connection refused")
		createdAt     = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		expectedGroup = services.AssetGroup{
			ID:          3,
			Name:        "Tier Zero",
			Tag:         "admin_tier_0",
			SystemGroup: true,
			MemberCount: 7,
			CreatedAt:   createdAt,
			UpdatedAt:   createdAt,
			Selectors: []services.AssetGroupSelector{
				{ID: 11, AssetGroupID: 3, Name: "domain admins", Selector: "S-1-5-21-1-512", SystemSelector: true, CreatedAt: createdAt, UpdatedAt: createdAt},
			},
		}
	)

	tests := []struct {
		name       string
		args       args
		setupMocks func(m serviceMocks)
		want       want
	}{
		{
			name: "Success: returns the asset group from the database",
			args: args{ctx: context.Background(), id: 3},
			setupMocks: func(m serviceMocks) {
				m.database.EXPECT().GetAssetGroup(context.Background(), int32(3)).Return(expectedGroup, nil)
			},
			want: want{assetGroup: expectedGroup},
		},
		{
			name: "Error: propagates the not-found sentinel",
			args: args{ctx: context.Background(), id: 3},
			setupMocks: func(m serviceMocks) {
				m.database.EXPECT().GetAssetGroup(context.Background(), int32(3)).Return(services.AssetGroup{}, services.ErrNotFound)
			},
			want: want{err: services.ErrNotFound},
		},
		{
			name: "Error: propagates other database errors",
			args: args{ctx: context.Background(), id: 3},
			setupMocks: func(m serviceMocks) {
				m.database.EXPECT().GetAssetGroup(context.Background(), int32(3)).Return(services.AssetGroup{}, unexpectedErr)
			},
			want: want{err: unexpectedErr},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, m := newServiceUnderTest(t)
			tt.setupMocks(m)

			got, err := svc.GetAssetGroup(tt.args.ctx, tt.args.id)
			if tt.want.err != nil {
				assert.ErrorIs(t, err, tt.want.err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.want.assetGroup, got)
			}
		})
	}
}
