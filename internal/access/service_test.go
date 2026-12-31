package access_test

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"solomast/internal/access"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

type mutableClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *mutableClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *mutableClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// memoryStore is a thread-safe in-memory fake implementing access.Store for fast unit tests.
type memoryStore struct {
	access.TeamTx
	mu         sync.Mutex
	settings   *access.SystemSettings
	users      map[id.UserID]access.User
	workspaces map[id.WorkspaceID]access.Workspace
	members    map[string]access.WorkspaceMember
	totps      map[id.UserID]access.TOTPConfig
	sessions   map[id.SessionID]access.Session
	challenges map[string]access.AuthChallenge
	secrets    map[id.SecretID]access.SecretRecord
	audits     []access.AuditEntry
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		users:      make(map[id.UserID]access.User),
		workspaces: make(map[id.WorkspaceID]access.Workspace),
		members:    make(map[string]access.WorkspaceMember),
		totps:      make(map[id.UserID]access.TOTPConfig),
		sessions:   make(map[id.SessionID]access.Session),
		challenges: make(map[string]access.AuthChallenge),
		secrets:    make(map[id.SecretID]access.SecretRecord),
	}
}

func (m *memoryStore) InTx(_ context.Context, fn func(access.Tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	snap := m.cloneLocked()
	if err := fn(snap); err != nil {
		return err
	}
	m.restoreLocked(snap)
	return nil
}

func (m *memoryStore) cloneLocked() *memoryTx {
	tx := &memoryTx{
		users:      make(map[id.UserID]access.User, len(m.users)),
		workspaces: make(map[id.WorkspaceID]access.Workspace, len(m.workspaces)),
		members:    make(map[string]access.WorkspaceMember, len(m.members)),
		totps:      make(map[id.UserID]access.TOTPConfig, len(m.totps)),
		sessions:   make(map[id.SessionID]access.Session, len(m.sessions)),
		challenges: make(map[string]access.AuthChallenge, len(m.challenges)),
		secrets:    make(map[id.SecretID]access.SecretRecord, len(m.secrets)),
		audits:     append([]access.AuditEntry(nil), m.audits...),
	}
	if m.settings != nil {
		cp := *m.settings
		tx.settings = &cp
	}
	maps.Copy(tx.users, m.users)
	maps.Copy(tx.workspaces, m.workspaces)
	maps.Copy(tx.members, m.members)
	for k, v := range m.totps {
		cp := v
		cp.RecoveryCodesHash = append([]string(nil), v.RecoveryCodesHash...)
		tx.totps[k] = cp
	}
	maps.Copy(tx.sessions, m.sessions)
	maps.Copy(tx.challenges, m.challenges)
	maps.Copy(tx.secrets, m.secrets)
	return tx
}

func (m *memoryStore) restoreLocked(tx *memoryTx) {
	m.settings = tx.settings
	m.users = tx.users
	m.workspaces = tx.workspaces
	m.members = tx.members
	m.totps = tx.totps
	m.sessions = tx.sessions
	m.challenges = tx.challenges
	m.secrets = tx.secrets
	m.audits = tx.audits
}

func (m *memoryStore) withView(fn func(*memoryTx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx := &memoryTx{
		settings:   m.settings,
		users:      m.users,
		workspaces: m.workspaces,
		members:    m.members,
		totps:      m.totps,
		sessions:   m.sessions,
		challenges: m.challenges,
		secrets:    m.secrets,
		audits:     m.audits,
	}
	err := fn(tx)
	m.settings = tx.settings
	m.audits = tx.audits
	return err
}

func (m *memoryStore) GetSystemSettings(ctx context.Context) (access.SystemSettings, error) {
	var out access.SystemSettings
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.GetSystemSettings(ctx)
		return e
	})
	return out, err
}

func (m *memoryStore) InsertSystemSettings(ctx context.Context, settings access.SystemSettings) (access.SystemSettings, error) {
	var out access.SystemSettings
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.InsertSystemSettings(ctx, settings)
		return e
	})
	return out, err
}

func (m *memoryStore) CreateUser(ctx context.Context, user access.User) (access.User, error) {
	var out access.User
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.CreateUser(ctx, user)
		return e
	})
	return out, err
}

func (m *memoryStore) GetUserByID(ctx context.Context, userID id.UserID) (access.User, error) {
	var out access.User
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.GetUserByID(ctx, userID)
		return e
	})
	return out, err
}

func (m *memoryStore) GetUserByUsername(ctx context.Context, username string) (access.User, error) {
	var out access.User
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.GetUserByUsername(ctx, username)
		return e
	})
	return out, err
}

func (m *memoryStore) CreateWorkspace(ctx context.Context, ws access.Workspace) (access.Workspace, error) {
	var out access.Workspace
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.CreateWorkspace(ctx, ws)
		return e
	})
	return out, err
}

func (m *memoryStore) InsertWorkspaceMember(ctx context.Context, member access.WorkspaceMember) (access.WorkspaceMember, error) {
	var out access.WorkspaceMember
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.InsertWorkspaceMember(ctx, member)
		return e
	})
	return out, err
}

