//go:build linux || darwin

package httpapi_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	deliverypg "solomast/internal/delivery/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/worker"
)

func startBackupPanel(t *testing.T, f pullFixture) (*delivery.Service, string) {
	t.Helper()
	f.stop()
	backupCLI(t, f, false, "status")
	offline := exec.CommandContext(t.Context(), filepath.Join(f.dir, "solomast"), "git", "doctor")
	offline.Env = []string{"PATH=" + os.Getenv("PATH"), "SOLOMAST_GIT_ROOT=" + filepath.Join(f.dir, "root")}
	if out, e := offline.CombinedOutput(); e != nil || !bytes.Contains(out, []byte("offline")) {
		t.Fatalf("offline doctor: %s %v", out, e)
	}
	serveMirrorHost(t, f.gitFixture)
	vault := accesspg.New(f.pool)
	cipher, err := crypto.DeriveEnvelopeCipher("git-e2e-secret-for-test-only-1234")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(vault, access.Config{Cipher: cipher, Clock: clock.Real()})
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
	store.BindBackupQueue(runner.EnqueueGitBackupTx)
	runner.BindGitBackupHandler(git)
	mirrors := delivery.NewMirrorService(git, deliverypg.NewMirrorStore(store, runner.EnqueueGitMirrorTx), auth, f.client)
	runner.BindGitMirrorHandler(mirrors)
	hooks := delivery.NewWebhookService(git, deliverypg.NewWebhookStore(store, runner.EnqueueGitWebhookTx), auth)
	store.BindWebhookOutboxQueue(runner.EnqueueGitWebhookOutboxTx)
	runner.BindGitWebhookHandler(hooks)
	handler := httpapi.NewServer(httpapi.Deps{Access: auth, Git: git, GitHost: f.client, GitMirrors: mirrors, GitWebhooks: hooks, Logger: logger})
	f.owner.handler, f.dev.handler, f.reviewer.handler = handler, handler, handler
	done := make(chan error, 1)
	go func() { done <- runner.Start(t.Context()) }()
	t.Cleanup(func() {
		if e := <-done; e != nil {
			t.Error(e)
		}
	})
	secret, err := auth.CreateSecret(t.Context(), access.CreateSecretInput{WorkspaceID: id.WorkspaceID(f.ws), ActorID: id.UserID(f.ownerID),
		Name: "backup-test", Scope: access.SecretScopePersonal, Kind: access.SecretKindGeneric, Value: webhookSigningKey})
	if err != nil {
		t.Fatal(err)
	}
	return git, secret.ID.String()
}

func backupCLI(t *testing.T, f pullFixture, ok bool, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), filepath.Join(f.dir, "solomast"), append([]string{"git"}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "SOLOMAST_GIT_ROOT=" + filepath.Join(f.dir, "root"), "SOLOMAST_GIT_SOCKET=" + filepath.Join(f.dir, "control.sock"),
		"SOLOMAST_GIT_HOST_KEY=" + filepath.Join(f.dir, "host"), "SOLOMAST_GIT_DATABASE_URL=do-not-disclose"}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if (err == nil) != ok || bytes.Contains(out, []byte("do-not-disclose")) || strings.Contains(stderr.String(), "do-not-disclose") {
		t.Fatalf("git %s: %v %s %s", args[0], err, out, stderr.String())
	}
	return out
}

