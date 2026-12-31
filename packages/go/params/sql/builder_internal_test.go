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
	"errors"
	"strconv"
	"testing"

	"github.com/huandu/go-sqlbuilder"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/stretchr/testify/assert"
)

// errInvalidValue is the error returned by the rejecting parser in these tests.
var errInvalidValue = errors.New("invalid value")

// supplyValue returns a parser that ignores the filter value and returns value.
func supplyValue[T any](value T) func(string) (T, error) {
	return func(string) (T, error) {
		return value, nil
	}
}

// rejectValue is a parser that rejects every filter value.
func rejectValue(string) (any, error) {
	return nil, errInvalidValue
}

// countOverrideCalls wraps overrides so each call increments calls.
func countOverrideCalls(calls *int, overrides map[string]FilterOverride) map[string]FilterOverride {
	if overrides == nil {
		return nil
	}

	countedOverrides := make(map[string]FilterOverride, len(overrides))
	for field, override := range overrides {
		countedOverrides[field] = func(cond *sqlbuilder.Cond, column string, filter params.Filter, compare func(string, any) string) (string, error) {
			*calls++
			return override(cond, column, filter, compare)
		}
	}

	return countedOverrides
}

// testColumnAliases maps the API fields used in these tests to qualified columns.
var testColumnAliases = map[string]string{
	"id":       "k.id",
	"name":     "k.name",
	"scope":    "k.scope",
	"disabled": "k.disabled_at",
}

