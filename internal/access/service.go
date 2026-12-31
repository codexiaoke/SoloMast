package access

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/redact"
)

const (
	defaultSessionTTL   = 7 * 24 * time.Hour
	defaultChallengeTTL = 5 * time.Minute
	defaultTOTPIssuer   = "SoloMast"
	sessionTouchWindow  = time.Minute
)

// Config configures the access domain service.
type Config struct {
	Cipher         *crypto.EnvelopeCipher
	Clock          clock.Clock
	SessionTTL     time.Duration
	ChallengeTTL   time.Duration
	TOTPIssuer     string
	AdminEntryPath string
	RateLimit      RateLimitConfig
}

// Service orchestrates authentication, TOTP, sessions, workspace authorization,
// and redacted security audit logging.
type Service struct {
	store        Store
	cipher       *crypto.EnvelopeCipher
	clock        clock.Clock
	limiter      *LoginRateLimiter
	cfg          Config
	securityHook SecurityAlertHook
	// dummyPasswordHash keeps failed-login verification work constant even when
	// the requested username does not exist, reducing timing-based user enumeration.
	dummyPasswordHash string
}

// SetSecurityAlertHook registers a best-effort callback for security alerts (lockouts, password/TOTP changes).
func (s *Service) SetSecurityAlertHook(fn SecurityAlertHook) {
	s.securityHook = fn
}

func (s *Service) emitSecurityAlert(ctx context.Context, alert SecurityAlert) {
	if s.securityHook == nil {
		return
	}
	if alert.WorkspaceID.IsZero() {
		if settings, err := s.store.GetSystemSettings(ctx); err == nil && !settings.DefaultWorkspaceID.IsZero() {
			alert.WorkspaceID = settings.DefaultWorkspaceID
		}
	}
	if alert.WorkspaceID.IsZero() {
		return
	}
	s.securityHook(ctx, alert)
}

// New constructs an access Service with explicit dependencies and defaults.
func New(store Store, cfg Config) (*Service, error) {
	if store == nil {
		return nil, errors.New("access store is required")
	}
	if cfg.Cipher == nil {
		return nil, errors.New("envelope cipher is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real()
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = defaultSessionTTL
	}
	if cfg.ChallengeTTL <= 0 {
		cfg.ChallengeTTL = defaultChallengeTTL
	}
	if cfg.TOTPIssuer == "" {
		cfg.TOTPIssuer = defaultTOTPIssuer
	}

	dummyHash, err := crypto.HashPassword("solomast-dummy-timing-guard-value")
	if err != nil {
		return nil, fmt.Errorf("init dummy password hash: %w", err)
	}

	return &Service{
		store:             store,
		cipher:            cfg.Cipher,
		clock:             cfg.Clock,
		limiter:           NewLoginRateLimiter(cfg.RateLimit),
		cfg:               cfg,
		dummyPasswordHash: dummyHash,
	}, nil
}

// VerifyAdminEntry reports whether candidate matches the configured secure admin
// entry path in constant time. Before bootstrap completes, it returns false.
func (s *Service) VerifyAdminEntry(ctx context.Context, candidate string) (bool, error) {
	if candidate == "" {
		return false, nil
	}
	settings, err := s.store.GetSystemSettings(ctx)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("load system settings: %w", err)
	}
	if settings.AdminEntryPath == "" {
		return false, nil
	}
	matched := subtle.ConstantTimeCompare([]byte(candidate), []byte(settings.AdminEntryPath)) == 1
	return matched, nil
}

// ListWorkspaces returns all workspaces the authenticated actor belongs to.
func (s *Service) ListWorkspaces(ctx context.Context, actor Actor) ([]Workspace, error) {
	items, err := s.store.ListWorkspacesForUser(ctx, actor.UserID)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	return items, nil
}

// CheckWorkspaceAccess verifies that actorID is an active member of workspaceID
// and returns the membership record. Non-members receive a 403 Forbidden error.
func (s *Service) CheckWorkspaceAccess(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) (WorkspaceMember, error) {
	member, err := s.store.GetWorkspaceMember(ctx, workspaceID, actorID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return WorkspaceMember{}, apperr.Forbidden("WORKSPACE_ACCESS_DENIED", "You do not have access to this workspace.")
		}
		return WorkspaceMember{}, fmt.Errorf("check workspace membership: %w", err)
	}
	return member, nil
}

// CanReadWorkspace checks whether actorID holds read permission in workspaceID.
func (s *Service) CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	_, err := s.CheckWorkspaceAccess(ctx, actorID, workspaceID)
	return err
}

// CanWriteWorkspace checks whether actorID holds write permission in workspaceID.
func (s *Service) CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	_, err := s.CheckWorkspaceAccess(ctx, actorID, workspaceID)
	return err
}

// RecordAudit writes a redacted audit entry using the default store connection.
func (s *Service) RecordAudit(ctx context.Context, entry AuditEntry) error {
	return s.recordAuditTx(ctx, s.store, entry)
}

func (s *Service) recordAuditTx(ctx context.Context, tx Tx, entry AuditEntry) error {
	if entry.ID.IsZero() {
		entry.ID = id.NewAudit()
	}
	entry.Details = sanitizeAuditDetails(entry.Details)
	if err := tx.InsertAuditLog(ctx, entry); err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

// sanitizeAuditDetails strips sensitive keys recursively before persisting audit JSON
// so credentials, tokens, or TOTP seeds can never reach audit_logs.
func sanitizeAuditDetails(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if redact.IsSensitiveKey(k) {
			out[k] = "[REDACTED]"
			continue
		}
		if nested, ok := v.(map[string]any); ok {
			out[k] = sanitizeAuditDetails(nested)
			continue
		}
		out[k] = v
	}
	return out
}
