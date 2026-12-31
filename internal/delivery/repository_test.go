package delivery_test

import (
	"context"
	"errors"
	"net"
	"net/url"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func TestRepositoryInput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value        string
		name, branch bool
	}{
		{"main", true, true}, {"release/1.0", false, true}, {"../outside", false, false}, {"two..dots", false, false},
		{"HEAD", false, false}, {"--help", false, false}, {"part/.hidden", false, false}, {"release/v.lock", false, false},
		{"shop.git", false, true}, {"shop-api", true, true}, {"", false, false}, {"trailing/", false, false}, {"x\nmain", false, false},
	} {
		if delivery.ValidName(tc.value) != tc.name || delivery.ValidBranch(tc.value) != tc.branch {
			t.Errorf("unexpected acceptance for %q", tc.value)
		}
	}
}

type repositoryStub struct {
	delivery.Store
	delivery.Hosting
	repo              delivery.Repository
	hostErr, writeErr error
}

func (s repositoryStub) ByID(context.Context, string, string) (delivery.Repository, error) {
	return s.repo, nil
}

func (s repositoryStub) Grants(context.Context, delivery.Repository, string) ([]delivery.RepositoryGrant, error) {
	return nil, nil
}

func (s repositoryStub) List(_ context.Context, ws, owner string, _, _ int32, _ delivery.ListFilter) ([]delivery.Repository, error) {
	if ws != s.repo.WorkspaceID || owner != s.repo.OwnerID {
		return nil, nil
	}
	return []delivery.Repository{s.repo}, nil
}

func (s repositoryStub) Reserve(_ context.Context, r delivery.Repository) (delivery.Repository, error) {
	return r, nil
}

func (s repositoryStub) RepositorySocial(context.Context, string, string, []string) (map[string]delivery.RepositorySocial, error) {
	return map[string]delivery.RepositorySocial{}, nil
}

func (s repositoryStub) CanReadWorkspace(context.Context, id.UserID, id.WorkspaceID) error {
	return nil
}

func (s repositoryStub) CanWriteWorkspace(context.Context, id.UserID, id.WorkspaceID) error {
	return s.writeErr
}

func (s repositoryStub) Prepare(context.Context, delivery.Repository) error { return s.hostErr }

func (s repositoryStub) Refs(context.Context, delivery.Repository) ([]delivery.Ref, error) {
	return nil, s.hostErr
}

func TestOwnerReadScope(t *testing.T) {
	t.Parallel()
	a := delivery.Scope{User: id.NewUser(), Workspace: id.NewWorkspace()}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: a.Workspace.String(), OwnerID: a.User.String(), State: "ready", Topics: []string{}}
	stub := repositoryStub{repo: r, writeErr: errors.New("read-only")}
	s := delivery.New(stub, stub, stub)
	if got, err := s.Get(t.Context(), a, r.ID); err != nil || !cmp.Equal(got, r) {
		t.Fatalf("get: %+v, %v", got, err)
	}
	if list, err := s.List(t.Context(), a, 10, 0, delivery.ListFilter{}); err != nil || len(list) != 1 || !cmp.Equal(list[0], r) {
		t.Fatalf("list: %+v, %v", list, err)
	}
	if _, err := s.Refs(t.Context(), a, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Edit(t.Context(), a, r.ID, delivery.RepositoryPatch{Visibility: new("public"), ConfirmPublicHistory: true}); !errors.Is(err, stub.writeErr) {
		t.Fatalf("visibility bypassed write check: %v", err)
	}
	if _, _, err := s.Issue(t.Context(), a, r.ID, "token", "", true, 1); !errors.Is(err, stub.writeErr) {
		t.Fatalf("issue bypassed write check: %v", err)
	}
	a.User = id.NewUser()
	_, err := s.Refs(t.Context(), a, r.ID)
	if e, ok := apperr.As(err); !ok || e.Kind != apperr.KindNotFound {
		t.Fatalf("unexpected non-owner result: %v", err)
	}
}

func TestHostErrorMapping(t *testing.T) {
	t.Parallel()
	a := delivery.Scope{User: id.NewUser(), Workspace: id.NewWorkspace()}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: a.Workspace.String(), OwnerID: a.User.String(), State: "ready"}
	for _, tc := range []struct {
		err    error
		status int
	}{
		{&gitlocal.Error{StatusCode: 400}, 400},
		{&gitlocal.Error{StatusCode: 404}, 404},
		{&gitlocal.Error{StatusCode: 409}, 409},
		{&gitlocal.Error{StatusCode: 503}, 503},
		{&gitlocal.Error{StatusCode: 500, Code: "UNAVAILABLE"}, 503},
		{&net.OpError{Op: "dial", Net: "unix", Err: errors.New("unreachable")}, 503},
		{&gitlocal.Error{StatusCode: 500}, 0},
		{&url.Error{Op: "Get", Err: context.Canceled}, 0},
		{errors.New("malformed payload"), 0},
	} {
		stub := repositoryStub{repo: r, hostErr: tc.err}
		s := delivery.New(stub, stub, stub)
		_, readErr := s.Refs(t.Context(), a, r.ID)
		_, createErr := s.Create(t.Context(), a, delivery.CreateOptions{Name: "repo", DefaultBranch: "main"})
		for _, err := range []error{readErr, createErr} {
			if tc.status == 0 {
				if _, mapped := apperr.As(err); mapped || !errors.Is(err, tc.err) {
					t.Errorf("unexpected mapping of %v: %v", tc.err, err)
				}
				continue
			}
			if e, ok := apperr.As(err); !ok || e.HTTPStatus() != tc.status {
				t.Errorf("got %v for %v, want HTTP %d", err, tc.err, tc.status)
			}
		}
	}
}

func (repositoryStub) HasPullMirror(context.Context, delivery.Repository) (bool, error) {
	return false, nil
}
