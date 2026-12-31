package access

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	sessionTokenBytes    = 32
	challengeTokenBytes  = 32
	adminEntryTokenBytes = 16
	minPasswordLen       = 8
	maxPasswordLen       = 128
	maxChallengeAttempts = 5
	personalSlug         = "personal"
	defaultWorkspaceName = "Personal"
)

var (
	usernamePattern       = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,64}$`)
	adminEntryPathPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,64}$`)
)

// BootstrapStatus reports whether initial administrator setup has completed.
type BootstrapStatus struct {
	Bootstrapped         bool
	AdminEntryConfigured bool
}

// BootstrapInput holds parameters for initializing the first super administrator.
type BootstrapInput struct {
	Username       string
	Password       string
	DisplayName    string
	WorkspaceName  string
	AdminEntryPath string
	Meta           RequestMeta
}

// BootstrapResult contains the initialized admin account, workspace, secure entry,
// and initial signed-in session token.
type BootstrapResult struct {
	User             User
	TOTPEnabled      bool
	DefaultWorkspace Workspace
	AdminEntryPath   string
	Session          Session
	RawSessionToken  string
}

// LoginInput holds username/password login credentials and request metadata.
type LoginInput struct {
	Username string
	Password string
	Meta     RequestMeta
}

// LoginResult is either an authenticated session or a short-lived TOTP challenge.
type LoginResult struct {
	Status             LoginStatus
	TOTPChallengeToken string
	ChallengeExpiresAt time.Time
	User               User
	TOTPEnabled        bool
	DefaultWorkspaceID id.WorkspaceID
	Session            Session
	RawSessionToken    string
}

// VerifyTOTPInput holds the second-factor challenge token and user-supplied code.
type VerifyTOTPInput struct {
	ChallengeToken string
	Code           string
	Meta           RequestMeta
}

// SessionResult returns an authenticated user, default workspace ID, and session.
type SessionResult struct {
	User               User
	TOTPEnabled        bool
	DefaultWorkspaceID id.WorkspaceID
	Session            Session
	RawSessionToken    string
}

// AuthMeResult summarizes the currently authenticated user and default workspace.
type AuthMeResult struct {
	User             User
	TOTPEnabled      bool
	DefaultWorkspace Workspace
	CurrentSessionID id.SessionID
	AdminEntryPath   string
}

// SessionView represents an active session with a flag indicating the caller's current one.
type SessionView struct {
	Session
	Current bool
}

// GetBootstrapStatus reports whether initial panel setup has finished without
// exposing the secret admin entry path to unauthenticated callers.
func (s *Service) GetBootstrapStatus(ctx context.Context) (BootstrapStatus, error) {
	settings, err := s.store.GetSystemSettings(ctx)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return BootstrapStatus{
				Bootstrapped:         false,
				AdminEntryConfigured: s.cfg.AdminEntryPath != "",
			}, nil
		}
		return BootstrapStatus{}, fmt.Errorf("get bootstrap status: %w", err)
	}
	return BootstrapStatus{
		Bootstrapped:         settings.BootstrappedAt != nil,
		AdminEntryConfigured: settings.AdminEntryPath != "",
	}, nil
}

