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
	"strconv"

	"github.com/huandu/go-sqlbuilder"
	"github.com/specterops/bloodhound/packages/go/params"
)

// FilterOverride builds the predicate for a filter on one field. compare is the comparison the filter's
// operator selected, such as cond.Equal; call it with a converted value, or return another predicate.
type FilterOverride func(cond *sqlbuilder.Cond, column string, filter params.Filter, compare func(column string, value any) string) (string, error)

// OverrideParsed returns a FilterOverride that converts the filter value with parse, then applies the
// operator's comparison.
func OverrideParsed[T any](parse func(value string) (T, error)) FilterOverride {
	return func(_ *sqlbuilder.Cond, column string, filter params.Filter, compare func(column string, value any) string) (string, error) {
		if value, err := parse(filter.Value); err != nil {
			return "", err
		} else {
			return compare(column, value), nil
		}
	}
}

// OverrideHasValue treats a boolean filter value as whether column has a value: true matches IS NOT NULL and
// false matches IS NULL. NotEquals inverts the value; other operators compare as Equals.
func OverrideHasValue(cond *sqlbuilder.Cond, column string, filter params.Filter, _ func(column string, value any) string) (string, error) {
	if isSet, err := strconv.ParseBool(filter.Value); err != nil {
		return "", err
	} else if isSet != (filter.Operator == params.NotEquals) {
		return cond.IsNotNull(column), nil
	} else {
		return cond.IsNull(column), nil
	}
}
