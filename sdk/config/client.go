// Package config provides a dependency-free SoloMast configuration reader.
// Applications own validation, hot reload and the lifetime of the watch loop.
package config

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Client is scoped by the panel-issued application bearer.
type Client struct {
	endpoint, token string
	http            *http.Client
}

// New accepts the full runtime URL and forbids sending the bearer over public HTTP.
func New(endpoint, token string) (*Client, error) {
	return NewWithTransport(endpoint, token, nil)
}

// NewWithTransport lets callers reuse a pinned panel certificate without changing bearer or redirect rules.
func NewWithTransport(endpoint, token string, transport http.RoundTripper) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.HasSuffix(u.Path, "/config-runtime") || token == "" {
		return nil, errors.New("invalid configuration endpoint or token")
	}
	local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return nil, errors.New("configuration endpoint requires HTTPS or loopback")
	}
	return &Client{endpoint: endpoint, token: token, http: &http.Client{
		Transport: transport, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Item is an environment variable or a complete file template.
type Item struct {
	Name    string `json:"name"`
	Format  string `json:"format"`
	Content string `json:"content"`
}

// Snapshot holds only the latest effective configuration for this service.
type Snapshot struct {
	Version     string `json:"version"`
	Unchanged   bool   `json:"unchanged"`
	PollSeconds int    `json:"pollSeconds"`
	Files       []Item `json:"files"`
}

// ErrAccess signals expiry or revocation, which requires replacing the bearer.
var ErrAccess = errors.New("configuration access denied")

func (c *Client) request(ctx context.Context, action, version string) (Snapshot, error) {
	var out Snapshot
	body, _ := json.Marshal(map[string]string{"action": action, "version": version})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	if err != nil {
		return out, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return out, ErrAccess
	}
	if res.StatusCode != 200 {
		return out, fmt.Errorf("configuration request returned HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil || json.Unmarshal(data, &out) != nil || len(out.Version) != 64 || out.PollSeconds < 5 || out.PollSeconds > 3600 || out.Unchanged != (version == out.Version) {
		return Snapshot{}, errors.New("invalid configuration snapshot")
	}
	return out, nil
}

// Pull takes an empty version at startup and the last applied version thereafter.
func (c *Client) Pull(ctx context.Context, version string) (Snapshot, error) {
	return c.request(ctx, "pull", version)
}

// Report acknowledges only an observed outcome. Written files do not imply application.
func (c *Client) Report(ctx context.Context, version, result string) error {
	if result != "applied" && result != "written" && result != "failed" {
		return errors.New("invalid configuration outcome")
	}
	_, err := c.request(ctx, result, version)
	return err
}

// Watch polls until cancellation or revocation. Apply must validate before swapping
// state. An unconfirmed receipt is retried without invoking apply twice.
func (c *Client) Watch(ctx context.Context, apply func(Snapshot) error, onError func(error)) error {
	var current string
	pending := false
	for {
		s, err := c.Pull(ctx, current)
		delay := 10 * time.Second
		if err == nil {
			delay = time.Duration(s.PollSeconds) * time.Second
			if !s.Unchanged {
				if err = apply(s); err == nil {
					current = s.Version
					pending = true
				} else {
					pending = false
					if reportErr := c.Report(ctx, s.Version, "failed"); reportErr != nil {
						err = errors.Join(err, reportErr)
					}
				}
			}
			if pending {
				err = c.Report(ctx, current, "applied")
				pending = err != nil
			}
		}
		if errors.Is(err, ErrAccess) {
			return err
		}
		if err != nil && onError != nil {
			onError(err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

var reference = regexp.MustCompile(`\$\{((?:secret|connection)\.[a-zA-Z0-9_.-]{1,128})\}`)

// Bind resolves only explicit local aliases. Process environment, personal
// passwords and other ambient credentials are never consulted implicitly.
func (s Snapshot) Bind(values map[string]string) (Snapshot, error) {
	out := s
	out.Files = make([]Item, len(s.Files))
	remaining := 8 << 20
	for i, f := range s.Files {
		missing := false
		f.Content = reference.ReplaceAllStringFunc(f.Content, func(key string) string {
			v, ok := values[key[2:len(key)-1]]
			if !ok || len(v) > remaining {
				missing = true
				return ""
			}
			remaining -= len(v)
			return v
		})
		if missing {
			return Snapshot{}, errors.New("unbound configuration reference")
		}
		out.Files[i] = f
	}
	return out, nil
}
