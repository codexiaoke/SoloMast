package gitexec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

// ErrForkDiverged protects unpublished work from a non-fast-forward sync.
var ErrForkDiverged = errors.New("fork has diverged")

func (b browseRepo) objectFormat(ctx context.Context) (string, error) {
	out, err := b.output(ctx, "rev-parse", "--show-object-format")
	if err != nil {
		return "", err
	}
	format := strings.TrimSpace(out)
	if format != "sha1" && format != "sha256" {
		return "", ErrInvalidQuery
	}
	return format, nil
}

func (s *Storage) initIsolated(ctx context.Context, dir, format, branch string) (browseRepo, error) {
	if err := os.Mkdir(dir, 0700); err != nil {
		return browseRepo{}, err
	}
	if err := s.command(ctx, "-c", "core.hooksPath=/dev/null", "init", "--bare", "--template=",
		"--object-format="+format, "--initial-branch="+branch, dir).Run(); err != nil {
		_ = os.RemoveAll(dir)
		return browseRepo{}, fmt.Errorf("initialize isolated repository: %w", err)
	}
	return browseRepo{s, dir}, nil
}

func (b browseRepo) fetchLocal(ctx context.Context, from browseRepo, specs ...string) error {
	// Fetch negotiates a pack even for local paths. A local clone can link objects
	// and implicit tag following can bring unrelated refs into a review.
	args := []string{"-c", "core.hooksPath=/dev/null", "-c", "fetch.fsckObjects=true", "fetch",
		"--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--no-auto-maintenance", "--", from.dir}
	if err := b.command(ctx, append(args, specs...)...).Run(); err != nil {
		return fmt.Errorf("fetch selected Git objects: %w", err)
	}
	return nil
}

// ForkRepository publishes only branch and tag history in an independent object store.
func (s *Storage) ForkRepository(ctx context.Context, opID string, upstream, fork delivery.Repository) error {
	if _, err := id.ParseWorkspace(fork.WorkspaceID); err != nil || upstream.ID == fork.ID ||
		!delivery.ValidBranch(fork.DefaultBranch) || fork.State != "provisioning" {
		return ErrInvalidQuery
	}
	src, err := s.browse(upstream)
	if err != nil {
		return err
	}
	dst, err := s.path(fork)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		// A crash after rename can leave a valid copy awaiting its publication receipt.
		return checkRepository(dst, fork)
	}
	dir, err := s.stagingPath(opID, true)
	if err != nil {
		return err
	}
	format, err := src.objectFormat(ctx)
	if err != nil {
		return err
	}
	stage, err := s.initIsolated(ctx, dir, format, fork.DefaultBranch)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err = stage.fetchLocal(ctx, src, "+refs/heads/*:refs/heads/*", "+refs/tags/*:refs/tags/*"); err != nil {
		return err
	}
	if err = stage.command(ctx, "fsck", "--full", "--strict").Run(); err != nil {
		return fmt.Errorf("verify fork: %w", err)
	}
	if err = os.WriteFile(filepath.Join(dir, "solomast-id"), []byte(identity(fork)), 0600); err != nil {
		return err
	}
	if err = s.copyForkLFS(ctx, upstream, fork, stage, "--all"); err != nil {
		return err
	}
	return os.Rename(dir, dst)
}

func (s *Storage) copyForkLFS(ctx context.Context, upstream, fork delivery.Repository, stage browseRepo, revs ...string) error {
	return s.copyRevisionLFS(ctx, stage, revs, []string{"lfs", fork.ID}, []string{"lfs", upstream.ID})
}

