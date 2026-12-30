package gitlocal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"solomast/internal/delivery"
)

// BackupRequest carries only a recovery point identifier and the approved projection.
type BackupRequest struct {
	BackupID string          `json:"backupId"`
	Metadata json.RawMessage `json:"metadata"`
}

// Diagnostics never substitutes systemd state for an actual host health check.
func (c *Client) Diagnostics(ctx context.Context) (delivery.HostDiagnostics, error) {
	var report delivery.HostDiagnostics
	err := c.call(ctx, http.MethodGet, "/v1/diagnostics", &report)
	return report, err
}

// CreateBackup waits for both the Git bundle and its disposable restore drill.
func (c *Client) CreateBackup(ctx context.Context, r delivery.Repository, actor, key string, data json.RawMessage) (delivery.BackupResult, error) {
	var out delivery.BackupResult
	err := c.backupReceipt(ctx, browsePath(r, "backups", nil), actor, BackupRequest{BackupID: key, Metadata: data}, &out)
	return out, err
}

func backupPath(r delivery.Repository, key, op string) string {
	return browsePath(r, "backups/"+url.PathEscape(key)+"/"+op, nil)
}

// VerifyBackup compares the archive to the panel's saved inventory.
func (c *Client) VerifyBackup(ctx context.Context, r delivery.Repository, actor, key, digest string) (delivery.BackupVerification, error) {
	var v delivery.BackupVerification
	err := c.maintenance(ctx, http.MethodPost, backupPath(r, key, "verify"), actor, delivery.RestorePlan{ManifestDigest: digest}, &v)
	return v, err
}

// PreviewRestore compares the checked recovery point to a stable target.
func (c *Client) PreviewRestore(ctx context.Context, r delivery.Repository, actor, key string, plan delivery.RestorePlan) (delivery.RestorePreview, error) {
	var out delivery.RestorePreview
	err := c.maintenance(ctx, http.MethodPost, backupPath(r, key, "restore-preview"), actor, plan, &out)
	return out, err
}

// RestoreBackup returns the safety inventory for an overwrite.
func (c *Client) RestoreBackup(ctx context.Context, r delivery.Repository, actor, key string, plan delivery.RestorePlan) (delivery.BackupResult, error) {
	var out delivery.BackupResult
	err := c.backupReceipt(ctx, backupPath(r, key, "restore"), actor, plan, &out)
	return out, err
}

// ExportRepository streams the response without buffering the portable archive.
func (c *Client) ExportRepository(ctx context.Context, r delivery.Repository, actor string, selection delivery.ExportSelection, w io.Writer) error {
	if w == nil {
		return errors.New("missing export destination")
	}
	// A portable archive can include multiple LFS objects larger than the ordinary
	// stream limit. Keep an independent cap without buffering the response.
	data, err := json.Marshal(selection)
	if err != nil {
		return err
	}
	stream, h, err := c.openBackup(ctx, http.MethodGet, browsePath(r, "export", nil), actor, data, 1<<40)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()
	if h.Get("Content-Type") != "application/gzip" {
		return errors.New("invalid Git export response")
	}
	n, err := io.Copy(w, stream)
	if err == nil && n == 0 {
		return io.ErrUnexpectedEOF
	}
	return err
}

func (c *Client) openBackup(ctx context.Context, method, path, actor string, data []byte, limit int64) (io.ReadCloser, http.Header, error) {
	tr, ok := c.client.Transport.(*http.Transport)
	if !ok {
		return nil, nil, errors.New("missing Git control transport")
	}
	tr = tr.Clone()
	tr.ResponseHeaderTimeout = 31 * time.Minute
	client := &Client{client: &http.Client{Transport: tr, Timeout: 31 * time.Minute, CheckRedirect: c.client.CheckRedirect}}
	return client.openLimited(ctx, method, path, bytes.NewReader(data), "application/json", actor, limit)
}

func (c *Client) backupReceipt(ctx context.Context, path, actor string, in any, out *delivery.BackupResult) error {
	data, err := json.Marshal(in)
	if err != nil {
		return err
	}
	// A 64 MiB manifest plus its verification receipt can exceed the mirror JSON budget.
	body, _, err := c.openBackup(ctx, http.MethodPost, path, actor, data, 65<<20)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	return json.NewDecoder(body).Decode(out)
}
