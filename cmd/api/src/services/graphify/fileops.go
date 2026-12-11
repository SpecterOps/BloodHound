// Copyright 2024 Specter Ops, Inc.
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

package graphify

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"reflect"
)

var (
	ErrDataTagNotFound     = errors.New("no data tag found")
	ErrInvalidDataTag      = errors.New("invalid data tag found")
	ErrJSONDecoderInternal = errors.New("json decoder internal error")
)

var (
	// ingestFastOptions decode ingest objects on encoding/json/v2's fast path. Names match case-insensitively
	// without ignoring '_' or '-', as encoding/json matches them, and invalid UTF-8 is accepted as encoding/json
	// accepts it. Duplicate names are rejected, because the fast path for decoding into any (which every
	// Properties map uses) only applies while they are; an object that repeats a name is decoded by
	// encoding/json instead.
	ingestFastOptions = jsonv2.JoinOptions(
		jsonv2.MatchCaseInsensitiveNames(true),
		json.MatchCaseSensitiveDelimiter(true),
		jsontext.AllowInvalidUTF8(true),
	)
)

// IngestDecoder reads the objects of one JSON array in an ingest payload, one object at a time. Each object
// decodes to the value encoding/json would produce.
type IngestDecoder struct {
	decoder *jsontext.Decoder
}

// newIngestDecoder returns an IngestDecoder reading from reader. The decoder accepts duplicate names and invalid
// UTF-8 anywhere in the payload, as encoding/json does.
func newIngestDecoder(reader io.Reader) *IngestDecoder {
	return &IngestDecoder{
		decoder: jsontext.NewDecoder(reader, jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true)),
	}
}

// More reports whether the array has another element. It reports true at the end of input or on malformed
// input, so that the following Decode returns the error rather than the array appearing to end early.
func (s *IngestDecoder) More() bool {
	return s.decoder.PeekKind() != jsontext.KindEndArray
}

// Decode reads the next array element into target, which must be a non-nil pointer. The element is decoded on
// encoding/json/v2's fast path when it can be; otherwise, as for an element that repeats an object name, target
// is reset and the element is decoded by encoding/json, which also produces any error.
func (s *IngestDecoder) Decode(target any) error {
	rawValue, err := s.decoder.ReadValue()
	if err != nil {
		return err
	}

	if err := jsonv2.Unmarshal(rawValue, target, ingestFastOptions); err == nil {
		return nil
	}

	if targetValue := reflect.ValueOf(target); targetValue.Kind() == reflect.Pointer && !targetValue.IsNil() {
		targetValue.Elem().SetZero()
	}

	return json.Unmarshal(rawValue, target)
}

// SeekToKey positions the JSON decoder at the value of the given object name, which must appear at the specified
// object depth (1 is the top level object). If the key is "nodes" or "edges" or "data", the decoder advances past
// the name and the opening '[', positioning it at the first array element. For "metadata", the decoder stops
// before the value so that callers can decode it.
//
// Values that cannot contain the key are skipped whole rather than token by token.
func SeekToKey(decoder *jsontext.Decoder, key string, targetDepth int) error {
	for {
		var (
			currentDepth             = decoder.StackDepth()
			containerKind, positions = decoder.StackIndex(currentDepth)
			atObjectName             = containerKind == jsontext.KindBeginObject && positions%2 == 0
			err                      error
		)

		switch {
		case currentDepth > targetDepth:
			// Inside a value deeper than the key can be: finish the enclosing container a whole value at a time.
			if nextKind := decoder.PeekKind(); nextKind == jsontext.KindEndArray || nextKind == jsontext.KindEndObject {
				_, err = decoder.ReadToken()
			} else {
				err = decoder.SkipValue()
			}
		case currentDepth == targetDepth && atObjectName && decoder.PeekKind() == jsontext.KindEndObject:
			// The object at the target depth ends without the key; keep looking in what follows.
			_, err = decoder.ReadToken()
		case currentDepth == targetDepth && atObjectName:
			var name jsontext.Token

			if name, err = decoder.ReadToken(); err == nil {
				if name.Kind() == jsontext.KindString && name.String() == key {
					return positionAtKeyValue(decoder, key)
				}

				// A different name at the target depth: its value cannot hold the key.
				err = decoder.SkipValue()
			}
		default:
			// Shallower than the key: step into the next container, or past a name or a scalar.
			_, err = decoder.ReadToken()
		}

		if errors.Is(err, io.EOF) {
			return ErrDataTagNotFound
		} else if err != nil {
			return fmt.Errorf("%w: %w", ErrJSONDecoderInternal, err)
		}
	}
}

// positionAtKeyValue is called once the decoder has read the name key. It leaves the decoder before the value for
// "metadata" and after the opening '[' of the array for every other key.
func positionAtKeyValue(decoder *jsontext.Decoder, key string) error {
	if key == "metadata" {
		return nil
	}

	if token, err := decoder.ReadToken(); err != nil {
		return fmt.Errorf("%w: %w", ErrJSONDecoderInternal, err)
	} else if token.Kind() != jsontext.KindBeginArray {
		return ErrInvalidDataTag
	}

	return nil
}

// CreateIngestDecoder returns a decoder that is positioned at the start of the array
// under the specified top-level key (e.g., "nodes", "edges", "data").
// The returned decoder is ready to stream-decode each element of the array sequentially.
func CreateIngestDecoder(reader io.ReadSeeker, key string, targetDepth int) (*IngestDecoder, error) {
	if _, err := reader.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("error seeking to start of file: %w", err)
	} else {
		ingestDecoder := newIngestDecoder(reader)
		if err := SeekToKey(ingestDecoder.decoder, key, targetDepth); err != nil {
			return nil, fmt.Errorf("error seeking to %s tag: %w", key, err)
		} else {
			return ingestDecoder, nil
		}
	}
}
