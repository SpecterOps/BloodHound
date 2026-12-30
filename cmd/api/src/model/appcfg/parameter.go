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

package appcfg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"time"

	iso8601 "github.com/channelmeter/iso8601duration"
	"github.com/specterops/bloodhound/cmd/api/src/database/types"
	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/utils"
	"github.com/specterops/bloodhound/cmd/api/src/utils/validation"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	"github.com/specterops/dawgs/drivers/neo4j"
)

type ParameterKey string

const (
	PasswordExpirationWindow ParameterKey = "auth.password_expiration_window"
	SessionTTLHours          ParameterKey = "auth.session_ttl_hours"
	Neo4jConfigs             ParameterKey = "neo4j.configuration"
	CitrixRDPSupportKey      ParameterKey = "analysis.citrix_rdp_support"
	PruneTTL                 ParameterKey = "prune.ttl"
	ReconciliationKey        ParameterKey = "analysis.reconciliation"
	ScheduledAnalysis        ParameterKey = "analysis.scheduled"
	ClientMetricsKey         ParameterKey = "pipeline.client_metrics"
	IngestRuntimeKey         ParameterKey = "pipeline.ingest_runtime"
	AnalysisReadinessKey     ParameterKey = "pipeline.analysis_readiness"
	APITokenExpiration       ParameterKey = "auth.api_token_expiration"

	// The below keys are not intended to be user updatable
	TrustedProxiesConfig                ParameterKey = "http.trusted_proxies"
	FedEULACustomTextKey                ParameterKey = "eula.custom_text"
	TierManagementParameterKey          ParameterKey = "analysis.tiering"
	AGTParameterKey                     ParameterKey = "analysis.tagging"
	StaleClientUpdatedLogicKey          ParameterKey = "pipeline.updated_stale_client"
	RetainIngestedFilesKey              ParameterKey = "analysis.retain_ingest_files"
	APITokens                           ParameterKey = "auth.api_tokens"
	TimeoutLimit                        ParameterKey = "api.timeout_limit"
	EnvironmentTargetedAccessControlKey ParameterKey = "auth.environment_targeted_access_control"
	SupportAccountProvisioningKey       ParameterKey = "auth.support_account_provisioning"
	GraphStorageOptimizationKey         ParameterKey = "analysis.graph_storage_optimization"
	CustomSubClaimKey                   ParameterKey = "auth.custom_sub_claim_key"
)

const (
	DefaultPasswordExpirationWindow = time.Hour * 24 * 90

	DefaultSessionTTLHours = 8

	DefaultPruneBaseTTL           = time.Hour * 24 * 7
	DefaultPruneHasSessionEdgeTTL = time.Hour * 24 * 3

	MaxDawgsWorkerLimit         = 6 // This is the maximum analysis parallel workers during tagging
	DefaultDawgsWorkerLimit     = 2 // This is the parallel workers during tagging
	DefaultExpansionWorkerLimit = 3 // This is the size of the expansion worker pool during tagging
	DefaultSelectorWorkerLimit  = 7 // This is the size of the selector worker pool during tagging
)

