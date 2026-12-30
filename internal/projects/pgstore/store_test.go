package pgstore_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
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

func setupProjectsPGStack(t *testing.T, failEventType string) (*projects.Service, *system.Service, *access.Service, id.UserID, id.WorkspaceID, func(string)) {
	t.Helper()
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	cipher, err := crypto.DeriveEnvelopeCipher("projects-pg-test-master-key-2026")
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

	var (
		failMu      sync.Mutex
		failOnEvent = failEventType
	)
	setFailEvent := func(evType string) {
		failMu.Lock()
		defer failMu.Unlock()
		failOnEvent = evType
	}

	projectsStore := projectspg.New(pool, projectspg.TxHooks{
		OnTimeline: func(ctx context.Context, tx pgx.Tx, rec projects.TimelineRecord) error {
			failMu.Lock()
			blocked := failOnEvent
			failMu.Unlock()
			if blocked != "" && rec.EventType == blocked {
				return errors.New("injected timeline failure")
			}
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

	boot, err := accessSvc.Bootstrap(t.Context(), access.BootstrapInput{
		Username: "pgowner",
		Password: "projects-pg-password-2026!",
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	return projectsSvc, systemSvc, accessSvc, boot.User.ID, boot.DefaultWorkspace.ID, setFailEvent
}

func TestPGConcurrentConvertIdeaCreatesSingleProject(t *testing.T) {
	t.Parallel()

	prjSvc, sysSvc, _, userID, wsID, _ := setupProjectsPGStack(t, "")
	ctx := t.Context()

	idea, err := prjSvc.CreateIdea(ctx, projects.CreateIdeaInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		Title:       "Concurrent Launch Idea",
		Summary:     "Click twice from desktop and phone simultaneously",
	})
	if err != nil {
		t.Fatalf("CreateIdea: %v", err)
	}

	const workers = 4
	var (
		wg           sync.WaitGroup
		createdCount atomic.Int32
		reusedCount  atomic.Int32
		projectIDs   = make([]id.ProjectID, workers)
		start        = make(chan struct{})
	)

	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			res, convErr := prjSvc.ConvertIdea(ctx, projects.ConvertIdeaInput{
				ActorID:     userID,
				WorkspaceID: wsID,
				IdeaID:      idea.ID,
			})
			if convErr != nil {
				t.Errorf("worker %d ConvertIdea error: %v", idx, convErr)
				return
			}
			projectIDs[idx] = res.ProjectID
			if res.Created {
				createdCount.Add(1)
			} else {
				reusedCount.Add(1)
			}
		}(i)
	}

	close(start)
	wg.Wait()

	if createdCount.Load() != 1 || reusedCount.Load() != workers-1 {
		t.Fatalf("concurrent conversion counts: created=%d reused=%d, want 1/%d",
			createdCount.Load(), reusedCount.Load(), workers-1)
	}
	wantPrjID := projectIDs[0]
	for i, got := range projectIDs {
		if got.IsZero() || got != wantPrjID {
			t.Fatalf("worker %d projectID = %q, want %q", i, got, wantPrjID)
		}
	}

	// Only one project and one idea.converted timeline event must exist.
	prjPage, err := prjSvc.ListProjects(ctx, userID, projects.ListProjectsFilter{WorkspaceID: wsID})
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if prjPage.Total != 1 {
		t.Fatalf("expected exactly 1 project, got %d", prjPage.Total)
	}

	tlPage, err := sysSvc.ListTimeline(ctx, userID, system.ListTimelineFilter{
		WorkspaceID: wsID,
		EventType:   "idea.converted",
	})
	if err != nil {
		t.Fatalf("ListTimeline: %v", err)
	}
	if tlPage.Total != 1 || tlPage.Items[0].ProjectID != wantPrjID {
		t.Fatalf("expected 1 idea.converted timeline event for %s, got total=%d items=%+v", wantPrjID, tlPage.Total, tlPage.Items)
	}
}

func TestPGConvertIdeaRollsBackAtomicallyOnTimelineFailure(t *testing.T) {
	t.Parallel()

	prjSvc, sysSvc, _, userID, wsID, setFailEvent := setupProjectsPGStack(t, "")
	ctx := t.Context()

	idea, err := prjSvc.CreateIdea(ctx, projects.CreateIdeaInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		Title:       "Atomic Rollback Test",
	})
	if err != nil {
		t.Fatalf("CreateIdea: %v", err)
	}

	setFailEvent("idea.converted")
	if _, err := prjSvc.ConvertIdea(ctx, projects.ConvertIdeaInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		IdeaID:      idea.ID,
	}); err == nil {
		t.Fatalf("expected ConvertIdea to fail when timeline write fails")
	}

	// Entire conversion transaction must have rolled back.
	reloaded, err := prjSvc.GetIdea(ctx, userID, wsID, idea.ID)
	if err != nil {
		t.Fatalf("GetIdea after rollback: %v", err)
	}
	if reloaded.Status != projects.IdeaStatusActive || !reloaded.ProjectID.IsZero() {
		t.Fatalf("idea should remain unconverted after rollback, got status=%q projectID=%q", reloaded.Status, reloaded.ProjectID)
	}

	prjPage, err := prjSvc.ListProjects(ctx, userID, projects.ListProjectsFilter{WorkspaceID: wsID})
	if err != nil {
		t.Fatalf("ListProjects after rollback: %v", err)
	}
	if prjPage.Total != 0 {
		t.Fatalf("expected 0 projects after rollback, got %d", prjPage.Total)
	}

	// Clearing the injected fault allows conversion to succeed cleanly on retry.
	setFailEvent("")
	conv, err := prjSvc.ConvertIdea(ctx, projects.ConvertIdeaInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		IdeaID:      idea.ID,
	})
	if err != nil || !conv.Created {
		t.Fatalf("retry ConvertIdea = (%+v, %v), want created=true", conv, err)
	}

	tlPage, err := sysSvc.ListTimeline(ctx, userID, system.ListTimelineFilter{
		WorkspaceID: wsID,
		ProjectID:   conv.ProjectID,
	})
	if err != nil || tlPage.Total != 1 {
		t.Fatalf("timeline after retry = (%d, %v), want 1 event", tlPage.Total, err)
	}
}

