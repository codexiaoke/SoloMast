package pgstore_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func TestRepositoryPolicySerialization(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := pgdb.OpenTestPool(t)
	ws, owner, actor, other := id.NewWorkspace().String(), id.NewUser().String(), id.NewUser().String(), id.NewUser().String()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO access.workspaces (id,slug,name,kind) VALUES ($1,'policy','Policy','team')", ws)
	exec("INSERT INTO access.users (id,username,password_hash,role) VALUES ($1,'owner','-','member'),($2,'actor','-','member'),($3,'other','-','member')", owner, actor, other)
	exec("INSERT INTO access.workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'owner'),($1,$3,'member'),($1,$4,'member')", ws, owner, actor, other)
	locked, release := make(chan struct{}), make(chan struct{})
	store := pgstore.New(pool, func(ctx context.Context, _ pgx.Tx, e access.AuditEntry) error {
		if e.Action == "git.grant.revoke" {
			close(locked)
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	require := func(err error, code string) {
		t.Helper()
		if code == "" && err == nil {
			return
		}
		if app, ok := apperr.As(err); !ok || app.Code != code {
			t.Fatalf("want %q, got %v", code, err)
		}
	}
	repo, err := store.Reserve(ctx, delivery.Repository{ID: id.NewRepository(), WorkspaceID: ws, OwnerID: owner, Name: "policy", DefaultBranch: "main"})
	require(err, "")
	require(store.Publish(ctx, repo, owner), "")
	load := func() delivery.Repository {
		t.Helper()
		r, err := store.ByID(ctx, ws, repo.ID)
		require(err, "")
		return r
	}
	snapshot := load()
	grant := delivery.RepositoryGrant{ID: id.NewGitGrant(), UserID: actor, Role: delivery.RoleAdmin, SourceKind: delivery.GrantDirect, ExtraActions: []delivery.RepositoryAction{}}
	require(store.CreateGrant(ctx, snapshot, owner, grant), "")
	before := load()
	if before.PolicyVersion != snapshot.PolicyVersion+1 {
		t.Fatal("grant did not advance policy")
	}
	// The revoke owns the repository row, but its new policy is not visible to panel reads yet.
	revoke := make(chan error, 1)
	go func() { revoke <- store.RevokeGrant(ctx, before, owner, grant.ID) }()
	select {
	case <-locked:
	case err := <-revoke:
		t.Fatalf("early revoke: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stale := load()
	perms, err := delivery.RepositoryPermissions(ctx, store, stale, actor)
	if err != nil || !perms[delivery.ActionPublish] || !perms[delivery.ActionAdmin] {
		t.Fatal(perms, err)
	}
	publish := make(chan error, 1)
	go func() {
		_, err := store.Edit(ctx, stale, actor, delivery.Metadata{Name: stale.Name, Visibility: "public"})
		publish <- err
	}()
	select {
	case err := <-publish:
		t.Fatalf("publish bypassed the pending revocation: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	require(<-revoke, "")
	require(<-publish, "FORBIDDEN")
	require(store.Delete(ctx, stale, actor), "FORBIDDEN")
	_, err = store.SetArchived(ctx, stale, actor, true)
	require(err, "FORBIDDEN")
	_, err = store.Edit(ctx, stale, owner, delivery.Metadata{Name: stale.Name, Visibility: "public"})
	require(err, "POLICY_CHANGED")
	rule := delivery.ProtectionRule{ID: id.NewGitProtectionRule(), Pattern: "main", RequiredChecks: []string{}, BypassUserIDs: []string{}}
	_, err = store.CreateProtectionRule(ctx, stale, actor, rule)
	require(err, "FORBIDDEN")
	current := load()
	if current.Visibility != "private" || current.DeletedAt != nil || current.PolicyVersion != before.PolicyVersion+1 {
		t.Fatal(current)
	}
	_, err = store.CreateProtectionRule(ctx, current, owner, rule)
	require(err, "")
	preflight := load()
	p, err := store.CreatePullRequest(ctx, preflight, delivery.PullRequest{ID: id.NewPullRequest(), Title: "Review", AuthorID: owner, State: "open", SourceBranch: "topic", TargetBranch: "main",
		CurrentRevision: delivery.PullRevision{ID: id.NewPullRevision(), RevisionNumber: 1, HeadOID: strings.Repeat("a", 40), BaseOID: strings.Repeat("b", 40)}})
	require(err, "")
	decision := delivery.EvaluatePullRequestMerge([]delivery.ProtectionRule{rule}, delivery.PRMergePolicyInput{TargetBranch: p.TargetBranch, HeadOID: p.CurrentRevision.HeadOID, State: p.State, Strategy: delivery.MergeCommit, Mergeable: true})
	if !decision.Allowed {
		t.Fatal(decision)
	}
	_, err = store.UpdateProtectionRule(ctx, preflight, owner, rule.ID, delivery.ProtectionRulePatch{RequiredApprovals: new(2)})
	require(err, "")
	require(store.BeginPRMerge(ctx, preflight, p, owner, id.NewOperation().String(), delivery.MergeCommit), "POLICY_CHANGED")
	require(store.BeginPRMerge(ctx, load(), p, actor, id.NewOperation().String(), delivery.MergeCommit), "FORBIDDEN")
	require(store.DeleteProtectionRule(ctx, load(), owner, rule.ID), "")
	if load().PolicyVersion != current.PolicyVersion+3 {
		t.Fatal("missing rule version increment")
	}

	expiry := time.Now().UTC().Truncate(time.Second).Add(time.Hour)
	grant.ID, grant.Role, grant.ExtraActions, grant.ExpiresAt = id.NewGitGrant(), delivery.RoleViewer, []delivery.RepositoryAction{delivery.ActionAdmin}, &expiry
	require(store.CreateGrant(ctx, load(), owner, grant), "")
	current = load()
	// Bypass service validation to exercise the independent transaction check.
	for _, g := range []delivery.RepositoryGrant{
		{UserID: actor, Role: delivery.RoleViewer, ExpiresAt: &expiry},
		{UserID: other, Role: delivery.RoleAdmin, ExpiresAt: &expiry},
		{UserID: other, Role: delivery.RoleViewer, ExtraActions: []delivery.RepositoryAction{delivery.ActionPublish}, ExpiresAt: &expiry},
		{UserID: other, Role: delivery.RoleViewer},
		{UserID: other, Role: delivery.RoleViewer, ExpiresAt: new(expiry.Add(time.Hour))},
	} {
		g.ID, g.SourceKind = id.NewGitGrant(), delivery.GrantDirect
		require(store.CreateGrant(ctx, current, actor, g), "FORBIDDEN")
	}
	require(store.CreateGrant(ctx, current, actor, delivery.RepositoryGrant{ID: id.NewGitGrant(), SourceKind: delivery.GrantDirect, Role: delivery.RoleViewer, UserID: other, ExpiresAt: &expiry, ExtraActions: []delivery.RepositoryAction{}}), "")
	current = load()
	exec("UPDATE delivery.repository_grants SET expires_at=clock_timestamp() WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, current.ID, grant.ID)
	require(store.Delete(ctx, current, actor), "FORBIDDEN")
	exec("UPDATE access.users SET is_active=false WHERE id=$1", owner)
	require(store.Delete(ctx, current, owner), "FORBIDDEN")
}