// Bootstrap creates the first super administrator, personal workspace, secure entry
// path, and initial session atomically. Concurrent calls race on system_settings(id=1)
// so at most one succeeds.
func (s *Service) Bootstrap(ctx context.Context, in BootstrapInput) (BootstrapResult, error) {
	username := strings.TrimSpace(in.Username)
	if !usernamePattern.MatchString(username) {
		return BootstrapResult{}, apperr.InvalidArgument("INVALID_USERNAME", "Username must be 3-64 characters using letters, digits, '.', '_', or '-'.")
	}
	if len(in.Password) < minPasswordLen || len(in.Password) > maxPasswordLen {
		return BootstrapResult{}, apperr.InvalidArgument("INVALID_PASSWORD", "Password must be between 8 and 128 characters.")
	}

	displayName := strings.TrimSpace(in.DisplayName)
	if displayName == "" {
		displayName = username
	}
	if len(displayName) > 100 {
		return BootstrapResult{}, apperr.InvalidArgument("INVALID_DISPLAY_NAME", "Display name must be at most 100 characters.")
	}

	wsName := strings.TrimSpace(in.WorkspaceName)
	if wsName == "" {
		wsName = defaultWorkspaceName
	}
	if len(wsName) > 100 {
		return BootstrapResult{}, apperr.InvalidArgument("INVALID_WORKSPACE_NAME", "Workspace name must be at most 100 characters.")
	}

	entryPath := strings.TrimSpace(in.AdminEntryPath)
	if entryPath == "" {
		entryPath = strings.TrimSpace(s.cfg.AdminEntryPath)
	}
	if entryPath == "" {
		var err error
		entryPath, err = crypto.RandomToken(adminEntryTokenBytes)
		if err != nil {
			return BootstrapResult{}, fmt.Errorf("generate admin entry path: %w", err)
		}
	} else if !adminEntryPathPattern.MatchString(entryPath) {
		return BootstrapResult{}, apperr.InvalidArgument("INVALID_ADMIN_ENTRY", "Admin entry path must be 8-64 URL-safe characters.")
	}

	// Perform Argon2id password hashing outside the DB transaction so heavy CPU
	// work never holds PostgreSQL row or table locks open.
	passwordHash, err := crypto.HashPassword(in.Password)
	if err != nil {
		return BootstrapResult{}, fmt.Errorf("hash password: %w", err)
	}
	rawSessionToken, err := crypto.RandomToken(sessionTokenBytes)
	if err != nil {
		return BootstrapResult{}, fmt.Errorf("generate session token: %w", err)
	}

	now := s.clock.Now().UTC()
	var result BootstrapResult

	err = s.store.InTx(ctx, func(tx Tx) error {
		if existing, getErr := tx.GetSystemSettings(ctx); getErr == nil && existing.BootstrappedAt != nil {
			return apperr.Conflict("ALREADY_BOOTSTRAPPED", "Panel administrator has already been initialized.")
		} else if getErr != nil && !errors.Is(getErr, ErrNotFound) {
			return fmt.Errorf("check bootstrap settings: %w", getErr)
		}

		createdUser, txErr := tx.CreateUser(ctx, User{
			ID:           id.NewUser(),
			Username:     username,
			DisplayName:  displayName,
			PasswordHash: passwordHash,
			Role:         RoleSuperAdmin,
			IsActive:     true,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("ALREADY_BOOTSTRAPPED", "Panel administrator has already been initialized.")
			}
			return fmt.Errorf("create admin user: %w", txErr)
		}

		createdWS, txErr := tx.CreateWorkspace(ctx, Workspace{
			ID:   id.NewWorkspace(),
			Slug: personalSlug,
			Name: wsName,
			Kind: WorkspaceKindPersonal,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("ALREADY_BOOTSTRAPPED", "Panel administrator has already been initialized.")
			}
			return fmt.Errorf("create default workspace: %w", txErr)
		}
		createdWS.Role = WorkspaceRoleOwner

		if _, txErr = tx.InsertWorkspaceMember(ctx, WorkspaceMember{
			WorkspaceID: createdWS.ID,
			UserID:      createdUser.ID,
			Role:        WorkspaceRoleOwner,
		}); txErr != nil {
			return fmt.Errorf("add workspace owner: %w", txErr)
		}

		if _, txErr = tx.InsertSystemSettings(ctx, SystemSettings{
			AdminEntryPath:     entryPath,
			BootstrappedAt:     &now,
			BootstrappedBy:     createdUser.ID,
			DefaultWorkspaceID: createdWS.ID,
		}); txErr != nil {
			if errors.Is(txErr, ErrAlreadyBootstrapped) {
				return apperr.Conflict("ALREADY_BOOTSTRAPPED", "Panel administrator has already been initialized.")
			}
			return fmt.Errorf("persist system settings: %w", txErr)
		}

		createdSession, txErr := tx.CreateUserSession(ctx, Session{
			ID:         id.NewSession(),
			UserID:     createdUser.ID,
			TokenHash:  crypto.HashToken(rawSessionToken),
			UserAgent:  in.Meta.UserAgent,
			IPAddr:     in.Meta.IPAddr,
			ExpiresAt:  now.Add(s.cfg.SessionTTL),
			LastSeenAt: now,
		})
		if txErr != nil {
			return fmt.Errorf("create bootstrap session: %w", txErr)
		}

		if txErr = s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: createdWS.ID,
			ActorID:     createdUser.ID,
			Action:      "auth.bootstrap",
			TargetType:  "user",
			TargetID:    createdUser.ID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      in.Meta.IPAddr,
			Details: map[string]any{
				"username":    createdUser.Username,
				"workspaceId": createdWS.ID.String(),
			},
		}); txErr != nil {
			return txErr
		}

		result = BootstrapResult{
			User:             createdUser,
			TOTPEnabled:      false,
			DefaultWorkspace: createdWS,
			AdminEntryPath:   entryPath,
			Session:          createdSession,
			RawSessionToken:  rawSessionToken,
		}
		return nil
	})
	if err != nil {
		return BootstrapResult{}, err
	}
	return result, nil
}

