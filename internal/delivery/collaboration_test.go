package delivery_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

type collaborationStub struct {
	repositoryStub
	grants     []delivery.RepositoryGrant
	rules      []delivery.ProtectionRule
	auditErr   error
	audits     []string
	operations []string
	writes     int
}

func (s *collaborationStub) Grants(context.Context, delivery.Repository, string) ([]delivery.RepositoryGrant, error) {
	return s.grants, nil
}

func (s *collaborationStub) ProtectionRules(context.Context, delivery.Repository) ([]delivery.ProtectionRule, error) {
	return s.rules, nil
}

func (s *collaborationStub) AuditWrite(_ context.Context, _ delivery.Repository, actor, operation, action, result string, _ map[string]any) error {
	s.audits = append(s.audits, actor+" "+action+" "+result)
	s.operations = append(s.operations, operation)
	return s.auditErr
}

func (s *collaborationStub) CreateBranch(context.Context, delivery.Repository, id.UserID, string, string) error {
	s.writes++
	return s.hostErr
}

func TestCollaborationAdmission(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	a := delivery.Scope{User: id.NewUser(), Workspace: id.NewWorkspace()}
	r := delivery.Repository{ID: id.NewRepository(), OwnerID: id.NewUser().String(), WorkspaceID: a.Workspace.String(), State: "ready", DefaultBranch: "main"}
	stub := &collaborationStub{repositoryStub: repositoryStub{repo: r}}
	service := delivery.New(stub, stub, stub)
	create := func() error { return service.CreateBranch(ctx, a, r.ID, "release/next", "main") }
	checkBrowseError(t, create(), 404, "REPOSITORY_NOT_FOUND")
	stub.grants = []delivery.RepositoryGrant{{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, UserID: a.User.String(), SourceKind: delivery.GrantDirect, Role: delivery.RoleViewer}}
	checkBrowseError(t, create(), 403, "GIT_PERMISSION_DENIED")
	stub.repo.ArchivedAt = new(time.Now())
	checkBrowseError(t, create(), 403, "GIT_PERMISSION_DENIED")
	stub.grants[0].ExtraActions = []delivery.RepositoryAction{delivery.ActionWrite}
	checkBrowseError(t, create(), 409, "REPOSITORY_ARCHIVED")
	stub.repo.ArchivedAt = nil
	stub.rules = []delivery.ProtectionRule{{Pattern: "release/**", RequirePullRequest: true, BypassUserIDs: []string{a.User.String()}}, {Pattern: "release/*", DenyDelete: true}}
	checkBrowseError(t, create(), 409, "PULL_REQUEST_REQUIRED")
	checkBrowseError(t, service.DeleteBranch(ctx, a, r.ID, "release/next", strings.Repeat("a", 40)), 409, "DELETE_DENIED")
	checkBrowseError(t, service.DeleteTag(ctx, a, r.ID, "v1", ""), 400, "INVALID_GIT_REQUEST")
	checkBrowseError(t, service.CreateTag(ctx, a, r.ID, delivery.TagMutation{Name: "bad\x00tag"}), 400, "INVALID_GIT_REQUEST")
	if len(stub.audits) != 0 || stub.writes != 0 {
		t.Fatal("rejected input reached the write path")
	}
	stub.rules = stub.rules[:1]
	stub.auditErr = errors.New("audit unavailable")
	if err := create(); !errors.Is(err, stub.auditErr) || stub.writes != 0 {
		t.Fatalf("audit failure admitted write: %v", err)
	}
	stub.auditErr = nil
	stub.audits, stub.operations = nil, nil
	if err := create(); err != nil {
		t.Fatal(err)
	}
	want := []string{a.User.String() + " git.branch.create.requested success", a.User.String() + " git.branch.create success"}
	if diff := cmp.Diff(want, stub.audits); diff != "" {
		t.Fatal(diff)
	}
	if stub.operations[0] == "" || stub.operations[0] != stub.operations[1] || stub.writes != 1 {
		t.Fatalf("unlinked audit: %v", stub.operations)
	}
	stub.grants[0].RevokedAt = new(time.Now())
	checkBrowseError(t, create(), 404, "REPOSITORY_NOT_FOUND")
	if stub.writes != 1 {
		t.Fatal("cached permission survived revocation")
	}
}

