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

package sql

import (
	"github.com/huandu/go-sqlbuilder"
	"github.com/specterops/bloodhound/packages/go/params"
)

// ValidationError reports a filter or sort that cannot be translated into SQL.
type ValidationError struct {
	// Message describes the invalid filter or sort.
	Message string
}

// Error returns the validation message.
func (s *ValidationError) Error() string {
	return s.Message
}

// BuilderOptions configures how BuildParams translates request values into SQL.
type BuilderOptions struct {
	// ColumnAliases maps each filterable or sortable API field to its qualified SQL column. Nil uses
	// field names as columns without checking them; an empty map allows no fields.
	ColumnAliases map[string]string

	// FilterOverrides replaces how filters on an API field become predicates, keyed by API field name.
	// Fields without an entry compare their original string value.
	FilterOverrides map[string]FilterOverride
}

// BuilderInput holds the request values for a list query.
type BuilderInput struct {
	// Filters are keyed by API field name.
	Filters params.Filters

	// Sort lists sorts by API field name, in priority order.
	Sort params.SortItems

	// Skip is the number of rows to skip. Values of zero or less apply no offset.
	Skip int

	// Limit is the maximum number of rows to return. Values of zero or less apply no limit.
	Limit int
}

// BuilderOutput holds the builders that BuildParams changes.
type BuilderOutput struct {
	// SelectBuilder receives the filters, sorts, and pagination.
	SelectBuilder *sqlbuilder.SelectBuilder

	// CountBuilder receives only the filters, so it counts every matching row. Nil skips it, for
	// queries without a count.
	CountBuilder *sqlbuilder.SelectBuilder
}
