package httpapi

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"solomast/internal/access"
	"solomast/internal/agents"
	"solomast/internal/devices"
	"solomast/internal/harness"
	"solomast/internal/httpapi/generated"
	"solomast/internal/mcp"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/projects"
	"solomast/internal/system"
)

// Deps bundles explicit HTTP transport dependencies constructed in cmd/panel.
type Deps struct {
	SetupEntry        string
	Devices           *devices.Service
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
	r.Use(deviceRequestGuard(deps.TrustProxyHeaders))
	r.Use(recoverPanic(logger))
	r.Use(requestLogger(logger))

	authCfg := authMiddlewareConfig{
		setupEntry:        deps.SetupEntry,
		access:            deps.Access,
		cookieSecure:      deps.CookieSecure,
		requireAdminEntry: deps.RequireAdminEntry,
		trustProxyHeaders: deps.TrustProxyHeaders,
	}

	// OpenAPI v1 contract-driven routes.
	strictImpl := &apiHandler{
		devices:  deps.Devices,
		version:  version,
		db:       deps.DB,
		clock:    clk,
		access:   deps.Access,
		agents:   deps.Agents,
		projects: deps.Projects,
		system:   deps.System,
		harness:  deps.Harness,
	}
	strictHandler := generated.NewStrictHandlerWithOptions(
		strictImpl,
		[]generated.StrictMiddlewareFunc{strictAuthMiddleware(authCfg)},
		generated.StrictHTTPServerOptions{
			RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
				writeError(w, r, logger, apperr.InvalidArgument("INVALID_REQUEST", err.Error()))
			},
			ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
				writeError(w, r, logger, err)
			},
		},
	)
	generated.HandlerWithOptions(strictHandler, generated.ChiServerOptions{
		BaseRouter: r,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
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
