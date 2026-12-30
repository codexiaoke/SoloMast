package gitexec_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/id"
)

var (
	writer = delivery.CommitIdentity{Name: "Original Author", Email: "author@example.org",
		When: time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("east", 8*3600))}
	editor = delivery.CommitIdentity{Name: "Web Editor", Email: "editor@example.org",
		When: time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)}
)

func newWriteFixture(t *testing.T) *browseFixture {
	t.Helper()
	root := filepath.Join(t.TempDir(), "storage")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	s, err := gitexec.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(),
		Name: "bare", DefaultBranch: "main", State: "provisioning"}
	if err = s.Prepare(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	r.State = "ready"
	dir := filepath.Join(root, "repositories", r.ID+".git")
	// Run the existing independent Git assertions inside the bare repository.
	return &browseFixture{Storage: s, repo: r, dir: dir, work: dir}
}

func createFile(p, content string) delivery.FileOperation {
	return delivery.FileOperation{Kind: delivery.FileCreate, Path: p, Content: []byte(content)}
}

func updateFile(p, content string) delivery.FileOperation {
	return delivery.FileOperation{Kind: delivery.FileUpdate, Path: p, Content: []byte(content)}
}

func webRequest(branch, tip string, ops ...delivery.FileOperation) delivery.WebCommitRequest {
	return delivery.WebCommitRequest{Branch: branch, ExpectedHeadOID: tip, Author: writer, Committer: editor,
		Message: "Edit files\n\nKeep this body.\n", Operations: ops}
}

func (f *browseFixture) edit(t *testing.T, branch, tip string, ops ...delivery.FileOperation) string {
	t.Helper()
	result, err := f.ApplyWebCommit(t.Context(), f.repo, webRequest(branch, tip, ops...))
	if err != nil {
		t.Fatalf("edit %s: %v", branch, err)
	}
	if result.Branch != branch || result.BaseOID != tip || result.CommitOID != f.git(t, "rev-parse", "refs/heads/"+branch) ||
		result.TreeOID != f.git(t, "rev-parse", result.CommitOID+"^{tree}") {
		t.Fatalf("unexpected published commit: %+v", result)
	}
	return result.CommitOID
}

func (f *browseFixture) branch(t *testing.T, name, start string) {
	t.Helper()
	if err := f.CreateBranch(t.Context(), f.repo, name, start); err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
}

func (f *browseFixture) expectTip(t *testing.T, branch, oid string) {
	t.Helper()
	if got := f.git(t, "rev-parse", "refs/heads/"+branch); got != oid {
		t.Fatalf("%s at %s, want %s", branch, got, oid)
	}
}

func expectError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func expectConflict(t *testing.T, err error, files ...string) {
	t.Helper()
	expectError(t, err, gitexec.ErrMergeConflict)
	conflict, ok := errors.AsType[*gitexec.ConflictError](err)
	if !ok || !cmp.Equal(conflict.Files, files) {
		t.Fatalf("got conflict %+v, want %q", conflict, files)
	}
}

func TestBranchTransactions(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	root := f.edit(t, "main", "", createFile("a", "one"))
	tip := f.edit(t, "main", root, updateFile("a", "two"))
	f.branch(t, "review/new", root[:12])
	f.expectTip(t, "review/new", root)
	expectError(t, f.CreateBranch(ctx, r, "review/new", "main"), gitexec.ErrRefExists)
	expectError(t, f.CreateBranch(ctx, r, "review", "main"), gitexec.ErrRefExists)
	expectError(t, f.DeleteBranch(ctx, r, "review/new", tip), gitexec.ErrRefChanged)
	f.expectTip(t, "review/new", root)
	for _, invalid := range []string{"-d", "a/..", "main\ndelete refs/heads/review/new", "a.lock"} {
		expectError(t, f.CreateBranch(ctx, r, invalid, "main"), gitexec.ErrInvalidQuery)
		expectError(t, f.DeleteBranch(ctx, r, invalid, root), gitexec.ErrInvalidQuery)
	}
	f.branch(t, "next", "main")
	expectError(t, f.SetDefaultBranch(ctx, r, "next"), nil)
	expectError(t, f.DeleteBranch(ctx, r, "main", tip), gitexec.ErrProtectedDefaultBranch)
	expectError(t, f.DeleteBranch(ctx, r, "next", tip), gitexec.ErrProtectedDefaultBranch)
	expectError(t, f.DeleteBranch(ctx, r, "review/new", root), nil)
	expectError(t, f.DeleteBranch(ctx, r, "review/new", root), gitexec.ErrRefChanged)
	if got := f.git(t, "branch", "--format=%(refname:short)"); got != "main\nnext" {
		t.Fatalf("unexpected branches %q", got)
	}
}

