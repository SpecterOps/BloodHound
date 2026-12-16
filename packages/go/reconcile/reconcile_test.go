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
package reconcile_test

import (
	"context"
	"errors"
	"testing"

	"github.com/specterops/bloodhound/packages/go/reconcile"
	"github.com/stretchr/testify/assert"
)

type testInput struct {
	name  string
	value string
}

type testExisting struct {
	id    int32
	name  string
	value string
}

func TestReconcile(t *testing.T) {
	t.Parallel()

	type testData struct {
		name           string
		existing       []testExisting
		inputs         []testInput
		config         reconcile.Config[testInput, testExisting, string]
		expectedResult reconcile.Result[testExisting]
		expectedError  error
	}

	newConfig := func() reconcile.Config[testInput, testExisting, string] {
		return reconcile.Config[testInput, testExisting, string]{
			InputKey:    func(input testInput) string { return input.name },
			ExistingKey: func(existing testExisting) string { return existing.name },
			Create: func(_ context.Context, input testInput) (testExisting, error) {
				return testExisting{id: 100, name: input.name, value: "created:" + input.value}, nil
			},
			Update: func(_ context.Context, existing testExisting, input testInput) (testExisting, error) {
				existing.value = "updated:" + input.value
				return existing, nil
			},
			Delete: func(_ context.Context, _ testExisting) error {
				return nil
			},
		}
	}

	var (
		createError         = errors.New("create failed")
		updateError         = errors.New("update failed")
		deleteError         = errors.New("delete failed")
		createFailureConfig = newConfig()
		updateFailureConfig = newConfig()
		deleteFailureConfig = newConfig()
	)

	createFailureConfig.Create = func(_ context.Context, _ testInput) (testExisting, error) {
		return testExisting{}, createError
	}
	updateFailureConfig.Update = func(_ context.Context, _ testExisting, _ testInput) (testExisting, error) {
		return testExisting{}, updateError
	}
	deleteFailureConfig.Delete = func(_ context.Context, _ testExisting) error {
		return deleteError
	}

	testCases := []testData{
		{
			name:   "success_-_creates_new_inputs",
			inputs: []testInput{{name: "a", value: "1"}, {name: "b", value: "2"}},
			config: newConfig(),
			expectedResult: reconcile.Result[testExisting]{
				Created: []testExisting{
					{id: 100, name: "a", value: "created:1"},
					{id: 100, name: "b", value: "created:2"},
				},
			},
		},
		{
			name:     "success_-_updates_matching_items",
			existing: []testExisting{{id: 1, name: "a", value: "old"}, {id: 2, name: "b", value: "old"}},
			inputs:   []testInput{{name: "a", value: "new-a"}, {name: "b", value: "new-b"}},
			config:   newConfig(),
			expectedResult: reconcile.Result[testExisting]{
				Updated: []testExisting{
					{id: 1, name: "a", value: "updated:new-a"},
					{id: 2, name: "b", value: "updated:new-b"},
				},
			},
		},
		{
			name:     "success_-_deletes_updates_and_creates",
			existing: []testExisting{{id: 10, name: "keep", value: "old"}, {id: 20, name: "stale", value: "old"}},
			inputs:   []testInput{{name: "keep", value: "new"}, {name: "brand-new", value: "1"}},
			config:   newConfig(),
			expectedResult: reconcile.Result[testExisting]{
				Created: []testExisting{{id: 100, name: "brand-new", value: "created:1"}},
				Updated: []testExisting{{id: 10, name: "keep", value: "updated:new"}},
				Deleted: []testExisting{{id: 20, name: "stale", value: "old"}},
			},
		},
		{
			name:     "success_-_deletes_all_for_empty_inputs",
			existing: []testExisting{{id: 1, name: "a"}, {id: 2, name: "b"}},
			inputs:   []testInput{},
			config:   newConfig(),
			expectedResult: reconcile.Result[testExisting]{
				Deleted: []testExisting{{id: 1, name: "a"}, {id: 2, name: "b"}},
			},
		},
		{
			name:           "success_-_nothing_to_reconcile",
			config:         newConfig(),
			expectedResult: reconcile.Result[testExisting]{},
		},
		{
			name:          "error_-_create_fails",
			existing:      []testExisting{{id: 20, name: "stale", value: "old"}},
			inputs:        []testInput{{name: "a", value: "1"}},
			config:        createFailureConfig,
			expectedError: createError,
			expectedResult: reconcile.Result[testExisting]{
				Deleted: []testExisting{{id: 20, name: "stale", value: "old"}},
			},
		},
		{
			name:          "error_-_update_fails",
			existing:      []testExisting{{id: 1, name: "a", value: "old"}, {id: 20, name: "stale", value: "old"}},
			inputs:        []testInput{{name: "a", value: "new"}},
			config:        updateFailureConfig,
			expectedError: updateError,
			expectedResult: reconcile.Result[testExisting]{
				Deleted: []testExisting{{id: 20, name: "stale", value: "old"}},
			},
		},
		{
			name:           "error_-_delete_fails",
			existing:       []testExisting{{id: 20, name: "stale", value: "old"}},
			inputs:         []testInput{{name: "new", value: "1"}},
			config:         deleteFailureConfig,
			expectedError:  deleteError,
			expectedResult: reconcile.Result[testExisting]{},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			result, err := reconcile.Reconcile(context.Background(), testCase.inputs, testCase.existing, testCase.config)
			if testCase.expectedError != nil {
				assert.ErrorIs(t, err, testCase.expectedError)
			} else {
				assert.NoError(t, err)
			}

			assert.ElementsMatch(t, testCase.expectedResult.Created, result.Created)
			assert.ElementsMatch(t, testCase.expectedResult.Updated, result.Updated)
			assert.ElementsMatch(t, testCase.expectedResult.Deleted, result.Deleted)
		})
	}
}

func TestMerge(t *testing.T) {
	t.Parallel()

	t.Run("success_-_combines_every_field", func(t *testing.T) {
		t.Parallel()

		var (
			first  = reconcile.Result[testExisting]{Created: []testExisting{{id: 1}}, Updated: []testExisting{{id: 2}}, Deleted: []testExisting{{id: 3}}}
			second = reconcile.Result[testExisting]{Created: []testExisting{{id: 4}}, Updated: []testExisting{{id: 5}}, Deleted: []testExisting{{id: 6}}}
			merged = reconcile.Merge(first, second)
		)

		assert.ElementsMatch(t, []testExisting{{id: 1}, {id: 4}}, merged.Created)
		assert.ElementsMatch(t, []testExisting{{id: 2}, {id: 5}}, merged.Updated)
		assert.ElementsMatch(t, []testExisting{{id: 3}, {id: 6}}, merged.Deleted)
	})
}