func backupLFS(t *testing.T, f pullFixture, token, content string) string {
	t.Helper()
	oid := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(f.read(filepath.Join(f.dir, "cert.pem")))) {
		t.Fatal("missing test CA")
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(t.Context(), "PUT", "https://"+f.webAddr+"/"+f.ws+"/code.git/info/lfs/objects/"+oid, strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth("git", token)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 200 {
		t.Fatalf("upload LFS: %d", res.StatusCode)
	}
	pointer := fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", oid, len(content))
	f.owner.call(t, "POST", f.path+"/commits", map[string]any{"branch": "main", "expectedHeadOid": f.readme(t).CommitOid, "message": "asset",
		"operations": []map[string]string{{"kind": "create", "path": "asset.dat", "content": pointer}}}, 201, nil)
	return oid
}

func TestGitBackupsAndOperations(t *testing.T) {
	f := startPullFixture(t)
	service, secret := startBackupPanel(t, f)
	p := f.owner
	const diag = "/api/v1/apps/solomast-git/diagnostics"
	f.dev.call(t, "GET", diag, nil, 403, nil)
	var report generated.GitHostDiagnostics
	p.call(t, "GET", diag, nil, 200, &report)
	if report.State != "running" || !report.HooksHealthy || !strings.HasPrefix(report.GitVersion, "git version ") || report.StorageAvailableBytes <= 0 || report.StorageTotalBytes < report.StorageAvailableBytes ||
		!report.HttpEnabled || !report.SshEnabled || !report.LfsEnabled || report.CheckedAt.IsZero() || report.PendingPushes != 0 {
		t.Fatal(report)
	}
	var status generated.GitHostDiagnostics
	decodeJSON(t, backupCLI(t, f, true, "status"), &status)
	if status.GitVersion != report.GitVersion || !status.HooksHealthy {
		t.Fatal(status)
	}
	backupCLI(t, f, true, "doctor")
	var token generated.IssuedGitCredential
	p.call(t, "POST", f.path+"/credentials", map[string]any{"kind": "token", "writable": true, "expiresInHours": 1}, 201, &token)
	p.call(t, "POST", f.path+"/credentials", map[string]any{"kind": "ssh", "publicKey": f.read(f.clientKey + ".pub"), "expiresInHours": 1}, 201, nil)
	const asset = "large file sidecar"
	oid := backupLFS(t, f, *token.Token, asset)
	initial := f.readme(t)
	pr := f.create(t, "feature", false, "a separate branch\n")
	f.approve(t, pr)
	f.reviewer.call(t, "POST", f.url(pr)+"/threads", map[string]any{"body": "excluded free text", "expectedHeadOid": pr.HeadOid}, 201, nil)
	p.call(t, "POST", f.path+"/protection-rules", map[string]any{"pattern": "stable", "denyDelete": true}, 201, nil)
	var release generated.GitRelease
	p.call(t, "POST", f.path+"/releases", map[string]string{"tagName": "v1", "targetRef": "main", "title": "Release one", "body": *token.Token}, 201, &release)
	file := uploadReleaseFile(t, p, f.path+"/releases/"+release.Id, "build.txt", "release asset", "", false, 201)
	p.call(t, "POST", f.path+"/mirrors", map[string]any{"direction": "push", "remoteUrl": "https://example.org/test.git", "confirmExternalPublish": true, "syncIntervalMinutes": 60}, 201, nil)
	p.call(t, "POST", f.path+"/webhooks", map[string]any{"targetUrl": "https://example.org/receiver", "events": []string{"release"}, "secretId": secret}, 201, nil)
	base := f.path + "/backups"
	f.dev.call(t, "POST", base, nil, 403, nil)
	f.dev.call(t, "GET", f.path+"/export", nil, 403, nil)
	var b generated.GitBackup
	p.call(t, "POST", base, nil, 201, &b)
	if !id.ValidGitBackup(b.Id) || b.Status != "ready" || b.TriggerKind != "manual" || b.Manifest == nil || b.Manifest.MetadataSha256 == nil ||
		len(b.Manifest.Refs) != 3 || len(b.Manifest.LfsObjects) != 1 || len(b.Manifest.Attachments) != 1 || b.Manifest.LfsObjects[0].Sha256 != oid || b.SizeBytes <= b.Manifest.BundleSize {
		t.Fatalf("incomplete inventory: %+v", b)
	}
	item := base + "/" + b.Id
	var v generated.GitBackupVerification
	p.call(t, "POST", item+"/verify", nil, 200, &v)
	if !v.Valid || !v.FsckPassed || !v.ChecksumMatches || v.RefCount != 3 || v.SampledBlobCount == 0 {
		t.Fatal(v)
	}
	var cli generated.GitBackupVerification
	decodeJSON(t, backupCLI(t, f, true, "backup-verify", b.Id), &cli)
	if diff := cmp.Diff(v, cli); diff != "" {
		t.Fatal(diff)
	}
	data := f.read(filepath.Join(f.dir, "root", "backups", b.Id, "metadata.json"))
	for _, word := range []string{*token.Token, crypto.HashToken(*token.Token), secret, webhookSigningKey, "excluded free text", "example.org", "secretId", "fingerprint", "privateKey"} {
		if strings.Contains(data, word) {
			t.Fatal("unsafe metadata")
		}
	}
	for _, word := range []string{"protectionRules", "stable", "pullRequests", "approved", "discussions", "commentCount", "releases", file.Id} {
		if !strings.Contains(data, word) {
			t.Fatalf("missing %s in %s", word, data)
		}
	}
	isolated := map[string]any{"targetName": "isolated", "overwrite": false}
	var preview generated.GitBackupRestorePreview
	p.call(t, "POST", item+"/restore-preview", isolated, 200, &preview)
	if preview.PreviewToken != "" || preview.Overwrite || len(preview.AddedRefs) != 3 || len(preview.UpdatedRefs)+len(preview.RemovedRefs) != 0 {
		t.Fatal(preview)
	}
	var recovered generated.GitRepository
	p.call(t, "POST", item+"/restore", isolated, 200, &recovered)
	if recovered.Id == f.repo || recovered.Visibility != "private" || recovered.State != "ready" || recovered.Name != "isolated" || recovered.DefaultBranch != "main" {
		t.Fatal(recovered)
	}
	p.call(t, "POST", item+"/restore", isolated, 409, nil)
	assertGitActor(t, f.gitFixture, f.ws, recovered.Id, f.ownerID, "git.backup.restore")
	target := "/api/v1/workspaces/" + f.ws + "/repositories/" + recovered.Id
	p.call(t, "GET", target+"/backups/"+b.Id, nil, 404, nil)
	for _, suffix := range []string{"/credentials", "/mirrors", "/webhooks", "/grants"} {
		var list struct{ Items []json.RawMessage }
		p.call(t, "GET", target+suffix, nil, 200, &list)
		if len(list.Items) != 0 {
			t.Fatalf("restored %s", suffix)
		}
	}
	url := "https://" + f.webAddr + recovered.ClonePath
	f.git(token.Token, false, "ls-remote", url)
	f.git(nil, false, "ls-remote", "ssh://git@"+f.sshAddr+recovered.ClonePath)
	var fresh generated.IssuedGitCredential
	p.call(t, "POST", target+"/credentials", map[string]any{"kind": "token", "expiresInHours": 1}, 201, &fresh)
	f.git(fresh.Token, true, "clone", url, "isolated")
	checkBackupClone(t, f, "isolated", initial.CommitOid, pr.HeadOid)
	if _, err := os.Stat(filepath.Join(f.dir, "root", "attachments", recovered.Id)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("new repository inherited unregistered release bytes")
	}
	if f.read(filepath.Join(f.dir, "root", "lfs", recovered.Id, oid[:2], oid[2:4], oid)) != asset {
		t.Fatal("missing restored assets")
	}
	changed := f.edit(t, "main", initial.CommitOid, "after backup\n")
	p.call(t, "POST", f.path+"/branches", map[string]string{"name": "after", "startRef": "main"}, 204, nil)
	p.call(t, "PATCH", f.path, map[string]string{"defaultBranch": "feature"}, 200, nil)
	overwrite := map[string]any{"overwrite": true}
	p.call(t, "POST", item+"/restore-preview", overwrite, 200, &preview)
	if !preview.Overwrite || preview.ObjectFormatMismatch || len(preview.UpdatedRefs) != 1 || preview.UpdatedRefs[0].BackupOid != initial.CommitOid || preview.UpdatedRefs[0].CurrentOid != changed || len(preview.RemovedRefs) != 1 || preview.RemovedRefs[0].Name != "refs/heads/after" {
		t.Fatal(preview)
	}
	p.call(t, "POST", item+"/restore", overwrite, 400, nil)
	overwrite["confirmOverwrite"], overwrite["confirmName"] = true, "wrong"
	p.call(t, "POST", item+"/restore", overwrite, 400, nil)
	overwrite["confirmName"] = "code"
	p.call(t, "POST", item+"/restore", overwrite, 400, nil)
	if !delivery.ValidLFSOID(preview.PreviewToken) {
		t.Fatal("missing preview token")
	}
	overwrite["previewToken"] = preview.PreviewToken
	p.call(t, "POST", item+"/restore", overwrite, 200, &recovered)
	if recovered.Id != f.repo || recovered.DefaultBranch != "main" || f.readme(t).CommitOid != initial.CommitOid {
		t.Fatal("overwrite did not rewind HEAD")
	}
	var list generated.GitBackupList
	p.call(t, "GET", base, nil, 200, &list)
	if len(list.Items) != 2 || list.Items[0].TriggerKind != "pre_restore" || list.Items[0].Status != "ready" || list.Items[0].Manifest.DefaultBranch != "feature" {
		t.Fatalf("missing safety copy: %+v", list)
	}
	assertGitActor(t, f.gitFixture, f.ws, f.repo, f.ownerID, "git.backup.restore_overwrite")
	safety := list.Items[0].Id
	p.call(t, "POST", base+"/"+safety+"/verify", nil, 200, &v)
	if !v.Valid || v.RefCount != 4 || v.BackupId != safety {
		t.Fatal(v)
	}
	backupCLI(t, f, true, "backup-verify", safety)
	p.call(t, "POST", base+"/"+safety+"/restore", map[string]string{"targetName": "before-overwrite"}, 200, &recovered)
	if recovered.DefaultBranch != "feature" {
		t.Fatal("safety restore lost default branch")
	}
	var prior generated.GitBlob
	p.call(t, "GET", "/api/v1/workspaces/"+f.ws+"/repositories/"+recovered.Id+"/blobs?ref=main&path=README.md", nil, 200, &prior)
	if prior.CommitOid != changed {
		t.Fatal("safety restore did not recover newer history")
	}
	checkBackupExport(t, f, initial.CommitOid, pr.HeadOid, oid, file.Id, data)
	checkBackupInterruption(t, f)
	checkBackupSchedule(t, f, service)
	p.call(t, "POST", f.path+"/archive", nil, 200, nil)
	p.call(t, "POST", item+"/restore", overwrite, 409, nil)
	p.call(t, "POST", base, nil, 201, nil)
	p.call(t, "GET", f.path+"/export", nil, 200, nil)
	importFile(t, filepath.Join(f.dir, "root", "backups", b.Id, "repo.bundle"), []byte("corrupted"))
	p.call(t, "POST", item+"/verify", nil, 200, &v)
	if v.Valid || v.FsckPassed || v.ChecksumMatches || len(v.Errors) == 0 {
		t.Fatal(v)
	}
	backupCLI(t, f, false, "backup-verify", b.Id)
	p.call(t, "GET", item, nil, 200, &b)
	if b.Status != "corrupted" || b.Verification.Valid {
		t.Fatal("corruption not recorded")
	}
	p.call(t, "POST", item+"/restore-preview", map[string]string{"targetName": "unsafe"}, 409, nil)
	importFile(t, filepath.Join(f.dir, "root", "hooks", "pre-receive"), []byte("broken"))
	if out := backupCLI(t, f, false, "doctor"); !bytes.Contains(out, []byte("[FAIL] managed hooks")) {
		t.Fatal(string(out))
	}
	p.call(t, "GET", diag, nil, 200, &report)
	if report.HooksHealthy {
		t.Fatal("stale hook health")
	}
	p.call(t, "POST", base+"/"+safety+"/verify", nil, 503, nil)
	var intact generated.GitBackup
	p.call(t, "GET", base+"/"+safety, nil, 200, &intact)
	if intact.Status != "ready" || intact.Verification == nil || !intact.Verification.Valid {
		t.Fatal("host failure invalidated a verified safety copy")
	}
}

func checkBackupClone(t *testing.T, f pullFixture, dir, main, feature string) {
	t.Helper()
	for ref, want := range map[string]string{"HEAD": main, "refs/tags/v1": main, "refs/remotes/origin/feature": feature} {
		if got := f.git(nil, true, "-C", dir, "rev-parse", ref); got != want {
			t.Fatalf("%s: got %s want %s", ref, got, want)
		}
	}
	f.git(nil, true, "-C", dir, "fsck", "--full", "--strict")
	if f.git(nil, true, "-C", dir, "show", "origin/feature:README.md") != "a separate branch" {
		t.Fatal("missing historical file")
	}
}

func checkBackupExport(t *testing.T, f pullFixture, main, feature, oid, attachment, data string) {
	t.Helper()
	rec := f.owner.call(t, "GET", f.path+"/export", nil, 200, nil)
	h := rec.Header()
	if h.Get("Content-Type") != "application/gzip" || !strings.HasSuffix(h.Get("Content-Disposition"), ".tar.gz\"") || h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal(h)
	}
	gz, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	files := map[string][]byte{}
	for {
		header, e := tr.Next()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		files[header.Name], err = io.ReadAll(io.LimitReader(tr, 1<<20))
		if err != nil {
			t.Fatal(err)
		}
	}
	var manifest delivery.ExportManifest
	decodeJSON(t, files["export-manifest.json"], &manifest)
	if manifest.BundleFile != "repo.bundle" || manifest.MetadataFile != "metadata.json" || string(files["metadata.json"]) != data || len(manifest.Refs) != 3 ||
		string(files["attachments/"+attachment]) != "release asset" || string(files["lfs/"+oid[:2]+"/"+oid[2:4]+"/"+oid]) != "large file sidecar" {
		t.Fatal(manifest)
	}
	importFile(t, filepath.Join(f.dir, "repo.bundle"), files["repo.bundle"])
	f.git(nil, true, "clone", "repo.bundle", "exported")
	checkBackupClone(t, f, "exported", main, feature)
}

