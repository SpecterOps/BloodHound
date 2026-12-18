// Copyright 2025 Specter Ops, Inc.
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

package oidc

import (
	"context"
	"net"
	"net/http"
	"net/netip"

	"github.com/coreos/go-oidc/v3/oidc"
)

//go:generate go run go.uber.org/mock/mockgen -copyright_file=../../../../../LICENSE.header -destination=./mocks/oidc.go -package=mocks . Service

var oidcHTTPClient = newHTTPClient(http.DefaultTransport.(*http.Transport), net.DefaultResolver.LookupNetIP)

// Service wraps go-oidc so discovery, signing-key retrieval, and token exchange share the same HTTP client
type Service interface {
	NewProvider(ctx context.Context, issuer string) (*oidc.Provider, error)
	DoRequest(request *http.Request) (*http.Response, error)
}

type Client struct {
	httpClient *http.Client
}

// NewClient applies the OIDC destination policy to a transport with custom network settings
func NewClient(transport *http.Transport, lookupIP func(context.Context, string, string) ([]netip.Addr, error)) *Client {
	return &Client{httpClient: newHTTPClient(transport, lookupIP)}
}

// client returns the configured HTTP client or falls back to the shared OIDC client
func (s *Client) client() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}

	return oidcHTTPClient
}

func (s *Client) NewProvider(ctx context.Context, issuer string) (*oidc.Provider, error) {
	if err := ValidateIssuerURL(issuer); err != nil {
		return nil, err
	}

	discoveryContext := oidc.ClientContext(ctx, s.client())

	return oidc.NewProvider(discoveryContext, issuer)
}

func (s *Client) DoRequest(request *http.Request) (*http.Response, error) {
	return s.client().Do(request)
}
