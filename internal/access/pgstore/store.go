// Package pgstore implements the access domain Store and Tx interfaces against
// PostgreSQL 17 using sqlc-generated queries and short pgx transactions.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/access/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

const pgUniqueViolationCode = "23505"

// Store implements access.Store backed by a shared PostgreSQL 17 connection pool.
type Store struct {
	pool *pgxpool.Pool
	txStore
}

// New constructs a PostgreSQL-backed access Store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{
		pool:    pool,
		txStore: txStore{q: dbgen.New(pool)},
	}
}

// InTx runs fn inside a short PostgreSQL transaction bound to sqlc queries.
func (s *Store) InTx(ctx context.Context, fn func(access.Tx) error) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{q: s.q.WithTx(tx)})
	})
}

// InsertAuditLogTx records an audit entry inside an existing caller-managed pgx
// transaction so cross-domain workflows can commit domain state and audit logs atomically.
func (s *Store) InsertAuditLogTx(ctx context.Context, tx pgx.Tx, entry access.AuditEntry) error {
	return (&txStore{q: s.q.WithTx(tx)}).InsertAuditLog(ctx, entry)
}

type txStore struct {
	q *dbgen.Queries
}

func (s *txStore) GetSystemSettings(ctx context.Context) (access.SystemSettings, error) {
	row, err := s.q.GetSystemSettings(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.SystemSettings{}, access.ErrNotFound
		}
		return access.SystemSettings{}, err
	}
	return toSystemSettings(row), nil
}

func (s *txStore) InsertSystemSettings(ctx context.Context, settings access.SystemSettings) (access.SystemSettings, error) {
	row, err := s.q.InsertSystemSettings(ctx, dbgen.InsertSystemSettingsParams{
		AdminEntryPath:     settings.AdminEntryPath,
		BootstrappedAt:     settings.BootstrappedAt,
		BootstrappedBy:     optUserID(settings.BootstrappedBy),
		DefaultWorkspaceID: optWorkspaceID(settings.DefaultWorkspaceID),
	})
	if err != nil {
		if isUniqueViolation(err) {
			return access.SystemSettings{}, access.ErrAlreadyBootstrapped
		}
		return access.SystemSettings{}, err
	}
	return toSystemSettings(row), nil
}

func (s *txStore) CreateUser(ctx context.Context, user access.User) (access.User, error) {
	row, err := s.q.CreateUser(ctx, dbgen.CreateUserParams{
		ID:                 user.ID.String(),
		Username:           user.Username,
		DisplayName:        user.DisplayName,
		PasswordHash:       user.PasswordHash,
		Role:               string(user.Role),
		IsActive:           user.IsActive,
		ExpiresAt:          user.ExpiresAt,
		MustChangePassword: user.MustChangePassword,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return access.User{}, access.ErrAlreadyExists
		}
		return access.User{}, err
	}
	return toUser(row), nil
}

func (s *txStore) GetUserByID(ctx context.Context, userID id.UserID) (access.User, error) {
	row, err := s.q.GetUserByID(ctx, userID.String())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.User{}, access.ErrNotFound
		}
		return access.User{}, err
	}
	return toUser(row), nil
}

func (s *txStore) GetUserByUsername(ctx context.Context, username string) (access.User, error) {
	row, err := s.q.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.User{}, access.ErrNotFound
		}
		return access.User{}, err
	}
	return toUser(row), nil
}

func (s *txStore) CreateWorkspace(ctx context.Context, ws access.Workspace) (access.Workspace, error) {
	row, err := s.q.CreateWorkspace(ctx, dbgen.CreateWorkspaceParams{
		ID:   ws.ID.String(),
		Slug: ws.Slug,
		Name: ws.Name,
		Kind: string(ws.Kind),
	})
	if err != nil {
		if isUniqueViolation(err) {
			return access.Workspace{}, access.ErrAlreadyExists
		}
		return access.Workspace{}, err
	}
	return access.Workspace{
		ID:        id.WorkspaceID(row.ID),
		Slug:      row.Slug,
		Name:      row.Name,
		Kind:      access.WorkspaceKind(row.Kind),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}, nil
}

