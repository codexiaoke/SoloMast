package delivery_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

type lifecycleStub struct {
	repositoryStub
	next    delivery.Metadata
	branch  string
	deleted bool
}

func (s *lifecycleStub) Reserve(context.Context, delivery.Repository) (delivery.Repository, error) {
	return s.repo, nil
}

func (s *lifecycleStub) Edit(_ context.Context, r delivery.Repository, _ string, next delivery.Metadata) (delivery.Repository, error) {
	s.next = next
	if next.Name == "retired" {
		return delivery.Repository{}, delivery.NameTaken()
	}
	return r, nil
}

func (s *lifecycleStub) SetDefaultBranch(_ context.Context, _ delivery.Repository, branch string) error {
	s.branch = branch
	return s.hostErr
}

func (s *lifecycleStub) Delete(context.Context, delivery.Repository, string) error {
	s.deleted = true
	return nil
}

func (s *lifecycleStub) Restore(_ context.Context, r delivery.Repository, _, name string) (delivery.Repository, error) {
	r.Name = name
	return r, nil
}

func (s *lifecycleStub) ActiveCredentialCount(context.Context, delivery.Repository) (int64, error) {
	return 2, nil
}

func (s *lifecycleStub) Stats(context.Context, delivery.Repository) (delivery.RepositoryStats, error) {
	return delivery.RepositoryStats{}, s.hostErr
}

