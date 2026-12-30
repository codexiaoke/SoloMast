package gitexec_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func independentFork(t *testing.T, f *browseFixture) *browseFixture {
	t.Helper()
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), Name: "copy", DefaultBranch: f.repo.DefaultBranch, State: "provisioning"}
	expectError(t, f.ForkRepository(t.Context(), id.NewOperation().String(), f.repo, r), nil)
	r.State = "ready"
	dir := filepath.Join(filepath.Dir(f.dir), r.ID+".git")
	return &browseFixture{Storage: f.Storage, repo: r, dir: dir, work: dir}
}

func assertAbsentObject(t *testing.T, dir, oid string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "--git-dir="+dir, "cat-file", "-e", oid)
	err := cmd.Run()
	if e, ok := errors.AsType[*exec.ExitError](err); !ok || e.ExitCode() != 1 {
		t.Fatalf("expected absent object %s in %s, got %v", oid, dir, err)
	}
}

func allowForkUpdate(context.Context) error { return nil }

func TestForkIndependentObjects(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	oid := putLFS(t, f, "visible")
	other := putLFS(t, f, "hidden")
	tip := f.edit(t, "main", "", createFile("asset", "version https://git-lfs.github.com/spec/v1\noid sha256:"+oid+"\nsize 7\n"))
	f.branch(t, "other", "main")
	f.git(t, "tag", "release", tip)
	f.branch(t, "hidden", "main")
	hidden := f.edit(t, "hidden", tip, createFile("private", "private"))
	f.git(t, "update-ref", "refs/reviews/hidden", hidden)
	f.git(t, "update-ref", "-d", "refs/heads/hidden")
	fork := independentFork(t, f)
	if refs := fork.git(t, "for-each-ref", "--format=%(refname)"); refs != "refs/heads/main\nrefs/heads/other\nrefs/tags/release" {
		t.Fatal(refs)
	}
	assertAbsentObject(t, fork.dir, hidden)
	if _, err := os.Stat(filepath.Join(fork.dir, "objects", "info", "alternates")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected alternates")
	}
	src, err := os.Stat(lfsPath(f, oid))
	expectError(t, err, nil)
	dst, err := os.Stat(lfsPath(fork, oid))
	expectError(t, err, nil)
	if os.SameFile(src, dst) {
		t.Fatal("shared LFS inode")
	}
	// Git can choose loose objects or packs for the same fetch.
	err = filepath.Walk(filepath.Join(fork.dir, "objects"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, err := filepath.Rel(fork.dir, path)
		if err != nil {
			return err
		}
		original, err := os.Stat(filepath.Join(f.dir, rel))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err == nil && os.SameFile(info, original) {
			t.Fatalf("shared Git object %s", rel)
		}
		return err
	})
	expectError(t, err, nil)
	if ok, _, err := fork.HasLFSObject(t.Context(), fork.repo, other); ok || err != nil {
		t.Fatalf("unreferenced LFS: %v %v", ok, err)
	}
	expectError(t, os.RemoveAll(f.dir), nil)
	fork.git(t, "fsck", "--full", "--strict")
	fork.expectTip(t, "main", tip)
}

