package gitlocal_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/delivery/gitserver"
	"solomast/internal/platform/id"
)

type localBrowseStore struct {
	gitserver.Store
	repo delivery.Repository
}

func (s localBrowseStore) ByID(_ context.Context, ws, repo string) (delivery.Repository, error) {
	if s.repo.WorkspaceID != ws || s.repo.ID != repo {
		return delivery.Repository{}, delivery.Missing()
	}
	return s.repo, nil
}

const specialFile = "docs/文件 +#&%.txt"

func browseClient(t *testing.T) (*gitlocal.Client, delivery.Repository) {
	t.Helper()
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "git")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	disk, err := gitexec.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), Name: "shop", DefaultBranch: "main", State: "provisioning"}
	if err = disk.Prepare(ctx, r); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = work
		cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=A & B", "GIT_AUTHOR_EMAIL=a@example.org", "GIT_COMMITTER_NAME=C", "GIT_COMMITTER_EMAIL=c@example.org"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s %v", args, out, err)
		}
	}
	git("init", "--template=", "-b", "main")
	if err = os.Mkdir(filepath.Join(work, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(work, specialFile)
	if err = os.WriteFile(file, []byte("one\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "first")
	git("tag", "v1+test")
	if err = os.WriteFile(file, []byte("one\nQ+&=%#\nq+&=%#\n"), 0600); err != nil {
		t.Fatal(err)
	}
	content := make([]byte, 1<<20+1)
	if _, err = rand.Read(content); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(work, "large"), content, 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "second")
	git("push", "--mirror", filepath.Join(root, "repositories", r.ID+".git"))
	r.State = "ready"
	mux := http.NewServeMux()
	gitserver.New(localBrowseStore{repo: r}, disk).RegisterBrowseControl(mux)
	// macOS limits socket paths to 104 bytes, shorter than some test directories.
	dir, err := os.MkdirTemp("/tmp", "sm-browse-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "control.sock")
	l, err := (&net.ListenConfig{}).Listen(ctx, "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(mux)
	_ = server.Listener.Close()
	server.Listener = l
	server.Start()
	t.Cleanup(server.Close)
	return gitlocal.New(socket), r
}

func TestBrowseOverUnixSocket(t *testing.T) {
	t.Parallel()
	c, r := browseClient(t)
	ctx := t.Context()
	branches, err := c.Branches(ctx, r)
	if err != nil || len(branches) != 1 || !branches[0].IsDefault {
		t.Fatal(branches, err)
	}
	tip := branches[0].OID
	tags, err := c.Tags(ctx, r)
	if err != nil || len(tags) != 1 || tags[0].Name != "v1+test" {
		t.Fatal(tags, err)
	}
	tree, err := c.Tree(ctx, r, "v1+test", "docs")
	if err != nil || tree.CommitOID != tags[0].OID || len(tree.Entries) != 1 || tree.Entries[0].Path != specialFile {
		t.Fatal(tree, err)
	}
	blob, err := c.Blob(ctx, r, tip, specialFile, 3)
	if err != nil || blob.Content != "one" || !blob.Truncated {
		t.Fatal(blob, err)
	}
	opts := delivery.CommitLogOptions{Path: specialFile, Author: "A & B", Limit: 1}
	page, err := c.Commits(ctx, r, "", opts)
	if err != nil || len(page.Items) != 1 || page.Items[0].OID != tip || page.NextCursor == "" {
		t.Fatal(page, err)
	}
	opts.Cursor = page.NextCursor
	page, err = c.Commits(ctx, r, "", opts)
	if err != nil || len(page.Items) != 1 || page.Items[0].OID != tree.CommitOID || page.NextCursor != "" {
		t.Fatal(page, err)
	}
	detail, err := c.CommitDetail(ctx, r, "main")
	if err != nil || detail.Commit.Subject != "second" || len(detail.Files) != 2 {
		t.Fatal(detail, err)
	}
	diff, err := c.Compare(ctx, r, delivery.CompareOptions{Base: "v1+test", Head: "main", ThreeDot: true, Path: specialFile})
	if err != nil || !diff.ThreeDot || diff.MergeBaseOID != tree.CommitOID || !strings.Contains(diff.Patch, "+Q+&=%#") || strings.Contains(diff.Patch, "large") {
		t.Fatal(diff, err)
	}
	found, err := c.Search(ctx, r, "", delivery.SearchOptions{Query: "q+&=%#", IgnoreCase: true, PathPrefix: "docs", Limit: 1})
	if err != nil || len(found.Matches) != 1 || !found.Truncated || found.Matches[0].Line != 2 {
		t.Fatal(found, err)
	}
	blame, err := c.Blame(ctx, r, "", specialFile)
	if err != nil || len(blame.Lines) != 3 || blame.Lines[0].CommitOID != tree.CommitOID || blame.Lines[1].CommitOID != tip {
		t.Fatal(blame, err)
	}
	var buf bytes.Buffer
	if err = c.Archive(ctx, r, "main", delivery.ArchiveZIP, &buf); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	file, err := z.Open("shop-" + tip[:12] + "/" + specialFile)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil || string(data) != "one\nQ+&=%#\nq+&=%#\n" {
		t.Fatal(string(data), err)
	}
	for format, contentType := range map[string]string{"zip": "application/zip", "tar.gz": "application/gzip"} {
		stream, header, err := c.OpenStream(ctx, http.MethodGet, "/v1/repos/"+r.WorkspaceID+"/"+r.ID+"/archive?format="+format, nil)
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, stream)
		_ = stream.Close()
		if err != nil || header.Get("Content-Type") != contentType || n < 1<<20 || header.Get("Content-Length") != "" {
			t.Fatal(header, n, err)
		}
	}
	check := func(err error, status int, code string) {
		t.Helper()
		e, ok := errors.AsType[*gitlocal.Error](err)
		if !ok || e.StatusCode != status || e.Code != code {
			t.Fatalf("expected %d %s, got %v", status, code, err)
		}
	}
	_, err = c.Blob(ctx, r, "", "missing", 0)
	check(err, 404, "PATH_NOT_FOUND")
	_, err = c.Blob(ctx, r, "", "docs", 0)
	check(err, 400, "NOT_A_FILE")
	_, err = c.Tree(ctx, r, "", specialFile)
	check(err, 400, "NOT_A_DIRECTORY")
	_, err = c.Blame(ctx, r, "", "large")
	check(err, 413, "FILE_TOO_LARGE")
	_, err = c.Search(ctx, r, "", delivery.SearchOptions{Query: "x", Limit: 501})
	check(err, 400, "INVALID_GIT_REQUEST")
	check(c.Archive(ctx, r, "bad", delivery.ArchiveZIP, io.Discard), 404, "REF_NOT_FOUND")
}