func (m *memoryStore) GetWorkspaceMember(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (access.WorkspaceMember, error) {
	var out access.WorkspaceMember
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.GetWorkspaceMember(ctx, workspaceID, userID)
		return e
	})
	return out, err
}

func (m *memoryStore) ListWorkspacesForUser(ctx context.Context, userID id.UserID) ([]access.Workspace, error) {
	var out []access.Workspace
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.ListWorkspacesForUser(ctx, userID)
		return e
	})
	return out, err
}

func (m *memoryStore) GetUserTOTP(ctx context.Context, userID id.UserID) (access.TOTPConfig, error) {
	var out access.TOTPConfig
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.GetUserTOTP(ctx, userID)
		return e
	})
	return out, err
}

func (m *memoryStore) UpsertPendingUserTOTP(ctx context.Context, userID id.UserID, secretCiphertext string) (access.TOTPConfig, error) {
	var out access.TOTPConfig
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.UpsertPendingUserTOTP(ctx, userID, secretCiphertext)
		return e
	})
	return out, err
}

func (m *memoryStore) ConfirmUserTOTP(ctx context.Context, userID id.UserID, recoveryHashes []string, step int64, confirmedAt time.Time) (access.TOTPConfig, error) {
	var out access.TOTPConfig
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.ConfirmUserTOTP(ctx, userID, recoveryHashes, step, confirmedAt)
		return e
	})
	return out, err
}

func (m *memoryStore) UpdateUserTOTPLastUsedStep(ctx context.Context, userID id.UserID, step int64) (bool, error) {
	var out bool
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.UpdateUserTOTPLastUsedStep(ctx, userID, step)
		return e
	})
	return out, err
}

func (m *memoryStore) UpdateUserTOTPRecoveryCodes(ctx context.Context, userID id.UserID, recoveryHashes []string) error {
	return m.withView(func(tx *memoryTx) error {
		return tx.UpdateUserTOTPRecoveryCodes(ctx, userID, recoveryHashes)
	})
}

func (m *memoryStore) DeleteUserTOTP(ctx context.Context, userID id.UserID) (bool, error) {
	var out bool
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.DeleteUserTOTP(ctx, userID)
		return e
	})
	return out, err
}

func (m *memoryStore) CreateUserSession(ctx context.Context, session access.Session) (access.Session, error) {
	var out access.Session
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.CreateUserSession(ctx, session)
		return e
	})
	return out, err
}

func (m *memoryStore) GetActiveSessionByTokenHash(ctx context.Context, tokenHash string, now time.Time) (access.Session, error) {
	var out access.Session
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.GetActiveSessionByTokenHash(ctx, tokenHash, now)
		return e
	})
	return out, err
}

func (m *memoryStore) TouchUserSession(ctx context.Context, sessionID id.SessionID, lastSeenAt time.Time) error {
	return m.withView(func(tx *memoryTx) error {
		return tx.TouchUserSession(ctx, sessionID, lastSeenAt)
	})
}

func (m *memoryStore) ListActiveUserSessions(ctx context.Context, userID id.UserID, now time.Time) ([]access.Session, error) {
	var out []access.Session
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.ListActiveUserSessions(ctx, userID, now)
		return e
	})
	return out, err
}

func (m *memoryStore) RevokeUserSession(ctx context.Context, sessionID id.SessionID, userID id.UserID, revokedAt time.Time) (bool, error) {
	var out bool
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.RevokeUserSession(ctx, sessionID, userID, revokedAt)
		return e
	})
	return out, err
}

func (m *memoryStore) CreateAuthChallenge(ctx context.Context, challenge access.AuthChallenge) (access.AuthChallenge, error) {
	var out access.AuthChallenge
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.CreateAuthChallenge(ctx, challenge)
		return e
	})
	return out, err
}

func (m *memoryStore) GetAuthChallengeByTokenHash(ctx context.Context, tokenHash string) (access.AuthChallenge, error) {
	var out access.AuthChallenge
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.GetAuthChallengeByTokenHash(ctx, tokenHash)
		return e
	})
	return out, err
}

func (m *memoryStore) IncrementAuthChallengeAttempts(ctx context.Context, tokenHash string) (int32, error) {
	var out int32
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.IncrementAuthChallengeAttempts(ctx, tokenHash)
		return e
	})
	return out, err
}

func (m *memoryStore) ConsumeAuthChallenge(ctx context.Context, tokenHash string, consumedAt time.Time) (bool, error) {
	var out bool
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.ConsumeAuthChallenge(ctx, tokenHash, consumedAt)
		return e
	})
	return out, err
}

func (m *memoryStore) InsertAuditLog(ctx context.Context, entry access.AuditEntry) error {
	return m.withView(func(tx *memoryTx) error {
		return tx.InsertAuditLog(ctx, entry)
	})
}

