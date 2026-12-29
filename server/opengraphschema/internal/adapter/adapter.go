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

// Package adapter lets code outside the open graph schema slice read, list and save extensions.
package adapter

//go:generate go tool mockery

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/parse"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
)

// Service is the part of the slice's service that the adapter hands work to.
type Service interface {
	// ListExtensions returns a page of the extensions that match the filters, along with the total count.
	ListExtensions(ctx context.Context, extensionFilters params.Filters, sort params.SortItems, skip, limit int) ([]services.Extension, int, error)

	// UpsertExtension creates or updates an extension along with all of its schema.
	UpsertExtension(ctx context.Context, graphExtensionInput services.GraphExtensionInput) (services.GraphExtensionUpsertResult, error)
}

// ExtensionAdapter gives callers outside the slice one place to turn an extension file into input and save it.
type ExtensionAdapter struct {
	// service lists and saves extensions.
	service Service
}

// NewExtensionAdapter builds an ExtensionAdapter on top of the given service.
func NewExtensionAdapter(service Service) *ExtensionAdapter {
	return &ExtensionAdapter{
		service: service,
	}
}

// ParseExtension reads a JSON extension, or a ZIP bundle of its parts when isZip is set.
func (s *ExtensionAdapter) ParseExtension(data io.Reader, isZip bool) (services.GraphExtensionInput, error) {
	var limitedData = http.MaxBytesReader(nil, io.NopCloser(data), api.DefaultAPIPayloadReadLimitBytes)

	if content, err := io.ReadAll(limitedData); err != nil && isZip {
		return services.GraphExtensionInput{}, fmt.Errorf("failed to read zip payload: %w", err)
	} else if err != nil {
		return services.GraphExtensionInput{}, fmt.Errorf("unable to decode graph extension payload: %w", err)
	} else {
		return parse.ParseExtension(bytes.NewReader(content), isZip, api.DefaultAPIPayloadReadLimitBytes)
	}
}

// ListExtensions returns a page of the extensions that match the filters, along with the total count.
func (s *ExtensionAdapter) ListExtensions(ctx context.Context, extensionFilters params.Filters, sort params.SortItems, skip, limit int) ([]services.Extension, int, error) {
	return s.service.ListExtensions(ctx, extensionFilters, sort, skip, limit)
}

// UpsertExtension creates or updates an extension along with all of its schema.
func (s *ExtensionAdapter) UpsertExtension(ctx context.Context, graphExtensionInput services.GraphExtensionInput) (services.GraphExtensionUpsertResult, error) {
	return s.service.UpsertExtension(ctx, graphExtensionInput)
}
