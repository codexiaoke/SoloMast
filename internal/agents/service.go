package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"
	"unicode"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	tokenPrefix        = "sm_agt_"
	maxAgentNameLen    = 100
	maxDeviceLabelLen  = 100
	maxReportTextLen   = 2000
	maxBranchLen       = 120
	maxExpiryHours     = 8760
	tokenRandomBytes   = 32
	hintSuffixLen      = 4
	maxInitialProjects = 50
)

// Service orchestrates external agent credentials, least-privilege project grants,
// bearer token authentication, and progress/handover reports.
type Service struct {
	store  Store
	access AccessChecker
	clock  clock.Clock
}

// New constructs an agents domain Service with explicit dependencies.
func New(store Store, access AccessChecker, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("agents: store is required")
	}
	if access == nil {
		return nil, errors.New("agents: access checker is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{store: store, access: access, clock: clk}, nil
}

// ListAgents returns all workspace external agents decorated with their project grants and latest report.
func (s *Service) ListAgents(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]Agent, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}

	reports, err := s.store.ListLatestReports(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list latest agent reports: %w", err)
	}
	return s.agentsWithReports(ctx, workspaceID, reports)
}

// RecentProjectReports bounds context to the last update from each of the 20 most recent contributors.
func (s *Service) RecentProjectReports(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]Report, error) {
	return s.projectReports(ctx, actorID, workspaceID, projectID, 1, 20)
}

func (s *Service) projectReports(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID, perAgent, totalLimit int32) ([]Report, error) {
	if workspaceID.IsZero() || projectID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_ID", "Workspace and project are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	reports, err := s.store.ListProjectReports(ctx, workspaceID, projectID, perAgent, totalLimit)
	if err != nil {
		return nil, fmt.Errorf("list project agent reports: %w", err)
	}
	return reports, nil
}

// ProjectActivity includes grant candidates but only decorates them with this project's reports.
func (s *Service) ProjectActivity(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]Agent, []Report, error) {
	reports, err := s.projectReports(ctx, actorID, workspaceID, projectID, 50, 0)
	if err != nil {
		return nil, nil, err
	}
	list, err := s.agentsWithReports(ctx, workspaceID, reports)
	return list, reports, err
}

func (s *Service) agentsWithReports(ctx context.Context, workspaceID id.WorkspaceID, reports []Report) ([]Agent, error) {
	list, err := s.store.ListAgents(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list external agents: %w", err)
	}
	grants, err := s.store.ListWorkspaceGrants(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workspace agent grants: %w", err)
	}
	grantsByAgent := make(map[id.AgentID][]ProjectGrant)
	for _, g := range grants {
		grantsByAgent[g.AgentID] = append(grantsByAgent[g.AgentID], g)
	}
	reportByAgent := make(map[id.AgentID]*Report, len(list))
	for i := range reports {
		r := &reports[i]
		if reportByAgent[r.AgentID] == nil {
			reportByAgent[r.AgentID] = r
		}
	}

	for i := range list {
		list[i].Grants = grantsByAgent[list[i].ID]
		if list[i].Grants == nil {
			list[i].Grants = []ProjectGrant{}
		}
		list[i].LatestReport = reportByAgent[list[i].ID]
	}
	return list, nil
}