func TestPGFiltersAndCrossWorkspaceIsolation(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	clk := clock.Fixed{Current: time.Date(2026, 12, 29, 22, 0, 0, 0, time.UTC)}
	cipher, err := crypto.DeriveEnvelopeCipher("projects-iso-test-master-key-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}

	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}
	prjSvc, err := projects.New(projectspg.New(pool, projectspg.TxHooks{}), accessSvc, clk)
	if err != nil {
		t.Fatalf("projects.New: %v", err)
	}

	boot, err := accessSvc.Bootstrap(ctx, access.BootstrapInput{
		Username: "isoowner",
		Password: "iso-owner-password-2026!",
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	wsA := boot.DefaultWorkspace.ID
	userA := boot.User.ID

	// Provision a separate workspace B owned by user B.
	userB, err := accessStore.CreateUser(ctx, access.User{
		ID:           id.NewUser(),
		Username:     "isob",
		DisplayName:  "User B",
		PasswordHash: "unused",
		Role:         access.RoleMember,
		IsActive:     true,
	})
	if err != nil {
		t.Fatalf("CreateUser B: %v", err)
	}
	wsB, err := accessStore.CreateWorkspace(ctx, access.Workspace{
		ID:   id.NewWorkspace(),
		Slug: "team-b",
		Name: "Team B",
		Kind: access.WorkspaceKindTeam,
	})
	if err != nil {
		t.Fatalf("CreateWorkspace B: %v", err)
	}
	if _, err := accessStore.InsertWorkspaceMember(ctx, access.WorkspaceMember{
		WorkspaceID: wsB.ID,
		UserID:      userB.ID,
		Role:        access.WorkspaceRoleOwner,
	}); err != nil {
		t.Fatalf("InsertWorkspaceMember B: %v", err)
	}

	ideaA, err := prjSvc.CreateIdea(ctx, projects.CreateIdeaInput{
		ActorID:     userA,
		WorkspaceID: wsA,
		Title:       "100% Native Go Runner",
		Summary:     "Zero python dependencies",
		Category:    "infra",
		Tags:        []string{"go", "runner"},
		Starred:     true,
		Pinned:      true,
	})
	if err != nil {
		t.Fatalf("CreateIdea A: %v", err)
	}
	ideaB, err := prjSvc.CreateIdea(ctx, projects.CreateIdeaInput{
		ActorID:     userB.ID,
		WorkspaceID: wsB.ID,
		Title:       "Secret Team B Idea",
	})
	if err != nil {
		t.Fatalf("CreateIdea B: %v", err)
	}

	// Literal "%" in search query must match "100% Native Go Runner" without acting as wildcard for everything.
	pctQuery := "100%"
	cat := "infra"
	tag := "go"
	starred := true
	pinned := true
	page, err := prjSvc.ListIdeas(ctx, userA, projects.ListIdeasFilter{
		WorkspaceID: wsA,
		Category:    &cat,
		Tag:         &tag,
		Starred:     &starred,
		Pinned:      &pinned,
		Query:       &pctQuery,
	})
	if err != nil {
		t.Fatalf("ListIdeas filtered: %v", err)
	}
	if page.Total != 1 || page.Items[0].ID != ideaA.ID {
		t.Fatalf("unexpected filtered ideas: total=%d items=%+v", page.Total, page.Items)
	}

	// User A cannot access workspace B or look up ideaB under workspace A.
	_, err = prjSvc.GetIdea(ctx, userA, wsB.ID, ideaB.ID)
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindForbidden {
		t.Fatalf("userA reading wsB err = %v, want 403", err)
	}
	_, err = prjSvc.GetIdea(ctx, userA, wsA, ideaB.ID)
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindNotFound {
		t.Fatalf("userA looking up wsB idea inside wsA err = %v, want 404", err)
	}
}

func TestPGIdeaCategoryCRUDAndIdeaSync(t *testing.T) {
	t.Parallel()

	prjSvc, _, _, userID, wsID, _ := setupProjectsPGStack(t, "")
	ctx := t.Context()

	// Fresh workspace starts with zero categories (no hardcoded seed rows).
	cats, err := prjSvc.ListIdeaCategories(ctx, userID, wsID)
	if err != nil {
		t.Fatalf("ListIdeaCategories initial: %v", err)
	}
	if len(cats) != 0 {
		t.Fatalf("expected 0 initial categories, got %d", len(cats))
	}

	// Creating an idea with a custom category name auto-persists an idea_categories row.
	idea1, err := prjSvc.CreateIdea(ctx, projects.CreateIdeaInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		Title:       "Local SQLite Browser",
		Category:    "DevTools",
	})
	if err != nil {
		t.Fatalf("CreateIdea with custom category: %v", err)
	}
	if idea1.CategoryID.IsZero() || idea1.Category != "DevTools" {
		t.Fatalf("expected auto-created category link, got id=%q name=%q", idea1.CategoryID, idea1.Category)
	}

	// Case-insensitive duplicate category creation must fail with 409 conflict.
	_, err = prjSvc.CreateIdeaCategory(ctx, projects.CreateIdeaCategoryInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		Name:        "devtools",
	})
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindConflict {
		t.Fatalf("duplicate category err = %v, want 409 conflict", err)
	}

	// Renaming the category atomically updates linked ideas.
	renamed := "Engineering Tools"
	updatedCat, err := prjSvc.UpdateIdeaCategory(ctx, projects.UpdateIdeaCategoryInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		CategoryID:  idea1.CategoryID,
		Name:        &renamed,
	})
	if err != nil {
		t.Fatalf("UpdateIdeaCategory: %v", err)
	}
	if updatedCat.Name != renamed || updatedCat.IdeaCount != 1 {
		t.Fatalf("unexpected updated category: %+v", updatedCat)
	}
	reloadedIdea, err := prjSvc.GetIdea(ctx, userID, wsID, idea1.ID)
	if err != nil {
		t.Fatalf("GetIdea after rename: %v", err)
	}
	if reloadedIdea.Category != renamed {
		t.Fatalf("idea.Category = %q, want %q", reloadedIdea.Category, renamed)
	}

	// Deleting the category unlinks and clears the classification on existing ideas.
	if err := prjSvc.DeleteIdeaCategory(ctx, userID, wsID, idea1.CategoryID, "127.0.0.1"); err != nil {
		t.Fatalf("DeleteIdeaCategory: %v", err)
	}
	clearedIdea, err := prjSvc.GetIdea(ctx, userID, wsID, idea1.ID)
	if err != nil {
		t.Fatalf("GetIdea after delete: %v", err)
	}
	if !clearedIdea.CategoryID.IsZero() || clearedIdea.Category != "" {
		t.Fatalf("expected cleared category after delete, got id=%q name=%q", clearedIdea.CategoryID, clearedIdea.Category)
	}
}