func checkBackupSchedule(t *testing.T, f pullFixture, service *delivery.Service) {
	t.Helper()
	ctx := t.Context()
	path := f.path + "/backup-schedule"
	var policy generated.GitBackupSchedule
	f.owner.call(t, "GET", path, nil, 200, &policy)
	if policy.Enabled || policy.IntervalHours != 24 || policy.RetainCount != 7 || policy.NextBackupAt != nil {
		t.Fatal(policy)
	}
	input := map[string]any{"enabled": true, "intervalHours": 0, "retainCount": 1}
	f.owner.call(t, "PUT", path, input, 400, nil)
	input["intervalHours"] = 1
	f.dev.call(t, "PUT", path, input, 403, nil)
	f.owner.call(t, "PUT", path, input, 200, &policy)
	if !policy.Enabled || policy.NextBackupAt == nil || policy.UpdatedBy == nil || *policy.UpdatedBy != f.ownerID {
		t.Fatal(policy)
	}
	timer := func() delivery.BackupTask {
		t.Helper()
		task := delivery.BackupTask{WorkspaceID: f.ws, RepositoryID: f.repo}
		err := f.pool.QueryRow(ctx, `SELECT scheduled_operation_id FROM delivery.repository_backup_schedules
            WHERE workspace_id=$1 AND repository_id=$2 AND enabled`, f.ws, f.repo).Scan(&task.OperationID)
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	stale := timer()
	if retry, ok := errors.AsType[*delivery.RetryAfterError](service.ExecuteBackup(ctx, stale)); !ok || retry.Delay < 59*time.Minute || retry.Delay > time.Hour {
		t.Fatal("backup timer was not snoozed", retry)
	}
	f.owner.call(t, "PUT", path, input, 200, nil)
	if err := service.ExecuteBackup(ctx, stale); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		task := timer()
		if task == stale {
			t.Fatal("did not replace schedule fence")
		}
		// Move only this isolated timer to its due time. River still dispatches the real worker.
		if _, err := f.pool.Exec(ctx, `UPDATE delivery.repository_backup_schedules SET next_backup_at=now()
            WHERE workspace_id=$1 AND repository_id=$2 AND scheduled_operation_id=$3`, f.ws, f.repo, task.OperationID); err != nil {
			t.Fatal(err)
		}
		tag, err := f.pool.Exec(ctx, `UPDATE river.river_job SET scheduled_at=now(),state='available'
            WHERE kind='git.backup' AND queue='git' AND state='scheduled' AND args->>'workspaceId'=$1
            AND args->>'repositoryId'=$2 AND args->>'operationId'=$3
            AND args-'workspaceId'-'repositoryId'-'operationId'='{}'::jsonb`, f.ws, f.repo, task.OperationID)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("missing scheduled job: %s %v", tag, err)
		}
		deadline := time.Now().Add(12 * time.Second)
		for {
			var list generated.GitBackupList
			f.owner.call(t, "GET", f.path+"/backups", nil, 200, &list)
			if len(list.Items) > 0 && list.Items[0].OperationId == task.OperationID && list.Items[0].Status == "ready" {
				if len(list.Items) != 3 || list.Items[0].TriggerKind != "scheduled" || list.Items[1].TriggerKind != "pre_restore" || list.Items[2].TriggerKind != "manual" {
					t.Fatalf("retention mismatch: %+v", list)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("scheduled point not published: %+v", list)
			}
			time.Sleep(75 * time.Millisecond)
		}
		if err = service.ExecuteBackup(ctx, task); err != nil {
			t.Fatal(err)
		}
		if timer() == task {
			t.Fatal("timer not advanced")
		}
	}
	f.owner.call(t, "GET", path, nil, 200, &policy)
	if policy.LastBackupAt == nil || policy.NextBackupAt == nil || !policy.NextBackupAt.After(*policy.LastBackupAt) {
		t.Fatal(policy)
	}
	stale = timer()
	input["enabled"] = false
	policy = generated.GitBackupSchedule{}
	f.owner.call(t, "PUT", path, input, 200, &policy)
	if policy.Enabled || policy.NextBackupAt != nil {
		t.Fatal(policy)
	}
	if err := service.ExecuteBackup(ctx, stale); err != nil {
		t.Fatal(err)
	}
	var total, expired int
	if err := f.pool.QueryRow(ctx, `SELECT count(*),count(expired_at) FROM delivery.repository_backups
        WHERE workspace_id=$1 AND repository_id=$2 AND trigger_kind='scheduled'`, f.ws, f.repo).Scan(&total, &expired); err != nil || total != 2 || expired != 1 {
		t.Fatal(total, expired, err)
	}
	var grant generated.GitGrant
	f.owner.call(t, "POST", f.path+"/grants", map[string]any{"userId": f.devID, "extraActions": []string{"admin"}}, 201, &grant)
	input["enabled"] = true
	f.dev.call(t, "PUT", path, input, 200, nil)
	delegated := timer()
	f.owner.call(t, "DELETE", f.path+"/grants/"+grant.Id, nil, 204, nil)
	if err := service.ExecuteBackup(ctx, delegated); err != nil {
		t.Fatal(err)
	}
	f.owner.call(t, "GET", path, nil, 200, &policy)
	if policy.Enabled {
		t.Fatal("revoked principal kept a live timer")
	}
	f.owner.call(t, "PUT", path, input, 200, nil)
	old := timer()
	f.owner.call(t, "DELETE", f.path, map[string]string{"confirmName": "code"}, 204, nil)
	f.owner.call(t, "POST", f.path+"/restore", nil, 200, nil)
	if err := service.ExecuteBackup(ctx, old); err != nil {
		t.Fatal(err)
	}
	f.owner.call(t, "GET", path, nil, 200, &policy)
	if policy.Enabled {
		t.Fatal("undelete revived backup timer")
	}

}

