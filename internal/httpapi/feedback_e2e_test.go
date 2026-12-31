package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/feedback"
	feedbackpg "solomast/internal/feedback/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
)

type testProjectsFeedbackBridge struct{ svc *projects.Service }

func (b *testProjectsFeedbackBridge) CreateProjectTask(
	ctx context.Context,
	workspaceID id.WorkspaceID,
	projectID id.ProjectID,
	actorID id.UserID,
	title, description, priority string,
) (id.WorkItemID, error) {
	prio := projects.WorkItemPriorityMedium
	if priority != "" {
		prio = projects.WorkItemPriority(priority)
	}
	created, err := b.svc.CreateWorkItem(ctx, projects.CreateWorkItemInput{
		ActorID: actorID, WorkspaceID: workspaceID, ProjectID: projectID,
		Title: title, Description: description, Status: projects.WorkItemStatusTodo, Priority: prio,
	})
	if err != nil {
		return "", err
	}
	return created.ID, nil
}

func TestFeedbackPortalTriageTrackingAndTaskConversion(t *testing.T) {
	t.Parallel()
	pool := pgdb.OpenTestPool(t)
	clk := clock.Fixed{Current: time.Date(2026, 12, 31, 11, 30, 0, 0, time.UTC)}
	cipher, err := crypto.DeriveEnvelopeCipher("feedback-e2e-master-key-2026-test")
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}
	projectsSvc, err := projects.New(projectspg.New(pool, projectspg.TxHooks{}), accessSvc, clk)
	if err != nil {
		t.Fatalf("projects.New: %v", err)
	}
	feedbackSvc, err := feedback.New(
		feedbackpg.New(pool, accessStore.InsertAuditLogTx),
		accessSvc,
		&testProjectsFeedbackBridge{svc: projectsSvc},
		clk,
	)
	if err != nil {
		t.Fatalf("feedback.New: %v", err)
	}
	handler := httpapi.NewServer(httpapi.Deps{
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:       pool,
		Clock:    clk,
		Access:   accessSvc,
		Projects: projectsSvc,
		Feedback: feedbackSvc,
	})

	// Bootstrap admin and create a managed project.
	rec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]string{
		"username": "admin", "password": "SuperSecretPassword123!", "workspaceName": "Personal",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("bootstrap: %d %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	var boot struct {
		DefaultWorkspace struct {
			ID string `json:"id"`
		} `json:"defaultWorkspace"`
	}
	decodeJSON(t, rec.Body.Bytes(), &boot)
	wsID := boot.DefaultWorkspace.ID

	rec = doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects", map[string]any{
		"name": "SoloMast Web", "slug": "solomast-web", "stage": "launched",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", rec.Code, rec.Body.String())
	}
	var prj generated.Project
	decodeJSON(t, rec.Body.Bytes(), &prj)

	// Unconfigured portal returns 404 with no-store.
	rec = doJSON(t, handler, http.MethodGet, "/api/v1/public/feedback/solomast-web", nil, nil)
	if rec.Code != http.StatusNotFound || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected 404 no-store on disabled portal: %d %v", rec.Code, rec.Header())
	}

	// Enable public feedback portal.
	rec = doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+wsID+"/projects/"+prj.Id+"/feedback-portal", map[string]any{
		"slug":             "solomast-web",
		"enabled":          true,
		"displayName":      "SoloMast 反馈中心",
		"welcomeMessage":   "欢迎提交问题与建议",
		"accentColor":      "#4f46e5",
		"allowPublicBoard": true,
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert portal: %d %s", rec.Code, rec.Body.String())
	}

	// Anonymous user submits feedback with private contact info.
	rec = doJSON(t, handler, http.MethodPost, "/api/v1/public/feedback/solomast-web/items", map[string]any{
		"category":        "bug",
		"title":           "Safari 下导出 CSV 乱码",
		"detail":          "点击导出后中文变成问号",
		"reporterName":    "访客甲",
		"reporterContact": "visitor-secret@example.com",
		"appVersion":      "v1.0.2",
	}, nil)
	if rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("submit public feedback: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "visitor-secret@example.com") {
		t.Fatalf("private contact leaked in submit response: %s", rec.Body.String())
	}
	var sub1 generated.SubmitPublicFeedbackResponse
	decodeJSON(t, rec.Body.Bytes(), &sub1)
	if sub1.TrackingToken == "" || sub1.Item.TrackingCode == "" {
		t.Fatalf("missing tracking token/code: %+v", sub1)
	}

	// Anonymous submission defaults to private: public board must NOT expose it yet.
	rec = doJSON(t, handler, http.MethodGet, "/api/v1/public/feedback/solomast-web", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get public portal: %d %s", rec.Code, rec.Body.String())
	}
	var pubPortal generated.PublicFeedbackPortal
	decodeJSON(t, rec.Body.Bytes(), &pubPortal)
	if len(pubPortal.Items) != 0 {
		t.Fatalf("anonymous submission should stay private until published: %+v", pubPortal.Items)
	}

	// Submit a second duplicate anonymous report so we verify merge tracking privacy.
	rec = doJSON(t, handler, http.MethodPost, "/api/v1/public/feedback/solomast-web/items", map[string]any{
		"category":        "bug",
		"title":           "导出表格中文异常",
		"detail":          "我的私有描述不应该暴露给别人",
		"reporterContact": "other-user@example.com",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit duplicate feedback: %d %s", rec.Code, rec.Body.String())
	}
	var sub2 generated.SubmitPublicFeedbackResponse
	decodeJSON(t, rec.Body.Bytes(), &sub2)

	// Developer lists workspace inbox and sees both items with private contact.
	rec = doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/feedback", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("list inbox: %d %s", rec.Code, rec.Body.String())
	}
	var page generated.FeedbackItemPage
	decodeJSON(t, rec.Body.Bytes(), &page)
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("expected 2 items, got %+v", page)
	}
	var canonical, dup generated.FeedbackItem
	for _, it := range page.Items {
		if it.TrackingCode == sub1.Item.TrackingCode {
			canonical = it
		} else {
			dup = it
		}
	}
	if canonical.ReporterContact != "visitor-secret@example.com" {
		t.Fatalf("workspace should retain reporter contact: %+v", canonical)
	}

	// Convert canonical feedback into a real project work item.
	rec = doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/feedback/"+canonical.Id+"/convert-task", map[string]any{
		"priority": "high",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("convert task: %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec.Body.Bytes(), &canonical)
	if canonical.LinkedWorkItemId == nil || canonical.Status != generated.FeedbackStatusInProgress {
		t.Fatalf("expected linked task & in_progress: %+v", canonical)
	}

	// Publish canonical item, add internal note, mark shipped in v1.0.3, and merge dup into canonical.
	rec = doJSON(t, handler, http.MethodPatch, "/api/v1/workspaces/"+wsID+"/feedback/"+canonical.Id, map[string]any{
		"isPublic":       true,
		"status":         "shipped",
		"shippedVersion": "v1.0.3",
		"publicReply":    "已补上 UTF-8 BOM 并随 v1.0.3 上线。",
		"internalNotes":  "内部排查记录：不要外泄",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("update canonical: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, handler, http.MethodPatch, "/api/v1/workspaces/"+wsID+"/feedback/"+dup.Id, map[string]any{
		"mergedIntoId": canonical.Id,
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("merge duplicate: %d %s", rec.Code, rec.Body.String())
	}

	// Duplicate submitter tracks via their own token: sees shipped v1.0.3 + canonical reply,
	// keeps own title, and NEVER sees canonical's private contact or internal notes.
	rec = doJSON(t, handler, http.MethodGet, "/api/v1/public/feedback/solomast-web/track?token="+url.QueryEscape(sub2.TrackingToken), nil, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("track duplicate: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, secret := range []string{"visitor-secret@example.com", "other-user@example.com", "内部排查记录", "Safari 下导出 CSV 乱码"} {
		if strings.Contains(body, secret) {
			t.Fatalf("leaked %q in merged tracking response: %s", secret, body)
		}
	}
	var tracked generated.TrackedFeedbackItem
	decodeJSON(t, rec.Body.Bytes(), &tracked)
	if !tracked.Merged || tracked.Status != generated.FeedbackStatusShipped || tracked.ShippedVersion != "v1.0.3" || tracked.Title != "导出表格中文异常" {
		t.Fatalf("unexpected merged tracking state: %+v", tracked)
	}

	// Public board shows published canonical item and supports upvote toggle.
	rec = doJSON(t, handler, http.MethodGet, "/api/v1/public/feedback/solomast-web", nil, nil)
	decodeJSON(t, rec.Body.Bytes(), &pubPortal)
	if len(pubPortal.Items) != 1 || pubPortal.Items[0].Id != canonical.Id {
		t.Fatalf("expected 1 public item, got %+v", pubPortal.Items)
	}
	rec = doJSON(t, handler, http.MethodPost, "/api/v1/public/feedback/solomast-web/items/"+canonical.Id+"/upvote", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("upvote 1: %d %s", rec.Code, rec.Body.String())
	}
	var up generated.UpvotePublicFeedbackResponse
	decodeJSON(t, rec.Body.Bytes(), &up)
	if !up.Upvoted || up.UpvoteCount != 1 {
		t.Fatalf("expected upvoted=true count=1, got %+v", up)
	}
	rec = doJSON(t, handler, http.MethodPost, "/api/v1/public/feedback/solomast-web/items/"+canonical.Id+"/upvote", nil, nil)
	decodeJSON(t, rec.Body.Bytes(), &up)
	if up.Upvoted || up.UpvoteCount != 0 {
		t.Fatalf("expected toggle off count=0, got %+v", up)
	}

	// Disabling portal immediately hides all public routes.
	rec = doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+wsID+"/projects/"+prj.Id+"/feedback-portal", map[string]any{
		"slug": "solomast-web", "enabled": false, "allowPublicBoard": true,
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("disable portal: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, handler, http.MethodGet, "/api/v1/public/feedback/solomast-web", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled portal still accessible: %d", rec.Code)
	}
}