func TestPGWorkItemsPrivacyAndSchedule(t *testing.T) {
	t.Parallel()

	prjSvc, _, _, userID, wsID, _ := setupProjectsPGStack(t, "")
	ctx := t.Context()

	prj, err := prjSvc.CreateProject(ctx, projects.CreateProjectInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		Name:        "Work Item Project",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	task, err := prjSvc.CreateWorkItem(ctx, projects.CreateWorkItemInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		ProjectID:   prj.ID,
		Title:       "Ship v1.0 installer",
		Priority:    projects.WorkItemPriorityHigh,
		DueDate:     "2026-12-31",
		PlannedDate: "2026-12-30",
	})
	if err != nil {
		t.Fatalf("CreateWorkItem project task: %v", err)
	}
	if task.DueDate != "2026-12-31" || task.PlannedDate != "2026-12-30" {
		t.Fatalf("unexpected dates: due=%q planned=%q", task.DueDate, task.PlannedDate)
	}

	// Rescheduling personal plannedDate must leave project dueDate intact.
	newPlanned := "2026-12-29"
	doneStatus := projects.WorkItemStatusDone
	updated, err := prjSvc.UpdateWorkItem(ctx, projects.UpdateWorkItemInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		WorkItemID:  task.ID,
		PlannedDate: &newPlanned,
		Status:      &doneStatus,
	})
	if err != nil {
		t.Fatalf("UpdateWorkItem: %v", err)
	}
	if updated.DueDate != "2026-12-31" || updated.PlannedDate != "2026-12-29" || updated.CompletedAt == nil {
		t.Fatalf("unexpected updated item: %+v", updated)
	}

	page, err := prjSvc.ListWorkItems(ctx, userID, projects.ListWorkItemsFilter{
		WorkspaceID: wsID,
		ProjectID:   &prj.ID,
	})
	if err != nil || page.Total != 1 {
		t.Fatalf("ListWorkItems: total=%d err=%v", page.Total, err)
	}

	if err := prjSvc.DeleteWorkItem(ctx, userID, wsID, task.ID, "127.0.0.1"); err != nil {
		t.Fatalf("DeleteWorkItem: %v", err)
	}
}

