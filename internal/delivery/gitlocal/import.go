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
)

// ImportRequest is private to a single Unix socket exchange. RemoteAuth deliberately
// cannot be serialized by the domain, persistence or task APIs.
type ImportRequest struct {
	OperationID string                    `json:"operationId,omitempty"`
	SourceURL   string                    `json:"sourceUrl,omitempty"`
	Selection   *delivery.ImportSelection `json:"selection,omitempty"`
	Username    string                    `json:"username,omitempty"`
	Token       string                    `json:"token,omitempty"`
	PrivateKey  []byte                    `json:"privateKey,omitempty"`
	KnownHost   string                    `json:"knownHost,omitempty"`
	Fingerprint string                    `json:"fingerprint,omitempty"`
}

// String keeps credentials out of diagnostics.
func (ImportRequest) String() string { return "[private Git import]" }

// GoString also protects Go syntax formatting.
func (r ImportRequest) GoString() string { return r.String() }

func remoteRequest(l delivery.RemoteLocator, a delivery.RemoteAuth) ImportRequest {
	return ImportRequest{SourceURL: l.RedactedURL(), Username: a.Username, Token: a.Token, PrivateKey: a.SSHPrivateKey, KnownHost: a.KnownHostLine, Fingerprint: a.HostKeyFingerprint}
}

// Auth reconstructs ephemeral credentials only at the hosting boundary.
func (r ImportRequest) Auth() delivery.RemoteAuth {
	return delivery.RemoteAuth{Username: r.Username, Token: r.Token, SSHPrivateKey: r.PrivateKey, KnownHostLine: r.KnownHost, HostKeyFingerprint: r.Fingerprint}
}

func (c *Client) importCall(ctx context.Context, path string, timeout time.Duration, input ImportRequest, out any) error {
	//nolint:gosec // G117: only the UID-checked Unix socket may receive one-shot remote credentials.
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// The ordinary control client's 15-second header deadline would abort a healthy fetch.
	transport, ok := c.client.Transport.(*http.Transport)
	if !ok {
		return errors.New("missing Git control transport")
	}
	tr := transport.Clone()
	tr.ResponseHeaderTimeout = timeout
	client := &Client{client: &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: c.client.CheckRedirect}}
	body, _, err := client.openStream(ctx, http.MethodPost, path, bytes.NewReader(data), "application/json")
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	return json.NewDecoder(io.LimitReader(body, 32<<20)).Decode(out)
}

// ProbeRemote reads only advertised refs from a policy-approved source.
func (c *Client) ProbeRemote(ctx context.Context, l delivery.RemoteLocator, a delivery.RemoteAuth) (delivery.RemoteProbeResult, error) {
	var out delivery.RemoteProbeResult
	err := c.importCall(ctx, "/v1/imports/probe", time.Minute, remoteRequest(l, a), &out)
	return out, err
}

func importPath(r delivery.Repository) string {
	return "/v1/repos/" + r.WorkspaceID + "/" + r.ID + "/imports/"
}

// StageImport fetches into a per-attempt directory under the host's writer lease.
func (c *Client) StageImport(ctx context.Context, op string, r delivery.Repository, l delivery.RemoteLocator, selection delivery.ImportSelection, a delivery.RemoteAuth) (delivery.ImportVerification, error) {
	in := remoteRequest(l, a)
	in.OperationID, in.Selection = op, &selection
	var out delivery.ImportVerification
	err := c.importCall(ctx, importPath(r)+"stage", 30*time.Minute, in, &out)
	return out, err
}

func (c *Client) importWrite(ctx context.Context, path, op string) error {
	var ok bool
	if err := c.importCall(ctx, path, 30*time.Second, ImportRequest{OperationID: op}, &ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("repository import operation rejected")
	}
	return nil
}

// PublishStagedImport commits a verified snapshot without sending credentials again.
func (c *Client) PublishStagedImport(ctx context.Context, op string, r delivery.Repository) error {
	return c.importWrite(ctx, importPath(r)+"publish", op)
}

// CleanupStaging discards only the specified attempt.
func (c *Client) CleanupStaging(ctx context.Context, op string) error {
	return c.importWrite(ctx, "/v1/imports/cleanup", op)
}
