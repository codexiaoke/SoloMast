package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
	"solomast/internal/system"
	systempg "solomast/internal/system/pgstore"
)

func TestHTTPM1AFullIdeaToProjectAndTimelineFlow(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	clk := clock.Fixed{Current: time.Date(2026, 12, 29, 23, 0, 0, 0, time.UTC)}
	cipher, err := crypto.DeriveEnvelopeCipher("http-m1a-e2e-master-key-2026")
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
	projectsStore := projectspg.New(pool, projectspg.TxHooks{
		OnTimeline: func(ctx context.Context, tx pgx.Tx, rec projects.TimelineRecord) error {
			return systemStore.InsertTimelineEventTx(ctx, tx, system.TimelineEvent{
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
		OnAudit: func(ctx context.Context, tx pgx.Tx, rec projects.AuditRecord) error {
			return accessStore.InsertAuditLogTx(ctx, tx, access.AuditEntry{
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
	projectsSvc, err := projects.New(projectsStore, accessSvc, clk)
	if err != nil {
		t.Fatalf("projects.New: %v", err)
	}

	srv := httpapi.NewServer(httpapi.Deps{
		Version:  "0.1.0-test",
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:       pool,
		Clock:    clk,
		Access:   accessSvc,
		Projects: projectsSvc,
		System:   systemSvc,
	})

	// 1. Bootstrap & login.
	bootRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username": "solo",
		"password": "solo-m1a-password-2026!",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap status = %d; body=%s", bootRec.Code, bootRec.Body.String())
	}
	var bootResp generated.BootstrapResponse
	decodeJSON(t, bootRec.Body.Bytes(), &bootResp)
	wsID := bootResp.DefaultWorkspace.Id

	loginRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "solo",
		"password": "solo-m1a-password-2026!",
	}, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d; body=%s", loginRec.Code, loginRec.Body.String())
	}
	cookie := findCookie(loginRec.Result().Cookies(), httpapi.SessionCookieName)
	cookies := []*http.Cookie{cookie}

	// 2. Capture and edit an idea.
	ideaRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/ideas", map[string]any{
		"title":    "Edge Tunnel Manager",
		"summary":  "Manage long-lived frp tunnels",
		"category": "network",
		"tags":     []string{"frp", "go"},
		"pinned":   true,
	}, cookies)
	if ideaRec.Code != http.StatusCreated {
		t.Fatalf("create idea status = %d; body=%s", ideaRec.Code, ideaRec.Body.String())
	}
	var idea generated.Idea
	decodeJSON(t, ideaRec.Body.Bytes(), &idea)

	patchIdeaRec := doJSON(t, srv, http.MethodPatch, "/api/v1/workspaces/"+wsID+"/ideas/"+idea.Id, map[string]any{
		"starred": true,
	}, cookies)
	if patchIdeaRec.Code != http.StatusOK {
		t.Fatalf("patch idea status = %d; body=%s", patchIdeaRec.Code, patchIdeaRec.Body.String())
	}

	// 3. Convert idea twice: first returns 201 created=true, second returns 200 created=false.
	conv1Rec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/ideas/"+idea.Id+"/project", map[string]any{}, cookies)
	if conv1Rec.Code != http.StatusCreated {
		t.Fatalf("convert #1 status = %d, want 201; body=%s", conv1Rec.Code, conv1Rec.Body.String())
	}
	var conv1 generated.ConvertIdeaResponse
	decodeJSON(t, conv1Rec.Body.Bytes(), &conv1)
	if !conv1.Created || conv1.Project.SourceIdeaId == nil || *conv1.Project.SourceIdeaId != idea.Id {
		t.Fatalf("unexpected convert #1 payload: %+v", conv1)
	}

	conv2Rec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/ideas/"+idea.Id+"/project", nil, cookies)
	if conv2Rec.Code != http.StatusOK {
		t.Fatalf("convert #2 status = %d, want 200; body=%s", conv2Rec.Code, conv2Rec.Body.String())
	}
	var conv2 generated.ConvertIdeaResponse
	decodeJSON(t, conv2Rec.Body.Bytes(), &conv2)
	if conv2.Created || conv2.ProjectId != conv1.ProjectId {
		t.Fatalf("unexpected convert #2 payload: %+v, want projectId=%s created=false", conv2, conv1.ProjectId)
	}

	// 4. Register a standalone project and move converted project stage to building.
	manualRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects", map[string]any{
		"name":    "Legacy Docs Site",
		"stage":   "launched",
		"repoUrl": "https://github.com/example/docs",
	}, cookies)
	if manualRec.Code != http.StatusCreated {
		t.Fatalf("create project status = %d; body=%s", manualRec.Code, manualRec.Body.String())
	}

	patchPrjRec := doJSON(t, srv, http.MethodPatch, "/api/v1/workspaces/"+wsID+"/projects/"+conv1.ProjectId, map[string]any{
		"stage": "building",
	}, cookies)
	if patchPrjRec.Code != http.StatusOK {
		t.Fatalf("patch project status = %d; body=%s", patchPrjRec.Code, patchPrjRec.Body.String())
	}

	// 5. List projects filtered by stage=building.
	listPrjRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/projects?stage=building", nil, cookies)
	if listPrjRec.Code != http.StatusOK {
		t.Fatalf("list projects status = %d; body=%s", listPrjRec.Code, listPrjRec.Body.String())
	}
	var prjList generated.ProjectListResponse
	decodeJSON(t, listPrjRec.Body.Bytes(), &prjList)
	if prjList.Total != 1 || prjList.Items[0].Id != conv1.ProjectId {
		t.Fatalf("unexpected filtered projects: %+v", prjList)
	}

	// 6. Query timeline filtered by projectId -> should contain idea.converted and project.stage_changed.
	tlRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/timeline?projectId="+conv1.ProjectId, nil, cookies)
	if tlRec.Code != http.StatusOK {
		t.Fatalf("list timeline status = %d; body=%s", tlRec.Code, tlRec.Body.String())
	}
	var tlList generated.TimelineEventListResponse
	decodeJSON(t, tlRec.Body.Bytes(), &tlList)
	if tlList.Total != 2 {
		t.Fatalf("expected 2 timeline events for converted project, got %d (%+v)", tlList.Total, tlList.Items)
	}
}
