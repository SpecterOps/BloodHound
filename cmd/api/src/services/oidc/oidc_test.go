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
	"net"
	"net/http"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPClientRejectsProhibitedURLsBeforeResolving(t *testing.T) {
	client := newHTTPClient(&http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			t.Error("a prohibited URL must not be dialed")
			return nil, errors.New("unexpected dial")
		},
	}, func(context.Context, string, string) ([]netip.Addr, error) {
		t.Error("a prohibited URL must not require DNS")
		return nil, errors.New("unexpected DNS lookup")
	})

	for _, testCase := range []struct {
		destination string
		wantError   string
	}{
		{destination: "http://example.com", wantError: "must use HTTPS"},
		{destination: "https://", wantError: "must include a hostname"},
		{destination: "https://user@example.com", wantError: "must not contain user information"},
		{destination: "https://localhost", wantError: "must not be localhost"},
		{destination: "https://[::1]", wantError: "must use a permitted public IP address"},
	} {
		t.Run(testCase.destination, func(t *testing.T) {
			_, err := client.Get(testCase.destination)
			require.ErrorContains(t, err, testCase.wantError)
		})
	}
}

func TestDialDestinationRejectsProhibitedAddresses(t *testing.T) {
	for _, address := range []string{
		"0.0.0.0", "10.0.0.1", "127.0.0.1", "169.254.169.254", "172.16.0.1",
		"192.168.0.1", "100.100.100.200", "168.63.129.16", "224.0.0.1",
		"::", "::1", "::ffff:127.0.0.1", "fd00:ec2::254", "fe80::1", "64:ff9b::a00:1",
	} {
		t.Run(address, func(t *testing.T) {
			lookup := func(context.Context, string, string) ([]netip.Addr, error) {
				t.Fatal("an IP literal must not require DNS")
				return nil, nil
			}
			dial := func(context.Context, string, string) (net.Conn, error) {
				t.Fatal("a prohibited destination must not be dialed")
				return nil, nil
			}
			_, err := dialDestination(context.Background(), "tcp", net.JoinHostPort(address, "443"), lookup, dial)
			require.ErrorContains(t, err, "not a permitted public IP address")
		})
	}
}

func TestDialDestinationChecksAllDNSAnswers(t *testing.T) {
	lookup := func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("127.0.0.1")}, nil
	}
	dial := func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("a mixed DNS answer must be rejected before dialing any address")
		return nil, nil
	}
	_, err := dialDestination(context.Background(), "tcp", "example.com:443", lookup, dial)
	require.ErrorContains(t, err, "not a permitted public IP address")
}

func TestDialDestinationUsesResolvedIPAddresses(t *testing.T) {
	var (
		dialedAddresses []string
		lookupCount     int
		dialError       = errors.New("test connection failure")
	)

	lookup := func(_ context.Context, network, host string) ([]netip.Addr, error) {
		lookupCount++
		assert.Equal(t, "ip", network)
		assert.Equal(t, "example.com", host)
		return []netip.Addr{netip.MustParseAddr("::ffff:93.184.216.34"), netip.MustParseAddr("2606:4700::1111")}, nil
	}
	dial := func(_ context.Context, network, address string) (net.Conn, error) {
		assert.Equal(t, "tcp", network)
		dialedAddresses = append(dialedAddresses, address)
		return nil, dialError
	}
	_, err := dialDestination(context.Background(), "tcp", "example.com:8443", lookup, dial)
	require.ErrorIs(t, err, dialError)
	assert.Equal(t, 1, lookupCount)
	assert.Equal(t, []string{"93.184.216.34:8443", "[2606:4700::1111]:8443"}, dialedAddresses)
}

func TestDialDestinationFallsBackAfterStalledAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var (
			overallDeadline = time.Now().Add(10 * time.Second)
			dialedAddresses []string
		)

		client, server := net.Pipe()
		defer client.Close()
		defer server.Close()

		lookup := func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("2606:4700::1111")}, nil
		}
		dial := func(ctx context.Context, network, address string) (net.Conn, error) {
			dialedAddresses = append(dialedAddresses, address)
			if address == "93.184.216.34:443" {
				<-ctx.Done()
				return nil, ctx.Err()
			}

			deadline, ok := ctx.Deadline()
			require.True(t, ok)
			require.True(t, deadline.After(time.Now()), "fallback needs time to connect")
			require.False(t, deadline.After(overallDeadline), "fallback must respect the overall deadline")
			return client, nil
		}

		connection, err := dialDestination(context.Background(), "tcp", "example.com:443", lookup, dial)
		require.NoError(t, err)
		assert.Same(t, client, connection)
		assert.Equal(t, []string{"93.184.216.34:443", "[2606:4700::1111]:443"}, dialedAddresses)
	})
}
