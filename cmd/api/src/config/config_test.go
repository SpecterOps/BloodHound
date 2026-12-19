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

package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/specterops/bloodhound/cmd/api/src/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetValuesFromEnv(t *testing.T) {
	t.Run("simulated env", func(t *testing.T) {
		const envPrefix = "test"
		var cfg config.Configuration

		assert.NotNil(t, config.SetValuesFromEnv(envPrefix, &cfg, []string{
			"test_crypto_argon2_memory_kibibytes=not a number value",
		}))

		assert.Nil(t, config.SetValuesFromEnv(envPrefix, &cfg, []string{
			"broken_env_var",
			"TEST_ROOT_URL=https://example.com/?q=query_test",
			"WAYLAND_DISPLAY=wayland-1",
			"XCURSOR_SIZE=24",
			"XDG_CONFIG_DIRS=/etc/xdg",
			"XDG_DATA_DIRS=/usr/local/share:/usr/share",
			"test_bind_addr=0.0.0.0",
			"XDG_RUNTIME_DIR=/run/user/1000",
			"XDG_SEAT=seat0",
			"XDG_SESSION_CLASS=user",
			"XDG_SESSION_ID=1",
			"XDG_SESSION_TYPE=wayland",
			"test_crypto_argon2_memory_kibibytes= 10 ",
			"test_this_path_does_not_exist=10",
		}))

		assert.Equal(t, "https://example.com/?q=query_test", cfg.RootURL.String())
		assert.Equal(t, "0.0.0.0", cfg.BindAddress)
		assert.Equal(t, uint32(10), cfg.Crypto.Argon2.MemoryKibibytes)
	})

	t.Run("database configuration", func(t *testing.T) {
		const envPrefix = "bhe"
		var cfg config.Configuration

		assert.Nil(t, config.SetValuesFromEnv(envPrefix, &cfg, []string{
			"bhe_neo4j_addr=localhost:7070",
			"bhe_neo4j_database=neo4j",
			"bhe_neo4j_username=neo4j",
			"bhe_neo4j_secret=neo4jj",

			"bhe_database_addr=localhost:5432",
			"bhe_database_database=bhe",
			"bhe_database_username=bhe",
			"bhe_database_secret=supersecretpassword",
		}))

		assert.Equal(t, "neo4j://neo4j:neo4jj@localhost:7070/neo4j", cfg.Neo4J.Neo4JConnectionString())
		assert.Equal(t, "postgresql://bhe:supersecretpassword@localhost:5432/bhe", cfg.Database.PostgreSQLConnectionString())
	})

	t.Run("instance bucket configuration", func(t *testing.T) {
		const envPrefix = "bhe"
		var cfg config.Configuration

		require.NoError(t, config.SetValuesFromEnv(envPrefix, &cfg, []string{
			"BHE_STORAGE_INSTANCE_BUCKET_NAME=test-bucket",
			"BHE_STORAGE_INSTANCE_BUCKET_REGION=us-east-1",
		}))

		assert.Equal(t, "test-bucket", cfg.Storage.InstanceBucket.Name)
		assert.Equal(t, "us-east-1", cfg.Storage.InstanceBucket.Region)
	})

	// This test ensures that fields that could be considered sensitive are configurable through expected environment
	// variables. Not all fields in a given struct are necessarily sensitive and should not be included here.
	t.Run("all sensitive fields are configurable", func(t *testing.T) {
		const (
			envPrefix = "bhe"

			SAMLSPCERT        = "bhe_saml_sp_cert"
			SAMLSPKEY         = "bhe_saml_sp_key"
			TLSCERTFILE       = "bhe_tls_cert_file"
			TLSKEYFILE        = "bhe_tls_key_file"
			DBCONN            = "bhe_database_connection"
			DBADDR            = "bhe_database_addr"
			DBUSER            = "bhe_database_username"
			DBSECRET          = "bhe_database_secret"
			DBDB              = "bhe_database_database"
			NEOCONN           = "bhe_neo4j_connection"
			NEOADDR           = "bhe_neo4j_addr"
			NEOUSER           = "bhe_neo4j_username"
			NEOSECRET         = "bhe_neo4j_secret"
			NEODB             = "bhe_neo4j_database"
			JWTSIGNKEY        = "bhe_crypto_jwt_signing_key"
			DEFADMINPRINCNAME = "bhe_default_admin_principal_name"
			DEFADMINPASS      = "bhe_default_admin_password"
			DEFADMINEMAIL     = "bhe_default_admin_email_address"
			DEFADMINFIRST     = "bhe_default_admin_first_name"
			DEFADMINLAST      = "bhe_default_admin_last_name"
		)

		var (
			cfg        config.Configuration
			envOptions []string

			options = map[string]string{
				SAMLSPCERT:        "thisisacert",
				SAMLSPKEY:         "thisisacertkey",
				TLSCERTFILE:       "thisisacertfilepath",
				TLSKEYFILE:        "thisisakeyfilepath",
				DBCONN:            "databaseconnectionstring",
				DBADDR:            "databaseaddress",
				DBUSER:            "databaseuser",
				DBSECRET:          "databasesecret",
				DBDB:              "databasedatabase",
				NEOCONN:           "neo4jconnectionstring",
				NEOADDR:           "neo4jaddress",
				NEOUSER:           "neo4juser",
				NEOSECRET:         "neo4jsecret",
				NEODB:             "neo4jdatabase",
				JWTSIGNKEY:        "jwtsigningkey",
				DEFADMINPRINCNAME: "defaultadminprincipalname",
				DEFADMINPASS:      "defaultadminpassword",
				DEFADMINEMAIL:     "defaultadminemailaddress",
				DEFADMINFIRST:     "defaultadminfirstname",
				DEFADMINLAST:      "defaultadminlastname",
			}
		)

		envOptions = make([]string, 0, len(options))

		for k, v := range options {
			envOptions = append(envOptions, k+"="+v)
		}

		assert.Nil(t, config.SetValuesFromEnv(envPrefix, &cfg, envOptions))

		t.Run("saml", func(t *testing.T) {
			assert.Equal(t, options[SAMLSPCERT], cfg.SAML.ServiceProviderCertificate)
			assert.Equal(t, options[SAMLSPKEY], cfg.SAML.ServiceProviderKey)
		})

		t.Run("tls", func(t *testing.T) {
			assert.Equal(t, options[TLSCERTFILE], cfg.TLS.CertFile)
			assert.Equal(t, options[TLSKEYFILE], cfg.TLS.KeyFile)
		})

		t.Run("database", func(t *testing.T) {
			assert.Equal(t, options[DBCONN], cfg.Database.Connection)
			assert.Equal(t, options[DBADDR], cfg.Database.Address)
			assert.Equal(t, options[DBUSER], cfg.Database.Username)
			assert.Equal(t, options[DBSECRET], cfg.Database.Secret)
			assert.Equal(t, options[DBDB], cfg.Database.Database)
		})

		t.Run("neo4j", func(t *testing.T) {
			assert.Equal(t, options[NEOCONN], cfg.Neo4J.Connection)
			assert.Equal(t, options[NEOADDR], cfg.Neo4J.Address)
			assert.Equal(t, options[NEOUSER], cfg.Neo4J.Username)
			assert.Equal(t, options[NEOSECRET], cfg.Neo4J.Secret)
			assert.Equal(t, options[NEODB], cfg.Neo4J.Database)
		})

		t.Run("crypto", func(t *testing.T) {
			assert.Equal(t, options[JWTSIGNKEY], cfg.Crypto.JWT.SigningKey)
		})

		t.Run("default admin", func(t *testing.T) {
			assert.Equal(t, options[DEFADMINPRINCNAME], cfg.DefaultAdmin.PrincipalName)
			assert.Equal(t, options[DEFADMINPASS], cfg.DefaultAdmin.Password)
			assert.Equal(t, options[DEFADMINEMAIL], cfg.DefaultAdmin.EmailAddress)
			assert.Equal(t, options[DEFADMINFIRST], cfg.DefaultAdmin.FirstName)
			assert.Equal(t, options[DEFADMINLAST], cfg.DefaultAdmin.LastName)
		})
	})
}

