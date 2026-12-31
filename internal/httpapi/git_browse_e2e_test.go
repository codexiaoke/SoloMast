//go:build linux || darwin

package httpapi_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	"solomast/internal/platform/pgdb"
)

const (
	browseText   = "Needle.*+&\nneedle.*+&\nNeedle other\n"
	browseFile   = "docs/a & b.txt"
	browseBinary = "Needle.*+&\x00binary"
)

type browsePanel struct {
	handler                          http.Handler
	cookies                          []*http.Cookie
	ownerPath, publicPath            string
	git                              func(...string) string
	tip, main, feature, side, orphan string
}

func (b *browsePanel) call(t *testing.T, method, path string, body any, status int, dst any) *httptest.ResponseRecorder {
	t.Helper()
	cookies := b.cookies
	public := strings.HasPrefix(path, "/api/v1/public/")
	if public {
		cookies = nil
	}
	rec := doJSON(t, b.handler, method, path, body, cookies)
	if rec.Code != status {
		t.Fatalf("%s %s: got %d want %d %.500s", method, path, rec.Code, status, rec.Body.String())
	}
	if public || strings.Contains(path, "/archives?") {
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("cacheable response for %s", path)
		}
	}
	if public && rec.Header().Get("Content-Type") == "application/json" {
		for _, field := range []string{"ownerId", "initReadme", "licenseTemplate", "gitignoreTemplate", "setupHints", "deletedAt", "archivedAt", "visibility", "state"} {
			if bytes.Contains(rec.Body.Bytes(), []byte(`"`+field+`":`)) {
				t.Fatalf("public response for %s includes %s", path, field)
			}
		}
	}
	if dst != nil {
		decodeJSON(t, rec.Body.Bytes(), dst)
	}
	return rec
}

func startBrowsePanel(t *testing.T) *browsePanel {
	t.Helper()
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	// Short socket names keep the real Unix transport usable on macOS.
	dir, err := os.MkdirTemp("/tmp", "sm-browse-")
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
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	cert, key := gitTLS(t, dir)
	socket := filepath.Join(dir, "git.sock")
	client := gitlocal.New(socket)
	command := func(op string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, bin, "git", op)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "SOLOMAST_GIT_DATABASE_URL=" + dsn.String(),
			"SOLOMAST_GIT_ROOT=" + filepath.Join(dir, "root"), "SOLOMAST_GIT_SOCKET=" + socket,
			"SOLOMAST_GIT_HTTP_ADDR=" + addr, "SOLOMAST_GIT_TLS_CERT=" + cert, "SOLOMAST_GIT_TLS_KEY=" + key}
		return cmd
	}
	if out, err := command("init").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	cmd := command("serve")
	var log bytes.Buffer
	cmd.Stderr = &log
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 8 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cmd.Wait(); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("git serve: %v %s", err, log.String())
		}
	})
	for i := 0; client.Status(ctx).State != "running"; i++ {
		if i == 100 {
			t.Fatal("git serve did not start")
		}
		time.Sleep(25 * time.Millisecond)
	}

	accessStore := accesspg.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("browse-e2e-secret-for-test-only-1234")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clock.Real()})
	if err != nil {
		t.Fatal(err)
	}
	store := deliverypg.New(pool, accessStore.InsertAuditLogTx)
	b := &browsePanel{handler: httpapi.NewServer(httpapi.Deps{Access: auth, Git: delivery.New(store, auth, client), GitHost: client,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})}
	var boot generated.BootstrapResponse
	rec := b.call(t, "POST", "/api/v1/auth/bootstrap", map[string]string{"username": "founder", "password": "example-browse-password-2026!", "workspaceName": "Test"}, 201, &boot)
	b.cookies = rec.Result().Cookies()
	ws := boot.DefaultWorkspace.Id
	base := "/api/v1/workspaces/" + ws + "/repositories"
	var repo generated.GitRepository
	b.call(t, "POST", base, map[string]any{"name": "code", "description": "Example", "initReadme": true, "gitignoreTemplate": "go", "licenseTemplate": "mit"}, 201, &repo)
	b.ownerPath = base + "/" + repo.Id
	b.publicPath = "/api/v1/public/repositories/" + ws + "/" + repo.Name
	var token generated.IssuedGitCredential
	b.call(t, "POST", b.ownerPath+"/credentials", map[string]any{"kind": "token", "expiresInHours": 1, "writable": true}, 201, &token)
	if token.Token == nil {
		t.Fatal("missing token")
	}
	work := filepath.Join(dir, "work")
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	b.git = func(args ...string) string {
		t.Helper()
		opCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		c := exec.CommandContext(opCtx, "git", args...)
		c.Dir = work
		c.Env = []string{
			"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_SSL_CAINFO=" + cert,
			"GIT_AUTHOR_NAME=Author", "GIT_AUTHOR_EMAIL=author@example.invalid", "GIT_COMMITTER_NAME=Committer", "GIT_COMMITTER_EMAIL=committer@example.invalid",
			"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("git:"+*token.Token)),
		}
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	b.git("clone", "https://"+addr+repo.ClonePath, ".")
	b.seed(t, work)
	return b
}

