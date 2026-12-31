package httpapi

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"solomast/internal/access"
	"solomast/internal/agents"
	"solomast/internal/analytics"
	"solomast/internal/appstore"
	"solomast/internal/artifacts"
	"solomast/internal/backups"
	"solomast/internal/configs"
	"solomast/internal/connections"
	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/devices"
	"solomast/internal/errtrack"
	"solomast/internal/feedback"
	"solomast/internal/harness"
	"solomast/internal/httpapi/generated"
	"solomast/internal/ingress"
	"solomast/internal/logcenter"
	"solomast/internal/mcp"
	"solomast/internal/mesh"
	"solomast/internal/notify"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
	"solomast/internal/system"
	"solomast/internal/topology"
)

// Deps bundles explicit HTTP transport dependencies constructed in cmd/panel.
type Deps struct {
	Mesh              *mesh.Service
	Topology          *topology.Service
	Drift             *configs.DriftService
	Hosting           *ingress.Service
	Apps              *appstore.Service
	Configs           configs.Service
	Connections       *connections.Service
	Git               *delivery.Service
	GitWebhooks       *delivery.WebhookService
	GitMirrors        *delivery.MirrorService
	GitImports        *delivery.ImportService
	GitHost           *gitlocal.Client
	SetupEntry        string
	Devices           *devices.Service
	Feedback          *feedback.Service
	Notify            *notify.Service
	ErrTrack          *errtrack.Service
	Artifacts         *artifacts.Service
	Analytics         *analytics.Service
	LogCenter         *logcenter.Service
	Backups           *backups.Service
	Web               fs.FS
	Version           string
	Logger            *slog.Logger
	DB                DatabasePinger
	Clock             clock.Clock
	Access            *access.Service
	Agents            *agents.Service
	Projects          *projects.Service
	System            *system.Service
	Harness           *harness.Service
	MCP               *mcp.Gateway
	SSE               *SSEBroker
	CookieSecure      bool
	RequireAdminEntry bool
	TrustProxyHeaders bool
}

// NewServer maps the entire panel HTTP surface in a single centralized router.
func NewServer(deps Deps) http.Handler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	clk := deps.Clock
	if clk == nil {
		clk = clock.Real()
	}
	version := deps.Version
	if version == "" {
		version = "0.1.0-dev"
	}

	r := chi.NewRouter()
	r.Use(withRequestID)
	r.Use(withGitBrowseResponse)
	r.Use(withPublicFeedbackNoStore)
	r.Use(withErrorIngestGuard)
	r.Use(withTelemetryIngestGuard)
	r.Use(withLogIngestGuard)
	r.Use(deviceRequestGuard(deps.TrustProxyHeaders))
	r.Use(recoverPanic(logger))
	r.Use(requestLogger(logger))
	r.Use(limitGitRequests)

	authCfg := authMiddlewareConfig{
		setupEntry:        deps.SetupEntry,
		access:            deps.Access,
		cookieSecure:      deps.CookieSecure,
		requireAdminEntry: deps.RequireAdminEntry,
		trustProxyHeaders: deps.TrustProxyHeaders,
	}

	// OpenAPI v1 contract-driven routes.
	strictImpl := &apiHandler{
		mesh:             deps.Mesh,
		topology:         deps.Topology,
		drift:            deps.Drift,
		hosting:          deps.Hosting,
		apps:             deps.Apps,
		configs:          deps.Configs,
		connections:      deps.Connections,
		git:              deps.Git,
		gitWebhooks:      deps.GitWebhooks,
		gitMirrors:       deps.GitMirrors,
		gitImports:       deps.GitImports,
		gitHost:          deps.GitHost,
		devices:          deps.Devices,
		feedback:         deps.Feedback,
		feedbackLimiter:  newFeedbackRateLimiter(),
		notify:           deps.Notify,
		errtrack:         deps.ErrTrack,
		errtrackLimiter:  newFeedbackRateLimiter(),
		artifacts:        deps.Artifacts,
		analytics:        deps.Analytics,
		analyticsLimiter: newFeedbackRateLimiter(),
		logcenter:        deps.LogCenter,
		logcenterLimiter: newFeedbackRateLimiter(),
		backups:          deps.Backups,
		version:          version,
		db:               deps.DB,
		clock:            clk,
		access:           deps.Access,
		agents:           deps.Agents,
		projects:         deps.Projects,
		system:           deps.System,
		harness:          deps.Harness,
	}
	strictHandler := generated.NewStrictHandlerWithOptions(
		strictImpl,
		[]generated.StrictMiddlewareFunc{strictImpl.importTaskCancellation, strictAuthMiddleware(authCfg)},
		generated.StrictHTTPServerOptions{
			RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
				writeError(w, r, logger, apperr.InvalidArgument("INVALID_REQUEST", err.Error()))
			},
			ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
				// The client detects a short transfer via Content-Length. Appending JSON could corrupt the file.
				if w.Header().Get("Content-Disposition") != "" && strings.Contains(r.URL.Path, "/attachments/") {
					return
				}
				writeError(w, r, logger, err)
			},
		},
	)
	generated.HandlerWithOptions(strictHandler, generated.ChiServerOptions{
		BaseRouter: r,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			if strings.HasPrefix(r.URL.Path, publicGitPrefix) {
				writeError(w, r, logger, strictImpl.invalidPublicGitQuery(r.Context(), chi.URLParam(r, "workspaceId"), chi.URLParam(r, "name")))
				return
			}
			writeError(w, r, logger, apperr.InvalidArgument("INVALID_REQUEST", err.Error()))
		},
	})

	// Secure admin entry gate (issues HttpOnly entry cookie; still requires login).
	r.Get("/entry/{entryPath}", handleAdminEntry(authCfg, logger))

	// Embedded OpenAPI specification endpoint for Scalar API docs.
	r.Get("/api/openapi.json", serveOpenAPISpec(logger))

	// Real-time SSE stream endpoint (requires valid session and workspace read access when auth is configured).
	sseBroker := deps.SSE
	if sseBroker == nil {
		sseBroker = NewSSEBroker()
	}
	if deps.Access != nil {
		sseBroker.SetAccessChecker(deps.Access)
		r.With(requireSessionHTTP(deps.Access, logger)).Handle("/api/v1/events/stream", sseBroker)
	} else {
		r.Handle("/api/v1/events/stream", sseBroker)
	}

	// Artifact distribution streaming binary upload & public download endpoints.
	if deps.Artifacts != nil {
		if deps.Access != nil {
			r.With(requireSessionHTTP(deps.Access, logger)).Post(
				"/api/v1/workspaces/{workspaceId}/distributions/{appId}/releases/{releaseId}/files",
				handleUploadDistributionFile(deps.Artifacts, logger, deps.TrustProxyHeaders),
			)
		}
		r.Get(
			"/api/v1/public/distributions/{slug}/files/{fileId}/download",
			handleDownloadPublicDistributionFile(deps.Artifacts, logger),
		)
	}

	// Workspace backup streaming archive download endpoint (requires authenticated session).
	if deps.Backups != nil && deps.Access != nil {
		r.With(requireSessionHTTP(deps.Access, logger)).Get(
			"/api/v1/workspaces/{workspaceId}/backups/{backupId}/download",
			handleDownloadWorkspaceBackup(deps.Backups, logger),
		)
	}

	// Remote Streamable HTTP MCP gateway (explicitly separated from management API).
	mcpGateway := deps.MCP
	if mcpGateway == nil {
		mcpGateway = mcp.NewGateway()
	}
	r.Handle("/mcp", mcpGateway)

	if deps.Access != nil && deps.Devices != nil {
		r.Get("/api/v1/workspaces/{workspaceId}/devices/{deviceId}/terminal", strictImpl.deviceTerminal)
	}
	if deps.Web != nil {
		r.NotFound(serveWorkbench(deps.Web))
	}

	return r
}

