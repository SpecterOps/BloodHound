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
package payload_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/json/jsontext"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/specterops/bloodhound/packages/go/chow/payload"
	"github.com/specterops/bloodhound/packages/go/chow/payload/payloadtest"
)

const (
	// envGoldenDirectory names the directory holding recorded validator outcomes. Keep it outside the
	// repository: validation reports quote raw objects from the collector payloads.
	envGoldenDirectory = "BH_INGEST_PAYLOADS_GOLDEN"
	// envUpdateGolden, when set to 1, records outcomes instead of comparing against them.
	envUpdateGolden = "BH_INGEST_PAYLOADS_UPDATE_GOLDEN"

	maxReportedMismatches = 5
	maxReportedBytes      = 2048
)

type criticalErrorOutcome struct {
	Message string
	Error   string
}

type validatorOutcome struct {
	ParsedData       payload.ParsedData
	Error            string
	CriticalErrors   []criticalErrorOutcome
	ValidationErrors []payload.ValidationError
}

type fileOutcome struct {
	ParseMetadata    validatorOutcome
	ParseAndValidate validatorOutcome
}

// TestValidatorCollectorPayloadParity records what the validator returns for every collector payload file and compares later
// runs against that record, so a parser rewrite can show it returns the same results on real data.
// Besides each payload file it checks a copy truncated halfway through, which exercises the error paths.
//
// Record a baseline before changing the validator, then compare after:
//
//	BH_INGEST_PAYLOADS=/path/to/payloads BH_INGEST_PAYLOADS_GOLDEN=/path/outside/repo BH_INGEST_PAYLOADS_UPDATE_GOLDEN=1 go test -run TestValidatorCollectorPayloadParity ./packages/go/chow/payload/
//	BH_INGEST_PAYLOADS=/path/to/payloads BH_INGEST_PAYLOADS_GOLDEN=/path/outside/repo go test -run TestValidatorCollectorPayloadParity ./packages/go/chow/payload/
func TestValidatorCollectorPayloadParity(t *testing.T) {
	t.Parallel()

	var (
		sets            = payloadtest.LoadCollectorPayloads(t)
		goldenDirectory = os.Getenv(envGoldenDirectory)
		updateGolden    = os.Getenv(envUpdateGolden) == "1"
		schema, err     = payload.LoadSchema()
	)

	if goldenDirectory == "" {
		t.Skipf("%s is not set; skipping validator parity test", envGoldenDirectory)
	} else if err != nil {
		t.Fatalf("loading ingest schema: %v", err)
	}

	for _, set := range sets {
		t.Run(set.Name(), func(t *testing.T) {
			t.Parallel()

			var (
				goldenPath = filepath.Join(goldenDirectory, "validator_"+string(set.Collector)+"_"+string(set.Shape)+".json")
				outcomes   = make(map[string]fileOutcome, len(set.Files)*2)
			)

			for _, file := range set.Files {
				outcomes[file.Name] = runValidator(file.Content, schema)
				outcomes[file.Name+"#truncated"] = runValidator(file.Content[:len(file.Content)/2], schema)

				if set.Collector == payloadtest.CollectorOpenGraph && set.Shape == payloadtest.ShapeProduction {
					schemaInvalid := runValidator(breakOpenGraphSchema(t, file.Content), schema)
					if len(schemaInvalid.ParseAndValidate.ValidationErrors) == 0 {
						t.Fatalf("%s: removing required kinds and kind members produced no validation errors", file.Name)
					}

					outcomes[file.Name+"#schema-invalid"] = schemaInvalid
				}
			}

			current, err := json.MarshalIndent(outcomes, "", "  ")
			if err != nil {
				t.Fatalf("encoding outcomes: %v", err)
			}

			if updateGolden {
				if err := os.MkdirAll(goldenDirectory, 0o700); err != nil {
					t.Fatalf("creating golden directory: %v", err)
				} else if err := os.WriteFile(goldenPath, current, 0o600); err != nil {
					t.Fatalf("writing golden file: %v", err)
				}

				t.Logf("recorded %d outcomes to %s", len(outcomes), goldenPath)
				return
			}

			recorded, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("reading golden file (record one with %s=1): %v", envUpdateGolden, err)
			}

			if !bytes.Equal(recorded, current) {
				reportMismatches(t, recorded, current)
			}
		})
	}
}

func runValidator(content []byte, schema payload.Schema) fileOutcome {
	var (
		metadataValidator = payload.NewValidator(bytes.NewReader(content), schema)
		fullValidator     = payload.NewValidator(bytes.NewReader(content), schema)
		outcome           fileOutcome
	)

	parsedData, err := metadataValidator.ParseMetadata()
	outcome.ParseMetadata = newValidatorOutcome(parsedData, payload.ValidationReport{}, err)

	parsedData, report, err := fullValidator.ParseAndValidate()
	outcome.ParseAndValidate = newValidatorOutcome(parsedData, report, err)

	return outcome
}

