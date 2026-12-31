package delivery_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

type browseStub struct {
	repositoryStub
	readErr, lookupErr error
	lookups, reads     int
}

func (b *browseStub) CanReadWorkspace(context.Context, id.UserID, id.WorkspaceID) error {
	return b.readErr
}

func (b *browseStub) ByName(_ context.Context, ws, name string) (delivery.Repository, error) {
	b.lookups++
	if ws != b.repo.WorkspaceID || name != b.repo.Name {
		return delivery.Repository{}, delivery.Missing()
	}
	return b.repo, b.lookupErr
}

func (b *browseStub) Branches(_ context.Context, r delivery.Repository) ([]delivery.BranchInfo, error) {
	b.reads++
	return []delivery.BranchInfo{{Name: r.DefaultBranch}}, b.hostErr
}

func TestBrowseAuthorization(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	a := delivery.Scope{User: id.NewUser(), Workspace: id.NewWorkspace()}
	now := time.Now().UTC()
	r := delivery.Repository{
		ID: id.NewRepository(), OwnerID: a.User.String(), WorkspaceID: a.Workspace.String(),
		State: "ready", Name: "code", Visibility: "public", Description: "Example", DefaultBranch: "main",
		ArchivedAt: &now, CreatedAt: now, UpdatedAt: now, InitReadme: true, LicenseTemplate: "mit",
	}
	stub := &browseStub{repositoryStub: repositoryStub{repo: r}}
	s := delivery.New(stub, stub, stub)
	if branches, err := s.Branches(ctx, a, r.ID); err != nil || len(branches) != 1 {
		t.Fatalf("archived owner read: %v %v", branches, err)
	}
	stub.readErr = apperr.Forbidden("NO_ACCESS", "Access denied.")
	if _, err := s.Branches(ctx, a, r.ID); !errors.Is(err, stub.readErr) {
		t.Fatalf("workspace access bypassed: %v", err)
	}
	public, err := s.PublicRepository(ctx, r.WorkspaceID, r.Name)
	want := delivery.PublicRepository{
		ID: r.ID, WorkspaceID: r.WorkspaceID, Name: r.Name, Description: r.Description, Topics: []string{}, DefaultBranch: r.DefaultBranch,
		Archived: true, ClonePath: "/" + r.WorkspaceID + "/code.git", CreatedAt: now, UpdatedAt: now,
	}
	if diff := cmp.Diff(want, public); err != nil || diff != "" {
		t.Fatalf("public metadata: %v (-want +got)\n%s", err, diff)
	}
	if branches, err := s.PublicBranches(ctx, r.WorkspaceID, r.Name); err != nil || len(branches) != 1 {
		t.Fatalf("archived public read: %v %v", branches, err)
	}
	stub.readErr = nil
	stub.repo.OwnerID = id.NewUser().String()
	_, err = s.Branches(ctx, a, r.ID)
	checkBrowseError(t, err, 404, "REPOSITORY_NOT_FOUND")
	stub.repo = r
	stub.repo.State = "provisioning"
	_, err = s.Branches(ctx, a, r.ID)
	checkBrowseError(t, err, 409, "REPOSITORY_NOT_READY")
	stub.repo = r
	stub.repo.DeletedAt = &now
	_, err = s.Branches(ctx, a, r.ID)
	checkBrowseError(t, err, 404, "REPOSITORY_NOT_FOUND")
	if stub.reads != 2 {
		t.Fatalf("unauthorized host access: %d calls", stub.reads)
	}
}

func TestPublicBrowseConcealsRepository(t *testing.T) {
	t.Parallel()
	r := delivery.Repository{WorkspaceID: id.NewWorkspace().String(), Name: "code", State: "ready", Visibility: "public"}
	stub := &browseStub{repositoryStub: repositoryStub{repo: r}}
	s := delivery.New(stub, nil, stub)
	for _, tc := range []struct {
		ws, name, state, visibility string
		deleted                     *time.Time
		lookups                     int
	}{
		{"bad", r.Name, "ready", "public", nil, 0},
		{r.WorkspaceID, "code.git", "ready", "public", nil, 0},
		{id.NewWorkspace().String(), r.Name, "ready", "public", nil, 1},
		{r.WorkspaceID, "retired", "ready", "public", nil, 1},
		{r.WorkspaceID, r.Name, "provisioning", "public", nil, 1},
		{r.WorkspaceID, r.Name, "ready", "public", new(time.Now()), 1},
		{r.WorkspaceID, r.Name, "ready", "private", nil, 1},
		{r.WorkspaceID, r.Name, "ready", "", nil, 1},
	} {
		stub.repo.State, stub.repo.Visibility, stub.repo.DeletedAt = tc.state, tc.visibility, tc.deleted
		stub.lookups = 0
		_, err := s.PublicBranches(t.Context(), tc.ws, tc.name)
		checkBrowseError(t, err, 404, "REPOSITORY_NOT_FOUND")
		if stub.lookups != tc.lookups || stub.reads != 0 {
			t.Fatalf("unexpected lookup or hosting read for %+v", tc)
		}
	}
	stub.lookupErr = errors.New("store offline")
	_, err := s.PublicBranches(t.Context(), r.WorkspaceID, r.Name)
	checkBrowseError(t, err, 503, "GIT_UNAVAILABLE")
}

func TestBrowseControlErrors(t *testing.T) {
	t.Parallel()
	a := delivery.Scope{User: id.NewUser(), Workspace: id.NewWorkspace()}
	r := delivery.Repository{ID: id.NewRepository(), OwnerID: a.User.String(), WorkspaceID: a.Workspace.String(), Name: "code", State: "ready", Visibility: "public"}
	stub := &browseStub{repositoryStub: repositoryStub{repo: r}}
	s := delivery.New(stub, stub, stub)
	for _, tc := range []struct {
		code           string
		control, panel int
	}{
		{"EMPTY_REPOSITORY", 404, 404}, {"REF_NOT_FOUND", 404, 404}, {"PATH_NOT_FOUND", 404, 404},
		{"NOT_A_FILE", 400, 400}, {"NOT_A_DIRECTORY", 400, 400}, {"INVALID_GIT_REQUEST", 400, 400},
		{"FILE_TOO_LARGE", 413, 400}, {"NO_MERGE_BASE", 409, 409},
		{"UNAVAILABLE", 503, 503}, {"network", 0, 503},
	} {
		stub.hostErr = &gitlocal.Error{Code: tc.code, StatusCode: tc.control, Message: "internal error"}
		if tc.control == 0 {
			stub.hostErr = &net.OpError{Op: "dial", Net: "unix", Err: errors.New("connection refused")}
		}
		expected := tc.code
		if tc.panel == 503 {
			expected = "GIT_UNAVAILABLE"
		}
		branches, err := s.Branches(t.Context(), a, r.ID)
		checkBrowseError(t, err, tc.panel, expected)
		public, err := s.PublicBranches(t.Context(), r.WorkspaceID, r.Name)
		checkBrowseError(t, err, tc.panel, expected)
		if branches != nil || public != nil {
			t.Fatalf("leaked partial output for %s", tc.code)
		}
	}
}

func checkBrowseError(t *testing.T, err error, status int, code string) {
	t.Helper()
	if e, ok := apperr.As(err); !ok || e.HTTPStatus() != status || e.Code != code || e.Message == "internal error" {
		t.Fatalf("got %v, want %d %s", err, status, code)
	}
}