func (m *memoryStore) UpdateUserPassword(ctx context.Context, userID id.UserID, passwordHash string) (bool, error) {
	var out bool
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.UpdateUserPassword(ctx, userID, passwordHash)
		return e
	})
	return out, err
}

func (m *memoryStore) RevokeOtherUserSessions(ctx context.Context, userID id.UserID, keepSessionID id.SessionID, revokedAt time.Time) (int64, error) {
	var out int64
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.RevokeOtherUserSessions(ctx, userID, keepSessionID, revokedAt)
		return e
	})
	return out, err
}

func (m *memoryStore) ListAuditLogs(ctx context.Context, filter access.ListAuditLogsFilter) ([]access.AuditLogRecord, int64, error) {
	var out []access.AuditLogRecord
	var total int64
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, total, e = tx.ListAuditLogs(ctx, filter)
		return e
	})
	return out, total, err
}

func (m *memoryStore) CreateSecret(ctx context.Context, secret access.SecretRecord) (access.SecretRecord, error) {
	var out access.SecretRecord
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.CreateSecret(ctx, secret)
		return e
	})
	return out, err
}

func (m *memoryStore) GetSecret(ctx context.Context, workspaceID id.WorkspaceID, secretID id.SecretID) (access.SecretRecord, error) {
	var out access.SecretRecord
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.GetSecret(ctx, workspaceID, secretID)
		return e
	})
	return out, err
}

func (m *memoryStore) ListSecretsVisibleToUser(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID, kind access.SecretKind) ([]access.SecretSummary, error) {
	var out []access.SecretSummary
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.ListSecretsVisibleToUser(ctx, workspaceID, userID, kind)
		return e
	})
	return out, err
}

func (m *memoryStore) DeleteSecret(ctx context.Context, workspaceID id.WorkspaceID, secretID id.SecretID) (bool, error) {
	var out bool
	err := m.withView(func(tx *memoryTx) error {
		var e error
		out, e = tx.DeleteSecret(ctx, workspaceID, secretID)
		return e
	})
	return out, err
}

type memoryTx struct {
	access.TeamTx
	settings   *access.SystemSettings
	users      map[id.UserID]access.User
	workspaces map[id.WorkspaceID]access.Workspace
	members    map[string]access.WorkspaceMember
	totps      map[id.UserID]access.TOTPConfig
	sessions   map[id.SessionID]access.Session
	challenges map[string]access.AuthChallenge
	secrets    map[id.SecretID]access.SecretRecord
	audits     []access.AuditEntry
}

func (t *memoryTx) GetSystemSettings(context.Context) (access.SystemSettings, error) {
	if t.settings == nil {
		return access.SystemSettings{}, access.ErrNotFound
	}
	return *t.settings, nil
}

func (t *memoryTx) InsertSystemSettings(_ context.Context, settings access.SystemSettings) (access.SystemSettings, error) {
	if t.settings != nil {
		return access.SystemSettings{}, access.ErrAlreadyBootstrapped
	}
	cp := settings
	t.settings = &cp
	return cp, nil
}

func (t *memoryTx) CreateUser(_ context.Context, user access.User) (access.User, error) {
	for _, existing := range t.users {
		if strings.EqualFold(existing.Username, user.Username) {
			return access.User{}, access.ErrAlreadyExists
		}
	}
	t.users[user.ID] = user
	return user, nil
}

func (t *memoryTx) GetUserByID(_ context.Context, userID id.UserID) (access.User, error) {
	u, ok := t.users[userID]
	if !ok {
		return access.User{}, access.ErrNotFound
	}
	return u, nil
}

func (t *memoryTx) GetUserByUsername(_ context.Context, username string) (access.User, error) {
	for _, u := range t.users {
		if strings.EqualFold(u.Username, username) {
			return u, nil
		}
	}
	return access.User{}, access.ErrNotFound
}

func (t *memoryTx) CreateWorkspace(_ context.Context, ws access.Workspace) (access.Workspace, error) {
	for _, existing := range t.workspaces {
		if existing.Slug == ws.Slug {
			return access.Workspace{}, access.ErrAlreadyExists
		}
	}
	t.workspaces[ws.ID] = ws
	return ws, nil
}

func (t *memoryTx) InsertWorkspaceMember(_ context.Context, member access.WorkspaceMember) (access.WorkspaceMember, error) {
	key := member.WorkspaceID.String() + ":" + member.UserID.String()
	if _, exists := t.members[key]; exists {
		return access.WorkspaceMember{}, access.ErrAlreadyExists
	}
	t.members[key] = member
	return member, nil
}

func (t *memoryTx) GetWorkspaceMember(_ context.Context, workspaceID id.WorkspaceID, userID id.UserID) (access.WorkspaceMember, error) {
	key := workspaceID.String() + ":" + userID.String()
	m, ok := t.members[key]
	if !ok {
		return access.WorkspaceMember{}, access.ErrNotFound
	}
	return m, nil
}

