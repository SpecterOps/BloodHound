// Copyright 2026 Specter Ops, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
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

package appdb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofrs/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/specterops/bloodhound/cmd/api/src/bhctx"
	"github.com/specterops/bloodhound/cmd/api/src/database"
	"github.com/specterops/bloodhound/cmd/api/src/model/appcfg"
	"github.com/specterops/bloodhound/packages/go/bhlog/attr"
	"github.com/specterops/bloodhound/server/identity/internal/services"
)

func (s *Store) GetRolesByID(ctx context.Context, ids []int32) ([]services.Role, error) {
	var (
		result = make([]services.Role, 0, len(ids))
		rows   pgx.Rows
		err    error
	)
	if len(ids) == 0 {
		return result, nil
	}
	rows, err = s.db.Query(ctx, "SELECT id, name, description, created_at, updated_at FROM roles WHERE id = ANY($1)", ids)
	if err != nil {
		return nil, fmt.Errorf("querying roles: %w", err)
	}
	roleRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[role])
	if err != nil {
		return nil, fmt.Errorf("collecting roles: %w", err)
	}
	roleIDs := make([]int32, 0, len(roleRows))
	for _, roleRow := range roleRows {
		roleIDs = append(roleIDs, roleRow.ID)
	}
	if len(roleIDs) == 0 {
		return result, nil
	}
	permissions, err := s.getPermissionsForRoles(ctx, roleIDs)
	if err != nil {
		return nil, err
	}
	for _, roleRow := range roleRows {
		result = append(result, toRole(roleRow, permissions[roleRow.ID]))
	}
	return result, nil
}

func (s *Store) GetSAMLSSOProviderID(ctx context.Context, id int32) (sql.NullInt32, error) {
	var providerID sql.NullInt32
	rows, err := s.db.Query(ctx, "SELECT sso_provider_id FROM saml_providers WHERE id = $1", id)
	if err != nil {
		return providerID, fmt.Errorf("querying SAML provider: %w", err)
	}
	providerID, err = pgx.CollectOneRow(rows, pgx.RowTo[sql.NullInt32])
	if errors.Is(err, pgx.ErrNoRows) {
		return providerID, database.ErrNotFound
	}
	if err != nil {
		return providerID, fmt.Errorf("collecting SAML provider: %w", err)
	}
	return providerID, nil
}

func (s *Store) CheckSSOProvider(ctx context.Context, id int32) error {
	rows, err := s.db.Query(ctx, "SELECT id FROM sso_providers WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("querying SSO provider: %w", err)
	}
	_, err = pgx.CollectOneRow(rows, pgx.RowTo[int32])
	if errors.Is(err, pgx.ErrNoRows) {
		return database.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("collecting SSO provider: %w", err)
	}
	return nil
}

func (s *Store) GetPasswordExpiration(ctx context.Context) time.Duration {
	var (
		value      []byte
		expiration appcfg.PasswordExpiration
	)
	rows, err := s.db.Query(ctx, "SELECT value FROM parameters WHERE key = $1", appcfg.PasswordExpirationWindow)
	if err == nil {
		value, err = pgx.CollectOneRow(rows, pgx.RowTo[[]byte])
	}
	if err != nil {
		slog.WarnContext(ctx, "Failed to fetch password expiration configuration; returning default values")
		return appcfg.DefaultPasswordExpirationWindow
	}
	if err := json.Unmarshal(value, &expiration); err != nil {
		slog.WarnContext(ctx, "Invalid password expiration configuration supplied; returning default values.",
			attr.Error(err),
			slog.String("parameter_key", string(appcfg.PasswordExpirationWindow)))
		return appcfg.DefaultPasswordExpirationWindow
	}
	return expiration.Duration
}

func (s *Store) CreateUser(ctx context.Context, user services.User) (services.User, error) {
	var (
		pool, ok = s.db.(interface {
			Begin(context.Context) (pgx.Tx, error)
		})
		err      error
		commitID uuid.UUID
	)
	if !ok {
		return user, errors.New("identity store does not support transactions")
	}
	user.ID, err = uuid.NewV4()
	if err != nil {
		return user, err
	}
	commitID, err = uuid.NewV4()
	if err != nil {
		return user, fmt.Errorf("commitID could not be created: %w", err)
	}
	if user.AuthSecret == nil {
		user.EmailAddress.String = strings.ToLower(user.EmailAddress.String)
	}
	if err = s.auditCreateUser(ctx, commitID, "intent", user, nil); err != nil {
		return user, fmt.Errorf("could not append intent to audit log: %w", err)
	}
	tx, err := pool.Begin(ctx)
	if err == nil {
		err = insertUser(ctx, tx, &user)
		if err != nil {
			_ = tx.Rollback(ctx)
		} else {
			err = tx.Commit(ctx)
		}
	}
	status := "success"
	if err != nil {
		status = "failure"
	}
	if auditErr := s.auditCreateUser(ctx, commitID, status, user, err); auditErr != nil {
		return user, fmt.Errorf("could not append %s to audit log: %w", status, auditErr)
	}
	return user, err
}