func (s *txStore) InsertWorkspaceMember(ctx context.Context, member access.WorkspaceMember) (access.WorkspaceMember, error) {
	row, err := s.q.InsertWorkspaceMember(ctx, dbgen.InsertWorkspaceMemberParams{
		WorkspaceID: member.WorkspaceID.String(),
		UserID:      member.UserID.String(),
		Role:        string(member.Role),
	})
	if err != nil {
		if isUniqueViolation(err) {
			return access.WorkspaceMember{}, access.ErrAlreadyExists
		}
		return access.WorkspaceMember{}, err
	}
	return access.WorkspaceMember{
		WorkspaceID: id.WorkspaceID(row.WorkspaceID),
		UserID:      id.UserID(row.UserID),
		Role:        access.WorkspaceRole(row.Role),
		CreatedAt:   row.CreatedAt,
	}, nil
}

func (s *txStore) GetWorkspaceMember(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (access.WorkspaceMember, error) {
	row, err := s.q.GetWorkspaceMember(ctx, dbgen.GetWorkspaceMemberParams{
		WorkspaceID: workspaceID.String(),
		UserID:      userID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.WorkspaceMember{}, access.ErrNotFound
		}
		return access.WorkspaceMember{}, err
	}
	return access.WorkspaceMember{
		WorkspaceID: id.WorkspaceID(row.WorkspaceID),
		UserID:      id.UserID(row.UserID),
		Role:        access.WorkspaceRole(row.Role),
		CreatedAt:   row.CreatedAt,
	}, nil
}

func (s *txStore) ListWorkspacesForUser(ctx context.Context, userID id.UserID) ([]access.Workspace, error) {
	rows, err := s.q.ListWorkspacesForUser(ctx, userID.String())
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]access.Workspace, 0, len(rows))
	for _, row := range rows {
		out = append(out, access.Workspace{
			ID:        id.WorkspaceID(row.ID),
			Slug:      row.Slug,
			Name:      row.Name,
			Kind:      access.WorkspaceKind(row.Kind),
			Role:      access.WorkspaceRole(row.Role),
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		})
	}
	return out, nil
}

func (s *txStore) GetUserTOTP(ctx context.Context, userID id.UserID) (access.TOTPConfig, error) {
	row, err := s.q.GetUserTOTP(ctx, userID.String())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.TOTPConfig{}, access.ErrNotFound
		}
		return access.TOTPConfig{}, err
	}
	return toTOTPConfig(row), nil
}

func (s *txStore) UpsertPendingUserTOTP(ctx context.Context, userID id.UserID, secretCiphertext string) (access.TOTPConfig, error) {
	row, err := s.q.UpsertPendingUserTOTP(ctx, dbgen.UpsertPendingUserTOTPParams{
		UserID:           userID.String(),
		SecretCiphertext: secretCiphertext,
	})
	if err != nil {
		// ON CONFLICT DO UPDATE ... WHERE enabled = FALSE returns 0 rows when already enabled.
		if errors.Is(err, pgx.ErrNoRows) {
			return access.TOTPConfig{}, access.ErrTOTPAlreadyEnabled
		}
		return access.TOTPConfig{}, err
	}
	return toTOTPConfig(row), nil
}

func (s *txStore) ConfirmUserTOTP(ctx context.Context, userID id.UserID, recoveryHashes []string, step int64, confirmedAt time.Time) (access.TOTPConfig, error) {
	row, err := s.q.ConfirmUserTOTP(ctx, dbgen.ConfirmUserTOTPParams{
		UserID:            userID.String(),
		RecoveryCodesHash: nonNilStrings(recoveryHashes),
		LastUsedStep:      &step,
		ConfirmedAt:       &confirmedAt,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.TOTPConfig{}, access.ErrTOTPNotPending
		}
		return access.TOTPConfig{}, err
	}
	return toTOTPConfig(row), nil
}

