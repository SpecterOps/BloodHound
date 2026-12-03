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
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/rds/auth"

	"github.com/specterops/bloodhound/cmd/api/src/serde"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	"github.com/specterops/bloodhound/packages/go/crypto"
)

const (
	CurrentConfigurationVersion = 2

	BHAPIEnvironmentVariablePrefix       = "bhe"
	environmentVariablePathSeparator     = "_"
	environmentVariableKeyValueSeparator = "="
)

type TLSConfiguration struct {
	CertFile string `json:"cert_file"`
	KeyFile  string `json:"key_file"`
}

func (s TLSConfiguration) Enabled() bool {
	return s.CertFile != "" && s.KeyFile != ""
}

type DatabaseConfiguration struct {
	Connection            string `json:"connection"`
	Address               string `json:"addr"`
	Database              string `json:"database"`
	Username              string `json:"username"`
	Secret                string `json:"secret"`
	MaxConcurrentSessions int    `json:"max_concurrent_sessions"`
	EnableRDSIAMAuth      bool   `json:"enable_rds_iam_auth"`
	TraversalStateLimit   int64  `json:"traversal_state_limit"`
	TraversalByteLimit    int64  `json:"traversal_byte_limit"`
}

// missingRDSIAMAuthFields returns structured database fields required to build an RDS IAM auth token connection string.
func (s DatabaseConfiguration) missingRDSIAMAuthFields() []string {
	var missingFields []string

	if strings.TrimSpace(s.Address) == "" {
		missingFields = append(missingFields, "addr")
	}

	if strings.TrimSpace(s.Username) == "" {
		missingFields = append(missingFields, "username")
	}

	if strings.TrimSpace(s.Database) == "" {
		missingFields = append(missingFields, "database")
	}

	return missingFields
}

// PostgreSQLConnectionString returns the PostgreSQL connection string represented by this configuration.
//
// Control-flow gotchas:
//   - When RDS IAM auth is enabled, this method is not a pure formatter. It loads AWS configuration,
//     resolves the database endpoint, and attempts to generate a fresh IAM auth token before considering
//     the raw Connection override.
//   - The IAM path requires Address, Username, and Database to be populated because it does not parse those
//     values out of Connection.
//   - If IAM token generation fails, the method falls back to the non-IAM behavior: Connection when set,
//     otherwise a DSN assembled from Username, Secret, Address, and Database.
func (s DatabaseConfiguration) PostgreSQLConnectionString() string {
	if s.EnableRDSIAMAuth {
		if missingConfigFields := s.missingRDSIAMAuthFields(); len(missingConfigFields) > 0 {
			slog.Error("RDS IAM auth is enabled but required database configuration fields are missing",
				slog.Any("missing_fields", missingConfigFields),
				slog.Bool("database_connection_set", s.Connection != ""))
		} else if awsConfig, err := awsConfig.LoadDefaultConfig(context.TODO()); err != nil {
			slog.Error("AWS Config Loading Error", slog.String("err", err.Error()))
		} else {
			// Must use instance awsInstanceEndpoint with IAM auth
			awsInstanceEndpoint := s.awsEndpointLookup()

			slog.Debug("Requesting RDS IAM Auth Token")

			if awsAuthenticationToken, err := auth.BuildAuthToken(context.TODO(), awsInstanceEndpoint, awsConfig.Region, s.Username, awsConfig.Credentials); err != nil {
				slog.Error("RDS IAM Auth Token Request Error", slog.String("err", err.Error()))
			} else {
				slog.Debug("RDS IAM Auth Token Created")
				return fmt.Sprintf("postgresql://%s:%s@%s/%s", s.Username, url.QueryEscape(awsAuthenticationToken), awsInstanceEndpoint, s.Database)
			}
		}

		slog.Error("Failed to create IAM auth token. Falling back to default Postgres connection string")
	}

	if s.Connection != "" {
		return s.Connection
	}

	return fmt.Sprintf("postgresql://%s:%s@%s/%s", s.Username, s.Secret, s.Address, s.Database)
}

func (s DatabaseConfiguration) Neo4JConnectionString() string {
	if s.Connection != "" {
		return s.Connection
	}

	return fmt.Sprintf("neo4j://%s:%s@%s/%s", s.Username, s.Secret, s.Address, s.Database)
}

