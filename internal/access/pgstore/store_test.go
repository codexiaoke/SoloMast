package pgstore_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"solomast/internal/access"
	"solomast/internal/access/pgstore"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func TestConcurrentBootstrapSucceedsExactlyOnce(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	store := pgstore.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("pg-integration-master-key-solomast-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}
	svc, err := access.New(store, access.Config{
		Cipher: cipher,
		Clock:  clock.Real(),
	})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}

	const workers = 6
	var (
		wg        sync.WaitGroup
		succeeded atomic.Int32
		conflicts atomic.Int32
		otherErr  atomic.Int32
		start     = make(chan struct{})
	)

	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			_, bErr := svc.Bootstrap(t.Context(), access.BootstrapInput{
				Username: "admin",
				Password: "concurrent-bootstrap-pass-2026!",
				Meta:     access.RequestMeta{IPAddr: "127.0.0.1", UserAgent: "concurrency-test"},
			})
			if bErr == nil {
				succeeded.Add(1)
				return
			}
			if appErr, ok := apperr.As(bErr); ok && appErr.Code == "ALREADY_BOOTSTRAPPED" {
				conflicts.Add(1)
				return
			}
			t.Errorf("worker %d unexpected error: %v", idx, bErr)
			otherErr.Add(1)
		}(i)
	}

	close(start)
	wg.Wait()

	if succeeded.Load() != 1 || conflicts.Load() != workers-1 || otherErr.Load() != 0 {
		t.Fatalf("bootstrap race outcome: succeeded=%d conflicts=%d otherErr=%d, want 1/%d/0",
			succeeded.Load(), conflicts.Load(), otherErr.Load(), workers-1)
	}

	var userCount, wsCount, settingsCount int
	if err := pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM access.users`).Scan(&userCount); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if err := pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM access.workspaces`).Scan(&wsCount); err != nil {
		t.Fatalf("count workspaces: %v", err)
	}
	if err := pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM access.system_settings`).Scan(&settingsCount); err != nil {
		t.Fatalf("count system_settings: %v", err)
	}
	if userCount != 1 || wsCount != 1 || settingsCount != 1 {
		t.Fatalf("unexpected row counts users=%d workspaces=%d settings=%d, want 1/1/1", userCount, wsCount, settingsCount)
	}
}

func TestPGStoreSessionsMembershipAndTOTP(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	store := pgstore.New(pool)
	fixedNow := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	clk := &mutableTestClock{now: fixedNow}

	cipher, err := crypto.DeriveEnvelopeCipher("pg-integration-master-key-solomast-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}
	svc, err := access.New(store, access.Config{
		Cipher:     cipher,
		Clock:      clk,
		SessionTTL: 2 * time.Hour,
	})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}

	ctx := t.Context()
	password := "pg-integration-password-2026!"
	boot, err := svc.Bootstrap(ctx, access.BootstrapInput{
		Username: "pgadmin",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "10.0.0.9", UserAgent: "pg-test"},
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	// Verify workspace membership check allows member and denies outsiders/foreign workspaces.
	member, err := svc.CheckWorkspaceAccess(ctx, boot.User.ID, boot.DefaultWorkspace.ID)
	if err != nil {
		t.Fatalf("CheckWorkspaceAccess member: %v", err)
	}
	if member.Role != access.WorkspaceRoleOwner {
		t.Fatalf("got member role %q, want owner", member.Role)
	}
	if _, err := svc.CheckWorkspaceAccess(ctx, boot.User.ID, id.NewWorkspace()); err == nil {
		t.Fatalf("expected foreign workspace access check to fail")
	}

	// Verify session lookup, listing, and immediate revocation on PG 17.
	actor, err := svc.AuthenticateSession(ctx, boot.RawSessionToken)
	if err != nil {
		t.Fatalf("AuthenticateSession: %v", err)
	}

	login2, err := svc.Login(ctx, access.LoginInput{
		Username: "pgadmin",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "10.0.0.10", UserAgent: "pg-test-2"},
	})
	if err != nil {
		t.Fatalf("Login #2: %v", err)
	}
	sessions, err := svc.ListSessions(ctx, actor)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d active sessions, want 2", len(sessions))
	}

	if err := svc.RevokeSession(ctx, actor, login2.Session.ID, access.RequestMeta{IPAddr: "10.0.0.9"}); err != nil {
		t.Fatalf("RevokeSession: %v", err)
	}
	if _, err := svc.AuthenticateSession(ctx, login2.RawSessionToken); err == nil {
		t.Fatalf("expected revoked session to fail immediately")
	}

	// Verify TOTP setup, confirmation, encrypted persistence, and two-step login on PG 17.
	setup, err := svc.SetupTOTP(ctx, actor, access.RequestMeta{IPAddr: "10.0.0.9"})
	if err != nil {
		t.Fatalf("SetupTOTP: %v", err)
	}

	var storedCiphertext string
	if err := pool.QueryRow(ctx, `SELECT secret_ciphertext FROM access.user_totp WHERE user_id = $1`, boot.User.ID.String()).Scan(&storedCiphertext); err != nil {
		t.Fatalf("select secret_ciphertext: %v", err)
	}
	if storedCiphertext == setup.Secret {
		t.Fatalf("TOTP secret must be encrypted at rest")
	}

	code1, err := totp.GenerateCodeCustom(setup.Secret, clk.Now(), totp.ValidateOpts{
		Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatalf("GenerateCodeCustom #1: %v", err)
	}
	if _, err := svc.ConfirmTOTP(ctx, actor, code1, access.RequestMeta{IPAddr: "10.0.0.9"}); err != nil {
		t.Fatalf("ConfirmTOTP: %v", err)
	}

	challengeRes, err := svc.Login(ctx, access.LoginInput{
		Username: "pgadmin",
		Password: password,
		Meta:     access.RequestMeta{IPAddr: "10.0.0.9"},
	})
	if err != nil || challengeRes.Status != access.LoginStatusTOTPRequired {
		t.Fatalf("Login with TOTP = (%+v, %v), want totp_required", challengeRes, err)
	}

	clk.Advance(30 * time.Second)
	code2, err := totp.GenerateCodeCustom(setup.Secret, clk.Now(), totp.ValidateOpts{
		Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatalf("GenerateCodeCustom #2: %v", err)
	}
	totpSession, err := svc.VerifyLoginTOTP(ctx, access.VerifyTOTPInput{
		ChallengeToken: challengeRes.TOTPChallengeToken,
		Code:           code2,
		Meta:           access.RequestMeta{IPAddr: "10.0.0.9"},
	})
	if err != nil {
		t.Fatalf("VerifyLoginTOTP: %v", err)
	}

	// Verify expiration rejects session once past SessionTTL.
	clk.Advance(3 * time.Hour)
	if _, err := svc.AuthenticateSession(ctx, totpSession.RawSessionToken); err == nil {
		t.Fatalf("expected expired PG session to be rejected")
	}

	// Verify audit logs were written.
	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM access.audit_logs`).Scan(&auditCount); err != nil {
		t.Fatalf("count audit_logs: %v", err)
	}
	if auditCount < 5 {
		t.Fatalf("expected >= 5 audit log rows, got %d", auditCount)
	}
}

type mutableTestClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *mutableTestClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *mutableTestClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}