func serveOpenAPISpec(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		spec, err := generated.GetSwagger()
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(spec)
	}
}

// Bound JSON before the generated decoder allocates request slices. The binary
// release upload streams directly to its own size and digest verifier.
func limitGitRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := gitRequestLimit(w, r)
		if limit > 0 {
			if r.ContentLength > limit {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_ = json.NewEncoder(w).Encode(generated.ErrorResponse{Code: "REQUEST_BODY_TOO_LARGE", Message: "Request body exceeds the Git endpoint limit.", RequestId: requestIDFromContext(r.Context()).String()})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

func gitRequestLimit(w http.ResponseWriter, r *http.Request) int64 {
	const defaultLimit = 2 << 20
	path := r.URL.EscapedPath()
	if !strings.HasPrefix(path, "/api/v1/") {
		return 0
	}
	if path == "/api/v1/ingest/errors" {
		w.Header().Set("Cache-Control", "no-store")
		return 64 << 10
	}
	if path == "/api/v1/apps/solomast-git/diagnostics" {
		w.Header().Set("Cache-Control", "no-store")
		return 4096
	}
	ws, ok := strings.CutPrefix(path, "/api/v1/workspaces/")
	if !ok {
		return defaultLimit
	}
	workspace, rest, _ := strings.Cut(ws, "/")
	collection, tail, _ := strings.Cut(rest, "/")
	if collection == "distributions" {
		appID, tail2, _ := strings.Cut(tail, "/")
		res2, rest2, _ := strings.Cut(tail2, "/")
		releaseID, suffix, _ := strings.Cut(rest2, "/")
		if res2 == "releases" && r.Method == http.MethodPost && suffix == "files" &&
			id.ValidDistributionApp(appID) && id.ValidDistributionRelease(releaseID) {
			if _, err := id.ParseWorkspace(workspace); err == nil {
				return 0
			}
		}
		return defaultLimit
	}
	if collection != "repositories" {
		return defaultLimit
	}
	repo, tail, _ := strings.Cut(tail, "/")
	resource, rest, _ := strings.Cut(tail, "/")
	switch resource {
	case "backups", "backup-schedule":
		w.Header().Set("Cache-Control", "no-store")
		return 4096
	case "releases", "webhooks":
		w.Header().Set("Cache-Control", "no-store")
		release, suffix, _ := strings.Cut(rest, "/")
		// Only canonical single-segment IDs can enter the separately bounded binary stream.
		if resource == "releases" && r.Method == http.MethodPost && suffix == "attachments" &&
			id.ValidRepository(repo) && id.ValidGitRelease(release) {
			if _, err := id.ParseWorkspace(workspace); err == nil {
				return 0
			}
		}
		if r.Method == http.MethodPatch || r.Method == http.MethodPost {
			return 1 << 20
		}
	}
	return defaultLimit
}