func (s DatabaseConfiguration) awsEndpointLookup() string {
	host, port, err := net.SplitHostPort(s.Address)
	if err != nil {
		slog.Warn("Missing port in address. Using default port 5432.", slog.String("err", err.Error()))
		host = s.Address
		port = "5432"
	}

	if hostCName, err := net.DefaultResolver.LookupCNAME(context.TODO(), host); err != nil {
		slog.Warn("Error looking up CNAME for DB host. Using original address.", slog.String("err", err.Error()))
	} else {
		host = hostCName
	}

	// Instance endpoint always returns with a trailing '.'
	return net.JoinHostPort(strings.TrimSuffix(host, "."), port)
}

type CollectorManifest struct {
	Latest   string             `json:"latest"`
	Versions []CollectorVersion `json:"versions"`
	// Embedded is false when the collector binaries are not shipped with this BloodHound instance
	// (e.g. the bloodhound-slim container image) and must be downloaded from their GitHub releases instead.
	Embedded bool `json:"embedded"`
}

type CollectorVersion struct {
	Version    string `json:"version"`
	SHA256Sum  string `json:"sha256sum"`
	Deprecated bool   `json:"deprecated"`
}

type CollectorManifests map[string]CollectorManifest

type CryptoConfiguration struct {
	JWT    JWTConfiguration    `json:"jwt"`
	Argon2 Argon2Configuration `json:"argon2"`
}

type JWTConfiguration struct {
	SigningKey string `json:"signing_key"`
}

func (s *JWTConfiguration) SetSigningKeyBytes(signingKeyBytes []byte) {
	s.SigningKey = base64.StdEncoding.EncodeToString(signingKeyBytes)
}

func (s JWTConfiguration) SigningKeyBytes() ([]byte, error) {
	return base64.StdEncoding.DecodeString(s.SigningKey)
}

type Argon2Configuration struct {
	MemoryKibibytes uint32 `json:"memory_kibibytes"`
	NumIterations   uint32 `json:"num_iterations"`
	NumThreads      uint8  `json:"num_threads"`
}

func (s Argon2Configuration) NewDigester() crypto.SecretDigester {
	return crypto.Argon2{
		MemoryKibibytes: s.MemoryKibibytes,
		NumIterations:   s.NumIterations,
		NumThreads:      s.NumThreads,
	}
}

type SAMLConfiguration struct {
	ServiceProviderCertificate        string `json:"sp_cert"`
	ServiceProviderKey                string `json:"sp_key"`
	ServiceProviderCertificateCAChain string `json:"sp_ca_chain"`
}

type TeleportConfiguration struct {
	DialAddress string `json:"dial_address"`
	WebAddress  string `json:"web_address"`
}

type DefaultAdminConfiguration struct {
	Enabled       bool   `json:"enabled"`
	PrincipalName string `json:"principal_name"`
	Password      string `json:"password"`
	EmailAddress  string `json:"email_address"`
	FirstName     string `json:"first_name"`
	LastName      string `json:"last_name"`
	ExpireNow     bool   `json:"expire_now"`
}

type FileServiceConfiguration struct {
	Provider string `json:"provider"`
	Prefix   string `json:"prefix"`
}

type BucketConfiguration struct {
	Name   string `json:"name"`
	Region string `json:"region"`
}

type ExperimentsBucket struct {
	Name   string `json:"name"`
	Region string `json:"region"`
	Prefix string `json:"prefix"`
}

type StorageConfiguration struct {
	InstanceBucket    BucketConfiguration                 `json:"instance_bucket"`
	FileServices      map[string]FileServiceConfiguration `json:"file_services"`
	ExperimentsBucket ExperimentsBucket                   `json:"experiments_bucket"`
}

type SecretStoreConfiguration struct {
	Provider string `json:"provider"`
	Prefix   string `json:"prefix"`
	Region   string `json:"region"`
}