func TestTagTransactions(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	root := f.edit(t, "main", "", createFile("a", "one"))
	tip := f.edit(t, "main", root, updateFile("a", "two"))
	for _, m := range []delivery.TagMutation{
		{Name: "v1", TargetRef: root},
		{Name: "release/v2+build", TargetRef: "main", Annotated: true, Message: "Version 2\n\nBody", Tagger: writer},
	} {
		expectError(t, f.CreateTag(ctx, r, m), nil)
		expectError(t, f.CreateTag(ctx, r, m), gitexec.ErrRefExists)
		tags, err := f.Tags(ctx, r)
		if err != nil || len(tags) != 1 {
			t.Fatalf("read tags: %+v, %v", tags, err)
		}
		tag := tags[0]
		if tag.Name != m.Name || tag.Annotated != m.Annotated || tag.Message != m.Message {
			t.Fatalf("wrong tag: %+v", tag)
		}
		if m.Annotated {
			if tag.TargetOID != tip || tag.OID == tip || tag.Tagger != writer.Name || !tag.TaggedAt.Equal(writer.When) {
				t.Fatalf("wrong annotation: %+v", tag)
			}
		} else if tag.OID != root || tag.TargetOID != root {
			t.Fatalf("wrong lightweight tag: %+v", tag)
		}
		expectError(t, f.DeleteTag(ctx, r, tag.Name, tip), gitexec.ErrRefChanged)
		expectError(t, f.DeleteTag(ctx, r, tag.Name, tag.OID), nil)
	}
	for _, name := range []string{"", "-bad", "v..1", "a.lock", "bad\nprepare", "v 1"} {
		expectError(t, f.CreateTag(ctx, r, delivery.TagMutation{Name: name, TargetRef: "main"}), gitexec.ErrInvalidQuery)
		expectError(t, f.DeleteTag(ctx, r, name, tip), gitexec.ErrInvalidQuery)
	}
	expectError(t, f.CreateTag(ctx, r, delivery.TagMutation{Name: "invalid", TargetRef: "main", Annotated: true}), gitexec.ErrInvalidQuery)
	if got := f.git(t, "tag"); got != "" {
		t.Fatalf("unexpected tags: %s", got)
	}
}

func TestWebCommitBareIndex(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	const file = "src/[a]*.sh"
	const obsolete = "old\tfile\nname"
	first := createFile(file, "one")
	first.Mode = "100755"
	root := f.edit(t, "main", "", first, createFile(obsolete, "remove me"))
	if got := f.git(t, "log", "-1", "--format=%P|%an|%ae|%aI|%cn|%ce|%ct"); got !=
		"|Original Author|author@example.org|2026-01-02T03:04:05+08:00|Web Editor|editor@example.org|"+strconv.FormatInt(editor.When.Unix(), 10) {
		t.Fatalf("incorrect root metadata: %s", got)
	}
	update := updateFile(file, "two")
	update.ExpectedBlobOID = f.git(t, "rev-parse", root+":"+file)
	tip := f.edit(t, "main", root, update, delivery.FileOperation{Kind: delivery.FileDelete, Path: obsolete})
	if got := f.git(t, "ls-tree", "-r", "--format=%(objectmode) %(path)", tip); got != "100755 "+file ||
		f.git(t, "show", tip+":"+file) != "two" || f.git(t, "rev-parse", tip+"^") != root {
		t.Fatalf("unexpected edit: %s", got)
	}
	req := webRequest("proposal", tip, createFile("plan", "draft"))
	req.CreateBranch, req.BaseRef = true, "main"
	result, err := f.ApplyWebCommit(ctx, r, req)
	if err != nil || result.Branch != "proposal" || result.BaseOID != tip || f.git(t, "rev-parse", "proposal^") != tip ||
		f.git(t, "show", "proposal:plan") != "draft" {
		t.Fatalf("create proposal: %+v, %v", result, err)
	}
	_, err = f.ApplyWebCommit(ctx, r, req)
	expectError(t, err, gitexec.ErrRefExists)
	req.Branch, req.ExpectedHeadOID = "stale", root
	_, err = f.ApplyWebCommit(ctx, r, req)
	expectError(t, err, gitexec.ErrRefChanged)
	f.expectTip(t, "main", tip)
	if _, err := os.Stat(filepath.Join(f.dir, "index")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("bare index leaked: %v", err)
	}
}