func TestForkSyncGuards(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := newWriteFixture(t)
	root := f.edit(t, "main", "", createFile("a", "a"))
	fork := independentFork(t, f)
	tip := f.edit(t, "main", root, createFile("b", "b"))
	preview, err := f.PreviewSyncFork(ctx, f.repo, fork.repo, "main")
	if err != nil || preview.Status != "fast_forward" || preview.MergeBaseOID != root {
		t.Fatalf("%+v %v", preview, err)
	}
	assertAbsentObject(t, fork.dir, tip)
	_, err = f.SyncForkBranch(ctx, f.repo, fork.repo, "main", tip, allowForkUpdate)
	expectError(t, err, gitexec.ErrRefChanged)
	_, err = f.SyncForkBranch(ctx, f.repo, fork.repo, "main", root, allowForkUpdate)
	expectError(t, err, nil)
	f.branch(t, "upstream", "main")
	out, err := f.SyncForkBranch(ctx, f.repo, fork.repo, "upstream", "", allowForkUpdate)
	if err != nil || out.Status != "branch_missing" || out.ResultOID != tip {
		t.Fatalf("%+v %v", out, err)
	}
	local := fork.edit(t, "main", tip, createFile("c", "c"))
	out, err = f.SyncForkBranch(ctx, f.repo, fork.repo, "main", local, allowForkUpdate)
	if err != nil || out.Status != "up_to_date" || out.ResultOID != local {
		t.Fatalf("%+v %v", out, err)
	}
	f.edit(t, "main", tip, createFile("d", "d"))
	_, err = f.SyncForkBranch(ctx, f.repo, fork.repo, "main", local, allowForkUpdate)
	expectError(t, err, gitexec.ErrForkDiverged)
	fork.expectTip(t, "main", local)
}

func TestCrossRepoSnapshotIsolation(t *testing.T) {
	for _, strategy := range []delivery.MergeStrategy{delivery.MergeCommit, delivery.MergeSquash, delivery.MergeRebase} {
		t.Run(string(strategy), func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			f := newWriteFixture(t)
			root := f.edit(t, "main", "", createFile("a", "a"))
			fork := independentFork(t, f)
			fork.branch(t, "secret-draft", "main")
			secret := fork.edit(t, "secret-draft", root, createFile("secret", "secret"))
			fork.git(t, "tag", "secret", secret)
			head := fork.edit(t, "main", root, createFile("topic", "one"))
			base := f.edit(t, "main", root, createFile("b", "b"))
			pr := id.NewPullRequest()
			review := filepath.Join(filepath.Dir(filepath.Dir(f.dir)), "reviews", f.repo.ID, pr+".git")
			snapshot := func(expected string) {
				t.Helper()
				v, err := f.SyncCrossRepoPRSnapshot(ctx, f.repo, fork.repo, pr, "main", "main")
				if err != nil || v.HeadOID != expected || v.BaseOID != base || v.MergeBaseOID != root || !v.Mergeable {
					t.Fatalf("snapshot %+v %v", v, err)
				}
				assertAbsentObject(t, review, secret)
				assertAbsentObject(t, f.dir, expected)
			}
			snapshot(head)
			req := mergeRequest(strategy, base, head)
			req.SourceBranch = "main"
			advanced := fork.edit(t, "main", head, updateFile("topic", "two"))
			_, err := f.MergeCrossRepoPR(ctx, f.repo, fork.repo, pr, req, acceptCandidate)
			expectError(t, err, gitexec.ErrRefChanged)
			req.ExpectedHeadOID = advanced
			_, err = f.MergeCrossRepoPR(ctx, f.repo, fork.repo, pr, req, acceptCandidate)
			expectError(t, err, gitexec.ErrRefChanged)
			snapshot(advanced)
			old, err := f.CompareCrossRepoPRSnapshot(ctx, f.repo, pr, delivery.CompareOptions{Base: base, Head: head})
			if err != nil || len(old.Files) != 1 || old.Files[0].Path != "topic" || !old.ThreeDot {
				t.Fatalf("history %+v %v", old, err)
			}
			_, err = f.CompareCrossRepoPRSnapshot(ctx, f.repo, pr, delivery.CompareOptions{Base: base, Head: secret})
			expectError(t, err, gitexec.ErrRefChanged)
			result, err := f.MergeCrossRepoPR(ctx, f.repo, fork.repo, pr, req, acceptCandidate)
			expectError(t, err, nil)
			f.expectTip(t, "main", result.ResultOID)
			fork.expectTip(t, "main", advanced)
			if f.git(t, "show", "main:topic") != "two" {
				t.Fatal("wrong tree")
			}
			assertAbsentObject(t, f.dir, secret)
		})
	}
}

