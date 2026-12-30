package gitlocal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

// ActorHeader identifies the authenticated user on the private control socket only.
const ActorHeader = "X-SoloMast-Actor"

var _ delivery.WriteHosting = (*Client)(nil)

// MergeCheckRequest identifies the two snapshots without authorizing a ref change.
type MergeCheckRequest struct {
	BaseRef string `json:"baseRef"`
	HeadRef string `json:"headRef"`
}

// MergeCheckResponse preserves non-UTF-8 Git paths alongside the regular JSON preview.
type MergeCheckResponse struct {
	delivery.MergeCheckResult
	RawConflictFiles []byte `json:"rawConflictFiles,omitempty"`
}

// WriteFailure extends the existing control envelope for recoverable merge conflicts.
type WriteFailure struct {
	Error
	ConflictFiles    []string `json:"conflictFiles,omitempty"`
	RawConflictFiles []byte   `json:"rawConflictFiles,omitempty"`
}

func conflictPaths(paths []string, raw []byte) []string {
	if len(raw) != 0 {
		return strings.Split(string(raw), "\x00")
	}
	return paths
}

// CreateBranch creates an exclusive ref at the selected revision.
func (c *Client) CreateBranch(ctx context.Context, r delivery.Repository, actor id.UserID, name, startRef string) error {
	return c.writeRef(ctx, r, actor, "branches", delivery.BranchMutation{Name: name, StartRef: startRef})
}

// DeleteBranch requires the tip the caller confirmed.
func (c *Client) DeleteBranch(ctx context.Context, r delivery.Repository, actor id.UserID, name, expectedOID string) error {
	return c.writeRef(ctx, r, actor, "branches/delete", delivery.BranchMutation{Name: name, ExpectedOID: expectedOID})
}

// CreateTag preserves annotation and tagger metadata.
func (c *Client) CreateTag(ctx context.Context, r delivery.Repository, actor id.UserID, m delivery.TagMutation) error {
	return c.writeRef(ctx, r, actor, "tags", m)
}

// DeleteTag pins the original tag object, including for annotated tags.
func (c *Client) DeleteTag(ctx context.Context, r delivery.Repository, actor id.UserID, name, expectedOID string) error {
	return c.writeRef(ctx, r, actor, "tags/delete", delivery.TagMutation{Name: name, ExpectedOID: expectedOID})
}

// ApplyWebCommit publishes the entire file batch against the expected head.
func (c *Client) ApplyWebCommit(ctx context.Context, r delivery.Repository, actor id.UserID, in delivery.WebCommitRequest) (delivery.WebCommitResult, error) {
	return writeResult[delivery.WebCommitResult](ctx, c, r, actor, "web-commit", in)
}

// CherryPick preserves the source commit and any conflicting paths.
func (c *Client) CherryPick(ctx context.Context, r delivery.Repository, actor id.UserID, in delivery.CherryPickRequest) (delivery.CherryPickResult, error) {
	return writeResult[delivery.CherryPickResult](ctx, c, r, actor, "cherry-pick", in)
}

// CheckMerge returns conflicts as preview data without changing refs.
func (c *Client) CheckMerge(ctx context.Context, r delivery.Repository, baseRef, headRef string) (delivery.MergeCheckResult, error) {
	preview, err := writeResult[MergeCheckResponse](ctx, c, r, "", "merge-check", MergeCheckRequest{BaseRef: baseRef, HeadRef: headRef})
	preview.ConflictFiles = conflictPaths(preview.ConflictFiles, preview.RawConflictFiles)
	return preview.MergeCheckResult, err
}

// MergePullRequest submits both approved tips for atomic verification.
func (c *Client) MergePullRequest(ctx context.Context, r delivery.Repository, actor id.UserID, in delivery.MergeRequest) (delivery.MergeResult, error) {
	return writeResult[delivery.MergeResult](ctx, c, r, actor, "merge", in)
}

// RevertCommit applies an inverse change without resetting the target branch.
func (c *Client) RevertCommit(ctx context.Context, r delivery.Repository, actor id.UserID, in delivery.RevertRequest) (delivery.RevertResult, error) {
	return writeResult[delivery.RevertResult](ctx, c, r, actor, "revert", in)
}

func (c *Client) writeRef(ctx context.Context, r delivery.Repository, actor id.UserID, op string, input any) error {
	ok, err := writeResult[bool](ctx, c, r, actor, op, input)
	if err == nil && !ok {
		return errors.New("repository write rejected")
	}
	return err
}

func writeResult[T any](ctx context.Context, c *Client, r delivery.Repository, actor id.UserID, op string, input any) (T, error) {
	var zero T
	payload, err := json.Marshal(input)
	if err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	// openStream consumes non-200 bodies before callers can recover conflict paths.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://git-local"+browsePath(r, op, nil), bytes.NewReader(payload))
	if err != nil {
		return zero, err
	}
	req.Header.Set("Content-Type", "application/json")
	if actor != "" {
		req.Header.Set(ActorHeader, actor.String())
	}
	res, err := c.client.Do(req)
	if err != nil {
		return zero, err
	}
	defer func() { _ = res.Body.Close() }()
	// JSON escaping can expand the 4 MiB native path list by up to six times.
	data, err := io.ReadAll(http.MaxBytesReader(nil, res.Body, 32<<20))
	if res.StatusCode != http.StatusOK {
		var failure WriteFailure
		if err != nil || json.Unmarshal(data, &failure) != nil || failure.Code == "" {
			return zero, &Error{StatusCode: res.StatusCode, Code: "GIT_CONTROL_ERROR", Message: http.StatusText(res.StatusCode)}
		}
		failure.StatusCode = res.StatusCode
		if res.StatusCode == http.StatusConflict && failure.Code == "MERGE_CONFLICT" {
			return zero, &delivery.MergeConflictError{Files: conflictPaths(failure.ConflictFiles, failure.RawConflictFiles), Cause: &failure.Error}
		}
		return zero, &failure.Error
	}
	if err != nil {
		return zero, err
	}
	var result *T
	if err = json.Unmarshal(data, &result); err != nil {
		return zero, err
	}
	if result == nil {
		return zero, errors.New("missing Git write result")
	}
	return *result, nil
}
