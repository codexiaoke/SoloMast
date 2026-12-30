// Package pgstore implements the agents domain Store and Tx interfaces against PostgreSQL 17.
package pgstore

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/agents"
	"solomast/internal/agents/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// TxHooks allows the composition root (cmd/panel) to attach same-transaction
// timeline and audit callbacks without cross-pgstore imports.
type TxHooks struct {
	OnTimeline func(ctx context.Context, tx pgx.Tx, rec agents.TimelineRecord) error
	OnAudit    func(ctx context.Context, tx pgx.Tx, rec agents.AuditRecord) error
}

// Store implements agents.Store backed by a shared PostgreSQL 17 pool.
type Store struct {
	pool  *pgxpool.Pool
	hooks TxHooks
	txStore
}

// New constructs a PostgreSQL-backed agents Store.
func New(pool *pgxpool.Pool, hooks TxHooks) *Store {
	return &Store{
		pool:    pool,
		hooks:   hooks,
		txStore: txStore{q: dbgen.New(pool), hooks: hooks},
	}
}

// InTx executes fn inside a short PostgreSQL transaction bound to sqlc queries.
func (s *Store) InTx(ctx context.Context, fn func(agents.Tx) error) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{
			q:     s.q.WithTx(tx),
			tx:    tx,
			hooks: s.hooks,
		})
	})
}

type txStore struct {
	q     *dbgen.Queries
	tx    pgx.Tx
	hooks TxHooks
}

func (s *txStore) CreateAgent(ctx context.Context, ag agents.Agent) (agents.Agent, error) {
	row, err := s.q.CreateExternalAgent(ctx, dbgen.CreateExternalAgentParams{
		WorkspaceID:    ag.WorkspaceID.String(),
		ID:             ag.ID.String(),
		Name:           ag.Name,
		Kind:           string(ag.Kind),
		ClientType:     string(ag.ClientType),
		DeviceLabel:    ag.DeviceLabel,
		PermissionMode: string(ag.PermissionMode),
		AllProjects:    ag.AllProjects,
		TokenHash:      ag.TokenHash,
		TokenHint:      ag.TokenHint,
		ExpiresAt:      ag.ExpiresAt,
		CreatedBy:      ag.CreatedBy.String(),
	})
	if err != nil {
		return agents.Agent{}, err
	}
	return toAgent(row), nil
}

func (s *txStore) GetAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) (agents.Agent, error) {
	row, err := s.q.GetExternalAgent(ctx, dbgen.GetExternalAgentParams{
		WorkspaceID: workspaceID.String(),
		ID:          agentID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return agents.Agent{}, agents.ErrNotFound
		}
		return agents.Agent{}, err
	}
	return toAgent(row), nil
}

func (s *txStore) GetAgentByTokenHash(ctx context.Context, tokenHash string) (agents.Agent, error) {
	row, err := s.q.GetExternalAgentByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return agents.Agent{}, agents.ErrNotFound
		}
		return agents.Agent{}, err
	}
	return toAgent(row), nil
}

func (s *txStore) ListAgents(ctx context.Context, workspaceID id.WorkspaceID) ([]agents.Agent, error) {
	rows, err := s.q.ListExternalAgents(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]agents.Agent, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAgent(row))
	}
	return out, nil
}

func (s *txStore) RevokeAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) (agents.Agent, error) {
	row, err := s.q.RevokeExternalAgent(ctx, dbgen.RevokeExternalAgentParams{
		WorkspaceID: workspaceID.String(),
		ID:          agentID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return agents.Agent{}, agents.ErrNotFound
		}
		return agents.Agent{}, err
	}
	return toAgent(row), nil
}

func (s *txStore) RestoreAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) (agents.Agent, error) {
	row, err := s.q.RestoreExternalAgent(ctx, dbgen.RestoreExternalAgentParams{
		WorkspaceID: workspaceID.String(),
		ID:          agentID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return agents.Agent{}, agents.ErrNotFound
		}
		return agents.Agent{}, err
	}
	return toAgent(row), nil
}

func (s *txStore) RotateAgentToken(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID, tokenHash, tokenHint string) (agents.Agent, error) {
	row, err := s.q.RotateExternalAgentToken(ctx, dbgen.RotateExternalAgentTokenParams{
		WorkspaceID: workspaceID.String(),
		ID:          agentID.String(),
		TokenHash:   tokenHash,
		TokenHint:   tokenHint,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return agents.Agent{}, agents.ErrNotFound
		}
		return agents.Agent{}, err
	}
	return toAgent(row), nil
}

