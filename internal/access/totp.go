package access

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	totpPeriodSeconds    = 30
	totpSkewSteps        = 1
	recoveryCodeCount    = 8
	recoveryCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
)

// TOTPSetupResult returns the one-time secret and otpauth URI for authenticator enrollment.
type TOTPSetupResult struct {
	Secret      string
	OtpauthURI  string
	Issuer      string
	AccountName string
}

// TOTPConfirmResult returns confirmation metadata and one-time recovery codes.
type TOTPConfirmResult struct {
	Enabled       bool
	ConfirmedAt   time.Time
	RecoveryCodes []string
}

// DisableTOTPInput holds re-verification credentials required to disable TOTP.
type DisableTOTPInput struct {
	Password string
	Code     string
	Meta     RequestMeta
}

// SetupTOTP creates or replaces a pending (unconfirmed) TOTP secret for the actor.
// Already-enabled TOTP configurations cannot be overwritten until explicitly disabled.
func (s *Service) SetupTOTP(ctx context.Context, actor Actor, meta RequestMeta) (TOTPSetupResult, error) {
	user, err := s.store.GetUserByID(ctx, actor.UserID)
	if err != nil {
		return TOTPSetupResult{}, fmt.Errorf("load user for totp setup: %w", err)
	}

	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      s.cfg.TOTPIssuer,
		AccountName: user.Username,
		Period:      totpPeriodSeconds,
		SecretSize:  20,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return TOTPSetupResult{}, fmt.Errorf("generate totp key: %w", err)
	}

	ciphertext, err := s.cipher.Encrypt(key.Secret(), totpAAD(user.ID))
	if err != nil {
		return TOTPSetupResult{}, fmt.Errorf("encrypt totp secret: %w", err)
	}

	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.UpsertPendingUserTOTP(ctx, user.ID, ciphertext); txErr != nil {
			if errors.Is(txErr, ErrTOTPAlreadyEnabled) {
				return apperr.Conflict("TOTP_ALREADY_ENABLED", "TOTP authentication is already enabled.")
			}
			return fmt.Errorf("upsert pending totp: %w", txErr)
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			ActorID:    user.ID,
			Action:     "auth.totp.setup",
			TargetType: "user",
			TargetID:   user.ID.String(),
			Result:     AuditResultSuccess,
			IPAddr:     meta.IPAddr,
		})
	})
	if err != nil {
		return TOTPSetupResult{}, err
	}

	return TOTPSetupResult{
		Secret:      key.Secret(),
		OtpauthURI:  key.URL(),
		Issuer:      s.cfg.TOTPIssuer,
		AccountName: user.Username,
	}, nil
}

// ConfirmTOTP verifies a 6-digit code against the actor's pending secret, enables
// TOTP, and returns a fresh batch of one-time recovery codes.
func (s *Service) ConfirmTOTP(ctx context.Context, actor Actor, code string, meta RequestMeta) (TOTPConfirmResult, error) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return TOTPConfirmResult{}, apperr.InvalidArgument("INVALID_TOTP_CODE", "TOTP verification code must be 6 digits.")
	}

	cfg, err := s.store.GetUserTOTP(ctx, actor.UserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return TOTPConfirmResult{}, apperr.Conflict("TOTP_NOT_PENDING", "No pending TOTP enrollment exists.")
		}
		return TOTPConfirmResult{}, fmt.Errorf("load pending totp: %w", err)
	}
	if cfg.Enabled {
		return TOTPConfirmResult{}, apperr.Conflict("TOTP_ALREADY_ENABLED", "TOTP authentication is already enabled.")
	}

	secret, err := s.cipher.Decrypt(cfg.SecretCiphertext, totpAAD(actor.UserID))
	if err != nil {
		return TOTPConfirmResult{}, fmt.Errorf("decrypt pending totp secret: %w", err)
	}

	now := s.clock.Now().UTC()
	step, ok := validateTOTPWithStep(code, secret, now)
	if !ok {
		_ = s.RecordAudit(ctx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "auth.totp.confirm",
			TargetType: "user",
			TargetID:   actor.UserID.String(),
			Result:     AuditResultFailed,
			IPAddr:     meta.IPAddr,
			Details:    map[string]any{"reason": "invalid_code"},
		})
		return TOTPConfirmResult{}, apperr.InvalidArgument("INVALID_TOTP_CODE", "Invalid TOTP verification code.")
	}

	plainCodes, hashedCodes, err := generateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		return TOTPConfirmResult{}, fmt.Errorf("generate recovery codes: %w", err)
	}

	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.ConfirmUserTOTP(ctx, actor.UserID, hashedCodes, step, now); txErr != nil {
			if errors.Is(txErr, ErrTOTPNotPending) {
				return apperr.Conflict("TOTP_NOT_PENDING", "No pending TOTP enrollment exists.")
			}
			return fmt.Errorf("confirm totp: %w", txErr)
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "auth.totp.enabled",
			TargetType: "user",
			TargetID:   actor.UserID.String(),
			Result:     AuditResultSuccess,
			IPAddr:     meta.IPAddr,
		})
	})
	if err != nil {
		return TOTPConfirmResult{}, err
	}

	s.emitSecurityAlert(ctx, SecurityAlert{
		ActorID:   actor.UserID,
		EventType: "security.totp_enabled",
		Severity:  "info",
		Title:     fmt.Sprintf("账号 %s 已启用 TOTP 两步验证", actor.Username),
		Body:      fmt.Sprintf("来源 IP: %s · 后续登录将要求验证器动态码或恢复码。", fallbackIP(meta.IPAddr)),
	})

	return TOTPConfirmResult{
		Enabled:       true,
		ConfirmedAt:   now,
		RecoveryCodes: plainCodes,
	}, nil
}

