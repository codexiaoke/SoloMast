//go:build linux || darwin

package httpapi_test

import (
	"context"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/delivery"
	deliverypg "solomast/internal/delivery/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
)

type webhookAdmissionStore struct {
	*deliverypg.WebhookStore
	beforeAdmission func()
}

func (s *webhookAdmissionStore) VerifyWebhookAdmission(ctx context.Context, v delivery.WebhookDelivery, w delivery.Webhook) error {
	if s.beforeAdmission != nil {
		s.beforeAdmission()
		s.beforeAdmission = nil
	}
	return s.WebhookStore.VerifyWebhookAdmission(ctx, v, w)
}

func TestGitOutboundRevocation(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	ctx := t.Context()
	var hits atomic.Int32
	receiver := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer receiver.Close()
	vault := accesspg.New(f.pool)
	cipher, err := crypto.DeriveEnvelopeCipher("git-e2e-secret-for-test-only-1234")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(vault, access.Config{Clock: clock.Real(), Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	store := deliverypg.New(f.pool, vault.InsertAuditLogTx)
	git := delivery.New(store, auth, f.client)
	// Hold each committed job until the intervening policy change has completed.
	var job int64
	hooks := deliverypg.NewWebhookStore(store, func(context.Context, pgx.Tx, string, string) (int64, error) { job++; return job, nil })
	admissions := &webhookAdmissionStore{WebhookStore: hooks}
	service := delivery.NewWebhookService(git, admissions, auth)
	ca := filepath.Join(f.dir, "receiver.pem")
	importFile(t, ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: receiver.Certificate().Raw}))
	service.Policy = delivery.OutboundPolicy{AllowLoopbackForTest: true, TestCAFile: ca}
	var task delivery.MirrorTask
	mirrors := delivery.NewMirrorService(git, deliverypg.NewMirrorStore(store, func(_ context.Context, _ pgx.Tx, work delivery.MirrorTask, _ time.Time) error {
		task = work
		return nil
	}), auth, f.client)
	handler := httpapi.NewServer(httpapi.Deps{Access: auth, Git: git, GitHost: f.client, GitWebhooks: service, GitMirrors: mirrors, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	f.owner.handler, f.dev.handler = handler, handler
	var grant generated.GitGrant
	f.owner.call(t, "POST", f.path+"/grants", map[string]string{"userId": f.devID, "role": "admin"}, 201, &grant)
	subscriptions := f.path + "/webhooks"
	var hook generated.GitWebhook
	f.dev.call(t, "POST", subscriptions, map[string]any{"targetUrl": receiver.URL + "/original", "events": []string{"push"}}, 201, &hook)
	endpoint := subscriptions + "/" + hook.Id
	var ping generated.GitWebhookDelivery
	send := func(code string) {
		t.Helper()
		if err := service.ExecuteDelivery(ctx, f.ws, ping.Id, job); err != nil {
			t.Fatal(err)
		}
		status := "failed"
		if code == "" {
			status = "succeeded"
		}
		v := waitWebhook(t, f.owner, endpoint, "ping", ping.Id, status, 1)
		if v.LastError != code || hits.Load() != 1 || v.Attempts != 1 {
			t.Fatal(v, hits.Load())
		}
	}
	f.owner.call(t, "POST", endpoint+"/ping", nil, 202, &ping)
	send("")
	for _, patch := range []map[string]any{{"targetUrl": receiver.URL + "/new?token=private-value"}, {"events": []string{"release"}}} {
		f.owner.call(t, "POST", endpoint+"/ping", nil, 202, &ping)
		f.owner.call(t, "PATCH", endpoint, patch, 200, nil)
		send("WEBHOOK_CONFIG_CHANGED")
		pullConflict(t, f.owner, endpoint+"/deliveries/"+ping.Id+"/retry", nil, "WEBHOOK_CONFIG_CHANGED")
	}
	f.owner.call(t, "PATCH", f.path, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
	f.owner.call(t, "POST", endpoint+"/ping", nil, 202, &ping)
	admissions.beforeAdmission = func() { f.owner.call(t, "PATCH", f.path, map[string]string{"visibility": "private"}, 200, nil) }
	send("WEBHOOK_CONFIG_CHANGED")
	f.owner.call(t, "PATCH", endpoint, map[string]bool{"active": true}, 200, nil)
	mirrorPath := f.path + "/mirrors"
	var push generated.GitMirror
	f.dev.call(t, "POST", mirrorPath, map[string]any{"direction": "push", "remoteUrl": receiver.URL + "/git", "confirmExternalPublish": true, "syncIntervalMinutes": 5}, 201, &push)
	f.dev.call(t, "POST", mirrorPath+"/"+push.Id+"/sync", nil, 202, nil)
	f.owner.call(t, "POST", endpoint+"/ping", nil, 202, &ping)
	admissions.beforeAdmission = func() { f.owner.call(t, "DELETE", f.path+"/grants/"+grant.Id, nil, 204, nil) }
	send("WEBHOOK_ACTOR_REVOKED")
	if admissions.beforeAdmission != nil {
		t.Fatal("send skipped final admission")
	}
	f.owner.call(t, "POST", endpoint+"/ping", nil, 202, &ping)
	send("WEBHOOK_ACTOR_REVOKED")
	if err = mirrors.ExecuteMirrorSync(ctx, task); err != nil {
		t.Fatal(err)
	}
	var list generated.GitMirrorList
	f.owner.call(t, "GET", mirrorPath, nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].Status != "failed" || list.Items[0].LastErrorCode != "GIT_PERMISSION_DENIED" || hits.Load() != 1 {
		t.Fatal(list, hits.Load())
	}

	for _, transition := range []string{"private", "delete"} {
		f.owner.call(t, "PATCH", endpoint, map[string]bool{"active": true}, 200, nil)
		var active generated.GitMirror
		f.owner.call(t, "POST", mirrorPath, map[string]any{"direction": "push", "remoteUrl": "https://example.org/" + transition, "confirmExternalPublish": true, "syncIntervalMinutes": 5}, 201, &active)
		if active.NextSyncAt == nil {
			t.Fatal("missing scheduled operation")
		}
		if transition == "private" {
			f.owner.call(t, "PATCH", f.path, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
			f.owner.call(t, "PATCH", f.path, map[string]string{"visibility": "private"}, 200, nil)
		} else {
			f.owner.call(t, "DELETE", f.path, map[string]string{"confirmName": "code"}, 204, nil)
			f.owner.call(t, "POST", f.path+"/restore", nil, 200, nil)
		}
		f.owner.call(t, "POST", endpoint+"/ping", nil, 409, nil)
		f.owner.call(t, "GET", mirrorPath, nil, 200, &list)
		for _, m := range list.Items {
			if m.Enabled || m.NextSyncAt != nil || m.ActiveOperationId != "" {
				t.Fatalf("live mirror after %s: %+v", transition, m)
			}
		}
		if err = mirrors.ExecuteMirrorSync(ctx, task); err != nil || hits.Load() != 1 {
			t.Fatal(err, hits.Load())
		}
		if rec := f.owner.call(t, "GET", subscriptions, nil, 200, nil); strings.Contains(rec.Body.String(), "private-value") {
			t.Fatal("query leaked")
		}
	}
}
