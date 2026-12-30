//go:build linux || darwin

package httpapi_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func serveMirrorHost(t *testing.T, f gitFixture) {
	t.Helper()
	dsn, err := url.Parse(os.Getenv("SOLOMAST_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	dsn.Path = "/" + f.pool.Config().ConnConfig.Database
	file := func(name string) string { return filepath.Join(f.dir, name) }
	cmd := exec.CommandContext(t.Context(), file("solomast"), "git", "serve")
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "SOLOMAST_GIT_DATABASE_URL=" + dsn.String(),
		"SOLOMAST_GIT_ROOT=" + file("root"), "SOLOMAST_GIT_SOCKET=" + file("control.sock"),
		"SOLOMAST_GIT_HTTP_ADDR=" + f.webAddr, "SOLOMAST_GIT_SSH_ADDR=" + f.sshAddr,
		"SOLOMAST_GIT_HOST_KEY=" + file("host"), "SOLOMAST_GIT_TLS_CERT=" + file("cert.pem"), "SOLOMAST_GIT_TLS_KEY=" + file("tls.key"),
		"SOLOMAST_GIT_LFS_BASE_URL=https://" + f.webAddr, "SOLOMAST_GIT_LFS_MAX_OBJECT_BYTES=4096",
		"SOLOMAST_GIT_ALLOWED_IMPORT_HOSTS=" + f.sshAddr,
	}
	var log bytes.Buffer
	cmd.Stderr = &log
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 8 * time.Second
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cmd.Wait(); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("Git host: %v %s", err, log.String())
		}
		if strings.Contains(log.String(), "BEGIN OPENSSH PRIVATE KEY") {
			t.Error("Git host exposed SSH key material")
		}
	})
	for range 120 {
		if f.client.Status(t.Context()).LFSEnabled {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("Git host did not enable LFS")
}

type mirrorFixture struct {
	gitFixture
	panel    *browsePanel
	auth     *access.Service
	ws, base string
	secret   id.SecretID
	user     id.UserID
}

func newMirrorFixture(t *testing.T) mirrorFixture {
	t.Helper()
	f := newGitFixture(t)
	serveMirrorHost(t, f)
	store := accesspg.New(f.pool)
	cipher, err := crypto.DeriveEnvelopeCipher("mirror-e2e-envelope-key-for-test-only")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(store, access.Config{Cipher: cipher, Clock: clock.Real()})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	runner, err := worker.New(worker.Config{Pool: f.pool, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	repos := deliverypg.New(f.pool, store.InsertAuditLogTx)
	git := delivery.New(repos, auth, f.client)
	mirrors := delivery.NewMirrorService(git, deliverypg.NewMirrorStore(repos, runner.EnqueueGitMirrorTx), auth, f.client)
	runner.BindGitMirrorHandler(mirrors)
	p := &browsePanel{handler: httpapi.NewServer(httpapi.Deps{Git: git, GitHost: f.client, GitMirrors: mirrors, Access: auth, Logger: logger})}
	var boot generated.BootstrapResponse
	p.cookies = p.call(t, "POST", "/api/v1/auth/bootstrap", map[string]string{"username": "founder", "password": "mirror-example-password-2026!", "workspaceName": "Git"}, 201, &boot).Result().Cookies()
	ws, user := boot.DefaultWorkspace.Id, id.UserID(boot.User.Id)
	secret, err := auth.CreateSecret(t.Context(), access.CreateSecretInput{WorkspaceID: id.WorkspaceID(ws), ActorID: user, Name: "mirror-source", Scope: access.SecretScopePersonal, Kind: access.SecretKindGeneric, Value: f.read(f.clientKey)})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- runner.Start(t.Context()) }()
	t.Cleanup(func() {
		if e := <-done; e != nil {
			t.Error(e)
		}
	})
	return mirrorFixture{gitFixture: f, panel: p, auth: auth, ws: ws, base: "/api/v1/workspaces/" + ws + "/repositories", secret: secret.ID, user: user}
}

func (f mirrorFixture) repo(t *testing.T, name string) (string, string) {
	t.Helper()
	var r generated.GitRepository
	f.panel.call(t, "POST", f.base, map[string]string{"name": name}, 201, &r)
	path := f.base + "/" + r.Id
	f.panel.call(t, "POST", path+"/credentials", map[string]any{"kind": "ssh", "publicKey": f.read(f.clientKey + ".pub"), "writable": true, "expiresInHours": 1}, 201, nil)
	return path, "ssh://git@" + f.sshAddr + r.ClonePath
}

func (f mirrorFixture) sync(t *testing.T, path, key, status string, approved map[string]string) generated.GitMirror {
	t.Helper()
	var body any
	if approved != nil {
		var reports generated.GitMirrorList
		f.panel.call(t, "GET", path, nil, 200, &reports)
		for _, report := range reports.Items {
			if report.Id == key && report.LastResult != nil {
				body = map[string]any{"approvedForceRefs": approved, "approvedReportDigest": report.LastResult.ReportDigest}
			}
		}
		if body == nil {
			t.Fatal("missing approval report")
		}
	}
	var queued generated.GitMirror
	f.panel.call(t, "POST", path+"/"+key+"/sync", body, 202, &queued)
	if queued.Status != "queued" || queued.ActiveOperationId == "" {
		t.Fatal("missing operation binding")
	}
	for range 200 {
		var list generated.GitMirrorList
		f.panel.call(t, "GET", path, nil, 200, &list)
		for _, m := range list.Items {
			if m.Id != key || m.Status == "queued" || m.Status == "syncing" {
				continue
			}
			if string(m.Status) != status || m.ActiveOperationId != "" {
				t.Fatalf("sync got %s %s, want %s, report %+v", m.Status, m.LastErrorCode, status, m.LastResult)
			}
			return m
		}
		time.Sleep(75 * time.Millisecond)
	}
	t.Fatal("mirror did not finish")
	return generated.GitMirror{}
}

func TestGitMirrors(t *testing.T) {
	f := newMirrorFixture(t)
	p := f.panel
	var service generated.GitServiceStatus
	p.call(t, "GET", "/api/v1/apps/solomast-git", nil, 200, &service)
	if !service.LfsEnabled || !service.HttpEnabled || !service.SshEnabled {
		t.Fatal(service)
	}
	_, origin := f.repo(t, "origin")
	repo, local := f.repo(t, "replica")
	_, target := f.repo(t, "target")
	mirrors := repo + "/mirrors"
	verifyMirrorAccess(t, f, repo)
	for _, kind := range []access.SecretKind{access.SecretKindLLMAPIKey, access.SecretKindGeneric} {
		key, e := f.auth.CreateSecret(t.Context(), access.CreateSecretInput{WorkspaceID: id.WorkspaceID(f.ws), ActorID: f.user, Name: "shared-" + string(kind), Scope: access.SecretScopeWorkspace, Kind: kind, Value: "test-only-credential"})
		if e != nil {
			t.Fatal(e)
		}
		for _, direction := range []string{"pull", "push"} {
			res := p.call(t, "POST", mirrors, map[string]any{"direction": direction, "remoteUrl": "https://example.org/repo.git", "confirmExternalPublish": true, "secretId": key.ID}, 403, nil)
			if !strings.Contains(res.Body.String(), "SECRET_PURPOSE_FORBIDDEN") {
				t.Fatal(res.Body.String())
			}
		}
	}
	p.call(t, "POST", mirrors, map[string]any{"direction": "pull", "remoteUrl": "https://token@example.org/repo.git"}, 400, nil)
	p.call(t, "POST", mirrors, map[string]any{"direction": "pull", "remoteUrl": "https://example.org/repo.git", "syncIntervalMinutes": 4}, 400, nil)
	p.call(t, "POST", mirrors, map[string]any{"direction": "pull", "remoteUrl": "https://example.org/repo.git", "secretId": id.NewSecret().String()}, 404, nil)
	git := func(args ...string) string { return f.git(nil, true, append([]string{"-C", "source"}, args...)...) }
	f.git(nil, true, "init", "-b", "main", "source")
	git("commit", "--allow-empty", "-m", "initial")
	tip := git("rev-parse", "HEAD")
	git("push", origin, "main", "main:retiring")
	config := map[string]any{"direction": "pull", "remoteUrl": origin, "secretId": f.secret.String(), "sshKnownHost": strings.TrimSpace(f.read(filepath.Join(f.dir, "known_hosts"))), "allowedBranches": []string{"main", "retiring"}, "syncIntervalMinutes": 5}
	var pull generated.GitMirror
	p.call(t, "POST", mirrors, config, 201, &pull)
	if !id.ValidGitMirror(pull.Id) || pull.NextSyncAt == nil || !pull.Enabled {
		t.Fatal("pull mirror scheduling")
	}
	config["direction"] = "push"
	p.call(t, "POST", mirrors, config, 400, nil)
	config["confirmExternalPublish"] = true
	config["remoteUrl"] = strings.TrimSuffix(origin, ".git")
	if !strings.Contains(p.call(t, "POST", mirrors, config, 409, nil).Body.String(), "MIRROR_BIDIRECTIONAL_FORBIDDEN") {
		t.Fatal("opposite direction allowed")
	}
	p.call(t, "POST", mirrors, map[string]any{"direction": "push", "remoteUrl": "https://different.example.org/repo.git", "confirmExternalPublish": true}, 409, nil)
	for _, method := range []string{"DELETE", "PATCH"} {
		rec := p.call(t, method, mirrors+"/"+pull.Id, map[string]bool{"enabled": false}, 409, nil)
		if !strings.Contains(rec.Body.String(), "PULL_MIRROR_DETACH_REQUIRED") {
			t.Fatal(rec.Body.String())
		}
	}
	var rule generated.GitProtectionRule
	p.call(t, "POST", repo+"/protection-rules", map[string]any{"pattern": "main", "requirePullRequest": true}, 201, &rule)
	blocked := f.sync(t, mirrors, pull.Id, "paused", nil)
	if len(blocked.LastResult.Blocked) != 1 || blocked.LastResult.Blocked[0].BlockedReason != "protection_rule" || strings.Contains(git("ls-remote", local), "refs/heads/main") {
		t.Fatal("mirror bypassed protected creation")
	}
	p.call(t, "DELETE", repo+"/protection-rules/"+rule.Id, nil, 204, nil)
	m := f.sync(t, mirrors, pull.Id, "idle", nil)
	if m.LastBaseline["refs/heads/main"] != tip || m.LastSyncedAt == nil || m.NextSyncAt == nil || m.LastResult == nil || len(m.LastResult.Applied) != 1 {
		t.Fatalf("bad pull report %+v", m)
	}
	f.git(nil, true, "clone", local, "clone")
	if f.git(nil, true, "-C", "clone", "rev-parse", "HEAD") != tip {
		t.Fatal("clone lacks mirrored commit")
	}
	if !strings.Contains(f.git(nil, false, "-C", "source", "push", local, "main:forbidden"), "REPOSITORY_PULL_MIRROR_READONLY") {
		t.Fatal("missing read-only SSH diagnostic")
	}
	var token generated.IssuedGitCredential
	p.call(t, "POST", repo+"/credentials", map[string]any{"kind": "token", "writable": true, "expiresInHours": 1}, 201, &token)
	if !strings.Contains(f.git(token.Token, false, "-C", "source", "push", "https://"+f.webAddr+"/"+f.ws+"/replica.git", "main:forbidden"), "409") {
		t.Fatal("missing read-only HTTPS conflict")
	}
	if !strings.Contains(p.call(t, "POST", repo+"/branches", map[string]string{"name": "forbidden", "startRef": "main"}, 409, nil).Body.String(), "REPOSITORY_PULL_MIRROR_READONLY") {
		t.Fatal("missing panel conflict")
	}
	git("push", origin, ":retiring")
	m = f.sync(t, mirrors, pull.Id, "paused", nil)
	if m.NextSyncAt != nil || m.LastResult == nil || !m.LastResult.Partial || len(m.LastResult.Blocked) != 1 || m.LastResult.Blocked[0].Action != "delete" || m.LastResult.Blocked[0].TargetOid != tip {
		t.Fatalf("deletion not blocked: %+v", m.LastResult)
	}
	p.call(t, "POST", mirrors+"/"+pull.Id+"/sync", map[string]any{"approvedForceRefs": map[string]string{"refs/heads/retiring": tip}}, 400, nil)
	p.call(t, "POST", mirrors+"/"+pull.Id+"/sync", map[string]any{"approvedReportDigest": m.LastResult.ReportDigest, "approvedForceRefs": map[string]string{"refs/heads/retiring": strings.Repeat("0", 40)}}, 409, nil)
	m = f.sync(t, mirrors, pull.Id, "idle", map[string]string{"refs/heads/retiring": tip})
	if len(m.LastResult.Applied) != 1 || !m.LastResult.Applied[0].ApprovedForce || strings.Contains(git("ls-remote", local), "retiring") {
		t.Fatal("explicit deletion approval not honored")
	}
	p.call(t, "POST", mirrors+"/"+pull.Id+"/detach", nil, 204, nil)
	var list generated.GitMirrorList
	p.call(t, "GET", mirrors, nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].Enabled || list.Items[0].LastBaseline["refs/heads/main"] != tip || list.Items[0].NextSyncAt != nil {
		t.Fatal("detach lost history or kept timer")
	}
	git("commit", "--allow-empty", "-m", "independent")
	git("push", local, "main")
	tip = git("rev-parse", "HEAD")
	config["remoteUrl"] = target
	var push generated.GitMirror
	p.call(t, "POST", mirrors, config, 201, &push)
	pushPath := mirrors + "/" + push.Id
	p.call(t, "PATCH", mirrors+"/"+pull.Id, map[string]bool{"enabled": true}, 409, nil)
	p.call(t, "PATCH", pushPath, map[string]any{"allowedBranches": []string{"main"}}, 400, nil)
	p.call(t, "PATCH", pushPath, map[string]any{"allowedBranches": []string{"main"}, "confirmExternalPublish": true, "syncIntervalMinutes": 0}, 200, nil)
	m = f.sync(t, mirrors, push.Id, "idle", nil)
	if m.NextSyncAt != nil || !strings.Contains(git("ls-remote", target, "refs/heads/main"), tip) {
		t.Fatal("remote missing push")
	}
	git("commit", "--allow-empty", "-m", "remote only")
	git("push", target, "main")
	independent := git("rev-parse", "HEAD")
	m = f.sync(t, mirrors, push.Id, "paused", nil)
	if m.LastBaseline["refs/heads/main"] != tip || len(m.LastResult.Blocked) != 1 || m.LastResult.Blocked[0].Action != "diverged" || m.LastResult.Blocked[0].TargetOid != independent || !strings.Contains(git("ls-remote", target), independent) {
		t.Fatal("remote history overwritten")
	}
	reviewed := m.LastResult.ReportDigest
	// The reviewed target stays fixed while the local source advances. The old approval cannot authorize the new tip.
	git("reset", "--hard", tip)
	git("commit", "--allow-empty", "-m", "new unreviewed source")
	git("push", local, "main")
	m = f.sync(t, mirrors, push.Id, "paused", map[string]string{"refs/heads/main": independent})
	if len(m.LastResult.Blocked) != 1 || m.LastResult.Blocked[0].BlockedReason != "approval_changed" || !strings.Contains(git("ls-remote", target), independent) {
		t.Fatal("stale approval published a different source")
	}
	if reviewed == m.LastResult.ReportDigest || m.LastResult.Blocked[0].TargetOid != independent {
		t.Fatal("source change did not replace the report")
	}
	stale := map[string]any{"approvedForceRefs": map[string]string{"refs/heads/main": independent}, "approvedReportDigest": reviewed}
	pullConflict(t, p, pushPath+"/sync", stale, "MIRROR_APPROVAL_CHANGED")
	verifyMirrorLFS(t, f, repo, local)
	m = f.sync(t, mirrors, push.Id, "paused", nil)
	if m.LastResult == nil || len(m.LastResult.MissingLfs) != 1 || len(m.LastResult.Applied) != 0 || m.LastBaseline["refs/heads/main"] != tip {
		t.Fatal("missing LFS content did not pause external publication")
	}
	if err := f.auth.DeleteSecret(t.Context(), f.user, id.WorkspaceID(f.ws), f.secret, ""); err != nil {
		t.Fatal(err)
	}
	m = f.sync(t, mirrors, push.Id, "failed", nil)
	if m.LastErrorCode != "SECRET_NOT_FOUND" || m.SecretId != nil || !m.RequiresSecret {
		t.Fatal("deleted secret downgraded to anonymous")
	}
	p.call(t, "DELETE", pushPath, nil, 204, nil)
	if !strings.Contains(git("ls-remote", target), independent) {
		t.Fatal("deletion changed remote refs")
	}
	var jobs, bad int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*),count(*) FILTER (WHERE queue <> 'git' OR
		(args - 'workspaceId' - 'mirrorId' - 'operationId') <> '{}'::jsonb OR NOT (args ?& array['workspaceId','mirrorId','operationId']))
		FROM river.river_job WHERE kind='git.mirror' AND args->>'workspaceId'=$1`, f.ws).Scan(&jobs, &bad); err != nil || jobs < 7 || bad != 0 {
		t.Fatalf("unexpected jobs: total=%d unsafe=%d %v", jobs, bad, err)
	}
	var outcomes, detached, collected int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(DISTINCT details->>'status') FILTER (WHERE action='git.mirror.sync'),
		count(*) FILTER (WHERE action='git.mirror.detach' AND details->'lastBaseline' ? 'refs/heads/main'),
		count(*) FILTER (WHERE action='git.lfs.gc' AND details->>'deletedObjects'='1')
		FROM access.audit_logs WHERE workspace_id=$1`, f.ws).Scan(&outcomes, &detached, &collected); err != nil || outcomes != 3 || detached != 1 || collected != 1 {
		t.Fatalf("missing sync, detach or GC audit: %d %d %d %v", outcomes, detached, collected, err)
	}
}