// CreateAgent registers an external agent, stores only the SHA-256 token hash,
// optionally binds initial project grants, and returns the plaintext token once.
func (s *Service) CreateAgent(ctx context.Context, in CreateAgentInput) (IssuedToken, error) {
	if in.WorkspaceID.IsZero() {
		return IssuedToken{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return IssuedToken{}, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxAgentNameLen {
		return IssuedToken{}, apperr.InvalidArgument("INVALID_AGENT_NAME", "Agent name must be 1-100 characters.")
	}
	kind := in.Kind
	if kind == "" {
		kind = KindExternalMCP
	}
	if !isValidKind(kind) {
		return IssuedToken{}, apperr.InvalidArgument("INVALID_AGENT_KIND", "Unsupported agent kind.")
	}
	clientType := in.ClientType
	if clientType == "" {
		clientType = ClientCustom
	}
	if !isValidClientType(clientType) {
		return IssuedToken{}, apperr.InvalidArgument("INVALID_CLIENT_TYPE", "Unsupported client type.")
	}
	mode := in.PermissionMode
	if mode == "" {
		mode = PermissionReadOnly
	}
	if !isValidPermissionMode(mode) {
		return IssuedToken{}, apperr.InvalidArgument("INVALID_PERMISSION_MODE", "Unsupported permission mode.")
	}
	deviceLabel := strings.TrimSpace(in.DeviceLabel)
	if len(deviceLabel) > maxDeviceLabelLen {
		return IssuedToken{}, apperr.InvalidArgument("INVALID_DEVICE_LABEL", "Device label is too long.")
	}
	if len(in.ProjectIDs) > maxInitialProjects {
		return IssuedToken{}, apperr.InvalidArgument("TOO_MANY_PROJECTS", "Too many initial project grants.")
	}

	now := s.clock.Now().UTC()
	expiresAt, err := resolveExpiry(now, in.ExpiresInHours)
	if err != nil {
		return IssuedToken{}, err
	}

	plainToken, tokenHash, tokenHint, err := generateAgentToken()
	if err != nil {
		return IssuedToken{}, fmt.Errorf("generate agent token: %w", err)
	}

	agentID := id.NewAgent()
	opID := id.NewOperation()
	var created Agent

	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created, txErr = tx.CreateAgent(ctx, Agent{
			ID:             agentID,
			WorkspaceID:    in.WorkspaceID,
			Name:           name,
			Kind:           kind,
			ClientType:     clientType,
			DeviceLabel:    deviceLabel,
			PermissionMode: mode,
			AllProjects:    in.AllProjects,
			TokenHash:      tokenHash,
			TokenHint:      tokenHint,
			ExpiresAt:      expiresAt,
			CreatedBy:      in.ActorID,
		})
		if txErr != nil {
			return fmt.Errorf("create external agent: %w", txErr)
		}

		created.Grants = make([]ProjectGrant, 0, len(in.ProjectIDs))
		for _, prjID := range in.ProjectIDs {
			if prjID.IsZero() {
				continue
			}
			grant, grantErr := tx.UpsertProjectGrant(ctx, ProjectGrant{
				ID:             id.NewAgentGrant(),
				WorkspaceID:    in.WorkspaceID,
				AgentID:        created.ID,
				ProjectID:      prjID,
				PermissionMode: mode,
				ExpiresAt:      expiresAt,
				CreatedBy:      in.ActorID,
			})
			if grantErr != nil {
				if errors.Is(grantErr, ErrProjectNotFound) {
					return apperr.NotFound("PROJECT_NOT_FOUND", "Target project not found in this workspace.")
				}
				return fmt.Errorf("grant initial project %s: %w", prjID, grantErr)
			}
			created.Grants = append(created.Grants, grant)
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    "agent.created",
			ActorID:      in.ActorID,
			ResourceType: "external_agent",
			ResourceID:   created.ID.String(),
			Summary:      fmt.Sprintf("Issued credential for external agent %q (%s)", created.Name, created.PermissionMode),
			Metadata:     map[string]any{"clientType": string(created.ClientType), "permissionMode": string(created.PermissionMode)},
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record agent creation timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "agent.create",
			TargetType:  "external_agent",
			TargetID:    created.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details:     map[string]any{"tokenHint": created.TokenHint, "permissionMode": string(created.PermissionMode)},
		}); txErr != nil {
			return fmt.Errorf("record agent creation audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return IssuedToken{}, err
	}
	return IssuedToken{Agent: created, Token: plainToken}, nil
}

// RevokeAgent immediately invalidates an external agent credential.
func (s *Service) RevokeAgent(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, agentID id.AgentID, ipAddr string) (Agent, error) {
	return s.toggleRevoke(ctx, actorID, workspaceID, agentID, true, ipAddr)
}

// RestoreAgent re-enables a previously revoked external agent credential.
func (s *Service) RestoreAgent(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, agentID id.AgentID, ipAddr string) (Agent, error) {
	return s.toggleRevoke(ctx, actorID, workspaceID, agentID, false, ipAddr)
}

func (s *Service) toggleRevoke(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, agentID id.AgentID, revoke bool, ipAddr string) (Agent, error) {
	if workspaceID.IsZero() || agentID.IsZero() {
		return Agent{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and agent ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return Agent{}, err
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var updated Agent

	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if revoke {
			updated, txErr = tx.RevokeAgent(ctx, workspaceID, agentID)
		} else {
			updated, txErr = tx.RestoreAgent(ctx, workspaceID, agentID)
		}
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("AGENT_NOT_FOUND", "External agent not found in this workspace.")
			}
			return fmt.Errorf("toggle agent revocation: %w", txErr)
		}
		grants, gErr := tx.ListAgentGrants(ctx, workspaceID, agentID)
		if gErr != nil {
			return fmt.Errorf("load agent grants: %w", gErr)
		}
		updated.Grants = grants

		evType := "agent.restored"
		action := "agent.restore"
		summary := fmt.Sprintf("Restored external agent %q", updated.Name)
		if revoke {
			evType = "agent.revoked"
			action = "agent.revoke"
			summary = fmt.Sprintf("Revoked external agent %q", updated.Name)
		}
		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  workspaceID,
			OperationID:  opID,
			EventType:    evType,
			ActorID:      actorID,
			ResourceType: "external_agent",
			ResourceID:   updated.ID.String(),
			Summary:      summary,
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record agent revocation timeline: %w", txErr)
		}
		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: workspaceID,
			OperationID: opID,
			ActorID:     actorID,
			Action:      action,
			TargetType:  "external_agent",
			TargetID:    updated.ID.String(),
			Result:      "success",
			IPAddr:      ipAddr,
		}); txErr != nil {
			return fmt.Errorf("record agent revocation audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return Agent{}, err
	}
	return updated, nil
}

