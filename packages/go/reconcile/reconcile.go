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
// Package reconcile brings stored collections in line with a desired input set.
package reconcile

import "context"

// Result represents the persisted outcome of reconciling a desired input collection against existing records.
// Slice ordering is not part of the contract.
type Result[T any] struct {
	Created []T
	Updated []T
	Deleted []T
}

// Config holds the callbacks needed to reconcile a collection of existing items against a desired input set.
// TInput is the desired-state type, TExisting is the current-state type, and K is a comparable key used to
// match the two (e.g. string for name, int32 for ID). Callers construct a config via a factory that closes
// over any scope-specific values the callbacks require.
type Config[TInput any, TExisting any, K comparable] struct {
	InputKey    func(input TInput) K
	ExistingKey func(existing TExisting) K
	Create      func(ctx context.Context, input TInput) (TExisting, error)
	Update      func(ctx context.Context, existing TExisting, input TInput) (TExisting, error)
	Delete      func(ctx context.Context, existing TExisting) error
}

// Merge combines two reconciliation outcomes without modifying either input.
func Merge[T any](first, second Result[T]) Result[T] {
	return Result[T]{
		Created: append(append([]T(nil), first.Created...), second.Created...),
		Updated: append(append([]T(nil), first.Updated...), second.Updated...),
		Deleted: append(append([]T(nil), first.Deleted...), second.Deleted...),
	}
}

// Reconcile brings a collection of existing items in line with a desired input set using set-differencing.
// Items present in inputs but not in existingItems are created; items present in both are updated;
// items present in existingItems but not in inputs are deleted. Matching is done by key K.
// The caller is responsible for supplying the current existingItems slice upfront.
func Reconcile[TInput any, TExisting any, K comparable](ctx context.Context, inputs []TInput, existingItems []TExisting, config Config[TInput, TExisting, K]) (Result[TExisting], error) {
	var (
		existingByKey = make(map[K]TExisting, len(existingItems))
		inputKeys     = make(map[K]struct{}, len(inputs))
		result        Result[TExisting]
	)

	for _, existing := range existingItems {
		existingByKey[config.ExistingKey(existing)] = existing
	}

	for _, input := range inputs {
		inputKeys[config.InputKey(input)] = struct{}{}
	}

	// Delete pass — remove items not present in the input
	for _, existing := range existingItems {
		if _, keep := inputKeys[config.ExistingKey(existing)]; keep {
			continue
		} else if err := config.Delete(ctx, existing); err != nil {
			return result, err
		}
		result.Deleted = append(result.Deleted, existing)
	}

	// Create/Update pass — upsert each desired input
	for _, input := range inputs {
		if existing, found := existingByKey[config.InputKey(input)]; found {
			if updated, err := config.Update(ctx, existing, input); err != nil {
				return result, err
			} else {
				result.Updated = append(result.Updated, updated)
			}
		} else if created, err := config.Create(ctx, input); err != nil {
			return result, err
		} else {
			result.Created = append(result.Created, created)
		}
	}

	return result, nil
}
