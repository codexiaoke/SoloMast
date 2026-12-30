package delivery

import (
	"context"

	"solomast/internal/platform/id"
)

// WriteHosting carries the authenticated panel principal separately from Git authorship.
type WriteHosting interface {
	CreateBranch(ctx context.Context, repo Repository, actor id.UserID, name, startRef string) error
	DeleteBranch(ctx context.Context, repo Repository, actor id.UserID, name, expectedOID string) error
	CreateTag(context.Context, Repository, id.UserID, TagMutation) error
	DeleteTag(ctx context.Context, repo Repository, actor id.UserID, name, expectedOID string) error
	ApplyWebCommit(context.Context, Repository, id.UserID, WebCommitRequest) (WebCommitResult, error)
	CherryPick(context.Context, Repository, id.UserID, CherryPickRequest) (CherryPickResult, error)
	MergeReceiptRefs(context.Context, Repository) ([]Ref, error)
	CheckMerge(ctx context.Context, repo Repository, baseRef, headRef string) (MergeCheckResult, error)
	MergePullRequest(context.Context, Repository, id.UserID, MergeRequest) (MergeResult, error)
	RevertCommit(context.Context, Repository, id.UserID, RevertRequest) (RevertResult, error)
}

// MergeConflictError keeps repository paths separate from the safe control error.
type MergeConflictError struct {
	Files []string
	Cause error
}

// Error keeps repository content out of diagnostics.
func (*MergeConflictError) Error() string { return "merge conflict" }

// Unwrap preserves the hosting adapter's status and error code.
func (e *MergeConflictError) Unwrap() error { return e.Cause }
