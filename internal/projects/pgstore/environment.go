package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
	"solomast/internal/projects/pgstore/dbgen"
)

func environmentFromRow(r dbgen.ProjectsEnvironmentService) projects.EnvironmentService {
	return projects.EnvironmentService{
		ID: id.EnvironmentServiceID(r.ID), Revision: r.Revision, CurrentVersion: r.CurrentVersion, Commit: r.GitCommit,
		ServiceLocation: projects.ServiceLocation{Environment: r.Environment, Service: r.Service, Device: r.Device, URL: r.Url, Port: r.Port, Method: r.Method, Repository: r.Repository, Branch: r.Branch},
		ServiceCheck:    projects.ServiceCheck{Health: r.Health, CheckedAt: r.CheckedAt}, CheckedBy: r.CheckedBy,
		LastAction: r.LastAction, LastResult: r.LastResult, LastTarget: r.LastTarget, LastAttemptAt: r.LastAttemptAt,
		AgentID: id.AgentID(r.AgentID), AgentName: r.AgentName, UpdatedAt: r.UpdatedAt,
	}
}

// ProjectEnvironments retains the full directory while paging one service's or the whole project's history.
func (s *txStore) ProjectEnvironments(ctx context.Context, scope projects.ProjectScope, key id.EnvironmentServiceID, offset int32) (projects.ProjectEnvironments, error) {
	out := projects.ProjectEnvironments{Services: []projects.EnvironmentService{}, Deployments: []projects.DeploymentRecord{}}
	rows, err := s.q.ListEnvironmentServices(ctx, dbgen.ListEnvironmentServicesParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String()})
	if err != nil {
		return out, fmt.Errorf("list environment services: %w", err)
	}
	found := key == ""
	for _, r := range rows {
		found = found || r.ID == string(key)
		out.Services = append(out.Services, environmentFromRow(r))
	}
	if !found {
		return out, apperr.NotFound("SERVICE_NOT_FOUND", "Service not found in this project.")
	}
	const pageSize = 25
	reports, err := s.q.ListDeployments(ctx, dbgen.ListDeploymentsParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), ServiceID: string(key), LimitRows: pageSize + 1, OffsetRows: offset})
	if err != nil {
		return out, fmt.Errorf("list deployment records: %w", err)
	}
	if len(reports) > pageSize {
		out.HasMore = true
		reports = reports[:pageSize]
	}
	for _, r := range reports {
		d := projects.DeploymentRecord{
			ID: id.DeploymentID(r.ID), ServiceID: id.EnvironmentServiceID(r.ServiceID), Revision: r.Revision, Source: r.Source,
			Action: r.Action, Result: r.Result, OccurredAt: r.OccurredAt, FromVersion: r.FromVersion, TargetVersion: r.TargetVersion,
			Commit: r.GitCommit, Notes: r.Notes, FailureReason: r.FailureReason, AgentID: id.AgentID(r.AgentID), AgentName: r.AgentName,
		}
		if err = json.Unmarshal(r.Snapshot, &d.Snapshot); err != nil {
			return out, fmt.Errorf("decode deployment snapshot: %w", err)
		}
		out.Deployments = append(out.Deployments, d)
	}
	return out, nil
}

// EnvironmentService reads a scoped revision before a conditional update.
func (s *txStore) EnvironmentService(ctx context.Context, scope projects.ProjectScope, key id.EnvironmentServiceID) (projects.EnvironmentService, error) {
	row, err := s.q.GetEnvironmentService(ctx, dbgen.GetEnvironmentServiceParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), ID: string(key)})
	if errors.Is(err, pgx.ErrNoRows) {
		return projects.EnvironmentService{}, apperr.NotFound("SERVICE_NOT_FOUND", "Service not found in this project.")
	}
	if err != nil {
		return projects.EnvironmentService{}, fmt.Errorf("read environment service: %w", err)
	}
	return environmentFromRow(row), nil
}

// SaveEnvironmentService rejects concurrent revisions and duplicate names within one environment.
func (s *txStore) SaveEnvironmentService(ctx context.Context, scope projects.ProjectScope, v projects.EnvironmentService) (projects.EnvironmentService, error) {
	row, err := s.q.SaveEnvironmentService(ctx, dbgen.SaveEnvironmentServiceParams{
		WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), ID: string(v.ID), Revision: v.Revision,
		Environment: v.Environment, Service: v.Service, Device: v.Device, Url: v.URL, Port: v.Port, Method: v.Method, Repository: v.Repository,
		Branch: v.Branch, CurrentVersion: v.CurrentVersion, GitCommit: v.Commit, Health: v.Health, CheckedAt: v.CheckedAt, CheckedBy: v.CheckedBy,
		LastAction: v.LastAction, LastResult: v.LastResult, LastTarget: v.LastTarget, LastAttemptAt: v.LastAttemptAt,
		AgentID: scope.AgentID.String(), AgentName: scope.AgentName,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return projects.EnvironmentService{}, apperr.Conflict("ENVIRONMENT_CONFLICT", "Read the latest service revision before reporting.")
	}
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == pgUniqueViolationCode {
		return projects.EnvironmentService{}, apperr.Conflict("SERVICE_EXISTS", "This service already exists in this environment.")
	}
	if err != nil {
		return projects.EnvironmentService{}, fmt.Errorf("save environment service: %w", err)
	}
	return environmentFromRow(row), nil
}

// InsertDeployment snapshots the target and linked work before any later project edits.
func (s *txStore) InsertDeployment(ctx context.Context, scope projects.ProjectScope, d projects.DeploymentRecord) error {
	snapshot, err := json.Marshal(d.Snapshot)
	if err != nil {
		return fmt.Errorf("encode deployment snapshot: %w", err)
	}
	return s.q.InsertDeployment(ctx, dbgen.InsertDeploymentParams{
		WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), ID: string(d.ID), ServiceID: string(d.ServiceID), Revision: d.Revision,
		Action: d.Action, Result: d.Result, Source: d.Source, OccurredAt: d.OccurredAt, FromVersion: d.FromVersion, TargetVersion: d.TargetVersion,
		GitCommit: d.Commit, Notes: d.Notes, FailureReason: d.FailureReason, AgentID: scope.AgentID.String(), AgentName: scope.AgentName, Snapshot: snapshot,
	})
}