// breakOpenGraphSchema removes the required top-level "kinds" member of the first few nodes and "kind" member of
// the first few edges, so that schema validation reports errors for them while the rest of the file stays valid.
// Each selected object is located by its byte offsets while decoding, encoded again and put back in place of the
// original; every other byte is kept.
func breakOpenGraphSchema(t *testing.T, content []byte) []byte {
	t.Helper()

	const brokenObjects = 3

	type objectSpan struct {
		start  int64
		end    int64
		member string
	}

	var (
		decoder = jsontext.NewDecoder(bytes.NewReader(content), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
		// requiredMembers maps each OpenGraph array to the required member removed from its objects.
		requiredMembers = map[string]string{"nodes": "kinds", "edges": "kind"}
		spansByArray    = map[string][]objectSpan{}
		spans           []objectSpan
		broken          bytes.Buffer
		cursor          int64
	)

	readToken := func(expectedKind jsontext.Kind) jsontext.Token {
		token, err := decoder.ReadToken()
		if err != nil {
			t.Fatalf("decoding OpenGraph payload: %v", err)
		} else if expectedKind != 0 && token.Kind() != expectedKind {
			t.Fatalf("decoding OpenGraph payload: got %v, want %v", token.Kind(), expectedKind)
		}

		return token
	}

	skipValue := func() {
		if err := decoder.SkipValue(); err != nil {
			t.Fatalf("decoding OpenGraph payload: %v", err)
		}
	}

	// forEachMember reads one object and calls visit with each member name; visit must consume the member's value.
	forEachMember := func(visit func(name string)) {
		readToken('{')
		for decoder.PeekKind() != '}' {
			visit(readToken('"').String())
		}
		readToken('}')
	}

	// recordArray records the offsets of the first few elements of an OpenGraph array. A repeated array name
	// replaces the earlier array, as encoding/json does.
	recordArray := func(arrayName string) {
		var arraySpans []objectSpan

		readToken('[')
		for decoder.PeekKind() != ']' {
			rawObject, err := decoder.ReadValue()
			if err != nil {
				t.Fatalf("decoding OpenGraph %s: %v", arrayName, err)
			}

			if len(arraySpans) < brokenObjects {
				end := decoder.InputOffset()
				arraySpans = append(arraySpans, objectSpan{start: end - int64(len(rawObject)), end: end, member: requiredMembers[arrayName]})
			}
		}
		readToken(']')

		spansByArray[arrayName] = arraySpans
	}

	forEachMember(func(name string) {
		if name != "graph" {
			skipValue()
			return
		}

		forEachMember(func(name string) {
			if _, isOpenGraphArray := requiredMembers[name]; isOpenGraphArray {
				recordArray(name)
			} else {
				skipValue()
			}
		})
	})

	spans = append(spansByArray["nodes"], spansByArray["edges"]...)
	slices.SortFunc(spans, func(first, second objectSpan) int { return cmp.Compare(first.start, second.start) })

	for _, span := range spans {
		var members map[string]json.RawMessage

		if err := json.Unmarshal(content[span.start:span.end], &members); err != nil {
			t.Fatalf("decoding OpenGraph object: %v", err)
		}

		delete(members, span.member)

		mutated, err := json.Marshal(members)
		if err != nil {
			t.Fatalf("encoding OpenGraph object: %v", err)
		}

		broken.Write(content[cursor:span.start])
		broken.Write(mutated)
		cursor = span.end
	}

	broken.Write(content[cursor:])

	return broken.Bytes()
}

func newValidatorOutcome(parsedData payload.ParsedData, report payload.ValidationReport, err error) validatorOutcome {
	outcome := validatorOutcome{
		ParsedData:       parsedData,
		ValidationErrors: report.ValidationErrors,
	}

	if err != nil {
		outcome.Error = err.Error()
	}

	for _, criticalError := range report.CriticalErrors {
		criticalOutcome := criticalErrorOutcome{Message: criticalError.Message}
		if criticalError.Error != nil {
			criticalOutcome.Error = criticalError.Error.Error()
		}

		outcome.CriticalErrors = append(outcome.CriticalErrors, criticalOutcome)
	}

	return outcome
}

func reportMismatches(t *testing.T, recorded, current []byte) {
	t.Helper()

	var (
		recordedOutcomes map[string]json.RawMessage
		currentOutcomes  map[string]json.RawMessage
		mismatchedNames  []string
	)

	if err := json.Unmarshal(recorded, &recordedOutcomes); err != nil {
		t.Fatalf("decoding golden file: %v", err)
	} else if err := json.Unmarshal(current, &currentOutcomes); err != nil {
		t.Fatalf("decoding current outcomes: %v", err)
	}

	for name, currentOutcome := range currentOutcomes {
		if recordedOutcome, found := recordedOutcomes[name]; !found || !bytes.Equal(recordedOutcome, currentOutcome) {
			mismatchedNames = append(mismatchedNames, name)
		}
	}

	for name := range recordedOutcomes {
		if _, found := currentOutcomes[name]; !found {
			mismatchedNames = append(mismatchedNames, name)
		}
	}

	sort.Strings(mismatchedNames)
	t.Errorf("%d of %d files differ from the recorded outcomes", len(mismatchedNames), len(recordedOutcomes))

	for index, name := range mismatchedNames {
		if index == maxReportedMismatches {
			t.Errorf("... and %d more", len(mismatchedNames)-maxReportedMismatches)
			break
		}

		t.Errorf("%s\nrecorded: %s\ncurrent:  %s", name, truncateForReport(recordedOutcomes[name]), truncateForReport(currentOutcomes[name]))
	}
}

func truncateForReport(raw json.RawMessage) string {
	if len(raw) > maxReportedBytes {
		return string(raw[:maxReportedBytes]) + "..."
	}

	return string(raw)
}
