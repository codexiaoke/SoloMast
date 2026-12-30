package gitexec_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
)

func acceptCandidate(context.Context, delivery.MergeResult) error { return nil }

func mergeRequest(strategy delivery.MergeStrategy, base, head string) delivery.MergeRequest {
	return delivery.MergeRequest{Strategy: strategy, SourceBranch: "topic", ExpectedHeadOID: head,
		TargetBranch: "main", ExpectedBaseOID: base, Message: "Integrate feature\n", Author: writer, Committer: editor}
}

func diverge(t *testing.T) *browseFixture {
	t.Helper()
	f := newWriteFixture(t)
	f.root = f.edit(t, "main", "", createFile("base", "start"))
	f.branch(t, "topic", "main")
	f.main = f.edit(t, "main", f.root, createFile("target", "independent"))
	f.feature = f.edit(t, "topic", f.root, createFile("topic", "step one"))
	f.tip = f.edit(t, "topic", f.feature, updateFile("topic", "step two"))
	return f
}

func TestCheckMergeAndConflicts(t *testing.T) {
	t.Parallel()
	f := diverge(t)
	ctx, r := t.Context(), f.repo
	preview, err := f.CheckMerge(ctx, r, "main", "topic")
	if err != nil || !preview.Mergeable || preview.BaseOID != f.main || preview.HeadOID != f.tip ||
		preview.MergeBaseOID != f.root || len(preview.ConflictFiles) != 0 ||
		f.git(t, "show", preview.TreeOID+":topic") != "step two" || f.git(t, "show", preview.TreeOID+":target") != "independent" {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	const unusual = "notes/文 件\twith\nnewline"
	base := f.edit(t, "main", f.main, updateFile("base", "ours"), createFile(unusual, "local"))
	head := f.edit(t, "topic", f.tip, updateFile("base", "theirs"), createFile(unusual, "remote"))
	preview, err = f.CheckMerge(ctx, r, base, head)
	paths := []string{"base", unusual}
	if err != nil || preview.Mergeable || preview.TreeOID != "" || !cmp.Equal(preview.ConflictFiles, paths) {
		t.Fatalf("conflict preview: %+v, %v", preview, err)
	}
	for _, strategy := range []delivery.MergeStrategy{delivery.MergeCommit, delivery.MergeSquash, delivery.MergeRebase} {
		_, err := f.MergePullRequest(ctx, r, mergeRequest(strategy, base, head), acceptCandidate)
		expectConflict(t, err, paths...)
		f.expectTip(t, "main", base)
		f.expectTip(t, "topic", head)
	}
}

func TestMergeRejectsNewSourceOrBase(t *testing.T) {
	t.Parallel()
	f := diverge(t)
	ctx, r := t.Context(), f.repo
	reviewed, err := f.CheckMerge(ctx, r, "main", "topic")
	expectError(t, err, nil)
	// Both old objects remain reachable. Only a guard on the live source
	// can reject publication of the reviewed pair after the new push.
	pushed := f.edit(t, "topic", reviewed.HeadOID, createFile("unreviewed", "new"))
	for _, strategy := range []delivery.MergeStrategy{delivery.MergeCommit, delivery.MergeSquash, delivery.MergeRebase} {
		req := mergeRequest(strategy, reviewed.BaseOID, reviewed.HeadOID)
		_, err := f.MergePullRequest(ctx, r, req, acceptCandidate)
		expectError(t, err, gitexec.ErrRefChanged)
		f.expectTip(t, "main", reviewed.BaseOID)
		f.expectTip(t, "topic", pushed)
	}
	advanced := f.edit(t, "main", reviewed.BaseOID, createFile("latest", "keep"))
	_, err = f.MergePullRequest(ctx, r, mergeRequest(delivery.MergeCommit, reviewed.BaseOID, pushed), acceptCandidate)
	expectError(t, err, gitexec.ErrRefChanged)
	f.expectTip(t, "main", advanced)
	f.expectTip(t, "topic", pushed)
}

func TestMergeStrategies(t *testing.T) {
	t.Parallel()
	for _, strategy := range []delivery.MergeStrategy{delivery.MergeCommit, delivery.MergeSquash, delivery.MergeRebase} {
		t.Run(string(strategy), func(t *testing.T) {
			t.Parallel()
			f := diverge(t)
			ctx, r := t.Context(), f.repo
			preview, err := f.CheckMerge(ctx, r, "main", "topic")
			expectError(t, err, nil)
			req := mergeRequest(strategy, f.main, f.tip)
			req.Committer.Name = "Reviewer"
			result, err := f.MergePullRequest(ctx, r, req, acceptCandidate)
			if err != nil || result.Strategy != strategy || result.TargetBranch != "main" ||
				result.BaseOID != f.main || result.HeadOID != f.tip || result.ResultOID == "" {
				t.Fatalf("merge: %+v, %v", result, err)
			}
			f.expectTip(t, "main", result.ResultOID)
			f.expectTip(t, "topic", f.tip)
			if f.git(t, "rev-parse", "main^{tree}") != preview.TreeOID ||
				f.git(t, "show", "main:target") != "independent" || f.git(t, "show", "main:topic") != "step two" ||
				f.git(t, "show", "-s", "--format=%cn", "main") != "Reviewer" {
				t.Fatal("wrong final tree or committer")
			}
			if strategy == delivery.MergeRebase {
				if len(result.RebasedCommits) != 2 {
					t.Fatalf("missing rebase mapping: %+v", result.RebasedCommits)
				}
				parent := f.main
				for i, old := range []string{f.feature, f.tip} {
					pair := result.RebasedCommits[i]
					format := "--format=%an|%ae|%aI|%B"
					if pair.OldOID != old || pair.NewOID == old || f.git(t, "log", "-1", "--format=%P", pair.NewOID) != parent ||
						f.git(t, "log", "-1", format, old) != f.git(t, "log", "-1", format, pair.NewOID) ||
						f.git(t, "show", pair.NewOID+":topic") != f.git(t, "show", old+":topic") {
						t.Fatalf("wrong replay %d: %+v", i, pair)
					}
					parent = pair.NewOID
				}
				f.expectTip(t, "main", parent)
				return
			}
			parents := f.main
			if strategy == delivery.MergeCommit {
				parents += " " + f.tip
			}
			if got := f.git(t, "show", "-s", "--format=%P", "main"); got != parents ||
				f.git(t, "show", "-s", "--format=%B", "main") != "Integrate feature" || len(result.RebasedCommits) != 0 {
				t.Fatalf("unexpected parents %s or metadata: %+v", got, result)
			}
		})
	}
}

func TestMergeRejectsDisjointAndNonLinearHistory(t *testing.T) {
	t.Parallel()
	f := diverge(t)
	ctx, r := t.Context(), f.repo
	orphan := f.git(t, "commit-tree", f.git(t, "rev-parse", "main^{tree}"), "-m", "unrelated")
	f.git(t, "update-ref", "refs/heads/orphan", orphan)
	_, err := f.CheckMerge(ctx, r, "main", "orphan")
	expectError(t, err, gitexec.ErrNoMergeBase)
	req := mergeRequest(delivery.MergeCommit, f.main, orphan)
	req.SourceBranch = "orphan"
	_, err = f.MergePullRequest(ctx, r, req, acceptCandidate)
	expectError(t, err, gitexec.ErrNoMergeBase)

	f.branch(t, "side", f.root)
	side := f.edit(t, "side", f.root, createFile("side", "another feature"))
	req = mergeRequest(delivery.MergeCommit, f.tip, side)
	req.SourceBranch, req.TargetBranch = "side", "topic"
	merged, err := f.MergePullRequest(ctx, r, req, acceptCandidate)
	expectError(t, err, nil)
	preview, err := f.CheckMerge(ctx, r, f.main, merged.ResultOID)
	if err != nil || preview.RebaseBlocker != "REBASE_MERGE_COMMIT" {
		t.Fatal(preview, err)
	}
	_, err = f.MergePullRequest(ctx, r, mergeRequest(delivery.MergeRebase, f.main, merged.ResultOID), acceptCandidate)
	expectError(t, err, gitexec.ErrInvalidQuery)
	f.expectTip(t, "main", f.main)
}

func TestSquashRejectsUnchangedTree(t *testing.T) {
	t.Parallel()
	f := diverge(t)
	newTip := f.edit(t, "main", f.main, createFile("topic", "step two"))
	_, err := f.MergePullRequest(t.Context(), f.repo, mergeRequest(delivery.MergeSquash, newTip, f.tip), acceptCandidate)
	expectError(t, err, gitexec.ErrEmptyCommit)
	f.expectTip(t, "main", newTip)
}

func TestRebaseLimit(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	root := f.edit(t, "main", "", createFile("base", "base"))
	// A single native import creates the long chain without spawning 201 Git processes.
	var history strings.Builder
	for i := range 201 {
		history.WriteString("commit refs/heads/topic\ncommitter Test <a@example.org> 1700000000 +0000\ndata 1\nx\n")
		if i == 0 {
			history.WriteString("from " + root + "\n")
		}
		history.WriteString("M 100644 inline file\ndata 1\nx\n\n")
	}
	cmd := exec.CommandContext(t.Context(), "git", "fast-import", "--quiet")
	cmd.Dir = f.dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	cmd.Stdin = strings.NewReader(history.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fast-import: %s, %v", out, err)
	}
	if got := f.git(t, "rev-list", "--count", "main..topic"); got != "201" {
		t.Fatalf("wrong chain length: %s", got)
	}
	head := f.git(t, "rev-parse", "topic")
	preview, err := f.CheckMerge(t.Context(), f.repo, root, head)
	if err != nil || preview.RebaseBlocker != "REBASE_LIMIT_EXCEEDED" {
		t.Fatal(preview, err)
	}
	_, err = f.MergePullRequest(t.Context(), f.repo, mergeRequest(delivery.MergeRebase, root, head), acceptCandidate)
	expectError(t, err, gitexec.ErrInvalidQuery)
	f.expectTip(t, "main", root)
}

func revertRequest(tip, ref string) delivery.RevertRequest {
	return delivery.RevertRequest{TargetBranch: "main", ExpectedHeadOID: tip, CommitRef: ref,
		Author: writer, Committer: editor, Message: "Undo change\n"}
}

func TestRevertCommit(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	root := f.edit(t, "main", "", createFile("a", "one"))
	second := f.edit(t, "main", root, updateFile("a", "two"))
	tip := f.edit(t, "main", second, createFile("keep", "three"))
	req := revertRequest(tip, second)
	result, err := f.RevertCommit(ctx, r, req)
	if err != nil || result.Branch != "main" || result.RevertedOID != second ||
		result.TreeOID != f.git(t, "rev-parse", "main^{tree}") || f.git(t, "rev-parse", "main^") != tip ||
		f.git(t, "show", "main:a") != "one" || f.git(t, "show", "main:keep") != "three" ||
		f.git(t, "show", "-s", "--format=%B", "main") != "Undo change" {
		t.Fatalf("wrong inverse: %+v, %v", result, err)
	}
	f.expectTip(t, "main", result.NewCommitOID)
	_, err = f.RevertCommit(ctx, r, req)
	expectError(t, err, gitexec.ErrRefChanged)
	req.ExpectedHeadOID = result.NewCommitOID
	_, err = f.RevertCommit(ctx, r, req)
	expectError(t, err, gitexec.ErrEmptyCommit)
	req.CommitRef = root
	req.CreateBranch = "revert/root"
	review, err := f.RevertCommit(ctx, r, req)
	if err != nil || review.Branch != req.CreateBranch || f.git(t, "rev-parse", "revert/root^") != result.NewCommitOID ||
		f.git(t, "ls-tree", "--name-only", "revert/root") != "keep" {
		t.Fatalf("root revert: %+v, %v", review, err)
	}
	f.expectTip(t, "revert/root", review.NewCommitOID)
	_, err = f.RevertCommit(ctx, r, req)
	expectError(t, err, gitexec.ErrRefExists)
	f.expectTip(t, "main", result.NewCommitOID)
}

func TestRevertMergeMainline(t *testing.T) {
	t.Parallel()
	f := diverge(t)
	ctx, r := t.Context(), f.repo
	merged, err := f.MergePullRequest(ctx, r, mergeRequest(delivery.MergeCommit, f.main, f.tip), acceptCandidate)
	expectError(t, err, nil)
	req := revertRequest(merged.ResultOID, merged.ResultOID)
	for _, invalid := range []int{-1, 0, 3} {
		req.MainlineParent = invalid
		_, err = f.RevertCommit(ctx, r, req)
		expectError(t, err, gitexec.ErrInvalidQuery)
	}
	req.MainlineParent = 1
	result, err := f.RevertCommit(ctx, r, req)
	if err != nil || result.TreeOID != f.git(t, "rev-parse", f.main+"^{tree}") ||
		f.git(t, "show", "-s", "--format=%P", result.NewCommitOID) != merged.ResultOID {
		t.Fatalf("revert merge: %+v, %v", result, err)
	}
	f.expectTip(t, "main", result.NewCommitOID)
	f.expectTip(t, "topic", f.tip)
}

func TestRevertConflictAndVisibility(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	root := f.edit(t, "main", "", createFile("a", "one"))
	second := f.edit(t, "main", root, updateFile("a", "two"))
	tip := f.edit(t, "main", second, updateFile("a", "three"))
	req := revertRequest(tip, second)
	req.CreateBranch = "conflict"
	_, err := f.RevertCommit(ctx, r, req)
	expectConflict(t, err, "a")
	_, err = f.ResolveCommit(ctx, r, "conflict")
	expectError(t, err, gitexec.ErrRefNotFound)
	req.CommitRef = f.git(t, "commit-tree", f.git(t, "rev-parse", "main^{tree}"), "-m", "unreachable")
	_, err = f.RevertCommit(ctx, r, req)
	expectError(t, err, gitexec.ErrRefNotFound)
	f.expectTip(t, "main", tip)
}

func TestOpposingMergesPublishOnlyOneTarget(t *testing.T) {
	t.Parallel()
	f := diverge(t)
	ctx, r := t.Context(), f.repo
	// Each write invalidates the other request's source. Target-only
	// comparisons would incorrectly allow both transactions to commit.
	forward := mergeRequest(delivery.MergeCommit, f.main, f.tip)
	reverse := mergeRequest(delivery.MergeCommit, f.tip, f.main)
	reverse.SourceBranch, reverse.TargetBranch = "main", "topic"
	start := make(chan struct{})
	var wg sync.WaitGroup
	var results [2]delivery.MergeResult
	var errs [2]error
	for i, req := range []delivery.MergeRequest{forward, reverse} {
		wg.Go(func() {
			<-start
			results[i], errs[i] = f.MergePullRequest(ctx, r, req, acceptCandidate)
		})
	}
	close(start)
	wg.Wait()
	switch {
	case errs[0] == nil && errors.Is(errs[1], gitexec.ErrRefChanged):
		f.expectTip(t, "main", results[0].ResultOID)
		f.expectTip(t, "topic", f.tip)
	case errs[1] == nil && errors.Is(errs[0], gitexec.ErrRefChanged):
		f.expectTip(t, "main", f.main)
		f.expectTip(t, "topic", results[1].ResultOID)
	default:
		t.Fatalf("opposing merges: %v", errs)
	}
}

func TestMergeCandidateMustBeDurableBeforePublication(t *testing.T) {
	t.Parallel()
	f := diverge(t)
	unavailable := errors.New("candidate unavailable")
	_, err := f.MergePullRequest(t.Context(), f.repo, mergeRequest(delivery.MergeCommit, f.main, f.tip), func(_ context.Context, result delivery.MergeResult) error {
		if result.ResultOID == "" || result.HeadOID != f.tip || result.BaseOID != f.main {
			t.Fatal(result)
		}
		f.expectTip(t, "main", f.main)
		return unavailable
	})
	expectError(t, err, unavailable)
	f.expectTip(t, "main", f.main)
}