func (b *browsePanel) seed(t *testing.T, work string) {
	t.Helper()
	write := func(path, content string) {
		if err := os.WriteFile(filepath.Join(work, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git := b.git
	git("switch", "-c", "feature/docs")
	if err := os.Mkdir(filepath.Join(work, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	write(browseFile, browseText)
	write("binary.dat", browseBinary)
	git("add", ".")
	git("commit", "-m", "add docs", "-m", "literal text and binary")
	b.feature = git("rev-parse", "HEAD")
	git("switch", "main")
	write("large.txt", strings.Repeat("a", 1<<20+1))
	git("add", "large.txt")
	git("commit", "-m", "main only")
	b.main = git("rev-parse", "HEAD")
	git("merge", "--no-ff", "feature/docs", "-m", "merge docs")
	b.tip = git("rev-parse", "HEAD")
	git("tag", "-a", "v1", "-m", "version one")
	git("switch", "feature/docs")
	write("side.txt", "side only\n")
	git("add", "side.txt")
	git("commit", "-m", "side")
	b.side = git("rev-parse", "HEAD")
	b.orphan = git("commit-tree", "HEAD^{tree}", "-m", "unrelated")
	git("push", "origin", "main", "feature/docs", "refs/tags/v1", b.orphan+":refs/heads/temporary")
}

// TestGitBrowse follows the same owner and anonymous links across permission changes.
func TestGitBrowse(t *testing.T) {
	b := startBrowsePanel(t)
	var problem generated.ErrorResponse
	b.call(t, "GET", b.ownerPath+"/compare?base=main&head=temporary&mode=three-dot", nil, 409, &problem)
	if problem.Code != "NO_MERGE_BASE" {
		t.Fatal(problem)
	}
	b.git("push", "origin", ":temporary")
	links := b.verifyReads(t, b.ownerPath)
	b.verifyErrors(t, b.ownerPath)
	for _, link := range links {
		rec := doJSON(t, b.handler, "GET", b.ownerPath+link, nil, nil)
		if rec.Code != 401 {
			t.Fatalf("anonymous owner request %s: %d", link, rec.Code)
		}
	}
	b.verifyMissing(t, b.publicPath, append(links, ""))
	b.verifyMissing(t, b.publicPath, []string{
		"/archives", "/archives?format=bad", "/search", "/blobs", "/blobs?path=x&maxBytes=0",
		"/commits?limit=bad", "/commits?limit=0", "/compare?base=a&head=b&mode=bad",
	})
	publish := map[string]any{"visibility": "public", "confirmPublicHistory": true}
	b.call(t, "PATCH", b.ownerPath, map[string]any{
		"homepage": "https://solomast.example",
		"topics":   []string{"Go", "self-hosted"},
	}, 200, nil)
	var starStatus generated.GitRepositoryStarStatus
	b.call(t, "PUT", b.ownerPath+"/star", map[string]any{"starred": true}, 200, &starStatus)
	if !starStatus.Starred || starStatus.StarCount != 1 {
		t.Fatalf("unexpected star status: %+v", starStatus)
	}
	var ownerInsights generated.GitRepositoryInsights
	b.call(t, "GET", b.ownerPath+"/insights?ref=main", nil, 200, &ownerInsights)
	if ownerInsights.CommitCount < 1 || ownerInsights.Community.ReadmePath == nil {
		t.Fatalf("unexpected owner insights: %+v", ownerInsights)
	}
	b.call(t, "PATCH", b.ownerPath, publish, 200, nil)
	b.verifyPublicMetadata(t, false)
	var pubInsights generated.GitRepositoryInsights
	b.call(t, "GET", b.publicPath+"/insights?ref=main", nil, 200, &pubInsights)
	if pubInsights.CommitCount != ownerInsights.CommitCount || pubInsights.ContributorCount < 1 {
		t.Fatalf("unexpected public insights: %+v", pubInsights)
	}
	anonymousLinks := b.verifyReads(t, b.publicPath)
	b.verifyErrors(t, b.publicPath)
	b.call(t, "GET", b.publicPath+"/archives", nil, 400, &problem)
	if problem.Code != "INVALID_GIT_REQUEST" {
		t.Fatalf("missing archive format: %+v", problem)
	}
	b.call(t, "PATCH", b.ownerPath, map[string]string{"visibility": "private"}, 200, nil)
	b.verifyMissing(t, b.publicPath, append(anonymousLinks, ""))
	// Neither a resume request nor a valid owner session grants access via the public URL.
	req := httptest.NewRequestWithContext(t.Context(), "GET", b.publicPath+"/archives?format=zip&ref="+b.tip, nil)
	req.Header.Set("Range", "bytes=1024-")
	for _, cookie := range b.cookies {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	b.handler.ServeHTTP(rec, req)
	if rec.Code != 404 || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Disposition") != "" {
		t.Fatalf("revoked download: %d %v", rec.Code, rec.Header())
	}
	b.call(t, "PATCH", b.ownerPath, publish, 200, nil)
	b.call(t, "PATCH", b.ownerPath, map[string]string{"name": "renamed"}, 200, nil)
	b.verifyMissing(t, b.publicPath, append(anonymousLinks, ""))
	b.publicPath = strings.TrimSuffix(b.publicPath, "code") + "renamed"
	b.call(t, "POST", b.ownerPath+"/archive", nil, 200, nil)
	b.verifyPublicMetadata(t, true)
	b.verifyReads(t, b.publicPath)
	b.verifyReads(t, b.ownerPath)
	b.call(t, "DELETE", b.ownerPath, map[string]string{"confirmName": "renamed"}, 204, nil)
	b.verifyMissing(t, b.publicPath, append(anonymousLinks, ""))
	b.verifyMissing(t, b.ownerPath, links)
}

func (b *browsePanel) verifyMissing(t *testing.T, base string, links []string) {
	t.Helper()
	for _, link := range links {
		var problem generated.ErrorResponse
		rec := b.call(t, "GET", base+link, nil, 404, &problem)
		if problem.Code != "REPOSITORY_NOT_FOUND" || problem.Message != "Repository not found." ||
			rec.Header().Get("Content-Disposition") != "" || bytes.Contains(rec.Body.Bytes(), []byte(b.tip)) {
			t.Fatalf("disclosed repository for %s: %s", link, rec.Body.String())
		}
	}
}

func (b *browsePanel) verifyPublicMetadata(t *testing.T, archived bool) {
	t.Helper()
	var r generated.PublicGitRepository
	rec := b.call(t, "GET", b.publicPath, nil, 200, &r)
	var fields map[string]any
	decodeJSON(t, rec.Body.Bytes(), &fields)
	if len(fields) != 13 || r.Id == "" || !strings.HasSuffix(b.ownerPath, "/"+r.Id) ||
		b.publicPath != "/api/v1/public/repositories/"+r.WorkspaceId+"/"+r.Name ||
		r.ClonePath != "/"+r.WorkspaceId+"/"+r.Name+".git" || r.Description != "Example" || r.DefaultBranch != "main" ||
		r.Archived != archived || r.CreatedAt.IsZero() || r.UpdatedAt.IsZero() {
		t.Fatalf("public metadata: %s", rec.Body.String())
	}
}

func (b *browsePanel) verifyErrors(t *testing.T, base string) {
	t.Helper()
	for _, tc := range []struct {
		link   string
		status int
		code   string
	}{
		{"/tree?path=missing", 404, "PATH_NOT_FOUND"},
		{"/tree?path=README.md", 400, "NOT_A_DIRECTORY"},
		{"/blobs?path=docs", 400, "NOT_A_FILE"},
		{"/blobs?path=large.txt&maxBytes=0", 400, "INVALID_GIT_REQUEST"},
		{"/blame?path=large.txt", 400, "FILE_TOO_LARGE"},
		{"/compare?base=main&head=v1&mode=no", 400, "INVALID_GIT_REQUEST"},
		{"/commits?limit=0", 400, "INVALID_GIT_REQUEST"},
		{"/commits?cursor=bad", 400, "INVALID_GIT_REQUEST"},
		{"/search?q=doc&limit=501", 400, "INVALID_GIT_REQUEST"},
		{"/archives?format=bad", 400, "INVALID_GIT_REQUEST"},
		{"/commits/" + b.orphan, 404, "REF_NOT_FOUND"},
		{"/commits?cursor=" + url.QueryEscape(b.orphan+":1"), 404, "REF_NOT_FOUND"},
		{"/archives?format=zip&ref=" + b.orphan, 404, "REF_NOT_FOUND"},
	} {
		var problem generated.ErrorResponse
		rec := b.call(t, "GET", base+tc.link, nil, tc.status, &problem)
		if problem.Code != tc.code || rec.Header().Get("Content-Disposition") != "" {
			t.Fatalf("error for %s: %+v", tc.link, problem)
		}
	}
}

func (b *browsePanel) verifyReads(t *testing.T, base string) []string {
	t.Helper()
	var links []string
	get := func(link string, dst any) *httptest.ResponseRecorder {
		t.Helper()
		links = append(links, link)
		return b.call(t, "GET", base+link, nil, 200, dst)
	}
	var branches generated.GitBranchList
	get("/branches", &branches)
	if len(branches.Items) != 2 || branches.Items[0].Name != "feature/docs" || branches.Items[0].Ahead != 1 || branches.Items[0].Behind != 2 ||
		branches.Items[0].Oid != b.side || !branches.Items[1].IsDefault || branches.Items[1].Oid != b.tip {
		t.Fatalf("branches: %+v", branches)
	}
	tip := branches.Items[1].Oid
	var tags generated.GitTagList
	get("/tags", &tags)
	if len(tags.Items) != 1 || !tags.Items[0].Annotated || tags.Items[0].TargetOid != tip || tags.Items[0].Oid == tip || tags.Items[0].Message != "version one" || tags.Items[0].Tagger != "Committer" {
		t.Fatalf("tags: %+v", tags)
	}
	var tree generated.GitTree
	get("/tree?ref=v1&path=docs", &tree)
	if tree.CommitOid != tip || tree.Path != "docs" || len(tree.Entries) != 1 || tree.Entries[0].Path != browseFile || tree.Entries[0].Type != "blob" {
		t.Fatalf("tree: %+v", tree)
	}
	var blob generated.GitBlob
	file := url.QueryEscape(browseFile)
	get("/blobs?ref="+tip+"&path="+file, &blob)
	if blob.CommitOid != tip || blob.Oid != tree.Entries[0].Oid || blob.Content != browseText || blob.Binary || blob.Truncated {
		t.Fatalf("blob: %+v", blob)
	}
	get("/blobs?maxBytes=6&path="+file, &blob)
	if blob.Content != "Needle" || !blob.Truncated {
		t.Fatalf("preview: %+v", blob)
	}
	get("/blobs?path=binary.dat", &blob)
	if !blob.Binary || blob.Content != "" || blob.Size != int64(len(browseBinary)) {
		t.Fatalf("binary: %+v", blob)
	}
	var page generated.GitCommitPage
	get("/commits?ref=main&limit=1", &page)
	if page.CommitOid != tip || len(page.Items) != 1 || page.Items[0].Oid != tip || page.NextCursor == "" {
		t.Fatalf("first page: %+v", page)
	}
	get("/commits?limit=3&ref=feature%2Fdocs&cursor="+url.QueryEscape(page.NextCursor), &page)
	if page.CommitOid != tip || len(page.Items) != 3 || page.Items[0].Oid == tip || page.NextCursor != "" || len(page.Items[2].Parents) != 0 {
		t.Fatalf("pinned second page: %+v", page)
	}
	get("/commits?path="+file+"&author=author%40example.invalid", &page)
	if len(page.Items) != 1 || page.Items[0].Oid != b.feature || page.Items[0].Body != "literal text and binary" {
		t.Fatalf("filtered log: %+v", page)
	}
	get("/commits?author=unknown%40example.invalid", &page)
	if page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("empty author filter result: %+v", page)
	}
	var detail generated.GitCommitDetail
	get("/commits/"+tip, &detail)
	if detail.Commit.Oid != tip || detail.Commit.Author.Name != "Author" || detail.Commit.Committer.Name != "Committer" ||
		!cmp.Equal(detail.Commit.Parents, []string{b.main, b.feature}) || len(detail.Files) != 2 || !detail.Files[0].Binary ||
		!strings.Contains(detail.Patch, "+Needle.*+&") || detail.Truncated {
		t.Fatalf("merge: %+v", detail)
	}
	get("/commits/"+url.PathEscape("feature/docs"), &detail)
	if detail.Commit.Oid != b.side {
		t.Fatalf("escaped ref: %+v", detail)
	}
	var diff generated.GitComparison
	compare := "/compare?base=main&head=feature%2Fdocs"
	get(compare+"&mode=two-dot", &diff)
	if diff.ThreeDot || diff.BaseOid != tip || diff.HeadOid != b.side || diff.MergeBaseOid != b.feature ||
		len(diff.Files) != 2 || diff.Files[0].Path != "large.txt" || diff.Files[0].Status != "deleted" {
		t.Fatalf("two-dot file stats: %+v", diff.Files)
	}
	get(compare+"&mode=three-dot", &diff)
	if !diff.ThreeDot || diff.MergeBaseOid != b.feature || len(diff.Files) != 1 || diff.Files[0].Path != "side.txt" || !strings.Contains(diff.Patch, "+side only") {
		t.Fatalf("three-dot file stats: %+v", diff.Files)
	}
	get(compare+"&path=side.txt", &diff)
	if diff.ThreeDot || len(diff.Files) != 2 || strings.Count(diff.Patch, "diff --git") != 1 || !strings.Contains(diff.Patch, "+side only") {
		t.Fatalf("path filter: %+v", diff.Files)
	}
	var search generated.GitSearchResult
	get("/search?q="+url.QueryEscape("nEEdle.*+&")+"&ref="+tip+"&ignoreCase=true&path=docs&limit=1", &search)
	if search.CommitOid != tip || !search.SkippedBinary || !search.Truncated || len(search.Matches) != 1 || search.Matches[0].Text != "Needle.*+&" ||
		search.Matches[0].Line != 1 || search.Matches[0].Path != browseFile {
		t.Fatalf("search: %+v", search)
	}
	var blame generated.GitBlame
	get("/blame?ref="+tip+"&path="+file, &blame)
	if blame.CommitOid != tip || len(blame.Lines) != 3 || blame.Lines[0].CommitOid != b.feature || blame.Lines[0].AuthorName != "Author" ||
		blame.Lines[0].Text != "Needle.*+&" {
		t.Fatalf("blame: %+v", blame)
	}
	for _, format := range []string{"zip", "tar.gz"} {
		rec := get("/archives?format="+format+"&ref="+tip, nil)
		verifySourceArchive(t, rec, format, filepath.Base(b.publicPath)+"-"+tip[:12]+"/")
	}
	return links
}

func verifySourceArchive(t *testing.T, rec *httptest.ResponseRecorder, format, prefix string) {
	t.Helper()
	mime := map[string]string{"zip": "application/zip", "tar.gz": "application/gzip"}[format]
	h := rec.Header()
	if h.Get("Content-Type") != mime || h.Get("Content-Disposition") != `attachment; filename="source.`+format+`"` || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("download headers: %v", h)
	}
	want := map[string]string{prefix + browseFile: browseText, prefix + "binary.dat": browseBinary}
	got := make(map[string]string)
	read := func(name string, r io.Reader) {
		t.Helper()
		if _, ok := want[name]; !ok {
			return
		}
		body, err := io.ReadAll(io.LimitReader(r, 1024))
		if err != nil {
			t.Fatal(err)
		}
		got[name] = string(body)
	}
	if format == "zip" {
		z, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			read(f.Name, r)
			if err := r.Close(); err != nil {
				t.Fatal(err)
			}
		}
	} else {
		gz, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = gz.Close() }()
		tr := tar.NewReader(io.LimitReader(gz, 2<<20))
		for {
			file, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			read(file.Name, tr)
		}
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("%s files (-want +got):\n%s", format, diff)
	}
}

type interruptedGitDownload struct {
	delivery.Store
	delivery.Hosting
}

func (interruptedGitDownload) ByName(_ context.Context, ws, name string) (delivery.Repository, error) {
	return delivery.Repository{ID: id.NewRepository(), WorkspaceID: ws, Name: name, State: "ready", Visibility: "public"}, nil
}

func (interruptedGitDownload) Archive(_ context.Context, _ delivery.Repository, _ string, _ delivery.ArchiveFormat, w io.Writer) error {
	if _, err := w.Write(bytes.Repeat([]byte("x"), 32<<10)); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}

// TestGitInterruptedArchive checks the actual HTTP framing, which a recorder cannot observe.
func TestGitInterruptedArchive(t *testing.T) {
	stub := interruptedGitDownload{}
	server := httptest.NewServer(httpapi.NewServer(httpapi.Deps{Git: delivery.New(stub, nil, stub), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}))
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	req, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+"/api/v1/public/repositories/"+id.NewWorkspace().String()+"/repo/archives?format=zip", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != 200 || err == nil || len(data) == 0 || len(bytes.Trim(data, "x")) != 0 {
		t.Fatalf("partial download: HTTP %d, %d bytes, %v", resp.StatusCode, len(data), err)
	}
}