func (s *Storage) copyRevisionLFS(ctx context.Context, stage browseRepo, revs, dst []string, sources ...[]string) error {
	pointers, err := revisionLFS(ctx, stage, revs...)
	if err != nil || len(pointers) == 0 {
		return err
	}
	root, err := lfsDir(s.root, true, dst...)
	if err != nil {
		return err
	}
	for _, p := range pointers {
		dir, err := lfsDir(root, true, p.OID[:2], p.OID[2:4])
		if err != nil {
			return err
		}
		// A merge can mention assets unique to either parent. Never demand a second copy of a valid local object.
		path := filepath.Join(dir, p.OID)
		if _, err = lfsStat(path); err == nil {
			sum, e := checksumFile(ctx, path, "")
			if e != nil {
				return e
			}
			if sum.Size != p.Size {
				return delivery.ErrLFSSizeMismatch
			}
			if sum.SHA256 != p.OID {
				return delivery.ErrLFSDigestMismatch
			}
			continue
		}
		if !errors.Is(err, delivery.ErrLFSObjectNotFound) {
			return err
		}
		if err = s.copyMissingLFS(ctx, p, dir, sources); err != nil {
			return err
		}
	}
	return nil
}

func (s *Storage) copyMissingLFS(ctx context.Context, p delivery.LFSPointerRef, dir string, sources [][]string) error {
	for _, parts := range sources {
		root, err := lfsDir(s.root, false, parts...)
		if errors.Is(err, delivery.ErrLFSObjectNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		src, info, err := lfsObjectAt(root, p.OID)
		if errors.Is(err, delivery.ErrLFSObjectNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Size() != p.Size {
			return delivery.ErrLFSSizeMismatch
		}
		return copyLFS(ctx, src, dir, p.OID)
	}
	return &missingLFSError{p.OID}
}

func copyLFS(ctx context.Context, src, dir, oid string) error {
	tmp, err := os.MkdirTemp(dir, ".copy-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	file := filepath.Join(tmp, oid)
	sum, err := checksumFile(ctx, src, file)
	if err != nil {
		return err
	}
	if sum.SHA256 != oid {
		return delivery.ErrLFSDigestMismatch
	}
	return os.Rename(file, filepath.Join(dir, oid))
}

func (s *Storage) forkPair(ctx context.Context, a, b delivery.Repository) (browseRepo, browseRepo, string, error) {
	var left, right browseRepo
	if a.ID == b.ID {
		return left, right, "", ErrInvalidQuery
	}
	left, err := s.browse(a)
	if err != nil {
		return left, right, "", err
	}
	right, err = s.browse(b)
	if err != nil {
		return left, right, "", err
	}
	format, err := left.objectFormat(ctx)
	if err != nil {
		return left, right, "", err
	}
	other, err := right.objectFormat(ctx)
	if err == nil && format != other {
		err = ErrInvalidQuery
	}
	return left, right, format, err
}

// PreviewSyncFork compares tips without importing upstream objects into the fork.
func (s *Storage) PreviewSyncFork(ctx context.Context, upstream, fork delivery.Repository, branch string) (delivery.ForkSyncResult, error) {
	out := delivery.ForkSyncResult{Branch: branch}
	if !delivery.ValidBranch(branch) {
		return out, ErrInvalidQuery
	}
	src, dst, format, err := s.forkPair(ctx, upstream, fork)
	if err != nil {
		return out, err
	}
	out.UpstreamOID, err = src.resolve(ctx, heads+branch)
	if err != nil && !errors.Is(err, ErrRefNotFound) {
		return out, err
	}
	out.ForkOID, err = dst.resolve(ctx, heads+branch)
	if err != nil && !errors.Is(err, ErrRefNotFound) {
		return out, err
	}
	if out.UpstreamOID == "" || out.ForkOID == "" {
		out.Status = "branch_missing"
		return out, nil
	}
	if out.UpstreamOID == out.ForkOID {
		out.Status, out.MergeBaseOID = "up_to_date", out.ForkOID
		return out, nil
	}
	out.MergeBaseOID, err = s.forkMergeBase(ctx, src, dst, format, out)
	if err != nil && !errors.Is(err, ErrNoMergeBase) {
		return out, err
	}
	switch out.MergeBaseOID {
	case out.ForkOID:
		out.Status = "fast_forward"
	case out.UpstreamOID:
		out.Status = "up_to_date"
	default:
		out.Status = "diverged"
	}
	return out, nil
}

func (s *Storage) forkMergeBase(ctx context.Context, src, dst browseRepo, format string, tips delivery.ForkSyncResult) (string, error) {
	// Ordinary fast-forwards have both tips in one repository. Only unrelated
	// object stores need a disposable copy to calculate the common ancestor.
	for _, pair := range []struct {
		repo  browseRepo
		other string
	}{{src, tips.ForkOID}, {dst, tips.UpstreamOID}} {
		if _, err := pair.repo.reviewedCommit(ctx, pair.other); err == nil {
			return pair.repo.mergeBase(ctx, tips.UpstreamOID, tips.ForkOID)
		} else if !errors.Is(err, ErrRefChanged) {
			return "", err
		}
	}
	dir, err := s.stagingPath(id.NewOperation().String(), true)
	if err != nil {
		return "", err
	}
	preview, err := s.initIsolated(ctx, dir, format, tips.Branch)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err = preview.fetchLocal(ctx, src, tips.UpstreamOID); err != nil {
		return "", err
	}
	if err = preview.fetchLocal(ctx, dst, tips.ForkOID); err != nil {
		return "", err
	}
	return preview.mergeBase(ctx, tips.UpstreamOID, tips.ForkOID)
}

// SyncForkBranch permits creation and fast-forwards only, guarded by the caller's original tip.
func (s *Storage) SyncForkBranch(ctx context.Context, upstream, fork delivery.Repository, branch, expectedForkOID string, beforeUpdate func(context.Context) error) (delivery.ForkSyncResult, error) {
	out, err := s.PreviewSyncFork(ctx, upstream, fork, branch)
	if err != nil {
		return out, err
	}
	if out.ForkOID != expectedForkOID {
		return out, ErrRefChanged
	}
	if out.UpstreamOID == "" {
		return out, ErrRefNotFound
	}
	switch out.Status {
	case "diverged":
		return out, ErrForkDiverged
	case "up_to_date":
		out.ResultOID = out.ForkOID
		return out, nil
	}
	src, err := s.browse(upstream)
	if err != nil {
		return out, err
	}
	dst, err := s.browse(fork)
	if err != nil {
		return out, err
	}
	if err = dst.fetchLocal(ctx, src, out.UpstreamOID); err != nil {
		return out, err
	}
	if err = s.copyForkLFS(ctx, upstream, fork, dst, out.UpstreamOID, "--not", "--branches", "--tags"); err != nil {
		return out, err
	}
	if beforeUpdate == nil {
		return out, ErrInvalidQuery
	}
	if err = beforeUpdate(ctx); err != nil {
		return out, err
	}
	if err = dst.changeRef(ctx, delivery.Change{Ref: heads + branch, Old: out.ForkOID, New: out.UpstreamOID}, refGuard{}); err != nil {
		return out, err
	}
	out.ResultOID = out.UpstreamOID
	return out, nil
}

// A review has no clone path. Validate every directory component before using
// a server-generated ID, including when reopening a historical snapshot.
func (s *Storage) reviewRepo(ctx context.Context, target delivery.Repository, prID, format string) (browseRepo, error) {
	if !id.ValidPullRequest(prID) || !id.ValidRepository(target.ID) {
		return browseRepo{}, ErrInvalidQuery
	}
	if err := s.check(); err != nil {
		return browseRepo{}, err
	}
	dir := s.root
	for _, part := range []string{"reviews", target.ID} {
		dir = filepath.Join(dir, part)
		if format != "" {
			if err := ensureDir(dir); err != nil {
				return browseRepo{}, err
			}
		} else if err := checkDir(dir, true); err != nil {
			return browseRepo{}, err
		}
	}
	dir = filepath.Join(dir, prID+".git")
	if err := checkDir(dir, true); errors.Is(err, os.ErrNotExist) && format != "" {
		b, err := s.initIsolated(ctx, dir, format, "main")
		if err != nil {
			return b, err
		}
		if err = os.WriteFile(filepath.Join(dir, "solomast-id"), []byte(identity(target)), 0600); err != nil {
			_ = os.RemoveAll(dir)
		}
		return b, err
	} else if err != nil {
		return browseRepo{}, err
	}
	if err := checkRepository(dir, target); err != nil {
		return browseRepo{}, err
	}
	b := browseRepo{s, dir}
	if format != "" {
		actual, err := b.objectFormat(ctx)
		if err != nil {
			return b, err
		}
		if actual != format {
			return b, ErrInvalidQuery
		}
	}
	return b, nil
}

func revisionPrefix(base, head string) string {
	return "refs/review/revisions/" + base + "/" + head + "/"
}

func (b browseRepo) matchesReview(ctx context.Context, prefix, base, head string) (bool, error) {
	if !validOID(base) || !validOID(head) {
		return false, ErrInvalidQuery
	}
	out, err := b.output(ctx, "rev-parse", "--verify", "--quiet", prefix+"base")
	if noMatch(err) {
		return false, nil
	}
	if err != nil || strings.TrimSpace(out) != base {
		return false, err
	}
	out, err = b.output(ctx, "rev-parse", "--verify", "--quiet", prefix+"head")
	if noMatch(err) {
		return false, nil
	}
	return strings.TrimSpace(out) == head, err
}

// SyncCrossRepoPRSnapshot pins only the selected branch tips. Revision refs retain
// published history even after a force update or source branch deletion.
func (s *Storage) SyncCrossRepoPRSnapshot(ctx context.Context, target, source delivery.Repository, prID, targetBranch, sourceBranch string) (delivery.MergeCheckResult, error) {
	var out delivery.MergeCheckResult
	if !delivery.ValidBranch(targetBranch) || !delivery.ValidBranch(sourceBranch) {
		return out, ErrInvalidQuery
	}
	dst, src, format, err := s.forkPair(ctx, target, source)
	if err != nil {
		return out, err
	}
	base, err := dst.resolve(ctx, heads+targetBranch)
	if errors.Is(err, ErrRefNotFound) {
		return out, ErrRefChanged
	}
	if err != nil {
		return out, err
	}
	head, err := src.resolve(ctx, heads+sourceBranch)
	if err != nil {
		return out, err
	}
	review, err := s.reviewRepo(ctx, target, prID, format)
	if err != nil {
		return out, err
	}
	current, err := review.matchesReview(ctx, "refs/review/", base, head)
	if err != nil {
		return out, err
	}
	if !current {
		if err = review.fetchLocal(ctx, dst, base); err != nil {
			return out, err
		}
		if err = review.fetchLocal(ctx, src, head); err != nil {
			return out, err
		}
	}
	out, err = review.checkReview(ctx, base, head)
	if err != nil {
		return out, err
	}
	// Review assets must survive source GC without entering the target's ordinary download namespace.
	if err = s.copyRevisionLFS(ctx, review, []string{base, head}, []string{"reviews", target.ID, "lfs"},
		[]string{"lfs", target.ID}, []string{"lfs", source.ID}); err != nil {
		return out, err
	}
	if current {
		return out, nil
	}
	// Both live pins and their historical pair must advance together.
	var tx strings.Builder
	for _, prefix := range []string{"refs/review/", revisionPrefix(base, head)} {
		fmt.Fprintf(&tx, "update %sbase %s\nupdate %shead %s\n", prefix, base, prefix, head)
	}
	_, err = review.write(ctx, strings.NewReader(tx.String()), nil, "update-ref", "--stdin", "--no-deref")
	return out, err
}

func (s *Storage) pinnedReview(ctx context.Context, target delivery.Repository, prID, base, head string, historical bool) (browseRepo, error) {
	review, err := s.reviewRepo(ctx, target, prID, "")
	if err != nil {
		return review, err
	}
	prefix := "refs/review/"
	if historical {
		prefix = revisionPrefix(base, head)
	}
	ok, err := review.matchesReview(ctx, prefix, base, head)
	if err == nil && !ok {
		err = ErrRefChanged
	}
	return review, err
}

// CompareCrossRepoPRSnapshot accepts only exact recorded pairs, never arbitrary OIDs.
func (s *Storage) CompareCrossRepoPRSnapshot(ctx context.Context, target delivery.Repository, prID string, opts delivery.CompareOptions) (delivery.CompareResult, error) {
	var out delivery.CompareResult
	if opts.Path != "" && !validPath(opts.Path) {
		return out, ErrInvalidQuery
	}
	review, err := s.pinnedReview(ctx, target, prID, opts.Base, opts.Head, true)
	if err != nil {
		return out, err
	}
	ancestor, err := review.mergeBase(ctx, opts.Base, opts.Head)
	if err != nil {
		return out, err
	}
	out, err = review.diff(ctx, ancestor, opts.Head, opts.Path)
	out.BaseOID, out.HeadOID, out.MergeBaseOID, out.ThreeDot = opts.Base, opts.Head, ancestor, true
	return out, err
}

// CheckCrossRepoMerge keeps preflight objects outside the cloneable repository.
func (s *Storage) CheckCrossRepoMerge(ctx context.Context, target delivery.Repository, prID, base, head string) (delivery.MergeCheckResult, error) {
	review, err := s.pinnedReview(ctx, target, prID, base, head, false)
	if err != nil {
		return delivery.MergeCheckResult{}, err
	}
	return review.checkReview(ctx, base, head)
}

// MergeCrossRepoPR runs under both host leases. Only the target receives the reviewed objects and ref change.
func (s *Storage) MergeCrossRepoPR(ctx context.Context, target, source delivery.Repository, prID string, req delivery.MergeRequest, beforeUpdate func(context.Context, delivery.MergeResult) error) (delivery.MergeResult, error) {
	var result delivery.MergeResult
	if !req.Committer.Valid() {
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
	dst, src, _, err := s.forkPair(ctx, target, source)
	if err != nil {
		return result, err
	}
	base, err := dst.branchTip(ctx, req.TargetBranch, req.ExpectedBaseOID)
	if err != nil {
		return result, err
	}
	head := req.ExpectedHeadOID
	if !delivery.ValidBranch(req.SourceBranch) || !fullOID(head) {
		return result, ErrInvalidQuery
	}
	// A deleted contribution remains pinned, but a moved branch invalidates the review.
	checkHead := func() error {
		live, e := src.resolve(ctx, heads+req.SourceBranch)
		if errors.Is(e, ErrRefNotFound) {
			return nil
		}
		if e != nil {
			return e
		}
		if live != head {
			return ErrRefChanged
		}
		return nil
	}
	if err = checkHead(); err != nil {
		return result, err
	}
	if base == head {
		return result, ErrEmptyCommit
	}
	review, err := s.pinnedReview(ctx, target, prID, base, head, false)
	if err != nil {
		return result, err
	}
	if err = dst.fetchLocal(ctx, review, head); err != nil {
		return result, err
	}
	result, err = dst.mergeCandidate(ctx, base, head, req)
	if err != nil {
		return delivery.MergeResult{}, err
	}
	if err = s.copyRevisionLFS(ctx, dst, []string{result.ResultOID, "--not", "--branches", "--tags"},
		[]string{"lfs", target.ID}, []string{"reviews", target.ID, "lfs"}, []string{"lfs", source.ID}); err != nil {
		return delivery.MergeResult{}, err
	}
	if err = checkHead(); err != nil {
		return delivery.MergeResult{}, err
	}
	return dst.publishMerge(ctx, result, refGuard{}, beforeUpdate)
}
