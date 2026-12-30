package delivery

import (
	"cmp"
	"context"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// ForkHosting carries source identities separately from the destination workspace.
type ForkHosting interface {
	ForkRepository(ctx context.Context, operation string, upstream, fork Repository) error
	PreviewSyncFork(ctx context.Context, fork Repository, branch, actor string) (ForkSyncResult, error)
	SyncForkBranch(ctx context.Context, fork Repository, branch, expected, actor string) (ForkSyncResult, error)
	SyncCrossRepoPRSnapshot(context.Context, Repository, PullRequest) (MergeCheckResult, error)
	CompareCrossRepoPRSnapshot(context.Context, Repository, string, CompareOptions) (CompareResult, error)
	CheckCrossRepoMerge(ctx context.Context, target Repository, pr, base, head string) (MergeCheckResult, error)
	MergeCrossRepoPR(ctx context.Context, target Repository, pull PullRequest, actor string, req MergeRequest) (MergeResult, error)
}

// ForkOptions describes a new private copy in a writable workspace.
type ForkOptions struct {
	Name, Description, TargetWorkspaceID string
}

// ForkSyncResult preserves the previewed tips alongside the actual result.
type ForkSyncResult struct {
	Branch       string `json:"branch"`
	Status       string `json:"status"`
	ForkOID      string `json:"forkOid"`
	UpstreamOID  string `json:"upstreamOid"`
	MergeBaseOID string `json:"mergeBaseOid"`
	ResultOID    string `json:"resultOid,omitempty"`
}

// ForkOf checks both sides of the immutable parent reference.
func (r Repository) ForkOf(parent Repository) bool {
	return r.ForkParentWorkspaceID != nil && r.ForkParentRepositoryID != nil &&
		*r.ForkParentWorkspaceID == parent.WorkspaceID && *r.ForkParentRepositoryID == parent.ID
}

// A public upstream is readable without membership. This exception must not grant any write action.
func (s *Service) contributionRepo(ctx context.Context, a Scope, repo string) (Repository, error) {
	if a.User == "" || !id.ValidRepository(repo) {
		return Repository{}, Missing()
	}
	r, err := s.store.ByID(ctx, a.Workspace.String(), repo)
	if err != nil {
		return Repository{}, err
	}
	if r.Visibility == "public" {
		return r, r.ready()
	}
	return s.browseRepo(ctx, a, repo)
}

// CheckForkPermission keeps private upstream opt-in independent of read access.
func (r Repository) CheckForkPermission() error {
	if r.Visibility != "public" && !r.AllowPrivateFork {
		return apperr.Forbidden("FORK_NOT_ALLOWED", "Private forks are disabled for this repository.")
	}
	return nil
}

// ForkRepository resumes only the original owner's matching reservation after interrupted Git I/O.
func (s *Service) ForkRepository(ctx context.Context, a Scope, repo string, in ForkOptions) (Repository, error) {
	ws, err := id.ParseWorkspace(cmp.Or(in.TargetWorkspaceID, a.Workspace.String()))
	if err != nil || !ValidName(in.Name) || !validDescription(in.Description) {
		return Repository{}, apperr.InvalidArgument("INVALID_REPOSITORY", "Specify a valid fork name, description and workspace.")
	}
	if err = s.access.CanWriteWorkspace(ctx, a.User, ws); err != nil {
		return Repository{}, err
	}
	parent, err := s.contributionRepo(ctx, a, repo)
	if err != nil {
		return Repository{}, err
	}
	if err = parent.CheckForkPermission(); err != nil {
		return Repository{}, err
	}
	fork, err := s.store.Reserve(ctx, Repository{
		ID: id.NewRepository(), WorkspaceID: ws.String(), OwnerID: a.User.String(), Name: in.Name,
		Description: in.Description, DefaultBranch: parent.DefaultBranch, Visibility: "private",
		ForkParentWorkspaceID: &parent.WorkspaceID, ForkParentRepositoryID: &parent.ID,
		ForkPrivateUpstream: parent.Visibility != "public",
	})
	if err != nil {
		return Repository{}, err
	}
	if !fork.ForkOf(parent) || fork.OwnerID != a.User.String() || fork.DeletedAt != nil || fork.Description != in.Description {
		return Repository{}, NameTaken()
	}
	if fork.State != "ready" {
		if !fork.ForkPrivateUpstream && parent.Visibility != "public" {
			return Repository{}, NameTaken()
		}
		if err = s.host.ForkRepository(ctx, id.NewOperation().String(), parent, fork); err != nil {
			return Repository{}, hostError(err)
		}
		// Copying history may outlive a grant. Recheck both workspaces before making the clone path live.
		if err = s.access.CanWriteWorkspace(ctx, a.User, ws); err != nil {
			return Repository{}, err
		}
		if parent, err = s.contributionRepo(ctx, a, repo); err != nil {
			return Repository{}, err
		}
		if err = parent.CheckForkPermission(); err != nil {
			return Repository{}, err
		}
		if err = s.store.Publish(ctx, fork, a.User.String()); err != nil {
			return Repository{}, err
		}
	}
	a.Workspace = ws
	return s.browseRepo(ctx, a, fork.ID)
}

// ListForks returns direct children visible to this principal across workspaces.
func (s *Service) ListForks(ctx context.Context, a Scope, repo string, limit, offset int32) ([]Repository, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 1000000 {
		return nil, apperr.InvalidArgument("INVALID_PAGE", "Invalid fork pagination.")
	}
	parent, err := s.contributionRepo(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	return s.store.ListForks(ctx, parent, a.User.String(), limit, offset)
}

func (s *Service) syncParent(ctx context.Context, a Scope, fork Repository) error {
	if fork.ForkParentWorkspaceID == nil || fork.ForkParentRepositoryID == nil {
		return apperr.Conflict("NOT_A_FORK", "Repository has no upstream.")
	}
	a.Workspace = id.WorkspaceID(*fork.ForkParentWorkspaceID)
	parent, err := s.contributionRepo(ctx, a, *fork.ForkParentRepositoryID)
	if err != nil {
		return err
	}
	// A public fork must never inherit new private data after a visibility change.
	if parent.Visibility != "public" && !fork.ForkPrivateUpstream {
		return forbidden()
	}
	return nil
}

// PreviewSyncFork compares both live branches without changing the fork.
func (s *Service) PreviewSyncFork(ctx context.Context, a Scope, repo, branch string) (ForkSyncResult, error) {
	if !ValidBranch(branch) {
		return ForkSyncResult{}, apperr.InvalidArgument("INVALID_BRANCH", "Specify a valid branch.")
	}
	fork, err := s.browseRepo(ctx, a, repo)
	if err == nil {
		err = s.syncParent(ctx, a, fork)
	}
	if err != nil {
		return ForkSyncResult{}, err
	}
	result, err := s.host.PreviewSyncFork(ctx, fork, branch, a.User.String())
	return result, hostError(err)
}

// SyncForkBranch applies normal write protection and audits the expected and resulting tips.
func (s *Service) SyncForkBranch(ctx context.Context, a Scope, repo, branch, expected string) (ForkSyncResult, error) {
	var result ForkSyncResult
	if expected != "" && !pullOID.MatchString(expected) {
		return result, apperr.InvalidArgument("INVALID_GIT_REQUEST", "Specify the full fork tip or an empty value to create a branch.")
	}
	err := s.write(ctx, a, repo, "git.fork.sync", refWrite{name: branch}, func(fork Repository, details map[string]any) error {
		if err := s.syncParent(ctx, a, fork); err != nil {
			return err
		}
		var err error
		result, err = s.host.SyncForkBranch(ctx, fork, branch, expected, a.User.String())
		details["expectedForkOid"], details["resultOid"] = expected, result.ResultOID
		return err
	})
	return result, err
}

func (p PullRequest) crossRepo(target Repository) bool {
	return p.SourceRepositoryID != "" && p.SourceRepositoryID != target.ID
}

// ContributionAction distinguishes publishing private history from an internal contribution.
func ContributionAction(source, target Repository) RepositoryAction {
	if source.Visibility == "public" {
		return ActionRead
	}
	if target.Visibility == "public" {
		return ActionPublish
	}
	return ActionWrite
}

func (s *Service) crossRevision(ctx context.Context, target Repository, p PullRequest) (PullRevision, error) {
	if target.Visibility == "public" && !p.ConfirmPublicContribution {
		return PullRevision{}, apperr.InvalidArgument("CONFIRM_PUBLIC_CONTRIBUTION", "Confirm publication of this branch contribution, refreshed revisions and discussion.")
	}
	// The maintainer need not have access to the private fork. Only the author's
	// continuing permission can authorize publication of newer source commits.
	author := Scope{User: id.UserID(p.AuthorID), Workspace: id.WorkspaceID(p.SourceWorkspaceID)}
	source, err := s.contributionRepo(ctx, author, p.SourceRepositoryID)
	if err != nil {
		return PullRevision{}, err
	}
	if !source.ForkOf(target) {
		return PullRevision{}, invalidPull()
	}
	if action := ContributionAction(source, target); action != ActionRead {
		// Bind the checked registration to the snapshot for the post-Git transaction.
		source, err = s.authorizeRepo(ctx, author, source.ID, action)
		if err != nil {
			return PullRevision{}, err
		}
	}
	check, err := s.host.SyncCrossRepoPRSnapshot(ctx, target, p)
	if err != nil {
		return PullRevision{}, hostError(err)
	}
	return PullRevision{SourceSnapshot: &source, ID: id.NewPullRevision(), RevisionNumber: p.CurrentRevision.RevisionNumber + 1, HeadOID: check.HeadOID, BaseOID: check.BaseOID, MergeBaseOID: check.MergeBaseOID}, nil
}