func (s *txStore) UpdateUserTOTPLastUsedStep(ctx context.Context, userID id.UserID, step int64) (bool, error) {
	n, err := s.q.UpdateUserTOTPLastUsedStep(ctx, dbgen.UpdateUserTOTPLastUsedStepParams{
		UserID:       userID.String(),
		LastUsedStep: &step,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) UpdateUserTOTPRecoveryCodes(ctx context.Context, userID id.UserID, recoveryHashes []string) error {
	return s.q.UpdateUserTOTPRecoveryCodes(ctx, dbgen.UpdateUserTOTPRecoveryCodesParams{
		UserID:            userID.String(),
		RecoveryCodesHash: nonNilStrings(recoveryHashes),
	})
}

func (s *txStore) DeleteUserTOTP(ctx context.Context, userID id.UserID) (bool, error) {
	n, err := s.q.DeleteUserTOTP(ctx, userID.String())
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) CreateUserSession(ctx context.Context, session access.Session) (access.Session, error) {
	row, err := s.q.CreateUserSession(ctx, dbgen.CreateUserSessionParams{
		ID:         session.ID.String(),
		UserID:     session.UserID.String(),
		TokenHash:  session.TokenHash,
		UserAgent:  session.UserAgent,
		IpAddr:     session.IPAddr,
		ExpiresAt:  session.ExpiresAt,
		LastSeenAt: session.LastSeenAt,
	})
	if err != nil {
		return access.Session{}, err
	}
	return toSession(row), nil
}

func (s *txStore) GetActiveSessionByTokenHash(ctx context.Context, tokenHash string, now time.Time) (access.Session, error) {
	row, err := s.q.GetActiveSessionByTokenHash(ctx, dbgen.GetActiveSessionByTokenHashParams{
		TokenHash: tokenHash,
		ExpiresAt: now,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.Session{}, access.ErrNotFound
		}
		return access.Session{}, err
	}
	return toSession(row), nil
}

func (s *txStore) TouchUserSession(ctx context.Context, sessionID id.SessionID, lastSeenAt time.Time) error {
	return s.q.TouchUserSession(ctx, dbgen.TouchUserSessionParams{
		ID:         sessionID.String(),
		LastSeenAt: lastSeenAt,
	})
}

func (s *txStore) ListActiveUserSessions(ctx context.Context, userID id.UserID, now time.Time) ([]access.Session, error) {
	rows, err := s.q.ListActiveUserSessions(ctx, dbgen.ListActiveUserSessionsParams{
		UserID:    userID.String(),
		ExpiresAt: now,
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]access.Session, 0, len(rows))
	for _, row := range rows {
		out = append(out, toSession(row))
	}
	return out, nil
}

func (s *txStore) RevokeUserSession(ctx context.Context, sessionID id.SessionID, userID id.UserID, revokedAt time.Time) (bool, error) {
	n, err := s.q.RevokeUserSession(ctx, dbgen.RevokeUserSessionParams{
		ID:        sessionID.String(),
		UserID:    userID.String(),
		RevokedAt: &revokedAt,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) CreateAuthChallenge(ctx context.Context, challenge access.AuthChallenge) (access.AuthChallenge, error) {
	row, err := s.q.CreateAuthChallenge(ctx, dbgen.CreateAuthChallengeParams{
		TokenHash: challenge.TokenHash,
		UserID:    challenge.UserID.String(),
		Purpose:   challenge.Purpose,
		IpAddr:    challenge.IPAddr,
		UserAgent: challenge.UserAgent,
		ExpiresAt: challenge.ExpiresAt,
	})
	if err != nil {
		return access.AuthChallenge{}, err
	}
	return toAuthChallenge(row), nil
}

func (s *txStore) GetAuthChallengeByTokenHash(ctx context.Context, tokenHash string) (access.AuthChallenge, error) {
	row, err := s.q.GetAuthChallengeByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.AuthChallenge{}, access.ErrNotFound
		}
		return access.AuthChallenge{}, err
	}
	return toAuthChallenge(row), nil
}

func (s *txStore) IncrementAuthChallengeAttempts(ctx context.Context, tokenHash string) (int32, error) {
	attempts, err := s.q.IncrementAuthChallengeAttempts(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, access.ErrNotFound
		}
		return 0, err
	}
	return attempts, nil
}

func (s *txStore) ConsumeAuthChallenge(ctx context.Context, tokenHash string, consumedAt time.Time) (bool, error) {
	n, err := s.q.ConsumeAuthChallenge(ctx, dbgen.ConsumeAuthChallengeParams{
		TokenHash:  tokenHash,
		ConsumedAt: &consumedAt,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) InsertAuditLog(ctx context.Context, entry access.AuditEntry) error {
	detailsJSON := []byte("{}")
	if len(entry.Details) > 0 {
		encoded, err := json.Marshal(entry.Details)
		if err != nil {
			return fmt.Errorf("marshal audit details: %w", err)
		}
		detailsJSON = encoded
	}
	if entry.ID.IsZero() {
		entry.ID = id.NewAudit()
	}
	err := s.q.InsertAuditLog(ctx, dbgen.InsertAuditLogParams{
		ID:          entry.ID.String(),
		WorkspaceID: optWorkspaceID(entry.WorkspaceID),
		OperationID: optOperationID(entry.OperationID),
		ActorID:     optUserID(entry.ActorID),
		Action:      entry.Action,
		TargetType:  entry.TargetType,
		TargetID:    entry.TargetID,
		Result:      string(entry.Result),
		IpAddr:      entry.IPAddr,
		Details:     detailsJSON,
	})
	return err
}

func toSystemSettings(row dbgen.AccessSystemSetting) access.SystemSettings {
	var bootstrappedBy id.UserID
	if row.BootstrappedBy != nil {
		bootstrappedBy = id.UserID(*row.BootstrappedBy)
	}
	var defaultWS id.WorkspaceID
	if row.DefaultWorkspaceID != nil {
		defaultWS = id.WorkspaceID(*row.DefaultWorkspaceID)
	}
	return access.SystemSettings{
		AdminEntryPath:     row.AdminEntryPath,
		BootstrappedAt:     row.BootstrappedAt,
		BootstrappedBy:     bootstrappedBy,
		DefaultWorkspaceID: defaultWS,
		CreatedAt:          row.CreatedAt,
		UpdatedAt:          row.UpdatedAt,
	}
}

func toUser(row dbgen.AccessUser) access.User {
	return access.User{
		ID:                 id.UserID(row.ID),
		Username:           row.Username,
		DisplayName:        row.DisplayName,
		PasswordHash:       row.PasswordHash,
		Role:               access.UserRole(row.Role),
		IsActive:           row.IsActive,
		ExpiresAt:          row.ExpiresAt,
		MustChangePassword: row.MustChangePassword,
		CreatedAt:          row.CreatedAt,
		UpdatedAt:          row.UpdatedAt,
	}
}

func toTOTPConfig(row dbgen.AccessUserTotp) access.TOTPConfig {
	return access.TOTPConfig{
		UserID:            id.UserID(row.UserID),
		SecretCiphertext:  row.SecretCiphertext,
		Enabled:           row.Enabled,
		RecoveryCodesHash: row.RecoveryCodesHash,
		LastUsedStep:      row.LastUsedStep,
		ConfirmedAt:       row.ConfirmedAt,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}

func toSession(row dbgen.AccessUserSession) access.Session {
	return access.Session{
		ID:         id.SessionID(row.ID),
		UserID:     id.UserID(row.UserID),
		TokenHash:  row.TokenHash,
		UserAgent:  row.UserAgent,
		IPAddr:     row.IpAddr,
		ExpiresAt:  row.ExpiresAt,
		RevokedAt:  row.RevokedAt,
		LastSeenAt: row.LastSeenAt,
		CreatedAt:  row.CreatedAt,
	}
}

func toAuthChallenge(row dbgen.AccessAuthChallenge) access.AuthChallenge {
	return access.AuthChallenge{
		TokenHash:  row.TokenHash,
		UserID:     id.UserID(row.UserID),
		Purpose:    row.Purpose,
		IPAddr:     row.IpAddr,
		UserAgent:  row.UserAgent,
		Attempts:   row.Attempts,
		ExpiresAt:  row.ExpiresAt,
		ConsumedAt: row.ConsumedAt,
		CreatedAt:  row.CreatedAt,
	}
}

func optUserID(v id.UserID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optWorkspaceID(v id.WorkspaceID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optOperationID(v id.OperationID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func isUniqueViolation(err error) bool {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code == pgUniqueViolationCode
	}
	return false
}

func (s *txStore) UpdateUserPassword(ctx context.Context, userID id.UserID, passwordHash string) (bool, error) {
	n, err := s.q.UpdateUserPassword(ctx, dbgen.UpdateUserPasswordParams{
		ID:           userID.String(),
		PasswordHash: passwordHash,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) RevokeOtherUserSessions(ctx context.Context, userID id.UserID, keepSessionID id.SessionID, revokedAt time.Time) (int64, error) {
	return s.q.RevokeOtherUserSessions(ctx, dbgen.RevokeOtherUserSessionsParams{
		UserID:    userID.String(),
		ID:        keepSessionID.String(),
		RevokedAt: &revokedAt,
	})
}

func (s *txStore) ListAuditLogs(ctx context.Context, filter access.ListAuditLogsFilter) ([]access.AuditLogRecord, int64, error) {
	wsStr := filter.WorkspaceID.String()
	actorStr := filter.ActorID.String()
	var resFilter string
	if filter.Result != nil {
		resFilter = string(*filter.Result)
	}
	total, err := s.q.CountAuditLogs(ctx, dbgen.CountAuditLogsParams{
		WorkspaceID:       &wsStr,
		IncludeGlobalAuth: filter.IncludeGlobalAuth,
		ActorID:           &actorStr,
		ActionPrefix:      filter.ActionPrefix,
		ResultFilter:      resFilter,
		Query:             filter.Query,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.ListAuditLogs(ctx, dbgen.ListAuditLogsParams{
		WorkspaceID:       &wsStr,
		IncludeGlobalAuth: filter.IncludeGlobalAuth,
		ActorID:           &actorStr,
		ActionPrefix:      filter.ActionPrefix,
		ResultFilter:      resFilter,
		Query:             filter.Query,
		PageLimit:         clampAuditInt32(filter.Limit),
		PageOffset:        clampAuditInt32(filter.Offset),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]access.AuditLogRecord, len(rows))
	for i, r := range rows {
		details := make(map[string]any)
		_ = json.Unmarshal(r.Details, &details)
		rec := access.AuditLogRecord{
			ID:               id.AuditID(r.ID),
			ActorUsername:    r.ActorUsername,
			ActorDisplayName: r.ActorDisplayName,
			Action:           r.Action,
			TargetType:       r.TargetType,
			TargetID:         r.TargetID,
			Result:           access.AuditResult(r.Result),
			IPAddr:           r.IpAddr,
			Details:          details,
			CreatedAt:        r.CreatedAt,
		}
		if r.WorkspaceID != nil {
			rec.WorkspaceID = id.WorkspaceID(*r.WorkspaceID)
		}
		if r.OperationID != nil {
			rec.OperationID = id.OperationID(*r.OperationID)
		}
		if r.ActorID != nil {
			rec.ActorID = id.UserID(*r.ActorID)
		}
		out[i] = rec
	}
	return out, total, nil
}

func clampAuditInt32(v int) int32 {
	if v < 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}
