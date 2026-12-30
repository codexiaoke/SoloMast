//go:build linux || darwin

package httpapi_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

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
	"solomast/internal/platform/pgdb"
)

func gitTLS(t *testing.T, dir string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "SoloMast Test Git"},
		SerialNumber:          big.NewInt(1),
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, kind string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: data}), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return write("cert.pem", "CERTIFICATE", cert), write("tls.key", "EC PRIVATE KEY", raw)
}

type gitFixture struct {
	pool                             *pgxpool.Pool
	dir, webAddr, sshAddr, clientKey string
	client                           *gitlocal.Client
	read                             func(string) string
	start                            func() func()
	interrupt                        func()
	panel                            func() http.Handler
	panelWithHost                    func(delivery.Hosting) http.Handler
	git                              func(*string, bool, ...string) string
	pausePush                        func(string, func(), bool)
}

func newGitFixture(t *testing.T) gitFixture {
	t.Helper()
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	dir, err := os.MkdirTemp("/tmp", "sm-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	bin := filepath.Join(dir, "solomast")
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", bin, "../../cmd/solomast").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	dsn, err := url.Parse(os.Getenv("SOLOMAST_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	dsn.Path = "/" + pool.Config().ConnConfig.Database
	keygen := func(name string) string {
		path := filepath.Join(dir, name)
		if out, err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", path).CombinedOutput(); err != nil {
			t.Fatalf("keygen: %v %s", err, out)
		}
		return path
	}
	read := func(path string) string {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	hostKey, clientKey := keygen("host"), keygen("client")
	addr := func() string {
		l, e := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		defer func() { _ = l.Close() }()
		return l.Addr().String()
	}
	webAddr, sshAddr := addr(), addr()
	cert, key := gitTLS(t, dir)
	socket := filepath.Join(dir, "control.sock")
	client := gitlocal.New(socket)
	root := filepath.Join(dir, "root")
	command := func(op string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, bin, "git", op)
		cmd.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"SOLOMAST_GIT_DATABASE_URL=" + dsn.String(),
			"SOLOMAST_GIT_ROOT=" + root,
			"SOLOMAST_GIT_SOCKET=" + socket,
			"SOLOMAST_GIT_HTTP_ADDR=" + webAddr,
			"SOLOMAST_GIT_SSH_ADDR=" + sshAddr,
			"SOLOMAST_GIT_HOST_KEY=" + hostKey,
			"SOLOMAST_GIT_TLS_CERT=" + cert,
			"SOLOMAST_GIT_TLS_KEY=" + key,
		}
		return cmd
	}
	if out, e := command("init").CombinedOutput(); e != nil {
		t.Fatalf("init: %v %s", e, out)
	}
	if command("init").Run() == nil {
		t.Fatal("reinitialized existing root")
	}
	var interrupt func()
	start := func() func() {
		cmd := command("serve")
		var log bytes.Buffer
		cmd.Stderr = &log
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		interrupted := false
		interrupt = func() {
			if !interrupted {
				interrupted = true
				_ = cmd.Process.Signal(os.Interrupt)
			}
		}
		stopped := false
		stop := func() {
			if stopped {
				return
			}
			stopped = true
			interrupt()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("serve exit: %v %s", err, log.String())
				}
			case <-time.After(6 * time.Second):
				_ = cmd.Process.Kill()
				t.Errorf("Git did not drain: %v", <-done)
			}
		}
		t.Cleanup(stop)
		for range 100 {
			select {
			case err := <-done:
				stopped = true
				t.Fatalf("serve: %v %s", err, log.String())
			default:
			}
			if client.Status(ctx).State == "running" {
				return stop
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("host not ready")
		return nil
	}
	cipher, _ := crypto.DeriveEnvelopeCipher("git-e2e-secret-for-test-only-1234")
	panelWithHost := func(host delivery.Hosting) http.Handler {
		accessStore := accesspg.New(pool)
		auth, e := access.New(accessStore, access.Config{Cipher: cipher, Clock: clock.Real()})
		if e != nil {
			t.Fatal(e)
		}
		store := deliverypg.New(pool, accessStore.InsertAuditLogTx)
		return httpapi.NewServer(httpapi.Deps{
			Access:  auth,
			Git:     delivery.New(store, auth, host),
			GitHost: client,
			Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		})
	}
	known := filepath.Join(dir, "known_hosts")
	if err = os.WriteFile(known, []byte("[127.0.0.1]:"+strings.Split(sshAddr, ":")[1]+" "+read(hostKey+".pub")), 0600); err != nil {
		t.Fatal(err)
	}
	gitCommand := func(opCtx context.Context, token *string, args ...string) *exec.Cmd {
		t.Helper()
		cmd := exec.CommandContext(opCtx, "git", args...)
		cmd.Dir = dir
		cmd.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + dir,
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_TERMINAL_PROMPT=0",
			"GIT_SSL_CAINFO=" + cert,
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.invalid",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.invalid",
			"GIT_SSH_COMMAND=ssh -F /dev/null -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=" + known + " -i " + clientKey,
		}
		if token != nil {
			cmd.Env = append(cmd.Env, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("git:"+*token)))
		}
		return cmd
	}
	git := func(token *string, ok bool, args ...string) string {
		t.Helper()
		opCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		cmd := gitCommand(opCtx, token, args...)
		out, err := cmd.CombinedOutput()
		if (err == nil) != ok || opCtx.Err() != nil {
			t.Fatalf("git %s: %v %s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	// Hold the client between SSH ref discovery and the actual pack. The server has accepted the writer.
	pausePush := func(sshRemote string, during func(), wantSuccess bool) {
		t.Helper()
		gate := filepath.Join(dir, "gate")
		release := filepath.Join(dir, "release")
		hook := filepath.Join(dir, "b", ".git", "hooks", "pre-push")
		if err := os.MkdirAll(filepath.Dir(hook), 0700); err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/sh\nset -eu\n: > " + gate + "\nwhile [ ! -f " + release + " ]; do sleep 0.05; done\n"
		if err := os.WriteFile(hook, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		opCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		cmd := gitCommand(opCtx, nil, "-C", "b", "push", sshRemote, "main:review")
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		defer func() {
			if e := os.WriteFile(release, nil, 0600); e != nil {
				t.Error(e)
			}
			if e := cmd.Wait(); (e == nil) != wantSuccess || opCtx.Err() != nil {
				t.Errorf("delayed push: %v %s", e, out.String())
			}
			_ = os.Remove(gate)
			_ = os.Remove(release)
			_ = os.Remove(hook)
		}()
		for range 100 {
			if _, e := os.Stat(gate); e == nil && client.Status(ctx).ActiveTransfers > 0 {
				during()
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("writer never reached pre-push")
	}
	return gitFixture{
		pool: pool, dir: dir, webAddr: webAddr, sshAddr: sshAddr, clientKey: clientKey, client: client, read: read,
		start: start, interrupt: func() { interrupt() }, panel: func() http.Handler { return panelWithHost(client) }, panelWithHost: panelWithHost, git: git, pausePush: pausePush,
	}
}

func TestGitHosting(t *testing.T) {
	f := newGitFixture(t)
	ctx := t.Context()
	pool, dir, webAddr, sshAddr, clientKey, client, read := f.pool, f.dir, f.webAddr, f.sshAddr, f.clientKey, f.client, f.read
	start, interrupt, panel, git := f.start, f.interrupt, f.panel, f.git
	api := panel()
	var cookies []*http.Cookie
	call := func(method, path string, body any, status int, out any) string {
		t.Helper()
		rec := doJSON(t, api, method, path, body, cookies)
		if rec.Code != status {
			t.Fatalf("%s %s: got %d want %d %s", method, path, rec.Code, status, rec.Body.String())
		}
		if out != nil {
			decodeJSON(t, rec.Body.Bytes(), out)
		}
		if len(cookies) == 0 && status == 201 {
			cookies = rec.Result().Cookies()
		}
		return rec.Body.String()
	}
	var bootstrap generated.BootstrapResponse
	call("POST", "/api/v1/auth/bootstrap", map[string]string{"username": "founder", "password": "git-example-password-2026!", "workspaceName": "My Space"}, 201, &bootstrap)
	ws := bootstrap.DefaultWorkspace.Id
	base := "/api/v1/workspaces/" + ws + "/repositories"
	create := map[string]string{"name": "shop"}
	call("POST", base, create, 503, nil)
	var list generated.GitRepositoryList
	call("GET", base, nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].State != "provisioning" {
		t.Fatal("expected one reservation")
	}
	call("GET", base+"/"+list.Items[0].Id+"/refs", nil, 409, nil)
	stop := start()
	defer func() { stop() }()
	for _, tc := range []struct {
		repo   string
		status int
		code   string
	}{
		{"invalid", 400, "INVALID_GIT_REQUEST"},
		{id.NewRepository(), 404, "REPOSITORY_NOT_FOUND"},
		{list.Items[0].Id, 409, "REPOSITORY_NOT_READY"},
	} {
		_, err := client.Refs(ctx, delivery.Repository{WorkspaceID: ws, ID: tc.repo})
		if problem, ok := errors.AsType[*gitlocal.Error](err); !ok || problem.StatusCode != tc.status || problem.Code != tc.code || problem.Message == "" {
			t.Fatalf("control refs: got %v, want %d %s", err, tc.status, tc.code)
		}
	}
	var repo generated.GitRepository
	call("POST", base, create, 201, &repo)
	if repo.Id != list.Items[0].Id || repo.State != "ready" || repo.Visibility != "private" {
		t.Fatal("reservation not resumed privately")
	}
	call("POST", base, create, 201, nil)
	call("POST", base, map[string]string{"name": "../outside"}, 400, nil)
	call("POST", base, map[string]string{"name": "shop", "defaultBranch": "other"}, 409, nil)
	path := base + "/" + repo.Id
	call("POST", "/api/v1/apps/solomast-git/operations", map[string]string{"action": "stop"}, 400, nil)
	var web, readonly, ssh generated.IssuedGitCredential
	for _, tc := range []struct {
		kind     string
		writable bool
		key      string
		out      *generated.IssuedGitCredential
	}{{"token", true, "", &web}, {"token", false, "", &readonly}, {"ssh", true, read(clientKey + ".pub"), &ssh}} {
		call("POST", path+"/credentials", map[string]any{"kind": tc.kind, "writable": tc.writable, "publicKey": tc.key, "expiresInHours": 1}, 201, tc.out)
	}
	call("POST", path+"/credentials", map[string]any{"kind": "token", "expiresInHours": 0}, 400, nil)
	call("POST", path+"/credentials", map[string]any{"kind": "ssh", "publicKey": "not-a-key", "expiresInHours": 1}, 400, nil)
	if web.Token == nil || readonly.Token == nil || ssh.Token != nil || strings.Contains(call("GET", path+"/credentials", nil, 200, nil), *web.Token) {
		t.Fatal("invalid credential disclosure")
	}
	remote := "https://" + webAddr + repo.ClonePath
	sshRemote := "ssh://git@" + sshAddr + repo.ClonePath
	git(nil, false, "ls-remote", remote)
	var other generated.GitRepository
	call("POST", base, map[string]string{"name": "unrelated"}, 201, &other)
	git(web.Token, false, "ls-remote", "https://"+webAddr+other.ClonePath)
	git(nil, false, "ls-remote", "ssh://git@"+sshAddr+other.ClonePath)
	git(nil, true, "init", "-b", "main", "a")
	if err := os.WriteFile(filepath.Join(dir, "a", "README.md"), []byte("hello git"), 0600); err != nil {
		t.Fatal(err)
	}
	git(nil, true, "-C", "a", "add", "README.md")
	git(nil, true, "-C", "a", "commit", "-m", "first")
	git(nil, true, "-C", "a", "push", sshRemote, "main")
	git(web.Token, true, "clone", remote, "b")
	if read(filepath.Join(dir, "b", "README.md")) != "hello git" {
		t.Fatal("missing cloned file")
	}
	git(nil, true, "-C", "b", "commit", "--allow-empty", "-m", "second")
	git(readonly.Token, false, "-C", "b", "push", "origin", "main")
	api = nil
	git(web.Token, true, "-C", "b", "push", "origin", "main")
	git(nil, true, "-C", "a", "fetch", sshRemote, "main")
	oid := git(nil, true, "-C", "b", "rev-parse", "main")
	if git(nil, true, "-C", "a", "rev-parse", "FETCH_HEAD") != oid {
		t.Fatal("different client histories")
	}
	api = panel()
	var refs generated.GitRefList
	call("GET", path+"/refs", nil, 200, &refs)
	if len(refs.Items) != 1 || refs.Items[0].Oid != oid {
		t.Fatalf("refs: %+v", refs)
	}
	git(web.Token, false, "-C", "b", "push", "origin", ":main")
	call("PATCH", path, map[string]any{"visibility": "public"}, 400, nil)
	call("PATCH", path, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
	git(nil, true, "ls-remote", remote)
	git(nil, false, "-C", "b", "push", "origin", "main:other")
	call("PATCH", path, map[string]any{"visibility": "private"}, 200, nil)
	git(nil, false, "ls-remote", remote)
	call("DELETE", path+"/credentials/"+web.Credential.Id, nil, 204, nil)
	git(web.Token, false, "ls-remote", remote)

	f.pausePush(sshRemote, func() {
		interrupt()
		for range 100 {
			if client.Status(ctx).State == "draining" {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("missing drain state")
	}, true)
	stop()
	call("GET", path+"/refs", nil, 503, nil)
	call("GET", path, nil, 200, nil)
	call("GET", path+"/stats", nil, 503, nil)
	var offline generated.GitDeletePreview
	call("GET", path+"/delete-preview", nil, 200, &offline)
	if offline.Name != "shop" || offline.ActiveCredentialCount != 2 || offline.StatsAvailable || offline.Stats != nil {
		t.Fatalf("offline preview: %+v", offline)
	}
	template := map[string]any{"name": "seed", "defaultBranch": "initial", "initReadme": true, "description": "Seed project", "gitignoreTemplate": "go", "licenseTemplate": "mit"}
	call("POST", base, template, 503, nil)
	call("POST", base, map[string]any{"name": "seed", "defaultBranch": "initial"}, 409, nil)
	stop = start()
	if !strings.Contains(git(readonly.Token, true, "ls-remote", remote), oid) {
		t.Fatal("missing refs after restart")
	}
	call("GET", path+"/refs", nil, 200, &refs)
	if len(refs.Items) != 2 || refs.Items[1].Name != "refs/heads/review" || refs.Items[1].Oid != oid {
		t.Fatal("accepted push did not finish during drain")
	}
	git(nil, true, "-C", "b", "commit", "--allow-empty", "-m", "must be rejected")
	f.pausePush(sshRemote, func() {
		call("POST", path+"/archive", nil, 200, nil)
	}, false)
	git(nil, true, "ls-remote", sshRemote)
	git(nil, false, "-C", "b", "push", sshRemote, "main:review")
	call("POST", path+"/unarchive", nil, 200, nil)
	f.pausePush(sshRemote, func() {
		call("DELETE", path+"/credentials/"+ssh.Credential.Id, nil, 204, nil)
	}, false)
	call("GET", path+"/refs", nil, 200, &refs)
	if refs.Items[1].Oid != oid {
		t.Fatal("credential revoked during transfer could still write")
	}
	git(nil, false, "ls-remote", sshRemote)
	if _, err := pool.Exec(ctx, "UPDATE delivery.repository_credentials SET expires_at=now() WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, repo.Id, readonly.Credential.Id); err != nil {
		t.Fatal(err)
	}
	git(readonly.Token, false, "ls-remote", remote)
	call("POST", path+"/credentials", map[string]any{"kind": "ssh", "writable": true, "publicKey": read(clientKey + ".pub"), "expiresInHours": 1}, 201, nil)
	f.pausePush(sshRemote, func() {
		call("DELETE", path, map[string]string{"confirmName": "shop"}, 204, nil)
	}, false)
	call("POST", path+"/restore", nil, 200, nil)
	git(nil, false, "ls-remote", sshRemote)
	call("GET", path+"/refs", nil, 200, &refs)
	if refs.Items[1].Oid != oid {
		t.Fatal("push survived deletion during transfer")
	}
	verifyGitLifecycle(t, dir, base, webAddr, ws, template, client, call, git)
	stop()
	var count int
	if e := pool.QueryRow(ctx, `SELECT count(*) FROM access.audit_logs a
		JOIN delivery.git_pushes p ON p.workspace_id=a.workspace_id AND p.repository_id=a.target_id AND p.id=a.operation_id
		JOIN delivery.repository_credentials c ON c.workspace_id=p.workspace_id AND c.repository_id=p.repository_id AND c.id=p.credential_id
		WHERE a.workspace_id=$1 AND a.target_id=$2 AND a.action='git.push'
		AND a.actor_id=$3 AND p.actor_id=a.actor_id AND c.user_id=p.actor_id AND p.finished_at IS NOT NULL`,
		ws, repo.Id, bootstrap.User.Id).Scan(&count); e != nil || count != 3 {
		t.Fatalf("expected 3 push audits with matching actors and receipts, got %d, %v", count, e)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM access.workspace_members WHERE workspace_id=$1 AND user_id=$2", ws, bootstrap.User.Id); err != nil {
		t.Fatal(err)
	}
	call("GET", path, nil, 403, nil)
	t.Logf("verified HTTPS and SSH at %s", oid)
}

func verifyGitLifecycle(t *testing.T, dir, base, addr, ws string, template map[string]any, client *gitlocal.Client,
	call func(string, string, any, int, any) string, git func(*string, bool, ...string) string) {
	t.Helper()
	var repo generated.GitRepository
	call("POST", base, map[string]any{"name": "bad", "gitignoreTemplate": "../custom"}, 400, nil)
	call("POST", base, template, 201, &repo)
	if repo.Description != "Seed project" || repo.State != "ready" || repo.ClonePath != "/"+ws+"/seed.git" ||
		repo.SetupHints.ClonePath != repo.ClonePath || !strings.Contains(repo.SetupHints.FirstPush, "initial") {
		t.Fatalf("template registration: %+v", repo)
	}
	path := base + "/" + repo.Id
	var token generated.IssuedGitCredential
	issue := map[string]any{"kind": "token", "writable": true, "expiresInHours": 1}
	call("POST", path+"/credentials", issue, 201, &token)
	old := "https://" + addr + repo.ClonePath
	git(token.Token, true, "clone", old, "seed")
	for file, text := range map[string]string{"README.md": "# seed\n\nSeed project", ".gitignore": "*.test", "LICENSE": "MIT License"} {
		data, err := os.ReadFile(filepath.Join(dir, "seed", file))
		if err != nil || !strings.Contains(string(data), text) {
			t.Fatalf("template file %s: %v", file, err)
		}
	}
	call("PATCH", path, map[string]string{"name": "shop"}, 409, nil)
	call("PATCH", path, map[string]string{"description": strings.Repeat("界", 1001)}, 400, nil)
	call("PATCH", path, map[string]string{"name": "renamed", "description": "Renamed"}, 200, &repo)
	if repo.ClonePath != "/"+ws+"/renamed.git" || repo.Description != "Renamed" {
		t.Fatalf("rename: %+v", repo)
	}
	remote := "https://" + addr + repo.ClonePath
	git(token.Token, false, "clone", old, "old")
	call("POST", base, template, 409, nil)
	git(token.Token, true, "clone", remote, "renamed")
	git(nil, true, "-C", "renamed", "commit", "--allow-empty", "-m", "next")
	call("POST", path+"/archive", nil, 200, &repo)
	if repo.ArchivedAt == nil {
		t.Fatal("missing archive time")
	}
	var list generated.GitRepositoryList
	call("GET", base+"?includeArchived=false", nil, 200, &list)
	if len(list.Items) != 2 {
		t.Fatalf("archive filter: %v", list)
	}
	call("GET", path+"/refs", nil, 200, nil)
	call("POST", path+"/credentials", issue, 409, nil)
	call("PATCH", path, map[string]string{"description": "no"}, 409, nil)
	call("PATCH", path, map[string]string{"defaultBranch": "initial"}, 409, nil)
	git(token.Token, true, "clone", remote, "archived")
	git(token.Token, false, "-C", "renamed", "push", "origin", "HEAD:refs/heads/next")
	call("POST", path+"/unarchive", nil, 200, nil)
	git(token.Token, true, "-C", "renamed", "push", "origin", "HEAD:refs/heads/next", "HEAD:refs/tags/v1")
	call("PATCH", path, map[string]string{"defaultBranch": "missing"}, 409, nil)
	call("PATCH", path, map[string]string{"defaultBranch": "next"}, 200, &repo)
	if repo.DefaultBranch != "next" || !strings.Contains(git(token.Token, true, "ls-remote", "--symref", remote, "HEAD"), "ref: refs/heads/next") {
		t.Fatal("default branch differs from HEAD")
	}
	git(token.Token, false, "-C", "renamed", "push", "origin", ":next")
	var stats generated.GitRepositoryStats
	call("GET", path+"/stats", nil, 200, &stats)
	if stats.BranchCount != 2 || stats.TagCount != 1 || stats.ObjectCount < 5 || stats.StorageBytes <= 0 {
		t.Fatalf("stats: %+v", stats)
	}
	call("PATCH", path, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
	git(nil, true, "ls-remote", remote)
	var preview generated.GitDeletePreview
	call("GET", path+"/delete-preview", nil, 200, &preview)
	if preview.Name != "renamed" || preview.Visibility != "public" || preview.ActiveCredentialCount != 1 ||
		!preview.StatsAvailable || preview.Stats == nil || *preview.Stats != stats {
		t.Fatalf("delete preview: %+v", preview)
	}
	call("DELETE", path, map[string]string{"confirmName": "seed"}, 400, nil)
	call("DELETE", path, map[string]string{"confirmName": "renamed"}, 204, nil)
	call("GET", base, nil, 200, &list)
	if len(list.Items) != 2 {
		t.Fatalf("deleted repository still listed: %v", list)
	}
	call("GET", base+"?includeDeleted=true", nil, 200, &list)
	if len(list.Items) != 3 || list.Items[0].Id != repo.Id || list.Items[0].DeletedAt == nil {
		t.Fatalf("missing deleted repository: %v", list)
	}
	call("GET", path+"/refs", nil, 404, nil)
	call("POST", base, map[string]string{"name": "renamed"}, 409, nil)
	if _, err := client.Stats(t.Context(), delivery.Repository{WorkspaceID: ws, ID: repo.Id}); err == nil {
		t.Fatal("deleted repository reachable through control channel")
	}
	git(nil, false, "clone", remote, "deleted")
	git(token.Token, false, "ls-remote", remote)
	call("POST", path+"/restore?name=shop", nil, 409, nil)
	var restored generated.GitRepository
	call("POST", path+"/restore", nil, 200, &restored)
	if restored.DeletedAt != nil || restored.Id != repo.Id || restored.Visibility != "private" || restored.ClonePath != repo.ClonePath {
		t.Fatalf("restore: %+v", restored)
	}
	call("POST", path+"/restore", nil, 409, nil)
	git(token.Token, false, "ls-remote", remote)
	git(nil, false, "ls-remote", remote)
	var fresh generated.IssuedGitCredential
	call("POST", path+"/credentials", issue, 201, &fresh)
	git(fresh.Token, true, "clone", remote, "restored")
	if git(nil, true, "-C", "restored", "rev-parse", "HEAD") != git(nil, true, "-C", "renamed", "rev-parse", "HEAD") {
		t.Fatal("restored repository lost history")
	}
	t.Log("verified template clone, retired paths, archive, HEAD, statistics, soft deletion and recovery")
}