func (t *memoryTx) ListWorkspacesForUser(_ context.Context, userID id.UserID) ([]access.Workspace, error) {
	var out []access.Workspace
	for _, m := range t.members {
		if m.UserID != userID {
			continue
		}
		if ws, ok := t.workspaces[m.WorkspaceID]; ok {
			ws.Role = m.Role
			out = append(out, ws)
		}
	}
	return out, nil
}

func (t *memoryTx) GetUserTOTP(_ context.Context, userID id.UserID) (access.TOTPConfig, error) {
	cfg, ok := t.totps[userID]
	if !ok {
		return access.TOTPConfig{}, access.ErrNotFound
	}
	return cfg, nil
}

func (t *memoryTx) UpsertPendingUserTOTP(_ context.Context, userID id.UserID, secretCiphertext string) (access.TOTPConfig, error) {
	if existing, ok := t.totps[userID]; ok && existing.Enabled {
		return access.TOTPConfig{}, access.ErrTOTPAlreadyEnabled
	}
	cfg := access.TOTPConfig{
		UserID:           userID,
		SecretCiphertext: secretCiphertext,
		Enabled:          false,
	}
	t.totps[userID] = cfg
	return cfg, nil
}

func (t *memoryTx) ConfirmUserTOTP(_ context.Context, userID id.UserID, recoveryHashes []string, step int64, confirmedAt time.Time) (access.TOTPConfig, error) {
	cfg, ok := t.totps[userID]
	if !ok || cfg.Enabled {
		return access.TOTPConfig{}, access.ErrTOTPNotPending
	}
	cfg.Enabled = true
	cfg.RecoveryCodesHash = append([]string(nil), recoveryHashes...)
	cfg.LastUsedStep = &step
	cfg.ConfirmedAt = &confirmedAt
	t.totps[userID] = cfg
	return cfg, nil
}

func (t *memoryTx) UpdateUserTOTPLastUsedStep(_ context.Context, userID id.UserID, step int64) (bool, error) {
	cfg, ok := t.totps[userID]
	if !ok || !cfg.Enabled {
		return false, nil
	}
	if cfg.LastUsedStep != nil && *cfg.LastUsedStep >= step {
		return false, nil
	}
	cfg.LastUsedStep = &step
	t.totps[userID] = cfg
	return true, nil
}

func (t *memoryTx) UpdateUserTOTPRecoveryCodes(_ context.Context, userID id.UserID, recoveryHashes []string) error {
	cfg, ok := t.totps[userID]
	if !ok || !cfg.Enabled {
		return access.ErrNotFound
	}
	cfg.RecoveryCodesHash = append([]string(nil), recoveryHashes...)
	t.totps[userID] = cfg
	return nil
}

func (t *memoryTx) DeleteUserTOTP(_ context.Context, userID id.UserID) (bool, error) {
	if _, ok := t.totps[userID]; !ok {
		return false, nil
	}
	delete(t.totps, userID)
	return true, nil
}

func (t *memoryTx) CreateUserSession(_ context.Context, session access.Session) (access.Session, error) {
	t.sessions[session.ID] = session
	return session, nil
}

func (t *memoryTx) GetActiveSessionByTokenHash(_ context.Context, tokenHash string, now time.Time) (access.Session, error) {
	for _, s := range t.sessions {
		if s.TokenHash == tokenHash && s.RevokedAt == nil && s.ExpiresAt.After(now) {
			return s, nil
		}
	}
	return access.Session{}, access.ErrNotFound
}

func (t *memoryTx) TouchUserSession(_ context.Context, sessionID id.SessionID, lastSeenAt time.Time) error {
	if s, ok := t.sessions[sessionID]; ok && s.RevokedAt == nil {
		s.LastSeenAt = lastSeenAt
		t.sessions[sessionID] = s
	}
	return nil
}

func (t *memoryTx) ListActiveUserSessions(_ context.Context, userID id.UserID, now time.Time) ([]access.Session, error) {
	var out []access.Session
	for _, s := range t.sessions {
		if s.UserID == userID && s.RevokedAt == nil && s.ExpiresAt.After(now) {
			out = append(out, s)
		}
	}
	return out, nil
}

func (t *memoryTx) RevokeUserSession(_ context.Context, sessionID id.SessionID, userID id.UserID, revokedAt time.Time) (bool, error) {
	s, ok := t.sessions[sessionID]
	if !ok || s.UserID != userID || s.RevokedAt != nil {
		return false, nil
	}
	s.RevokedAt = &revokedAt
	t.sessions[sessionID] = s
	return true, nil
}

func (t *memoryTx) CreateAuthChallenge(_ context.Context, challenge access.AuthChallenge) (access.AuthChallenge, error) {
	t.challenges[challenge.TokenHash] = challenge
	return challenge, nil
}

func (t *memoryTx) GetAuthChallengeByTokenHash(_ context.Context, tokenHash string) (access.AuthChallenge, error) {
	ch, ok := t.challenges[tokenHash]
	if !ok {
		return access.AuthChallenge{}, access.ErrNotFound
	}
	return ch, nil
}