// Login authenticates a user with username and password. When TOTP is enabled,
// it issues a short-lived single-use challenge instead of an active session.
func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	username := strings.TrimSpace(in.Username)
	normalizedUser := strings.ToLower(username)
	if username == "" || in.Password == "" {
		return LoginResult{}, apperr.InvalidArgument("INVALID_CREDENTIALS", "Username and password are required.")
	}

	now := s.clock.Now().UTC()
	if allowed, retryAfter := s.limiter.Allow(now, in.Meta.IPAddr, normalizedUser); !allowed {
		_ = s.RecordAudit(ctx, AuditEntry{
			Action:     "auth.login",
			TargetType: "user",
			TargetID:   normalizedUser,
			Result:     AuditResultDenied,
			IPAddr:     in.Meta.IPAddr,
			Details: map[string]any{
				"reason":        "rate_limited",
				"retryAfterSec": int(retryAfter.Seconds()) + 1,
			},
		})
		s.emitSecurityAlert(ctx, SecurityAlert{
			EventType: "security.login_rate_limited",
			Severity:  "critical",
			Title:     fmt.Sprintf("检测到疑似暴力登录并已触发锁定：%s", normalizedUser),
			Body:      fmt.Sprintf("来源 IP: %s · 已限制登录 %d 秒。", fallbackIP(in.Meta.IPAddr), int(retryAfter.Seconds())+1),
		})
		return LoginResult{}, rateLimitedError(retryAfter)
	}

	user, err := s.store.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Perform equivalent Argon2id work so missing accounts do not reply
			// noticeably faster than invalid passwords on existing accounts.
			_, _ = crypto.VerifyPassword(in.Password, s.dummyPasswordHash)
			s.limiter.RecordFailure(now, in.Meta.IPAddr, normalizedUser)
			_ = s.RecordAudit(ctx, AuditEntry{
				Action:     "auth.login",
				TargetType: "user",
				TargetID:   normalizedUser,
				Result:     AuditResultFailed,
				IPAddr:     in.Meta.IPAddr,
				Details:    map[string]any{"reason": "invalid_credentials"},
			})
			return LoginResult{}, apperr.Unauthenticated("INVALID_CREDENTIALS", "Invalid username or password.")
		}
		return LoginResult{}, fmt.Errorf("lookup user by username: %w", err)
	}

	matched, err := crypto.VerifyPassword(in.Password, user.PasswordHash)
	if err != nil {
		return LoginResult{}, fmt.Errorf("verify password: %w", err)
	}
	if !matched {
		s.limiter.RecordFailure(now, in.Meta.IPAddr, normalizedUser)
		_ = s.RecordAudit(ctx, AuditEntry{
			ActorID:    user.ID,
			Action:     "auth.login",
			TargetType: "user",
			TargetID:   user.ID.String(),
			Result:     AuditResultFailed,
			IPAddr:     in.Meta.IPAddr,
			Details:    map[string]any{"reason": "invalid_password"},
		})
		s.emitSecurityAlert(ctx, SecurityAlert{
			ActorID:   user.ID,
			EventType: "security.login_failed",
			Severity:  "warn",
			Title:     fmt.Sprintf("账号 %s 登录密码错误", user.Username),
			Body:      fmt.Sprintf("来源 IP: %s · 如非本人操作请检查安全审计日志并启用两步验证。", fallbackIP(in.Meta.IPAddr)),
		})
		return LoginResult{}, apperr.Unauthenticated("INVALID_CREDENTIALS", "Invalid username or password.")
	}

	if !user.IsActive {
		_ = s.RecordAudit(ctx, AuditEntry{
			ActorID:    user.ID,
			Action:     "auth.login",
			TargetType: "user",
			TargetID:   user.ID.String(),
			Result:     AuditResultDenied,
			IPAddr:     in.Meta.IPAddr,
			Details:    map[string]any{"reason": "account_disabled"},
		})
		return LoginResult{}, apperr.Forbidden("ACCOUNT_DISABLED", "This account is disabled.")
	}
	if user.ExpiresAt != nil && !user.ExpiresAt.After(now) {
		_ = s.RecordAudit(ctx, AuditEntry{
			ActorID:    user.ID,
			Action:     "auth.login",
			TargetType: "user",
			TargetID:   user.ID.String(),
			Result:     AuditResultDenied,
			IPAddr:     in.Meta.IPAddr,
			Details:    map[string]any{"reason": "account_expired"},
		})
		return LoginResult{}, apperr.Forbidden("ACCOUNT_EXPIRED", "This temporary account has expired.")
	}

	totpEnabled, err := s.isTOTPEnabled(ctx, s.store, user.ID)
	if err != nil {
		return LoginResult{}, err
	}

	if totpEnabled {
		rawChallenge, err := crypto.RandomToken(challengeTokenBytes)
		if err != nil {
			return LoginResult{}, fmt.Errorf("generate totp challenge token: %w", err)
		}
		expiresAt := now.Add(s.cfg.ChallengeTTL)
		err = s.store.InTx(ctx, func(tx Tx) error {
			if _, txErr := tx.CreateAuthChallenge(ctx, AuthChallenge{
				TokenHash: crypto.HashToken(rawChallenge),
				UserID:    user.ID,
				Purpose:   "totp_login",
				IPAddr:    in.Meta.IPAddr,
				UserAgent: in.Meta.UserAgent,
				ExpiresAt: expiresAt,
			}); txErr != nil {
				return fmt.Errorf("create auth challenge: %w", txErr)
			}
			return s.recordAuditTx(ctx, tx, AuditEntry{
				ActorID:    user.ID,
				Action:     "auth.login.totp_challenged",
				TargetType: "user",
				TargetID:   user.ID.String(),
				Result:     AuditResultSuccess,
				IPAddr:     in.Meta.IPAddr,
			})
		})
		if err != nil {
			return LoginResult{}, err
		}
		return LoginResult{
			Status:             LoginStatusTOTPRequired,
			TOTPChallengeToken: rawChallenge,
			ChallengeExpiresAt: expiresAt,
		}, nil
	}

	sessionRes, err := s.issueSession(ctx, user, false, in.Meta, "auth.login", map[string]any{"method": "password"})
	if err != nil {
		return LoginResult{}, err
	}
	s.limiter.Reset(in.Meta.IPAddr, normalizedUser)

	return LoginResult{
		Status:             LoginStatusAuthenticated,
		User:               sessionRes.User,
		TOTPEnabled:        false,
		DefaultWorkspaceID: sessionRes.DefaultWorkspaceID,
		Session:            sessionRes.Session,
		RawSessionToken:    sessionRes.RawSessionToken,
	}, nil
}

