package delivery

import "context"

// WriteHosting binds reviewed inputs to the same atomic operations on local and remote storage.
type WriteHosting interface {
	CreateBranch(ctx context.Context, repo Repository, name, startRef string) error
	DeleteBranch(ctx context.Context, repo Repository, name, expectedOID string) error
	CreateTag(context.Context, Repository, TagMutation) error
	DeleteTag(ctx context.Context, repo Repository, name, expectedOID string) error
	ApplyWebCommit(context.Context, Repository, WebCommitRequest) (WebCommitResult, error)
	CherryPick(context.Context, Repository, CherryPickRequest) (CherryPickResult, error)
	CheckMerge(ctx context.Context, repo Repository, baseRef, headRef string) (MergeCheckResult, error)
	MergePullRequest(context.Context, Repository, MergeRequest) (MergeResult, error)
	RevertCommit(context.Context, Repository, RevertRequest) (RevertResult, error)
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