func TestForkSHA256AndUnbornHEAD(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := newWriteFixture(t)
	original := f.repo
	f.repo.ID = id.NewRepository()
	dir := filepath.Join(filepath.Dir(f.dir), f.repo.ID+".git")
	f.git(t, "init", "--bare", "--template=", "--object-format=sha256", "-b", "main", dir)
	expectError(t, os.WriteFile(filepath.Join(dir, "solomast-id"), []byte(f.repo.WorkspaceID+"\n"+f.repo.ID+"\n"), 0600), nil)
	f.dir, f.work = dir, dir
	fork := independentFork(t, f)
	if fork.git(t, "rev-parse", "--show-object-format") != "sha256" || fork.git(t, "symbolic-ref", "HEAD") != "refs/heads/main" {
		t.Fatal("fork did not inherit the unborn HEAD and object format")
	}
	tip := f.edit(t, "main", "", createFile("file", "base"))
	out, err := f.SyncForkBranch(ctx, f.repo, fork.repo, "main", "", allowForkUpdate)
	if err != nil || len(out.ResultOID) != 64 || out.ResultOID != tip {
		t.Fatal(out, err)
	}
	head := fork.edit(t, "main", tip, createFile("new", "change"))
	pr := id.NewPullRequest()
	v, err := f.SyncCrossRepoPRSnapshot(ctx, f.repo, fork.repo, pr, "main", "main")
	if err != nil || v.BaseOID != tip || v.HeadOID != head {
		t.Fatal(v, err)
	}
	_, err = f.SyncCrossRepoPRSnapshot(ctx, original, fork.repo, pr, "main", "main")
	expectError(t, err, gitexec.ErrInvalidQuery)
	_, err = f.CheckCrossRepoMerge(ctx, f.repo, pr, tip, head[:40])
	expectError(t, err, gitexec.ErrRefChanged)
}

func TestForkAndReviewLFSPublication(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := newWriteFixture(t)
	root := f.edit(t, "main", "", createFile("a", "a"))
	fork := independentFork(t, f)
	pointer := func(oid string) string {
		return "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize 3\n"
	}
	up := putLFS(t, f, "abc")
	tip := f.edit(t, "main", root, createFile("video", pointer(up)))
	expectError(t, os.Remove(lfsPath(f, up)), nil)
	other := delivery.Repository{ID: id.NewRepository(), WorkspaceID: f.repo.WorkspaceID, DefaultBranch: "main", State: "provisioning"}
	expectError(t, f.ForkRepository(ctx, id.NewOperation().String(), f.repo, other), delivery.ErrLFSObjectNotFound)
	_, err := f.SyncForkBranch(ctx, f.repo, fork.repo, "main", root, allowForkUpdate)
	expectError(t, err, delivery.ErrLFSObjectNotFound)
	fork.expectTip(t, "main", root)
	putLFS(t, f, "abc")
	_, err = f.SyncForkBranch(ctx, f.repo, fork.repo, "main", root, func(context.Context) error {
		if data, e := os.ReadFile(lfsPath(fork, up)); e != nil || string(data) != "abc" {
			t.Fatal("guard ran before LFS copy", e)
		}
		return delivery.RepositoryRestoring()
	})
	if app, ok := apperr.As(err); !ok || app.Code != "REPOSITORY_RESTORING" {
		t.Fatal(err)
	}
	fork.expectTip(t, "main", root)
	_, err = f.SyncForkBranch(ctx, f.repo, fork.repo, "main", root, allowForkUpdate)
	expectError(t, err, nil)
	if data, e := os.ReadFile(lfsPath(fork, up)); e != nil || string(data) != "abc" {
		t.Fatal("missing fork sync payload", e)
	}
	down := putLFS(t, fork, "xyz")
	head := fork.edit(t, "main", tip, createFile("audio", pointer(down)))
	pr := id.NewPullRequest()
	expectError(t, os.Remove(lfsPath(fork, down)), nil)
	_, err = f.SyncCrossRepoPRSnapshot(ctx, f.repo, fork.repo, pr, "main", "main")
	expectError(t, err, delivery.ErrLFSObjectNotFound)
	putLFS(t, fork, "xyz")
	_, err = f.SyncCrossRepoPRSnapshot(ctx, f.repo, fork.repo, pr, "main", "main")
	expectError(t, err, nil)
	req := mergeRequest(delivery.MergeCommit, tip, head)
	req.SourceBranch = "main"
	// The rejected candidate has already copied the payload, but only the isolated review references it.
	_, err = f.MergeCrossRepoPR(ctx, f.repo, fork.repo, pr, req, func(context.Context, delivery.MergeResult) error { return gitexec.ErrRefChanged })
	expectError(t, err, gitexec.ErrRefChanged)
	old := time.Now().Add(-2 * time.Hour)
	expectError(t, os.Chtimes(lfsPath(f, down), old, old), nil)
	keep, err := f.ReviewLFSOIDs(ctx, f.repo)
	expectError(t, err, nil)
	if !keep[down] {
		t.Fatal("review pin missing")
	}
	result, err := f.GCLFSObjects(ctx, f.repo, time.Hour, keep)
	if err != nil || result.DeletedObjects != 0 {
		t.Fatal("lost review payload", result, err)
	}
	_, err = f.MergeCrossRepoPR(ctx, f.repo, fork.repo, pr, req, acceptCandidate)
	expectError(t, err, nil)
	if data, e := os.ReadFile(lfsPath(f, down)); e != nil || string(data) != "xyz" {
		t.Fatal("missing cross-repository payload", e)
	}
}