// TestBuildWhereClause covers operator translation, grouping, aliasing, overrides, and errors.
func TestBuildWhereClause(t *testing.T) {
	t.Parallel()

	// testCase describes one buildWhereClause scenario.
	type testCase struct {
		// name identifies the subtest.
		name string

		// filters are keyed by API field name.
		filters params.Filters

		// nilAliases passes nil ColumnAliases instead of testColumnAliases.
		nilAliases bool

		// overrides is passed in BuilderOptions.
		overrides map[string]FilterOverride

		// wantSQL is the expected PostgreSQL WHERE clause.
		wantSQL string

		// wantArgs are the expected bound arguments.
		wantArgs []any

		// wantOverrideCalls is the expected number of override invocations.
		wantOverrideCalls int

		// wantErr is the expected error message, or empty for success.
		wantErr string
	}

	tests := []testCase{
		{
			name:    "success_-_builds_empty_clause_without_filters",
			wantSQL: "",
		},
		{
			name: "success_-_groups_filters_per_field_and_ands_fields",
			filters: params.Filters{
				"id": {
					{Operator: params.GreaterThan, Value: "1", SetOperator: params.FilterAnd},
					{Operator: params.LessThan, Value: "10", SetOperator: params.FilterAnd},
				},
				"name": {
					{Operator: params.Equals, Value: "User", SetOperator: params.FilterOr},
					{Operator: params.Equals, Value: "Group", SetOperator: params.FilterOr},
				},
			},
			wantSQL:  "WHERE k.id > $1 AND k.id < $2 AND (k.name = $3 OR k.name = $4)",
			wantArgs: []any{"1", "10", "User", "Group"},
		},
		{
			name: "success_-_or_filters_never_loosen_and_filters_on_a_field",
			filters: params.Filters{
				"scope": {
					{Operator: params.Equals, Value: "other", SetOperator: params.FilterAnd},
					{Operator: params.Equals, Value: "mine", SetOperator: params.FilterOr},
					{Operator: params.IsNull, SetOperator: params.FilterOr},
				},
			},
			wantSQL:  "WHERE k.scope = $1 AND (k.scope = $2 OR k.scope IS NULL)",
			wantArgs: []any{"other", "mine"},
		},
		{
			name: "success_-_binds_inclusive_and_not_equal_operators",
			filters: params.Filters{
				"id": {
					{Operator: params.GreaterThanOrEquals, Value: "1", SetOperator: params.FilterAnd},
					{Operator: params.LessThanOrEquals, Value: "9", SetOperator: params.FilterAnd},
				},
				"name": {
					{Operator: params.NotEquals, Value: "User", SetOperator: params.FilterAnd},
				},
			},
			wantSQL:  "WHERE k.id >= $1 AND k.id <= $2 AND k.name <> $3",
			wantArgs: []any{"1", "9", "User"},
		},
		{
			name: "success_-_wraps_approximate_match_in_wildcards",
			filters: params.Filters{
				"name": {{Operator: params.ApproximatelyEquals, Value: "User"}},
			},
			wantSQL:  "WHERE k.name ILIKE $1",
			wantArgs: []any{"%User%"},
		},
		{
			name:       "success_-_uses_field_names_as_columns_with_nil_aliases",
			nilAliases: true,
			filters: params.Filters{
				"name": {{Operator: params.Equals, Value: "User"}},
			},
			wantSQL:  "WHERE name = $1",
			wantArgs: []any{"User"},
		},
		{
			name: "success_-_null_predicates_skip_overrides",
			filters: params.Filters{
				"id": {
					{Operator: params.Equals, Value: "null", SetOperator: params.FilterAnd},
					{Operator: params.IsNull, SetOperator: params.FilterAnd},
				},
				"name": {
					{Operator: params.NotEquals, Value: "null", SetOperator: params.FilterOr},
					{Operator: params.IsNotNull, SetOperator: params.FilterOr},
				},
			},
			overrides: map[string]FilterOverride{
				"id":   OverrideParsed(strconv.Atoi),
				"name": OverrideParsed(strconv.Atoi),
			},
			wantSQL: "WHERE k.id IS NULL AND k.id IS NULL AND (k.name IS NOT NULL OR k.name IS NOT NULL)",
		},
		{
			name: "success_-_compares_parsed_values_and_binds_strings_for_other_fields",
			filters: params.Filters{
				"id":   {{Operator: params.GreaterThan, Value: "42"}},
				"name": {{Operator: params.Equals, Value: "User"}},
			},
			overrides:         map[string]FilterOverride{"id": OverrideParsed(strconv.Atoi)},
			wantSQL:           "WHERE k.id > $1 AND k.name = $2",
			wantArgs:          []any{42, "User"},
			wantOverrideCalls: 1,
		},
		{
			name: "success_-_wraps_parsed_approximate_match_in_wildcards",
			filters: params.Filters{
				"name": {{Operator: params.ApproximatelyEquals, Value: "50%"}},
			},
			overrides:         map[string]FilterOverride{"name": OverrideParsed(supplyValue(`50\%`))},
			wantSQL:           "WHERE k.name ILIKE $1",
			wantArgs:          []any{`%50\%%`},
			wantOverrideCalls: 1,
		},
		{
			name: "success_-_compares_has_value_from_boolean_values",
			filters: params.Filters{
				"disabled": {
					{Operator: params.Equals, Value: "true", SetOperator: params.FilterOr},
					{Operator: params.Equals, Value: "false", SetOperator: params.FilterOr},
					{Operator: params.NotEquals, Value: "true", SetOperator: params.FilterOr},
					{Operator: params.NotEquals, Value: "false", SetOperator: params.FilterOr},
				},
			},
			overrides:         map[string]FilterOverride{"disabled": OverrideHasValue},
			wantSQL:           "WHERE (k.disabled_at IS NOT NULL OR k.disabled_at IS NULL OR k.disabled_at IS NULL OR k.disabled_at IS NOT NULL)",
			wantOverrideCalls: 4,
		},
		{
			name: "error_-_rejects_non_boolean_has_value_filter",
			filters: params.Filters{
				"disabled": {{Operator: params.Equals, Value: "maybe"}},
			},
			overrides:         map[string]FilterOverride{"disabled": OverrideHasValue},
			wantOverrideCalls: 1,
			wantErr:           `disabled: strconv.ParseBool: parsing "maybe": invalid syntax`,
		},
		{
			name: "error_-_propagates_override_error",
			filters: params.Filters{
				"id": {{Operator: params.Equals, Value: "abc"}},
			},
			overrides:         map[string]FilterOverride{"id": OverrideParsed(rejectValue)},
			wantOverrideCalls: 1,
			wantErr:           `id: invalid value`,
		},
		{
			name: "error_-_rejects_unknown_field",
			filters: params.Filters{
				"unknown": {{Operator: params.Equals, Value: "User"}},
			},
			wantErr: `filter references unknown field "unknown"`,
		},
		{
			name: "error_-_rejects_unsupported_operator_before_overrides",
			filters: params.Filters{
				"name": {{Operator: "unsupported", Value: "User"}},
			},
			overrides: map[string]FilterOverride{"name": OverrideParsed(strconv.Atoi)},
			wantErr:   `invalid operator "unsupported"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var (
				overrideCalls int

				options = BuilderOptions{ColumnAliases: testColumnAliases}
			)

			if test.nilAliases {
				options.ColumnAliases = nil
			}
			options.FilterOverrides = countOverrideCalls(&overrideCalls, test.overrides)

			whereClause, err := buildWhereClause(test.filters, options)
			assert.Equal(t, test.wantOverrideCalls, overrideCalls)
			if test.wantErr != "" {
				assert.EqualError(t, err, test.wantErr)
				assert.Nil(t, whereClause)
				return
			}

			assert.NoError(t, err)

			whereSQL, whereArgs := whereClause.BuildWithFlavor(sqlbuilder.PostgreSQL)
			assert.Equal(t, test.wantSQL, whereSQL)
			assert.Equal(t, test.wantArgs, whereArgs)
		})
	}
}

func TestBuildOrderByClause(t *testing.T) {
	t.Parallel()

	type args struct {
		sorts         params.SortItems
		columnAliases map[string]string
	}

	type testCase struct {
		name               string
		args               args
		wantOrderByColumns []string
		wantErr            string
	}

	tests := []testCase{
		{
			name: "success_-_aliases_sorts_in_order",
			args: args{
				sorts: params.SortItems{
					{Field: "name", Direction: params.Descending},
					{Field: "id", Direction: params.Ascending},
				},
				columnAliases: map[string]string{
					"name": "k.name",
					"id":   "k.id",
				},
			},
			wantOrderByColumns: []string{"k.name DESC", "k.id ASC"},
		},
		{
			name: "success_-_keeps_field_names_with_nil_aliases",
			args: args{
				sorts: params.SortItems{{Field: "name", Direction: params.Descending}},
			},
			wantOrderByColumns: []string{"name DESC"},
		},
		{
			name: "success_-_sorts_unrecognized_direction_ascending",
			args: args{
				sorts: params.SortItems{{Field: "name"}},
			},
			wantOrderByColumns: []string{"name ASC"},
		},
		{
			name: "success_-_returns_no_columns_for_empty_input",
			args: args{
				columnAliases: map[string]string{},
			},
			wantOrderByColumns: []string{},
		},
		{
			name: "error_-_rejects_unknown_sort_field",
			args: args{
				sorts:         params.SortItems{{Field: "unknown", Direction: params.Ascending}},
				columnAliases: map[string]string{},
			},
			wantErr: `sort references unknown field "unknown"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			orderByColumns, err := buildOrderByClause(test.args.sorts, test.args.columnAliases)
			if test.wantErr != "" {
				assert.EqualError(t, err, test.wantErr)
				assert.Nil(t, orderByColumns)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, test.wantOrderByColumns, orderByColumns)
		})
	}
}