type interruptedExport struct{ delivery.Hosting }

func (interruptedExport) ExportRepository(_ context.Context, _ delivery.Repository, _ string, _ delivery.ExportSelection, w io.Writer) error {
	if _, err := io.WriteString(w, strings.Repeat("x", 32768)); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

func checkBackupInterruption(t *testing.T, f pullFixture) {
	t.Helper()
	server := httptest.NewServer(f.panelWithHost(interruptedExport{f.client}))
	defer server.Close()
	req, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+f.path+"/export", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range f.owner.cookies {
		req.AddCookie(c)
	}
	client := server.Client()
	client.Timeout = 5 * time.Second
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != 200 || err == nil || len(data) == 0 || len(bytes.Trim(data, "x")) != 0 {
		t.Fatalf("partial export returned %d, %d bytes, %v", res.StatusCode, len(data), err)
	}
}

func gitTestControl(t *testing.T, f pullFixture, handler http.Handler) *gitlocal.Client {
	t.Helper()
	socket := filepath.Join(f.dir, "test.sock")
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	host := httptest.NewUnstartedServer(handler)
	_ = host.Listener.Close()
	host.Listener = listener
	host.Start()
	t.Cleanup(host.Close)
	return gitlocal.New(socket)
}

// lostRestoreReceipt cuts the response after the real host has verified the exchange.
type lostRestoreReceipt struct{ delivery.Hosting }

func (h lostRestoreReceipt) RestoreBackup(ctx context.Context, r delivery.Repository, actor, key string, plan delivery.RestorePlan) (delivery.BackupResult, error) {
	_, err := h.Hosting.RestoreBackup(ctx, r, actor, key, plan)
	if err != nil {
		return delivery.BackupResult{}, err
	}
	return delivery.BackupResult{}, io.ErrUnexpectedEOF
}

func TestGitRestoreFencingAndReconciliation(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	p := f.owner
	var b generated.GitBackup
	base := f.path + "/backups"
	p.call(t, "POST", base, nil, 201, &b)
	item := base + "/" + b.Id
	opts := map[string]any{"overwrite": true, "confirmOverwrite": true, "confirmName": "code"}
	preview := func() {
		var v generated.GitBackupRestorePreview
		p.call(t, "POST", item+"/restore-preview", map[string]bool{"overwrite": true}, 200, &v)
		if !delivery.ValidLFSOID(v.PreviewToken) {
			t.Fatal("invalid overwrite token")
		}
		opts["previewToken"] = v.PreviewToken
	}
	reject := func(path, code string, body any) {
		t.Helper()
		if got := p.call(t, "POST", path, body, 409, nil).Body.String(); !strings.Contains(got, code) {
			t.Fatalf("expected %s, got %s", code, got)
		}
	}
	var drill generated.GitBackupRestorePreview
	p.call(t, "POST", item+"/restore-preview", map[string]string{"targetName": "drill"}, 200, &drill)
	if drill.PreviewToken != "" {
		t.Fatal("new repository issued an overwrite token")
	}
	opts["previewToken"] = drill.PreviewToken
	p.call(t, "POST", item+"/restore", opts, 400, nil)
	preview()
	p.call(t, "POST", item+"/restore", map[string]any{"targetName": "drill", "previewToken": opts["previewToken"]}, 400, nil)
	var token generated.IssuedGitCredential
	p.call(t, "POST", f.path+"/credentials", map[string]any{"kind": "token", "writable": true, "expiresInHours": 1}, 201, &token)
	url := "https://" + f.webAddr + "/" + f.ws + "/code.git"
	f.git(token.Token, true, "clone", url, "writer")
	preview()
	f.git(token.Token, true, "-C", "writer", "push", "origin", "HEAD:refs/heads/late")
	reject(item+"/restore", "RESTORE_PREVIEW_STALE", opts)
	if !strings.Contains(f.git(token.Token, true, "ls-remote", url), "refs/heads/late") {
		t.Fatal("stale restore displaced a new branch")
	}
	preview()
	p.call(t, "POST", f.path+"/protection-rules", map[string]any{"pattern": "protected", "denyDelete": true}, 201, nil)
	reject(item+"/restore", "RESTORE_PREVIEW_STALE", opts)
	var release generated.GitRelease
	p.call(t, "POST", f.path+"/releases", map[string]string{"tagName": "after", "targetRef": "main", "title": "new"}, 201, &release)
	path := f.path + "/releases/" + release.Id
	preview()
	file := uploadReleaseFile(t, p, path, "asset", "live", "", false, 201)
	reject(item+"/restore", "RESTORE_PREVIEW_STALE", opts)
	preview()
	reject(item+"/restore", "RESTORE_ATTACHMENT_CONFLICT", opts)
	if f.read(filepath.Join(f.dir, "root", "attachments", f.repo, file.Id)) != "live" {
		t.Fatal("active attachment destroyed")
	}
	p.call(t, "DELETE", path, nil, 204, nil)
	preview()
	original := p.handler
	p.handler = f.panelWithHost(lostRestoreReceipt{f.client})
	reject(item+"/restore", "RESTORE_RECONCILIATION_REQUIRED", opts)
	p.handler = original
	var op string
	if err := f.pool.QueryRow(t.Context(), `SELECT restore_operation_id FROM delivery.repositories WHERE workspace_id=$1 AND id=$2`, f.ws, f.repo).Scan(&op); err != nil || op == "" {
		t.Fatalf("lost fence: %s %v", op, err)
	}
	if !strings.Contains(f.read(filepath.Join(f.dir, "root", ".restore-journal", op+".json")), `"phase":"verified"`) {
		t.Fatal("missing verified journal")
	}
	safety := base + "/" + delivery.PreRestoreID(op)
	var before generated.GitBackup
	p.call(t, "GET", safety, nil, 200, &before)
	if before.Status != "running" {
		t.Fatal("premature safety receipt", before.Status)
	}
	reject(item+"/restore", "REPOSITORY_RESTORING", opts)
	reject(f.path+"/branches", "REPOSITORY_RESTORING", map[string]string{"name": "blocked", "startRef": "main"})
	f.git(token.Token, false, "-C", "writer", "push", "origin", "HEAD:refs/heads/blocked")
	if _, err := f.pool.Exec(t.Context(), `UPDATE delivery.repositories SET description='concurrent',updated_at=clock_timestamp(),policy_version=policy_version+1 WHERE workspace_id=$1 AND id=$2`, f.ws, f.repo); err != nil {
		t.Fatal(err)
	}
	opts["operationId"] = op
	for range 2 {
		p.call(t, "POST", item+"/restore", opts, 200, nil)
	}
	p.call(t, "GET", safety, nil, 200, &before)
	if before.Status != "ready" || before.Manifest == nil {
		t.Fatalf("receipt not recovered: %+v", before)
	}
	p.call(t, "POST", f.path+"/branches", map[string]string{"name": "unblocked", "startRef": "main"}, 204, nil)
	if strings.Contains(f.git(token.Token, true, "ls-remote", url), "refs/heads/late") {
		t.Fatal("lost receipt for original swap")
	}
	var count int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM access.audit_logs WHERE workspace_id=$1 AND operation_id=$2 AND action='git.backup.restore_overwrite'`, f.ws, op).Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate receipt", count, err)
	}
	delete(opts, "operationId")
	preview()
	broken := gitTestControl(t, f, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"code":"RESTORE_PREVIEW_STALE","message":`)
	}))
	p.handler = f.panelWithHost(broken)
	reject(item+"/restore", "RESTORE_RECONCILIATION_REQUIRED", opts)
	p.handler = original
	var retained string
	if err := f.pool.QueryRow(t.Context(), `SELECT restore_operation_id FROM delivery.repositories WHERE workspace_id=$1 AND id=$2`, f.ws, f.repo).Scan(&retained); err != nil || retained == "" || retained == op {
		t.Fatal("invalid JSON released restore fence", retained, err)
	}
	reject(f.path+"/branches", "REPOSITORY_RESTORING", map[string]string{"name": "still-blocked", "startRef": "main"})
}

