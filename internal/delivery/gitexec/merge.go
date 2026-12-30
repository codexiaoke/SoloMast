package gitexec

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"solomast/internal/delivery"
)

func (b browseRepo) mergeBase(ctx context.Context, base, head string) (string, error) {
	out, err := b.output(ctx, "merge-base", base, head)
	if noMatch(err) {
		return "", ErrNoMergeBase
	}
	if err != nil {
		return "", err
	}
	oid := strings.TrimSpace(out)
	if !fullOID(oid) {
		return "", errMalformed
	}
	return oid, nil
}

func (b browseRepo) mergeTree(ctx context.Context, ancestor, ours, theirs string) (string, error) {
	// NUL delimiters preserve literal paths. Suppress diagnostic records so
	// only unresolved paths follow the tree ID, even on a conflicted merge.
	args := []string{"merge-tree", "--write-tree", "--name-only", "--no-messages", "-z"}
	if ancestor != "" {
		args = append(args, "--merge-base="+ancestor)
	}
	out, err := b.output(ctx, append(args, ours, theirs)...)
	if err != nil && !noMatch(err) {
		return "", fmt.Errorf("merge Git trees: %w", err)
	}
	tree, records, ok := strings.Cut(out, "\x00")
	if !ok || !fullOID(tree) {
		return "", errMalformed
	}
	if err != nil {
		var files []string
		for p := range strings.SplitSeq(records, "\x00") {
			if p == "" {
				break
			}
			files = append(files, p)
		}
		return "", &ConflictError{Files: files}
	}
	return tree, nil
}