// DisableTOTP removes TOTP authentication after re-verifying the actor's password
// (and optional TOTP/recovery code if supplied).
func (s *Service) DisableTOTP(ctx context.Context, actor Actor, in DisableTOTPInput) error {
	if in.Password == "" {
		return apperr.InvalidArgument("INVALID_PASSWORD", "Current password is required to disable TOTP.")
	}

	user, err := s.store.GetUserByID(ctx, actor.UserID)
	if err != nil {
		return fmt.Errorf("load user for totp disable: %w", err)
	}
	cfg, err := s.store.GetUserTOTP(ctx, actor.UserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("TOTP_NOT_ENABLED", "TOTP authentication is not enabled.")
		}
		return fmt.Errorf("load totp config: %w", err)
	}
	if !cfg.Enabled {
		return apperr.NotFound("TOTP_NOT_ENABLED", "TOTP authentication is not enabled.")
	}

	matched, err := crypto.VerifyPassword(in.Password, user.PasswordHash)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !matched {
		_ = s.RecordAudit(ctx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "auth.totp.disable",
			TargetType: "user",
			TargetID:   actor.UserID.String(),
			Result:     AuditResultFailed,
			IPAddr:     in.Meta.IPAddr,
			Details:    map[string]any{"reason": "invalid_password"},
		})
		return apperr.Unauthenticated("INVALID_CREDENTIALS", "Invalid password.")
	}

	if code := strings.TrimSpace(in.Code); code != "" {
		secret, decErr := s.cipher.Decrypt(cfg.SecretCiphertext, totpAAD(actor.UserID))
		if decErr != nil {
			return fmt.Errorf("decrypt totp secret: %w", decErr)
		}
		_, totpOK := validateTOTPWithStep(code, secret, s.clock.Now().UTC())
		_, recoveryOK := matchRecoveryCode(code, cfg.RecoveryCodesHash)
		if !totpOK && !recoveryOK {
			_ = s.RecordAudit(ctx, AuditEntry{
				ActorID:    actor.UserID,
				Action:     "auth.totp.disable",
				TargetType: "user",
				TargetID:   actor.UserID.String(),
				Result:     AuditResultFailed,
				IPAddr:     in.Meta.IPAddr,
				Details:    map[string]any{"reason": "invalid_totp_code"},
			})
			return apperr.Unauthenticated("INVALID_TOTP_CODE", "Invalid TOTP or recovery code.")
		}
	}

	if err := s.store.InTx(ctx, func(tx Tx) error {
		deleted, txErr := tx.DeleteUserTOTP(ctx, actor.UserID)
		if txErr != nil {
			return fmt.Errorf("delete totp config: %w", txErr)
		}
		if !deleted {
			return apperr.NotFound("TOTP_NOT_ENABLED", "TOTP authentication is not enabled.")
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "auth.totp.disabled",
			TargetType: "user",
			TargetID:   actor.UserID.String(),
			Result:     AuditResultSuccess,
			IPAddr:     in.Meta.IPAddr,
		})
	}); err != nil {
		return err
	}
	s.emitSecurityAlert(ctx, SecurityAlert{
		ActorID:   actor.UserID,
		EventType: "security.totp_disabled",
		Severity:  "warn",
		Title:     fmt.Sprintf("账号 %s 已关闭 TOTP 两步验证", actor.Username),
		Body:      fmt.Sprintf("来源 IP: %s · 如非本人操作请立即修改密码。", fallbackIP(in.Meta.IPAddr)),
	})
	return nil
}

