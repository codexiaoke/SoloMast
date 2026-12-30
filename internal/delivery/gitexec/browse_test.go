package gitexec_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/id"
)

const (
	doc  = "文 档/a [b]*? &.txt"
	text = "Needle.*\nneedle.*\n\tlast"
)

type browseFixture struct {
	*gitexec.Storage
	repo                                delivery.Repository
	dir, work, root, tip, feature, main string
}

func (f *browseFixture) git(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = f.work
	cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=A. Test", "GIT_AUTHOR_EMAIL=a@example.org", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=c@example.org"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s %v", args, out, err)
	}
	return strings.TrimSpace(string(out))
}

func newBrowseFixture(t *testing.T) *browseFixture {
	t.Helper()
	base := filepath.Join(t.TempDir(), "store")
	if err := gitexec.Initialize(base); err != nil {
		t.Fatal(err)
	}
	s, err := gitexec.Open(t.Context(), base)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), Name: "widget", DefaultBranch: "main", State: "provisioning"}
	if err = s.Prepare(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	r.State = "ready"
	f := &browseFixture{Storage: s, repo: r, dir: filepath.Join(base, "repositories", r.ID+".git"), work: t.TempDir()}
	if _, err = s.ResolveCommit(t.Context(), r, ""); !errors.Is(err, gitexec.ErrEmptyRepository) {
		t.Fatal(err)
	}
	git := func(args ...string) string { return f.git(t, args...) }
	write := func(name, content string) {
		p := filepath.Join(f.work, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-b", "main", "--template=")
	write(doc, "Needle.*\n\tlast")
	write("binary", "Needle.*\x00body")
	write("before\tname", "original\n")
	write("delete", "gone")
	git("add", ".")
	git("commit", "-m", "root", "-m", "line one\nline two")
	f.root = git("rev-parse", "HEAD")
	git("tag", "light")
	git("switch", "-c", "feature")
	write("added", "new file\n")
	git("add", ".")
	git("commit", "-m", "feature")
	f.feature = git("rev-parse", "HEAD")
	git("switch", "main")
	write(doc, text)
	git("mv", "before\tname", "after\nname")
	git("rm", "delete")
	git("commit", "-am", "change")
	f.main = git("rev-parse", "HEAD")
	git("merge", "--no-ff", "feature", "-m", "merge")
	f.tip = git("rev-parse", "HEAD")
	git("tag", "-a", "release", "-m", "version 1\nsecond line")
	git("switch", "-c", "side", f.root)
	git("commit", "--allow-empty", "-m", "side")
	git("switch", "main")
	git("push", "--mirror", f.dir)
	return f
}

func TestBrowseRevisions(t *testing.T) {
	t.Parallel()
	f := newBrowseFixture(t)
	ctx, r := t.Context(), f.repo
	for ref, want := range map[string]string{"": f.tip, "HEAD": f.tip, "refs/heads/main": f.tip, "feature": f.feature, "refs/tags/release": f.tip, "light": f.root, f.main: f.main, f.main[:9]: f.main} {
		if v, err := f.ResolveCommit(ctx, r, ref); err != nil || v != want {
			t.Errorf("resolve %q = %q %v", ref, v, err)
		}
	}
	branches, err := f.Branches(ctx, r)
	if err != nil || len(branches) != 3 || branches[0].Behind != 2 || !branches[1].IsDefault || branches[1].Subject != "merge" || branches[1].CommittedAt.IsZero() || branches[2].Ahead != 1 || branches[2].Behind != 3 {
		t.Fatalf("branches %+v %v", branches, err)
	}
	tags, err := f.Tags(ctx, r)
	if err != nil || len(tags) != 2 || tags[0].Annotated || tags[0].TargetOID != f.root || tags[0].Message != "" ||
		!tags[1].Annotated || tags[1].TaggedAt.IsZero() || tags[1].Tagger != "Test" || tags[1].TargetOID != f.tip || tags[1].OID == f.tip || tags[1].Message != "version 1\nsecond line" {
		t.Fatalf("tags %+v %v", tags, err)
	}
	bare := "--git-dir=" + f.dir
	hidden := f.git(t, bare, "commit-tree", f.tip+"^{tree}", "-m", "hidden")
	dangling := f.git(t, bare, "commit-tree", f.tip+"^{tree}", "-m", "dangling")
	f.git(t, bare, "update-ref", "refs/reviews/hidden", hidden)
	for _, ref := range []string{hidden, hidden[:10], dangling, dangling[:12], "refs/reviews/hidden", "unknown"} {
		if _, err := f.ResolveCommit(ctx, r, ref); !errors.Is(err, gitexec.ErrRefNotFound) {
			t.Errorf("accepted %q: %v", ref, err)
		}
	}
	if _, err := f.Commits(ctx, r, "main", delivery.CommitLogOptions{Cursor: hidden + ":1"}); !errors.Is(err, gitexec.ErrRefNotFound) {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := f.Archive(ctx, r, dangling, delivery.ArchiveZIP, &output); !errors.Is(err, gitexec.ErrRefNotFound) || output.Len() != 0 {
		t.Fatal(err)
	}
	f.git(t, bare, "update-ref", "refs/tags/only", hidden)
	if oid, err := f.ResolveCommit(ctx, r, hidden); err != nil || oid != hidden {
		t.Fatal(oid, err)
	}
	if _, err := f.Compare(ctx, r, delivery.CompareOptions{Base: "main", Head: "only", ThreeDot: true}); !errors.Is(err, gitexec.ErrNoMergeBase) {
		t.Fatal(err)
	}
	if d, err := f.Compare(ctx, r, delivery.CompareOptions{Base: "main", Head: "only"}); err != nil || d.MergeBaseOID != "" {
		t.Fatal(d, err)
	}
	for _, ref := range []string{"--help", "main^", "main~1", "HEAD@{0}", "main:binary", "main\x00", "main..side"} {
		if _, err := f.ResolveCommit(ctx, r, ref); !errors.Is(err, gitexec.ErrInvalidQuery) {
			t.Errorf("accepted revision %q: %v", ref, err)
		}
	}
	for _, p := range []string{"/etc/passwd", "../file", "a/../file", "-p", "--output=x", "a\x00", "a\\..\\file", "C:/a"} {
		if _, err := f.Tree(ctx, r, "", p); !errors.Is(err, gitexec.ErrInvalidQuery) {
			t.Errorf("accepted path %q: %v", p, err)
		}
	}
}

func TestBrowseFiles(t *testing.T) {
	t.Parallel()
	f := newBrowseFixture(t)
	ctx, r := t.Context(), f.repo
	list, err := f.Tree(ctx, r, "", "")
	if err != nil || len(list.Entries) != 4 || list.Entries[0].Type != "tree" || list.Entries[1].Name != "added" || list.Entries[2].Path != "after\nname" {
		t.Fatalf("tree %+v %v", list, err)
	}
	list, err = f.Tree(ctx, r, "", "文 档")
	if err != nil || len(list.Entries) != 1 || list.Entries[0].Path != doc || list.Entries[0].Size != int64(len(text)) {
		t.Fatal(list, err)
	}
	if _, err := f.Tree(ctx, r, "", "missing"); !errors.Is(err, gitexec.ErrPathNotFound) {
		t.Fatal(err)
	}
	if _, err := f.Tree(ctx, r, "", doc); !errors.Is(err, gitexec.ErrNotADirectory) {
		t.Fatal(err)
	}
	if _, err := f.Blob(ctx, r, "", "文 档", 0); !errors.Is(err, gitexec.ErrNotAFile) {
		t.Fatal(err)
	}
	if _, err := f.Blob(ctx, r, "", "*", 0); !errors.Is(err, gitexec.ErrPathNotFound) {
		t.Fatal(err)
	}
	if b, err := f.Blob(ctx, r, "", "binary", 2); err != nil || !b.Binary || b.Content != "" {
		t.Fatal(b, err)
	}
	if b, err := f.Blob(ctx, r, "", doc, 3); err != nil || b.Binary || !b.Truncated || b.Content != "Nee" {
		t.Fatal(b, err)
	}
	if _, err := f.Blame(ctx, r, "", "binary"); !errors.Is(err, gitexec.ErrNotAFile) {
		t.Fatal(err)
	}
	blame, err := f.Blame(ctx, r, "", doc)
	if err != nil || len(blame.Lines) != 3 {
		t.Fatal(blame, err)
	}
	for i, origin := range []string{f.root, f.main, f.root} {
		line := blame.Lines[i]
		if line.CommitOID != origin || line.Line != i+1 || line.OrigLine != []int{1, 2, 2}[i] || line.Text != strings.Split(text, "\n")[i] ||
			line.AuthorName != "A. Test" || line.AuthorEmail != "a@example.org" || line.AuthorTime.IsZero() || line.Summary == "" {
			t.Errorf("blame %+v", line)
		}
	}
	if v, err := f.Search(ctx, r, "", delivery.SearchOptions{Query: "absent"}); err != nil || len(v.Matches) != 0 || v.Truncated {
		t.Fatal(v, err)
	}
	v, err := f.Search(ctx, r, "", delivery.SearchOptions{Query: "needle.*", IgnoreCase: true, Limit: 1, PathPrefix: "文 档"})
	if err != nil || !v.Truncated || len(v.Matches) != 1 || v.Matches[0] != (delivery.SearchMatch{Path: doc, Line: 1, Text: "Needle.*"}) {
		t.Fatal(v, err)
	}
	if v, err := f.Search(ctx, r, "", delivery.SearchOptions{Query: "Needle.*"}); err != nil || len(v.Matches) != 1 || !v.SkippedBinary {
		t.Fatal(v, err)
	}
	if err := os.WriteFile(filepath.Join(f.work, "large"), bytes.Repeat([]byte("a"), 5<<20), 0600); err != nil {
		t.Fatal(err)
	}
	f.git(t, "add", "large")
	f.git(t, "commit", "-m", "large")
	f.git(t, "push", f.dir, "main")
	for _, limit := range []int64{0, 9 << 20} {
		b, err := f.Blob(ctx, r, "", "large", limit)
		if err != nil || !b.Truncated || len(b.Content) != map[int64]int{0: 1 << 20, 9 << 20: 4 << 20}[limit] {
			t.Fatal(len(b.Content), err)
		}
	}
	if _, err := f.Blame(ctx, r, "", "large"); !errors.Is(err, gitexec.ErrFileTooLarge) {
		t.Fatal(err)
	}
	if d, err := f.CommitDetail(ctx, r, ""); err != nil || !d.Truncated || len(d.Patch) != 2<<20 {
		t.Fatal(len(d.Patch), err)
	}
}

func TestBrowseHistory(t *testing.T) {
	t.Parallel()
	f := newBrowseFixture(t)
	ctx, r := t.Context(), f.repo
	root, err := f.CommitDetail(ctx, r, "light")
	if err != nil || root.Commit.Body != "line one\nline two" || len(root.Files) != 4 || root.Files[1].Path != "binary" || !root.Files[1].Binary || root.Files[1].Status != "added" || root.Patch == "" {
		t.Fatal(root, err)
	}
	detail, err := f.CommitDetail(ctx, r, "main")
	if err != nil || !cmp.Equal(detail.Commit.Parents, []string{f.main, f.feature}) || len(detail.Files) != 1 || detail.Files[0].Path != "added" {
		t.Fatal(detail, err)
	}
	two, err := f.Compare(ctx, r, delivery.CompareOptions{Base: "feature", Head: f.main, Path: doc})
	if err != nil || len(two.Files) != 4 || two.MergeBaseOID != f.root || !strings.Contains(two.Patch, "+needle.*") || strings.Count(two.Patch, "diff --git") != 1 {
		t.Fatal(two, err)
	}
	three, err := f.Compare(ctx, r, delivery.CompareOptions{Base: "feature", Head: f.main, ThreeDot: true})
	if err != nil || three.MergeBaseOID != f.root {
		t.Fatal(three, err)
	}
	want := []delivery.DiffFileStat{{Path: "after\nname", OldPath: "before\tname", Status: "renamed"}, {Path: "delete", Status: "deleted", Deletions: 1}, {Path: doc, Status: "modified", Additions: 1}}
	if diff := cmp.Diff(want, three.Files); diff != "" {
		t.Fatal(diff)
	}
	filtered, err := f.Commits(ctx, r, "", delivery.CommitLogOptions{Path: doc, Author: "A. Test"})
	if err != nil || len(filtered.Items) != 2 || filtered.Items[0].OID != f.main || filtered.Items[0].Committer.Email != "c@example.org" {
		t.Fatal(filtered, err)
	}
	all, err := f.Commits(ctx, r, "", delivery.CommitLogOptions{})
	if err != nil || len(all.Items) != 4 {
		t.Fatal(all, err)
	}
	page, err := f.Commits(ctx, r, "", delivery.CommitLogOptions{Limit: 2})
	if err != nil || page.NextCursor == "" {
		t.Fatal(page, err)
	}
	f.git(t, "commit", "--allow-empty", "-m", "advance")
	f.git(t, "push", f.dir, "main")
	// A new branch named after the old commit must not redirect a page cursor.
	f.git(t, "--git-dir="+f.dir, "update-ref", "refs/heads/"+f.tip, f.root)
	next, err := f.Commits(ctx, r, "", delivery.CommitLogOptions{Limit: 2, Cursor: page.NextCursor})
	if err != nil || next.CommitOID != f.tip || next.NextCursor != "" {
		t.Fatal(next, err)
	}
	if diff := cmp.Diff(all.Items, append(page.Items, next.Items...)); diff != "" {
		t.Fatal(diff)
	}
}

func TestBrowseArchive(t *testing.T) {
	t.Parallel()
	f := newBrowseFixture(t)
	for _, format := range []delivery.ArchiveFormat{delivery.ArchiveZIP, delivery.ArchiveTarGz} {
		t.Run(string(format), func(t *testing.T) {
			var buf bytes.Buffer
			if err := f.Archive(t.Context(), f.repo, "release", format, &buf); err != nil {
				t.Fatal(err)
			}
			name := "widget-" + f.tip[:12] + "/" + doc
			var rd io.Reader
			if format == delivery.ArchiveZIP {
				z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
				if err != nil {
					t.Fatal(err)
				}
				file, err := z.Open(name)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = file.Close() }()
				rd = file
			} else {
				z, err := gzip.NewReader(&buf)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = z.Close() }()
				tr := tar.NewReader(z)
				for {
					h, err := tr.Next()
					if err != nil {
						t.Fatal(err)
					}
					if h.Name == name {
						rd = tr
						break
					}
				}
			}
			data, err := io.ReadAll(rd)
			if err != nil || string(data) != text {
				t.Fatal(string(data), err)
			}
		})
	}
}

func TestBrowseSHA256(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	base := filepath.Join(t.TempDir(), "store")
	if err := gitexec.Initialize(base); err != nil {
		t.Fatal(err)
	}
	s, err := gitexec.Open(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), Name: "widget", DefaultBranch: "main", State: "ready"}
	dir := filepath.Join(base, "repositories", r.ID+".git")
	f := browseFixture{work: t.TempDir()}
	f.git(t, "init", "--bare", "--template=", "--object-format=sha256", "-b", "main", dir)
	if err := os.WriteFile(filepath.Join(dir, "solomast-id"), []byte(r.WorkspaceID+"\n"+r.ID+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	bare := "--git-dir=" + dir
	tree := f.git(t, bare, "mktree")
	tip := f.git(t, bare, "commit-tree", tree, "-m", "tip")
	f.git(t, bare, "update-ref", "refs/heads/main", tip)
	if len(tip) != 64 {
		t.Fatal(tip)
	}
	for _, ref := range []string{tip, tip[:12], tip[:40], "HEAD"} {
		v, err := s.CommitDetail(ctx, r, ref)
		if err != nil || v.Commit.OID != tip {
			t.Fatal(ref, v, err)
		}
	}
	hidden := f.git(t, bare, "commit-tree", tree, "-m", "hidden")
	if _, err := s.ResolveCommit(ctx, r, hidden); !errors.Is(err, gitexec.ErrRefNotFound) {
		t.Fatal(err)
	}
}

func TestBrowseChangedTypesAndCopies(t *testing.T) {
	t.Parallel()
	f := newBrowseFixture(t)
	if err := os.Remove(filepath.Join(f.work, "binary")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("added", filepath.Join(f.work, "binary")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.work, "copy"), []byte("new file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.work, "added"), []byte("updated\n"), 0600); err != nil {
		t.Fatal(err)
	}
	f.git(t, "add", ".")
	f.git(t, "commit", "-m", "types")
	f.git(t, "push", f.dir, "main")
	diff, err := f.Compare(t.Context(), f.repo, delivery.CompareOptions{Base: f.tip, Head: "main"})
	if err != nil || len(diff.Files) != 3 || diff.Files[1].Status != "type_changed" || diff.Files[2].Status != "copied" || diff.Files[2].OldPath != "added" {
		t.Fatal(diff, err)
	}
	blob, err := f.Blob(t.Context(), f.repo, "", "binary", 0)
	if err != nil || blob.Content != "added" {
		t.Fatal(blob, err)
	}
}
