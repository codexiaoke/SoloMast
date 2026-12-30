package gitlocal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

func TestWriteResultEnvelope(t *testing.T) {
	t.Parallel()
	r := delivery.Repository{WorkspaceID: "workspace", ID: "repo"}
	in := delivery.MergeRequest{Strategy: delivery.MergeRebase, TargetBranch: "main", SourceBranch: "topic",
		ExpectedHeadOID: "source", ExpectedBaseOID: "target"}
	want := delivery.MergeResult{Strategy: delivery.MergeRebase, ResultOID: "new",
		RebasedCommits: []delivery.RebasedCommit{{OldOID: "old", NewOID: "new"}}}
	for _, tc := range []struct {
		name       string
		status     int
		body, code string
		want       *delivery.MergeResult
	}{
		{"rebase mapping", 200, `{"strategy":"rebase","resultOid":"new","rebasedCommits":[{"oldOid":"old","newOid":"new"}]}`, "", &want},
		{"null", 200, "null", "", nil},
		{"truncated", 200, `{"resultOid":"partial",`, "", nil},
		{"trailing result", 200, `{"resultOid":"new"} {}`, "", nil},
		{"non JSON", 503, "private diagnostic", "GIT_CONTROL_ERROR", nil},
		{"missing code", 404, `{"message":"private diagnostic"}`, "GIT_CONTROL_ERROR", nil},
		{"wrong status", 400, `{"code":"MERGE_CONFLICT","message":"bad request"}`, "MERGE_CONFLICT", nil},
		{"stale tips", 409, `{"code":"REF_CHANGED","message":"stale"}`, "REF_CHANGED", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New("test")
			body := &trackedBody{Reader: strings.NewReader(tc.body)}
			c.client.Transport = roundTripFunc(func(req *http.Request) *http.Response {
				defer func() { _ = req.Body.Close() }()
				deadline, ok := req.Context().Deadline()
				if !ok || time.Until(deadline) > 15*time.Second || req.Method != http.MethodPost ||
					req.URL.Path != "/v1/repos/workspace/repo/merge" || req.Header.Get("Content-Type") != "application/json" {
					t.Errorf("unexpected merge request %v", req)
				}
				var got delivery.MergeRequest
				if err := json.NewDecoder(req.Body).Decode(&got); err != nil || !cmp.Equal(in, got) {
					t.Errorf("request: %+v %v", got, err)
				}
				return &http.Response{StatusCode: tc.status, Body: body}
			})
			result, err := c.MergePullRequest(t.Context(), r, id.NewUser(), in)
			if !body.closed {
				t.Fatal("response body leaked")
			}
			if tc.want != nil {
				if err != nil || !cmp.Equal(*tc.want, result) {
					t.Fatal(result, err)
				}
				return
			}
			if err == nil || !cmp.Equal(result, delivery.MergeResult{}) || strings.Contains(err.Error(), "private") {
				t.Fatalf("invalid response leaked data: %+v %v", result, err)
			}
			if tc.code != "" {
				failure, ok := errors.AsType[*Error](err)
				if !ok || failure.Code != tc.code || failure.StatusCode != tc.status {
					t.Fatalf("lost status: %v", err)
				}
				if _, conflict := errors.AsType[*delivery.MergeConflictError](err); conflict {
					t.Fatalf("unexpected conflict: %v", err)
				}
			}
		})
	}
}

func TestWriteConflictExceedsLegacyErrorLimit(t *testing.T) {
	t.Parallel()
	c := New("test")
	var paths []string
	for i := range 1024 {
		paths = append(paths, strings.Repeat("dir/", 20)+string(rune(0x4e00+i))+"\n.txt")
	}
	payload, err := json.Marshal(WriteFailure{
		Error: Error{Code: "MERGE_CONFLICT", Message: "Conflicting changes."}, ConflictFiles: paths,
	})
	if err != nil || len(payload) <= 64<<10 {
		t.Fatal("invalid conflict fixture", err)
	}
	body := &trackedBody{Reader: strings.NewReader(string(payload))}
	c.client.Transport = roundTripFunc(func(req *http.Request) *http.Response {
		_ = req.Body.Close()
		return &http.Response{StatusCode: http.StatusConflict, Body: body}
	})
	_, err = c.RevertCommit(t.Context(), delivery.Repository{}, id.NewUser(), delivery.RevertRequest{})
	conflict, ok := errors.AsType[*delivery.MergeConflictError](err)
	if !ok || !body.closed || !cmp.Equal(conflict.Files, paths) || strings.Contains(err.Error(), "dir/") {
		t.Fatalf("conflict list lost or exposed: %v", err)
	}
	control, ok := errors.AsType[*Error](err)
	if !ok || control.Code != "MERGE_CONFLICT" || control.StatusCode != http.StatusConflict {
		t.Fatalf("lost control error: %v", err)
	}
}

func TestWriteCanceledOrUnencodable(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := New("unreachable")
	_, err := c.CheckMerge(ctx, delivery.Repository{}, "base", "head")
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	c.client.Transport = roundTripFunc(func(*http.Request) *http.Response {
		t.Error("invalid request reached transport")
		return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader(""))}
	})
	_, err = c.ApplyWebCommit(t.Context(), delivery.Repository{}, id.NewUser(), delivery.WebCommitRequest{
		Author: delivery.CommitIdentity{When: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)},
	})
	if _, ok := errors.AsType[*json.MarshalerError](err); !ok {
		t.Fatal(err)
	}
}