func TestParseConfiguration_Storage(t *testing.T) {
	var serializedStorage []byte

	configuration, err := config.ParseConfiguration([]byte(`{
		"storage": {
			"instance_bucket": {
				"name": "test-bucket",
				"region": "us-east-1"
			},
			"file_services": {
				"ingest": {
					"provider": "s3",
					"prefix": "ingest"
				},
				"work": {
					"provider": "local",
					"prefix": ""
				}
			},
			"experiments_bucket": {
				"name": "experiment-bucket",
				"region": "us-west-2",
				"prefix": "experiments"
			},
			"marketplace_bucket": {
				"name": "marketplace-bucket",
				"region": "us-east-2"
			}
		}
	}`))

	require.NoError(t, err)
	assert.Equal(t, "test-bucket", configuration.Storage.InstanceBucket.Name)
	assert.Equal(t, "us-east-1", configuration.Storage.InstanceBucket.Region)
	assert.Equal(t, config.FileServiceConfiguration{
		Provider: "s3",
		Prefix:   "ingest",
	}, configuration.Storage.FileServices["ingest"])
	assert.Equal(t, config.FileServiceConfiguration{
		Provider: "local",
	}, configuration.Storage.FileServices["work"])
	assert.Equal(t, config.ExperimentsBucket{
		Name:   "experiment-bucket",
		Region: "us-west-2",
		Prefix: "experiments",
	}, configuration.Storage.ExperimentsBucket)
	assert.Equal(t, config.BucketConfiguration{
		Name:   "marketplace-bucket",
		Region: "us-east-2",
	}, configuration.Storage.MarketplaceBucket)

	serializedStorage, err = json.Marshal(configuration.Storage)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"experiments_bucket": {
			"name": "experiment-bucket",
			"region": "us-west-2",
			"prefix": "experiments"
		},
		"marketplace_bucket": {
			"name": "marketplace-bucket",
			"region": "us-east-2"
		},
		"instance_bucket": {
			"name": "test-bucket",
			"region": "us-east-1"
		},
		"marketplace_bucket": {
			"name": "marketplace-bucket",
			"region": "us-east-2"
		},
		"file_services": {
			"ingest": {"provider": "s3", "prefix": "ingest"},
			"work": {"provider": "local", "prefix": ""}
		}
	}`, string(serializedStorage))
}

func TestConfiguration_SecretStore(t *testing.T) {
	t.Parallel()

	var testCases = []struct {
		name          string
		configuration string
		environment   []string
		expected      config.SecretStoreConfiguration
	}{
		{
			name:          "omitted",
			configuration: `{}`,
			expected: config.SecretStoreConfiguration{
				Provider: "aws",
				Prefix:   "bhe/local",
			},
		},
		{
			name:          "empty section inherits defaults",
			configuration: `{"secret_store": {}}`,
			expected: config.SecretStoreConfiguration{
				Provider: "aws",
				Prefix:   "bhe/local",
			},
		},
		{
			name:          "prefix override preserves default provider",
			configuration: `{"secret_store": {"prefix": "bhe/custom"}}`,
			expected: config.SecretStoreConfiguration{
				Provider: "aws",
				Prefix:   "bhe/custom",
			},
		},
		{
			name:          "provider override preserves default prefix",
			configuration: `{"secret_store": {"provider": "configured-provider"}}`,
			expected: config.SecretStoreConfiguration{
				Provider: "configured-provider",
				Prefix:   "bhe/local",
			},
		},
		{
			name:          "region override preserves default provider and prefix",
			configuration: `{"secret_store": {"region": "us-east-1"}}`,
			expected: config.SecretStoreConfiguration{
				Provider: "aws",
				Prefix:   "bhe/local",
				Region:   "us-east-1",
			},
		},
		{
			name: "json configuration",
			configuration: `{"secret_store": {
				"provider": "aws",
				"prefix": "bhe/custom",
				"region": "us-east-1"
			}}`,
			expected: config.SecretStoreConfiguration{
				Provider: "aws",
				Prefix:   "bhe/custom",
				Region:   "us-east-1",
			},
		},
		{
			name:          "environment configuration",
			configuration: `{}`,
			environment: []string{
				"BHE_SECRET_STORE_PROVIDER=aws",
				"BHE_SECRET_STORE_PREFIX=bhe/environment",
				"BHE_SECRET_STORE_REGION=us-west-2",
			},
			expected: config.SecretStoreConfiguration{
				Provider: "aws",
				Prefix:   "bhe/environment",
				Region:   "us-west-2",
			},
		},
		{
			name: "environment overrides json configuration",
			configuration: `{"secret_store": {
				"provider": "configured-provider",
				"prefix": "bhe/custom",
				"region": "us-east-1"
			}}`,
			environment: []string{
				"BHE_SECRET_STORE_PROVIDER=aws",
				"BHE_SECRET_STORE_PREFIX=bhe/environment",
				"BHE_SECRET_STORE_REGION=us-west-2",
			},
			expected: config.SecretStoreConfiguration{
				Provider: "aws",
				Prefix:   "bhe/environment",
				Region:   "us-west-2",
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			configuration, err := config.ParseConfiguration([]byte(testCase.configuration))
			require.NoError(t, err)
			require.NoError(t, config.SetValuesFromEnv(config.BHAPIEnvironmentVariablePrefix, &configuration, testCase.environment))
			assert.Equal(t, testCase.expected, configuration.SecretStore)
		})
	}
}

func TestParseConfiguration_DefaultAdminEnabled(t *testing.T) {
	var testCases = []struct {
		name            string
		configuration   string
		expectedEnabled bool
	}{
		{
			name:            "default admin section omitted",
			configuration:   `{}`,
			expectedEnabled: true,
		},
		{
			name: "enabled setting omitted",
			configuration: `{
				"default_admin": {
					"principal_name": "admin"
				}
			}`,
			expectedEnabled: true,
		},
		{
			name: "default admin explicitly enabled",
			configuration: `{
				"default_admin": {
					"enabled": true
				}
			}`,
			expectedEnabled: true,
		},
		{
			name: "default admin explicitly disabled",
			configuration: `{
				"default_admin": {
					"enabled": false
				}
			}`,
			expectedEnabled: false,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			configuration, err := config.ParseConfiguration([]byte(testCase.configuration))

			require.NoError(t, err)
			require.Equal(t, testCase.expectedEnabled, configuration.DefaultAdmin.Enabled)
		})
	}
}

func TestConfiguration_SaveCollectorManifests(t *testing.T) {
	t.Run("embedded collectors", func(t *testing.T) {
		var (
			collectorsDirectory = t.TempDir()
			sharpHoundDirectory = filepath.Join(collectorsDirectory, "sharphound")
			configuration       = config.Configuration{CollectorsBasePath: collectorsDirectory}
		)

		require.NoError(t, os.MkdirAll(sharpHoundDirectory, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(sharpHoundDirectory, "sharphound-v2.0.0.zip"), []byte{}, 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(sharpHoundDirectory, "sharphound-v2.0.0.zip.sha256"), []byte("abc123  sharphound-v2.0.0.zip\n"), 0o644))

		manifests, err := configuration.SaveCollectorManifests()
		require.NoError(t, err)

		assert.Equal(t, config.CollectorManifest{
			Latest:   "v2.0.0",
			Versions: []config.CollectorVersion{{Version: "v2.0.0", SHA256Sum: "abc123"}},
			Embedded: true,
		}, manifests["sharphound"])
	})

	t.Run("collector directory missing (slim image)", func(t *testing.T) {
		var (
			configuration = config.Configuration{CollectorsBasePath: t.TempDir()}
			expected      = config.CollectorManifest{Versions: []config.CollectorVersion{}, Embedded: false}
		)

		manifests, err := configuration.SaveCollectorManifests()
		require.NoError(t, err)

		assert.Equal(t, config.CollectorManifests{"sharphound": expected, "azurehound": expected}, manifests)
	})

	t.Run("collector directory without binaries", func(t *testing.T) {
		var (
			collectorsDirectory = t.TempDir()
			configuration       = config.Configuration{CollectorsBasePath: collectorsDirectory}
		)

		require.NoError(t, os.MkdirAll(filepath.Join(collectorsDirectory, "azurehound"), 0o755))

		manifests, err := configuration.SaveCollectorManifests()
		require.NoError(t, err)

		assert.Equal(t, config.CollectorManifest{Versions: []config.CollectorVersion{}, Embedded: false}, manifests["azurehound"])
	})
}
