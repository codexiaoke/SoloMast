package httpapi

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"solomast/internal/access"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
)

const (
	// SessionCookieName is the HttpOnly cookie carrying the raw session token.
	SessionCookieName = "solomast_session"
	// AdminEntryCookieName is the HttpOnly cookie proving the caller visited the secure entry path.
	AdminEntryCookieName = "solomast_entry"
	// AdminEntryHeaderName allows API/CLI clients to supply the secure entry segment explicitly.
	AdminEntryHeaderName = "X-SoloMast-Entry"
)

type (
	ctxKeyActor        struct{}
	ctxKeyRequestMeta  struct{}
	ctxKeyCookieWriter struct{}
)

type cookieResponder struct {
	w      http.ResponseWriter
	secure bool
}

func (c cookieResponder) setSession(rawToken string, expiresAt time.Time) {
	//nolint:gosec // G124: Secure is enforced on HTTPS and via SOLOMAST_COOKIE_SECURE; dynamic flag preserves localhost HTTP dev.
	http.SetCookie(c.w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (c cookieResponder) clearSession() {
	//nolint:gosec // G124: Secure is enforced on HTTPS and via SOLOMAST_COOKIE_SECURE; dynamic flag preserves localhost HTTP dev.
	http.SetCookie(c.w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func actorFromContext(ctx context.Context) (access.Actor, bool) {
	actor, ok := ctx.Value(ctxKeyActor{}).(access.Actor)
	return actor, ok
}

func requestMetaFromContext(ctx context.Context) access.RequestMeta {
	meta, ok := ctx.Value(ctxKeyRequestMeta{}).(access.RequestMeta)
	if !ok {
		return access.RequestMeta{}
	}
	return meta
}

func setSessionCookie(ctx context.Context, rawToken string, expiresAt time.Time) {
	if responder, ok := ctx.Value(ctxKeyCookieWriter{}).(cookieResponder); ok {
		responder.setSession(rawToken, expiresAt)
	}
}

func clearSessionCookie(ctx context.Context) {
	if responder, ok := ctx.Value(ctxKeyCookieWriter{}).(cookieResponder); ok {
		responder.clearSession()
	}
}

// isPublicOperation defines the explicit allowlist of unauthenticated OpenAPI
// operations. Every other operation is default-deny and requires a valid session.
func isPublicOperation(operationID string) bool {
	switch operationID {
	case "GetHealth", "GetBootstrapStatus", "BootstrapAdmin", "LoginWithPassword", "VerifyLoginTotp":
		return true
	case "GetPublicGitRepository", "ListPublicGitBranches", "ListPublicGitTags",
		"GetPublicGitTree", "GetPublicGitBlob", "ListPublicGitCommits", "GetPublicGitCommit",
		"ComparePublicGitRefs", "SearchPublicGitCode", "GetPublicGitBlame", "GetPublicGitInsights", "GetPublicGitArchive",
		"ListPublicGitPullRequests", "GetPublicGitPullRequest", "GetPublicGitPullRequestDiff",
		"ListPublicGitPRThreads", "ListPublicGitPRReviews", "ListPublicGitReleases", "GetPublicGitRelease", "DownloadPublicGitAttachment":
		return true
	case "GetPublicFeedbackPortal", "SubmitPublicFeedback", "TrackPublicFeedback", "UpvotePublicFeedback":
		return true
	case "IngestErrorEvent", "IngestTelemetryEvent", "IngestLogsBatch", "GetInvitationPreview", "AcceptWorkspaceInvitation",
		"GetPublicDistributionPortal", "CheckPublicDistributionUpdate":
		return true
	default:
		return false
	}
}

func requiresAdminEntryCheck(operationID string) bool {
	return operationID == "LoginWithPassword" || operationID == "VerifyLoginTotp"
}

type authMiddlewareConfig struct {
	setupEntry        string
	access            *access.Service
	cookieSecure      bool
	requireAdminEntry bool
	trustProxyHeaders bool
}

func strictAuthMiddleware(cfg authMiddlewareConfig) generated.StrictMiddlewareFunc {
	return func(next generated.StrictHandlerFunc, operationID string) generated.StrictHandlerFunc {
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			meta := access.RequestMeta{
				IPAddr:    extractClientIP(r, cfg.trustProxyHeaders),
				UserAgent: truncateUserAgent(r.UserAgent()),
			}
			ctx = context.WithValue(ctx, ctxKeyRequestMeta{}, meta)
			ctx = context.WithValue(ctx, ctxKeyCookieWriter{}, cookieResponder{
				w:      w,
				secure: isSecureRequest(r, cfg.cookieSecure, cfg.trustProxyHeaders),
			})

			// A publicly reachable fresh installation must not grant ownership to the first visitor.
			if operationID == "BootstrapAdmin" && cfg.setupEntry != "" {
				if r.TLS == nil || subtle.ConstantTimeCompare([]byte(extractAdminEntryCandidate(r)), []byte(cfg.setupEntry)) != 1 {
					return nil, apperr.Forbidden("SETUP_ENTRY_REQUIRED", "Open the setup link shown by the installer.")
				}
			}
			if cfg.requireAdminEntry && cfg.access != nil && requiresAdminEntryCheck(operationID) {
				candidate := extractAdminEntryCandidate(r)
				ok, err := cfg.access.VerifyAdminEntry(ctx, candidate)
				if err != nil {
					return nil, err
				}
				if !ok {
					// Return 404 rather than 403 so internet scanners cannot confirm
					// login endpoints without first possessing the secret entry path.
					return nil, apperr.NotFound("NOT_FOUND", "Resource not found.")
				}
			}

			// Runtime delivery requires its own bearer, including for logged-in administrators.
			if operationID == "EnrollVirtualNetwork" {
				ctx = context.WithValue(ctx, meshBearer{}, r.Header.Get("Authorization"))
			} else if operationID == "ReadRuntimeConfig" {
				ctx = context.WithValue(ctx, configBearer{}, r.Header.Get("Authorization"))
			} else if !isPublicOperation(operationID) {
				if cfg.access == nil {
					return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
				}
				cookie, err := r.Cookie(SessionCookieName)
				if err != nil || strings.TrimSpace(cookie.Value) == "" {
					return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
				}
				actor, err := cfg.access.AuthenticateSession(ctx, cookie.Value)
				if err != nil {
					return nil, err
				}
				ctx = context.WithValue(ctx, ctxKeyActor{}, actor)
			} else if operationID == "AcceptWorkspaceInvitation" && cfg.access != nil {
				// Optional session resolution lets signed-in users accept an invite directly
				// into their existing account without creating a duplicate login.
				if cookie, err := r.Cookie(SessionCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
					if actor, aErr := cfg.access.AuthenticateSession(ctx, cookie.Value); aErr == nil {
						ctx = context.WithValue(ctx, ctxKeyActor{}, actor)
					}
				}
			}

			return next(ctx, w, r, request)
		}
	}
}

func requireSessionHTTP(accessSvc *access.Service, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if accessSvc == nil {
				writeError(w, r, logger, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required."))
				return
			}
			cookie, err := r.Cookie(SessionCookieName)
			if err != nil || strings.TrimSpace(cookie.Value) == "" {
				writeError(w, r, logger, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required."))
				return
			}
			actor, err := accessSvc.AuthenticateSession(r.Context(), cookie.Value)
			if err != nil {
				writeError(w, r, logger, err)
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeyActor{}, actor)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// handleAdminEntry verifies the secret panel entry segment and issues an
// HttpOnly entry cookie without granting authentication on its own.
func handleAdminEntry(cfg authMiddlewareConfig, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cfg.access == nil {
			writeError(w, r, logger, apperr.NotFound("NOT_FOUND", "Resource not found."))
			return
		}
		candidate := chi.URLParam(r, "entryPath")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		var ok bool
		var err error
		if cfg.setupEntry != "" && subtle.ConstantTimeCompare([]byte(candidate), []byte(cfg.setupEntry)) == 1 {
			// The installer link grants only initial setup and expires once the owner exists.
			status, statusErr := cfg.access.GetBootstrapStatus(r.Context())
			ok, err = r.TLS != nil && !status.Bootstrapped, statusErr
		} else {
			ok, err = cfg.access.VerifyAdminEntry(r.Context(), candidate)
		}
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		if !ok {
			writeError(w, r, logger, apperr.NotFound("NOT_FOUND", "Resource not found."))
			return
		}

		//nolint:gosec // G124: Secure is enforced on HTTPS and via SOLOMAST_COOKIE_SECURE; dynamic flag preserves localhost HTTP dev.
		http.SetCookie(w, &http.Cookie{
			Name:     AdminEntryCookieName,
			Value:    candidate,
			Path:     "/",
			HttpOnly: true,
			Secure:   isSecureRequest(r, cfg.cookieSecure, cfg.trustProxyHeaders),
			SameSite: http.SameSiteLaxMode,
		})
		if strings.Contains(r.Header.Get("Accept"), "application/json") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Redirect(w, r, "/", http.StatusFound)
	}
}

func extractAdminEntryCandidate(r *http.Request) string {
	if headerVal := strings.TrimSpace(r.Header.Get(AdminEntryHeaderName)); headerVal != "" {
		return headerVal
	}
	if cookie, err := r.Cookie(AdminEntryCookieName); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

func extractClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			if first, _, ok := strings.Cut(xff, ","); ok {
				if ip := strings.TrimSpace(first); ip != "" {
					return ip
				}
			} else {
				return xff
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func isSecureRequest(r *http.Request, forceSecure, trustProxy bool) bool {
	if forceSecure || r.TLS != nil {
		return true
	}
	if trustProxy && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	return false
}

func truncateUserAgent(ua string) string {
	const maxLen = 256
	if len(ua) > maxLen {
		return ua[:maxLen]
	}
	return ua
}