func TestPGProjectImportPreviewDedupeAndCommit(t *testing.T) {
	t.Parallel()

	prjSvc, _, _, userID, wsID, _ := setupProjectsPGStack(t, "")
	ctx := t.Context()

	existing, err := prjSvc.CreateProject(ctx, projects.CreateProjectInput{
		ActorID:     userID,
		WorkspaceID: wsID,
		Name:        "ClipNote",
		RepoURL:     "https://github.com/xiaoke/clipnote",
	})
	if err != nil {
		t.Fatalf("CreateProject existing: %v", err)
	}

	previews, err := prjSvc.PreviewProjectImport(ctx, userID, wsID, []projects.ImportCandidateInput{
		{Kind: projects.ProjectSourceGitRepo, Locator: "git@github.com:Xiaoke/ClipNote.git", Branch: "main"},
		{Kind: projects.ProjectSourceLocalDir, Locator: "~/code/brand-new-tool", DeviceLabel: "MacBook Pro"},
	})
	if err != nil {
		t.Fatalf("PreviewProjectImport: %v", err)
	}
	if len(previews) != 2 {
		t.Fatalf("expected 2 previews, got %d", len(previews))
	}
	if previews[0].SuggestedAction != "merge" || previews[0].DuplicateOfProjectID != existing.ID {
		t.Fatalf("expected SSH URL to detect duplicate of %s, got %+v", existing.ID, previews[0])
	}
	if previews[1].SuggestedAction != "create" {
		t.Fatalf("expected new local dir to suggest create, got %+v", previews[1])
	}

	summary, err := prjSvc.CommitProjectImport(ctx, userID, wsID, []projects.CommitProjectImportItem{
		{
			Action:          "merge",
			Kind:            projects.ProjectSourceGitRepo,
			Name:            "SSH Mirror",
			Locator:         "git@github.com:Xiaoke/ClipNote.git",
			Branch:          "main",
			TargetProjectID: existing.ID,
		},
		{
			Action:      "create",
			Kind:        projects.ProjectSourceLocalDir,
			Name:        "Brand New Tool",
			Locator:     "~/code/brand-new-tool",
			DeviceLabel: "MacBook Pro",
		},
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("CommitProjectImport: %v", err)
	}
	if summary.MergedCount != 1 || summary.CreatedCount != 1 {
		t.Fatalf("unexpected import summary: %+v", summary)
	}

	sources, err := prjSvc.ListProjectSources(ctx, userID, wsID, existing.ID)
	if err != nil || len(sources) != 1 {
		t.Fatalf("expected 1 merged source on existing project, got %d err=%v", len(sources), err)
	}
}

func TestPGConcurrentWorkItemReparenting(t *testing.T) {
	t.Parallel()
	svc, _, _, actorID, wsID, _ := setupProjectsPGStack(t, "")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	project, err := svc.CreateProject(ctx, projects.CreateProjectInput{ActorID: actorID, WorkspaceID: wsID, Name: "Concurrent task updates"})
	if err != nil {
		t.Fatal(err)
	}
	var ids [2]id.WorkItemID
	for i, title := range []string{"Export", "Pagination"} {
		item, createErr := svc.CreateWorkItem(ctx, projects.CreateWorkItemInput{
			ActorID: actorID, WorkspaceID: wsID, ProjectID: project.ID, Title: title,
		})
		if createErr != nil {
			t.Fatal(createErr)
		}
		ids[i] = item.ID
	}
	start := make(chan struct{})
	var moves sync.WaitGroup
	var results [2]error
	for i := range ids {
		moves.Go(func() {
			<-start
			_, results[i] = svc.UpdateWorkItem(ctx, projects.UpdateWorkItemInput{
				ActorID: actorID, WorkspaceID: wsID, WorkItemID: ids[i],
				Agent: &projects.AgentWorkItemPatch{
					ProjectID: project.ID, AgentID: id.NewAgent(), AgentName: "Dev", ParentID: new(ids[1-i].String()),
				},
			})
		})
	}
	close(start)
	moves.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("expected exactly one valid move: %v", results)
	}
	for i, moveErr := range results {
		if moveErr == nil {
			continue
		}
		if ae, ok := apperr.As(moveErr); !ok || ae.Code != "INVALID_PARENT" {
			t.Fatalf("unexpected error: %v", moveErr)
		}
		child, getErr := svc.GetWorkItem(ctx, actorID, wsID, ids[1-i])
		if getErr != nil || child.ParentID != ids[i] {
			t.Fatalf("invalid child: %+v, err=%v", child, getErr)
		}
		if err := svc.DeleteWorkItem(ctx, actorID, wsID, ids[i], ""); err != nil {
			t.Fatal(err)
		}
		child, getErr = svc.GetWorkItem(ctx, actorID, wsID, ids[1-i])
		if getErr != nil || !child.ParentID.IsZero() || child.ProjectID != project.ID || child.Details == nil || !child.Details.ManagedParent {
			t.Fatalf("expected promoted child with project unchanged: %+v, err=%v", child, getErr)
		}
	}
}
