package httpapi_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/feedback"
	feedbackpg "solomast/internal/feedback/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/notify"
	notifypg "solomast/internal/notify/pgstore"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
	"solomast/internal/worker"
)

func TestNotifyCenterAndChannelsE2E(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cipher, err := crypto.DeriveEnvelopeCipher("solomast-notify-test-master-key-0123456789")
	if err != nil {
		t.Fatalf("derive cipher: %v", err)
	}

	var (
		mu              sync.Mutex
		webhookHeaders  []http.Header
		webhookBodies   [][]byte
		feishuBodies    [][]byte
		failWebhookOnce atomic.Bool
	)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		switch r.URL.Path {
		case "/webhook":
			if failWebhookOnce.Swap(false) {
				mu.Unlock()
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			webhookHeaders = append(webhookHeaders, r.Header.Clone())
			webhookBodies = append(webhookBodies, body)
		case "/feishu":
			feishuBodies = append(feishuBodies, body)
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	bgWorker, err := worker.New(worker.Config{Pool: pool, Logger: logger})
	if err != nil {
		t.Fatalf("init river worker: %v", err)
	}

	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("init access service: %v", err)
	}
	projectsSvc, err := projects.New(projectspg.New(pool, projectspg.TxHooks{}), accessSvc, clk)
	if err != nil {
		t.Fatalf("init projects service: %v", err)
	}
	feedbackSvc, err := feedback.New(feedbackpg.New(pool, accessStore.InsertAuditLogTx), accessSvc, nil, clk)
	if err != nil {
		t.Fatalf("init feedback service: %v", err)
	}
	notifyStore := notifypg.New(pool, accessStore.InsertAuditLogTx, bgWorker.EnqueueNotifyDeliveryTx)
	notifySvc, err := notify.New(notifyStore, accessSvc, cipher, clk, notify.WithOutboundPolicy(notify.OutboundPolicy{
		AllowLoopback: true,
	}))
	if err != nil {
		t.Fatalf("init notify service: %v", err)
	}
	bgWorker.BindNotifyDeliveryHandler(notifySvc)
	feedbackSvc.SetOnPublicSubmitted(func(hookCtx context.Context, _ feedback.Portal, item feedback.Item) {
		_, _ = notifySvc.Dispatch(hookCtx, notify.DispatchInput{
			WorkspaceID:  item.WorkspaceID,
			Category:     notify.CategoryFeedback,
			EventType:    "feedback.submitted",
			Severity:     notify.SeverityInfo,
			Title:        "New feedback: " + item.Title,
			Body:         item.Detail,
			LinkPath:     "/feedback?feedbackId=" + item.ID,
			ResourceType: "feedback_item",
			ResourceID:   item.ID,
		})
	})

	workerCtx, cancelWorker := context.WithCancel(ctx)
	workerErrCh := make(chan error, 1)
	go func() { workerErrCh <- bgWorker.Start(workerCtx) }()
	t.Cleanup(func() {
		cancelWorker()
		if wErr := <-workerErrCh; wErr != nil {
			t.Errorf("worker shutdown: %v", wErr)
		}
	})

	handler := httpapi.NewServer(httpapi.Deps{
		Logger:   logger,
		DB:       pool,
		Clock:    clk,
		Access:   accessSvc,
		Projects: projectsSvc,
		Feedback: feedbackSvc,
		Notify:   notifySvc,
	})

	// 1. Bootstrap workspace and sign in.
	bootRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "notifyowner",
		"password":      "StrongPass!234",
		"workspaceName": "Personal",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap status = %d: %s", bootRec.Code, bootRec.Body.String())
	}
	cookies := bootRec.Result().Cookies()
	var bootData struct {
		DefaultWorkspace struct {
			ID string `json:"id"`
		} `json:"defaultWorkspace"`
	}
	decodeJSON(t, bootRec.Body.Bytes(), &bootData)
	wsID := bootData.DefaultWorkspace.ID

	// 2. Create a project and enable its public feedback portal.
	prjRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects", map[string]any{
		"name": "Notify Demo App",
	}, cookies)
	if prjRec.Code != http.StatusCreated {
		t.Fatalf("create project status = %d: %s", prjRec.Code, prjRec.Body.String())
	}
	var prj struct {
		ID string `json:"id"`
	}
	decodeJSON(t, prjRec.Body.Bytes(), &prj)

	portalRec := doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+wsID+"/projects/"+prj.ID+"/feedback-portal", map[string]any{
		"slug":             "notify-demo",
		"enabled":          true,
		"displayName":      "Notify Demo",
		"allowPublicBoard": true,
	}, cookies)
	if portalRec.Code != http.StatusOK {
		t.Fatalf("upsert portal status = %d: %s", portalRec.Code, portalRec.Body.String())
	}

	// 3. Create a signed Webhook channel and a signed Feishu channel.
	webhookSecret := "whsec_super_secret_12345"
	whRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/notification-channels", map[string]any{
		"name":        "Ops Webhook",
		"kind":        "webhook",
		"enabled":     true,
		"events":      []string{"feedback"},
		"minSeverity": "info",
		"config": map[string]any{
			"webhookUrl":    receiver.URL + "/webhook",
			"signingSecret": webhookSecret,
		},
	}, cookies)
	if whRec.Code != http.StatusCreated {
		t.Fatalf("create webhook channel status = %d: %s", whRec.Code, whRec.Body.String())
	}
	if bytes.Contains(whRec.Body.Bytes(), []byte(webhookSecret)) {
		t.Fatalf("channel response leaked signingSecret: %s", whRec.Body.String())
	}
	var whChan struct {
		ID            string `json:"id"`
		TargetSummary string `json:"targetSummary"`
	}
	decodeJSON(t, whRec.Body.Bytes(), &whChan)

	feishuSecret := "fs_secret_98765"
	fsRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/notification-channels", map[string]any{
		"name":        "Feishu On-Call",
		"kind":        "feishu",
		"enabled":     true,
		"events":      []string{"system"},
		"minSeverity": "warn",
		"config": map[string]any{
			"webhookUrl":    receiver.URL + "/feishu",
			"signingSecret": feishuSecret,
		},
	}, cookies)
	if fsRec.Code != http.StatusCreated {
		t.Fatalf("create feishu channel status = %d: %s", fsRec.Code, fsRec.Body.String())
	}
	var fsChan struct {
		ID string `json:"id"`
	}
	decodeJSON(t, fsRec.Body.Bytes(), &fsChan)

	// 4. Test Feishu channel synchronously and verify HMAC-SHA256 sign payload.
	testRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/notification-channels/"+fsChan.ID+"/test", nil, cookies)
	if testRec.Code != http.StatusOK {
		t.Fatalf("test feishu channel status = %d: %s", testRec.Code, testRec.Body.String())
	}
	var testDelivery struct {
		Status     string `json:"status"`
		HTTPStatus int    `json:"httpStatus"`
	}
	decodeJSON(t, testRec.Body.Bytes(), &testDelivery)
	if testDelivery.Status != "succeeded" || testDelivery.HTTPStatus != http.StatusOK {
		t.Fatalf("unexpected test delivery: %+v", testDelivery)
	}
	mu.Lock()
	if len(feishuBodies) != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 feishu body, got %d", len(feishuBodies))
	}
	var fsPayload struct {
		Timestamp string `json:"timestamp"`
		Sign      string `json:"sign"`
		MsgType   string `json:"msg_type"`
	}
	if err := json.Unmarshal(feishuBodies[0], &fsPayload); err != nil {
		mu.Unlock()
		t.Fatalf("unmarshal feishu payload: %v", err)
	}
	mu.Unlock()
	expectedMac := hmac.New(sha256.New, []byte(fsPayload.Timestamp+"\n"+feishuSecret))
	expectedSign := base64.StdEncoding.EncodeToString(expectedMac.Sum(nil))
	if fsPayload.Sign != expectedSign || fsPayload.MsgType != "text" {
		t.Fatalf("feishu signature mismatch: got %q want %q", fsPayload.Sign, expectedSign)
	}

	// 5. Submit anonymous public feedback -> verify automatic in-app inbox message + Webhook delivery with HMAC signature.
	pubRec := doJSON(t, handler, http.MethodPost, "/api/v1/public/feedback/notify-demo/items", map[string]any{
		"category": "bug",
		"title":    "Export button freezes on Safari",
		"detail":   "Clicking export does nothing on Safari 18.",
	}, nil)
	if pubRec.Code != http.StatusCreated {
		t.Fatalf("public feedback submit status = %d: %s", pubRec.Code, pubRec.Body.String())
	}

	// Wait for River worker to deliver webhook.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(webhookBodies)
		mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	if len(webhookBodies) != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 webhook delivery, got %d", len(webhookBodies))
	}
	gotSig := webhookHeaders[0].Get("X-SoloMast-Signature-256")
	whMac := hmac.New(sha256.New, []byte(webhookSecret))
	_, _ = whMac.Write(webhookBodies[0])
	wantSig := "sha256=" + hex.EncodeToString(whMac.Sum(nil))
	mu.Unlock()
	if gotSig != wantSig {
		t.Fatalf("webhook signature mismatch: got %q want %q", gotSig, wantSig)
	}

	// 6. Verify unified inbox lists the notification, unreadCount=1, mark read & acknowledge work.
	listRec := doJSON(t, handler, http.MethodGet, "/api/v1/notifications?unreadOnly=true", nil, cookies)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list notifications status = %d: %s", listRec.Code, listRec.Body.String())
	}
	var inbox struct {
		Items []struct {
			ID       string `json:"id"`
			Category string `json:"category"`
			Title    string `json:"title"`
		} `json:"items"`
		UnreadCount int64 `json:"unreadCount"`
	}
	decodeJSON(t, listRec.Body.Bytes(), &inbox)
	if inbox.UnreadCount != 1 || len(inbox.Items) != 1 || inbox.Items[0].Category != "feedback" {
		t.Fatalf("unexpected inbox: %+v", inbox)
	}

	ackRec := doJSON(t, handler, http.MethodPost, "/api/v1/notifications/"+inbox.Items[0].ID+"/acknowledge", nil, cookies)
	if ackRec.Code != http.StatusOK {
		t.Fatalf("acknowledge status = %d: %s", ackRec.Code, ackRec.Body.String())
	}
	var acked struct {
		ReadAt         *time.Time `json:"readAt"`
		AcknowledgedAt *time.Time `json:"acknowledgedAt"`
	}
	decodeJSON(t, ackRec.Body.Bytes(), &acked)
	if acked.ReadAt == nil || acked.AcknowledgedAt == nil {
		t.Fatalf("expected readAt and acknowledgedAt to be set: %+v", acked)
	}

	// 7. Verify failed test delivery can be manually retried via River and succeeds.
	failWebhookOnce.Store(true)
	failTestRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/notification-channels/"+whChan.ID+"/test", nil, cookies)
	if failTestRec.Code != http.StatusOK {
		t.Fatalf("fail test status = %d: %s", failTestRec.Code, failTestRec.Body.String())
	}
	var failedDel struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		HTTPStatus int    `json:"httpStatus"`
	}
	decodeJSON(t, failTestRec.Body.Bytes(), &failedDel)
	if failedDel.Status != "failed" || failedDel.HTTPStatus != http.StatusInternalServerError {
		t.Fatalf("expected failed 500 delivery, got %+v", failedDel)
	}

	retryRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/notification-deliveries/"+failedDel.ID+"/retry", nil, cookies)
	if retryRec.Code != http.StatusOK {
		t.Fatalf("retry delivery status = %d: %s", retryRec.Code, retryRec.Body.String())
	}

	retryDeadline := time.Now().Add(5 * time.Second)
	var succeeded bool
	for time.Now().Before(retryDeadline) {
		dRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/notification-deliveries?status=succeeded", nil, cookies)
		var dPage struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		decodeJSON(t, dRec.Body.Bytes(), &dPage)
		for _, item := range dPage.Items {
			if item.ID == failedDel.ID {
				succeeded = true
				break
			}
		}
		if succeeded {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !succeeded {
		t.Fatalf("retried delivery %s did not reach succeeded state", failedDel.ID)
	}

	// 8. Verify SSRF policy blocks private/loopback URLs when AllowLoopback is false.
	strictSvc, err := notify.New(notifyStore, accessSvc, cipher, clk)
	if err != nil {
		t.Fatalf("init strict notify service: %v", err)
	}
	wsParsed, _ := id.ParseWorkspace(wsID)
	members, err := notifyStore.ListWorkspaceMemberIDs(ctx, wsParsed)
	if err != nil || len(members) == 0 {
		t.Fatalf("list members: %v", err)
	}
	for _, blocked := range []string{
		"http://example.com/hook",
		"https://127.0.0.1/hook",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.1/internal",
	} {
		_, cErr := strictSvc.CreateChannel(ctx, notify.CreateChannelInput{
			WorkspaceID: wsParsed,
			ActorID:     members[0],
			Name:        "Blocked",
			Kind:        notify.ChannelKindWebhook,
			Enabled:     true,
			Config:      notify.ChannelConfig{WebhookURL: blocked},
		})
		if cErr == nil {
			t.Fatalf("expected SSRF rejection for %s, got nil", blocked)
		}
	}
}