func (t *memoryTx) IncrementAuthChallengeAttempts(_ context.Context, tokenHash string) (int32, error) {
	ch, ok := t.challenges[tokenHash]
	if !ok || ch.ConsumedAt != nil {
		return 0, access.ErrNotFound
	}
	ch.Attempts++
	t.challenges[tokenHash] = ch
	return ch.Attempts, nil
}

func (t *memoryTx) ConsumeAuthChallenge(_ context.Context, tokenHash string, consumedAt time.Time) (bool, error) {
	ch, ok := t.challenges[tokenHash]
	if !ok || ch.ConsumedAt != nil || !ch.ExpiresAt.After(consumedAt) {
		return false, nil
	}
	ch.ConsumedAt = &consumedAt
	t.challenges[tokenHash] = ch
	return true, nil
}

func (t *memoryTx) InsertAuditLog(_ context.Context, entry access.AuditEntry) error {
	t.audits = append(t.audits, entry)
	return nil
}

func (t *memoryTx) UpdateUserPassword(_ context.Context, userID id.UserID, passwordHash string) (bool, error) {
	u, ok := t.users[userID]
	if !ok || !u.IsActive {
		return false, nil
	}
	u.PasswordHash = passwordHash
	t.users[userID] = u
	return true, nil
}

func (t *memoryTx) RevokeOtherUserSessions(_ context.Context, userID id.UserID, keepSessionID id.SessionID, revokedAt time.Time) (int64, error) {
	var count int64
	for sid, sess := range t.sessions {
		if sess.UserID == userID && sid != keepSessionID && sess.RevokedAt == nil {
			sess.RevokedAt = &revokedAt
			t.sessions[sid] = sess
			count++
		}
	}
	return count, nil
}

func (t *memoryTx) ListAuditLogs(_ context.Context, _ access.ListAuditLogsFilter) ([]access.AuditLogRecord, int64, error) {
	return nil, 0, nil
}

func (t *memoryTx) CreateSecret(_ context.Context, secret access.SecretRecord) (access.SecretRecord, error) {
	for _, existing := range t.secrets {
		if existing.WorkspaceID == secret.WorkspaceID &&
			existing.Scope == secret.Scope &&
			existing.OwnerUserID == secret.OwnerUserID &&
			strings.EqualFold(existing.Name, secret.Name) {
			return access.SecretRecord{}, access.ErrAlreadyExists
		}
	}
	t.secrets[secret.ID] = secret
	return secret, nil
}

func (t *memoryTx) GetSecret(_ context.Context, workspaceID id.WorkspaceID, secretID id.SecretID) (access.SecretRecord, error) {
	sec, ok := t.secrets[secretID]
	if !ok || sec.WorkspaceID != workspaceID {
		return access.SecretRecord{}, access.ErrNotFound
	}
	return sec, nil
}

func (t *memoryTx) ListSecretsVisibleToUser(_ context.Context, workspaceID id.WorkspaceID, userID id.UserID, kind access.SecretKind) ([]access.SecretSummary, error) {
	var out []access.SecretSummary
	for _, sec := range t.secrets {
		if sec.WorkspaceID != workspaceID {
			continue
		}
		if sec.Scope == access.SecretScopePersonal && sec.OwnerUserID != userID {
			continue
		}
		if kind != "" && sec.Kind != kind {
			continue
		}
		out = append(out, sec.SecretSummary)
	}
	return out, nil
}

func (t *memoryTx) DeleteSecret(_ context.Context, workspaceID id.WorkspaceID, secretID id.SecretID) (bool, error) {
	sec, ok := t.secrets[secretID]
	if !ok || sec.WorkspaceID != workspaceID {
		return false, nil
	}
	delete(t.secrets, secretID)
	return true, nil
}

func newTestService(t *testing.T) (*access.Service, *memoryStore, *mutableClock) {
	t.Helper()
	store := newMemoryStore()
	clk := &mutableClock{now: time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)}
	cipher, err := crypto.DeriveEnvelopeCipher("unit-test-master-key-solomast-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}
	svc, err := access.New(store, access.Config{
		Cipher: cipher,
		Clock:  clk,
		RateLimit: access.RateLimitConfig{
			IPFreeFailures:      2,
			IPBaseBackoff:       10 * time.Second,
			IPMaxBackoff:        5 * time.Minute,
			AccountFreeFailures: 2,
			AccountBaseBackoff:  2 * time.Second,
			AccountMaxBackoff:   5 * time.Second,
			EntryTTL:            10 * time.Minute,
		},
	})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}
	return svc, store, clk
}

