package pgstore_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/agents"
	agentspg "solomast/internal/agents/pgstore"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
	"solomast/internal/system"
	systempg "solomast/internal/system/pgstore"
)

func TestPGExternalAgentLifecycleAndTokenSecurity(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	ctx := context.Background()
	clk := clock.Real()

	cipher, err := crypto.DeriveEnvelopeCipher("agents-pg-test-master-key-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}

	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}
	systemStore := systempg.New(pool)
	systemSvc, err := system.New(systemStore, accessSvc, clk)
	if err != nil {
		t.Fatalf("system.New: %v", err)
	}
	projectsStore := projectspg.New(pool, projectspg.TxHooks{})
	projectsSvc, err := projects.New(projectsStore, accessSvc, clk)
	if err != nil {
		t.Fatalf("projects.New: %v", err)
	}
	agentsStore := agentspg.New(pool, agentspg.TxHooks{
		OnTimeline: func(txCtx context.Context, tx pgx.Tx, rec agents.TimelineRecord) error {
			return systemStore.InsertTimelineEventTx(txCtx, tx, system.TimelineEvent{
				ID:           rec.ID,
				WorkspaceID:  rec.WorkspaceID,
				OperationID:  rec.OperationID,
				EventType:    rec.EventType,
				ActorID:      rec.ActorID,
				ProjectID:    rec.ProjectID,
				ResourceType: rec.ResourceType,
				ResourceID:   rec.ResourceID,
				Summary:      rec.Summary,
				Metadata:     rec.Metadata,
				OccurredAt:   rec.OccurredAt,
				ReceivedAt:   clk.Now().UTC(),
			})
		},
		OnAudit: func(txCtx context.Context, tx pgx.Tx, rec agents.AuditRecord) error {
			return accessStore.InsertAuditLogTx(txCtx, tx, access.AuditEntry{
				ID:          rec.ID,
				WorkspaceID: rec.WorkspaceID,
				OperationID: rec.OperationID,
				ActorID:     rec.ActorID,
				Action:      rec.Action,
				TargetType:  rec.TargetType,
				TargetID:    rec.TargetID,
				Result:      access.AuditResult(rec.Result),
				IPAddr:      rec.IPAddr,
				Details:     rec.Details,
			})
		},
	})
	agentsSvc, err := agents.New(agentsStore, accessSvc, clk)
	if err != nil {
		t.Fatalf("agents.New: %v", err)
	}

	boot, err := accessSvc.Bootstrap(ctx, access.BootstrapInput{
		Username: "agentowner",
		Password: "SecurePass2026!",
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	actorID := boot.User.ID
	wsID := boot.DefaultWorkspace.ID

	prjA, err := projectsSvc.CreateProject(ctx, projects.CreateProjectInput{
		ActorID:     actorID,
		WorkspaceID: wsID,
		Name:        "Project Alpha",
		Stage:       projects.StageBuilding,
	})
	if err != nil {
		t.Fatalf("CreateProject Alpha: %v", err)
	}
	prjB, err := projectsSvc.CreateProject(ctx, projects.CreateProjectInput{
		ActorID:     actorID,
		WorkspaceID: wsID,
		Name:        "Project Beta",
		Stage:       projects.StageBuilding,
	})
	if err != nil {
		t.Fatalf("CreateProject Beta: %v", err)
	}

	expHours := 72
	issued, err := agentsSvc.CreateAgent(ctx, agents.CreateAgentInput{
		ActorID:        actorID,
		WorkspaceID:    wsID,
		Name:           "Claude Code · MacBook",
		Kind:           agents.KindExternalMCP,
		ClientType:     agents.ClientClaudeCode,
		DeviceLabel:    "MacBook Pro",
		PermissionMode: agents.PermissionDevelop,
		AllProjects:    false,
		ProjectIDs:     []id.ProjectID{prjA.ID},
		ExpiresInHours: &expHours,
		IPAddr:         "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}
	if !strings.HasPrefix(issued.Token, "sm_agt_") {
		t.Fatalf("expected sm_agt_ prefix, got %q", issued.Token)
	}
	if issued.Agent.TokenHash == issued.Token || len(issued.Agent.TokenHash) != 64 {
		t.Fatalf("token hash must be 64-char sha256 hex, got len=%d", len(issued.Agent.TokenHash))
	}

	// Authenticate with issued token and verify least-privilege per-project access.
	authAgent, err := agentsSvc.AuthenticateToken(ctx, issued.Token)
	if err != nil {
		t.Fatalf("AuthenticateToken: %v", err)
	}
	if !authAgent.CanAccessProject(prjA.ID, true) {
		t.Fatalf("expected write access on prjA")
	}
	if authAgent.CanAccessProject(prjB.ID, false) {
		t.Fatalf("unexpected read access on unauthorized prjB")
	}

	// Grant read_only on prjB and verify write is still rejected while read is allowed.
	if _, err := agentsSvc.UpsertProjectGrant(ctx, agents.UpsertGrantInput{
		ActorID:        actorID,
		WorkspaceID:    wsID,
		AgentID:        issued.Agent.ID,
		ProjectID:      prjB.ID,
		PermissionMode: agents.PermissionReadOnly,
	}); err != nil {
		t.Fatalf("UpsertProjectGrant prjB: %v", err)
	}
	authAgent, err = agentsSvc.AuthenticateToken(ctx, issued.Token)
	if err != nil {
		t.Fatalf("AuthenticateToken after prjB grant: %v", err)
	}
	if !authAgent.CanAccessProject(prjB.ID, false) || authAgent.CanAccessProject(prjB.ID, true) {
		t.Fatalf("expected read-only access on prjB")
	}

	// Rotating token must immediately invalidate the previous token.
	rotated, err := agentsSvc.RotateToken(ctx, actorID, wsID, issued.Agent.ID, "127.0.0.1")
	if err != nil {
		t.Fatalf("RotateToken: %v", err)
	}
	if rotated.Token == issued.Token {
		t.Fatalf("expected rotated token to differ from original")
	}
	if _, err := agentsSvc.AuthenticateToken(ctx, issued.Token); !isErrKind(err, apperr.KindUnauthenticated) {
		t.Fatalf("expected old token to be rejected as unauthenticated, got %v", err)
	}
	if _, err := agentsSvc.AuthenticateToken(ctx, rotated.Token); err != nil {
		t.Fatalf("expected rotated token to authenticate, got %v", err)
	}

	// Record a handover report and verify ListAgents exposes it as LatestReport.
	rep, err := agentsSvc.RecordReport(ctx, agents.CreateReportInput{
		ActorID:      actorID,
		WorkspaceID:  wsID,
		AgentID:      issued.Agent.ID,
		ProjectID:    prjA.ID,
		Status:       agents.ReportStatusHandoff,
		Summary:      "Completed API schema and store layer.",
		HandoverNote: "Run integration tests on desktop next.",
		Branch:       "feat/m2b-agents",
		SyncState:    "ahead",
	})
	if err != nil {
		t.Fatalf("RecordReport: %v", err)
	}
	list, err := agentsSvc.ListAgents(ctx, actorID, wsID)
	if err != nil {
		t.Fatalf("ListAgents: %v", err)
	}
	if len(list) != 1 || list[0].LatestReport == nil || list[0].LatestReport.ID != rep.ID {
		t.Fatalf("expected LatestReport %s on agent list, got %+v", rep.ID, list)
	}
	if list[0].LastSeenAt == nil {
		t.Fatalf("expected LastSeenAt to be populated")
	}

	// Revocation blocks auth immediately; restore re-enables it.
	if _, err := agentsSvc.RevokeAgent(ctx, actorID, wsID, issued.Agent.ID, "127.0.0.1"); err != nil {
		t.Fatalf("RevokeAgent: %v", err)
	}
	if _, err := agentsSvc.AuthenticateToken(ctx, rotated.Token); !isErrKind(err, apperr.KindUnauthenticated) {
		t.Fatalf("expected revoked agent token to fail authentication, got %v", err)
	}
	if _, err := agentsSvc.RestoreAgent(ctx, actorID, wsID, issued.Agent.ID, "127.0.0.1"); err != nil {
		t.Fatalf("RestoreAgent: %v", err)
	}
	if _, err := agentsSvc.AuthenticateToken(ctx, rotated.Token); err != nil {
		t.Fatalf("expected restored agent token to succeed, got %v", err)
	}

	// Timeline should contain creation, rotation, grant, report, revoke, and restore events.
	eventsPage, err := systemSvc.ListTimeline(ctx, actorID, system.ListTimelineFilter{WorkspaceID: wsID, Limit: 50})
	if err != nil {
		t.Fatalf("ListTimeline: %v", err)
	}
	if len(eventsPage.Items) < 5 {
		t.Fatalf("expected at least 5 timeline events for agent lifecycle, got %d", len(eventsPage.Items))
	}

	// Removing prjB grant revokes prjB access immediately.
	if err := agentsSvc.DeleteProjectGrant(ctx, actorID, wsID, issued.Agent.ID, prjB.ID, "127.0.0.1"); err != nil {
		t.Fatalf("DeleteProjectGrant: %v", err)
	}
	authAgent, err = agentsSvc.AuthenticateToken(ctx, rotated.Token)
	if err != nil {
		t.Fatalf("AuthenticateToken after DeleteProjectGrant: %v", err)
	}
	if authAgent.CanAccessProject(prjB.ID, false) {
		t.Fatalf("expected prjB access to be removed")
	}

	// Delete agent removes it cleanly.
	if err := agentsSvc.DeleteAgent(ctx, actorID, wsID, issued.Agent.ID, "127.0.0.1"); err != nil {
		t.Fatalf("DeleteAgent: %v", err)
	}
	remaining, err := agentsSvc.ListAgents(ctx, actorID, wsID)
	if err != nil {
		t.Fatalf("ListAgents after delete: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected 0 remaining agents, got %d", len(remaining))
	}
}

func isErrKind(err error, kind apperr.Kind) bool {
	appErr, ok := errors.AsType[*apperr.Error](err)
	return ok && appErr.Kind == kind
}
