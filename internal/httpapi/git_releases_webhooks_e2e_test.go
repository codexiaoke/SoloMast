//go:build linux || darwin

package httpapi_test

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/delivery"
	deliverypg "solomast/internal/delivery/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/worker"
)

const webhookSigningKey = "test-only-webhook-key-for-release"

type webhookReceiver struct {
	status          atomic.Int32
	requests        atomic.Int32
	hold            atomic.Bool
	entered, resume chan struct{}
	mu              sync.Mutex
	bodies          map[string]string
}

func (rec *webhookReceiver) serve(t *testing.T) *httptest.Server {
	t.Helper()
	rec.status.Store(200)
	rec.entered, rec.resume = make(chan struct{}), make(chan struct{})
	rec.bodies = make(map[string]string)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.requests.Add(1)
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		key, kind := r.Header.Get("X-SoloMast-Delivery"), r.Header.Get("X-SoloMast-Event")
		var event delivery.WebhookEvent
		if err != nil || json.Unmarshal(raw, &event) != nil || event.ID == "" || event.Type != kind || !id.ValidGitWebhookDelivery(key) || !delivery.VerifyWebhookSignature(webhookSigningKey, raw, r.Header.Get("X-SoloMast-Signature-256")) || strings.Contains(string(raw), webhookSigningKey) {
			t.Error("invalid webhook signature or envelope")
		}
		rec.mu.Lock()
		if prev, ok := rec.bodies[key]; ok && prev != string(raw) {
			t.Error("retry changed event payload")
		}
		rec.bodies[key] = string(raw)
		rec.mu.Unlock()
		if rec.hold.CompareAndSwap(true, false) {
			close(rec.entered)
			select {
			case <-rec.resume:
			case <-r.Context().Done():
				return
			}
		}
		time.Sleep(3 * time.Millisecond)
		code := int(rec.status.Load())
		w.WriteHeader(code)
		if code == 500 {
			_, _ = io.WriteString(w, "secret: "+webhookSigningKey)
		} else {
			_, _ = io.WriteString(w, "accepted")
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func setupReleaseWorker(t *testing.T, f pullFixture, server *httptest.Server) (*access.Service, id.SecretID, *deliverypg.WebhookStore) {
	t.Helper()
	vault := accesspg.New(f.pool)
	cipher, err := crypto.DeriveEnvelopeCipher("git-e2e-secret-for-test-only-1234")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(vault, access.Config{Cipher: cipher, Clock: clock.Real()})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := auth.CreateSecret(t.Context(), access.CreateSecretInput{WorkspaceID: id.WorkspaceID(f.ws), ActorID: id.UserID(f.ownerID), Name: "release", Scope: access.SecretScopePersonal, Kind: access.SecretKindGeneric, Value: webhookSigningKey})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	runner, err := worker.New(worker.Config{Pool: f.pool, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	store := deliverypg.New(f.pool, vault.InsertAuditLogTx)
	git := delivery.New(store, auth, f.client)
	hooks := deliverypg.NewWebhookStore(store, runner.EnqueueGitWebhookTx)
	svc := delivery.NewWebhookService(git, hooks, auth)
	ca := filepath.Join(f.dir, "webhook.pem")
	importFile(t, ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	svc.Policy = delivery.OutboundPolicy{AllowLoopbackForTest: true, TestCAFile: ca}
	store.BindWebhookOutboxQueue(runner.EnqueueGitWebhookOutboxTx)
	runner.BindGitWebhookHandler(svc)
	handler := httpapi.NewServer(httpapi.Deps{Access: auth, Git: git, GitHost: f.client, GitWebhooks: svc, Logger: logger})
	f.owner.handler, f.dev.handler, f.reviewer.handler = handler, handler, handler
	done := make(chan error, 1)
	go func() { done <- runner.Start(t.Context()) }()
	t.Cleanup(func() {
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return auth, secret.ID, hooks
}

func uploadReleaseFile(t *testing.T, p *browsePanel, path, name, data, digest string, public bool, status int) generated.GitAttachment {
	t.Helper()
	if digest == "" {
		digest = fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	}
	path += fmt.Sprintf("/attachments?filename=%s&sizeBytes=%d&sha256=%s", url.QueryEscape(name), len(data), digest)
	if public {
		path += "&public=true"
	}
	req := httptest.NewRequestWithContext(t.Context(), "POST", path, strings.NewReader(data))
	req.Header.Set("Content-Type", "application/octet-stream")
	for _, c := range p.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	p.handler.ServeHTTP(rec, req)
	if rec.Code != status {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var item generated.GitAttachment
	if status == 201 {
		decodeJSON(t, rec.Body.Bytes(), &item)
		if !id.ValidGitAttachment(item.Id) || item.Sha256 != digest || item.SizeBytes != int64(len(data)) || item.Public != public {
			t.Fatalf("bad attachment: %+v", item)
		}
	}
	return item
}

func waitWebhook(t *testing.T, p *browsePanel, path, kind, key, status string, attempts int32) generated.GitWebhookDelivery {
	t.Helper()
	for deadline := time.Now().Add(12 * time.Second); ; {
		var history generated.GitWebhookDeliveryList
		response := p.call(t, "GET", path+"/deliveries", nil, 200, &history)
		if strings.Contains(response.Body.String(), webhookSigningKey) {
			t.Fatal("receiver leaked a secret")
		}
		for _, v := range history.Items {
			if v.EventType == kind && (key == "" || v.Id == key) && v.Attempts >= attempts && string(v.Status) == status {
				return v
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %s %s %s: %+v", kind, key, status, history.Items)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

func TestGitReleaseDraftPin(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	owner := f.owner
	var draft generated.GitRelease
	owner.call(t, "POST", f.path+"/releases", map[string]string{"tagName": "stable", "title": "Draft", "targetRef": "main"}, 201, &draft)
	path := f.path + "/releases/" + draft.Id
	// Binary uploads bypass the JSON limit and remain private when public is omitted.
	uploadReleaseFile(t, owner, path, "large.bin", strings.Repeat("a", (2<<20)+1), "", false, 201)
	owner.call(t, "DELETE", f.path+"/tags", map[string]string{"name": "stable", "expectedOid": draft.TagOid}, 204, nil)
	publish := func(code string) {
		t.Helper()
		rec := owner.call(t, "PATCH", path, map[string]any{"draft": false, "targetRef": "main"}, 409, nil)
		if !strings.Contains(rec.Body.String(), code) {
			t.Fatal(rec.Body.String())
		}
		var current generated.GitRelease
		owner.call(t, "GET", path, nil, 200, &current)
		if !current.Draft || current.TagOid != draft.TagOid {
			t.Fatal("publication silently repinned the tag")
		}
	}
	publish("RELEASE_TAG_MISSING")
	newHead := f.edit(t, "main", draft.CommitOid, "updated")
	owner.call(t, "POST", f.path+"/tags", map[string]string{"name": "stable", "targetRef": "main"}, 204, nil)
	publish("RELEASE_TAG_DRIFTED")
	owner.call(t, "PATCH", path, map[string]string{"tagName": "stable"}, 200, nil)
	owner.call(t, "PATCH", path, map[string]bool{"draft": false}, 200, &draft)
	if draft.TagOid != newHead || draft.Draft {
		t.Fatal("explicitly updated draft was not published")
	}
}

func TestGitReleasesAndWebhooks(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	var receiver webhookReceiver
	server := receiver.serve(t)
	auth, secret, store := setupReleaseWorker(t, f, server)
	owner := f.owner
	hooks := f.path + "/webhooks"
	f.dev.call(t, "GET", hooks, nil, 403, nil)
	for _, bad := range []map[string]any{
		{"targetUrl": "https://user:pass@example.com", "events": []string{"push"}},
		{"targetUrl": server.URL, "events": []string{"ping"}},
		{"targetUrl": server.URL, "events": []string{}},
	} {
		owner.call(t, "POST", hooks, bad, 400, nil)
	}
	modelKey, err := auth.CreateSecret(t.Context(), access.CreateSecretInput{WorkspaceID: id.WorkspaceID(f.ws), ActorID: id.UserID(f.ownerID), Name: "model", Scope: access.SecretScopeWorkspace, Kind: access.SecretKindLLMAPIKey, Value: webhookSigningKey})
	if err != nil {
		t.Fatal(err)
	}
	if rec := owner.call(t, "POST", hooks, map[string]any{"targetUrl": server.URL, "events": []string{"push"}, "secretId": modelKey.ID}, 403, nil); !strings.Contains(rec.Body.String(), "SECRET_PURPOSE_FORBIDDEN") {
		t.Fatal(rec.Body.String())
	}
	var hook generated.GitWebhook
	owner.call(t, "POST", hooks, map[string]any{"targetUrl": server.URL + "?token=hidden-token", "events": []string{"release", "pull_request", "push"}, "secretId": secret}, 201, &hook)
	if hook.TargetUrl != server.URL || !id.ValidGitWebhook(hook.Id) || !hook.RequiresSecret || !hook.Active {
		t.Fatal("missing subscription")
	}
	hookPath := hooks + "/" + hook.Id
	var subscriptions generated.GitWebhookList
	owner.call(t, "GET", hooks, nil, 200, &subscriptions)
	if len(subscriptions.Items) != 1 || subscriptions.Items[0].Id != hook.Id || subscriptions.Items[0].TargetUrl != server.URL {
		t.Fatal("missing webhook in list")
	}
	owner.call(t, "PATCH", hookPath, map[string]any{"secretId": id.NewSecret().String()}, 404, nil)
	f.dev.call(t, "POST", hookPath+"/ping", nil, 403, nil)
	owner.call(t, "PATCH", f.path, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
	list, public := f.path+"/releases", "/api/v1/public/repositories/"+f.ws+"/code/releases"
	input := map[string]any{"tagName": "v1", "targetRef": "main", "title": "Version one", "body": "notes"}
	f.dev.call(t, "POST", list, input, 403, nil)
	var draft generated.GitRelease
	owner.call(t, "POST", list, input, 201, &draft)
	if !draft.Draft || draft.TagState != "matched" || draft.TagOid != draft.CommitOid || draft.CommitOid != f.readme(t).CommitOid || !id.ValidGitRelease(draft.Id) {
		t.Fatalf("bad draft %+v", draft)
	}
	path, anon := list+"/"+draft.Id, public+"/"+draft.Id
	const data = "<html><script>alert(1)</script></html>"
	uploadReleaseFile(t, owner, path, "bad", data, strings.Repeat("0", 64), true, 400)
	uploadReleaseFile(t, owner, path, "../x", data, "", true, 400)
	file := uploadReleaseFile(t, owner, path, "demo.html", data, "", true, 201)
	uploadReleaseFile(t, owner, path, "demo.html", data, "", true, 409)
	owner.call(t, "POST", f.path+"/grants", map[string]any{"userId": f.devID, "role": "maintainer"}, 201, nil)
	uploadReleaseFile(t, f.dev, path, "public.bin", data, "", true, 403)
	f.dev.call(t, "PATCH", path, map[string]bool{"draft": false}, 403, nil)
	internal := uploadReleaseFile(t, f.dev, path, "internal.svg", "<svg/>", "", false, 201)
	download := "/attachments/" + file.Id
	privateFile := "/attachments/" + internal.Id
	checkFile := func(panel *browsePanel, base string) {
		t.Helper()
		rec := panel.call(t, "GET", base+download, nil, 200, nil)
		h := rec.Header()
		if rec.Body.String() != data || h.Get("Content-Type") != "application/octet-stream" || h.Get("Content-Disposition") != `attachment; filename="demo.html"` || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" {
			t.Fatal(h, rec.Body.String())
		}
	}
	checkFile(owner, path)
	for _, x := range []struct {
		panel *browsePanel
		base  string
	}{{f.reviewer, list}, {owner, public}} {
		var page generated.GitReleaseList
		x.panel.call(t, "GET", x.base, nil, 200, &page)
		if len(page.Items) != 0 {
			t.Fatal("draft exposed")
		}
		x.panel.call(t, "GET", x.base+"/"+draft.Id, nil, 404, nil)
		x.panel.call(t, "GET", x.base+"/"+draft.Id+download, nil, 404, nil)
	}
	// Hold a draft upload open until after publication. It must not silently become public.
	reader, writer := io.Pipe()
	defer func() { _ = writer.Close() }()
	req := httptest.NewRequestWithContext(t.Context(), "POST", path+fmt.Sprintf("/attachments?filename=late.html&sizeBytes=4&sha256=%x", sha256.Sum256([]byte("late"))), reader)
	req.Header.Set("Content-Type", "application/octet-stream")
	for _, cookie := range owner.cookies {
		req.AddCookie(cookie)
	}
	uploaded := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		owner.handler.ServeHTTP(rec, req)
		_ = reader.Close()
		uploaded <- rec.Code
	}()
	if _, err := io.WriteString(writer, "late"); err != nil {
		t.Fatal(err)
	}
	var published generated.GitRelease
	owner.call(t, "PATCH", path, map[string]bool{"draft": false}, 200, &published)
	_ = writer.Close()
	if code := <-uploaded; code != 409 {
		t.Errorf("upload crossed draft publication: %d", code)
	}
	if published.Draft || published.PublishedAt == nil || len(published.Attachments) != 2 {
		t.Fatal("publication failed")
	}
	event := waitWebhook(t, owner, hookPath, "release", "", "succeeded", 1)
	if event.LastStatusCode != 200 || event.DurationMs < 1 || event.LastResponseSummary != "accepted" || event.DeliveredAt == nil {
		t.Fatal(event)
	}
	var outboxID string
	if err := f.pool.QueryRow(t.Context(), `SELECT id FROM delivery.webhook_outbox
		WHERE workspace_id=$1 AND repository_id=$2 AND event_id=$3 AND dispatched_at IS NOT NULL`, f.ws, f.repo, event.EventId).Scan(&outboxID); err != nil {
		t.Fatal(err)
	}
	if err := store.DispatchOutbox(t.Context(), f.ws, outboxID); err != nil {
		t.Fatal(err)
	}
	owner.call(t, "PATCH", path, map[string]bool{"draft": true}, 409, nil)
	owner.call(t, "PATCH", path, map[string]string{"tagName": "other"}, 409, nil)
	owner.call(t, "PATCH", path, map[string]string{"body": "edited"}, 200, nil)
	checkState := func(want string) {
		t.Helper()
		var got generated.GitRelease
		owner.call(t, "GET", anon, nil, 200, &got)
		if string(got.TagState) != want || got.TagOid != draft.TagOid || got.CommitOid != draft.CommitOid || len(got.Attachments) != 1 || got.Attachments[0].Id != file.Id {
			t.Fatalf("bad public snapshot: %+v", got)
		}
		checkFile(owner, anon)
	}
	checkState("matched")
	checkFile(f.reviewer, path)
	owner.call(t, "GET", anon+privateFile, nil, 404, nil)
	owner.call(t, "DELETE", f.path+"/tags", map[string]string{"name": "v1", "expectedOid": draft.TagOid}, 204, nil)
	checkState("missing")
	owner.call(t, "POST", f.path+"/tags", map[string]any{"name": "v1", "targetRef": "main", "annotated": true, "message": "new annotation"}, 204, nil)
	checkState("drifted")
	// The privacy transition intentionally invalidates all work still queued.
	var beforePrivacy generated.GitWebhookDeliveryList
	// The privacy transition can disable events still in the outbox. Wait for all three tag changes and the publication.
	for deadline := time.Now().Add(10 * time.Second); ; {
		owner.call(t, "GET", hookPath+"/deliveries", nil, 200, &beforePrivacy)
		if len(beforePrivacy.Items) == 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("undispatched events: %+v", beforePrivacy.Items)
		}
		time.Sleep(30 * time.Millisecond)
	}
	for _, v := range beforePrivacy.Items {
		waitWebhook(t, owner, hookPath, v.EventType, v.Id, "succeeded", 1)
	}
	owner.call(t, "PATCH", f.path, map[string]string{"visibility": "private"}, 200, nil)
	owner.call(t, "POST", hookPath+"/ping", nil, 409, nil)
	owner.call(t, "PATCH", hookPath, map[string]bool{"active": true}, 200, nil)
	for _, endpoint := range []string{public, anon, anon + download} {
		owner.call(t, "GET", endpoint, nil, 404, nil)
	}
	owner.call(t, "DELETE", path+privateFile, nil, 204, nil)
	owner.call(t, "GET", path+privateFile, nil, 404, nil)
	owner.call(t, "DELETE", path, nil, 204, nil)
	owner.call(t, "GET", path+download, nil, 404, nil)
	input["draft"] = false
	var annotated generated.GitRelease
	owner.call(t, "POST", list, input, 201, &annotated)
	if annotated.TagOid == draft.TagOid || annotated.CommitOid != draft.CommitOid || annotated.TagState != "matched" {
		t.Fatalf("annotation not peeled: %+v", annotated)
	}
	pr := f.create(t, "feature", false, "change")
	f.dev.call(t, "PATCH", f.url(pr), map[string]string{"state": "closed"}, 200, nil)
	f.dev.call(t, "PATCH", f.url(pr), map[string]string{"state": "open"}, 200, nil)
	f.merge(t, pr, "merge", true)
	waitWebhook(t, owner, hookPath, "pull_request", "", "succeeded", 1)
	waitWebhook(t, owner, hookPath, "push", "", "succeeded", 1)
	var history generated.GitWebhookDeliveryList
	for deadline := time.Now().Add(8 * time.Second); ; {
		owner.call(t, "GET", hookPath+"/deliveries", nil, 200, &history)
		counts := map[string]int{}
		for _, v := range history.Items {
			if v.Status == "succeeded" {
				counts[v.EventType]++
			}
		}
		if counts["release"] == 2 && counts["pull_request"] == 4 && counts["push"] == 7 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("event counts %v", counts)
		}
		time.Sleep(30 * time.Millisecond)
	}
	receiver.status.Store(500)
	var ping, again generated.GitWebhookDelivery
	owner.call(t, "POST", hookPath+"/ping", nil, 202, &ping)
	failed := waitWebhook(t, owner, hookPath, "ping", ping.Id, "failed", 1)
	if failed.LastStatusCode != 500 || failed.LastResponseSummary != "[REDACTED]" {
		t.Fatal(failed)
	}
	retry := hookPath + "/deliveries/" + ping.Id + "/retry"
	receiver.status.Store(200)
	owner.call(t, "POST", retry, nil, 202, &again)
	if again.Id != ping.Id || again.EventId != ping.EventId {
		t.Fatal("retry changed identity")
	}
	success := waitWebhook(t, owner, hookPath, "ping", ping.Id, "succeeded", 2)
	var count int32
	if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM delivery.webhook_attempts WHERE workspace_id=$1 AND repository_id=$2 AND delivery_id=$3", f.ws, f.repo, ping.Id).Scan(&count); err != nil || count != success.Attempts {
		t.Fatal(count, err)
	}
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM river.river_job WHERE kind='git.webhook' AND (args - 'workspaceId' - 'deliveryId' <> '{}'::jsonb OR queue <> 'notify' OR max_attempts <> 4)`).Scan(&count); err != nil || count != 0 {
		t.Fatal("invalid River payload", err)
	}
	// A manual retry must join an automatic retry already in flight.
	receiver.status.Store(500)
	var automatic generated.GitWebhookDelivery
	owner.call(t, "POST", hookPath+"/ping", nil, 202, &automatic)
	waitWebhook(t, owner, hookPath, "ping", automatic.Id, "failed", 1)
	receiver.status.Store(200)
	receiver.hold.Store(true)
	select {
	case <-receiver.entered:
	case <-time.After(12 * time.Second):
		t.Fatal("automatic retry did not start")
	}
	owner.call(t, "POST", hookPath+"/deliveries/"+automatic.Id+"/retry", nil, 202, nil)
	close(receiver.resume)
	waitWebhook(t, owner, hookPath, "ping", automatic.Id, "succeeded", 2)
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM river.river_job WHERE kind='git.webhook' AND args->>'workspaceId'=$1 AND args->>'deliveryId'=$2`, f.ws, automatic.Id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("manual retry duplicated an active automatic retry: %d %v", count, err)
	}
	if err := auth.DeleteSecret(t.Context(), id.UserID(f.ownerID), id.WorkspaceID(f.ws), secret, ""); err != nil {
		t.Fatal(err)
	}
	before := receiver.requests.Load()
	owner.call(t, "PATCH", hookPath, map[string]bool{"active": true}, 200, &hook)
	if !hook.RequiresSecret {
		t.Fatal("deleted key silently disabled signing")
	}
	owner.call(t, "POST", retry, nil, 202, &again)
	missing := waitWebhook(t, owner, hookPath, "ping", ping.Id, "failed", success.Attempts+1)
	if missing.LastError != "SECRET_NOT_FOUND" || missing.LastStatusCode != 0 || receiver.requests.Load() != before {
		t.Fatal("unexpected send after vault deletion", missing)
	}
	owner.call(t, "PATCH", hookPath, map[string]bool{"active": false}, 200, nil)
	owner.call(t, "POST", hookPath+"/ping", nil, 409, nil)
	owner.call(t, "DELETE", hookPath, nil, 204, nil)
	owner.call(t, "GET", hookPath+"/deliveries", nil, 404, nil)
	owner.call(t, "PATCH", f.path, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
	final := list + "/" + annotated.Id
	publishedFile := uploadReleaseFile(t, owner, final, "empty", "", "", true, 201)
	publicFile := public + "/" + annotated.Id + "/attachments/" + publishedFile.Id
	owner.call(t, "GET", publicFile, nil, 200, nil)
	owner.call(t, "POST", f.path+"/archive", nil, 200, nil)
	owner.call(t, "PATCH", final, map[string]string{"body": "blocked"}, 409, nil)
	owner.call(t, "GET", publicFile, nil, 200, nil)
	owner.call(t, "POST", f.path+"/unarchive", nil, 200, nil)
	f.stop()
	owner.call(t, "GET", list+"/"+annotated.Id, nil, 200, &annotated)
	if annotated.TagState != "unknown" {
		t.Fatal("unavailable host reported tag deletion")
	}
	owner.call(t, "DELETE", f.path, map[string]string{"confirmName": "code"}, 204, nil)
	for _, path := range []string{public, public + "/" + annotated.Id, publicFile} {
		owner.call(t, "GET", path, nil, 404, nil)
	}
}

func TestGitNativePushWebhook(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	var receiver webhookReceiver
	server := receiver.serve(t)
	_, secret, store := setupReleaseWorker(t, f, server)
	var hook generated.GitWebhook
	f.owner.call(t, "POST", f.path+"/webhooks", map[string]any{"targetUrl": server.URL, "events": []string{"push"}, "secretId": secret}, 201, &hook)
	var token generated.IssuedGitCredential
	f.owner.call(t, "POST", f.path+"/credentials", map[string]any{"kind": "token", "writable": true, "expiresInHours": 1}, 201, &token)
	f.git(token.Token, true, "clone", "https://"+f.webAddr+"/"+f.ws+"/code.git", "native")
	f.git(token.Token, true, "-C", "native", "push", "origin", "HEAD:refs/heads/webhook-test")
	delivered := waitWebhook(t, f.owner, f.path+"/webhooks/"+hook.Id, "push", "", "succeeded", 1)
	receiver.mu.Lock()
	raw := receiver.bodies[delivered.Id]
	receiver.mu.Unlock()
	var event delivery.WebhookEvent
	if json.Unmarshal([]byte(raw), &event) != nil || event.Action != "git.push" || event.ID != delivered.EventId || !strings.Contains(raw, "refs/heads/webhook-test") || strings.Contains(raw, *token.Token) {
		t.Fatalf("invalid native push envelope: %s", raw)
	}
	var key string
	if err := f.pool.QueryRow(t.Context(), `SELECT o.id FROM delivery.webhook_outbox o JOIN delivery.git_pushes p
 ON p.workspace_id=o.workspace_id AND p.repository_id=o.repository_id AND p.id=o.event_id
 WHERE o.workspace_id=$1 AND o.repository_id=$2 AND o.event_id=$3 AND o.dispatched_at IS NOT NULL AND p.finished_at IS NOT NULL`, f.ws, f.repo, event.ID).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if err := store.DispatchOutbox(t.Context(), f.ws, key); err != nil || receiver.requests.Load() != 1 {
		t.Fatalf("duplicate dispatch: %v", err)
	}
}
