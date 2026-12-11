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
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/bloodhoundad/azurehound/v2/enums"
	"github.com/specterops/bloodhound/packages/go/ingestjson"
)

var (
	ErrDataTagNotFound     = errors.New("no data tag found")
	ErrInvalidDataTag      = errors.New("invalid data tag found")
	ErrJSONDecoderInternal = errors.New("json decoder internal error")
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

// Decode reads the next array element into target, which must be a non-nil pointer to a zero value. The result
// is what encoding/json would give; see ingestjson.Unmarshal.
func (s *IngestDecoder) Decode(target any) error {
	rawValue, err := s.decoder.ReadValue()
	if err != nil {
		return err
	}

	return ingestjson.Unmarshal(rawValue, target)
}

// DecodeAzureBase reads the next array element, an AzureHound {"kind": ..., "data": ...} envelope, into target,
// which must point to a zero value. The result, including any error, is what encoding/json would give.
//
// The envelope is read one member at a time, so the data value is scanned and copied once. Decoding the whole
// element with Decode would scan data a second time only to copy it into AzureBase.Data.
func (s *IngestDecoder) DecodeAzureBase(target *AzureBase) error {
	if s.decoder.PeekKind() != jsontext.KindBeginObject {
		// null leaves target unchanged and any other value is a type error, as encoding/json reports them.
		rawValue, err := s.decoder.ReadValue()
		if err != nil {
			return err
		}

		return json.Unmarshal(rawValue, target)
	}

	if _, err := s.decoder.ReadToken(); err != nil {
		return err
	}

	for s.decoder.PeekKind() != jsontext.KindEndObject {
		nameToken, err := s.decoder.ReadToken()
		if err != nil {
			return err
		}

		// encoding/json matches names case-insensitively, and a repeated name keeps its last value.
		switch name := nameToken.String(); {
		case strings.EqualFold(name, "kind"):
			if err := s.decodeAzureKind(name, target); err != nil {
				return err
			}
		case strings.EqualFold(name, "data"):
			rawData, err := s.decoder.ReadValue()
			if err != nil {
				return err
			}

			// The same copy json.RawMessage.UnmarshalJSON makes; rawData is only valid until the next read.
			target.Data = append(target.Data[:0], rawData...)
		default:
			if err := s.decoder.SkipValue(); err != nil {
				return err
			}
		}
	}

	_, err := s.decoder.ReadToken()
	return err
}

// decodeAzureKind reads the value of the envelope member name, which matched "kind", into target.Kind.
func (s *IngestDecoder) decodeAzureKind(name string, target *AzureBase) error {
	switch s.decoder.PeekKind() {
	case jsontext.KindString:
		kindToken, err := s.decoder.ReadToken()
		if err != nil {
			return err
		}

		target.Kind = enums.Kind(kindToken.String())
		return nil
	case jsontext.KindNull:
		// null leaves the field unchanged, as encoding/json does.
		_, err := s.decoder.ReadToken()
		return err
	default:
		// Any other value is a type error. Have encoding/json report it so the error is the one it gives.
		rawKind, err := s.decoder.ReadValue()
		if err != nil {
			return err
		}

		encodedName, err := json.Marshal(name)
		if err != nil {
			return err
		}

		envelope := append(append(append(append([]byte("{"), encodedName...), ':'), rawKind...), '}')
		if err := json.Unmarshal(envelope, new(AzureBase)); err != nil {
			return err
		}

		return fmt.Errorf("unexpected azure kind value %s", rawKind)
	}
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
