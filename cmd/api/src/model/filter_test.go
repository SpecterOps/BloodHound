// Copyright 2023 Specter Ops, Inc.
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

package model_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/dawgs/cypher/models"
	"github.com/specterops/dawgs/graph"
	"github.com/specterops/dawgs/query"
	"github.com/stretchr/testify/require"
)

func TestLiteralQueryParameterFilterPreservesDecodedNewlines(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?action=eq:first%0Asecond", nil)
	filters, err := model.NewLiteralQueryParameterFilterParser().ParseQueryParameterFilters(request)
	require.NoError(t, err)
	require.Equal(t, model.QueryParameterFilters{
		{Name: "action", Operator: model.Equals, Value: "first\nsecond"},
	}, filters["action"])
}

func TestBuildSQLFilter(t *testing.T) {
	testCases := []struct {
		name    string
		input   model.Filters
		alias   models.Optional[string]
		output  model.SQLFilter
		wantErr bool
	}{
		{
			name: "qualified column",
			input: model.Filters{
				"se.schema_extension_id": {{Operator: model.Equals, Value: "3"}},
			},
			output: model.SQLFilter{SQLString: "se.schema_extension_id = 3"},
		},
		{
			name: "explicit alias preserves dots in column name",
			input: model.Filters{
				"literal.name": {{Operator: model.Equals, Value: "3"}},
			},
			alias:  models.OptionalValue("se"),
			output: model.SQLFilter{SQLString: `se."literal.name" = 3`},
		},
		{
			name: "greater than",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "gt",
					Value:        "12",
					IsStringData: false,
				}},
			},
			alias: models.OptionalValue("f"),
			output: model.SQLFilter{
				SQLString: "f.foo > 12",
			},
			wantErr: false,
		},
		{
			name: "greater than or equals",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "gte",
					Value:        "12",
					IsStringData: false,
				}},
			},
			alias: models.OptionalValue("f"),
			output: model.SQLFilter{
				SQLString: "f.foo >= 12",
			},
		},
		{
			name: "greater than",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "gt",
					Value:        "12",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo > 12",
			},
		},
		{
			name: "greater than or equals",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "gte",
					Value:        "12",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo >= 12",
			},
		},
		{
			name: "less than",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "lt",
					Value:        "12",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo < 12",
			},
		},
		{
			name: "less than or equals",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "lte",
					Value:        "12",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo <= 12",
			},
		},
		{
			name: "equals int",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "eq",
					Value:        "12",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo = 12",
			},
		},
		{
			name: "equals float",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "eq",
					Value:        "12.215",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo = 12.215",
			},
		},
		{
			name: "equals string",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "eq",
					Value:        "1notanumber2",
					IsStringData: true,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo = E'1notanumber2'",
			},
		},
		{
			name: "equals numeric string",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "eq",
					Value:        "1",
					IsStringData: true,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo = E'1'",
			},
		},
		{
			name: "equals float-like string",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "eq",
					Value:        "1.1",
					IsStringData: true,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo = E'1.1'",
			},
		},
		{
			name: "equals boolean-like string",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "eq",
					Value:        "t",
					IsStringData: true,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo = E't'",
			},
		},
		{
			name: "not equals boolean-like string",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "neq",
					Value:        "f",
					IsStringData: true,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo != E'f'",
			},
		},
		{
			name: "equals boolean",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "eq",
					Value:        "false",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo = false",
			},
		},
		{
			name: "equals one-letter boolean",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "eq",
					Value:        "t",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo = true",
			},
		},
		{
			name: "equals null",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "eq",
					Value:        "null",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo is null",
			},
		},
		{
			name: "not equals int",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "neq",
					Value:        "12",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo != 12",
			},
		},
		{
			name: "not equals one-letter boolean",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "neq",
					Value:        "f",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo != false",
			},
		},
		{
			name: "not equals null",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "neq",
					Value:        "null",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo is not null",
			},
		},
		{
			name: "approx equals",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "~eq",
					Value:        "12",
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "foo ilike E'%12%'",
			},
		},
		{
			name: "or equals",
			input: model.Filters{
				"z": []model.Filter{{
					Operator:     "eq",
					Value:        "6",
					SetOperator:  model.FilterOr,
					IsStringData: false,
				}, {
					Operator:     "eq",
					Value:        "7",
					SetOperator:  model.FilterOr,
					IsStringData: false,
				}},
			},
			output: model.SQLFilter{
				SQLString: "(z = 6 or z = 7)",
			},
		},
		{
			name: "combined AND equals numeric strings",
			input: model.Filters{
				"some_column": []model.Filter{{
					Operator:     "eq",
					Value:        "6",
					SetOperator:  model.FilterAnd,
					IsStringData: true,
				}, {
					Operator:     "eq",
					Value:        "7",
					SetOperator:  model.FilterAnd,
					IsStringData: true,
				}},
			},
			output: model.SQLFilter{
				SQLString: "some_column = E'6' and some_column = E'7'",
			},
		},
		{
			name: "combined OR equals boolean-like strings",
			input: model.Filters{
				"some_column": []model.Filter{{
					Operator:     "eq",
					Value:        "t",
					SetOperator:  model.FilterOr,
					IsStringData: true,
				}, {
					Operator:     "eq",
					Value:        "false",
					SetOperator:  model.FilterOr,
					IsStringData: true,
				}},
			},
			output: model.SQLFilter{
				SQLString: "(some_column = E't' or some_column = E'false')",
			},
		},
		{
			name: "broken operator",
			input: model.Filters{
				"foo": []model.Filter{{
					Operator:     "NOT OPERATOR",
					Value:        "12",
					IsStringData: false,
				}},
			},
			wantErr: true,
		},
	}

	// Run each test case and compare the output with the expected result
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actualOutput, err := model.BuildSQLFilter(tc.input, tc.alias)

			if tc.wantErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if actualOutput.SQLString != tc.output.SQLString {
				t.Errorf("incorrect SQL string: got %q, want %q", actualOutput.SQLString, tc.output.SQLString)
			}
		})
	}
}