// AuthenticateSession validates a raw session token against the store and returns
// the corresponding Actor. Revoked or expired sessions are rejected immediately.
func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (Actor, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return Actor{}, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}

	now := s.clock.Now().UTC()
	sess, err := s.store.GetActiveSessionByTokenHash(ctx, crypto.HashToken(rawToken), now)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Actor{}, apperr.Unauthenticated("UNAUTHENTICATED", "Session is missing, expired, or revoked.")
		}
		return Actor{}, fmt.Errorf("lookup active session: %w", err)
	}

	user, err := s.store.GetUserByID(ctx, sess.UserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Actor{}, apperr.Unauthenticated("UNAUTHENTICATED", "Account not found.")
		}
		return Actor{}, fmt.Errorf("lookup session user: %w", err)
	}
	if !user.IsActive {
		return Actor{}, apperr.Unauthenticated("ACCOUNT_DISABLED", "This account is disabled.")
	}
	if user.ExpiresAt != nil && !user.ExpiresAt.After(now) {
		return Actor{}, apperr.Unauthenticated("ACCOUNT_EXPIRED", "This temporary account has expired.")
	}

	// Throttle last_seen_at writes to avoid turning every read request into a DB write.
	if now.Sub(sess.LastSeenAt) >= sessionTouchWindow {
		_ = s.store.TouchUserSession(ctx, sess.ID, now)
	}

	return Actor{
		UserID:    user.ID,
		SessionID: sess.ID,
		Username:  user.Username,
		Role:      user.Role,
	}, nil
}