func verifyMirrorAccess(t *testing.T, f mirrorFixture, repo string) {
	t.Helper()
	viewer := id.NewUser().String()
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO access.users (id,username,password_hash,role)
		SELECT $1,'viewer',password_hash,'member' FROM access.users WHERE id=$2`, viewer, f.user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), "INSERT INTO access.workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'member')", f.ws, viewer); err != nil {
		t.Fatal(err)
	}
	p := &browsePanel{handler: f.panel.handler}
	p.cookies = p.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": "viewer", "password": "mirror-example-password-2026!"}, 200, nil).Result().Cookies()
	p.call(t, "GET", repo+"/lfs/status", nil, 404, nil)
	f.panel.call(t, "POST", repo+"/grants", map[string]any{"userId": viewer, "role": "viewer"}, 201, nil)
	p.call(t, "GET", repo+"/lfs/status", nil, 200, nil)
	p.call(t, "GET", repo+"/mirrors", nil, 403, nil)
	p.call(t, "POST", repo+"/lfs/gc", map[string]int{"graceHours": 0}, 403, nil)
	f.panel.call(t, "POST", repo+"/grants", map[string]any{"userId": viewer, "role": "viewer", "extraActions": []string{"admin"}}, 201, nil)
	for _, direction := range []string{"pull", "push"} {
		p.call(t, "POST", repo+"/mirrors", map[string]any{"direction": direction, "remoteUrl": "https://example.org/repo", "confirmExternalPublish": true}, 403, nil)
	}
	f.panel.call(t, "PATCH", repo, map[string]bool{"allowPrivateFork": true}, 200, nil)
	var fork generated.GitRepository
	f.panel.call(t, "POST", repo+"/forks", map[string]string{"name": "private-upstream"}, 201, &fork)
	res := f.panel.call(t, "POST", f.base+"/"+fork.Id+"/mirrors", map[string]any{"direction": "push", "remoteUrl": "https://example.org/repo", "confirmExternalPublish": true}, 403, nil)
	if !strings.Contains(res.Body.String(), "FORK_PRIVATE_UPSTREAM_PUBLISH_FORBIDDEN") {
		t.Fatal(res.Body.String())
	}
}

func verifyMirrorLFS(t *testing.T, f mirrorFixture, repo, remote string) {
	t.Helper()
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(f.read(filepath.Join(f.dir, "cert.pem")))) {
		t.Fatal("invalid Git test CA")
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	authenticate := func(op string) delivery.LFSAction {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "ssh", "-F", "/dev/null", "-p", strings.Split(f.sshAddr, ":")[1], "-i", f.clientKey, "-o", "UserKnownHostsFile="+filepath.Join(f.dir, "known_hosts"), "-o", "StrictHostKeyChecking=yes", "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "git@127.0.0.1", "git-lfs-authenticate '"+f.ws+"/replica.git' "+op)
		data, err := cmd.Output()
		var action delivery.LFSAction
		if err != nil || json.Unmarshal(data, &action) != nil || action.Href != "https://"+f.webAddr+"/"+f.ws+"/replica.git/info/lfs" || !strings.HasPrefix(action.Header["Authorization"], "Bearer ") || action.ExpiresIn <= 0 || action.ExpiresIn > 300 {
			t.Fatalf("SSH LFS discovery failed: %v", err)
		}
		return action
	}
	request := func(action delivery.LFSAction, method string, data []byte, want int) []byte {
		t.Helper()
		if !strings.HasPrefix(action.Href, "https://"+f.webAddr+"/") {
			t.Fatal("untrusted LFS endpoint")
		}
		req, err := http.NewRequestWithContext(t.Context(), method, action.Href, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", action.Header["Authorization"])
		req.Header.Set("Content-Type", "application/vnd.git-lfs+json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		out, err := io.ReadAll(http.MaxBytesReader(nil, res.Body, 1<<20))
		if err != nil || res.StatusCode != want {
			t.Fatalf("LFS %s got %d want %d: %v", method, res.StatusCode, want, err)
		}
		return out
	}
	batch := func(op string, specs ...delivery.LFSObjectSpec) []delivery.LFSBatchObject {
		t.Helper()
		action := authenticate(op)
		action.Href += "/objects/batch"
		body := importJSON(t, delivery.LFSBatchRequest{Operation: op, Objects: specs, Transfers: []string{"basic"}})
		out := request(action, "POST", []byte(body), 200)
		var reply delivery.LFSBatchResponse
		if json.Unmarshal(out, &reply) != nil || len(reply.Objects) != len(specs) || reply.Transfer != "basic" {
			t.Fatal("invalid batch response")
		}
		return reply.Objects
	}
	object := func(data string) delivery.LFSObjectSpec {
		return delivery.LFSObjectSpec{OID: fmt.Sprintf("%x", sha256.Sum256([]byte(data))), Size: int64(len(data))}
	}
	live, orphan := "referenced LFS content", "unreferenced bytes"
	a, b, missing := object(live), object(orphan), object("missing")
	items := batch("upload", a, b, object(strings.Repeat("x", 4097)))
	if items[2].Error == nil || items[2].Error.Code != 413 {
		t.Fatal("ignored LFS object limit")
	}
	for i, data := range []string{live, orphan} {
		actions := items[i].Actions
		if actions == nil || actions.Upload == nil || actions.Verify == nil {
			t.Fatal("missing upload actions")
		}
		request(*actions.Upload, "PUT", []byte(data), 200)
		request(*actions.Verify, "POST", []byte(importJSON(t, object(data))), 200)
	}
	if got := batch("download", a)[0]; got.Error == nil || got.Error.Code != 404 {
		t.Fatal("downloaded an unreachable object")
	}
	git := func(args ...string) string { return f.git(nil, true, append([]string{"-C", "source"}, args...)...) }
	for name, obj := range map[string]delivery.LFSObjectSpec{"video.dat": a, "missing.dat": missing} {
		pointer := fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", obj.OID, obj.Size)
		importFile(t, filepath.Join(f.dir, "source", name), []byte(pointer))
	}
	git("add", ".")
	git("commit", "-m", "reference LFS history")
	before := git("ls-remote", remote, "refs/heads/main")
	if reply := f.git(nil, false, "-C", "source", "push", remote, "main"); !strings.Contains(reply, missing.OID) || before != git("ls-remote", remote, "refs/heads/main") {
		t.Fatalf("missing LFS object did not block push: %s", reply)
	}
	git("rm", "missing.dat")
	git("commit", "--amend", "--no-edit")
	git("push", remote, "main")
	items = batch("download", a, b)
	if items[0].Actions == nil || items[0].Actions.Download == nil || items[1].Error == nil || items[1].Error.Code != 404 {
		t.Fatal("LFS visibility mismatch")
	}
	if string(request(*items[0].Actions.Download, "GET", nil, 200)) != live {
		t.Fatal("download mismatch")
	}
	var status generated.GitLfsStatus
	f.panel.call(t, "GET", repo+"/lfs/status", nil, 200, &status)
	if !status.LfsEnabled || status.ObjectCount != 2 || status.TotalBytes != a.Size+b.Size || len(status.MissingObjects) != 0 {
		t.Fatalf("LFS status: %+v", status)
	}
	f.panel.call(t, "POST", repo+"/lfs/gc", map[string]int{"graceHours": 8761}, 400, nil)
	var gc generated.GitLfsGcResult
	f.panel.call(t, "POST", repo+"/lfs/gc", nil, 200, &gc)
	if gc.DeletedObjects != 0 || gc.RetainedObjects != 2 {
		t.Fatal("default grace period ignored")
	}
	git("rm", "video.dat")
	git("commit", "-m", "leave pointer in history")
	git("push", remote, "main")
	f.panel.call(t, "POST", repo+"/lfs/gc", map[string]int{"graceHours": 0}, 400, nil)
	path := func(oid string) string {
		return filepath.Join(f.dir, "root", "lfs", filepath.Base(repo), oid[:2], oid[2:4], oid)
	}
	old := time.Now().Add(-2 * time.Hour)
	for _, obj := range []delivery.LFSObjectSpec{a, b} {
		if err := os.Chtimes(path(obj.OID), old, old); err != nil {
			t.Fatal(err)
		}
	}
	f.panel.call(t, "POST", repo+"/lfs/gc", map[string]int{"graceHours": 1}, 200, &gc)
	if gc.DeletedObjects != 1 || gc.RetainedObjects != 1 || gc.ReclaimedBytes != b.Size || gc.ScannedObjects != 2 {
		t.Fatalf("GC: %+v", gc)
	}
	f.panel.call(t, "GET", repo+"/lfs/status", nil, 200, &status)
	if status.ObjectCount != 1 || status.TotalBytes != a.Size || string(request(*items[0].Actions.Download, "GET", nil, 200)) != live {
		t.Fatal("GC removed historical content")
	}
	verifyPullMirrorRepair(t, f, remote, live, a, request)
	// Simulate storage loss after the receiving hook has accepted a complete history.
	if err := os.Remove(path(a.OID)); err != nil {
		t.Fatal(err)
	}
}

func verifyPullMirrorRepair(t *testing.T, f mirrorFixture, origin, content string, obj delivery.LFSObjectSpec, request func(delivery.LFSAction, string, []byte, int) []byte) {
	t.Helper()
	repo, remote := f.repo(t, "repair")
	var token generated.IssuedGitCredential
	f.panel.call(t, "POST", repo+"/credentials", map[string]any{"kind": "token", "writable": true, "expiresInHours": 1}, 201, &token)
	var mirror generated.GitMirror
	config := map[string]any{"direction": "pull", "remoteUrl": origin, "secretId": f.secret.String(), "sshKnownHost": strings.TrimSpace(f.read(filepath.Join(f.dir, "known_hosts")))}
	f.panel.call(t, "POST", repo+"/mirrors", config, 201, &mirror)
	m := f.sync(t, repo+"/mirrors", mirror.Id, "paused", nil)
	tip := f.git(nil, true, "ls-remote", remote, "refs/heads/main")
	if m.LastResult == nil || len(m.LastResult.MissingLfs) != 1 || m.LastResult.MissingLfs[0].Oid != obj.OID || strings.Contains(tip, "refs/heads/main") {
		t.Fatalf("missing LFS content did not stop pull publication: %+v, tip %q", m.LastResult, tip)
	}

	// Even the owner must explicitly detach before uploading a missing object.
	action := delivery.LFSAction{Href: "https://" + f.webAddr + "/" + f.ws + "/repair.git/info/lfs/objects/batch",
		Header: map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte("git:"+*token.Token))}}
	body := []byte(importJSON(t, delivery.LFSBatchRequest{Operation: "upload", Objects: []delivery.LFSObjectSpec{obj}, Transfers: []string{"basic"}}))
	request(action, "POST", body, 409)
	path := repo + "/mirrors/" + mirror.Id
	f.panel.call(t, "POST", path+"/detach", nil, 204, nil)
	var reply delivery.LFSBatchResponse
	if err := json.Unmarshal(request(action, "POST", body, 200), &reply); err != nil || len(reply.Objects) != 1 || reply.Objects[0].Actions == nil {
		t.Fatalf("no LFS repair actions: %v", err)
	}
	actions := reply.Objects[0].Actions
	if actions.Upload == nil || actions.Verify == nil {
		t.Fatal("missing LFS repair endpoints")
	}
	request(*actions.Upload, "PUT", []byte(content), 200)
	request(*actions.Verify, "POST", []byte(importJSON(t, obj)), 200)
	f.panel.call(t, "PATCH", path, map[string]bool{"enabled": true}, 200, nil)
	m = f.sync(t, repo+"/mirrors", mirror.Id, "idle", nil)
	if len(m.LastResult.MissingLfs) != 0 || f.git(nil, true, "ls-remote", remote, "refs/heads/main") != f.git(nil, true, "ls-remote", origin, "refs/heads/main") {
		t.Fatal("repaired mirror did not publish the source tip")
	}
	request(action, "POST", body, 409)
}