func (s *txStore) TouchAgentLastSeen(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) error {
	return s.q.TouchExternalAgentLastSeen(ctx, dbgen.TouchExternalAgentLastSeenParams{
		WorkspaceID: workspaceID.String(),
		ID:          agentID.String(),
	})
}

func (s *txStore) DeleteAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) (int64, error) {
	return s.q.DeleteExternalAgent(ctx, dbgen.DeleteExternalAgentParams{
		WorkspaceID: workspaceID.String(),
		ID:          agentID.String(),
	})
}

func (s *txStore) UpsertProjectGrant(ctx context.Context, grant agents.ProjectGrant) (agents.ProjectGrant, error) {
	row, err := s.q.UpsertAgentProjectGrant(ctx, dbgen.UpsertAgentProjectGrantParams{
		WorkspaceID:    grant.WorkspaceID.String(),
		ID:             grant.ID.String(),
		AgentID:        grant.AgentID.String(),
		ProjectID:      grant.ProjectID.String(),
		PermissionMode: string(grant.PermissionMode),
		ExpiresAt:      grant.ExpiresAt,
		CreatedBy:      grant.CreatedBy.String(),
	})
	if err != nil {
		if isForeignKeyViolation(err) {
			return agents.ProjectGrant{}, agents.ErrProjectNotFound
		}
		return agents.ProjectGrant{}, err
	}
	return toGrant(row), nil
}

// UpdateProjectGrant targets the original grant even if the same agent was later reauthorized.
func (s *txStore) UpdateProjectGrant(ctx context.Context, grant agents.ProjectGrant, keepExpiry bool) (agents.ProjectGrant, error) {
	row, err := s.q.UpdateAgentProjectGrant(ctx, dbgen.UpdateAgentProjectGrantParams{
		WorkspaceID:    grant.WorkspaceID.String(),
		AgentID:        grant.AgentID.String(),
		ProjectID:      grant.ProjectID.String(),
		ID:             grant.ID.String(),
		PermissionMode: string(grant.PermissionMode),
		KeepExpiry:     keepExpiry,
		ExpiresAt:      grant.ExpiresAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return agents.ProjectGrant{}, agents.ErrNotFound
	}
	if err != nil {
		return agents.ProjectGrant{}, err
	}
	return toGrant(row), nil
}

func (s *txStore) ListWorkspaceGrants(ctx context.Context, workspaceID id.WorkspaceID) ([]agents.ProjectGrant, error) {
	rows, err := s.q.ListWorkspaceAgentGrants(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]agents.ProjectGrant, 0, len(rows))
	for _, row := range rows {
		out = append(out, toGrant(row))
	}
	return out, nil
}