// CheckMerge previews the two visible snapshots without moving either ref.
func (s *Storage) CheckMerge(ctx context.Context, r delivery.Repository, baseRef, headRef string) (delivery.MergeCheckResult, error) {
	var result delivery.MergeCheckResult
	if baseRef == "" || headRef == "" {
		return result, ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	base, err := b.resolve(ctx, baseRef)
	if err != nil {
		return result, err
	}
	head, err := b.resolve(ctx, headRef)
	if err != nil {
		return result, err
	}
	return b.checkReview(ctx, base, head)
}

func (b browseRepo) checkReview(ctx context.Context, base, head string) (delivery.MergeCheckResult, error) {
	out := delivery.MergeCheckResult{BaseOID: base, HeadOID: head}
	var err error
	out.MergeBaseOID, err = b.mergeBase(ctx, base, head)
	if err != nil {
		return out, err
	}
	if _, out.RebaseBlocker, err = b.rebaseHistory(ctx, base, head); err != nil {
		return out, err
	}
	out.TreeOID, err = b.mergeTree(ctx, "", base, head)
	if conflict, ok := errors.AsType[*ConflictError](err); ok {
		out.ConflictFiles = conflict.Files
		return out, nil
	}
	out.Mergeable = err == nil
	return out, err
}

// Resolve the approved objects independently of moving branch names. Only the
// final ref transaction can establish that both branches still match them.
func (b browseRepo) reviewedCommit(ctx context.Context, expected string) (string, error) {
	if !fullOID(expected) {
		return "", ErrInvalidQuery
	}
	oid, err := b.resolve(ctx, expected)
	if errors.Is(err, ErrRefNotFound) || err == nil && !strings.EqualFold(oid, expected) {
		return "", ErrRefChanged
	}
	return oid, err
}

const maxRebaseCommits = 200

// Bound both execution and preflight to the same source-only history.
func (b browseRepo) rebaseHistory(ctx context.Context, base, head string) ([]string, string, error) {
	out, err := b.output(ctx, "rev-list", "--reverse", "--topo-order", "--parents",
		"--max-count="+strconv.Itoa(maxRebaseCommits+1), base+".."+head, "--")
	if err != nil {
		return nil, "", err
	}
	var commits []string
	for line := range strings.Lines(out) {
		fields := strings.Fields(line)
		if len(fields) == 0 || !fullOID(fields[0]) {
			return nil, "", errMalformed
		}
		if len(fields) > 2 {
			return nil, "REBASE_MERGE_COMMIT", nil
		}
		commits = append(commits, fields[0])
	}
	if len(commits) > maxRebaseCommits {
		return nil, "REBASE_LIMIT_EXCEEDED", nil
	}
	if len(commits) == 0 {
		return nil, "EMPTY_COMMIT", nil
	}
	return commits, "", nil
}

func (b browseRepo) rebase(ctx context.Context, base, head string, committer delivery.CommitIdentity) (string, []delivery.RebasedCommit, error) {
	commits, blocker, err := b.rebaseHistory(ctx, base, head)
	if err != nil {
		return "", nil, err
	}
	if blocker == "EMPTY_COMMIT" {
		return "", nil, ErrEmptyCommit
	}
	if blocker != "" {
		return "", nil, ErrInvalidQuery
	}
	tip := base
	mapping := make([]delivery.RebasedCommit, 0, len(commits))
	for _, oid := range commits {
		source, err := b.replaySource(ctx, oid, 0)
		if err != nil {
			return "", nil, err
		}
		tip, _, err = b.pick(ctx, tip, source, committer)
		if err != nil {
			return "", nil, err
		}
		mapping = append(mapping, delivery.RebasedCommit{OldOID: oid, NewOID: tip})
	}
	return tip, mapping, nil
}

func (b browseRepo) mergeCommit(ctx context.Context, base, head string, req delivery.MergeRequest) (string, error) {
	// Let Git compute a virtual ancestor for histories with multiple merge bases.
	tree, err := b.mergeTree(ctx, "", base, head)
	if err != nil {
		return "", err
	}
	if req.Strategy == delivery.MergeSquash {
		if err = b.requireChange(ctx, base, tree); err != nil {
			return "", err
		}
		return b.commitTree(ctx, tree, req.Message, req.Author, req.Committer, base)
	}
	return b.commitTree(ctx, tree, req.Message, req.Author, req.Committer, base, head)
}

// MergePullRequest publishes the candidate only while both reviewed tips are current.
func (s *Storage) MergePullRequest(ctx context.Context, r delivery.Repository, req delivery.MergeRequest, beforeUpdate func(context.Context, delivery.MergeResult) error) (delivery.MergeResult, error) {
	var result delivery.MergeResult
	if !delivery.ValidBranch(req.SourceBranch) || !delivery.ValidBranch(req.TargetBranch) ||
		req.SourceBranch == req.TargetBranch || !req.Committer.Valid() {
		return result, ErrInvalidQuery
	}
	switch req.Strategy {
	case delivery.MergeCommit, delivery.MergeSquash:
		if !req.Author.Valid() || !validMessage(req.Message) {
			return result, ErrInvalidQuery
		}
	case delivery.MergeRebase:
	default:
		return result, ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	base, err := b.reviewedCommit(ctx, req.ExpectedBaseOID)
	if err != nil {
		return result, err
	}
	head, err := b.reviewedCommit(ctx, req.ExpectedHeadOID)
	if err != nil {
		return result, err
	}
	if base == head {
		return result, ErrEmptyCommit
	}
	if _, err = b.mergeBase(ctx, base, head); err != nil {
		return result, err
	}
	result, err = b.mergeCandidate(ctx, base, head, req)
	if err != nil {
		return delivery.MergeResult{}, err
	}
	guard := refGuard{name: heads + req.SourceBranch, expected: head}
	return b.publishMerge(ctx, result, guard, beforeUpdate)
}

func (b browseRepo) mergeCandidate(ctx context.Context, base, head string, req delivery.MergeRequest) (delivery.MergeResult, error) {
	result := delivery.MergeResult{Strategy: req.Strategy, TargetBranch: req.TargetBranch, BaseOID: base, HeadOID: head}
	var err error
	if req.Strategy == delivery.MergeRebase {
		result.ResultOID, result.RebasedCommits, err = b.rebase(ctx, base, head, req.Committer)
	} else {
		result.ResultOID, err = b.mergeCommit(ctx, base, head, req)
	}
	return result, err
}

func (b browseRepo) publishMerge(ctx context.Context, result delivery.MergeResult, guard refGuard, beforeUpdate func(context.Context, delivery.MergeResult) error) (delivery.MergeResult, error) {
	// A disconnect after update-ref must be recoverable by exact object ID, including rebases.
	if beforeUpdate == nil {
		return delivery.MergeResult{}, ErrInvalidQuery
	}
	if err := beforeUpdate(ctx, result); err != nil {
		return delivery.MergeResult{}, err
	}
	change := delivery.Change{Ref: heads + result.TargetBranch, Old: result.BaseOID, New: result.ResultOID}
	if err := b.changeRef(ctx, change, guard); err != nil {
		return delivery.MergeResult{}, err
	}
	return result, nil
}

// RevertCommit records an inverse patch directly or on a new review branch.
func (s *Storage) RevertCommit(ctx context.Context, r delivery.Repository, req delivery.RevertRequest) (delivery.RevertResult, error) {
	var result delivery.RevertResult
	if req.CommitRef == "" || !validMessage(req.Message) || !req.Author.Valid() || !req.Committer.Valid() ||
		req.CreateBranch != "" && (!delivery.ValidBranch(req.CreateBranch) || req.CreateBranch == req.TargetBranch) {
		return result, ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	tip, err := b.branchTip(ctx, req.TargetBranch, req.ExpectedHeadOID)
	if err != nil {
		return result, err
	}
	oid, err := b.resolve(ctx, req.CommitRef)
	if err != nil {
		return result, err
	}
	source, err := b.replaySource(ctx, oid, req.MainlineParent)
	if err != nil {
		return result, err
	}
	// Reverse the diff by using the removed commit as the ancestor and its parent as theirs.
	tree, err := b.mergeTree(ctx, oid, tip, source.parent)
	if err != nil {
		return result, err
	}
	if err = b.requireChange(ctx, tip, tree); err != nil {
		return result, err
	}
	commit, err := b.commitTree(ctx, tree, req.Message, req.Author, req.Committer, tip)
	if err != nil {
		return result, err
	}
	branch := req.TargetBranch
	change := delivery.Change{Ref: heads + branch, Old: tip, New: commit}
	var guard refGuard
	if req.CreateBranch != "" {
		// A review branch must still be based on the target the user confirmed.
		guard = refGuard{name: change.Ref, expected: tip}
		branch = req.CreateBranch
		change.Ref, change.Old = heads+branch, ""
	}
	if err = b.changeRef(ctx, change, guard); err != nil {
		return result, err
	}
	return delivery.RevertResult{Branch: branch, RevertedOID: oid, NewCommitOID: commit, TreeOID: tree}, nil
}
