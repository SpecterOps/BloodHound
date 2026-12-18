// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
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
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/specterops/bloodhound/cmd/api/src/utils/validation"
)

const oidcResponseBodyLimit = 1 << 20 // 1 MiB

// ValidateIssuerURL checks the configured issuer without resolving DNS
func ValidateIssuerURL(issuer string) error {
	if strings.Contains(issuer, "?") {
		return errors.New("issuer URL must not contain a query")
	}

	return ValidateEndpointURL(issuer)
}

// ValidateEndpointURL checks an OAuth authorization or token endpoint.
// An endpoint can contain query parameters. Check the raw delimiter because url.Parse drops an empty fragment
func ValidateEndpointURL(endpoint string) error {
	if strings.Contains(endpoint, "#") {
		return errors.New("URL must not contain a fragment")
	}

	return ValidateProviderURL(endpoint)
}

// ValidateProviderURL checks the HTTPS destination, including for a discovered jwks_uri
func ValidateProviderURL(rawURL string) error {
	if destination, err := url.Parse(rawURL); err != nil {
		return errors.New(validation.ErrorUrlInvalid)
	} else {
		return validateDestinationURL(destination)
	}
}

func validateDestinationURL(destination *url.URL) error {
	var host = strings.ToLower(strings.TrimSuffix(destination.Hostname(), "."))

	if err := validation.ValidateHTTPSURL(destination); err != nil {
		return err
	} else if host == "" {
		return errors.New(validation.ErrorURLHostnameRequired)
	} else if destination.User != nil {
		return errors.New("URL must not contain user information")
	} else if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return errors.New("hostname must not be localhost")
	} else if address, err := netip.ParseAddr(host); err == nil && !isAllowedDestination(address) {
		return errors.New("URL must use a permitted public IP address")
	}

	return nil
}

func newHTTPClient(baseTransport *http.Transport, lookupIP func(context.Context, string, string) ([]netip.Addr, error)) *http.Client {
	var (
		settings = baseTransport.Clone()
		dial     = settings.DialContext
	)

	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}

	// Start with a fresh transport so proxy and TLS dial hooks cannot bypass destination checks
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return dialDestination(ctx, network, address, lookupIP, dial)
		},
		TLSClientConfig:        settings.TLSClientConfig,
		TLSHandshakeTimeout:    settings.TLSHandshakeTimeout,
		DisableKeepAlives:      settings.DisableKeepAlives,
		DisableCompression:     settings.DisableCompression,
		MaxIdleConns:           settings.MaxIdleConns,
		MaxIdleConnsPerHost:    settings.MaxIdleConnsPerHost,
		MaxConnsPerHost:        settings.MaxConnsPerHost,
		IdleConnTimeout:        settings.IdleConnTimeout,
		ResponseHeaderTimeout:  settings.ResponseHeaderTimeout,
		ExpectContinueTimeout:  settings.ExpectContinueTimeout,
		MaxResponseHeaderBytes: settings.MaxResponseHeaderBytes,
		WriteBufferSize:        settings.WriteBufferSize,
		ReadBufferSize:         settings.ReadBufferSize,
		ForceAttemptHTTP2:      settings.ForceAttemptHTTP2,
		HTTP2:                  settings.HTTP2,
		Protocols:              settings.Protocols,
	}

	return &http.Client{
		Transport: oidcTransport{
			transport: transport,
		},
		Timeout: 30 * time.Second,
	}
}

type oidcTransport struct {
	transport *http.Transport
}

func (s oidcTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	// Apply the same URL policy to initial requests and every redirect
	if err := validateDestinationURL(request.URL); err != nil {
		if request.Body != nil {
			request.Body.Close()
		}
		return nil, err
	}

	if response, err := s.transport.RoundTrip(request); err != nil {
		return response, err
	} else {
		// Return a read error if the body exceeds the limit, even if its prefix is valid JSON.
		response.Body = http.MaxBytesReader(nil, response.Body, oidcResponseBodyLimit)
		return response, nil
	}
}

func dialDestination(ctx context.Context, network, address string, lookupIP func(context.Context, string, string) ([]netip.Addr, error), dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	var (
		host, port, err = net.SplitHostPort(address)
		addresses       []netip.Addr
		dialErrors      []error
	)

	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if ipAddress, err := netip.ParseAddr(host); err == nil {
		addresses = []netip.Addr{ipAddress}
	} else if addresses, err = lookupIP(ctx, "ip", host); err != nil {
		return nil, fmt.Errorf("resolve OIDC destination: %w", err)
	}

	if len(addresses) == 0 {
		return nil, errors.New("OIDC destination resolved to no addresses")
	}

	// Reject the entire result if DNS returns any prohibited address
	for _, ipAddress := range addresses {
		if !isAllowedDestination(ipAddress) {
			return nil, errors.New("OIDC destination is not a permitted public IP address")
		}
	}

	deadline, _ := ctx.Deadline()
	for index, ipAddress := range addresses {
		if err := ctx.Err(); err != nil {
			dialErrors = append(dialErrors, err)
			break
		}

		// Share the remaining time so a stalled address leaves time for fallbacks
		remainingAddresses := len(addresses) - index
		attemptCtx, cancelAttempt := context.WithTimeout(ctx, time.Until(deadline)/time.Duration(remainingAddresses))

		// Dial the validated IP directly. The request URL keeps its original TLS hostname
		connection, err := dial(attemptCtx, network, net.JoinHostPort(ipAddress.Unmap().String(), port))
		cancelAttempt()

		if err == nil {
			return connection, nil
		} else {
			dialErrors = append(dialErrors, err)
		}
	}

	return nil, errors.Join(dialErrors...)
}

var (
	// IANA currently allocates public IPv6 unicast addresses from this block
	globalIPv6Prefix = netip.MustParsePrefix("2000::/3")
	// Exclude special-purpose destinations that can pass Go's unicast and private-address checks
	prohibitedDestinationPrefixes = [...]netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),        // Reserved for "this network"
		netip.MustParsePrefix("100.64.0.0/10"),    // Shared address space, including some cloud metadata services
		netip.MustParsePrefix("168.63.129.16/32"), // Azure virtual IP for host platform services
		netip.MustParsePrefix("192.0.0.0/24"),     // IETF protocol assignments
		netip.MustParsePrefix("192.0.2.0/24"),     // Documentation (TEST-NET-1)
		netip.MustParsePrefix("192.88.99.0/24"),   // Deprecated 6to4 relay anycast block
		netip.MustParsePrefix("198.18.0.0/15"),    // Network device benchmarking
		netip.MustParsePrefix("198.51.100.0/24"),  // Documentation (TEST-NET-2)
		netip.MustParsePrefix("203.0.113.0/24"),   // Documentation (TEST-NET-3)
		netip.MustParsePrefix("240.0.0.0/4"),      // Reserved IPv4 space, including limited broadcast
		netip.MustParsePrefix("2001::/23"),        // IETF protocol assignments, including Teredo tunneling
		netip.MustParsePrefix("2001:db8::/32"),    // IPv6 documentation
		netip.MustParsePrefix("2002::/16"),        // 6to4 tunneling
		netip.MustParsePrefix("3fff::/20"),        // Additional IPv6 documentation space
	}
)

func isAllowedDestination(address netip.Addr) bool {
	address = address.Unmap()

	if !address.IsGlobalUnicast() || address.IsPrivate() || address.Zone() != "" {
		return false
	} else if address.Is6() && !globalIPv6Prefix.Contains(address) {
		return false
	}

	for _, prefix := range prohibitedDestinationPrefixes {
		if prefix.Contains(address) {
			return false
		}
	}

	return true
}
