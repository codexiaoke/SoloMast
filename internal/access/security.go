package access

import (
	"context"
	"fmt"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
)

const (
	defaultAuditLimit = 40
	maxAuditLimit     = 100
	maxAuditOffset    = 1_000_000
)

// ChangePasswordInput carries credentials for changing the signed-in user's password.
type ChangePasswordInput struct {
	CurrentPassword    string
	NewPassword        string
	RevokeOtherSession bool
	Meta               RequestMeta
}

// ChangePasswordResult reports how many other active sessions were revoked.
type ChangePasswordResult struct {
	RevokedOtherSessions int64
}

// ChangePassword verifies the current password, updates the Argon2id hash, optionally
// revokes all other sessions, writes an audit record, and emits a security alert.
func (s *Service) ChangePassword(ctx context.Context, actor Actor, in ChangePasswordInput) (ChangePasswordResult, error) {
	if actor.UserID.IsZero() {
		return ChangePasswordResult{}, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if in.CurrentPassword == "" {
		return ChangePasswordResult{}, apperr.InvalidArgument("INVALID_PASSWORD", "Current password is required.")
	}
	if len(in.NewPassword) < minPasswordLen || len(in.NewPassword) > maxPasswordLen {
		return ChangePasswordResult{}, apperr.InvalidArgument("INVALID_PASSWORD", "New password must be between 8 and 128 characters.")
	}
	if in.CurrentPassword == in.NewPassword {
		return ChangePasswordResult{}, apperr.InvalidArgument("PASSWORD_UNCHANGED", "New password must differ from current password.")
	}

	user, err := s.store.GetUserByID(ctx, actor.UserID)
	if err != nil {
		return ChangePasswordResult{}, fmt.Errorf("load user for password change: %w", err)
	}
	matched, err := crypto.VerifyPassword(in.CurrentPassword, user.PasswordHash)
	if err != nil {
		return ChangePasswordResult{}, fmt.Errorf("verify current password: %w", err)
	}
	if !matched {
		_ = s.RecordAudit(ctx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "auth.password.change",
			TargetType: "user",
			TargetID:   actor.UserID.String(),
			Result:     AuditResultFailed,
			IPAddr:     in.Meta.IPAddr,
			Details:    map[string]any{"reason": "invalid_current_password"},
		})
		return ChangePasswordResult{}, apperr.Unauthenticated("INVALID_CREDENTIALS", "Current password is incorrect.")
	}

	// Hash outside the DB transaction so Argon2id CPU work never holds row locks.
	newHash, err := crypto.HashPassword(in.NewPassword)
	if err != nil {
		return ChangePasswordResult{}, fmt.Errorf("hash new password: %w", err)
	}

	now := s.clock.Now().UTC()
	var revoked int64
	err = s.store.InTx(ctx, func(tx Tx) error {
		ok, txErr := tx.UpdateUserPassword(ctx, actor.UserID, newHash)
		if txErr != nil {
			return fmt.Errorf("update user password: %w", txErr)
		}
		if !ok {
			return apperr.Forbidden("ACCOUNT_DISABLED", "This account is disabled.")
		}
		if in.RevokeOtherSession {
			n, rErr := tx.RevokeOtherUserSessions(ctx, actor.UserID, actor.SessionID, now)
			if rErr != nil {
				return fmt.Errorf("revoke other sessions: %w", rErr)
			}
			revoked = n
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "auth.password.changed",
			TargetType: "user",
			TargetID:   actor.UserID.String(),
			Result:     AuditResultSuccess,
			IPAddr:     in.Meta.IPAddr,
			Details: map[string]any{
				"revokedOtherSessions": revoked,
			},
		})
	})
	if err != nil {
		return ChangePasswordResult{}, err
	}

	s.emitSecurityAlert(ctx, SecurityAlert{
		ActorID:   actor.UserID,
		EventType: "security.password_changed",
		Severity:  "warn",
		Title:     fmt.Sprintf("账号 %s 已修改登录密码", user.Username),
		Body:      fmt.Sprintf("来源 IP: %s · 已同时下线 %d 个其他登录会话。", fallbackIP(in.Meta.IPAddr), revoked),
	})

	return ChangePasswordResult{RevokedOtherSessions: revoked}, nil
}

// ListAuditLogs queries workspace security audit logs (plus panel-wide auth events for super admins).
func (s *Service) ListAuditLogs(ctx context.Context, actor Actor, filter ListAuditLogsFilter) (AuditLogPage, error) {
	if filter.WorkspaceID.IsZero() {
		return AuditLogPage{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.CanReadWorkspace(ctx, actor.UserID, filter.WorkspaceID); err != nil {
		return AuditLogPage{}, err
	}
	if filter.Result != nil {
		switch *filter.Result {
		case AuditResultSuccess, AuditResultDenied, AuditResultFailed:
		default:
			return AuditLogPage{}, apperr.InvalidArgument("INVALID_RESULT", "Unsupported audit result filter.")
		}
	}
	if filter.Limit <= 0 {
		filter.Limit = defaultAuditLimit
	}
	if filter.Limit > maxAuditLimit {
		filter.Limit = maxAuditLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Offset > maxAuditOffset {
		filter.Offset = maxAuditOffset
	}
	filter.ActorID = actor.UserID
	filter.IncludeGlobalAuth = actor.Role == RoleSuperAdmin
	filter.ActionPrefix = strings.TrimSpace(filter.ActionPrefix)
	filter.Query = strings.TrimSpace(filter.Query)

	items, total, err := s.store.ListAuditLogs(ctx, filter)
	if err != nil {
		return AuditLogPage{}, fmt.Errorf("list audit logs: %w", err)
	}
	return AuditLogPage{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}, nil
}

func fallbackIP(ip string) string {
	if strings.TrimSpace(ip) == "" {
		return "未知"
	}
	return ip
}