func (s *txStore) ListAgentGrants(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) ([]agents.ProjectGrant, error) {
	rows, err := s.q.ListAgentGrantsByAgent(ctx, dbgen.ListAgentGrantsByAgentParams{
		WorkspaceID: workspaceID.String(),
		AgentID:     agentID.String(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]agents.ProjectGrant, 0, len(rows))
	for _, row := range rows {
		out = append(out, toGrant(row))
	}
	return out, nil
}

func (s *txStore) DeleteProjectGrant(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID, projectID id.ProjectID) (int64, error) {
	return s.q.DeleteAgentProjectGrant(ctx, dbgen.DeleteAgentProjectGrantParams{
		WorkspaceID: workspaceID.String(),
		AgentID:     agentID.String(),
		ProjectID:   projectID.String(),
	})
}

func (s *txStore) CreateReport(ctx context.Context, rep agents.Report) (agents.Report, error) {
	var prjPtr *string
	if !rep.ProjectID.IsZero() {
		v := rep.ProjectID.String()
		prjPtr = &v
	}
	var work *string
	if rep.WorkItemID != "" {
		work = &rep.WorkItemID
	}
	row, err := s.q.CreateAgentReport(ctx, dbgen.CreateAgentReportParams{
		WorkspaceID:  rep.WorkspaceID.String(),
		ID:           rep.ID.String(),
		AgentID:      rep.AgentID.String(),
		ProjectID:    prjPtr,
		Status:       string(rep.Status),
		Summary:      rep.Summary,
		HandoverNote: rep.HandoverNote,
		Branch:       rep.Branch,
		SyncState:    rep.SyncState,
		WorkItemID:   work, Files: append([]string{}, rep.Files...), DependsOn: append([]string{}, rep.DependsOn...), Artifacts: rep.Artifacts,
	})
	if err != nil {
		if isForeignKeyViolation(err) {
			return agents.Report{}, agents.ErrProjectNotFound
		}
		return agents.Report{}, err
	}
	return toReport(row), nil
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func (s *txStore) ListReportsByAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) ([]agents.Report, error) {
	rows, err := s.q.ListAgentReportsByAgent(ctx, dbgen.ListAgentReportsByAgentParams{
		WorkspaceID: workspaceID.String(),
		AgentID:     agentID.String(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]agents.Report, 0, len(rows))
	for _, row := range rows {
		out = append(out, toReport(row))
	}
	return out, nil
}

func (s *txStore) ListLatestReports(ctx context.Context, workspaceID id.WorkspaceID) ([]agents.Report, error) {
	rows, err := s.q.ListLatestReportsPerWorkspace(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]agents.Report, 0, len(rows))
	for _, row := range rows {
		out = append(out, toReport(row))
	}
	return out, nil
}

func (s *txStore) RecordTimeline(ctx context.Context, rec agents.TimelineRecord) error {
	if s.hooks.OnTimeline == nil {
		return nil
	}
	if s.tx == nil {
		return errors.New("timeline hook requires active transaction")
	}
	return s.hooks.OnTimeline(ctx, s.tx, rec)
}

func (s *txStore) RecordAudit(ctx context.Context, rec agents.AuditRecord) error {
	if s.hooks.OnAudit == nil {
		return nil
	}
	if s.tx == nil {
		return errors.New("audit hook requires active transaction")
	}
	return s.hooks.OnAudit(ctx, s.tx, rec)
}

func toAgent(row dbgen.AgentsExternalAgent) agents.Agent {
	return agents.Agent{
		ID:             id.AgentID(row.ID),
		WorkspaceID:    id.WorkspaceID(row.WorkspaceID),
		Name:           row.Name,
		Kind:           agents.Kind(row.Kind),
		ClientType:     agents.ClientType(row.ClientType),
		DeviceLabel:    row.DeviceLabel,
		PermissionMode: agents.PermissionMode(row.PermissionMode),
		AllProjects:    row.AllProjects,
		TokenHash:      row.TokenHash,
		TokenHint:      row.TokenHint,
		ExpiresAt:      row.ExpiresAt,
		RevokedAt:      row.RevokedAt,
		LastSeenAt:     row.LastSeenAt,
		Grants:         []agents.ProjectGrant{},
		CreatedBy:      id.UserID(row.CreatedBy),
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func toGrant(row dbgen.AgentsAgentProjectGrant) agents.ProjectGrant {
	return agents.ProjectGrant{
		ID:             id.AgentGrantID(row.ID),
		WorkspaceID:    id.WorkspaceID(row.WorkspaceID),
		AgentID:        id.AgentID(row.AgentID),
		ProjectID:      id.ProjectID(row.ProjectID),
		PermissionMode: agents.PermissionMode(row.PermissionMode),
		ExpiresAt:      row.ExpiresAt,
		CreatedBy:      id.UserID(row.CreatedBy),
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
	}
}

func toReport(row dbgen.AgentsAgentReport) agents.Report {
	var prjID id.ProjectID
	if row.ProjectID != nil {
		prjID = id.ProjectID(*row.ProjectID)
	}
	var work string
	if row.WorkItemID != nil {
		work = *row.WorkItemID
	}
	return agents.Report{
		WorkItemID: work, DependsOn: row.DependsOn, Files: row.Files, Artifacts: row.Artifacts,
		ID:           id.AgentReportID(row.ID),
		WorkspaceID:  id.WorkspaceID(row.WorkspaceID),
		AgentID:      id.AgentID(row.AgentID),
		ProjectID:    prjID,
		Status:       agents.ReportStatus(row.Status),
		Summary:      row.Summary,
		HandoverNote: row.HandoverNote,
		Branch:       row.Branch,
		SyncState:    row.SyncState,
		CreatedAt:    row.CreatedAt,
	}
}

func (s *txStore) ListProjectReports(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, perAgent, totalLimit int32) ([]agents.Report, error) {
	project := projectID.String()
	rows, err := s.q.ListProjectAgentReports(ctx, dbgen.ListProjectAgentReportsParams{WorkspaceID: workspaceID.String(), ProjectID: &project, PerAgent: perAgent, TotalLimit: totalLimit})
	if err != nil {
		return nil, err
	}
	out := make([]agents.Report, 0, len(rows))
	for _, row := range rows {
		report := toReport(row.AgentsAgentReport)
		report.AgentName = row.AgentName
		report.DeviceLabel = row.DeviceLabel
		out = append(out, report)
	}
	return out, nil
}