func TestBuildGDBNodeFilter(t *testing.T) {
	testCases := []struct {
		name   string
		input  model.QueryParameterFilter
		output graph.Criteria
	}{
		{
			name: "equals string",
			input: model.QueryParameterFilter{
				Name:         "name",
				Operator:     model.Equals,
				Value:        "abc",
				IsStringData: true,
			},
			output: query.Equals(query.NodeProperty("name"), "abc"),
		},
		{
			name: "not equals string",
			input: model.QueryParameterFilter{
				Name:         "name",
				Operator:     model.NotEquals,
				Value:        "xyz",
				IsStringData: true,
			},
			output: query.Not(query.Equals(query.NodeProperty("name"), "xyz")),
		},
		{
			name: "greater than integer",
			input: model.QueryParameterFilter{
				Name:         "integer_property",
				Operator:     model.GreaterThan,
				Value:        "550",
				IsStringData: false,
			},
			output: query.GreaterThan(query.NodeProperty("integer_property"), int64(550)),
		},
		{
			name: "less than integer",
			input: model.QueryParameterFilter{
				Name:         "integer_property",
				Operator:     model.LessThan,
				Value:        "5",
				IsStringData: false,
			},
			output: query.LessThan(query.NodeProperty("integer_property"), int64(5)),
		},
		{
			name: "less than float",
			input: model.QueryParameterFilter{
				Name:         "float_property",
				Operator:     model.LessThan,
				Value:        "9.99999",
				IsStringData: false,
			},
			output: query.LessThan(query.NodeProperty("float_property"), float64(9.99999)),
		},
		{
			name: "equals boolean true",
			input: model.QueryParameterFilter{
				Name:         "collected",
				Operator:     model.Equals,
				Value:        "true",
				IsStringData: false,
			},
			output: query.Equals(query.NodeProperty("collected"), true),
		},
		{
			name: "equals boolean false",
			input: model.QueryParameterFilter{
				Name:         "collected",
				Operator:     model.Equals,
				Value:        "false",
				IsStringData: false,
			},
			output: query.Or(
				query.Equals(query.NodeProperty("collected"), false),
				query.Not(query.Exists(query.NodeProperty("collected"))),
			),
		},
		{
			name: "not equals boolean false",
			input: model.QueryParameterFilter{
				Name:         "collected",
				Operator:     model.NotEquals,
				Value:        "false",
				IsStringData: false,
			},
			output: query.Not(query.Equals(query.NodeProperty("collected"), false)),
		},
		{
			name: "equals boolean-like string",
			input: model.QueryParameterFilter{
				Name:         "name",
				Operator:     model.Equals,
				Value:        "true",
				IsStringData: true,
			},
			output: query.Equals(query.NodeProperty("name"), "true"),
		},
		{
			name: "not equals boolean-like string",
			input: model.QueryParameterFilter{
				Name:         "name",
				Operator:     model.NotEquals,
				Value:        "false",
				IsStringData: true,
			},
			output: query.Not(query.Equals(query.NodeProperty("name"), "false")),
		},
		{
			name: "equals numeric string",
			input: model.QueryParameterFilter{
				Name:         "name",
				Operator:     model.Equals,
				Value:        "1",
				IsStringData: true,
			},
			output: query.Equals(query.NodeProperty("name"), "1"),
		},
		{
			name: "not equals float-like string",
			input: model.QueryParameterFilter{
				Name:         "name",
				Operator:     model.NotEquals,
				Value:        "5.6",
				IsStringData: true,
			},
			output: query.Not(query.Equals(query.NodeProperty("name"), "5.6")),
		},
		{
			name: "empty value defaults to raw string",
			input: model.QueryParameterFilter{
				Name:         "abc",
				Operator:     model.Equals,
				Value:        "",
				IsStringData: true,
			},
			output: query.Equals(query.NodeProperty("abc"), ""),
		},
		{
			name: "empty value on bool defaults to raw string - edge case",
			input: model.QueryParameterFilter{
				Name:         "collected",
				Operator:     model.Equals,
				Value:        "",
				IsStringData: false,
			},
			output: query.Equals(query.NodeProperty("collected"), ""),
		},
		{
			name: "unsupported operator returns nil",
			input: model.QueryParameterFilter{
				Name:         "some_property",
				Operator:     model.ApproximatelyEquals,
				Value:        "test",
				IsStringData: true,
			},
			output: nil,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			result := testCase.input.BuildGDBNodeFilter()
			require.Equal(t, testCase.output, result)
		})
	}
}