func TestGitRestrictedExportAndPublicRestore(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	p := f.owner
	p.call(t, "POST", f.path+"/grants", map[string]any{"userId": f.reviewerID, "role": "viewer", "extraActions": []string{"admin"}}, 201, nil)
	var draft, public generated.GitRelease
	p.call(t, "POST", f.path+"/releases", map[string]any{"tagName": "hidden-release", "targetRef": "main", "title": "draft"}, 201, &draft)
	p.call(t, "POST", f.path+"/releases", map[string]any{"tagName": "published", "targetRef": "main", "title": "published", "draft": false}, 201, &public)
	hidden := uploadReleaseFile(t, p, f.path+"/releases/"+draft.Id, "hidden", "hidden", "", false, 201)
	pubPath := f.path + "/releases/" + public.Id
	live := uploadReleaseFile(t, p, pubPath, "live", "allowed", "", false, 201)
	deleted := uploadReleaseFile(t, p, pubPath, "deleted", "deleted", "", false, 201)
	p.call(t, "DELETE", pubPath+"/attachments/"+deleted.Id, nil, 204, nil)
	importFile(t, filepath.Join(f.dir, "root", "attachments", f.repo, deleted.Id), []byte("deleted"))
	oid := fmt.Sprintf("%x", sha256.Sum256([]byte("orphan")))
	dir := filepath.Join(f.dir, "root", "lfs", f.repo, oid[:2], oid[2:4])
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	importFile(t, filepath.Join(dir, oid), []byte("orphan"))
	rec := f.reviewer.call(t, "GET", f.path+"/export", nil, 200, nil)
	gz, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	seen := map[string]string{}
	for {
		h, e := tr.Next()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(io.LimitReader(tr, 1<<20))
		if e != nil {
			t.Fatal(e)
		}
		seen[h.Name] = string(data)
	}
	if len(seen) != 4 || seen["attachments/"+live.Id] != "allowed" || !strings.Contains(seen["metadata.json"], live.Id) {
		t.Fatalf("wrong export inventory: %d", len(seen))
	}
	for _, forbidden := range []string{hidden.Id, deleted.Id, "hidden-release", oid} {
		if strings.Contains(seen["metadata.json"], forbidden) {
			t.Fatal("unauthorized metadata", forbidden)
		}
	}
	p.call(t, "PATCH", f.path, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
	var b generated.GitBackup
	p.call(t, "POST", f.path+"/backups", nil, 201, &b)
	item := f.path + "/backups/" + b.Id
	var v generated.GitBackupRestorePreview
	p.call(t, "POST", item+"/restore-preview", map[string]bool{"overwrite": true}, 200, &v)
	f.reviewer.call(t, "POST", item+"/restore", map[string]any{"overwrite": true, "confirmName": "code", "confirmOverwrite": true, "previewToken": v.PreviewToken}, 403, nil)
}

type changeAfterBackup struct {
	delivery.Hosting
	change func()
}

func (h changeAfterBackup) CreateBackup(ctx context.Context, r delivery.Repository, actor, key string, data json.RawMessage) (delivery.BackupResult, error) {
	result, err := h.Hosting.CreateBackup(ctx, r, actor, key, data)
	if err == nil {
		h.change()
	}
	return result, err
}

func TestGitPullMirrorBackupReceipts(t *testing.T) {
	f := startPullFixture(t)
	service, _ := startBackupPanel(t, f)
	var grant generated.GitGrant
	f.owner.call(t, "POST", f.path+"/grants", map[string]any{"userId": f.devID, "extraActions": []string{"admin"}}, 201, &grant)
	f.owner.call(t, "POST", f.path+"/mirrors", map[string]any{"direction": "pull", "remoteUrl": "https://example.org/read-only.git"}, 201, nil)
	f.dev.handler = f.panelWithHost(changeAfterBackup{f.client, func() {
		f.owner.call(t, "PATCH", f.path, map[string]string{"description": "changed after capture"}, 200, nil)
		f.owner.call(t, "DELETE", f.path+"/grants/"+grant.Id, nil, 204, nil)
	}})
	rec := f.dev.call(t, "POST", f.path+"/backups", nil, 403, nil)
	if !strings.Contains(rec.Body.String(), "FORBIDDEN") || strings.Contains(rec.Body.String(), "manifest") {
		t.Fatal(rec.Body.String())
	}
	var saved generated.GitBackupList
	f.owner.call(t, "GET", f.path+"/backups", nil, 200, &saved)
	if len(saved.Items) != 1 {
		t.Fatal(saved)
	}
	b := saved.Items[0]
	if b.Status != "ready" || b.Manifest == nil || b.FinishedAt == nil || b.CreatedBy != f.devID {
		t.Fatal("lost backup receipt", b)
	}
	f.dev.call(t, "POST", f.path+"/backups", nil, 403, nil)
	f.owner.call(t, "POST", f.path+"/backups/"+b.Id+"/restore-preview", map[string]bool{"overwrite": true}, 409, nil)
	f.owner.call(t, "PUT", f.path+"/backup-schedule", map[string]any{"enabled": true, "intervalHours": 1, "retainCount": 2}, 200, nil)
	task := delivery.BackupTask{WorkspaceID: f.ws, RepositoryID: f.repo}
	if err := f.pool.QueryRow(t.Context(), `UPDATE delivery.repository_backup_schedules SET next_backup_at=now() WHERE workspace_id=$1 AND repository_id=$2 RETURNING scheduled_operation_id`, f.ws, f.repo).Scan(&task.OperationID); err != nil {
		t.Fatal(err)
	}
	if err := service.ExecuteBackup(t.Context(), task); err != nil {
		t.Fatal(err)
	}
	var list generated.GitBackupList
	f.owner.call(t, "GET", f.path+"/backups", nil, 200, &list)
	if len(list.Items) != 2 || list.Items[0].TriggerKind != "scheduled" || list.Items[0].Status != "ready" {
		t.Fatal("scheduled mirror backup missing", list)
	}
}
