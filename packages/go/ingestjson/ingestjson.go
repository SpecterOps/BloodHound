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

// Package ingestjson decodes collector payload JSON into Go values with the results encoding/json gives, using
// encoding/json/v2's faster decoder whenever it produces the same value.
package ingestjson

import (
	"encoding"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
)

// fastOptions decode on encoding/json/v2's fast path. Names match case-insensitively without ignoring '_' or
// '-', as encoding/json matches them, and invalid UTF-8 is accepted as encoding/json accepts it. Duplicate names
// are rejected, because the fast path for decoding into any (which every property map uses) only applies while
// they are; a value that repeats a name is decoded by encoding/json instead.
var fastOptions = jsonv2.JoinOptions(
	jsonv2.MatchCaseInsensitiveNames(true),
	json.MatchCaseSensitiveDelimiter(true),
	jsontext.AllowInvalidUTF8(true),
)

// Unmarshal decodes the JSON value in data into target, which must be a non-nil pointer to a zero value. The
// result, including any error, is what encoding/json.Unmarshal gives for a zero target.
//
// data is decoded on encoding/json/v2's fast path first. If that fails, as it does for a value that repeats an
// object name or does not match target's type, target is reset to its zero value and data is decoded by
// encoding/json.
func Unmarshal(data []byte, target any) error {
	if err := jsonv2.Unmarshal(data, target, fastOptions); err == nil {
		return nil
	}

	if targetValue := reflect.ValueOf(target); targetValue.Kind() == reflect.Pointer && !targetValue.IsNil() {
		targetValue.Elem().SetZero()
	}

	return json.Unmarshal(data, target)
}

// CheckFastPath returns the errors encoding/json/v2 reports on the fast path for target's type and for every
// struct type reachable from its fields, or nil when all of them are supported. encoding/json/v2 only inspects a
// nested type when the input reaches it, so a nested type it rejects (a struct with two fields of the same JSON
// name, or a repeated tag option) makes Unmarshal fall back to encoding/json only for values that contain it.
// Tests use this to keep ingest types on the fast path.
func CheckFastPath(target any) error {
	var (
		errs         []error
		visitedTypes = map[reflect.Type]struct{}{}
		visit        func(goType reflect.Type)
	)

	visit = func(goType reflect.Type) {
		for goType.Kind() == reflect.Pointer || goType.Kind() == reflect.Slice || goType.Kind() == reflect.Array || goType.Kind() == reflect.Map {
			goType = goType.Elem()
		}

		if _, visited := visitedTypes[goType]; visited || goType.Kind() != reflect.Struct || hasUnmarshalMethod(goType) {
			return
		}

		visitedTypes[goType] = struct{}{}

		if err := jsonv2.Unmarshal([]byte(`{}`), reflect.New(goType).Interface(), fastOptions); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", goType, err))
		}

		for fieldIndex := range goType.NumField() {
			if field := goType.Field(fieldIndex); field.IsExported() || field.Anonymous {
				visit(field.Type)
			}
		}
	}

	visit(reflect.TypeOf(target))
	return errors.Join(errs...)
}

// hasUnmarshalMethod reports whether goType decodes itself, in which case its fields are never decoded one by one.
func hasUnmarshalMethod(goType reflect.Type) bool {
	var pointerType = reflect.PointerTo(goType)

	return pointerType.Implements(reflect.TypeFor[json.Unmarshaler]()) ||
		pointerType.Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) ||
		pointerType.Implements(reflect.TypeFor[jsonv2.UnmarshalerFrom]())
}
