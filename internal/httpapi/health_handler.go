package httpapi

import (
	"context"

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
	"solomast/internal/mesh"
	"solomast/internal/notify"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/projects"
	"solomast/internal/system"
	"solomast/internal/topology"
)

// DatabasePinger verifies connectivity to the dedicated panel PostgreSQL database.
type DatabasePinger interface {
	Ping(ctx context.Context) error
}

// apiHandler implements generated.StrictServerInterface by delegating each
// OpenAPI operation to domain services.
type apiHandler struct {
	mesh             *mesh.Service
	topology         *topology.Service
	drift            *configs.DriftService
	hosting          *ingress.Service
	apps             *appstore.Service
	configs          configs.Service
	connections      *connections.Service
	git              *delivery.Service
	gitWebhooks      *delivery.WebhookService
	gitMirrors       *delivery.MirrorService
	gitImports       *delivery.ImportService
	gitHost          *gitlocal.Client
	devices          *devices.Service
	feedback         *feedback.Service
	feedbackLimiter  *feedbackRateLimiter
	notify           *notify.Service
	errtrack         *errtrack.Service
	errtrackLimiter  *feedbackRateLimiter
	artifacts        *artifacts.Service
	analytics        *analytics.Service
	analyticsLimiter *feedbackRateLimiter
	logcenter        *logcenter.Service
	logcenterLimiter *feedbackRateLimiter
	backups          *backups.Service
	version          string
	db               DatabasePinger
	clock            clock.Clock
	access           *access.Service
	agents           *agents.Service
	projects         *projects.Service
	system           *system.Service
	harness          *harness.Service
}

// GetHealth returns the panel health snapshot and dedicated database status.
func (h *apiHandler) GetHealth(
	ctx context.Context,
	_ generated.GetHealthRequestObject,
) (generated.GetHealthResponseObject, error) {
	dbStatus := generated.HealthResponseDatabaseUnconfigured
	if h.db != nil {
		if err := h.db.Ping(ctx); err != nil {
			return nil, apperr.Unavailable("DATABASE_UNAVAILABLE", "Panel database is temporarily unavailable.", err)
		}
		dbStatus = generated.HealthResponseDatabaseOk
	}

	return generated.GetHealth200JSONResponse{
		Status:    generated.HealthResponseStatusOk,
		Version:   h.version,
		Database:  dbStatus,
		Timestamp: h.clock.Now().UTC(),
	}, nil
}