type Configuration struct {
	Version                         int                       `json:"version"`
	BindAddress                     string                    `json:"bind_addr"`
	SlowQueryThreshold              int64                     `json:"slow_query_threshold"`
	MaxGraphQueryCacheSize          int                       `json:"max_graphdb_cache_size"`
	MaxAPICacheSize                 int                       `json:"max_api_cache_size"`
	MetricsPort                     string                    `json:"metrics_port"`
	RootURL                         serde.URL                 `json:"root_url"`
	WorkDir                         string                    `json:"work_dir"`
	LogLevel                        string                    `json:"log_level"`
	LogPath                         string                    `json:"log_path"`
	TLS                             TLSConfiguration          `json:"tls"`
	GraphDriver                     string                    `json:"graph_driver"`
	Database                        DatabaseConfiguration     `json:"database"`
	Neo4J                           DatabaseConfiguration     `json:"neo4j"`
	Crypto                          CryptoConfiguration       `json:"crypto"`
	SAML                            SAMLConfiguration         `json:"saml"`
	DefaultAdmin                    DefaultAdminConfiguration `json:"default_admin"`
	CollectorsBucketURL             serde.URL                 `json:"collectors_bucket_url"`
	CollectorsBasePath              string                    `json:"collectors_base_path"`
	DatapipeInterval                int                       `json:"datapipe_interval"`
	EnableStartupWaitPeriod         bool                      `json:"enable_startup_wait_period"`
	EnableAPILogging                bool                      `json:"enable_api_logging"`
	EnableCypherMutations           bool                      `json:"enable_cypher_mutations"`
	DisableAnalysis                 bool                      `json:"disable_analysis"`
	DisableCypherComplexityLimit    bool                      `json:"disable_cypher_complexity_limit"`
	DisableIngest                   bool                      `json:"disable_ingest"`
	DisableMigrations               bool                      `json:"disable_migrations"`
	GraphQueryMemoryLimit           uint16                    `json:"graph_query_memory_limit"`
	EnableTextLogger                bool                      `json:"enable_text_logger"`
	RecreateDefaultAdmin            bool                      `json:"recreate_default_admin"`
	EnableUserAnalytics             bool                      `json:"enable_user_analytics"`
	ForceDownloadEmbeddedCollectors bool                      `json:"force_download_embedded_collectors"`
	DisableEmbeddedCollectors       bool                      `json:"disable_embedded_collectors"`
	EnableAuditLogStdout            bool                      `json:"enable_audit_log_stdout"`
	EmbeddedExtensionsBasePath      string                    `json:"embedded_extensions_base_path"`
	Teleport                        TeleportConfiguration     `json:"teleport"`
	Storage                         StorageConfiguration      `json:"storage"`
	SecretStore                     SecretStoreConfiguration  `json:"secret_store"`
}

func (s Configuration) ScratchDirectory() string {
	return filepath.Join(s.WorkDir, "ingest_scratch")
}

func (s Configuration) TempDirectory() string {
	return filepath.Join(s.WorkDir, "tmp")
}

func (s Configuration) RetainedFilesDirectory() string {
	return filepath.Join(s.WorkDir, "retained")
}

func (s Configuration) ClientLogDirectory() string {
	return filepath.Join(s.WorkDir, "client_logs")
}

func (s Configuration) CollectorsDirectory() string {
	return s.CollectorsBasePath
}

func WriteConfigurationFile(path string, config Configuration) error {
	if fout, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644); err != nil {
		return fmt.Errorf("failed opening configuration file %s: %w", path, err)
	} else {
		defer fout.Close()

		if content, err := json.MarshalIndent(config, "", "    "); err != nil {
			return fmt.Errorf("failed serializing configuration to json: %w", err)
		} else if _, err := fout.Write(content); err != nil {
			return fmt.Errorf("failed writing to confniguration to file %s: %w", path, err)
		}
	}

	return nil
}

func ParseConfiguration(content []byte) (Configuration, error) {
	if configuration, err := NewDefaultConfiguration(); err != nil {
		return configuration, fmt.Errorf("failed to create default configuration: %w", err)
	} else {
		return configuration, json.Unmarshal(content, &configuration)
	}
}

func ReadConfigurationFile(path string) (Configuration, error) {
	if content, err := os.ReadFile(path); err != nil {
		return Configuration{}, err
	} else {
		return ParseConfiguration(content)
	}
}

func HasConfigurationFile(path string) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}

		return false, err
	}

	return true, nil
}

func formatEnvironmentVariablePrefix(varPrefix string) string {
	if !strings.HasSuffix(varPrefix, environmentVariablePathSeparator) {
		return varPrefix + environmentVariablePathSeparator
	}

	return varPrefix
}

func SetValuesFromEnv(varPrefix string, target any, env []string) error {
	for _, kvPairStr := range env {
		if kvParts := strings.SplitN(kvPairStr, environmentVariableKeyValueSeparator, 2); len(kvParts) == 2 {
			var (
				key      = strings.ToLower(strings.TrimSpace(kvParts[0])) // ToLower allows for env case insensitivity for maximum compatiblity/ease of use
				valueStr = strings.TrimSpace(kvParts[1])
			)

			if formattedPrefix := formatEnvironmentVariablePrefix(varPrefix); strings.HasPrefix(key, formattedPrefix) {
				cfgKeyPath := strings.TrimPrefix(key, formattedPrefix)

				if err := SetValue(target, cfgKeyPath, valueStr); errors.Is(err, ErrInvalidConfigurationPath) {
					slog.Warn("Invalid configuration path", attr.Error(err))
				} else if err != nil {
					return err
				}
			}
		} else {
			slog.Error("Invalid key/value pair", slog.String("kv_parts", strings.Join(kvParts, "=")))
		}
	}

	return nil
}

