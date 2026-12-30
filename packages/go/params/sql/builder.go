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

// Package sql translates params filters, sorts, and pagination into go-sqlbuilder queries.
package sql

import (
	"fmt"
	"maps"
	"slices"

	"github.com/huandu/go-sqlbuilder"
	"github.com/specterops/bloodhound/packages/go/params"
)

// buildWhereClause translates filters keyed by API field name. Each field's filters form an AND group,
// for filters whose set operator is not FilterOr, and an OR group, for FilterOr filters, and every group
// is ANDed. An OR filter never loosens an AND filter, and filter order within a field does not change
// the result. Sorting fields keeps SQL and argument order deterministic. Null predicates bind no value
// and skip FilterOverrides. A substring match wraps its value in wildcards.
func buildWhereClause(filters params.Filters, options BuilderOptions) (*sqlbuilder.WhereClause, error) {
	var (
		whereClause = sqlbuilder.NewWhereClause()
		cond        = sqlbuilder.NewCond()
	)

	for _, field := range slices.Sorted(maps.Keys(filters)) {
		var (
			andPredicates []string
			orPredicates  []string

			column   = field
			override = options.FilterOverrides[field]
		)

		if options.ColumnAliases != nil {
			if aliasedColumn, ok := options.ColumnAliases[field]; !ok {
				return nil, &ValidationError{Message: fmt.Sprintf("filter references unknown field %q", field)}
			} else {
				column = aliasedColumn
			}
		}

		for _, filter := range filters[field] {
			var (
				predicate string
				compare   func(column string, value any) string
			)

			switch filter.Operator {
			case params.IsNull:
				predicate = cond.IsNull(column)
			case params.IsNotNull:
				predicate = cond.IsNotNull(column)
			case params.Equals:
				if filter.Value == "null" {
					predicate = cond.IsNull(column)
				} else {
					compare = cond.Equal
				}
			case params.NotEquals:
				if filter.Value == "null" {
					predicate = cond.IsNotNull(column)
				} else {
					compare = cond.NotEqual
				}
			case params.GreaterThan:
				compare = cond.GreaterThan
			case params.GreaterThanOrEquals:
				compare = cond.GreaterEqualThan
			case params.LessThan:
				compare = cond.LessThan
			case params.LessThanOrEquals:
				compare = cond.LessEqualThan
			case params.ApproximatelyEquals:
				compare = func(column string, value any) string {
					return cond.ILike(column, "%"+fmt.Sprint(value)+"%")
				}
			default:
				return nil, &ValidationError{Message: fmt.Sprintf("invalid operator \"%s\"", filter.Operator)}
			}

			// Null predicates already set predicate and leave compare nil.
			if compare != nil {
				if override == nil {
					predicate = compare(column, filter.Value)
				} else if overriddenPredicate, err := override(cond, column, filter, compare); err != nil {
					return nil, fmt.Errorf("%s: %w", field, err)
				} else {
					predicate = overriddenPredicate
				}
			}

			if filter.SetOperator == params.FilterOr {
				orPredicates = append(orPredicates, predicate)
			} else {
				andPredicates = append(andPredicates, predicate)
			}
		}

		if len(andPredicates) > 0 {
			whereClause.AddWhereExpr(cond.Args, andPredicates...)
		}
		if len(orPredicates) > 0 {
			whereClause.AddWhereExpr(cond.Args, cond.Or(orPredicates...))
		}
	}

	return whereClause, nil
}

// buildOrderByClause returns the ORDER BY columns for sorts in priority order, resolving each field
// through columnAliases. A nil columnAliases uses field names as columns, and a field missing from a
// non-nil columnAliases is rejected. Any direction other than Descending sorts ascending.
func buildOrderByClause(sorts params.SortItems, columnAliases map[string]string) ([]string, error) {
	orderByColumns := make([]string, 0, len(sorts))
	for _, sortItem := range sorts {
		column := sortItem.Field
		if columnAliases != nil {
			if aliasedColumn, ok := columnAliases[sortItem.Field]; !ok {
				return nil, &ValidationError{Message: fmt.Sprintf("sort references unknown field %q", sortItem.Field)}
			} else {
				column = aliasedColumn
			}
		}

		if sortItem.Direction == params.Descending {
			orderByColumns = append(orderByColumns, column+" DESC")
		} else {
			orderByColumns = append(orderByColumns, column+" ASC")
		}
	}

	return orderByColumns, nil
}

// BuildParams applies the input's filters to both output builders, skipping a nil output.CountBuilder,
// and its sorts and pagination to output.SelectBuilder only, so the count covers every matching row.
// Sorts are applied as given, so callers supply any default ordering. Every returned error is an input
// error, so callers wrap it in their slice's invalid-input sentinel.
func BuildParams(input BuilderInput, output BuilderOutput, options BuilderOptions) error {
	if len(input.Filters) > 0 {
		if whereClause, err := buildWhereClause(input.Filters, options); err != nil {
			return err
		} else {
			output.SelectBuilder.AddWhereClause(whereClause)

			if output.CountBuilder != nil {
				output.CountBuilder.AddWhereClause(whereClause)
			}
		}
	}

	if len(input.Sort) > 0 {
		if orderByColumns, err := buildOrderByClause(input.Sort, options.ColumnAliases); err != nil {
			return err
		} else {
			output.SelectBuilder.OrderBy(orderByColumns...)
		}
	}

	if input.Limit > 0 {
		output.SelectBuilder.Limit(input.Limit)
	}

	if input.Skip > 0 {
		output.SelectBuilder.Offset(input.Skip)
	}

	return nil
}
