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
package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/api"
	"github.com/specterops/bloodhound/cmd/api/src/services/upload"
	"github.com/specterops/bloodhound/cmd/api/src/utils"
	"github.com/specterops/bloodhound/packages/go/headers"
	"github.com/specterops/bloodhound/packages/go/mediatypes"
	"github.com/specterops/bloodhound/packages/go/params"
	"github.com/specterops/bloodhound/packages/go/responses"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/parse"
	"github.com/specterops/bloodhound/server/opengraphschema/internal/services"
)

type ExtensionMinimalView struct {
	ExtensionID int32  `json:"extension_id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Namespace   string `json:"namespace"`
	Version     string `json:"version"`
}

type ExtensionView struct {
	ID        int32     `json:"id"`
	Name      string    `json:"name"`
	Namespace string    `json:"namespace"`
	Version   string    `json:"version"`
	IsBuiltIn bool      `json:"is_builtin"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ExtensionsView struct {
	Extensions []ExtensionView `json:"extensions"`
}

func (s ExtensionsView) JSONView() ([]byte, error) {
	return json.Marshal(s)
}

// Note: Display name is used for name for extension view
func buildExtensionView(extension services.Extension) ExtensionView {
	return ExtensionView{
		ID:        extension.ID,
		Name:      extension.DisplayName,
		Namespace: extension.Namespace,
		Version:   extension.Version,
		IsBuiltIn: extension.IsBuiltin,
		CreatedAt: extension.CreatedAt,
		UpdatedAt: extension.UpdatedAt,
	}
}

func buildExtensionsView(extensions []services.Extension) ExtensionsView {
	var view = ExtensionsView{Extensions: make([]ExtensionView, 0, len(extensions))}

	for _, extension := range extensions {
		view.Extensions = append(view.Extensions, buildExtensionView(extension))
	}

	return view
}

// UpsertExtension saves an uploaded extension, replacing the one with the same name if there is one. The upload is
// either a JSON document or a zip bundle of its parts.
func (s *Handlers) UpsertExtension(response http.ResponseWriter, request *http.Request) {
	var (
		ctx   = request.Context()
		isZip bool
	)

	if request.Body == nil {
		responses.WriteError(ctx, http.StatusBadRequest, "open graph extension payload cannot be empty", response)
		return
	}

	request.Body = http.MaxBytesReader(response, request.Body, api.DefaultAPIPayloadReadLimitBytes)
	defer request.Body.Close()

	switch {
	case utils.HeaderMatches(request.Header, headers.ContentType.String(), mediatypes.ApplicationJson.String()):
		isZip = false
	case utils.HeaderMatches(request.Header, headers.ContentType.String(), upload.AllowedZipFileUploadTypes()...):
		isZip = true
	default:
		responses.WriteError(ctx, http.StatusUnsupportedMediaType, fmt.Sprintf("invalid content-type: %s; Content type must be application/json or application/zip", request.Header[headers.ContentType.String()]), response)
		return
	}

	if graphExtensionInput, err := parse.ParseExtension(request.Body, isZip, api.DefaultAPIPayloadReadLimitBytes); err != nil {
		responses.WriteError(ctx, http.StatusBadRequest, err.Error(), response)
		return
	} else if result, err := s.service.UpsertExtension(ctx, graphExtensionInput); errors.Is(err, services.ErrGraphExtensionValidation) || errors.Is(err, services.ErrGraphExtensionBuiltIn) {
		responses.WriteError(ctx, http.StatusBadRequest, err.Error(), response)
		return
	} else if err != nil {
		responses.WriteInternalServerError(ctx, err, response)
		return
	} else if result.ExtensionExisted {
		response.WriteHeader(http.StatusOK)
	} else {
		response.WriteHeader(http.StatusCreated)
	}
}

func (s *Handlers) ListExtensions(response http.ResponseWriter, request *http.Request) {
	var ctx = request.Context()
	if extensions, _, err := s.service.ListExtensions(ctx, nil, params.SortItems{{Field: "display_name", Direction: params.Ascending}}, 0, 0); err != nil {
		responses.WriteInternalServerError(ctx, err, response)
	} else {
		responses.WriteBasic(ctx, buildExtensionsView(extensions), http.StatusOK, response)
	}
}