func TestLifecycleRules(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	a := delivery.Scope{User: id.NewUser(), Workspace: id.NewWorkspace()}
	repo := id.NewRepository()
	r := delivery.Repository{ID: repo, WorkspaceID: a.Workspace.String(), OwnerID: a.User.String(), State: "ready", Name: "shop", DefaultBranch: "main", Visibility: "private", Description: "example"}
	stub := &lifecycleStub{repositoryStub: repositoryStub{repo: r}}
	s := delivery.New(stub, stub, stub)
	want := func(err error, code string) {
		t.Helper()
		if app, ok := apperr.As(err); !ok || app.Code != code {
			t.Fatalf("got %v, want %s", err, code)
		}
	}
	for _, tc := range []struct {
		patch delivery.RepositoryPatch
		code  string
	}{
		{delivery.RepositoryPatch{}, "INVALID_REPOSITORY"},
		{delivery.RepositoryPatch{Name: new("shop.git")}, "INVALID_REPOSITORY"},
		{delivery.RepositoryPatch{Name: new("retired")}, "REPOSITORY_NAME_TAKEN"},
		{delivery.RepositoryPatch{Description: new(strings.Repeat("界", 1001))}, "INVALID_REPOSITORY"},
		{delivery.RepositoryPatch{Description: new("a\x00b")}, "INVALID_REPOSITORY"},
		{delivery.RepositoryPatch{Homepage: new("javascript:alert(1)")}, "INVALID_HOMEPAGE"},
		{delivery.RepositoryPatch{Homepage: new("not-a-url")}, "INVALID_HOMEPAGE"},
		{delivery.RepositoryPatch{Topics: &[]string{"INVALID SPACE"}}, "INVALID_TOPICS"},
		{delivery.RepositoryPatch{Visibility: new("public")}, "INVALID_VISIBILITY"},
		{delivery.RepositoryPatch{DefaultBranch: new("refs/../bad")}, "INVALID_DEFAULT_BRANCH"},
		{delivery.RepositoryPatch{DefaultBranch: new("next"), Name: new("new")}, "INVALID_DEFAULT_BRANCH"},
	} {
		_, err := s.Edit(ctx, a, repo, tc.patch)
		want(err, tc.code)
	}
	if stub.branch != "" {
		t.Fatal("invalid branch reached host")
	}
	if _, err := s.Edit(ctx, a, repo, delivery.RepositoryPatch{
		Name: new("next"), Description: new(""), Homepage: new("https://solomast.dev"),
		Topics: &[]string{"Go", "self-hosted", "go"},
	}); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(delivery.Metadata{
		Name: "next", Homepage: "https://solomast.dev", Topics: []string{"go", "self-hosted"},
		Visibility: "private", EditDetails: true,
	}, stub.next); diff != "" {
		t.Fatal(diff)
	}
	stub.hostErr = &gitlocal.Error{StatusCode: 409, Code: "GIT_BRANCH_NOT_FOUND"}
	_, err := s.Edit(ctx, a, repo, delivery.RepositoryPatch{DefaultBranch: new("release/v1")})
	want(err, "GIT_BRANCH_NOT_FOUND")
	if stub.branch != "release/v1" {
		t.Fatal("branch validation bypassed host")
	}
	stub.hostErr = &gitlocal.Error{StatusCode: 503}
	preview, err := s.PreviewDeletion(ctx, a, repo)
	if err != nil || preview.ActiveCredentialCount != 2 || preview.Stats != nil {
		t.Fatalf("offline preview: %+v, %v", preview, err)
	}
	stub.hostErr = nil
	stub.repo.ArchivedAt = new(time.Now())
	_, err = s.Edit(ctx, a, repo, delivery.RepositoryPatch{DefaultBranch: new("main")})
	want(err, "REPOSITORY_ARCHIVED")
	_, _, err = s.Issue(ctx, a, repo, "token", "", true, 1)
	want(err, "REPOSITORY_ARCHIVED")
	if _, err := s.Refs(ctx, a, repo); err != nil {
		t.Fatal(err)
	}
	want(s.Delete(ctx, a, repo, "other"), "INVALID_CONFIRMATION")
	if stub.deleted {
		t.Fatal("stale confirmation reached store")
	}
	_, err = s.Restore(ctx, a, repo, nil)
	want(err, "REPOSITORY_NOT_DELETED")
	if err := s.Delete(ctx, a, repo, r.Name); err != nil || !stub.deleted {
		t.Fatalf("confirmed deletion: %v", err)
	}
	stub.repo.DeletedAt = new(time.Now())
	_, err = s.Refs(ctx, a, repo)
	want(err, "REPOSITORY_NOT_FOUND")
	_, _, err = s.Issue(ctx, a, repo, "token", "", true, 1)
	want(err, "REPOSITORY_NOT_FOUND")
	_, err = s.Restore(ctx, a, repo, new("../old"))
	want(err, "INVALID_REPOSITORY")
	if got, err := s.Restore(ctx, a, repo, nil); err != nil || got.Name != r.Name {
		t.Fatalf("restore original path: %+v, %v", got, err)
	}
}

func TestInitializationIdentity(t *testing.T) {
	t.Parallel()
	a := delivery.Scope{User: id.NewUser(), Workspace: id.NewWorkspace()}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: a.Workspace.String(), OwnerID: a.User.String(), State: "provisioning", Name: "shop", DefaultBranch: "main", InitReadme: true, LicenseTemplate: "mit"}
	stub := &lifecycleStub{repositoryStub: repositoryStub{repo: r, hostErr: &gitlocal.Error{StatusCode: 503}}}
	s := delivery.New(stub, stub, stub)
	for _, tc := range []struct {
		name, branch, license string
		readme                bool
		status                int
	}{
		{"shop", "main", "custom", true, 400},
		{"shop", "main", "mit", false, 409},
		{"shop", "main", "apache-2.0", true, 409},
		{"shop", "dev", "mit", true, 409},
		{"other", "main", "mit", true, 409},
		{"shop", "", "mit", true, 503},
	} {
		_, err := s.Create(t.Context(), a, delivery.CreateOptions{Name: tc.name, DefaultBranch: tc.branch, Templates: delivery.Templates{InitReadme: tc.readme, LicenseTemplate: tc.license}})
		if app, ok := apperr.As(err); !ok || app.HTTPStatus() != tc.status {
			t.Fatalf("retry %+v: %v", tc, err)
		}
	}
}
