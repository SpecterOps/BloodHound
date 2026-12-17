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
package graphify_test

import (
	"log/slog"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/services/graphify/endpoint"
	"github.com/specterops/bloodhound/packages/go/chow/payload/payloadtest"
)

// BenchmarkIngestDecodeCollectorPayloads measures the ingest stage that follows validation for every file in
// BH_INGEST_PAYLOADS: seeking to the payload array, decoding each object, converting it, resolving
// relationship endpoints and building graph updates. Validation is done once during setup and is
// measured separately by BenchmarkValidatorCollectorPayloads. Graph writes are replaced with a counter, so the
// numbers reflect CPU and allocation cost only. Logging is discarded for the same reason, and because
// converters log for some real payloads (a domain trust without attributes, for one); those lines would
// otherwise split benchmark result lines and hide samples from benchstat. Each op runs every file of one
// set, so compare ns/file and MB/s rather than ns/op across sets.
//
//	BH_INGEST_PAYLOADS=/path/to/payloads go test -run '^$' -bench BenchmarkIngestDecodeCollectorPayloads -benchmem -count 6 ./cmd/api/src/services/graphify/
func BenchmarkIngestDecodeCollectorPayloads(b *testing.B) {
	var (
		sets           = payloadtest.LoadCollectorPayloads(b)
		resolver       = endpoint.NewResolver(idOnlyDatabase{})
		previousLogger = slog.Default()
	)

	slog.SetDefault(slog.New(slog.DiscardHandler))
	b.Cleanup(func() { slog.SetDefault(previousLogger) })

	for _, set := range sets {
		b.Run(set.Name(), func(b *testing.B) {
			var (
				preparedFiles = prepareIngestFiles(b, set)
				batch         = &countingBatch{}
				fileRuns      int64
			)

			b.ReportAllocs()
			b.SetBytes(set.Bytes)

			for b.Loop() {
				for _, file := range preparedFiles {
					if _, err := ingestPayloadFile(file, batch, resolver); err != nil {
						b.Fatalf("%s: %v", file.Name, err)
					}
					fileRuns++
				}
			}

			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(fileRuns), "ns/file")
			b.ReportMetric(float64(batch.nodeUpdates+batch.relationshipUpdates)/float64(fileRuns)*float64(len(preparedFiles)), "updates")
			b.ReportMetric(float64(set.Objects), "objects")
		})
	}
}
