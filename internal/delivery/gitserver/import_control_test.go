package gitserver

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/id"
)

type importControlStore struct {
	Store
	repo delivery.Repository
	op   string
}

func (s importControlStore) ByID(context.Context, string, string) (delivery.Repository, error) {
	return s.repo, nil
}
func (s importControlStore) ImportForRepository(context.Context, delivery.Repository) (string, string, *delivery.ImportVerification, error) {
	return s.op, "running", nil, nil
}

func TestImportControlPolicyAndReservation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "git")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	disk, err := gitexec.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), State: "provisioning", Visibility: "private", DefaultBranch: "main"}
	op := id.NewOperation().String()
	server := New(importControlStore{repo: r, op: op}, disk)
	h := server.ControlHandler()
	prefix := "/v1/repos/" + r.WorkspaceID + "/" + r.ID
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/v1/imports/probe", `{"sourceUrl":"https://127.0.0.1/repo","policy":{"allowLoopbackForTest":true}}`, 400},
		{"/v1/imports/probe", `{"sourceUrl":"https://127.0.0.1/repo","username":"git","token":"sensitive"}`, 409},
		{"/v1/imports/probe", `{"sourceUrl":"file:///etc"}`, 400},
		{"/v1/imports/cleanup", `{"operationId":"../../repositories"}`, 400},
		{prefix + "/prepare", "", 409},
		{prefix + "/imports/publish", `{"operationId":"` + op + `"}`, 409},
		{prefix + "/imports/stage", `{"sourceUrl":"https://127.0.0.1/repo","operationId":"` + id.NewOperation().String() + `","selection":{"Snapshot":{}}}`, 409},
	} {
		req := httptest.NewRequestWithContext(ctx, "POST", tc.path, strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.status || strings.Contains(rec.Body.String(), "sensitive") || strings.Contains(rec.Body.String(), root) {
			t.Errorf("unsafe control response: %s %d", tc.path, rec.Code)
		}
	}
	if !server.enter(r.ID, true) {
		t.Fatal("writer lock leaked")
	}
	defer server.leave(r.ID, true)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, "POST", prefix+"/imports/publish", strings.NewReader(`{"operationId":"`+op+`"}`)))
	if rec.Code != 503 {
		t.Fatal("writer lease bypassed")
	}
}
