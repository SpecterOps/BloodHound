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

package services

//go:generate go tool mockery

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrNotFound indicates that no asset group with the given ID was found.
var ErrNotFound = errors.New("asset group not found")

// AssetGroupSelector is a rule that adds members to an AssetGroup.
type AssetGroupSelector struct {
	ID             int32
	AssetGroupID   int32
	Name           string
	Selector       string
	SystemSelector bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      sql.NullTime
}

// AssetGroup is a named set of assets defined by its selectors.
type AssetGroup struct {
	ID          int32
	Name        string
	Tag         string
	SystemGroup bool
	Selectors   []AssetGroupSelector
	MemberCount int
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   sql.NullTime
}

// Database describes the persistence capabilities the asset groups Service requires.
// Implementations translate driver not-found errors into ErrNotFound.
type Database interface {
	GetAssetGroup(ctx context.Context, id int32) (AssetGroup, error)
}

// Service implements the asset group use cases on top of a Database implementation.
type Service struct {
	db Database
}

// NewService constructs a Service backed by the supplied Database implementation.
func NewService(databaseInterface Database) *Service {
	if databaseInterface == nil {
		panic("asset-groups: service requires a non-nil Database")
	}

	return &Service{db: databaseInterface}
}

func (s *Service) GetAssetGroup(ctx context.Context, id int32) (AssetGroup, error) {
	return s.db.GetAssetGroup(ctx, id)
}
