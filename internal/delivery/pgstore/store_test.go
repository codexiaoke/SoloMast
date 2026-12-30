package pgstore_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func TestRepositoryLifecycle(t *testing.T) {
	t.Parallel()
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	ws, owner, actor := id.NewWorkspace().String(), id.NewUser().String(), id.NewUser().String()
	exec("INSERT INTO access.workspaces (id, slug, name, kind) VALUES ($1, 'git', 'Git', 'team')", ws)
	exec("INSERT INTO access.users (id, username, password_hash, role) VALUES ($1, 'owner', '-', 'member'), ($2, 'actor', '-', 'member')", owner, actor)
	exec("INSERT INTO access.workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'owner'), ($1, $3, 'member')", ws, owner, actor)

	var audits []access.AuditEntry
	var auditErr error
	store := pgstore.New(pool, func(_ context.Context, _ pgx.Tx, entry access.AuditEntry) error {
		if auditErr != nil {
			return auditErr
		}
		audits = append(audits, entry)
		return nil
	})
	input := delivery.Repository{WorkspaceID: ws, ID: id.NewRepository(), OwnerID: owner, Name: "shop", DefaultBranch: "main"}
	r, err := store.Reserve(ctx, input)
	if err != nil || r.State != "provisioning" || r.ID != input.ID || r.Visibility != "private" {
		t.Fatalf("reserve: %+v, %v", r, err)
	}
	input.ID = id.NewRepository()
	retry, err := store.Reserve(ctx, input)
	if err != nil || retry != r {
		t.Fatalf("retry: %+v, %v", retry, err)
	}
	if err := store.Publish(ctx, r); err != nil {
		t.Fatal(err)
	}
	r, err = store.SetVisibility(ctx, r, "public")
	if err != nil || r.State != "ready" || r.Visibility != "public" {
		t.Fatalf("visibility: %+v, %v", r, err)
	}

	issue := func(fp string, write bool, expiry time.Time) delivery.Credential {
		t.Helper()
		c := delivery.Credential{ID: id.NewGitCredential(), Kind: "token", Fingerprint: fp, Writable: write, ExpiresAt: expiry}
		if err := store.Issue(ctx, r, c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	valid := time.Now().Add(time.Hour)
	read := issue("read", false, valid)
	write := issue("write", true, valid)
	expired := issue("expired", true, time.Now().Add(-time.Hour))
	var user string
	if err := pool.QueryRow(ctx, "SELECT user_id FROM delivery.repository_credentials WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, r.ID, write.ID).Scan(&user); err != nil || user != owner {
		t.Fatalf("issued to %q, want %q: %v", user, owner, err)
	}
	check := func(c delivery.Credential, writing bool, wantUser string) {
		t.Helper()
		got, err := store.Authorize(ctx, r, c.Kind, c.Fingerprint, writing)
		var want delivery.AuthorizedCredential
		if wantUser != "" {
			want = delivery.AuthorizedCredential{ID: c.ID, UserID: wantUser}
		}
		if err != nil || got != want {
			t.Fatalf("authorize %s writing=%t: got %+v, %v, want %+v", c.ID, writing, got, err, want)
		}
	}
	check(read, false, owner)
	check(read, true, "")
	check(write, true, owner)
	check(expired, false, "")
	if err := store.Revoke(ctx, r, read.ID); err != nil {
		t.Fatal(err)
	}
	check(read, false, "")

	// A distinct fixture principal catches accidental authorization or auditing via the repository owner.
	exec("UPDATE delivery.repository_credentials SET user_id=$4 WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, r.ID, write.ID, actor)
	check(write, true, actor)
	exec("UPDATE access.users SET is_active=false WHERE id=$1", actor)
	check(write, false, "")
	exec("UPDATE access.users SET is_active=true WHERE id=$1", actor)
	check(write, true, actor)
	push := delivery.Push{
		ID: id.NewOperation().String(), CredentialID: write.ID, ActorID: actor, Protocol: "token",
		Changes: []delivery.Change{{Ref: "refs/heads/main", Old: strings.Repeat("0", 64), New: strings.Repeat("a", 64)}},
	}
	if err := store.BeginPush(ctx, r, push); err != nil {
		t.Fatal(err)
	}
	exec("DELETE FROM access.workspace_members WHERE workspace_id=$1 AND user_id=$2", ws, actor)
	check(write, true, "")
	pending, err := store.PendingPush(ctx, r)
	if err != nil || !cmp.Equal(push, pending) {
		t.Fatalf("pending: %v, diff: %s", err, cmp.Diff(push, pending))
	}
	auditErr = errors.New("audit unavailable")
	if err := store.FinishPush(ctx, r, pending, pending.Changes); !errors.Is(err, auditErr) {
		t.Fatalf("finish without audit: %v", err)
	}
	auditErr = nil
	pending, err = store.PendingPush(ctx, r)
	if err != nil || pending.ID != push.ID {
		t.Fatalf("lost pending receipt on rollback: %+v, %v", pending, err)
	}
	for range 2 {
		if err := store.FinishPush(ctx, r, pending, pending.Changes); err != nil {
			t.Fatal(err)
		}
	}
	if p, err := store.PendingPush(ctx, r); err != nil || p.ID != "" {
		t.Fatalf("pending after finish: %+v, %v", p, err)
	}
	var actions []string
	for _, entry := range audits {
		actions = append(actions, entry.Action)
		want := owner
		if entry.Action == "git.push" {
			want = actor
			if entry.OperationID.String() != push.ID {
				t.Errorf("push audit operation: %s", entry.OperationID)
			}
		}
		if entry.ActorID.String() != want || entry.WorkspaceID.String() != ws || entry.TargetID != r.ID {
			t.Errorf("unexpected audit identity: %+v", entry)
		}
	}
	expected := []string{"git.create", "git.visibility", "git.credential.issue", "git.credential.issue", "git.credential.issue", "git.credential.revoke", "git.push"}
	if diff := cmp.Diff(expected, actions); diff != "" {
		t.Fatal(diff)
	}
}
