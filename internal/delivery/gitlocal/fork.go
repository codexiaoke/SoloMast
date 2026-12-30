package gitlocal

import (
	"context"
	"net/http"
	"net/url"

	"solomast/internal/delivery"
)

var _ delivery.ForkHosting = (*Client)(nil)

// ForkRequest identifies both resources before the host takes either lease.
type ForkRequest struct {
	PeerWorkspaceID  string `json:"peerWorkspaceId"`
	PeerRepositoryID string `json:"peerRepositoryId"`
	ActorID          string `json:"actorId"`
	OperationID      string `json:"operationId,omitempty"`
	Branch           string `json:"branch,omitempty"`
	ExpectedForkOID  string `json:"expectedForkOid,omitempty"`
}

// CrossPRRequest distinguishes the contributor authorizing the source from the merge actor.
type CrossPRRequest struct {
	SourceWorkspaceID         string                 `json:"sourceWorkspaceId"`
	SourceRepositoryID        string                 `json:"sourceRepositoryId"`
	AuthorID                  string                 `json:"authorId"`
	ConfirmPublicContribution bool                   `json:"confirmPublicContribution"`
	ReviewedHead              string                 `json:"reviewedHead,omitempty"`
	ReviewedBase              string                 `json:"reviewedBase,omitempty"`
	SourceBranch              string                 `json:"sourceBranch"`
	TargetBranch              string                 `json:"targetBranch"`
	ActorID                   string                 `json:"actorId,omitempty"`
	Merge                     *delivery.MergeRequest `json:"merge,omitempty"`
}

func crossPR(p delivery.PullRequest) CrossPRRequest {
	return CrossPRRequest{SourceWorkspaceID: p.SourceWorkspaceID, SourceRepositoryID: p.SourceRepositoryID,
		ReviewedHead: p.CurrentRevision.HeadOID, ReviewedBase: p.CurrentRevision.BaseOID, AuthorID: p.AuthorID, ConfirmPublicContribution: p.ConfirmPublicContribution, SourceBranch: p.SourceBranch, TargetBranch: p.TargetBranch}
}

// ForkRepository sends identities only. Storage paths never cross the socket.
func (c *Client) ForkRepository(ctx context.Context, operation string, upstream, fork delivery.Repository) error {
	return c.write(ctx, upstream, "forks/create", ForkRequest{OperationID: operation, ActorID: fork.OwnerID,
		PeerWorkspaceID: fork.WorkspaceID, PeerRepositoryID: fork.ID})
}

func forkRequest(fork delivery.Repository, branch, actor string) ForkRequest {
	req := ForkRequest{Branch: branch, ActorID: actor}
	if fork.ForkParentWorkspaceID != nil && fork.ForkParentRepositoryID != nil {
		req.PeerWorkspaceID, req.PeerRepositoryID = *fork.ForkParentWorkspaceID, *fork.ForkParentRepositoryID
	}
	return req
}

// PreviewSyncFork observes both live tips without publishing any refs.
func (c *Client) PreviewSyncFork(ctx context.Context, fork delivery.Repository, branch, actor string) (delivery.ForkSyncResult, error) {
	return writeResult[delivery.ForkSyncResult](ctx, c, fork, "", "forks/sync-preview", forkRequest(fork, branch, actor))
}

// SyncForkBranch binds execution to the previewed fork tip.
func (c *Client) SyncForkBranch(ctx context.Context, fork delivery.Repository, branch, expected, actor string) (delivery.ForkSyncResult, error) {
	req := forkRequest(fork, branch, actor)
	req.ExpectedForkOID = expected
	return writeResult[delivery.ForkSyncResult](ctx, c, fork, "", "forks/sync", req)
}

func crossPath(pr, op string) string { return "cross-prs/" + url.PathEscape(pr) + "/" + op }

// SyncCrossRepoPRSnapshot refreshes a contribution under the author's current permissions.
func (c *Client) SyncCrossRepoPRSnapshot(ctx context.Context, target delivery.Repository, p delivery.PullRequest) (delivery.MergeCheckResult, error) {
	v, err := writeResult[MergeCheckResponse](ctx, c, target, "", crossPath(p.ID, "snapshot"), crossPR(p))
	v.ConflictFiles = conflictPaths(v.ConflictFiles, v.RawConflictFiles)
	return v.MergeCheckResult, err
}

// CompareCrossRepoPRSnapshot reads the exact recorded version without touching the source.
func (c *Client) CompareCrossRepoPRSnapshot(ctx context.Context, target delivery.Repository, pr string, opts delivery.CompareOptions) (delivery.CompareResult, error) {
	var result delivery.CompareResult
	q := url.Values{"base": {opts.Base}, "head": {opts.Head}, "path": {opts.Path}}
	err := c.call(ctx, http.MethodGet, browsePath(target, crossPath(pr, "diff"), q), &result)
	return result, err
}

// CheckCrossRepoMerge preserves raw Git paths returned by preflight.
func (c *Client) CheckCrossRepoMerge(ctx context.Context, target delivery.Repository, pr, base, head string) (delivery.MergeCheckResult, error) {
	v, err := writeResult[MergeCheckResponse](ctx, c, target, "", crossPath(pr, "merge-check"), MergeCheckRequest{BaseRef: base, HeadRef: head})
	v.ConflictFiles = conflictPaths(v.ConflictFiles, v.RawConflictFiles)
	return v.MergeCheckResult, err
}

// MergeCrossRepoPR submits both expected tips and the separately authorized operator.
func (c *Client) MergeCrossRepoPR(ctx context.Context, target delivery.Repository, p delivery.PullRequest, actor string, req delivery.MergeRequest) (delivery.MergeResult, error) {
	in := crossPR(p)
	in.ActorID, in.Merge = actor, &req
	return writeResult[delivery.MergeResult](ctx, c, target, "", crossPath(p.ID, "merge"), in)
}