func TestCollaborationValidation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	a := delivery.Scope{User: id.NewUser(), Workspace: id.NewWorkspace()}
	r := delivery.Repository{ID: id.NewRepository(), OwnerID: a.User.String(), WorkspaceID: a.Workspace.String(), State: "ready"}
	stub := repositoryStub{repo: r}
	service := delivery.New(stub, stub, stub)
	for _, pattern := range []string{"", "bad\x00pattern", "bad\u3000pattern", "a//b", "x.lock", "refs/heads/main", "../outside", "foo?", "a[bc]", "/main", "**/", strings.Repeat("x", 256)} {
		_, err := service.CreateProtectionRule(ctx, a, r.ID, delivery.ProtectionRulePatch{Pattern: &pattern})
		checkBrowseError(t, err, 400, "INVALID_PROTECTION_RULE")
	}
	for _, patch := range []delivery.ProtectionRulePatch{
		{}, {RequiredApprovals: new(-1)}, {RequiredApprovals: new(21)}, {RequiredChecks: &[]string{"build", "build"}},
		{RequiredChecks: &[]string{" "}}, {BypassUserIDs: &[]string{id.NewRepository()}},
	} {
		_, err := service.UpdateProtectionRule(ctx, a, r.ID, id.NewGitProtectionRule(), patch)
		checkBrowseError(t, err, 400, "INVALID_PROTECTION_RULE")
	}
	user := id.NewUser().String()
	for _, g := range []delivery.RepositoryGrant{
		{UserID: user}, {UserID: user, Role: delivery.RoleAdmin, SourceKind: delivery.GrantOwner},
		{UserID: user, Role: delivery.RoleViewer, SourceID: id.NewProject().String()},
		{UserID: user, Role: delivery.RoleDeveloper, SourceKind: delivery.GrantProject, SourceID: id.NewWorkspace().String()},
		{UserID: user, ExtraActions: []delivery.RepositoryAction{delivery.ActionAdmin, delivery.ActionAdmin}},
		{UserID: user, Role: delivery.RoleDeveloper, ExpiresAt: new(time.Now().Add(-time.Second))},
	} {
		_, err := service.CreateGrant(ctx, a, r.ID, g)
		checkBrowseError(t, err, 400, "INVALID_GIT_GRANT")
	}
	checkBrowseError(t, service.RevokeGrant(ctx, a, r.ID, id.NewGitProtectionRule()), 400, "INVALID_GIT_GRANT")
	checkBrowseError(t, service.DeleteProtectionRule(ctx, a, r.ID, id.NewGitGrant()), 400, "INVALID_PROTECTION_RULE")
}

func TestWriteControlErrors(t *testing.T) {
	t.Parallel()
	a := delivery.Scope{User: id.NewUser(), Workspace: id.NewWorkspace()}
	r := delivery.Repository{ID: id.NewRepository(), OwnerID: a.User.String(), WorkspaceID: a.Workspace.String(), State: "ready"}
	stub := &collaborationStub{repositoryStub: repositoryStub{repo: r}}
	service := delivery.New(stub, stub, stub)
	for _, code := range []string{"REF_CHANGED", "REF_EXISTS", "PROTECTED_DEFAULT_BRANCH", "MERGE_CONFLICT", "EMPTY_COMMIT", "PATH_EXISTS"} {
		stub.hostErr = &gitlocal.Error{StatusCode: 409, Code: code, Message: "private diagnostic"}
		err := service.CreateBranch(t.Context(), a, r.ID, "next", "main")
		checkBrowseError(t, err, 409, code)
		if app, ok := apperr.As(err); !ok || strings.Contains(app.Message, "private diagnostic") {
			t.Fatal("unsafe control message")
		}
	}
}

func TestDelegationUsesLatestActiveAdminExpiry(t *testing.T) {
	t.Parallel()
	actor := id.NewUser().String()
	repo := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), OwnerID: id.NewUser().String()}
	first := time.Now().Add(time.Hour)
	last := first.Add(time.Hour)
	grant := delivery.RepositoryGrant{WorkspaceID: repo.WorkspaceID, RepositoryID: repo.ID, UserID: actor,
		Role: delivery.RoleViewer, ExtraActions: []delivery.RepositoryAction{delivery.ActionAdmin}, SourceKind: delivery.GrantDirect, ExpiresAt: &first}
	later, revoked, permanentRead := grant, grant, grant
	later.ExpiresAt = &last
	revoked.ExpiresAt, revoked.RevokedAt = nil, new(time.Now())
	permanentRead.ExpiresAt, permanentRead.ExtraActions = nil, nil
	store := &collaborationStub{grants: []delivery.RepositoryGrant{grant, revoked, permanentRead, later}}
	input := delivery.RepositoryGrant{Role: delivery.RoleViewer, UserID: id.NewUser().String(), ExpiresAt: &last}
	if err := delivery.CheckGrantDelegation(t.Context(), store, repo, actor, input); err != nil {
		t.Fatal(err)
	}
	input.ExpiresAt = nil
	checkBrowseError(t, delivery.CheckGrantDelegation(t.Context(), store, repo, actor, input), 403, "FORBIDDEN")
	store.grants[3].ExpiresAt = nil
	if err := delivery.CheckGrantDelegation(t.Context(), store, repo, actor, input); err != nil {
		t.Fatal(err)
	}
}