func insertUser(ctx context.Context, tx pgx.Tx, user *services.User) error {
	const insertUserQuery = `INSERT INTO users (id, sso_provider_id, first_name, last_name, email_address, principal_name, last_login, is_disabled, all_environments, eula_accepted, support_account, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,false,now(),now()) RETURNING created_at, updated_at`
	err := tx.QueryRow(ctx, insertUserQuery, user.ID.String(), user.SSOProviderID, user.FirstName, user.LastName, user.EmailAddress, user.PrincipalName, user.LastLogin, user.IsDisabled, user.AllEnvironments, user.EULAAccepted).Scan(&user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		logCreateUserDatabaseError(ctx, insertUserQuery, err)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			// Keep duplicate failure audit text stable.
			switch pgErr.ConstraintName {
			case "users_principal_name_key":
				return fmt.Errorf("%w: <nil>", services.ErrDuplicateUserPrincipal)
			case "users_email_address_key":
				return fmt.Errorf("%w: <nil>", services.ErrDuplicateEmail)
			}
		}
		return err
	}
	for _, role := range user.Roles {
		const insertRoleQuery = `INSERT INTO users_roles (user_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
		if _, err = tx.Exec(ctx, insertRoleQuery, user.ID.String(), role.ID); err != nil {
			return logCreateUserDatabaseError(ctx, insertRoleQuery, err)
		}
	}
	if user.AuthSecret != nil {
		const insertSecretQuery = `INSERT INTO auth_secrets (user_id, digest, digest_method, expires_at, totp_secret, totp_activated, created_at, updated_at) VALUES ($1,$2,$3,$4,'',false,now(),now()) RETURNING id, created_at, updated_at`
		secret := user.AuthSecret
		err = tx.QueryRow(ctx, insertSecretQuery, user.ID.String(), secret.Digest, secret.DigestMethod, secret.ExpiresAt).Scan(&secret.ID, &secret.CreatedAt, &secret.UpdatedAt)
		if err != nil {
			return logCreateUserDatabaseError(ctx, insertSecretQuery, err)
		}
	}
	for index := range user.EnvironmentTargetedAccessControl {
		const insertEnvironmentQuery = `INSERT INTO environment_targeted_access_control (user_id, environment_id, created_at, updated_at) VALUES ($1,$2,now(),now()) RETURNING id, created_at, updated_at`
		control := &user.EnvironmentTargetedAccessControl[index]
		control.UserID = user.ID.String()
		err = tx.QueryRow(ctx, insertEnvironmentQuery, control.UserID, control.EnvironmentID).Scan(&control.ID, &control.CreatedAt, &control.UpdatedAt)
		if err != nil {
			return logCreateUserDatabaseError(ctx, insertEnvironmentQuery, err)
		}
	}
	return nil
}

func (s *Store) auditCreateUser(ctx context.Context, commitID uuid.UUID, status string, user services.User, operationErr error) error {
	var (
		requestContext                 = bhctx.Get(ctx)
		actorID, actorName, actorEmail string
		roleIDs                        = make([]int32, 0, len(user.Roles))
	)
	for _, role := range user.Roles {
		roleIDs = append(roleIDs, role.ID)
	}
	if requestContext.AuthCtx.Authenticated() {
		if identity, err := s.auditIdentityResolver.GetIdentity(requestContext.AuthCtx); err == nil {
			actorID, actorName, actorEmail = identity.ID.String(), identity.Name, identity.Email
		}
	}
	fields := map[string]any{"id": user.ID, "principal_name": user.PrincipalName, "first_name": user.FirstName.String, "last_name": user.LastName.String, "email_address": user.EmailAddress.String, "roles": roleIDs, "sso_provider_id": user.SSOProviderID.Int32, "is_disabled": user.IsDisabled, "eula_accepted": user.EULAAccepted, "all_environments": user.AllEnvironments}
	if operationErr != nil {
		fields["error"] = operationErr.Error()
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	if s.auditStdout {
		slog.InfoContext(ctx, "Audit Log Entry",
			attr.Namespace("audit_log"),
			slog.String("actor_id", actorID),
			slog.String("actor_name", actorName),
			slog.String("actor_email", actorEmail),
			slog.String("action", "CreateUser"),
			slog.String("request_id", requestContext.RequestID),
			slog.String("source_ip_address", requestContext.RequestIP),
			slog.String("status", status),
			slog.String("commit_id", commitID.String()),
			slog.String("fields", string(encoded)),
		)
	}
	const insertAuditQuery = `INSERT INTO audit_logs (created_at, actor_id, actor_name, actor_email, action, fields, request_id, source_ip_address, status, commit_id) VALUES (now(),$1,$2,$3,'CreateUser',$4,$5,$6,$7,$8)`
	rows, err := s.db.Query(ctx, insertAuditQuery, actorID, actorName, actorEmail, encoded, requestContext.RequestID, requestContext.RequestIP, status, commitID.String())
	if err != nil {
		return logCreateUserDatabaseError(ctx, insertAuditQuery, err)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return logCreateUserDatabaseError(ctx, insertAuditQuery, err)
	}
	return nil
}

func logCreateUserDatabaseError(ctx context.Context, query string, err error) error {
	slog.ErrorContext(ctx, "Database error",
		slog.String("query", query),
		attr.Error(err))
	return err
}