func TestWebCommitRejectsInvalidBatch(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	root := f.edit(t, "main", "", createFile("a", "one"), createFile("dir/file", "first"))
	tip := f.edit(t, "main", root, updateFile("a", "two"))
	stale := f.git(t, "rev-parse", root+":a")
	for _, tc := range []struct {
		name string
		ops  []delivery.FileOperation
		want error
	}{
		{"empty", nil, gitexec.ErrEmptyCommit},
		{"unchanged", []delivery.FileOperation{updateFile("a", "two")}, gitexec.ErrEmptyCommit},
		{"create existing", []delivery.FileOperation{createFile("a", "")}, gitexec.ErrPathExists},
		{"replace directory", []delivery.FileOperation{createFile("dir", "")}, gitexec.ErrPathExists},
		{"file ancestor", []delivery.FileOperation{createFile("a/child", "")}, gitexec.ErrPathExists},
		{"batch prefix", []delivery.FileOperation{createFile("x/y/z", ""), createFile("x/y", "")}, gitexec.ErrPathExists},
		{"duplicate", []delivery.FileOperation{updateFile("a", ""), updateFile("a", "")}, gitexec.ErrInvalidQuery},
		{"stale update", []delivery.FileOperation{{Kind: delivery.FileUpdate, Path: "a", ExpectedBlobOID: stale}}, gitexec.ErrRefChanged},
		{"stale delete", []delivery.FileOperation{{Kind: delivery.FileDelete, Path: "a", ExpectedBlobOID: stale}}, gitexec.ErrRefChanged},
		{"remove directory", []delivery.FileOperation{{Kind: delivery.FileDelete, Path: "dir"}}, gitexec.ErrNotAFile},
		{"missing update", []delivery.FileOperation{createFile("new", "draft"), updateFile("missing", "")}, gitexec.ErrPathNotFound},
		{"missing delete", []delivery.FileOperation{{Kind: delivery.FileDelete, Path: "missing"}}, gitexec.ErrPathNotFound},
		{"mode", []delivery.FileOperation{{Kind: delivery.FileCreate, Path: "x", Mode: "120000"}}, gitexec.ErrInvalidQuery},
		{"unknown", []delivery.FileOperation{{Kind: "move", Path: "x"}}, gitexec.ErrInvalidQuery},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.ApplyWebCommit(t.Context(), f.repo, webRequest("main", tip, tc.ops...))
			expectError(t, err, tc.want)
			f.expectTip(t, "main", tip)
		})
	}
	for _, p := range []string{"", "../path", "dir/../file", "/etc/passwd", "A:/bad", "x/.Git/config", "bad\x00name", "-option"} {
		_, err := f.ApplyWebCommit(t.Context(), f.repo, webRequest("main", tip, createFile(p, "")))
		expectError(t, err, gitexec.ErrInvalidQuery)
	}
	for _, name := range []string{"", " ", "bad<", "bad>", "bad\r", "bad\nname", "bad\x00name", "bad\tname"} {
		req := webRequest("main", tip, createFile("new", ""))
		req.Author.Name = name
		_, err := f.ApplyWebCommit(t.Context(), f.repo, req)
		expectError(t, err, gitexec.ErrInvalidQuery)
	}
	if (delivery.CommitIdentity{Name: "Person", Email: "mail"}).Valid() ||
		(delivery.CommitIdentity{Name: "Person", Email: "a\nb", When: writer.When}).Valid() {
		t.Fatal("accepted invalid identity")
	}
	for _, oid := range []string{"", root} {
		_, err := f.ApplyWebCommit(t.Context(), f.repo, webRequest("main", oid, createFile("new", "")))
		expectError(t, err, gitexec.ErrRefChanged)
	}
	f.expectTip(t, "main", tip)
}

func TestCherryPick(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	root := f.edit(t, "main", "", createFile("a", "one"))
	f.branch(t, "source", "main")
	src := f.edit(t, "source", root, updateFile("a", "two"))
	tip := f.edit(t, "main", root, createFile("keep", "yes"))
	operator := delivery.CommitIdentity{Name: "Operator", Email: "operator@example.org", When: editor.When.Add(time.Hour)}
	req := delivery.CherryPickRequest{TargetBranch: "main", ExpectedHeadOID: tip, CommitRef: "source", Committer: operator}
	result, err := f.CherryPick(ctx, r, req)
	if err != nil || result.Branch != "main" || result.SourceCommitOID != src || result.NewCommitOID == src ||
		result.TreeOID != f.git(t, "rev-parse", "main^{tree}") || f.git(t, "rev-parse", "main^") != tip ||
		f.git(t, "show", "main:a") != "two" || f.git(t, "show", "main:keep") != "yes" {
		t.Fatalf("pick: %+v, %v", result, err)
	}
	f.expectTip(t, "main", result.NewCommitOID)
	format := "--format=%an|%ae|%aI|%B"
	if f.git(t, "show", "-s", format, src) != f.git(t, "show", "-s", format, "main") ||
		f.git(t, "show", "-s", "--format=%cn|%ce|%ct", "main") != "Operator|operator@example.org|"+strconv.FormatInt(operator.When.Unix(), 10) {
		t.Fatal("author or message changed")
	}
	_, err = f.CherryPick(ctx, r, req)
	expectError(t, err, gitexec.ErrRefChanged)
	req.ExpectedHeadOID = result.NewCommitOID
	_, err = f.CherryPick(ctx, r, req)
	expectError(t, err, gitexec.ErrEmptyCommit)
	f.branch(t, "conflict", root)
	req.TargetBranch = "conflict"
	req.ExpectedHeadOID = f.edit(t, "conflict", root, updateFile("a", "different"))
	_, err = f.CherryPick(ctx, r, req)
	expectConflict(t, err, "a")
	f.expectTip(t, "conflict", req.ExpectedHeadOID)
}

