//go:build linux || darwin

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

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
	"solomast/internal/system"
	systempg "solomast/internal/system/pgstore"
	"solomast/internal/worker"
)

const importToken = "source-password-for-import-test-only"

func importGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Test", "GIT_COMMITTER_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.org", "GIT_COMMITTER_EMAIL=test@example.org"}, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func importFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

type importOrigin struct {
	url, ca, tip, lfsOID, dir string
	requests                  atomic.Int32
	block                     atomic.Bool
	started, release          chan struct{}
}

func newImportOrigin(t *testing.T, dir string) *importOrigin {
	t.Helper()
	src := &importOrigin{dir: filepath.Join(dir, "origin"), ca: filepath.Join(dir, "origin.pem"), lfsOID: strings.Repeat("b", 64), started: make(chan struct{}, 1), release: make(chan struct{})}
	importGit(t, dir, nil, "init", "-b", "trunk", "origin")
	git := func(args ...string) string { return importGit(t, src.dir, nil, args...) }
	importFile(t, filepath.Join(src.dir, "README.md"), []byte("verified history\n"))
	importFile(t, filepath.Join(src.dir, ".gitmodules"), []byte("[submodule \"lib\"]\n path = deps/lib\n url = ../lib.git\n"))
	git("add", ".")
	git("commit", "-m", "initial")
	src.tip = git("rev-parse", "HEAD")
	git("tag", "-a", "v1", "-m", "release one")
	git("branch", "moving")
	git("update-ref", "refs/pull/1/head", src.tip)
	git("checkout", "-b", "media")
	importFile(t, filepath.Join(src.dir, "large.bin"), []byte("version https://git-lfs.github.com/spec/v1\noid sha256:"+src.lfsOID+"\nsize 2345\n"))
	git("add", "large.bin")
	git("commit", "-m", "pointer")
	git("checkout", "trunk")
	bin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	backend := cgi.Handler{Path: bin, Dir: dir, Args: []string{"http-backend"}, Env: []string{"GIT_HTTP_EXPORT_ALL=1", "GIT_PROJECT_ROOT=" + dir, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		src.requests.Add(1)
		if u, p, ok := r.BasicAuth(); !ok || u != "reader" || p != importToken {
			w.Header().Set("WWW-Authenticate", `Basic realm="Git"`)
			w.WriteHeader(401)
			return
		}
		if src.block.Load() && r.Method == "POST" {
			body, e := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if e != nil {
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			if !bytes.Contains(body, []byte("want ")) {
				backend.ServeHTTP(w, r)
				return
			}
			select {
			case src.started <- struct{}{}:
			default:
			}
			select {
			case <-src.release:
			case <-r.Context().Done():
				return
			case <-time.After(12 * time.Second):
				return
			}
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	src.url = server.URL + "/origin"
	importFile(t, src.ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	return src
}

func startImportHost(t *testing.T, dir, db, ca string) (*gitlocal.Client, string, string) {
	t.Helper()
	ctx := t.Context()
	// A build overlay changes only the policy initializer. Production has no environment
	// switch or request field capable of turning off CA validation for a test source.
	path, err := filepath.Abs("../../cmd/solomast/git.go")
	if err != nil {
		t.Fatal(err)
	}
	code, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, "overlay.json")
	file := filepath.Join(dir, "git.go")
	importFile(t, file, bytes.Replace(code, []byte("var policy delivery.OutboundPolicy"), []byte(`policy := delivery.OutboundPolicy{AllowLoopbackForTest:true,TestCAFile:os.Getenv("TEST_CA")}`), 1))
	data, err := json.Marshal(map[string]map[string]string{"Replace": {path: file}})
	if err != nil {
		t.Fatal(err)
	}
	importFile(t, overlay, data)
	bin := filepath.Join(dir, "solomast")
	if out, e := exec.CommandContext(ctx, "go", "build", "-overlay", overlay, "-o", bin, "../../cmd/solomast").CombinedOutput(); e != nil {
		t.Fatalf("build: %v %s", e, out)
	}
	dsn, err := url.Parse(os.Getenv("SOLOMAST_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	dsn.Path = "/" + db
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "git.sock")
	client := gitlocal.New(socket)
	cert, key := gitTLS(t, dir)
	command := func(op string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, bin, "git", op)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TEST_CA=" + ca, "SOLOMAST_GIT_DATABASE_URL=" + dsn.String(),
			"SOLOMAST_GIT_ROOT=" + filepath.Join(dir, "root"), "SOLOMAST_GIT_SOCKET=" + socket,
			"SOLOMAST_GIT_HTTP_ADDR=" + addr, "SOLOMAST_GIT_TLS_CERT=" + cert, "SOLOMAST_GIT_TLS_KEY=" + key}
		return cmd
	}
	if out, e := command("init").CombinedOutput(); e != nil {
		t.Fatalf("init: %v %s", e, out)
	}
	cmd := command("serve")
	var log bytes.Buffer
	cmd.Stderr = &log
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 8 * time.Second
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := cmd.Wait(); e != nil && !errors.Is(e, context.Canceled) {
			t.Errorf("host: %v", e)
		}
		if strings.Contains(log.String(), importToken) {
			t.Error("Git host logged credentials")
		}
	})
	for n := 0; client.Status(ctx).State != "running"; n++ {
		if n >= 120 {
			t.Fatal("Git host did not start")
		}
		time.Sleep(25 * time.Millisecond)
	}
	return client, "https://" + addr, cert
}

func TestGitImports(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	dir, err := os.MkdirTemp("/tmp", "sm-import-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	src := newImportOrigin(t, dir)
	host, addr, cert := startImportHost(t, dir, pool.Config().ConnConfig.Database, src.ca)
	accessStore := accesspg.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("imports-test-encryption-key-for-e2e")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clock.Real()})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	runner, err := worker.New(worker.Config{Pool: pool, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := system.New(systempg.New(pool, runner.EnqueueTaskJobTx), auth, clock.Real(), system.WithJobCanceler(runner))
	if err != nil {
		t.Fatal(err)
	}
	runner.BindSystemService(tasks)
	// Lose the first database receipt after rename. Recovery must reuse verified
	// tips and must never admit cancellation in the intervening window.
	var receipts atomic.Int32
	store := deliverypg.New(pool, func(ctx context.Context, tx pgx.Tx, entry access.AuditEntry) error {
		if entry.Action == "git.import.succeeded" && receipts.Add(1) == 1 {
			return errors.New("simulate temporary receipt failure")
		}
		return accessStore.InsertAuditLogTx(ctx, tx, entry)
	})
	imports := delivery.NewImportService(store, auth, auth, host, tasks, runner.EnqueueGitImport)
	runner.BindGitImportHandler(imports.ExecuteImport, store.ReserveImportTx)
	panel := &browsePanel{handler: httpapi.NewServer(httpapi.Deps{Access: auth, Git: delivery.New(store, auth, host), GitHost: host, GitImports: imports, System: tasks, Logger: logger})}
	var boot generated.BootstrapResponse
	rec := panel.call(t, "POST", "/api/v1/auth/bootstrap", map[string]string{"username": "founder", "password": "import-example-password-2026!", "workspaceName": "Git"}, 201, &boot)
	panel.cookies = rec.Result().Cookies()
	ws, user := id.WorkspaceID(boot.DefaultWorkspace.Id), id.UserID(boot.User.Id)
	secret, err := auth.CreateSecret(ctx, access.CreateSecretInput{WorkspaceID: ws, ActorID: user, Name: "source", Scope: access.SecretScopePersonal, Kind: access.SecretKindGeneric, Value: importToken})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + ws.String()
	path := base + "/repository-imports"
	call := func(method, p string, in any, status int, out any) {
		t.Helper()
		r := panel.call(t, method, p, in, status, out)
		if strings.Contains(r.Body.String(), importToken) || strings.Contains(r.Body.String(), secret.ID.String()) || strings.Contains(r.Body.String(), dir) {
			t.Fatal("sensitive import response")
		}
	}
	for _, kind := range []access.SecretKind{access.SecretKindLLMAPIKey, access.SecretKindGeneric} {
		shared, e := auth.CreateSecret(ctx, access.CreateSecretInput{WorkspaceID: ws, ActorID: user, Name: "shared-" + string(kind), Scope: access.SecretScopeWorkspace, Kind: kind, Value: importToken})
		if e != nil {
			t.Fatal(e)
		}
		before := src.requests.Load()
		body := map[string]any{"items": []map[string]any{{"targetName": "rejected", "sourceUrl": src.url, "secretId": shared.ID, "authUsername": "reader"}}}
		for _, request := range []struct {
			url    string
			status int
		}{{path + "/preview", 200}, {path, 202}} {
			res := panel.call(t, "POST", request.url, body, request.status, nil)
			if !strings.Contains(res.Body.String(), "SECRET_PURPOSE_FORBIDDEN") || before != src.requests.Load() {
				t.Fatal("import used a shared secret", res.Body.String())
			}
		}
	}
	var preview generated.GitImportPreviews
	source := generated.GitImportSource{SourceUrl: src.url, SecretId: new(secret.ID.String()), AuthUsername: new("reader")}
	call("POST", path+"/preview", generated.GitImportPreviewRequest{Items: []generated.GitImportSource{source, {SourceUrl: "https://reader:" + importToken + "@example.org/repo"}}}, 200, &preview)
	p := preview.Items[0].Preview
	if p == nil || p.DefaultBranch != "trunk" || p.ObjectFormat != "sha1" || len(p.Branches) != 3 || len(p.Tags) != 1 || !p.Tags[0].IsAnnotatedTag || p.Tags[0].PeeledOid != src.tip || p.SkippedInternalRefCount != 1 || preview.Items[1].ErrorCode == nil {
		t.Fatalf("preview: %s", importJSON(t, preview))
	}
	call("POST", path+"/preview", generated.GitImportPreviewRequest{Items: make([]generated.GitImportSource, 21)}, 400, nil)
	input := func(name, branch string) generated.GitImportInput {
		return generated.GitImportInput{TargetName: name, SourceUrl: src.url, SecretId: source.SecretId, AuthUsername: source.AuthUsername,
			PreviewId: &p.PreviewId, SelectedBranches: &[]string{branch}, SelectedTags: &[]string{"v1"}}
	}
	start := func(items ...generated.GitImportInput) []generated.GitImportResult {
		t.Helper()
		var results generated.GitImportResults
		call("POST", path, generated.GitImportStartRequest{Items: items}, 202, &results)
		if len(results.Items) != len(items) || results.Items[0].TaskId == nil {
			t.Fatalf("start: %s", importJSON(t, results))
		}
		return results.Items
	}
	temporary, err := auth.CreateSecret(ctx, access.CreateSecretInput{WorkspaceID: ws, ActorID: user, Name: "temporary", Scope: access.SecretScopePersonal, Kind: access.SecretKindGeneric, Value: importToken})
	if err != nil {
		t.Fatal(err)
	}
	revoked := input("revoked", "trunk")
	revoked.SecretId = new(temporary.ID.String())
	jobs := start(input("shop", "trunk"), input("media", "media"), input("shop", "trunk"), input("bad", "no-such-ref"), input("stop", "trunk"), input("drift", "moving"), revoked)
	if err = auth.DeleteSecret(ctx, user, ws, temporary.ID, ""); err != nil {
		t.Fatal(err)
	}
	importGit(t, src.dir, nil, "update-ref", "refs/heads/moving", "media")
	moved := importGit(t, src.dir, nil, "rev-parse", "media")
	var stale generated.GitImportResults
	call("POST", path, generated.GitImportStartRequest{Items: []generated.GitImportInput{input("stale", "moving")}}, 202, &stale)
	if stale.Items[0].ErrorCode == nil || *stale.Items[0].ErrorCode != "REF_CHANGED" {
		t.Fatal("stale preview accepted")
	}
	if jobs[2].ErrorCode == nil || *jobs[2].ErrorCode != "REPOSITORY_NAME_TAKEN" || jobs[3].ErrorCode == nil {
		t.Fatalf("batch: %s", importJSON(t, jobs))
	}
	call("POST", base+"/repositories", map[string]string{"name": "shop", "defaultBranch": "trunk"}, 409, nil)
	call("POST", base+"/tasks/"+*jobs[4].TaskId+"/cancel", nil, 200, nil)
	var canceled generated.GitImport
	call("GET", *jobs[4].StatusUrl, nil, 200, &canceled)
	if canceled.Status != "canceled" {
		t.Fatal("queued cancellation bypassed the import")
	}
	var count int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM system.background_tasks WHERE workspace_id=$1 AND kind='git.import'`, ws.String()).Scan(&count); err != nil || count != 5 {
		t.Fatalf("reservation rollback: %d %v", count, err)
	}
	var leaked bool
	if err = pool.QueryRow(ctx, `SELECT EXISTS (
 SELECT 1 FROM delivery.repository_imports i JOIN system.background_tasks t ON t.workspace_id=i.workspace_id AND t.id=i.task_id
 JOIN river.river_job j ON j.id=t.river_job_id WHERE i.workspace_id=$1 AND
 (strpos(row_to_json(i)::text,$2)>0 OR strpos(row_to_json(t)::text,$2)>0 OR strpos(row_to_json(j)::text,$2)>0
 OR strpos(t.payload::text||j.args::text,$3)>0 OR strpos(t.payload::text||j.args::text,$4)>0 OR j.queue <> 'git' OR j.kind <> 'git.import'))`,
		ws.String(), importToken, secret.ID.String(), src.url).Scan(&leaked); err != nil || leaked {
		t.Fatalf("unsafe task metadata: %v", err)
	}
	for _, scope := range []delivery.Scope{{Workspace: ws, User: id.NewUser()}, {Workspace: id.NewWorkspace(), User: user}} {
		if _, e := store.GetImport(ctx, scope, *jobs[0].ImportId); e == nil {
			t.Fatal("foreign import returned")
		}
		if list, e := store.ListImports(ctx, scope, 20, 0); e != nil || len(list) != 0 {
			t.Fatalf("import list isolation: %v", e)
		}
	}
	done := make(chan error, 1)
	go func() { done <- runner.Start(ctx) }()
	t.Cleanup(func() {
		if e := <-done; e != nil {
			t.Error(e)
		}
	})
	wait := func(url, want string) generated.GitImport {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); ; {
			var i generated.GitImport
			call("GET", url, nil, 200, &i)
			if string(i.Status) == want {
				return i
			}
			if i.Status != "queued" && i.Status != "running" || time.Now().After(deadline) {
				t.Fatalf("want %s, got %s", want, importJSON(t, i))
			}
			time.Sleep(35 * time.Millisecond)
		}
	}
	ready := wait(*jobs[0].StatusUrl, "succeeded")
	if receipts.Load() != 2 {
		t.Fatal("publication receipt not recovered")
	}
	if ready.Verification == nil || !ready.Verification.ReadyToPublish || !ready.Verification.FsckPassed || len(ready.Verification.Submodules) != 1 || len(ready.Verification.ImportedTags) != 1 {
		t.Fatalf("verification: %+v", ready.Verification)
	}
	repoPath := base + "/repositories/" + ready.RepositoryId
	var repo generated.GitRepository
	call("GET", repoPath, nil, 200, &repo)
	if repo.State != "ready" || repo.Visibility != "private" || repo.DefaultBranch != "trunk" {
		t.Fatal("wrong target")
	}
	var blob generated.GitBlob
	call("GET", repoPath+"/blobs?path=README.md", nil, 200, &blob)
	var tags generated.GitTagList
	call("GET", repoPath+"/tags", nil, 200, &tags)
	if blob.Content != "verified history\n" || blob.CommitOid != src.tip || len(tags.Items) != 1 || !tags.Items[0].Annotated || tags.Items[0].Message != "release one" || tags.Items[0].TargetOid != src.tip {
		t.Fatal("imported content mismatch")
	}
	var token generated.IssuedGitCredential
	call("POST", repoPath+"/credentials", map[string]any{"kind": "token", "expiresInHours": 1}, 201, &token)
	env := []string{"GIT_SSL_CAINFO=" + cert, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("git:"+*token.Token))}
	importGit(t, dir, env, "clone", addr+repo.ClonePath, "copy")
	if importGit(t, dir, nil, "-C", "copy", "rev-parse", "HEAD") != src.tip {
		t.Fatal("clone tip mismatch")
	}
	call("POST", *jobs[0].StatusUrl+"/cancel", nil, 409, nil)
	partial := wait(*jobs[1].StatusUrl, "partial")
	v := partial.Verification
	if v == nil || !v.FsckPassed || v.ReadyToPublish || len(v.MissingLfs) != 1 || v.MissingLfs[0].Oid != src.lfsOID || v.MissingLfs[0].Size != 2345 || v.MissingLfs[0].Path != "large.bin" {
		t.Fatalf("LFS: %+v", v)
	}
	call("GET", base+"/repositories/"+partial.RepositoryId+"/refs", nil, 409, nil)
	stage := func(op string) string { return filepath.Join(dir, "root", "staging", op) }
	if _, err = os.Stat(stage(partial.OperationId)); err != nil {
		t.Fatal(err)
	}
	var retried generated.GitImport
	call("POST", *jobs[1].StatusUrl+"/retry", nil, 202, &retried)
	if retried.OperationId == partial.OperationId || retried.TaskId == partial.TaskId || retried.RepositoryId != partial.RepositoryId {
		t.Fatal("wrong retry target")
	}
	if _, err = os.Stat(stage(partial.OperationId)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("previous attempt retained")
	}
	partial = wait(*jobs[1].StatusUrl, "partial")
	call("POST", *jobs[1].StatusUrl+"/cancel", nil, 200, &canceled)
	if _, err = os.Stat(stage(partial.OperationId)); !errors.Is(err, os.ErrNotExist) || canceled.Status != "canceled" {
		t.Fatal("canceled staging retained")
	}
	drift := wait(*jobs[5].StatusUrl, "partial")
	report := drift.Verification
	if report == nil || report.ReadyToPublish || len(report.DriftedRefs) != 1 || report.DriftedRefs[0].Name != "refs/heads/moving" || report.DriftedRefs[0].ExpectedOid != src.tip || report.DriftedRefs[0].CurrentOid != moved {
		t.Fatalf("drift: %+v", report)
	}
	call("POST", *jobs[5].StatusUrl+"/cancel", nil, 200, nil)
	failed := wait(*jobs[6].StatusUrl, "failed")
	if failed.ErrorCode == "" || failed.ErrorMessage == "" {
		t.Fatal("missing safe failure")
	}
	call("POST", *jobs[6].StatusUrl+"/retry", nil, 404, nil)
	src.block.Store(true)
	defer close(src.release)
	running := input("running", "trunk")
	running.PreviewId = nil
	live := start(running)[0]
	select {
	case <-src.started:
	case <-time.After(8 * time.Second):
		t.Fatal("no in-flight fetch")
	}
	call("POST", *live.StatusUrl+"/cancel", nil, 200, &canceled)
	if _, e := os.Stat(stage(canceled.OperationId)); !errors.Is(e, os.ErrNotExist) || canceled.Status != "canceled" {
		t.Fatal("running attempt survived cancellation")
	}
	call("GET", base+"/repositories/"+canceled.RepositoryId+"/refs", nil, 409, nil)
	if err = pool.QueryRow(ctx, `SELECT count(DISTINCT action) FROM access.audit_logs
        WHERE workspace_id=$1 AND actor_id=$2 AND target_type='repository_import'
        AND action IN ('git.import.start','git.import.succeeded','git.import.partial','git.import.canceled','git.import.retry','git.import.failed')
        AND strpos(details::text,$3)=0`, ws.String(), user.String(), importToken).Scan(&count); err != nil || count != 6 {
		t.Fatalf("audit actions: %d %v", count, err)
	}
	var list generated.GitImportList
	call("GET", path+"?limit=1&offset=1", nil, 200, &list)
	if len(list.Items) != 1 || list.Offset != 1 {
		t.Fatal("import pagination")
	}
	if err = auth.DeleteSecret(ctx, user, ws, secret.ID, ""); err != nil {
		t.Fatal(err)
	}
	call("POST", *jobs[1].StatusUrl+"/retry", nil, 404, nil)
}

func importJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
