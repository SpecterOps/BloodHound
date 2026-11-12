// Copyright 2024 Specter Ops, Inc.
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

package database

import (
	"context"
	"fmt"

	"github.com/specterops/bloodhound/cmd/api/src/model"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SetParameterSource configures the runtime value source for subsequent reads.
func (s *BloodhoundDB) SetParameterSource(source appcfg.ParameterValueSource) {
	if source == nil {
		s.parameterSource.Store(nil)
		return
	}
	s.parameterSource.Store(&source)
}

func (s *BloodhoundDB) GetAllConfigurationParameters(ctx context.Context) (appcfg.Parameters, error) {
	var (
		appConfig appcfg.Parameters
		source    = s.parameterSource.Load()
	)
	if err := CheckError(s.db.WithContext(ctx).Find(&appConfig)); err != nil || source == nil {
		return appConfig, err
	}

	keys := make([]appcfg.ParameterKey, 0, len(appConfig))
	for _, parameter := range appConfig {
		keys = append(keys, parameter.Key)
	}
	values, err := (*source)(ctx, keys)
	if err != nil {
		return nil, err
	}
	for index, parameter := range appConfig {
		if value, ok := values[parameter.Key]; ok {
			appConfig[index].Value = value
		}
	}
	return appConfig, nil
}

func (s *BloodhoundDB) GetConfigurationParameter(ctx context.Context, parameterKey appcfg.ParameterKey) (appcfg.Parameter, error) {
	var (
		parameter appcfg.Parameter
		source    = s.parameterSource.Load()
	)
	if err := CheckError(s.db.WithContext(ctx).First(&parameter, "key = ?", parameterKey)); err != nil || source == nil {
		return parameter, err
	}
	values, err := (*source)(ctx, []appcfg.ParameterKey{parameterKey})
	if err != nil {
		return appcfg.Parameter{}, err
	}
	if value, ok := values[parameterKey]; ok {
		parameter.Value = value
	}
	return parameter, nil
}

func (s *BloodhoundDB) SetConfigurationParameter(ctx context.Context, parameter appcfg.Parameter) error {
	if s.parameterSource.Load() != nil {
		return appcfg.ErrParametersReadOnly
	}
	auditEntry := model.AuditEntry{
		Action: model.AuditLogActionUpdateParameter,
		Model:  &parameter, // Pointer is required to ensure success log contains updated fields after transaction
	}

	err := s.AuditableTransaction(ctx, auditEntry, func(tx *gorm.DB) error {
		// Update the Parameter Value in the Database
		if err := CheckError(
			s.db.WithContext(ctx).Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value"}),
			}).Create(&parameter),
		); err != nil {
			return err
		}

		// Update the auth_tokens if the Parameter being changed/set is API Token Expiration
		if parameter.Key == appcfg.APITokenExpiration {
			if err := s.UpdateAuthTokenExpiration(ctx); err != nil {
				return fmt.Errorf("updating auth token expiration: %w", err)
			}
		}

		return nil
	})

	return err
}