func TestCherryPickMergeAndRoot(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	root := f.edit(t, "main", "", createFile("original", "file"))
	f.branch(t, "topic", root)
	side := f.edit(t, "topic", root, createFile("feature", "new"))
	tip := f.edit(t, "main", root, createFile("keep", "local"))
	merged, err := f.MergePullRequest(ctx, r, mergeRequest(delivery.MergeCommit, tip, side), acceptCandidate)
	expectError(t, err, nil)
	f.branch(t, "backport", root)
	req := delivery.CherryPickRequest{TargetBranch: "backport", ExpectedHeadOID: root, CommitRef: merged.ResultOID,
		Committer: editor, MessageOverride: "Backport"}
	for _, n := range []int{-1, 0, 3} {
		req.MainlineParent = n
		_, err := f.CherryPick(ctx, r, req)
		expectError(t, err, gitexec.ErrInvalidQuery)
	}
	req.MainlineParent = 1
	result, err := f.CherryPick(ctx, r, req)
	if err != nil || f.git(t, "log", "-1", "--format=%B", "backport") != "Backport" ||
		result.TreeOID != f.git(t, "rev-parse", side+"^{tree}") {
		t.Fatalf("pick merge: %+v, %v", result, err)
	}
	other := f.git(t, "commit-tree", f.git(t, "mktree"), "-m", "orphan")
	req.CommitRef, req.ExpectedHeadOID, req.MainlineParent = other, result.NewCommitOID, 0
	_, err = f.CherryPick(ctx, r, req)
	expectError(t, err, gitexec.ErrRefNotFound)
	expectError(t, f.CreateBranch(ctx, r, "unreachable", other), gitexec.ErrRefNotFound)
	expectError(t, f.CreateTag(ctx, r, delivery.TagMutation{Name: "unreachable", TargetRef: other}), gitexec.ErrRefNotFound)
	f.git(t, "update-ref", "refs/heads/other", other)
	req.TargetBranch, req.ExpectedHeadOID, req.CommitRef = "other", other, root
	result, err = f.CherryPick(ctx, r, req)
	if err != nil || result.TreeOID != f.git(t, "rev-parse", root+"^{tree}") {
		t.Fatalf("pick root: %+v, %v", result, err)
	}
}

func TestDeleteRequiresFullObjectID(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	// In a SHA-256 repository a 40-digit ID can still resolve as an abbreviation.
	r.ID = id.NewRepository()
	dir := filepath.Join(filepath.Dir(f.dir), r.ID+".git")
	f.git(t, "init", "--bare", "--template=", "--object-format=sha256", "-b", "main", dir)
	if err := os.WriteFile(filepath.Join(dir, "solomast-id"), []byte(r.WorkspaceID+"\n"+r.ID+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	f.repo, f.dir, f.work = r, dir, dir
	root := f.edit(t, "main", "", createFile("file", "data"))
	if len(root) != 64 {
		t.Fatalf("unexpected object format: %s", root)
	}
	f.branch(t, "topic", root)
	expectError(t, f.CreateTag(ctx, r, delivery.TagMutation{Name: "release", TargetRef: root}), nil)
	expectError(t, f.DeleteBranch(ctx, r, "topic", root[:40]), gitexec.ErrRefChanged)
	expectError(t, f.DeleteTag(ctx, r, "release", root[:40]), gitexec.ErrRefChanged)
	f.expectTip(t, "topic", root)
	expectError(t, f.DeleteBranch(ctx, r, "topic", root), nil)
	expectError(t, f.DeleteTag(ctx, r, "release", root), nil)
	f.edit(t, "main", root, delivery.FileOperation{Kind: delivery.FileDelete, Path: "file"})
}