// VerifyLoginTOTP completes a two-step login challenge using either a 6-digit
// TOTP code (with step replay protection) or a single-use recovery code.
func (s *Service) VerifyLoginTOTP(ctx context.Context, in VerifyTOTPInput) (SessionResult, error) {
	challengeToken := strings.TrimSpace(in.ChallengeToken)
	code := strings.TrimSpace(in.Code)
	if challengeToken == "" || code == "" {
		return SessionResult{}, apperr.InvalidArgument("INVALID_TOTP_REQUEST", "Challenge token and verification code are required.")
	}

	now := s.clock.Now().UTC()
	if allowed, retryAfter := s.limiter.Allow(now, in.Meta.IPAddr, ""); !allowed {
		return SessionResult{}, rateLimitedError(retryAfter)
	}

	tokenHash := crypto.HashToken(challengeToken)
	challenge, err := s.store.GetAuthChallengeByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			s.limiter.RecordFailure(now, in.Meta.IPAddr, "")
			return SessionResult{}, apperr.Unauthenticated("CHALLENGE_INVALID", "Login challenge is invalid or expired.")
		}
		return SessionResult{}, fmt.Errorf("load auth challenge: %w", err)
	}

	if challenge.Purpose != "totp_login" || challenge.ConsumedAt != nil || !now.Before(challenge.ExpiresAt) || challenge.Attempts >= maxChallengeAttempts {
		return SessionResult{}, apperr.Unauthenticated("CHALLENGE_EXPIRED", "Login challenge has expired or been exhausted.")
	}

	user, err := s.store.GetUserByID(ctx, challenge.UserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return SessionResult{}, apperr.Unauthenticated("CHALLENGE_INVALID", "Login challenge is invalid.")
		}
		return SessionResult{}, fmt.Errorf("load challenge user: %w", err)
	}
	if !user.IsActive {
		return SessionResult{}, apperr.Forbidden("ACCOUNT_DISABLED", "This account is disabled.")
	}

	cfg, err := s.store.GetUserTOTP(ctx, user.ID)
	if err != nil || !cfg.Enabled {
		return SessionResult{}, apperr.Unauthenticated("CHALLENGE_INVALID", "TOTP authentication is not active for this account.")
	}

	secret, err := s.cipher.Decrypt(cfg.SecretCiphertext, totpAAD(user.ID))
	if err != nil {
		return SessionResult{}, fmt.Errorf("decrypt totp secret: %w", err)
	}

	matchedStep, totpOK := validateTOTPWithStep(code, secret, now)
	if totpOK && cfg.LastUsedStep != nil && matchedStep <= *cfg.LastUsedStep {
		// Reject replayed codes within the same or earlier 30-second window per RFC 6238.
		totpOK = false
	}

	var remainingRecovery []string
	recoveryOK := false
	if !totpOK {
		remainingRecovery, recoveryOK = matchRecoveryCode(code, cfg.RecoveryCodesHash)
	}

	if !totpOK && !recoveryOK {
		_, _ = s.store.IncrementAuthChallengeAttempts(ctx, tokenHash)
		s.limiter.RecordFailure(now, in.Meta.IPAddr, strings.ToLower(user.Username))
		_ = s.RecordAudit(ctx, AuditEntry{
			ActorID:    user.ID,
			Action:     "auth.login.totp",
			TargetType: "user",
			TargetID:   user.ID.String(),
			Result:     AuditResultFailed,
			IPAddr:     in.Meta.IPAddr,
			Details:    map[string]any{"reason": "invalid_code"},
		})
		return SessionResult{}, apperr.Unauthenticated("INVALID_TOTP_CODE", "Invalid TOTP or recovery code.")
	}

	rawSessionToken, err := crypto.RandomToken(sessionTokenBytes)
	if err != nil {
		return SessionResult{}, fmt.Errorf("generate session token: %w", err)
	}

	method := "totp"
	if recoveryOK {
		method = "recovery_code"
	}

	var res SessionResult
	err = s.store.InTx(ctx, func(tx Tx) error {
		consumed, txErr := tx.ConsumeAuthChallenge(ctx, tokenHash, now)
		if txErr != nil {
			return fmt.Errorf("consume auth challenge: %w", txErr)
		}
		if !consumed {
			return apperr.Unauthenticated("CHALLENGE_EXPIRED", "Login challenge was already used or expired.")
		}

		if totpOK {
			advanced, stepErr := tx.UpdateUserTOTPLastUsedStep(ctx, user.ID, matchedStep)
			if stepErr != nil {
				return fmt.Errorf("advance totp step: %w", stepErr)
			}
			if !advanced {
				return apperr.Unauthenticated("INVALID_TOTP_CODE", "TOTP code has already been used.")
			}
		} else {
			if recErr := tx.UpdateUserTOTPRecoveryCodes(ctx, user.ID, remainingRecovery); recErr != nil {
				return fmt.Errorf("consume recovery code: %w", recErr)
			}
		}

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
			TokenHash:  crypto.HashToken(rawSessionToken),
			UserAgent:  in.Meta.UserAgent,
			IPAddr:     in.Meta.IPAddr,
			ExpiresAt:  now.Add(s.cfg.SessionTTL),
			LastSeenAt: now,
		})
		if txErr != nil {
			return fmt.Errorf("create totp session: %w", txErr)
		}

		if txErr = s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: defaultWSID,
			ActorID:     user.ID,
			Action:      "auth.login.totp",
			TargetType:  "session",
			TargetID:    sess.ID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      in.Meta.IPAddr,
			Details:     map[string]any{"method": method},
		}); txErr != nil {
			return txErr
		}

		res = SessionResult{
			User:               user,
			TOTPEnabled:        true,
			DefaultWorkspaceID: defaultWSID,
			Session:            sess,
			RawSessionToken:    rawSessionToken,
		}
		return nil
	})
	if err != nil {
		return SessionResult{}, err
	}

	s.limiter.Reset(in.Meta.IPAddr, strings.ToLower(user.Username))
	return res, nil
}

