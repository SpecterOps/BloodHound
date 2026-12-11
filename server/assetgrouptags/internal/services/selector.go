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

package services

import (
	"errors"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/database/types/null"
)

var (
	ErrDuplicateAssetGroupTagSelectorName    = errors.New("duplicate asset group tag selector name")
	ErrDuplicateAssetGroupTagSelectorRuleKey = errors.New("duplicate asset group tag selector rule key")
	ErrAssetGroupTagSelectorNotFound         = errors.New("asset group tag selector not found")
)

type SelectorAutoCertifyMethod int

const (
	SelectorAutoCertifyMethodDisabled   SelectorAutoCertifyMethod = 0
	SelectorAutoCertifyMethodAllMembers SelectorAutoCertifyMethod = 1
	SelectorAutoCertifyMethodSeedsOnly  SelectorAutoCertifyMethod = 2
)

type SelectorType int

const (
	SelectorTypeObjectId SelectorType = 1
	SelectorTypeCypher   SelectorType = 2
)

type SelectorSeed struct {
	Type  SelectorType
	Value string
}

type AssetGroupTagSelector struct {
	ID              int
	AssetGroupTagId int
	CreatedAt       time.Time
	CreatedBy       string
	UpdatedAt       time.Time
	UpdatedBy       string
	DisabledAt      null.Time
	DisabledBy      null.String
	Name            string
	Description     string
	AutoCertify     SelectorAutoCertifyMethod
	IsDefault       bool
	AllowDisable    bool
	RuleKey         null.String
	ExtensionId     null.Int32
	Seeds           []SelectorSeed
}
