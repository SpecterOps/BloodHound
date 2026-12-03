// Copyright 2023 Specter Ops, Inc.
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

package config

import (
	"fmt"

	"github.com/specterops/dawgs/drivers/neo4j"

	"github.com/specterops/bloodhound/cmd/api/src/serde"
)

func NewDefaultAdminConfiguration() (DefaultAdminConfiguration, error) {
	if generatedPassword, err := GenerateSecureRandomString(32); err != nil {
		return DefaultAdminConfiguration{}, fmt.Errorf("failed to generate default password: %w", err)
	} else {
		return DefaultAdminConfiguration{
			PrincipalName: "admin",
			Password:      generatedPassword,
			EmailAddress:  "admin@example.com",
			FirstName:     "Admin",
			LastName:      "User",
			ExpireNow:     true,
		}, nil
	}
}

// NewDefaultConnectionConfiguration takes a connection string and returns a new Configuration
// struct containing all documented configuration defaults as well as the database connection string
func NewDefaultConnectionConfiguration(connection string) (Configuration, error) {
	cfg, err := NewDefaultConfiguration()
	if err != nil {
		return cfg, err
	}

	cfg.Database.Connection = connection
	return cfg, nil
}

// NewDefaultConfiguration returns a new Configuration struct containing all documented
// configuration defaults.
func NewDefaultConfiguration() (Configuration, error) {
	// Generate a new 256-bit key using random bytes converted to Base64 encoding
	if jwtSigningKey, err := GenerateRandomBase64String(32); err != nil {
		return Configuration{}, fmt.Errorf("failed to generate JWT signing key: %w", err)
	} else {
		return Configuration{
			Version:                         0,
			BindAddress:                     "127.0.0.1",
			SlowQueryThreshold:              100, // Threshold in ms for caching queries
			MaxGraphQueryCacheSize:          100, // Number of cache items for graph queries
			MaxAPICacheSize:                 200, // Number of cache items for API utilities
			MetricsPort:                     ":2112",
			RootURL:                         serde.MustParseURL("http://localhost"),
			WorkDir:                         "/opt/bhe/work",
			LogLevel:                        "INFO",
			CollectorsBasePath:              "/etc/bloodhound/collectors",
			EmbeddedExtensionsBasePath:      "/etc/bloodhound/extensions",
			CollectorsBucketURL:             serde.MustParseURL("https://bhe-hound-artifacts.s3.amazonaws.com/"),
			DatapipeInterval:                60,
			EnableStartupWaitPeriod:         true,
			EnableAPILogging:                true,
			DisableAnalysis:                 false,
			DisableCypherComplexityLimit:    false,
			DisableIngest:                   false,
			DisableMigrations:               false,
			EnableCypherMutations:           false,
			RecreateDefaultAdmin:            false,
			ForceDownloadEmbeddedCollectors: false,
			DisableEmbeddedCollectors:       false,
			GraphQueryMemoryLimit:           2,     // 2 GiB by default
			EnableTextLogger:                false, // Default to JSON logging
			TLS:                             TLSConfiguration{},
			SAML:                            SAMLConfiguration{},
			GraphDriver:                     neo4j.DriverName, // Default to PG as the graph driver
			DefaultAdmin: DefaultAdminConfiguration{
				Enabled: true,
			},
			Database: DatabaseConfiguration{
				MaxConcurrentSessions: 10,
				TraversalStateLimit:   5_000_000,
				TraversalByteLimit:    2 * 1024 * 1024 * 1024, // 2GB
			},
			Neo4J: DatabaseConfiguration{
				MaxConcurrentSessions: 10,
			},
			Crypto: CryptoConfiguration{
				JWT: JWTConfiguration{
					SigningKey: jwtSigningKey,
				},
				Argon2: Argon2Configuration{
					MemoryKibibytes: 1024 * 1024 * 1, // Minimum recommended memory (1GiB)
					NumIterations:   1,
					NumThreads:      8, // Default recommendation for a backend server is 8 threads
				},
			},
			EnableUserAnalytics:  false,
			EnableAuditLogStdout: false,
			Teleport: TeleportConfiguration{
				DialAddress: "teleport:3080",
				WebAddress:  "localhost:3080",
			},
			SecretStore: SecretStoreConfiguration{
				Provider: "aws",
				Prefix:   "bhe/local",
			},
		}, nil
	}
}
