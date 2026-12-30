package gitlocal

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
)

type roundTripFunc func(*http.Request) *http.Response

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req), nil
}

type trackedBody struct {
	*strings.Reader
	closed bool
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}

func TestControlErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		status              int
		code, message, body string
	}{
		{404, "REPOSITORY_NOT_FOUND", "Missing.", `{"code":"REPOSITORY_NOT_FOUND","message":"Missing."}`},
		{409, "REPOSITORY_NOT_READY", "Pending.", `{"code":"REPOSITORY_NOT_READY","message":"Pending."}`},
		{503, "UNAVAILABLE", "Draining.", `{"code":"UNAVAILABLE","message":"Draining."}`},
		{503, "GIT_CONTROL_ERROR", "Service Unavailable", "invalid JSON"},
		{409, "GIT_CONTROL_ERROR", "Conflict", `{"code":"FORBIDDEN","message":`},
		{409, "GIT_CONTROL_ERROR", "Conflict", `{"code":"FORBIDDEN"}garbage`},
		{409, "GIT_CONTROL_ERROR", "Conflict", `{"code":"FORBIDDEN"}` + strings.Repeat(" ", 64<<10)},
	} {
		t.Run(tc.message, func(t *testing.T) {
			c := New("test")
			body := &trackedBody{Reader: strings.NewReader(tc.body)}
			c.client.Transport = roundTripFunc(func(req *http.Request) *http.Response {
				if req.Method != http.MethodGet || req.URL.Path != "/v1/repos/ws/repo/refs" {
					t.Errorf("unexpected request: %v %v", req.Method, req.URL)
				}
				return &http.Response{StatusCode: tc.status, Body: body}
			})
			_, err := c.Refs(t.Context(), delivery.Repository{WorkspaceID: "ws", ID: "repo"})
			got, ok := errors.AsType[*Error](err)
			want := &Error{StatusCode: tc.status, Code: tc.code, Message: tc.message}
			if !ok || !cmp.Equal(want, got) || !body.closed {
				t.Fatalf("got %v (closed=%t), want %v", err, body.closed, want)
			}
		})
	}
}

func TestOpenStream(t *testing.T) {
	t.Parallel()
	c := New("test")
	body := &trackedBody{Reader: strings.NewReader("archive")}
	c.client.Transport = roundTripFunc(func(req *http.Request) *http.Response {
		defer func() { _ = req.Body.Close() }()
		input, err := io.ReadAll(req.Body)
		if err != nil || string(input) != "main" || req.Method != http.MethodPost || req.URL.Path != "/v1/stream" {
			t.Errorf("unexpected stream request: %v %v %s %v", req.Method, req.URL, input, err)
		}
		return &http.Response{StatusCode: 200, Body: body, Header: http.Header{"Content-Type": {"application/zip"}}}
	})
	stream, header, err := c.OpenStream(t.Context(), http.MethodPost, "/v1/stream", strings.NewReader("main"))
	if err != nil {
		t.Fatal(err)
	}
	if int64(body.Len()) != body.Size() || body.closed || header.Get("Content-Type") != "application/zip" {
		t.Error("stream was consumed, closed or missing headers")
	}
	out, err := io.ReadAll(stream)
	if err != nil || string(out) != "archive" {
		t.Errorf("read stream: %s, %v", out, err)
	}
	if err := stream.Close(); err != nil || !body.closed {
		t.Errorf("close stream: %v, closed=%t", err, body.closed)
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()
	if got := New("").Status(t.Context()); got.State != "unconfigured" {
		t.Fatalf("unexpected unconfigured status: %+v", got)
	}
	c := New("test")
	c.client.Transport = roundTripFunc(func(req *http.Request) *http.Response {
		if req.Method != http.MethodGet || req.URL.Path != "/v1/status" {
			t.Errorf("unexpected status request: %v %v", req.Method, req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"State":"draining","HTTPEnabled":true,"ActiveTransfers":2}`))}
	})
	want := Status{State: "draining", HTTPEnabled: true, ActiveTransfers: 2}
	if diff := cmp.Diff(want, c.Status(t.Context())); diff != "" {
		t.Fatal(diff)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := New("unreachable").Status(ctx); got.State != "unknown" {
		t.Fatalf("unconfirmed stop: %+v", got)
	}
}
