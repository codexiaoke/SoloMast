// Package gitlocal carries a fixed set of repository operations over a private local socket.
package gitlocal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"solomast/internal/delivery"
)

// Status represents observed service state, independent of panel uptime.
type Status struct {
	State                               string
	ActiveTransfers                     int
	HTTPEnabled, SSHEnabled, LFSEnabled bool
}

// Error carries a control failure without losing the HTTP status on invalid JSON.
type Error struct {
	StatusCode int    `json:"-"`
	Code       string `json:"code"`
	Message    string `json:"message"`
}

// Error identifies the rejected control operation without including its URL.
func (e *Error) Error() string {
	return fmt.Sprintf("git control returned %d (%s): %s", e.StatusCode, e.Code, e.Message)
}

// ControlStatus lets the domain classify failures independently of this adapter.
func (e *Error) ControlStatus() (int, string) { return e.StatusCode, e.Code }

// Client speaks only to the configured Git control socket.
type Client struct {
	socket  string
	client  *http.Client
	control sync.Mutex
}

// New builds a bounded client with no proxy or network fallback.
func New(socket string) *Client {
	tr := &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 15 * time.Second, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", socket)
	}}
	return &Client{socket: socket, client: &http.Client{
		Transport: tr, Timeout: 30 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// OpenStream returns up to 1 GiB over at most 30 minutes. The caller must close the stream.
func (c *Client) OpenStream(ctx context.Context, method, path string, body io.Reader) (io.ReadCloser, http.Header, error) {
	return c.openStream(ctx, method, path, body, "")
}

func (c *Client) openStream(ctx context.Context, method, path string, body io.Reader, contentType string) (io.ReadCloser, http.Header, error) {
	return c.openAs(ctx, method, path, body, contentType, "")
}

func (c *Client) openAs(ctx context.Context, method, path string, body io.Reader, contentType, actor string) (io.ReadCloser, http.Header, error) {
	return c.openLimited(ctx, method, path, body, contentType, actor, 1<<30)
}

func (c *Client) openLimited(ctx context.Context, method, path string, body io.Reader, contentType, actor string, limit int64) (io.ReadCloser, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://git-local"+path, body)
	if err != nil {
		return nil, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if actor != "" {
		req.Header.Set(ActorHeader, actor)
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	if res.StatusCode == http.StatusOK {
		return http.MaxBytesReader(nil, res.Body, limit), res.Header, nil
	}
	defer func() { _ = res.Body.Close() }()
	rejected := &Error{StatusCode: res.StatusCode}
	// A partial or oversized rejection must never authorize release of a restore fence.
	data, err := io.ReadAll(http.MaxBytesReader(nil, res.Body, 64<<10))
	if err != nil || json.Unmarshal(data, rejected) != nil || rejected.Code == "" {
		rejected.Code, rejected.Message = "GIT_CONTROL_ERROR", http.StatusText(res.StatusCode)
	}
	return nil, nil, rejected
}

func (c *Client) call(ctx context.Context, method, path string, out any) error {
	return c.callJSON(ctx, method, path, nil, out)
}

func (c *Client) callJSON(ctx context.Context, method, path string, input, out any) error {
	var payload io.Reader
	var contentType string
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
		contentType = "application/json"
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	body, _, err := c.openStream(ctx, method, path, payload, contentType)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	return json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(out)
}

// Prepare never accepts filesystem locations or caller-selected Git flags.
func (c *Client) Prepare(ctx context.Context, r delivery.Repository) error {
	var input any
	if templates := r.Templates(); templates != (delivery.Templates{}) {
		input = templates
	}
	return c.write(ctx, r, "prepare", input)
}

// BranchRequest binds the requested HEAD transition to the panel owner's snapshot.
type BranchRequest struct {
	DefaultBranch string    `json:"defaultBranch"`
	OwnerID       string    `json:"ownerId"`
	UpdatedAt     time.Time `json:"updatedAt"`
	PolicyVersion int64     `json:"policyVersion"`
}

// SetDefaultBranch keeps Git and its audited metadata under one host writer lease.
func (c *Client) SetDefaultBranch(ctx context.Context, r delivery.Repository, branch string) error {
	return c.write(ctx, r, "default-branch", BranchRequest{DefaultBranch: branch, OwnerID: r.OwnerID, UpdatedAt: r.UpdatedAt, PolicyVersion: r.PolicyVersion})
}

func (c *Client) write(ctx context.Context, r delivery.Repository, operation string, input any) error {
	var ok bool
	if err := c.callJSON(ctx, http.MethodPost, "/v1/repos/"+r.WorkspaceID+"/"+r.ID+"/"+operation, input, &ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("repository write rejected")
	}
	return nil
}

// Stats requests live repository sizes and counts over the private socket.
func (c *Client) Stats(ctx context.Context, r delivery.Repository) (delivery.RepositoryStats, error) {
	var stats delivery.RepositoryStats
	err := c.call(ctx, http.MethodGet, "/v1/repos/"+r.WorkspaceID+"/"+r.ID+"/stats", &stats)
	return stats, err
}

// Refs requests the live branches and tags of a registered repository.
func (c *Client) Refs(ctx context.Context, r delivery.Repository) ([]delivery.Ref, error) {
	var refs []delivery.Ref
	err := c.call(ctx, http.MethodGet, "/v1/repos/"+r.WorkspaceID+"/"+r.ID+"/refs", &refs)
	return refs, err
}

// MergeReceiptRefs observes the target only while the host excludes in-flight writers.
func (c *Client) MergeReceiptRefs(ctx context.Context, r delivery.Repository) ([]delivery.Ref, error) {
	var refs []delivery.Ref
	err := c.call(ctx, http.MethodPost, browsePath(r, "merge-refs", nil), &refs)
	return refs, err
}

// Status distinguishes unconfigured and unreachable hosts from a confirmed stop.
func (c *Client) Status(ctx context.Context) Status {
	if c.socket == "" {
		return Status{State: "unconfigured"}
	}
	var status Status
	if c.call(ctx, http.MethodGet, "/v1/status", &status) == nil {
		return status
	}
	if state, err := unit(ctx, "show"); err == nil && state == "inactive" {
		return Status{State: "stopped"}
	}
	return Status{State: "unknown"}
}

func unit(ctx context.Context, action string) (string, error) {
	args := []string{"--user"}
	switch action {
	case "show":
		args = append(args, "show", "--property=ActiveState", "--value")
	case "start", "stop":
		args = append(args, action)
	default:
		return "", errors.New("unsupported Git service operation")
	}
	//nolint:gosec // G204: the service name is fixed and the switch restricts every systemctl argument.
	cmd := exec.CommandContext(ctx, "/usr/bin/systemctl", append(args, "solomast-git.service")...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "XDG_RUNTIME_DIR=" + os.Getenv("XDG_RUNTIME_DIR")}
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// Control serializes approved actions on the single preinstalled unit.
func (c *Client) Control(ctx context.Context, action string) (Status, error) {
	if c.socket == "" {
		return Status{}, errors.New("git control socket not configured")
	}
	if !c.control.TryLock() {
		return Status{}, errors.New("another service operation is in progress")
	}
	defer c.control.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if action == "stop" || action == "restart" {
		if _, err := unit(ctx, "stop"); err != nil {
			return Status{}, err
		}
		if c.Status(ctx).State != "stopped" {
			return Status{}, errors.New("git stop not confirmed")
		}
	} else if action != "start" {
		return Status{}, errors.New("unsupported action")
	}
	if action == "stop" {
		return Status{State: "stopped"}, nil
	}
	if _, err := unit(ctx, "start"); err != nil {
		return Status{}, err
	}
	for {
		if status := c.Status(ctx); status.State == "running" {
			return status, nil
		}
		select {
		case <-ctx.Done():
			return Status{}, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