// Logout revokes the actor's active session immediately and records an audit entry.
func (s *Service) Logout(ctx context.Context, actor Actor, meta RequestMeta) error {
	now := s.clock.Now().UTC()
	return s.store.InTx(ctx, func(tx Tx) error {
		if _, err := tx.RevokeUserSession(ctx, actor.SessionID, actor.UserID, now); err != nil {
			return fmt.Errorf("revoke current session: %w", err)
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "auth.logout",
			TargetType: "session",
			TargetID:   actor.SessionID.String(),
			Result:     AuditResultSuccess,
			IPAddr:     meta.IPAddr,
		})
	})
}

// GetAuthMe returns the authenticated user profile, TOTP status, default workspace,
// and (for super administrators) the configured secure entry path.
func (s *Service) GetAuthMe(ctx context.Context, actor Actor) (AuthMeResult, error) {
	user, err := s.store.GetUserByID(ctx, actor.UserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return AuthMeResult{}, apperr.Unauthenticated("UNAUTHENTICATED", "Account not found.")
		}
		return AuthMeResult{}, fmt.Errorf("load current user: %w", err)
	}

	totpEnabled, err := s.isTOTPEnabled(ctx, s.store, user.ID)
	if err != nil {
		return AuthMeResult{}, err
	}

	workspaces, err := s.store.ListWorkspacesForUser(ctx, user.ID)
	if err != nil {
		return AuthMeResult{}, fmt.Errorf("list user workspaces: %w", err)
	}
	if len(workspaces) == 0 {
		return AuthMeResult{}, apperr.NotFound("WORKSPACE_NOT_FOUND", "No accessible workspace found for this user.")
	}

	var entryPath string
	if user.Role == RoleSuperAdmin {
		if settings, sErr := s.store.GetSystemSettings(ctx); sErr == nil {
			entryPath = settings.AdminEntryPath
		}
	}

	return AuthMeResult{
		User:             user,
		TOTPEnabled:      totpEnabled,
		DefaultWorkspace: workspaces[0],
		CurrentSessionID: actor.SessionID,
		AdminEntryPath:   entryPath,
	}, nil
}

