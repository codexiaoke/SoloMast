package gitlocal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

// MirrorRequest keeps one-shot authentication separate from the database-owned destination.
type MirrorRequest struct {
	ImportRequest
	MirrorID string `json:"mirrorId"`
}

// LFSGCRequest distinguishes an explicit zero grace period from an omitted value.
type LFSGCRequest struct {
	GraceHours *int `json:"graceHours"`
}

func (c *Client) maintenance(ctx context.Context, method, path, actor string, in, out any) error {
	// A full history scan or remote fetch can outlast the normal control header deadline.
	tr, ok := c.client.Transport.(*http.Transport)
	if !ok {
		return errors.New("missing Git control transport")
	}
	tr = tr.Clone()
	tr.ResponseHeaderTimeout = 31 * time.Minute
	client := &Client{client: &http.Client{Transport: tr, Timeout: 31 * time.Minute, CheckRedirect: c.client.CheckRedirect}}
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		defer clear(data)
		body = bytes.NewReader(data)
	}
	stream, _, err := client.openAs(ctx, method, path, body, "application/json", actor)
	if err != nil {
		return err
	}
	defer func() { _ = stream.Close() }()
	return json.NewDecoder(http.MaxBytesReader(nil, stream, 32<<20)).Decode(out)
}

// SyncMirror submits only an operation binding and its temporary credential over the Unix socket.
func (c *Client) SyncMirror(ctx context.Context, r delivery.Repository, t delivery.MirrorTask, auth delivery.RemoteAuth) (delivery.MirrorSyncResult, error) {
	in := MirrorRequest{MirrorID: t.MirrorID, ImportRequest: ImportRequest{OperationID: t.OperationID, Token: auth.Token, PrivateKey: auth.SSHPrivateKey}}
	var result delivery.MirrorSyncResult
	err := c.maintenance(ctx, http.MethodPost, browsePath(r, "mirrors/sync", nil), "", in, &result)
	return result, err
}

// GetLFSStatus includes both the on-disk totals and unresolved pointer locations.
func (c *Client) GetLFSStatus(ctx context.Context, r delivery.Repository) (delivery.LFSStatus, error) {
	var result delivery.LFSStatus
	err := c.maintenance(ctx, http.MethodGet, browsePath(r, "lfs/status", nil), "", nil, &result)
	return result, err
}

// GCLFSObjects forwards the administrator's identity for a second check under the writer lease.
func (c *Client) GCLFSObjects(ctx context.Context, r delivery.Repository, actor id.UserID, hours int) (delivery.LFSGCResult, error) {
	var result delivery.LFSGCResult
	err := c.maintenance(ctx, http.MethodPost, browsePath(r, "lfs/gc", nil), actor.String(), LFSGCRequest{GraceHours: &hours}, &result)
	return result, err
}