func TestBootstrapPreventsDuplicate(t *testing.T) {
	t.Parallel()

	svc, store, _ := newTestService(t)
	ctx := t.Context()

	status, err := svc.GetBootstrapStatus(ctx)
	if err != nil {
		t.Fatalf("GetBootstrapStatus: %v", err)
	}
	if status.Bootstrapped {
		t.Fatalf("expected bootstrapped=false before setup")
	}

	res, err := svc.Bootstrap(ctx, access.BootstrapInput{
		Username: "admin",
		Password: "super-strong-password-123!",
		Meta:     access.RequestMeta{IPAddr: "127.0.0.1", UserAgent: "test-agent"},
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	if res.User.Role != access.RoleSuperAdmin {
		t.Fatalf("got role %q, want super_admin", res.User.Role)
	}
	if res.DefaultWorkspace.Kind != access.WorkspaceKindPersonal {
		t.Fatalf("got workspace kind %q, want personal", res.DefaultWorkspace.Kind)
	}
	if res.AdminEntryPath == "" || res.RawSessionToken == "" {
		t.Fatalf("expected generated adminEntryPath and raw session token")
	}

	// Second bootstrap must be rejected with 409 ALREADY_BOOTSTRAPPED.
	_, err = svc.Bootstrap(ctx, access.BootstrapInput{
		Username: "otheradmin",
		Password: "another-strong-password-123!",
	})
	appErr, ok := apperr.As(err)
	if !ok || appErr.Code != "ALREADY_BOOTSTRAPPED" || appErr.Kind != apperr.KindConflict {
		t.Fatalf("second Bootstrap err = %v, want 409 ALREADY_BOOTSTRAPPED", err)
	}

	status, err = svc.GetBootstrapStatus(ctx)
	if err != nil {
		t.Fatalf("GetBootstrapStatus after bootstrap: %v", err)
	}
	if !status.Bootstrapped || !status.AdminEntryConfigured {
		t.Fatalf("unexpected status after bootstrap: %+v", status)
	}

	// Verify audit trail recorded bootstrap without leaking secrets.
	assertAuditsContainNoSecrets(t, store.audits, "super-strong-password-123!", res.RawSessionToken)
}

func TestLoginRateLimitProtectsSoleAdminFromIPLockout(t *testing.T) {
	t.Parallel()

	svc, _, clk := newTestService(t)
	ctx := t.Context()

	password := "sole-admin-password-2026!"
	if _, err := svc.Bootstrap(ctx, access.BootstrapInput{
		Username: "owner",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "10.0.0.1"},
	}); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	// Attacker IP submits repeated bad passwords to trigger IP backoff (10s) and bounded account pacing (2s).
	for attempt := range 3 {
		_, err := svc.Login(ctx, access.LoginInput{
			Username: "owner",
			Password: "wrong-password",
			Meta:     access.RequestMeta{IPAddr: "203.0.113.50"},
		})
		appErr, ok := apperr.As(err)
		if !ok || appErr.Kind != apperr.KindUnauthenticated {
			t.Fatalf("attempt %d: got err %v, want 401", attempt, err)
		}
	}

	// Immediately retrying from attacker IP must be rate-limited (429).
	_, err := svc.Login(ctx, access.LoginInput{
		Username: "owner",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "203.0.113.50"},
	})
	appErr, ok := apperr.As(err)
	if !ok || appErr.Kind != apperr.KindTooManyRequests {
		t.Fatalf("attacker IP retry err = %v, want 429 RATE_LIMITED", err)
	}

	// Advance past short account pacing (3s) while attacker IP is still blocked (10s):
	// the legitimate owner on a separate IP must be able to sign in without permanent lockout.
	clk.Advance(3 * time.Second)

	if _, err := svc.Login(ctx, access.LoginInput{
		Username: "owner",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "203.0.113.50"},
	}); err == nil {
		t.Fatalf("expected attacker IP to remain blocked at +3s")
	}

	loginRes, err := svc.Login(ctx, access.LoginInput{
		Username: "owner",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "198.51.100.10"},
	})
	if err != nil {
		t.Fatalf("legitimate admin login failed: %v", err)
	}
	if loginRes.Status != access.LoginStatusAuthenticated {
		t.Fatalf("got status %q, want authenticated", loginRes.Status)
	}
}