// ListSessions lists active non-revoked sessions owned by the current actor.
func (s *Service) ListSessions(ctx context.Context, actor Actor) ([]SessionView, error) {
	sessions, err := s.store.ListActiveUserSessions(ctx, actor.UserID, s.clock.Now().UTC())
	if err != nil {
		return nil, fmt.Errorf("list active sessions: %w", err)
	}
	if len(sessions) == 0 {
		return nil, nil
	}
	views := make([]SessionView, 0, len(sessions))
	for _, sess := range sessions {
		views = append(views, SessionView{
			Session: sess,
			Current: sess.ID == actor.SessionID,
		})
	}
	return views, nil
}

// RevokeSession revokes one of the actor's own sessions immediately.
func (s *Service) RevokeSession(ctx context.Context, actor Actor, sessionID id.SessionID, meta RequestMeta) error {
	now := s.clock.Now().UTC()
	return s.store.InTx(ctx, func(tx Tx) error {
		revoked, err := tx.RevokeUserSession(ctx, sessionID, actor.UserID, now)
		if err != nil {
			return fmt.Errorf("revoke session: %w", err)
		}
		if !revoked {
			return apperr.NotFound("SESSION_NOT_FOUND", "Session was not found or is already revoked.")
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "auth.session.revoked",
			TargetType: "session",
			TargetID:   sessionID.String(),
			Result:     AuditResultSuccess,
			IPAddr:     meta.IPAddr,
			Details: map[string]any{
				"selfSession": sessionID == actor.SessionID,
			},
		})
	})
}

func (s *Service) issueSession(
	ctx context.Context,
	user User,
	totpEnabled bool,
	meta RequestMeta,
	auditAction string,
	auditDetails map[string]any,
) (SessionResult, error) {
	rawToken, err := crypto.RandomToken(sessionTokenBytes)
	if err != nil {
		return SessionResult{}, fmt.Errorf("generate session token: %w", err)
	}

	now := s.clock.Now().UTC()
	var res SessionResult

	err = s.store.InTx(ctx, func(tx Tx) error {
		workspaces, txErr := tx.ListWorkspacesForUser(ctx, user.ID)
		if txErr != nil {
			return fmt.Errorf("list user workspaces: %w", txErr)
		}
		var defaultWSID id.WorkspaceID
		if len(workspaces) > 0 {
			defaultWSID = workspaces[0].ID
		}

		sess, txErr := tx.CreateUserSession(ctx, Session{
			ID:         id.NewSession(),
			UserID:     user.ID,
			TokenHash:  crypto.HashToken(rawToken),
			UserAgent:  meta.UserAgent,
			IPAddr:     meta.IPAddr,
			ExpiresAt:  now.Add(s.cfg.SessionTTL),
			LastSeenAt: now,
		})
		if txErr != nil {
			return fmt.Errorf("create session: %w", txErr)
		}

		if txErr = s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: defaultWSID,
			ActorID:     user.ID,
			Action:      auditAction,
			TargetType:  "session",
			TargetID:    sess.ID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details:     auditDetails,
		}); txErr != nil {
			return txErr
		}

		res = SessionResult{
			User:               user,
			TOTPEnabled:        totpEnabled,
			DefaultWorkspaceID: defaultWSID,
			Session:            sess,
			RawSessionToken:    rawToken,
		}
		return nil
	})
	if err != nil {
		return SessionResult{}, err
	}
	return res, nil
}

func (s *Service) isTOTPEnabled(ctx context.Context, tx Tx, userID id.UserID) (bool, error) {
	cfg, err := tx.GetUserTOTP(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("load totp config: %w", err)
	}
	return cfg.Enabled, nil
}

func rateLimitedError(retryAfter time.Duration) *apperr.Error {
	err := apperr.TooManyRequests("RATE_LIMITED", "Too many failed authentication attempts. Please try again shortly.")
	err.Details = map[string]any{
		"retryAfterSeconds": int(retryAfter.Seconds()) + 1,
	}
	return err
}
