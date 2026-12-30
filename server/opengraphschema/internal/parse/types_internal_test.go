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

package parse

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
	"github.com/stretchr/testify/require"
)

// TestParseInfoPayload checks how info payloads are converted and wrapped.
func TestParseInfoPayload(t *testing.T) {
	t.Parallel()

	var testCases = []struct {
		name    string
		input   map[string]KindInfoPayload
		want    services.KindInfoInputs
		wantErr string
	}{
		{
			name: "success_-_empty_info",
			want: services.KindInfoInputs{},
		},
		{
			name:  "success_-_wraps_markdown",
			input: map[string]KindInfoPayload{"overview": {Title: "Overview", Position: 1, Markdown: json.RawMessage(`{"content":"# Test"}`)}},
			want:  services.KindInfoInputs{{InfoKey: "overview", Title: "Overview", Position: 1, Content: json.RawMessage(`{"markdown":{"content":"# Test"}}`)}},
		},
		{
			name: "success_-_multiple_entries",
			input: map[string]KindInfoPayload{
				"overview": {Title: "Overview", Position: 0, Markdown: json.RawMessage(`{"content":"# Overview"}`)},
				"details":  {Title: "Details", Position: 1, Markdown: json.RawMessage(`{"content":"## Details"}`)},
			},
			want: services.KindInfoInputs{
				{InfoKey: "overview", Title: "Overview", Position: 0, Content: json.RawMessage(`{"markdown":{"content":"# Overview"}}`)},
				{InfoKey: "details", Title: "Details", Position: 1, Content: json.RawMessage(`{"markdown":{"content":"## Details"}}`)},
			},
		},
		{
			name:  "success_-_blank_markdown_content",
			input: map[string]KindInfoPayload{"empty": {Title: "Empty", Position: 1, Markdown: json.RawMessage(`{"content":""}`)}},
			want:  services.KindInfoInputs{{InfoKey: "empty", Title: "Empty", Position: 1, Content: json.RawMessage(`{"markdown":{"content":""}}`)}},
		},
		{
			name:  "success_-_empty_markdown_gets_default",
			input: map[string]KindInfoPayload{"test": {Title: "Test", Position: 1, Markdown: json.RawMessage{}}},
			want:  services.KindInfoInputs{{InfoKey: "test", Title: "Test", Position: 1, Content: json.RawMessage(`{"markdown":{"content":""}}`)}},
		},
		{
			name:  "success_-_missing_markdown_gets_default",
			input: map[string]KindInfoPayload{"test": {Title: "Test", Position: 1}},
			want:  services.KindInfoInputs{{InfoKey: "test", Title: "Test", Position: 1, Content: json.RawMessage(`{"markdown":{"content":""}}`)}},
		},
		{
			name:  "success_-_zero_position",
			input: map[string]KindInfoPayload{"zero": {Title: "Zero", Markdown: json.RawMessage(`{"content":"# Test"}`)}},
			want:  services.KindInfoInputs{{InfoKey: "zero", Title: "Zero", Content: json.RawMessage(`{"markdown":{"content":"# Test"}}`)}},
		},
		{
			name:    "error_-_invalid_markdown_json",
			input:   map[string]KindInfoPayload{"bad": {Title: "Bad", Position: 1, Markdown: json.RawMessage(`{invalid json`)}},
			wantErr: "failed to wrap markdown content for info key bad",
		},
		{
			name:    "error_-_position_exceeds_int32",
			input:   map[string]KindInfoPayload{"overflow": {Title: "Overflow", Position: math.MaxInt32 + 1}},
			wantErr: "is outside the int32 range",
		},
		{
			name:    "error_-_position_below_int32",
			input:   map[string]KindInfoPayload{"underflow": {Title: "Underflow", Position: math.MinInt32 - 1}},
			wantErr: "is outside the int32 range",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			infoInputs, err := parseInfoPayload(testCase.input)

			if testCase.wantErr != "" {
				require.ErrorContains(t, err, testCase.wantErr)
				return
			}

			require.NoError(t, err)
			// Entries come from a map, so their order is not fixed.
			require.ElementsMatch(t, testCase.want, infoInputs)
			require.NotNil(t, infoInputs)
		})
	}
}