func TestCrossRepoReviewSurvivesSourceGC(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := newWriteFixture(t)
	root := f.edit(t, "main", "", createFile("root", "a"))
	fork := independentFork(t, f)
	pointer := func(oid string) string {
		return "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize 3\n"
	}
	a, b := putLFS(t, f, "aaa"), putLFS(t, fork, "bbb")
	base := f.edit(t, "main", root, createFile("only-target", pointer(a)))
	fork.branch(t, "topic", "main")
	head := fork.edit(t, "topic", root, createFile("only-source", pointer(b)))
	pr := id.NewPullRequest()
	_, err := f.SyncCrossRepoPRSnapshot(ctx, f.repo, fork.repo, pr, "main", "topic")
	expectError(t, err, nil)
	if _, err = os.Stat(lfsPath(f, b)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("review escaped isolation", err)
	}
	fork.git(t, "update-ref", "-d", "refs/heads/topic")
	old := time.Now().Add(-2 * time.Hour)
	expectError(t, os.Chtimes(lfsPath(fork, b), old, old), nil)
	gc, err := fork.GCLFSObjects(ctx, fork.repo, time.Hour, nil)
	if err != nil || gc.DeletedObjects != 1 {
		t.Fatal(gc, err)
	}
	fork.git(t, "reflog", "expire", "--expire=now", "--all")
	fork.git(t, "gc", "--prune=now")
	assertAbsentObject(t, fork.dir, head)
	req := mergeRequest(delivery.MergeCommit, base, head)
	req.SourceBranch = "topic"
	result, err := f.MergeCrossRepoPR(ctx, f.repo, fork.repo, pr, req, acceptCandidate)
	expectError(t, err, nil)
	if parents := f.git(t, "show", "-s", "--format=%P", result.ResultOID); parents != base+" "+head {
		t.Fatal(parents)
	}
	for oid, want := range map[string]string{a: "aaa", b: "bbb"} {
		data, e := os.ReadFile(lfsPath(f, oid))
		if e != nil || string(data) != want {
			t.Fatal(oid, e)
		}
	}
}