// Parameter is a runtime configuration parameter that can be fetched from the appcfg.ParameterService interface. The
// Value member is a DB-safe JSON type wrapper that can store arbitrary JSON objects and map them to golang struct
// definitions.
type Parameter struct {
	Key         ParameterKey      `json:"key" gorm:"unique"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Value       types.JSONBObject `json:"value"`

	model.Serial
}

// Map is a convenience function for mapping the data stored in the Value Parameter struct member onto
// a richer type provided by the given value.
func (s *Parameter) Map(value any) error {
	return s.Value.Map(value)
}

// Validate just validates the json payload matches the intended parameter values
func (s *Parameter) Validate() utils.Errors {
	// validate the base parameter
	var (
		objMap map[string]any
		ok     bool
	)
	if objMap, ok = s.Value.Object.(map[string]any); !ok || len(objMap) == 0 {
		return utils.Errors{errors.New("missing or invalid property: value")}
	}

	// validate the specific parameter value
	var v any
	switch s.Key {
	case PasswordExpirationWindow:
		v = &PasswordExpiration{}
	case Neo4jConfigs:
		v = &Neo4jParameters{}
	case PruneTTL:
		v = &PruneTTLParameters{}
	case CitrixRDPSupportKey:
		v = &CitrixRDPSupport{}
	case ReconciliationKey:
		v = &ReconciliationParameter{}
	case TierManagementParameterKey:
		v = &TieringParameters{}
	case ScheduledAnalysis:
		v = &ScheduledAnalysisParameter{}
	case TrustedProxiesConfig:
		v = &TrustedProxiesParameters{}
	case FedEULACustomTextKey:
		v = &FedEULACustomTextParameter{}
	case SessionTTLHours:
		v = &SessionTTLHoursParameter{}
	case StaleClientUpdatedLogicKey:
		v = &StaleClientUpdatedLogic{}
	case AGTParameterKey:
		v = &AGTParameters{}
	case APITokens:
		v = &APITokensParameter{}
	case TimeoutLimit:
		v = &TimeoutLimitParameter{}
	case EnvironmentTargetedAccessControlKey:
		v = &EnvironmentTargetedAccessControlParameters{}
	case SupportAccountProvisioningKey:
		v = &SupportAccountProvisioningParameters{}
	case ClientMetricsKey:
		v = &ClientMetricsParameter{}
	case IngestRuntimeKey:
		v = &IngestRuntimeParameter{}
	case AnalysisReadinessKey:
		v = &AnalysisReadinessParameter{}
	case APITokenExpiration:
		v = &APITokenExpirationParameter{}
	case GraphStorageOptimizationKey:
		v = &GraphStorageOptimizationParameter{}
	case CustomSubClaimKey:
		v = &CustomSubClaimKeyParameter{}
	default:
		return utils.Errors{errors.New("invalid key")}
	}

	// numField panics when val is not a struct, so we need both checks
	if val := reflect.Indirect(reflect.ValueOf(v)); val.Kind() != reflect.Struct || val.NumField() != len(objMap) {
		return utils.Errors{errors.New("value property contains an invalid field")}
	} else if err := s.Map(&v); err != nil {
		return utils.Errors{err}
	} else if errs := validation.Validate(v); errs != nil {
		return errs
	} else if parameterValidator, ok := v.(interface{ Validate() error }); ok {
		if err := parameterValidator.Validate(); err != nil {
			return utils.Errors{err}
		}
	}

	return nil
}

func (s *Parameter) AuditData() model.AuditData {
	return model.AuditData{
		"key":   s.Key,
		"value": s.Value,
	}
}

type AppConfigUpdateRequest struct {
	Key   string         `json:"key"`
	Value map[string]any `json:"value"`
}

func ConvertAppConfigUpdateRequestToParameter(appConfigUpdateRequest AppConfigUpdateRequest) (Parameter, error) {
	if value, err := types.NewJSONBObject(appConfigUpdateRequest.Value); err != nil {
		return Parameter{}, fmt.Errorf("failed to convert value to JSONBObject: %w", err)
	} else {
		return Parameter{
			Key:   ParameterKey(appConfigUpdateRequest.Key),
			Value: value,
		}, nil
	}
}

// Parameters is a collection of Parameter structs.
type Parameters []Parameter

// ParameterService is a contract which defines expected functionality for fetching and setting Parameter from an
// abstract backend storage.
type ParameterService interface {
	// GetAllConfigurationParameters gets all available runtime Parameters for the application.
	GetAllConfigurationParameters(ctx context.Context) (Parameters, error)

	// GetConfigurationParameter attempts to fetch a Parameter struct by its parameter name.
	GetConfigurationParameter(ctx context.Context, parameterKey ParameterKey) (Parameter, error)

	// SetConfigurationParameter attempts to store or update the given Parameter.
	SetConfigurationParameter(ctx context.Context, configurationParameter Parameter) error
}

// PasswordExpirationWindow

type PasswordExpiration struct {
	Duration time.Duration `json:"duration"`
}

// Because PasswordExpiration are stored as ISO strings, but we want to use them as durations, we override UnmarshalJSON to handle the conversion
func (s *PasswordExpiration) UnmarshalJSON(data []byte) error {
	pDb := struct {
		Duration string `json:"duration,omitempty"`
	}{}

	if err := json.Unmarshal(data, &pDb); err != nil {
		return fmt.Errorf("error unmarshaling data for PasswordExpiration: %w", err)
	} else {
		if duration, err := iso8601.FromString(pDb.Duration); err != nil {
			return err
		} else {
			s.Duration = duration.ToDuration()
		}

		return nil
	}
}

func GetPasswordExpiration(ctx context.Context, service ParameterService) time.Duration {
	var expiration PasswordExpiration

	if cfg, err := service.GetConfigurationParameter(ctx, PasswordExpirationWindow); err != nil {
		slog.WarnContext(ctx, "Failed to fetch password expiration configuration; returning default values")
		return DefaultPasswordExpirationWindow
	} else if err := cfg.Map(&expiration); err != nil {
		slog.WarnContext(ctx, "Invalid password expiration configuration supplied; returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(PasswordExpirationWindow)))
		return DefaultPasswordExpirationWindow
	}

	return expiration.Duration
}

// Neo4jConfigs

type Neo4jParameters struct {
	WriteFlushSize int `json:"write_flush_size,omitempty"`
	BatchWriteSize int `json:"batch_write_size,omitempty"`
}

func GetNeo4jParameters(ctx context.Context, service ParameterService) Neo4jParameters {
	result := Neo4jParameters{
		WriteFlushSize: neo4j.DefaultWriteFlushSize,
		BatchWriteSize: neo4j.DefaultBatchWriteSize,
	}

	if neo4jParametersCfg, err := service.GetConfigurationParameter(ctx, Neo4jConfigs); err != nil {
		slog.WarnContext(ctx, "Failed to fetch neo4j configuration; returning default values")
	} else if err = neo4jParametersCfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid neo4j configuration supplied; returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(Neo4jConfigs)))
	}

	return result
}

// CitrixRDP

type CitrixRDPSupport struct {
	Enabled bool `json:"enabled,omitempty"`
}

func GetCitrixRDPSupport(ctx context.Context, service ParameterService) bool {
	var result CitrixRDPSupport

	if cfg, err := service.GetConfigurationParameter(ctx, CitrixRDPSupportKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch CitrixRDPSupport configuration; returning default values")
	} else if err := cfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid CitrixRDPSupport configuration supplied, returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(CitrixRDPSupportKey)))
	}

	return result.Enabled
}

// PruneTTL

type PruneTTLParameters struct {
	HasSessionEdgeTTL time.Duration `json:"has_session_edge_ttl,omitempty" validate:"duration,min=P2D,max=P7D"`
}

// Because PruneTTLs are stored as ISO strings, but we want to use them as durations, we override UnmarshalJSON to handle the conversion
func (s *PruneTTLParameters) UnmarshalJSON(data []byte) error {
	pTTL := struct {
		HasSessionEdgeTTL string `json:"has_session_edge_ttl,omitempty"`
	}{}

	if err := json.Unmarshal(data, &pTTL); err != nil {
		return fmt.Errorf("error unmarshaling data for PruneTTLParameters: %w", err)
	} else {
		if duration, err := iso8601.FromString(pTTL.HasSessionEdgeTTL); err != nil {
			return errors.New("missing or invalid has_session_edge_ttl")
		} else {
			s.HasSessionEdgeTTL = duration.ToDuration()
		}

		return nil
	}
}

func GetPruneTTLParameters(ctx context.Context, service ParameterService) PruneTTLParameters {
	result := PruneTTLParameters{
		HasSessionEdgeTTL: DefaultPruneHasSessionEdgeTTL,
	}

	if pruneTTLParametersCfg, err := service.GetConfigurationParameter(ctx, PruneTTL); err != nil {
		slog.WarnContext(ctx, "Failed to fetch prune TTL configuration; returning default values")
	} else if err = pruneTTLParametersCfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid prune TTL configuration supplied; returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(PruneTTL)))
	}

	return result
}

// Reconciliation

type ReconciliationParameter struct {
	Enabled bool `json:"enabled,omitempty"`
}

func GetReconciliationParameter(ctx context.Context, service ParameterService) bool {
	result := ReconciliationParameter{Enabled: true}

	if cfg, err := service.GetConfigurationParameter(ctx, ReconciliationKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch reconciliation configuration; returning default values")
	} else if err := cfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid reconciliation configuration supplied, returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(ReconciliationKey)))
	}

	return result.Enabled
}

type ScheduledAnalysisParameter struct {
	Enabled bool   `json:"enabled,omitempty"`
	RRule   string `json:"rrule,omitempty" validate:"rrule"`
}

func GetScheduledAnalysisParameter(ctx context.Context, service ParameterService) (ScheduledAnalysisParameter, error) {
	result := ScheduledAnalysisParameter{Enabled: false, RRule: ""}

	if cfg, err := service.GetConfigurationParameter(ctx, ScheduledAnalysis); err != nil {
		return result, err
	} else if err := cfg.Map(&result); err != nil {
		return result, err
	}

	return result, nil
}

type TrustedProxiesParameters struct {
	TrustedProxies int `json:"trusted_proxies,omitempty"`
}

func GetTrustedProxiesParameters(ctx context.Context, service ParameterService) int {
	result := TrustedProxiesParameters{
		TrustedProxies: 0,
	}

	if trustedProxiesParametersCfg, err := service.GetConfigurationParameter(ctx, TrustedProxiesConfig); err != nil {
		slog.WarnContext(ctx, "Failed to fetch trusted proxies configuration; returning default values")
	} else if err = trustedProxiesParametersCfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid trusted proxies configuration supplied; returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(TrustedProxiesConfig)))
	}

	return result.TrustedProxies
}

type TieringParameters struct {
	TierLimit                int  `json:"tier_limit,omitempty"`
	LabelLimit               int  `json:"label_limit,omitempty"`
	MultiTierAnalysisEnabled bool `json:"multi_tier_analysis_enabled,omitempty"`
}

type AGTParameters struct {
	DAWGsWorkerLimit     int `json:"dawgs_worker_limit,omitempty"`
	ExpansionWorkerLimit int `json:"expansion_worker_limit,omitempty"`
	SelectorWorkerLimit  int `json:"selector_worker_limit,omitempty"`
}

func GetAGTParameters(ctx context.Context, service ParameterService) AGTParameters {
	result := AGTParameters{
		DAWGsWorkerLimit:     DefaultDawgsWorkerLimit,
		ExpansionWorkerLimit: DefaultExpansionWorkerLimit,
		SelectorWorkerLimit:  DefaultSelectorWorkerLimit,
	}

	if agtParametersCfg, err := service.GetConfigurationParameter(ctx, AGTParameterKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch agt configuration; returning default values")
	} else if err = agtParametersCfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid agt configuration supplied; returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(AGTParameterKey)))
	}

	if result.DAWGsWorkerLimit <= 0 || result.DAWGsWorkerLimit > MaxDawgsWorkerLimit {
		slog.WarnContext(ctx, "Invalid agt configuration supplied for dawgs_worker_limit; setting to max value.", slog.Int("max_dawgs_worker_limit", MaxDawgsWorkerLimit))
		result.DAWGsWorkerLimit = MaxDawgsWorkerLimit
	}

	if result.SelectorWorkerLimit <= 0 {
		slog.WarnContext(ctx, "Invalid agt configuration supplied for selector_worker_limit; setting to default value.", slog.Int("default_selector_worker_limit", DefaultSelectorWorkerLimit))
		result.SelectorWorkerLimit = DefaultSelectorWorkerLimit
	}

	if result.ExpansionWorkerLimit <= 0 {
		slog.WarnContext(ctx, "Invalid agt configuration supplied for expansion_worker_limit; setting to default value.", slog.Int("default_expansion_worker_limit", DefaultExpansionWorkerLimit))
		result.ExpansionWorkerLimit = DefaultExpansionWorkerLimit
	}

	return result
}

type FedEULACustomTextParameter struct {
	CustomText string `json:"custom_text,omitempty"`
}

// GetFedRAMPCustomEULA Note this is not gated by the FedEULA FF and that should be checked alongside this
func GetFedRAMPCustomEULA(ctx context.Context, service ParameterService) string {
	var result FedEULACustomTextParameter

	if fedEulaCustomText, err := service.GetConfigurationParameter(ctx, FedEULACustomTextKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch eula custom text; returning default value")
	} else if err = fedEulaCustomText.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid eula custom text supplied; returning default value")
	}

	return result.CustomText
}

type SessionTTLHoursParameter struct {
	Hours int `json:"hours,omitempty"`
}

func GetSessionTTLHours(ctx context.Context, service ParameterService) time.Duration {
	result := SessionTTLHoursParameter{
		Hours: DefaultSessionTTLHours, // Default to a logged in auth session time to live of 8 hours
	}

	if sessionTTLHours, err := service.GetConfigurationParameter(ctx, SessionTTLHours); err != nil {
		slog.WarnContext(ctx, "Failed to fetch auth session ttl hours; returning default values")
	} else if err = sessionTTLHours.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid auth session ttl hours supplied; returning default values")
	} else if result.Hours <= 0 {
		slog.WarnContext(ctx, "Auth session ttl hours ≤ 0; returning default values")
		result.Hours = DefaultSessionTTLHours
	}

	return time.Hour * time.Duration(result.Hours)
}

// StaleClientUpdatedLogic

type StaleClientUpdatedLogic struct {
	Enabled bool `json:"enabled,omitempty"`
}

func GetStaleClientUpdatedLogic(ctx context.Context, service ParameterService) bool {
	var result StaleClientUpdatedLogic

	if cfg, err := service.GetConfigurationParameter(ctx, StaleClientUpdatedLogicKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch StaleClientLogic configuration; returning default values")
	} else if err := cfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid StaleClientLogic configuration supplied. returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(StaleClientUpdatedLogicKey)))
	}

	return result.Enabled
}

// RetainIngestedFiles
type RetainIngestedFilesParameter struct {
	Enabled bool `json:"enabled,omitempty"`
}

func ShouldRetainIngestedFiles(ctx context.Context, service ParameterService) bool {
	result := RetainIngestedFilesParameter{
		// Retention should always default to false in the case where the parameter may not be set
		Enabled: false,
	}

	if cfg, err := service.GetConfigurationParameter(ctx, RetainIngestedFilesKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch ShouldRetainIngestedFiles configuration; returning default values")
	} else if err := cfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid ShouldRetainIngestedFiles configuration supplied, returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(RetainIngestedFilesKey)))
	}

	return result.Enabled
}

type TimeoutLimitParameter struct {
	Enabled bool `json:"enabled,omitempty"`
}

func GetTimeoutLimitParameter(ctx context.Context, service ParameterService) bool {
	result := TimeoutLimitParameter{Enabled: true}

	if cfg, err := service.GetConfigurationParameter(ctx, TimeoutLimit); err != nil {
		slog.WarnContext(ctx, "Failed to fetch timeout limit configuration; returning default values")
	} else if err := cfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid timeout limit configuration supplied, returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(TimeoutLimit)))
	}

	return result.Enabled
}

type APITokensParameter struct {
	Enabled bool `json:"enabled"`
}

func GetAPITokensParameter(ctx context.Context, service ParameterService) bool {
	result := APITokensParameter{Enabled: true}

	if cfg, err := service.GetConfigurationParameter(ctx, APITokens); err != nil {
		slog.WarnContext(ctx, "Failed to fetch API tokens configuration; returning default values")
	} else if err := cfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid API tokens configuration supplied, returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(APITokens)))
	}

	return result.Enabled
}

type EnvironmentTargetedAccessControlParameters struct {
	Enabled bool `json:"enabled,omitempty"`
}

func GetEnvironmentTargetedAccessControlParameters(ctx context.Context, service ParameterService) EnvironmentTargetedAccessControlParameters {
	result := EnvironmentTargetedAccessControlParameters{
		Enabled: false,
	}

	if etacParametersCfg, err := service.GetConfigurationParameter(ctx, EnvironmentTargetedAccessControlKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch environment targeted access control configuration; returning default values")
	} else if err = etacParametersCfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid environment targeted access control configuration supplied; returning default values",
			slog.String("parameter_key", string(EnvironmentTargetedAccessControlKey)),
			attr.Error(err))
	}

	return result
}

type SupportAccountProvisioningParameters struct {
	// Setting disabled as false means that you are explicitly opting into the feature
	Enabled    bool          `json:"enabled,omitempty"`
	SessionTTL time.Duration `json:"session_ttl,omitempty"`
}

func (s *SupportAccountProvisioningParameters) UnmarshalJSON(data []byte) error {
	pDb := struct {
		SessionTTL string `json:"session_ttl,omitempty"`
		Enabled    bool   `json:"enabled,omitempty"`
	}{}

	if err := json.Unmarshal(data, &pDb); err != nil {
		return fmt.Errorf("error unmarshaling data for SupportAccountProvisioningParameters: %w", err)
	} else {
		if duration, err := iso8601.FromString(pDb.SessionTTL); err != nil {
			return err
		} else {
			s.SessionTTL = duration.ToDuration()
			s.Enabled = pDb.Enabled
		}

		return nil
	}
}

func GetSupportAccountProvisioningParameters(ctx context.Context, service ParameterService) SupportAccountProvisioningParameters {
	result := SupportAccountProvisioningParameters{
		Enabled:    true,
		SessionTTL: time.Hour * 2,
	}

	if jitParametersCfg, err := service.GetConfigurationParameter(ctx, SupportAccountProvisioningKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch support account provisioning configuration; returning default values")
	} else if err = jitParametersCfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid support account provisioning configuration supplied; returning default values",
			attr.Error(err))
	}

	return result
}

// AnalysisReadinessParameter controls how the BHE datapipe finishes nearly-complete jobs before it
// starts analysis: a bounded re-check of ingest tasks for jobs that have ended, then a capped settle
// window for collection jobs that were already running when analysis became needed.
type AnalysisReadinessParameter struct {
	// RecheckEnabled turns the re-check of ended jobs' ingest tasks on or off.
	RecheckEnabled bool `json:"recheck_enabled"`

	// RecheckMaxPasses limits how many extra ingest passes the re-check makes after the snapshot pass.
	RecheckMaxPasses int `json:"recheck_max_passes" validate:"integer,min=1,max=10"`

	// RecheckMaxSeconds is the upper bound, in seconds, of the re-check's time budget.
	RecheckMaxSeconds int `json:"recheck_max_seconds" validate:"integer,min=0,max=1800"`

	// RecheckAnalysisRatio sets the re-check's time budget as a ratio, from 0 to 1, of the last analysis
	// duration. The budget is the smaller of this ratio times that duration and RecheckMaxSeconds.
	RecheckAnalysisRatio float64 `json:"recheck_analysis_ratio"`

	// SettleEnabled turns the settle window before analysis on or off.
	SettleEnabled bool `json:"settle_enabled"`

	// SettleMaxSeconds is the upper bound, in seconds, of the settle window's cap. 600 is the hard limit.
	SettleMaxSeconds int `json:"settle_max_seconds" validate:"integer,min=0,max=600"`

	// SettleAnalysisRatio sets the settle window's cap as a ratio, from 0 to 1, of the last analysis
	// duration. The cap is the smaller of this ratio times that duration and SettleMaxSeconds.
	SettleAnalysisRatio float64 `json:"settle_analysis_ratio"`
}

// Validate checks the integer field ranges with the validation tags, then what the tags cannot express:
// the integer validator ignores a minimum of 0, so the seconds fields are checked for negative values
// here, and both ratios must be between 0 and 1.
func (s AnalysisReadinessParameter) Validate() error {
	if errs := validation.Validate(s); errs != nil {
		return errs
	} else if s.RecheckMaxSeconds < 0 {
		return fmt.Errorf("recheck_max_seconds must be >= 0")
	} else if s.SettleMaxSeconds < 0 {
		return fmt.Errorf("settle_max_seconds must be >= 0")
	} else if s.RecheckAnalysisRatio < 0 || s.RecheckAnalysisRatio > 1 {
		return fmt.Errorf("recheck_analysis_ratio must be between 0 and 1")
	} else if s.SettleAnalysisRatio < 0 || s.SettleAnalysisRatio > 1 {
		return fmt.Errorf("settle_analysis_ratio must be between 0 and 1")
	}

	return nil
}

// IngestRuntimeParameter controls BHE ingest sessions, not storage byte budgets.
type IngestRuntimeParameter struct {
	DownloadWorkers     int `json:"download_workers" validate:"integer,min=1,max=16"`
	DownloadWindow      int `json:"download_window" validate:"integer,min=1,max=64"`
	ArchiveReadyEntries int `json:"archive_ready_entries" validate:"integer,min=1,max=16"`
	CleanupWorkers      int `json:"cleanup_workers" validate:"integer,min=1,max=16"`
	CleanupQueueSize    int `json:"cleanup_queue_size" validate:"integer,min=1,max=4096"`
}

// Validate checks the complete value, including the relationship between fields.
func (s IngestRuntimeParameter) Validate() error {
	if errs := validation.Validate(s); errs != nil {
		return errs
	}
	if s.DownloadWindow < s.DownloadWorkers {
		return fmt.Errorf("download_window must be at least download_workers")
	}
	return nil
}

type ClientMetricsParameter struct {
	Enabled bool `json:"enabled,omitempty"`
}

func GetClientMetricsParameter(ctx context.Context, service ParameterService) ClientMetricsParameter {
	result := ClientMetricsParameter{
		Enabled: false,
	}

	if clientMetricsCfg, err := service.GetConfigurationParameter(ctx, ClientMetricsKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch client metrics configuration; returning default values")
	} else if err = clientMetricsCfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid client metrics configuration supplied; returning default values",
			attr.Error(err))
	}

	return result
}

type APITokenExpirationParameter struct {
	Enabled          bool `json:"enabled"`
	ExpirationPeriod int  `json:"expiration_period" validate:"integer,min=1,max=365"`
}

func GetAPITokenExpirationParameter(ctx context.Context, service ParameterService) APITokenExpirationParameter {
	result := APITokenExpirationParameter{Enabled: false, ExpirationPeriod: 90}

	if cfg, err := service.GetConfigurationParameter(ctx, APITokenExpiration); err != nil {
		slog.WarnContext(ctx, "Failed to fetch API tokens expiration configuration; returning default values.")
	} else if err := cfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid API tokens expiration configuration supplied, returning default values.",
			attr.Error(err))
	} else if result.ExpirationPeriod <= 0 || result.ExpirationPeriod > 365 {
		slog.WarnContext(ctx, "Invalid API token expiration period supplied, returning default values.",
			slog.Int("invalid_expiration_period", result.ExpirationPeriod),
			slog.String("parameter_key", string(APITokenExpiration)))
		result.ExpirationPeriod = 90
	}

	return result
}

// GraphStorageOptimization
type GraphStorageOptimizationParameter struct {
	AfterBoot          bool `json:"after_boot"`
	AfterAnalysis      bool `json:"after_analysis"`
	MinIntervalSeconds int  `json:"min_interval_seconds"`
}

func GetGraphStorageOptimizationParameter(ctx context.Context, service ParameterService) GraphStorageOptimizationParameter {
	result := GraphStorageOptimizationParameter{
		AfterBoot:          false,
		AfterAnalysis:      false,
		MinIntervalSeconds: 86400,
	}

	if cfg, err := service.GetConfigurationParameter(ctx, GraphStorageOptimizationKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch graph storage optimization configuration; returning default values")
	} else if err := cfg.Map(&result); err != nil {
		slog.WarnContext(ctx, "Invalid graph storage optimization configuration supplied; returning default values",
			attr.Error(err),
			slog.String("parameter_key", string(GraphStorageOptimizationKey)))
	} else if result.MinIntervalSeconds < 0 {
		slog.WarnContext(ctx, "Invalid negative min interval seconds supplied, returning default value.",
			slog.Int("invalid_min_interval_seconds", result.MinIntervalSeconds),
			slog.String("parameter_key", string(GraphStorageOptimizationKey)))
		result.MinIntervalSeconds = 86400
	}

	return result
}

type CustomSubClaimKeyParameter struct {
	ClaimKey string `json:"claim_key"`
}

func GetCustomSubClaimParameter(ctx context.Context, service ParameterService) CustomSubClaimKeyParameter {
	result := CustomSubClaimKeyParameter{
		ClaimKey: "",
	}

	if cfg, err := service.GetConfigurationParameter(ctx, CustomSubClaimKey); err != nil {
		slog.WarnContext(ctx, "Failed to fetch Custom sub Claim Key configuration; returning default value")
	} else if err := cfg.Map(&result); err != nil {
		slog.WarnContext(
			ctx, "Invalid Custom sub Claim Key configuration supplied; returning default values",
			attr.Error(err),
			slog.String("parameter_key", string(CustomSubClaimKey)),
		)
	}

	return result
}
