package gitlocal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

// AttachmentSizeHeader carries the expected length independently of HTTP chunking.
const AttachmentSizeHeader = "X-SoloMast-Size"

// AttachmentHashHeader identifies the digest to verify before atomic publication.
const AttachmentHashHeader = "X-SoloMast-SHA256"

func attachmentPath(r delivery.Repository, key string) string {
	return browsePath(r, "attachments/"+url.PathEscape(key), nil)
}

func (c *Client) attachmentWrite(ctx context.Context, method string, r delivery.Repository, actor id.UserID, key string, digest delivery.AttachmentDigest, body io.Reader) (delivery.AttachmentDigest, error) {
	var out delivery.AttachmentDigest
	if !id.ValidGitAttachment(key) {
		return out, errors.New("invalid attachment ID")
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://git-local"+attachmentPath(r, key), body)
	if err != nil {
		return out, err
	}
	req.Header.Set(ActorHeader, actor.String())
	if body != nil {
		req.Header.Set(AttachmentSizeHeader, strconv.FormatInt(digest.SizeBytes, 10))
		req.Header.Set(AttachmentHashHeader, digest.SHA256)
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, err := c.client.Do(req)
	if err != nil {
		return out, err
	}
	defer func() { _ = res.Body.Close() }()
	dec := json.NewDecoder(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode != http.StatusOK {
		rejected := &Error{StatusCode: res.StatusCode}
		if err = dec.Decode(rejected); err != nil {
			rejected.Code = "GIT_CONTROL_ERROR"
		}
		return out, rejected
	}
	err = dec.Decode(&out)
	return out, err
}

// PutAttachment forwards a bounded stream without buffering it in the panel.
func (c *Client) PutAttachment(ctx context.Context, r delivery.Repository, actor id.UserID, key string, digest delivery.AttachmentDigest, body io.Reader) (delivery.AttachmentDigest, error) {
	return c.attachmentWrite(ctx, http.MethodPut, r, actor, key, digest, body)
}

// OpenAttachment transfers stream ownership to the panel response.
func (c *Client) OpenAttachment(ctx context.Context, r delivery.Repository, key string) (io.ReadCloser, error) {
	if !id.ValidGitAttachment(key) {
		return nil, errors.New("invalid attachment ID")
	}
	body, _, err := c.OpenStream(ctx, http.MethodGet, attachmentPath(r, key), nil)
	return body, err
}

// DeleteAttachment removes only the selected repository object.
func (c *Client) DeleteAttachment(ctx context.Context, r delivery.Repository, actor id.UserID, key string) error {
	_, err := c.attachmentWrite(ctx, http.MethodDelete, r, actor, key, delivery.AttachmentDigest{}, nil)
	return err
}
