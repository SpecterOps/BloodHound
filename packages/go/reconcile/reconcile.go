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
// Package reconcile brings a stored collection in line with a desired input set. Feature slices
// use it so every component of an OpenGraph extension upsert reconciles the same way.
package reconcile

import "context"

// Result reports which stored items a reconciliation created, updated and deleted.
type Result[T any] struct {
	Created []T
	Updated []T
	Deleted []T
}

// Config tells Reconcile how to match inputs to stored items and how to persist each change.
// TInput is the desired-state type, TExisting the stored type, and K the key matching the two.
type Config[TInput any, TExisting any, K comparable] struct {
	InputKey    func(input TInput) K
	ExistingKey func(existing TExisting) K
	Create      func(ctx context.Context, input TInput) (TExisting, error)
	Update      func(ctx context.Context, existing TExisting, input TInput) (TExisting, error)
	Delete      func(ctx context.Context, existing TExisting) error
}

// Reconcile deletes stored items whose key is absent from inputs, then updates stored items that
// match an input and creates the rest, in input order. Deleting first frees unique values, such as
// names, that a new or updated item may reuse.
//
// It stops at the first error and returns the changes made so far. Callers that need
// all-or-nothing behavior run it on a transaction-bound store.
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

	for _, existing := range existingItems {
		if _, keep := inputKeys[config.ExistingKey(existing)]; keep {
			continue
		}
		if err := config.Delete(ctx, existing); err != nil {
			return result, err
		}
		result.Deleted = append(result.Deleted, existing)
	}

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

// Merge combines two results without modifying either, for components whose changes are
// reconciled in several passes (such as kind info under node and relationship kinds).
func Merge[T any](first, second Result[T]) Result[T] {
	return Result[T]{
		Created: append(append([]T(nil), first.Created...), second.Created...),
		Updated: append(append([]T(nil), first.Updated...), second.Updated...),
		Deleted: append(append([]T(nil), first.Deleted...), second.Deleted...),
	}
}
