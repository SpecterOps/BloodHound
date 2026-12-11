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
	"testing"

	"github.com/specterops/bloodhound/packages/go/chow/payload"
	"github.com/specterops/bloodhound/packages/go/chow/payload/payloadtest"
)

// validatorMode is one way ingest drives the validator:
//   - ParseMetadata runs on every JSON file at ingest time (datapipe and graphify ReadFileForIngest).
//   - ParseAndValidate runs on every JSON file at upload time and on files from zip uploads at ingest time.
type validatorMode struct {
	name string
	run  func(validator *payload.Validator) error
}

var validatorModes = []validatorMode{
	{
		name: "ParseMetadata",
		run: func(validator *payload.Validator) error {
			_, err := validator.ParseMetadata()
			return err
		},
	},
	{
		name: "ParseAndValidate",
		run: func(validator *payload.Validator) error {
			_, _, err := validator.ParseAndValidate()
			return err
		},
	},
}

// BenchmarkValidatorCollectorPayloads measures the validator against the collector payloads in BH_INGEST_PAYLOADS. Each op
// runs every file of one set, so compare ns/file and MB/s rather than ns/op across sets.
//
//	BH_INGEST_PAYLOADS=/path/to/payloads go test -run '^$' -bench BenchmarkValidatorCollectorPayloads -benchmem -count 10 ./packages/go/chow/payload/
func BenchmarkValidatorCollectorPayloads(b *testing.B) {
	var (
		sets        = payloadtest.LoadCollectorPayloads(b)
		schema, err = payload.LoadSchema()
	)

	if err != nil {
		b.Fatalf("loading ingest schema: %v", err)
	}

	for _, mode := range validatorModes {
		for _, set := range sets {
			b.Run(mode.name+"/"+set.Name(), func(b *testing.B) {
				var fileRuns int64

				b.ReportAllocs()
				b.SetBytes(set.Bytes)

				for b.Loop() {
					for _, file := range set.Files {
						validator := payload.NewValidator(bytes.NewReader(file.Content), schema)
						if err := mode.run(&validator); err != nil {
							b.Fatalf("%s: %v", file.Name, err)
						}
						fileRuns++
					}
				}

				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(fileRuns), "ns/file")
				b.ReportMetric(float64(len(set.Files)), "files")
				b.ReportMetric(float64(set.Objects), "objects")
			})
		}
	}
}