func TestBuildParams(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name            string
		columnAliases   map[string]string
		input           BuilderInput
		overrides       map[string]FilterOverride
		wantSelectSQL   string
		wantSelectArgs  []any
		wantCountSQL    string
		wantCountArgs   []any
		wantCalls       int
		nilCountBuilder bool
		wantErr         string
	}

	tests := []testCase{
		{
			name: "success_-_applies_filters_to_both_and_sort_pagination_to_select",
			columnAliases: map[string]string{
				"name": "k.name",
				"id":   "k.id",
			},
			input: BuilderInput{
				Filters: params.Filters{
					"name": {{Operator: params.Equals, Value: "User"}},
				},
				Sort:  params.SortItems{{Field: "id", Direction: params.Descending}},
				Limit: 10,
				Skip:  5,
			},
			wantSelectSQL:  "SELECT * FROM kind AS k WHERE k.name = $1 ORDER BY k.id DESC LIMIT $2 OFFSET $3",
			wantSelectArgs: []any{"User", 10, 5},
			wantCountSQL:   "SELECT COUNT(*) FROM kind AS k WHERE k.name = $1",
			wantCountArgs:  []any{"User"},
		},
		{
			name:          "success_-_applies_no_order_without_sorts",
			columnAliases: map[string]string{"id": "k.id"},
			input:         BuilderInput{},
			wantSelectSQL: "SELECT * FROM kind AS k",
			wantCountSQL:  "SELECT COUNT(*) FROM kind AS k",
		},
		{
			name: "success_-_uses_field_names_as_columns_with_nil_aliases",
			input: BuilderInput{
				Filters: params.Filters{
					"name": {{Field: "name", Operator: params.Equals, Value: "User"}},
				},
				Sort: params.SortItems{{Field: "id", Direction: params.Ascending}},
			},
			wantSelectSQL:  "SELECT * FROM kind AS k WHERE name = $1 ORDER BY id ASC",
			wantSelectArgs: []any{"User"},
			wantCountSQL:   "SELECT COUNT(*) FROM kind AS k WHERE name = $1",
			wantCountArgs:  []any{"User"},
		},
		{
			name:          "error_-_empty_aliases_allow_no_fields",
			columnAliases: map[string]string{},
			input: BuilderInput{
				Sort: params.SortItems{{Field: "id", Direction: params.Ascending}},
			},
			wantSelectSQL: "SELECT * FROM kind AS k",
			wantCountSQL:  "SELECT COUNT(*) FROM kind AS k",
			wantErr:       `sort references unknown field "id"`,
		},
		{
			name: "success_-_applies_multiple_sorts_in_order",
			columnAliases: map[string]string{
				"name": "k.name",
				"id":   "k.id",
			},
			input: BuilderInput{
				Sort: params.SortItems{
					{Field: "name", Direction: params.Ascending},
					{Field: "id", Direction: params.Descending},
				},
			},
			wantSelectSQL: "SELECT * FROM kind AS k ORDER BY k.name ASC, k.id DESC",
			wantCountSQL:  "SELECT COUNT(*) FROM kind AS k",
		},
		{
			name: "success_-_treats_unrecognized_direction_as_ascending",
			input: BuilderInput{
				Sort: params.SortItems{{Field: "name"}},
			},
			wantSelectSQL: "SELECT * FROM kind AS k ORDER BY name ASC",
			wantCountSQL:  "SELECT COUNT(*) FROM kind AS k",
		},
		{
			name:          "success_-_skips_nil_count_builder",
			columnAliases: map[string]string{"name": "k.name"},
			input: BuilderInput{
				Filters: params.Filters{
					"name": {{Operator: params.Equals, Value: "User"}},
				},
				Limit: 10,
			},
			nilCountBuilder: true,
			wantSelectSQL:   "SELECT * FROM kind AS k WHERE k.name = $1 LIMIT $2",
			wantSelectArgs:  []any{"User", 10},
		},
		{
			name:           "success_-_applies_skip_without_limit",
			columnAliases:  map[string]string{"id": "k.id"},
			input:          BuilderInput{Skip: 5},
			wantSelectSQL:  "SELECT * FROM kind AS k OFFSET $1",
			wantSelectArgs: []any{5},
			wantCountSQL:   "SELECT COUNT(*) FROM kind AS k",
		},
		{
			name:          "success_-_ignores_nonpositive_limit_and_skip",
			columnAliases: map[string]string{"id": "k.id"},
			input:         BuilderInput{Limit: -1, Skip: -1},
			wantSelectSQL: "SELECT * FROM kind AS k",
			wantCountSQL:  "SELECT COUNT(*) FROM kind AS k",
		},
		{
			name:          "success_-_converts_values_once_for_both_builders",
			columnAliases: map[string]string{"id": "k.id"},
			input: BuilderInput{
				Filters: params.Filters{
					"id": {{Field: "id", Operator: params.Equals, Value: "42"}},
				},
				Limit: 10,
			},
			overrides:      map[string]FilterOverride{"id": OverrideParsed(strconv.Atoi)},
			wantSelectSQL:  "SELECT * FROM kind AS k WHERE k.id = $1 LIMIT $2",
			wantSelectArgs: []any{42, 10},
			wantCountSQL:   "SELECT COUNT(*) FROM kind AS k WHERE k.id = $1",
			wantCountArgs:  []any{42},
			wantCalls:      1,
		},
		{
			name:          "error_-_propagates_override_error_before_mutating_builders",
			columnAliases: map[string]string{"id": "k.id"},
			input: BuilderInput{
				Filters: params.Filters{
					"id": {{Field: "id", Operator: params.Equals, Value: "abc"}},
				},
				Limit: 10,
			},
			overrides:     map[string]FilterOverride{"id": OverrideParsed(rejectValue)},
			wantSelectSQL: "SELECT * FROM kind AS k",
			wantCountSQL:  "SELECT COUNT(*) FROM kind AS k",
			wantCalls:     1,
			wantErr:       `id: invalid value`,
		},
		{
			name:          "error_-_rejects_unknown_filter_before_mutating_builders",
			columnAliases: map[string]string{},
			input: BuilderInput{
				Filters: params.Filters{"unknown": {{Operator: params.Equals, Value: "User"}}},
				Limit:   10,
			},
			wantSelectSQL: "SELECT * FROM kind AS k",
			wantCountSQL:  "SELECT COUNT(*) FROM kind AS k",
			wantErr:       `filter references unknown field "unknown"`,
		},
		{
			name:          "error_-_rejects_unknown_sort_before_mutating_builders",
			columnAliases: map[string]string{},
			input: BuilderInput{
				Sort: params.SortItems{{Field: "unknown", Direction: params.Ascending}},
				Skip: 5,
			},
			wantSelectSQL: "SELECT * FROM kind AS k",
			wantCountSQL:  "SELECT COUNT(*) FROM kind AS k",
			wantErr:       `sort references unknown field "unknown"`,
		},
		{
			name: "error_-_propagates_invalid_filter_operator_without_sort_or_pagination",
			columnAliases: map[string]string{
				"name": "k.name",
				"id":   "k.id",
			},
			input: BuilderInput{
				Filters: params.Filters{
					"name": {{Operator: "unsupported", Value: "User"}},
				},
				Limit: 10,
				Skip:  5,
			},
			wantSelectSQL: "SELECT * FROM kind AS k",
			wantCountSQL:  "SELECT COUNT(*) FROM kind AS k",
			wantErr:       "invalid operator \"unsupported\"",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var (
				overrideCalls int

				selectBuilder = sqlbuilder.PostgreSQL.NewSelectBuilder().Select("*").From("kind AS k")
				countBuilder  = sqlbuilder.PostgreSQL.NewSelectBuilder().Select("COUNT(*)").From("kind AS k")
				output        = BuilderOutput{SelectBuilder: selectBuilder, CountBuilder: countBuilder}
			)

			if test.nilCountBuilder {
				output.CountBuilder = nil
			}

			err := BuildParams(
				test.input,
				output,
				BuilderOptions{
					ColumnAliases:   test.columnAliases,
					FilterOverrides: countOverrideCalls(&overrideCalls, test.overrides),
				},
			)
			assert.Equal(t, test.wantCalls, overrideCalls)
			if test.wantErr != "" {
				assert.EqualError(t, err, test.wantErr)
			} else {
				assert.NoError(t, err)
			}

			selectSQL, selectArgs := selectBuilder.Build()
			assert.Equal(t, test.wantSelectSQL, selectSQL)
			assert.Equal(t, test.wantSelectArgs, selectArgs)

			if !test.nilCountBuilder {
				countSQL, countArgs := countBuilder.Build()
				assert.Equal(t, test.wantCountSQL, countSQL)
				assert.Equal(t, test.wantCountArgs, countArgs)
			}
		})
	}
}