func totpAAD(userID id.UserID) string {
	return userID.String() + ":totp"
}

// validateTOTPWithStep checks code across [step-1, step, step+1] and returns the
// matched 30-second counter so callers can enforce single-use replay protection.
func validateTOTPWithStep(code, secret string, now time.Time) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	baseStep := now.Unix() / totpPeriodSeconds
	for delta := int64(-totpSkewSteps); delta <= totpSkewSteps; delta++ {
		step := baseStep + delta
		stepTime := time.Unix(step*totpPeriodSeconds, 0).UTC()
		expected, err := totp.GenerateCodeCustom(secret, stepTime, totp.ValidateOpts{
			Period:    totpPeriodSeconds,
			Digits:    otp.DigitsSix,
			Algorithm: otp.AlgorithmSHA1,
		})
		if err != nil {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func generateRecoveryCodes(count int) ([]string, []string, error) {
	plain := make([]string, 0, count)
	hashes := make([]string, 0, count)
	buf := make([]byte, 12)
	for range count {
		if _, err := rand.Read(buf); err != nil {
			return nil, nil, err
		}
		chars := make([]byte, 12)
		for i, b := range buf {
			chars[i] = recoveryCodeAlphabet[int(b)%len(recoveryCodeAlphabet)]
		}
		code := fmt.Sprintf("%s-%s-%s", chars[0:4], chars[4:8], chars[8:12])
		plain = append(plain, code)
		hashes = append(hashes, crypto.HashToken(normalizeRecoveryCode(code)))
	}
	return plain, hashes, nil
}

func normalizeRecoveryCode(raw string) string {
	cleaned := strings.ToUpper(strings.TrimSpace(raw))
	return strings.ReplaceAll(cleaned, "-", "")
}

func matchRecoveryCode(raw string, storedHashes []string) ([]string, bool) {
	normalized := normalizeRecoveryCode(raw)
	if len(normalized) < 8 || len(storedHashes) == 0 {
		return nil, false
	}
	candidateHash := crypto.HashToken(normalized)
	matchedIdx := -1
	for i, h := range storedHashes {
		if subtle.ConstantTimeCompare([]byte(candidateHash), []byte(h)) == 1 {
			matchedIdx = i
		}
	}
	if matchedIdx < 0 {
		return nil, false
	}
	remaining := make([]string, 0, len(storedHashes)-1)
	remaining = append(remaining, storedHashes[:matchedIdx]...)
	remaining = append(remaining, storedHashes[matchedIdx+1:]...)
	return remaining, true
}