func TestTOTPEnrollmentTwoStepLoginReplayProtectionAndRecovery(t *testing.T) {
	t.Parallel()

	svc, store, clk := newTestService(t)
	ctx := t.Context()

	password := "totp-owner-password-2026!"
	boot, err := svc.Bootstrap(ctx, access.BootstrapInput{
		Username: "alice",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "10.0.0.2"},
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	actor := access.Actor{
		UserID:    boot.User.ID,
		SessionID: boot.Session.ID,
		Username:  boot.User.Username,
		Role:      boot.User.Role,
	}

	setup, err := svc.SetupTOTP(ctx, actor, access.RequestMeta{IPAddr: "10.0.0.2"})
	if err != nil {
		t.Fatalf("SetupTOTP: %v", err)
	}
	if setup.Secret == "" || !strings.HasPrefix(setup.OtpauthURI, "otpauth://totp/") {
		t.Fatalf("unexpected setup payload: %+v", setup)
	}

	// Confirm with valid 6-digit TOTP code.
	code1 := mustGenerateTOTP(t, setup.Secret, clk.Now())
	confirm, err := svc.ConfirmTOTP(ctx, actor, code1, access.RequestMeta{IPAddr: "10.0.0.2"})
	if err != nil {
		t.Fatalf("ConfirmTOTP: %v", err)
	}
	if !confirm.Enabled || len(confirm.RecoveryCodes) != 8 {
		t.Fatalf("unexpected confirm response: %+v", confirm)
	}

	// Password login now requires TOTP challenge.
	login1, err := svc.Login(ctx, access.LoginInput{
		Username: "alice",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "10.0.0.2"},
	})
	if err != nil {
		t.Fatalf("Login with TOTP enabled: %v", err)
	}
	if login1.Status != access.LoginStatusTOTPRequired || login1.TOTPChallengeToken == "" {
		t.Fatalf("expected totp_required challenge, got %+v", login1)
	}

	// Replaying the same 30-second window code used during confirmation must be rejected.
	if _, err := svc.VerifyLoginTOTP(ctx, access.VerifyTOTPInput{
		ChallengeToken: login1.TOTPChallengeToken,
		Code:           code1,
		Meta:           access.RequestMeta{IPAddr: "10.0.0.2"},
	}); err == nil {
		t.Fatalf("expected replayed TOTP code in same time step to fail")
	}

	// Advancing 30s yields a fresh TOTP step that completes login.
	clk.Advance(30 * time.Second)
	code2 := mustGenerateTOTP(t, setup.Secret, clk.Now())
	sessRes, err := svc.VerifyLoginTOTP(ctx, access.VerifyTOTPInput{
		ChallengeToken: login1.TOTPChallengeToken,
		Code:           code2,
		Meta:           access.RequestMeta{IPAddr: "10.0.0.2"},
	})
	if err != nil {
		t.Fatalf("VerifyLoginTOTP with fresh code: %v", err)
	}
	if sessRes.RawSessionToken == "" || !sessRes.TOTPEnabled {
		t.Fatalf("expected active TOTP session, got %+v", sessRes)
	}

	// Reusing the consumed challenge token must fail.
	if _, err := svc.VerifyLoginTOTP(ctx, access.VerifyTOTPInput{
		ChallengeToken: login1.TOTPChallengeToken,
		Code:           code2,
	}); err == nil {
		t.Fatalf("expected consumed challenge token to be rejected")
	}

	// One-time recovery code succeeds once and cannot be reused.
	login2, err := svc.Login(ctx, access.LoginInput{
		Username: "alice",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "10.0.0.3"},
	})
	if err != nil {
		t.Fatalf("Login #2: %v", err)
	}
	recCode := confirm.RecoveryCodes[0]
	if _, err := svc.VerifyLoginTOTP(ctx, access.VerifyTOTPInput{
		ChallengeToken: login2.TOTPChallengeToken,
		Code:           recCode,
		Meta:           access.RequestMeta{IPAddr: "10.0.0.3"},
	}); err != nil {
		t.Fatalf("VerifyLoginTOTP with recovery code: %v", err)
	}

	login3, err := svc.Login(ctx, access.LoginInput{
		Username: "alice",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "10.0.0.3"},
	})
	if err != nil {
		t.Fatalf("Login #3: %v", err)
	}
	if _, err := svc.VerifyLoginTOTP(ctx, access.VerifyTOTPInput{
		ChallengeToken: login3.TOTPChallengeToken,
		Code:           recCode,
		Meta:           access.RequestMeta{IPAddr: "10.0.0.3"},
	}); err == nil {
		t.Fatalf("expected spent recovery code to fail")
	}

	// Disable TOTP with wrong password fails; with correct password succeeds.
	if err := svc.DisableTOTP(ctx, actor, access.DisableTOTPInput{Password: "wrong-pass"}); err == nil {
		t.Fatalf("expected DisableTOTP with wrong password to fail")
	}
	if err := svc.DisableTOTP(ctx, actor, access.DisableTOTPInput{Password: password}); err != nil {
		t.Fatalf("DisableTOTP: %v", err)
	}

	assertAuditsContainNoSecrets(t, store.audits, password, setup.Secret, recCode, boot.RawSessionToken, sessRes.RawSessionToken)
}