// RotateToken replaces an external agent's token hash immediately and returns the new token once.
func (s *Service) RotateToken(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, agentID id.AgentID, ipAddr string) (IssuedToken, error) {
	if workspaceID.IsZero() || agentID.IsZero() {
		return IssuedToken{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and agent ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return IssuedToken{}, err
	}

	plainToken, tokenHash, tokenHint, err := generateAgentToken()
	if err != nil {
		return IssuedToken{}, fmt.Errorf("generate rotated agent token: %w", err)
	}
	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var updated Agent

	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		updated, txErr = tx.RotateAgentToken(ctx, workspaceID, agentID, tokenHash, tokenHint)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("AGENT_NOT_FOUND", "External agent not found in this workspace.")
			}
			return fmt.Errorf("rotate agent token: %w", txErr)
		}
		grants, gErr := tx.ListAgentGrants(ctx, workspaceID, agentID)
		if gErr != nil {
			return fmt.Errorf("load rotated agent grants: %w", gErr)
		}
		updated.Grants = grants

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  workspaceID,
			OperationID:  opID,
			EventType:    "agent.token_rotated",
			ActorID:      actorID,
			ResourceType: "external_agent",
			ResourceID:   updated.ID.String(),
			Summary:      fmt.Sprintf("Rotated bearer token for %q", updated.Name),
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record agent token rotation timeline: %w", txErr)
		}
		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: workspaceID,
			OperationID: opID,
			ActorID:     actorID,
			Action:      "agent.rotate_token",
			TargetType:  "external_agent",
			TargetID:    updated.ID.String(),
			Result:      "success",
			IPAddr:      ipAddr,
			Details:     map[string]any{"tokenHint": updated.TokenHint},
		}); txErr != nil {
			return fmt.Errorf("record agent token rotation audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return IssuedToken{}, err
	}
	return IssuedToken{Agent: updated, Token: plainToken}, nil
}

