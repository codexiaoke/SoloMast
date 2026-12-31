package gitlocal

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"solomast/internal/delivery"
)

var _ delivery.BrowseHosting = (*Client)(nil)

func browsePath(r delivery.Repository, op string, q url.Values) string {
	p := "/v1/repos/" + url.PathEscape(r.WorkspaceID) + "/" + url.PathEscape(r.ID) + "/" + op
	if len(q) > 0 {
		p += "?" + q.Encode()
	}
	return p
}

// Branches returns live tips with their default-branch divergence.
func (c *Client) Branches(ctx context.Context, r delivery.Repository) ([]delivery.BranchInfo, error) {
	var result []delivery.BranchInfo
	err := c.call(ctx, http.MethodGet, browsePath(r, "branches", nil), &result)
	return result, err
}

// Tags preserves annotated tag identities over the control channel.
func (c *Client) Tags(ctx context.Context, r delivery.Repository) ([]delivery.TagInfo, error) {
	var result []delivery.TagInfo
	err := c.call(ctx, http.MethodGet, browsePath(r, "tags", nil), &result)
	return result, err
}

// Tree requests direct children of one directory.
func (c *Client) Tree(ctx context.Context, r delivery.Repository, ref, subPath string) (delivery.TreeListing, error) {
	var result delivery.TreeListing
	q := url.Values{"ref": {ref}, "path": {subPath}}
	err := c.call(ctx, http.MethodGet, browsePath(r, "tree", q), &result)
	return result, err
}

// Blob requests a bounded preview with binary metadata.
func (c *Client) Blob(ctx context.Context, r delivery.Repository, ref, filePath string, maxBytes int64) (delivery.BlobContent, error) {
	var result delivery.BlobContent
	q := url.Values{"ref": {ref}, "path": {filePath}}
	if maxBytes != 0 {
		q.Set("maxBytes", strconv.FormatInt(maxBytes, 10))
	}
	err := c.call(ctx, http.MethodGet, browsePath(r, "blob", q), &result)
	return result, err
}

// Commits forwards the opaque cursor without resolving the branch again.
func (c *Client) Commits(ctx context.Context, r delivery.Repository, ref string, opts delivery.CommitLogOptions) (delivery.CommitPage, error) {
	var result delivery.CommitPage
	q := url.Values{"ref": {ref}, "path": {opts.Path}, "author": {opts.Author}, "cursor": {opts.Cursor}}
	if opts.Limit != 0 {
		q.Set("limit", strconv.Itoa(opts.Limit))
	}
	err := c.call(ctx, http.MethodGet, browsePath(r, "commits", q), &result)
	return result, err
}

// CommitDetail requests a commit and its bounded first-parent patch together.
func (c *Client) CommitDetail(ctx context.Context, r delivery.Repository, ref string) (delivery.CommitDetail, error) {
	var result delivery.CommitDetail
	err := c.call(ctx, http.MethodGet, browsePath(r, "commit", url.Values{"ref": {ref}}), &result)
	return result, err
}

// Compare selects snapshot or merge-base semantics explicitly.
func (c *Client) Compare(ctx context.Context, r delivery.Repository, opts delivery.CompareOptions) (delivery.CompareResult, error) {
	var result delivery.CompareResult
	q := url.Values{"base": {opts.Base}, "head": {opts.Head}, "path": {opts.Path}, "mode": {"two-dot"}}
	if opts.ThreeDot {
		q.Set("mode", "three-dot")
	}
	err := c.call(ctx, http.MethodGet, browsePath(r, "compare", q), &result)
	return result, err
}

// Search keeps the query literal, including plus signs and URL delimiters.
func (c *Client) Search(ctx context.Context, r delivery.Repository, ref string, opts delivery.SearchOptions) (delivery.SearchResult, error) {
	var result delivery.SearchResult
	q := url.Values{"ref": {ref}, "q": {opts.Query}, "path": {opts.PathPrefix}, "ignoreCase": {strconv.FormatBool(opts.IgnoreCase)}}
	if opts.Limit != 0 {
		q.Set("limit", strconv.Itoa(opts.Limit))
	}
	err := c.call(ctx, http.MethodGet, browsePath(r, "search", q), &result)
	return result, err
}

// Blame requests one file's line attribution at the selected revision.
func (c *Client) Blame(ctx context.Context, r delivery.Repository, ref, filePath string) (delivery.BlameResult, error) {
	var result delivery.BlameResult
	q := url.Values{"ref": {ref}, "path": {filePath}}
	err := c.call(ctx, http.MethodGet, browsePath(r, "blame", q), &result)
	return result, err
}

// Insights requests aggregated language, contributor and community file stats for a revision.
func (c *Client) Insights(ctx context.Context, r delivery.Repository, ref string) (delivery.RepositoryInsights, error) {
	var result delivery.RepositoryInsights
	q := url.Values{}
	if ref != "" {
		q.Set("ref", ref)
	}
	err := c.call(ctx, http.MethodGet, browsePath(r, "insights", q), &result)
	return result, err
}

// Archive copies the bounded download directly to the caller and closes on write failure.
func (c *Client) Archive(ctx context.Context, r delivery.Repository, ref string, format delivery.ArchiveFormat, w io.Writer) error {
	if w == nil {
		return errors.New("missing archive destination")
	}
	q := url.Values{"ref": {ref}, "format": {string(format)}}
	stream, _, err := c.OpenStream(ctx, http.MethodGet, browsePath(r, "archive", q), nil)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()
	_, err = io.Copy(w, stream)
	return err
}