func getConfiguration(path string, defaultConfigFunc func() (Configuration, error)) (Configuration, error) {
	if hasCfgFile, err := HasConfigurationFile(path); err != nil {
		return Configuration{}, err
	} else if hasCfgFile {
		slog.Info("Reading configuration found at", slog.String("path", path))

		return ReadConfigurationFile(path)
	} else {
		slog.Info("No configuration file found, returning defaults", slog.String("path", path))

		return defaultConfigFunc()
	}
}

func GetConfiguration(path string, defaultConfigFunc func() (Configuration, error)) (Configuration, error) {
	if cfg, err := getConfiguration(path, defaultConfigFunc); err != nil {
		return cfg, err
	} else if err := SetValuesFromEnv(BHAPIEnvironmentVariablePrefix, &cfg, os.Environ()); err != nil {
		return cfg, err
	} else {
		return cfg, nil
	}
}

func GetTextLoggerEnabled() bool {
	const env = BHAPIEnvironmentVariablePrefix + "_enable_text_logger"

	if enableTextLogger := os.Getenv(env); enableTextLogger == "" {
		return false
	} else if enabled, err := strconv.ParseBool(enableTextLogger); err != nil {
		slog.Warn(
			"Failed to parse text logger environment variable",
			slog.String("env_key", env),
			attr.Error(err),
		)
		return false
	} else {
		return enabled
	}
}

const (
	azureHoundCollector = "azurehound"
	sharpHoundCollector = "sharphound"
)

func (s Configuration) SaveCollectorManifests() (CollectorManifests, error) {
	manifests := CollectorManifests{}

	if s.DisableEmbeddedCollectors {
		slog.Info("Embedded collectors are disabled; collectors must be downloaded from their GitHub releases")

		manifests[azureHoundCollector] = CollectorManifest{Versions: []CollectorVersion{}, Embedded: false}
		manifests[sharpHoundCollector] = CollectorManifest{Versions: []CollectorVersion{}, Embedded: false}

		return manifests, nil
	}

	if azureHoundManifest, err := generateCollectorManifest(filepath.Join(s.CollectorsDirectory(), azureHoundCollector)); err != nil {
		slog.Error("Error generating AzureHound manifest file", attr.Error(err))
	} else {
		manifests[azureHoundCollector] = azureHoundManifest
	}

	if sharpHoundManifest, err := generateCollectorManifest(filepath.Join(s.CollectorsDirectory(), sharpHoundCollector)); err != nil {
		slog.Error("Error generating SharpHound manifest file", attr.Error(err))
	} else {
		manifests[sharpHoundCollector] = sharpHoundManifest
	}

	return manifests, nil
}

func generateCollectorManifest(collectorDir string) (CollectorManifest, error) {
	var (
		collectorVersions []CollectorVersion
		latestVersion     string
	)

	if semverRegex, err := regexp.Compile("v[0-9]+.[0-9]+.[0-9]+"); err != nil {
		return CollectorManifest{}, fmt.Errorf("error compiling semver regex: %w", err)
	} else if collectorFiles, err := os.ReadDir(collectorDir); err != nil {
		return CollectorManifest{}, fmt.Errorf("error reading downloads directory %s: %w", collectorDir, err)
	} else {
		for _, collectorFile := range collectorFiles {
			name := collectorFile.Name()
			if filepath.Ext(name) == ".zip" {
				if version := semverRegex.Find([]byte(name)); version == nil {
					continue
				} else if sha256, err := os.ReadFile(filepath.Join(collectorDir, name+".sha256")); err != nil {
					return CollectorManifest{}, fmt.Errorf("error reading sha256 file for %s: %w", name, err)
				} else {
					collectorVersions = append(collectorVersions, CollectorVersion{
						Version:    string(version),
						SHA256Sum:  strings.Fields(string(sha256))[0], // Get only the SHA-256 portion
						Deprecated: strings.Contains(collectorDir, sharpHoundCollector) && string(version) < "v2.0.0",
					})

					if string(version) > latestVersion {
						latestVersion = string(version)
					}
				}
			}
		}
	}

	return CollectorManifest{
		Latest:   latestVersion,
		Versions: collectorVersions,
		Embedded: true,
	}, nil
}

func (s Configuration) GetRootURLHost() string {
	return fmt.Sprintf("%s://%s", s.RootURL.Scheme, s.RootURL.Hostname())
}