// DeleteAgent permanently removes an external agent identity and its grants.
func (s *Service) DeleteAgent(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, agentID id.AgentID, ipAddr string) error {
	if workspaceID.IsZero() || agentID.IsZero() {
		return apperr.InvalidArgument("INVALID_ID", "Workspace ID and agent ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}

	opID := id.NewOperation()
	return s.store.InTx(ctx, func(tx Tx) error {
		rows, txErr := tx.DeleteAgent(ctx, workspaceID, agentID)
		if txErr != nil {
			return fmt.Errorf("delete external agent: %w", txErr)
		}
		if rows == 0 {
			return apperr.NotFound("AGENT_NOT_FOUND", "External agent not found in this workspace.")
		}
		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: workspaceID,
			OperationID: opID,
			ActorID:     actorID,
			Action:      "agent.delete",
			TargetType:  "external_agent",
			TargetID:    agentID.String(),
			Result:      "success",
			IPAddr:      ipAddr,
		}); txErr != nil {
			return fmt.Errorf("record agent delete audit: %w", txErr)
		}
		return nil
	})
}

// UpsertProjectGrant authorizes or updates an external agent's access level on a specific project.
func (s *Service) UpsertProjectGrant(ctx context.Context, in UpsertGrantInput) (ProjectGrant, error) {
	if in.WorkspaceID.IsZero() || in.AgentID.IsZero() || in.ProjectID.IsZero() {
		return ProjectGrant{}, apperr.InvalidArgument("INVALID_ID", "Workspace, agent, and project IDs are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return ProjectGrant{}, err
	}
	if !isValidPermissionMode(in.PermissionMode) {
		return ProjectGrant{}, apperr.InvalidArgument("INVALID_PERMISSION_MODE", "Unsupported permission mode.")
	}
	if in.KeepExpiry && (in.GrantID.IsZero() || in.ExpiresInHours != nil) {
		return ProjectGrant{}, apperr.InvalidArgument("INVALID_EXPIRY", "Keeping an expiry requires an existing grant and no new duration.")
	}

	now := s.clock.Now().UTC()
	expiresAt, err := resolveExpiry(now, in.ExpiresInHours)
	if err != nil {
		return ProjectGrant{}, err
	}
	opID := id.NewOperation()
	var grant ProjectGrant

	err = s.store.InTx(ctx, func(tx Tx) error {
		ag, getErr := tx.GetAgent(ctx, in.WorkspaceID, in.AgentID)
		if getErr != nil {
			if errors.Is(getErr, ErrNotFound) {
				return apperr.NotFound("AGENT_NOT_FOUND", "External agent not found in this workspace.")
			}
			return fmt.Errorf("load agent for project grant: %w", getErr)
		}
		change := ProjectGrant{
			ID:             in.GrantID,
			WorkspaceID:    in.WorkspaceID,
			AgentID:        in.AgentID,
			ProjectID:      in.ProjectID,
			PermissionMode: in.PermissionMode,
			ExpiresAt:      expiresAt,
			CreatedBy:      in.ActorID,
		}
		var txErr error
		if in.GrantID.IsZero() {
			change.ID = id.NewAgentGrant()
			grant, txErr = tx.UpsertProjectGrant(ctx, change)
		} else {
			grant, txErr = tx.UpdateProjectGrant(ctx, change, in.KeepExpiry)
		}
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("AGENT_GRANT_NOT_FOUND", "The project grant no longer exists.")
			}
			if errors.Is(txErr, ErrProjectNotFound) {
				return apperr.NotFound("PROJECT_NOT_FOUND", "Target project not found in this workspace.")
			}
			return fmt.Errorf("upsert agent project grant: %w", txErr)
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    "agent.grant_updated",
			ActorID:      in.ActorID,
			ProjectID:    in.ProjectID,
			ResourceType: "external_agent",
			ResourceID:   ag.ID.String(),
			Summary:      fmt.Sprintf("Granted %q (%s) access to project", ag.Name, in.PermissionMode),
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record grant timeline: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return ProjectGrant{}, err
	}
	return grant, nil
}

// DeleteProjectGrant removes an external agent's project-specific authorization immediately.
func (s *Service) DeleteProjectGrant(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, agentID id.AgentID, projectID id.ProjectID, ipAddr string) error {
	if workspaceID.IsZero() || agentID.IsZero() || projectID.IsZero() {
		return apperr.InvalidArgument("INVALID_ID", "Workspace, agent, and project IDs are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}

	opID := id.NewOperation()
	return s.store.InTx(ctx, func(tx Tx) error {
		rows, txErr := tx.DeleteProjectGrant(ctx, workspaceID, agentID, projectID)
		if txErr != nil {
			return fmt.Errorf("delete agent project grant: %w", txErr)
		}
		if rows == 0 {
			return apperr.NotFound("AGENT_GRANT_NOT_FOUND", "Project grant not found for this agent.")
		}
		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: workspaceID,
			OperationID: opID,
			ActorID:     actorID,
			Action:      "agent.grant_delete",
			TargetType:  "project",
			TargetID:    projectID.String(),
			Result:      "success",
			IPAddr:      ipAddr,
			Details:     map[string]any{"agentId": agentID.String()},
		}); txErr != nil {
			return fmt.Errorf("record grant delete audit: %w", txErr)
		}
		return nil
	})
}

// RecordReport stores a progress or handover report for an agent and writes a timeline record.
func (s *Service) RecordReport(ctx context.Context, in CreateReportInput) (Report, error) {
	if in.WorkspaceID.IsZero() || in.AgentID.IsZero() {
		return Report{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and agent ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Report{}, err
	}
	files, err := normalizeFiles(in.Files)
	if err != nil {
		return Report{}, err
	}
	artifacts := strings.TrimSpace(in.Artifacts)
	if len(artifacts) > maxReportTextLen || len(in.DependsOn) > 20 ||
		(in.ProjectID.IsZero() && (in.WorkItemID != "" || len(in.DependsOn) > 0 || len(files) > 0)) {
		return Report{}, apperr.InvalidArgument("INVALID_REPORT_SCOPE", "Use a project for work scope, at most 20 dependencies and 2000 bytes for artifacts.")
	}
	summary := strings.TrimSpace(in.Summary)
	if summary == "" || len(summary) > maxReportTextLen {
		return Report{}, apperr.InvalidArgument("INVALID_REPORT_SUMMARY", "Report summary must be 1-2000 characters.")
	}
	handover := strings.TrimSpace(in.HandoverNote)
	if len(handover) > maxReportTextLen {
		return Report{}, apperr.InvalidArgument("INVALID_HANDOVER_NOTE", "Handover note exceeds maximum length.")
	}
	branch := strings.TrimSpace(in.Branch)
	if len(branch) > maxBranchLen {
		return Report{}, apperr.InvalidArgument("INVALID_BRANCH", "Branch name exceeds maximum length.")
	}
	status := in.Status
	if status == "" {
		status = ReportStatusWorking
	}
	if !isValidReportStatus(status) {
		return Report{}, apperr.InvalidArgument("INVALID_REPORT_STATUS", "Unsupported report status.")
	}
	syncState := strings.TrimSpace(in.SyncState)
	if syncState == "" {
		syncState = "unknown"
	}
	if !isValidSyncState(syncState) {
		return Report{}, apperr.InvalidArgument("INVALID_SYNC_STATE", "Unsupported sync state.")
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var created Report

	err = s.store.InTx(ctx, func(tx Tx) error {
		ag, getErr := tx.GetAgent(ctx, in.WorkspaceID, in.AgentID)
		if getErr != nil {
			if errors.Is(getErr, ErrNotFound) {
				return apperr.NotFound("AGENT_NOT_FOUND", "External agent not found in this workspace.")
			}
			return fmt.Errorf("load agent for report: %w", getErr)
		}
		// Recheck the current grant after validating task links, including for legacy REST callers.
		if ag.RevokedAt != nil || (ag.ExpiresAt != nil && !ag.ExpiresAt.After(now)) || ag.PermissionMode == PermissionReadOnly {
			return apperr.Forbidden("AGENT_WRITE_DENIED", "An active writable agent is required.")
		}
		if !ag.AllProjects && !in.ProjectID.IsZero() {
			grants, err := tx.ListAgentGrants(ctx, in.WorkspaceID, in.AgentID)
			if err != nil {
				return fmt.Errorf("load report grants: %w", err)
			}
			auth := AuthenticatedAgent{Agent: ag, Grants: activeProjectGrants(grants, now)}
			if !auth.CanAccessProject(in.ProjectID, true) {
				return apperr.Forbidden("PROJECT_WRITE_DENIED", "The agent cannot report on this project.")
			}
		}
		var txErr error
		created, txErr = tx.CreateReport(ctx, Report{
			ID:           id.NewAgentReport(),
			WorkspaceID:  in.WorkspaceID,
			AgentID:      in.AgentID,
			ProjectID:    in.ProjectID,
			Status:       status,
			Summary:      summary,
			HandoverNote: handover,
			Branch:       branch,
			SyncState:    syncState,
			WorkItemID:   in.WorkItemID, Files: files, DependsOn: in.DependsOn, Artifacts: artifacts,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrProjectNotFound) {
				return apperr.NotFound("PROJECT_NOT_FOUND", "Target project not found in this workspace.")
			}
			return fmt.Errorf("create agent report: %w", txErr)
		}
		if txErr = tx.TouchAgentLastSeen(ctx, in.WorkspaceID, in.AgentID); txErr != nil {
			return fmt.Errorf("touch agent last seen: %w", txErr)
		}

		actorID := in.ActorID
		if actorID.IsZero() {
			actorID = ag.CreatedBy
		}
		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    "agent.reported",
			ActorID:      actorID,
			ProjectID:    in.ProjectID,
			ResourceType: "external_agent",
			ResourceID:   ag.ID.String(),
			Summary:      fmt.Sprintf("[%s] %s", ag.Name, summary),
			Metadata:     map[string]any{"status": string(status), "branch": branch, "syncState": syncState},
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record agent report timeline: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	return created, nil
}

// ListReports returns recent check-in and handover reports for one external agent.
func (s *Service) ListReports(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, agentID id.AgentID) ([]Report, error) {
	if workspaceID.IsZero() || agentID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_ID", "Workspace ID and agent ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	if _, err := s.store.GetAgent(ctx, workspaceID, agentID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("AGENT_NOT_FOUND", "External agent not found in this workspace.")
		}
		return nil, fmt.Errorf("verify agent for reports: %w", err)
	}
	reports, err := s.store.ListReportsByAgent(ctx, workspaceID, agentID)
	if err != nil {
		return nil, fmt.Errorf("list agent reports: %w", err)
	}
	return reports, nil
}

// AuthenticateToken validates an inbound Bearer token for the remote MCP gateway,
// verifying active status, non-expiration, and the issuing member's current workspace access.
func (s *Service) AuthenticateToken(ctx context.Context, rawToken string) (AuthenticatedAgent, error) {
	token := strings.TrimSpace(rawToken)
	if !strings.HasPrefix(token, tokenPrefix) {
		return AuthenticatedAgent{}, apperr.Unauthenticated("INVALID_AGENT_TOKEN", "Invalid external agent token.")
	}
	hash := hashToken(token)
	ag, err := s.store.GetAgentByTokenHash(ctx, hash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return AuthenticatedAgent{}, apperr.Unauthenticated("INVALID_AGENT_TOKEN", "Invalid external agent token.")
		}
		return AuthenticatedAgent{}, fmt.Errorf("lookup agent token: %w", err)
	}

	now := s.clock.Now().UTC()
	if ag.RevokedAt != nil {
		return AuthenticatedAgent{}, apperr.Unauthenticated("AGENT_REVOKED", "This external agent credential has been revoked.")
	}
	if ag.ExpiresAt != nil && !ag.ExpiresAt.After(now) {
		return AuthenticatedAgent{}, apperr.Unauthenticated("AGENT_EXPIRED", "This external agent credential has expired.")
	}
	// Re-check workspace membership of the issuing member so revoked members lose agent access immediately.
	if err := s.access.CanReadWorkspace(ctx, ag.CreatedBy, ag.WorkspaceID); err != nil {
		return AuthenticatedAgent{}, apperr.Forbidden("AGENT_MEMBER_REVOKED", "Issuing member no longer has access to this workspace.")
	}

	grants, err := s.store.ListAgentGrants(ctx, ag.WorkspaceID, ag.ID)
	if err != nil {
		return AuthenticatedAgent{}, fmt.Errorf("load authenticated agent grants: %w", err)
	}

	_ = s.store.TouchAgentLastSeen(ctx, ag.WorkspaceID, ag.ID)
	return AuthenticatedAgent{Agent: ag, Grants: activeProjectGrants(grants, now)}, nil
}

func activeProjectGrants(grants []ProjectGrant, now time.Time) []ProjectGrant {
	activeGrants := make([]ProjectGrant, 0, len(grants))
	for _, g := range grants {
		if g.ExpiresAt != nil && !g.ExpiresAt.After(now) {
			continue
		}
		activeGrants = append(activeGrants, g)
	}
	return activeGrants
}

// CanAccessProject reports whether an authenticated agent can read (or write when requireWrite=true) projectID.
func (a AuthenticatedAgent) CanAccessProject(projectID id.ProjectID, requireWrite bool) bool {
	if a.Agent.AllProjects {
		return !requireWrite || a.Agent.PermissionMode != PermissionReadOnly
	}
	for _, g := range a.Grants {
		if g.ProjectID == projectID {
			if !requireWrite {
				return true
			}
			return g.PermissionMode != PermissionReadOnly && a.Agent.PermissionMode != PermissionReadOnly
		}
	}
	return false
}

// CanWrite reports whether the agent's top-level permission mode allows mutations (develop/ops).
func (a AuthenticatedAgent) CanWrite() bool {
	return a.Agent.PermissionMode == PermissionDevelop || a.Agent.PermissionMode == PermissionOps
}

func generateAgentToken() (plain, hash, hint string, err error) {
	raw, err := crypto.RandomToken(tokenRandomBytes)
	if err != nil {
		return "", "", "", err
	}
	plain = tokenPrefix + raw
	hash = hashToken(plain)
	suffix := plain
	if len(plain) > hintSuffixLen {
		suffix = plain[len(plain)-hintSuffixLen:]
	}
	hint = tokenPrefix + "..." + suffix
	return plain, hash, hint, nil
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func resolveExpiry(now time.Time, hours *int) (*time.Time, error) {
	if hours == nil {
		return nil, nil
	}
	if *hours < 1 || *hours > maxExpiryHours {
		return nil, apperr.InvalidArgument("INVALID_EXPIRY", "Expiration must be between 1 and 8760 hours.")
	}
	exp := now.Add(time.Duration(*hours) * time.Hour)
	return &exp, nil
}

func isValidKind(v Kind) bool {
	return v == KindExternalMCP || v == KindExternalCLI
}

func isValidClientType(v ClientType) bool {
	switch v {
	case ClientClaudeCode, ClientCodex, ClientCursor, ClientCustom:
		return true
	default:
		return false
	}
}

func isValidPermissionMode(v PermissionMode) bool {
	switch v {
	case PermissionReadOnly, PermissionDevelop, PermissionOps:
		return true
	default:
		return false
	}
}

func isValidReportStatus(v ReportStatus) bool {
	switch v {
	case ReportStatusWorking, ReportStatusBlocked, ReportStatusHandoff, ReportStatusCompleted:
		return true
	default:
		return false
	}
}

func isValidSyncState(v string) bool {
	switch v {
	case "clean", "dirty", "ahead", "behind", "unknown":
		return true
	default:
		return false
	}
}

func normalizeFiles(files []string) ([]string, error) {
	if len(files) > 64 {
		return nil, apperr.InvalidArgument("INVALID_REPORT_FILES", "Report at most 64 files.")
	}
	out := make([]string, 0, len(files))
	seen := make(map[string]bool)
	for _, raw := range files {
		name := strings.TrimSpace(raw)
		if name == "" || len(name) > 480 || path.IsAbs(name) || strings.ContainsAny(name, ":\\") ||
			strings.Contains("/"+name+"/", "/../") || strings.IndexFunc(name, unicode.IsControl) >= 0 || path.Clean(name) == "." {
			return nil, apperr.InvalidArgument("INVALID_REPORT_FILES", "Use repository-relative file paths without parent segments.")
		}
		name = path.Clean(name)
		if !seen[name] {
			out = append(out, name)
			seen[name] = true
		}
	}
	return out, nil
}