func TestSessionRevocationRejectsImmediately(t *testing.T) {
	t.Parallel()

	svc, _, clk := newTestService(t)
	ctx := t.Context()

	boot, err := svc.Bootstrap(ctx, access.BootstrapInput{
		Username: "bob",
		Password: "bob-strong-password-2026!",
		Meta:     access.RequestMeta{IPAddr: "127.0.0.1"},
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	actor, err := svc.AuthenticateSession(ctx, boot.RawSessionToken)
	if err != nil {
		t.Fatalf("AuthenticateSession before logout: %v", err)
	}

	// Create a second login session, then revoke it remotely via actor's first session.
	login2, err := svc.Login(ctx, access.LoginInput{
		Username: "bob",
		Password: "bob-strong-password-2026!",
		Meta:     access.RequestMeta{IPAddr: "127.0.0.2"},
	})
	if err != nil {
		t.Fatalf("Login #2: %v", err)
	}

	if err := svc.RevokeSession(ctx, actor, login2.Session.ID, access.RequestMeta{IPAddr: "127.0.0.1"}); err != nil {
		t.Fatalf("RevokeSession: %v", err)
	}
	_, err = svc.AuthenticateSession(ctx, login2.RawSessionToken)
	appErr, ok := apperr.As(err)
	if !ok || appErr.Kind != apperr.KindUnauthenticated {
		t.Fatalf("revoked session AuthenticateSession err = %v, want 401", err)
	}

	// Logout revokes the first session immediately.
	if err := svc.Logout(ctx, actor, access.RequestMeta{IPAddr: "127.0.0.1"}); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.AuthenticateSession(ctx, boot.RawSessionToken); err == nil {
		t.Fatalf("expected logged-out session to fail authentication immediately")
	}

	// Verify expired sessions are also rejected.
	login3, err := svc.Login(ctx, access.LoginInput{
		Username: "bob",
		Password: "bob-strong-password-2026!",
	})
	if err != nil {
		t.Fatalf("Login #3: %v", err)
	}
	clk.Advance(8 * 24 * time.Hour)
	if _, err := svc.AuthenticateSession(ctx, login3.RawSessionToken); err == nil {
		t.Fatalf("expected expired session to fail authentication")
	}

	// Non-member workspace access must return 403 Forbidden.
	_, err = svc.CheckWorkspaceAccess(ctx, boot.User.ID, id.NewWorkspace())
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindForbidden {
		t.Fatalf("CheckWorkspaceAccess foreign workspace err = %v, want 403 Forbidden", err)
	}
}

func TestSecretVaultEncryptionPersonalIsolationAndRedaction(t *testing.T) {
	t.Parallel()

	svc, store, _ := newTestService(t)
	ctx := t.Context()

	boot, err := svc.Bootstrap(ctx, access.BootstrapInput{
		Username: "vaultowner",
		Password: "vault-owner-password-2026!",
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	wsID := boot.DefaultWorkspace.ID
	ownerID := boot.User.ID

	// Add a second member to the same workspace to verify personal secret isolation.
	peer, err := store.CreateUser(ctx, access.User{
		ID:          id.NewUser(),
		Username:    "peer",
		DisplayName: "Peer",
		Role:        access.RoleMember,
		IsActive:    true,
	})
	if err != nil {
		t.Fatalf("CreateUser peer: %v", err)
	}
	if _, err := store.InsertWorkspaceMember(ctx, access.WorkspaceMember{
		WorkspaceID: wsID,
		UserID:      peer.ID,
		Role:        access.WorkspaceRoleMember,
	}); err != nil {
		t.Fatalf("InsertWorkspaceMember peer: %v", err)
	}

	rawKey := "sk-ant-secret-key-personal-4321"
	sec, err := svc.CreateSecret(ctx, access.CreateSecretInput{
		ActorID:     ownerID,
		WorkspaceID: wsID,
		Scope:       access.SecretScopePersonal,
		Kind:        access.SecretKindLLMAPIKey,
		Name:        "Anthropic Personal",
		Value:       rawKey,
	})
	if err != nil {
		t.Fatalf("CreateSecret: %v", err)
	}
	if sec.Hint != "sk-...4321" {
		t.Fatalf("unexpected hint %q", sec.Hint)
	}

	// Owner can resolve plaintext internally; peer in same workspace cannot see or resolve it.
	gotPlain, err := svc.ResolveSecretValue(ctx, ownerID, wsID, sec.ID)
	if err != nil || gotPlain != rawKey {
		t.Fatalf("owner ResolveSecretValue = (%q, %v), want %q", gotPlain, err, rawKey)
	}
	if _, err := svc.ResolveSecretValue(ctx, peer.ID, wsID, sec.ID); err == nil {
		t.Fatalf("expected peer to be denied owner's personal secret")
	}
	peerList, err := svc.ListSecrets(ctx, peer.ID, wsID, "")
	if err != nil || len(peerList) != 0 {
		t.Fatalf("peer ListSecrets = (%+v, %v), want empty", peerList, err)
	}

	assertAuditsContainNoSecrets(t, store.audits, rawKey)
}

func mustGenerateTOTP(t *testing.T, secret string, now time.Time) string {
	t.Helper()
	code, err := totp.GenerateCodeCustom(secret, now, totp.ValidateOpts{
		Period:    30,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatalf("GenerateCodeCustom: %v", err)
	}
	return code
}

func assertAuditsContainNoSecrets(t *testing.T, audits []access.AuditEntry, secrets ...string) {
	t.Helper()
	if len(audits) == 0 {
		t.Fatalf("expected non-empty audit log")
	}
	raw, err := json.Marshal(audits)
	if err != nil {
		t.Fatalf("marshal audits: %v", err)
	}
	serialized := string(raw)
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		if strings.Contains(serialized, secret) {
			t.Fatalf("audit logs leaked secret material %q", secret)
		}
	}
}
