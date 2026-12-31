package pgstore_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore"
	"solomast/internal/migrations"
	"solomast/internal/platform/apperr"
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
	if err != nil || !cmp.Equal(retry, r) {
		t.Fatalf("retry: %+v, %v", retry, err)
	}
	if err := store.Publish(ctx, r, owner); err != nil {
		t.Fatal(err)
	}
	r, err = store.ByID(ctx, ws, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	r, err = store.Edit(ctx, r, owner, delivery.Metadata{Name: r.Name, Visibility: "public"})
	if err != nil || r.State != "ready" || r.Visibility != "public" {
		t.Fatalf("visibility: %+v, %v", r, err)
	}

	issue := func(fp string, write bool, expiry time.Time) delivery.Credential {
		t.Helper()
		c := delivery.Credential{ID: id.NewGitCredential(), Kind: "token", Fingerprint: fp, Writable: write, ExpiresAt: expiry}
		if err := store.Issue(ctx, r, owner, c); err != nil {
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
	if err := store.Revoke(ctx, r, owner, true, read.ID); err != nil {
		t.Fatal(err)
	}
	check(read, false, "")

	// A distinct fixture principal catches accidental authorization or auditing via the repository owner.
	exec("UPDATE delivery.repository_credentials SET user_id=$4 WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, r.ID, write.ID, actor)
	check(write, true, "")
	exec("INSERT INTO delivery.repository_grants (id,workspace_id,repository_id,user_id,role,source_kind,created_by) VALUES ($1,$2,$3,$4,'developer','direct',$5)", id.NewGitGrant(), ws, r.ID, actor, owner)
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
	assertPushEvents := func(want int) {
		t.Helper()
		var got int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM delivery.webhook_outbox
			WHERE workspace_id=$1 AND repository_id=$2 AND event_id=$3 AND event_type='push'`, ws, r.ID, push.ID).Scan(&got)
		if err != nil || got != want {
			t.Fatalf("push outbox count = %d, want %d: %v", got, want, err)
		}
	}
	assertPushEvents(0)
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
	assertPushEvents(1)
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

func TestRepositoryPathsAndRevocation(t *testing.T) {
	t.Parallel()
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	db := pgdb.OpenStdDB(pool)
	t.Cleanup(func() { _ = db.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	ws, owner, repo := id.NewWorkspace().String(), id.NewUser().String(), id.NewRepository()
	exec("INSERT INTO access.workspaces (id, slug, name, kind) VALUES ($1, 'git', 'Git', 'team')", ws)
	exec("INSERT INTO access.users (id, username, password_hash, role) VALUES ($1, 'owner', '-', 'member')", owner)
	exec("INSERT INTO access.workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'owner')", ws, owner)
	exec("INSERT INTO delivery.repositories (id, workspace_id, owner_id, name, default_branch, state) VALUES ($1, $2, $3, 'old', 'main', 'ready')", repo, ws, owner)
	// Duplicate registrations existed before the partial unique index, including newer expired keys.
	live := id.NewGitCredential()
	exec(`INSERT INTO delivery.repository_credentials
        (id,workspace_id,repository_id,user_id,kind,fingerprint,expires_at,created_at) VALUES
        ($4,$1,$2,$3,'ssh','legacy',now()+interval '1 day',now()-interval '3 days'),
        ($5,$1,$2,$3,'ssh','legacy',now()+interval '1 day',now()-interval '2 days'),
        ($6,$1,$2,$3,'ssh','legacy',now()-interval '1 hour',now()-interval '1 day')`, ws, repo, owner, id.NewGitCredential(), live, id.NewGitCredential())
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	var kept string
	if err := pool.QueryRow(ctx, `SELECT string_agg(id,',') FROM delivery.repository_credentials WHERE workspace_id=$1 AND repository_id=$2 AND revoked_at IS NULL`, ws, repo).Scan(&kept); err != nil || kept != live {
		t.Fatalf("migration kept %q: %v", kept, err)
	}
	exec("UPDATE delivery.repository_credentials SET revoked_at=now() WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, repo, live)
	var actions []string
	var failAudit bool
	store := pgstore.New(pool, func(_ context.Context, _ pgx.Tx, entry access.AuditEntry) error {
		if failAudit {
			return errors.New("audit unavailable")
		}
		actions = append(actions, entry.Action)
		return nil
	})
	r, err := store.ByName(ctx, ws, "old")
	if err != nil || r.ID != repo || r.UpdatedAt.IsZero() || r.DeletedAt != nil || r.ArchivedAt != nil || r.Description != "" {
		t.Fatalf("migration did not backfill path and defaults: %+v %v", r, err)
	}
	denied := func(name string) {
		t.Helper()
		if _, err := store.ByName(ctx, ws, name); err == nil {
			t.Fatalf("resolved retired path %q", name)
		}
		_, err := store.Reserve(ctx, delivery.Repository{ID: id.NewRepository(), WorkspaceID: ws, OwnerID: owner, Name: name, DefaultBranch: "main"})
		if problem, ok := apperr.As(err); !ok || problem.Code != "REPOSITORY_NAME_TAKEN" {
			t.Fatalf("retired path %q: %v", name, err)
		}
	}
	stale := r
	r, err = store.Edit(ctx, r, owner, delivery.Metadata{Name: "current", Visibility: "public", Description: "new"})
	if err != nil {
		t.Fatal(err)
	}
	denied("old")
	if _, err := store.Edit(ctx, r, owner, delivery.Metadata{Name: "old", Visibility: "private"}); err == nil {
		t.Fatal("reclaimed a retired path by renaming")
	}
	if err := store.Delete(ctx, stale, owner); err == nil {
		t.Fatal("stale delete succeeded after rename")
	}
	cred := delivery.Credential{ID: id.NewGitCredential(), Kind: "ssh", Fingerprint: "fp", Writable: true, ExpiresAt: time.Now().Add(time.Hour)}
	if err := store.Issue(ctx, r, owner, cred); err != nil {
		t.Fatal(err)
	}
	expired := cred
	expired.Fingerprint = "expired"
	expired.ID, expired.ExpiresAt = id.NewGitCredential(), time.Now().Add(-time.Hour)
	if err := store.Issue(ctx, r, owner, expired); err != nil {
		t.Fatal(err)
	}
	if count, err := store.ActiveCredentialCount(ctx, r); err != nil || count != 1 {
		t.Fatalf("active credentials: %d %v", count, err)
	}
	check := func(snapshot delivery.Repository, write, want bool) {
		t.Helper()
		got, err := store.Authorize(ctx, snapshot, cred.Kind, cred.Fingerprint, write)
		if err != nil || (got.ID == cred.ID) != want {
			t.Fatalf("authorize write=%v: %+v, %v", write, got, err)
		}
	}
	check(stale, true, false)
	check(r, true, true)
	session := r
	r, err = store.SetArchived(ctx, r, owner, true)
	if err != nil || r.ArchivedAt == nil {
		t.Fatalf("archive: %+v, %v", r, err)
	}
	check(session, false, true)
	check(session, true, false)
	if err := store.SetDefaultBranch(ctx, r, owner, "other"); err == nil {
		t.Fatal("archived branch changed")
	}
	if err := store.Issue(ctx, session, owner, delivery.Credential{ID: id.NewGitCredential(), Kind: "token", Fingerprint: "extra", ExpiresAt: cred.ExpiresAt}); err == nil {
		t.Fatal("credential issued during archive")
	}
	r, err = store.SetArchived(ctx, r, owner, false)
	if err != nil {
		t.Fatal(err)
	}
	check(session, true, true)
	failAudit = true
	if err := store.Delete(ctx, r, owner); err == nil {
		t.Fatal("deleted without audit")
	}
	failAudit = false
	if _, err := store.ByName(ctx, ws, r.Name); err != nil {
		t.Fatalf("path lost on audit rollback: %v", err)
	}
	check(session, true, true)
	if err := store.Delete(ctx, r, owner); err != nil {
		t.Fatal(err)
	}
	denied(r.Name)
	check(session, false, false)
	check(session, true, false)
	if creds, err := store.Credentials(ctx, r, owner, true); err != nil || len(creds) != 0 {
		t.Fatalf("credentials after deletion: %v, %v", creds, err)
	}
	r, err = store.ByID(ctx, ws, repo)
	if err != nil || r.DeletedAt == nil {
		t.Fatalf("missing tombstone: %+v, %v", r, err)
	}
	if _, err := store.Restore(ctx, r, owner, "old"); err == nil {
		t.Fatal("restored to an earlier retired path")
	}
	r, err = store.Restore(ctx, r, owner, "recovered")
	if err != nil || r.Name != "recovered" || r.Visibility != "private" || r.DeletedAt != nil {
		t.Fatalf("restore: %+v, %v", r, err)
	}
	check(r, false, false)
	denied("current")
	want := []string{"git.rename", "git.credential.issue", "git.credential.issue", "git.archive.requested", "git.archive", "git.unarchive.requested", "git.unarchive", "git.delete", "git.restore"}
	if diff := cmp.Diff(want, actions); diff != "" {
		t.Fatal(diff)
	}

	// Pause issuance before commit. Deletion must wait on the same repository
	// row and see the newly committed credential when revoking the whole set.
	issued := make(chan struct{})
	release := make(chan struct{})
	concurrent := pgstore.New(pool, func(ctx context.Context, _ pgx.Tx, entry access.AuditEntry) error {
		if entry.Action == "git.credential.issue" {
			close(issued)
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	cred.ID = id.NewGitCredential()
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	issueResult, deleteResult := make(chan error, 1), make(chan error, 1)
	go func() { issueResult <- concurrent.Issue(runCtx, r, owner, cred) }()
	select {
	case err := <-issueResult:
		t.Fatalf("early issue: %v", err)
	case <-issued:
	}
	go func() { deleteResult <- concurrent.Delete(runCtx, r, owner) }()
	select {
	case err := <-deleteResult:
		close(release)
		issueErr := <-issueResult
		t.Fatalf("delete skipped issuance lock: %v (issue: %v)", err, issueErr)
	case <-time.After(100 * time.Millisecond):
		close(release)
	}
	if err := errors.Join(<-issueResult, <-deleteResult); err != nil {
		t.Fatal(err)
	}
	if creds, err := store.Credentials(ctx, r, owner, true); err != nil || len(creds) != 0 {
		t.Fatalf("concurrent credential survived: %v, %v", creds, err)
	}
}

func TestPullRequestTransactions(t *testing.T) {
	t.Parallel()
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	ws, owner, repo := id.NewWorkspace().String(), id.NewUser().String(), id.NewRepository()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO access.workspaces (id, slug, name, kind) VALUES ($1,'pr','PR','team')", []any{ws}},
		{"INSERT INTO access.users (id, username, password_hash, role) VALUES ($1,'owner','-','member')", []any{owner}},
		{"INSERT INTO access.workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'owner')", []any{ws, owner}},
		{"INSERT INTO delivery.repositories (id,workspace_id,owner_id,name,default_branch,state) VALUES ($1,$2,$3,'pr','main','ready')", []any{repo, ws, owner}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}
	unavailable := errors.New("audit offline")
	fail := true
	store := pgstore.New(pool, func(_ context.Context, _ pgx.Tx, _ access.AuditEntry) error {
		if fail {
			return unavailable
		}
		return nil
	})
	r, err := store.ByID(ctx, ws, repo)
	if err != nil {
		t.Fatal(err)
	}
	create := func(branch string) (delivery.PullRequest, error) {
		return store.CreatePullRequest(ctx, r, delivery.PullRequest{ID: id.NewPullRequest(), Title: "Propose", State: "open", AuthorID: owner, SourceBranch: branch, TargetBranch: "main",
			CurrentRevision: delivery.PullRevision{ID: id.NewPullRevision(), RevisionNumber: 1, HeadOID: strings.Repeat("a", 40), BaseOID: strings.Repeat("b", 40), MergeBaseOID: strings.Repeat("b", 40)}})
	}
	if _, err = create("a"); !errors.Is(err, unavailable) {
		t.Fatalf("audit failure: %v", err)
	}
	fail = false
	queueErr := errors.New("notify unavailable")
	store.BindWebhookOutboxQueue(func(context.Context, pgx.Tx, string, string) error { return queueErr })
	if _, err = create("a"); !errors.Is(err, queueErr) {
		t.Fatalf("outbox enqueue failure: %v", err)
	}
	store.BindWebhookOutboxQueue(nil)
	var events int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM delivery.webhook_outbox WHERE workspace_id=$1 AND repository_id=$2", ws, repo).Scan(&events); err != nil || events != 0 {
		t.Fatalf("outbox survived rollback: %d %v", events, err)
	}
	type outcome struct {
		p   delivery.PullRequest
		err error
	}
	results := make(chan outcome, 3)
	for _, branch := range []string{"a", "a", "b"} {
		go func() {
			p, err := create(branch)
			results <- outcome{p, err}
		}()
	}
	numbers := map[int32]bool{}
	duplicates := 0
	for range 3 {
		got := <-results
		if got.err == nil {
			numbers[got.p.Number] = true
			continue
		}
		if problem, ok := apperr.As(got.err); ok && problem.Code == "PULL_REQUEST_EXISTS" {
			duplicates++
		} else {
			t.Errorf("create: %v", got.err)
		}
	}
	if !numbers[1] || !numbers[2] || duplicates != 1 {
		t.Fatalf("numbers %v, duplicates %d", numbers, duplicates)
	}
	after, err := store.ByID(ctx, ws, repo)
	if err != nil || !after.UpdatedAt.Equal(r.UpdatedAt) {
		t.Fatalf("PR creation invalidated repository metadata: %+v %v", after, err)
	}
	p, err := store.PullRequest(ctx, r, 1)
	if err != nil {
		t.Fatal(err)
	}
	other := r
	other.WorkspaceID = id.NewWorkspace().String()
	if _, err = store.PullRequest(ctx, other, 1); err == nil {
		t.Fatal("PR leaked to another workspace")
	}
	v := delivery.PRReviewEntry{ID: id.NewPRReview(), ReviewerID: owner, RevisionID: p.CurrentRevision.ID, HeadOID: p.CurrentRevision.HeadOID, State: "approved"}
	fence := func(op string) {
		t.Helper()
		if _, e := pool.Exec(ctx, "UPDATE delivery.repositories SET restore_operation_id=$3 WHERE workspace_id=$1 AND id=$2", ws, repo, op); e != nil {
			t.Fatal(e)
		}
	}
	fence(id.NewOperation().String())
	_, reviewErr := store.SubmitPRReview(ctx, r, p, v)
	_, createErr := create("during-restore")
	for _, e := range []error{reviewErr, createErr, store.Issue(ctx, r, owner, delivery.Credential{})} {
		if problem, ok := apperr.As(e); !ok || problem.Code != "REPOSITORY_RESTORING" {
			t.Fatalf("writer bypassed restore fence: %v", e)
		}
	}
	fence("")
	if _, err = store.SubmitPRReview(ctx, r, p, v); err != nil {
		t.Fatal(err)
	}
	op := id.NewOperation().String()
	if err = store.BeginPRMerge(ctx, r, p, owner, op, delivery.MergeCommit); err == nil {
		t.Fatal("merge used stale review facts")
	}
	p, err = store.PullRequest(ctx, r, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.BeginPRMerge(ctx, r, p, owner, op, delivery.MergeCommit); err != nil {
		t.Fatal(err)
	}
	if err = store.DismissPRReview(ctx, r, p, owner, v.ID, true); err == nil {
		t.Fatal("review changed during Git I/O")
	}
	if _, err = store.UpdatePullRequest(ctx, r, owner, p, false, false, p.State); err == nil {
		t.Fatal("metadata changed during Git I/O")
	}
	if _, err = store.FinishPRMerge(ctx, r, p, owner, id.NewOperation().String(), nil); err == nil {
		t.Fatal("wrong operation released reservation")
	}
	if _, err = store.FinishPRMerge(ctx, r, p, owner, op, nil); err != nil {
		t.Fatal(err)
	}
	op = id.NewOperation().String()
	if err = store.BeginPRMerge(ctx, r, p, owner, op, delivery.MergeCommit); err != nil {
		t.Fatal(err)
	}
	pending, err := store.PullRequest(ctx, r, p.Number)
	if err != nil || pending.MergeOperationID != op || pending.MergeCandidate != nil {
		t.Fatal(pending, err)
	}
	result := &delivery.MergeResult{Strategy: delivery.MergeCommit, ResultOID: strings.Repeat("c", 40), HeadOID: p.CurrentRevision.HeadOID, BaseOID: p.CurrentRevision.BaseOID, TargetBranch: p.TargetBranch}
	req := delivery.MergeRequest{OperationID: op, PullRequestID: p.ID, SourceBranch: p.SourceBranch, PolicyVersion: r.PolicyVersion}
	if _, err = pool.Exec(ctx, "UPDATE delivery.repositories SET policy_version=policy_version+1 WHERE workspace_id=$1 AND id=$2", ws, repo); err != nil {
		t.Fatal(err)
	}
	if problem, ok := apperr.As(store.RecordPRMergeCandidate(ctx, r, owner, req, *result)); !ok || problem.Code != "POLICY_CHANGED" {
		t.Fatalf("late policy change: %v", problem)
	}
	r, err = store.ByID(ctx, ws, repo)
	if err != nil {
		t.Fatal(err)
	}
	req.PolicyVersion = r.PolicyVersion
	if err = store.RecordPRMergeCandidate(ctx, r, owner, req, *result); err != nil {
		t.Fatal(err)
	}
	if _, err = store.FinishPRMerge(ctx, r, pending, owner, op, nil); err == nil {
		t.Fatal("stale recovery released a newly admitted writer")
	}
	mismatch := *result
	mismatch.ResultOID = strings.Repeat("d", 40)
	if err = store.RecordPRMergeCandidate(ctx, r, owner, req, mismatch); err == nil {
		t.Fatal("duplicate writer overwrote the candidate")
	}
	if _, err = store.FinishPRMerge(ctx, r, p, owner, op, &mismatch); err == nil {
		t.Fatal("unexpected receipt accepted")
	}
	fail = true
	if _, err = store.FinishPRMerge(ctx, r, p, owner, op, result); !errors.Is(err, unavailable) {
		t.Fatalf("lost audit failure: %v", err)
	}
	if snapshot, err := store.PullRequest(ctx, r, 1); err != nil || snapshot.State != "open" {
		t.Fatalf("unaudited merge: %+v %v", snapshot, err)
	}
	fail = false
	if m, err := store.FinishPRMerge(ctx, r, p, owner, op, result); err != nil || m.State != "merged" {
		t.Fatalf("completion: %+v %v", m, err)
	}
}

func TestForkMigrationBackfillsSameRepository(t *testing.T) {
	t.Parallel()
	ctx, pool := t.Context(), pgdb.OpenTestPool(t)
	db := pgdb.OpenStdDB(pool)
	t.Cleanup(func() { _ = db.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.DownTo(ctx, 20); err != nil {
		t.Fatal(err)
	}
	ws, owner, repo := id.NewWorkspace().String(), id.NewUser().String(), id.NewRepository()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO access.workspaces (id, slug, name, kind) VALUES ($1,'fork','Fork','team')", ws)
	exec("INSERT INTO access.users (id, username, password_hash, role) VALUES ($1,'owner','-','member')", owner)
	exec("INSERT INTO delivery.repositories (id,workspace_id,owner_id,name,default_branch,state) VALUES ($1,$2,$3,'upstream','main','ready')", repo, ws, owner)
	exec(`INSERT INTO delivery.pull_requests (id,workspace_id,repository_id,number,author_id,title,state,source_branch,target_branch,head_oid,base_oid)
        VALUES ($1,$2,$3,1,$4,'before migration','open','topic','main','a','b')`, id.NewPullRequest(), ws, repo, owner)
	if err = migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	store := pgstore.New(pool, nil)
	target, err := store.ByID(ctx, ws, repo)
	if err != nil || target.ForkParentRepositoryID != nil || target.ForkPrivateUpstream {
		t.Fatal(target, err)
	}
	pulls, err := store.ListPullRequests(ctx, target, delivery.PullFilter{Limit: 10})
	if err != nil || len(pulls) != 1 || pulls[0].SourceWorkspaceID != ws || pulls[0].SourceRepositoryID != repo || pulls[0].ConfirmPublicContribution {
		t.Fatal(pulls, err)
	}
	for n, name := range []string{"fork-a", "fork-b"} {
		fork := id.NewRepository()
		exec(`INSERT INTO delivery.repositories (id,workspace_id,owner_id,name,default_branch,state,fork_parent_workspace_id,fork_parent_repository_id,fork_private_upstream)
            VALUES ($1,$2,$3,$4,'main','ready',$2,$5,true)`, fork, ws, owner, name, repo)
		exec(`INSERT INTO delivery.pull_requests (id,workspace_id,repository_id,number,author_id,title,state,source_branch,target_branch,head_oid,base_oid,source_workspace_id,source_repository_id)
            VALUES ($1,$2,$3,$4,$5,'after migration','open','topic','main','a','b',$2,$6)`, id.NewPullRequest(), ws, repo, n+2, owner, fork)
		if _, err := pool.Exec(ctx, "UPDATE delivery.repositories SET visibility='public' WHERE workspace_id=$1 AND id=$2", ws, fork); err == nil {
			t.Fatal("database allowed a private-origin fork to become public")
		}
	}
	pulls, err = store.ListPullRequests(ctx, target, delivery.PullFilter{Limit: 10, PublicOnly: true})
	if err != nil || len(pulls) != 1 || pulls[0].Number != 1 {
		t.Fatal(pulls, err)
	}
}

func TestReleaseAndWebhookTransactions(t *testing.T) {
	t.Parallel()
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	ws, owner, member := id.NewWorkspace().String(), id.NewUser().String(), id.NewUser().String()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO access.workspaces (id,slug,name,kind) VALUES ($1,'events','Events','team')", ws)
	exec("INSERT INTO access.users (id,username,password_hash,role) VALUES ($1,'owner','-','member'),($2,'member','-','member')", owner, member)
	exec("INSERT INTO access.workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'owner'),($1,$3,'member')", ws, owner, member)
	var failAudit bool
	unavailable := errors.New("unavailable")
	store := pgstore.New(pool, func(_ context.Context, _ pgx.Tx, entry access.AuditEntry) error {
		if failAudit {
			return unavailable
		}
		if entry.Details["targetUrl"] != nil || entry.Details["secretId"] != nil {
			t.Error("sensitive subscription audit")
		}
		return nil
	})
	r, err := store.Reserve(ctx, delivery.Repository{ID: id.NewRepository(), WorkspaceID: ws, OwnerID: owner, Name: "events", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Publish(ctx, r, owner); err != nil {
		t.Fatal(err)
	}
	reload := func() delivery.Repository {
		t.Helper()
		repo, e := store.ByID(ctx, ws, r.ID)
		if e != nil {
			t.Fatal(e)
		}
		return repo
	}
	r = reload()
	grant := delivery.RepositoryGrant{ID: id.NewGitGrant(), UserID: member, Role: delivery.RoleAdmin, SourceKind: delivery.GrantDirect, ExtraActions: []delivery.RepositoryAction{}}
	if err = store.CreateGrant(ctx, r, owner, grant); err != nil {
		t.Fatal(err)
	}
	r = reload()
	var job int64
	var failEnqueue bool
	hooks := pgstore.NewWebhookStore(store, func(_ context.Context, _ pgx.Tx, workspace, key string) (int64, error) {
		if workspace != ws || !id.ValidGitWebhookDelivery(key) {
			t.Fatal("unexpected job binding")
		}
		if failEnqueue {
			return 0, unavailable
		}
		job++
		return job, nil
	})
	hook, err := hooks.SaveWebhook(ctx, r, owner, delivery.Webhook{ID: id.NewGitWebhook(), CreatedBy: owner, Active: true, Events: []string{"push"}, TargetURL: "https://example.org/hook"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := store.SaveRelease(ctx, r, owner, delivery.Release{ID: id.NewGitRelease(), Title: "draft", Draft: true, TagName: "v1", TagOID: strings.Repeat("a", 40), CommitOID: strings.Repeat("a", 40)})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.RevokeGrant(ctx, r, owner, grant.ID); err != nil {
		t.Fatal(err)
	}
	denied := func(err error) {
		t.Helper()
		if problem, ok := apperr.As(err); !ok || problem.Kind != apperr.KindForbidden {
			t.Fatalf("stale permission allowed: %v", err)
		}
	}
	_, err = store.SaveRelease(ctx, r, member, v)
	denied(err)
	_, err = hooks.SaveWebhook(ctx, r, member, hook)
	denied(err)
	_, err = hooks.QueueWebhook(ctx, r, member, hook.ID, "")
	denied(err)
	r = reload()
	failAudit = true
	_, err = hooks.QueueWebhook(ctx, r, owner, hook.ID, "")
	if !errors.Is(err, unavailable) {
		t.Fatal(err)
	}
	failAudit = false
	op := id.NewOperation().String()
	var outboxID string
	store.BindWebhookOutboxQueue(func(_ context.Context, _ pgx.Tx, workspace, key string) error {
		if workspace != ws || key == "" {
			t.Fatal("unexpected outbox wake-up")
		}
		outboxID = key
		return nil
	})
	if err = store.AuditWrite(ctx, r, owner, op, "git.web_commit", "success", nil); err != nil || outboxID == "" {
		t.Fatal("missing outbox wake-up", err)
	}
	// Rotation after the event must keep the original subscription eligible. A new one must not inherit it.
	secret := id.NewSecret().String()
	exec(`INSERT INTO access.secrets (workspace_id,id,scope,name,kind,ciphertext,created_by)
		VALUES ($1,$2,'workspace','signing','generic','unused',$3)`, ws, secret, owner)
	hook.SecretID, hook.RequiresSecret = &secret, true
	hook, err = hooks.SaveWebhook(ctx, r, owner, hook)
	if err != nil {
		t.Fatal(err)
	}
	late, err := hooks.SaveWebhook(ctx, r, owner, delivery.Webhook{ID: id.NewGitWebhook(), Active: true, Events: []string{"push"}, TargetURL: "https://example.org/late"})
	if err != nil {
		t.Fatal(err)
	}
	failEnqueue = true
	if err = hooks.DispatchOutbox(ctx, ws, outboxID); !errors.Is(err, unavailable) {
		t.Fatal(err)
	}
	if rows, e := hooks.Deliveries(ctx, r, hook.ID, 10, 0); e != nil || len(rows) != 0 {
		t.Fatalf("orphaned deliveries: %v %v", rows, e)
	}
	failEnqueue = false
	for range 2 {
		if err = hooks.DispatchOutbox(ctx, ws, outboxID); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := hooks.Deliveries(ctx, r, hook.ID, 10, 0)
	if err != nil || len(rows) != 1 || job != 2 {
		t.Fatal("event deduplication", err, rows, job)
	}
	if items, e := hooks.Deliveries(ctx, r, late.ID, 10, 0); e != nil || len(items) != 0 {
		t.Fatal("new subscription received historical event", items, e)
	}
	stale := rows[0]
	if err = hooks.VerifyWebhookAdmission(ctx, stale, hook); err != nil {
		t.Fatal(err)
	}
	foreign := r
	foreign.WorkspaceID = id.NewWorkspace().String()
	if got, e := store.Releases(ctx, foreign, delivery.ReleaseFilter{ID: v.ID, IncludeDrafts: true, Limit: 1}); e != nil || len(got) != 0 {
		t.Fatal("foreign release returned", e)
	}
	if got, _, e := hooks.WebhookJob(ctx, foreign.WorkspaceID, stale.ID, stale.JobID); e != nil || got.ID != "" {
		t.Fatal("foreign job returned", e)
	}
	stale.Status = "failed"
	if err = hooks.FinishDelivery(ctx, stale); err != nil {
		t.Fatal(err)
	}
	retry, err := hooks.QueueWebhook(ctx, r, owner, hook.ID, stale.ID)
	if err != nil || retry.JobID == stale.JobID || retry.ID != stale.ID {
		t.Fatal(retry, err)
	}
	if got, _, e := hooks.WebhookJob(ctx, ws, stale.ID, stale.JobID); e != nil || got.ID != "" {
		t.Fatal("superseded job admitted", e)
	}
	if err = hooks.VerifyWebhookAdmission(ctx, stale, hook); err == nil {
		t.Fatal("superseded job passed final admission")
	}
	// A concurrent upload and a later removal must each invalidate an older draft read.
	stalePublish := func(draft delivery.Release) {
		t.Helper()
		draft.Draft = false
		_, e := store.SaveRelease(ctx, r, owner, draft)
		if app, ok := apperr.As(e); !ok || app.Code != "RELEASE_CHANGED" {
			t.Fatalf("stale publication: %v", e)
		}
	}
	file, err := store.AddAttachment(ctx, r, owner, delivery.Attachment{ID: id.NewGitAttachment(), ReleaseID: v.ID, Filename: "file", Public: true, AttachmentDigest: delivery.AttachmentDigest{SHA256: strings.Repeat("a", 64)}}, v.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	stalePublish(v)
	drafts, err := store.Releases(ctx, r, delivery.ReleaseFilter{ID: v.ID, IncludeDrafts: true, IncludePrivate: true, Limit: 1})
	if err != nil || len(drafts) != 1 || !drafts[0].HasPublicAttachments() {
		t.Fatal(drafts, err)
	}
	if err = store.RemoveAttachment(ctx, r, owner, v.ID, file.ID); err != nil {
		t.Fatal(err)
	}
	stalePublish(drafts[0])
	if err = hooks.DeleteWebhook(ctx, r, owner, hook.ID); err != nil {
		t.Fatal(err)
	}
	if got, _, e := hooks.WebhookJob(ctx, ws, retry.ID, retry.JobID); e != nil || got.ID != "" {
		t.Fatal("deleted subscription job admitted", e)
	}
}

func TestMirrorTransactions(t *testing.T) {
	t.Parallel()
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	ws, owner, other := id.NewWorkspace().String(), id.NewUser().String(), id.NewUser().String()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO access.workspaces (id,slug,name,kind) VALUES ($1,'mirror','Mirror','team')", ws)
	exec("INSERT INTO access.users (id,username,password_hash,role) VALUES ($1,'owner','-','member'),($2,'other','-','member')", owner, other)
	exec("INSERT INTO access.workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'owner'),($1,$3,'member')", ws, owner, other)
	var detached map[string]string
	store := pgstore.New(pool, func(_ context.Context, _ pgx.Tx, entry access.AuditEntry) error {
		if entry.Action == "git.mirror.detach" {
			detached, _ = entry.Details["lastBaseline"].(map[string]string)
		}
		return nil
	})
	r, err := store.Reserve(ctx, delivery.Repository{ID: id.NewRepository(), WorkspaceID: ws, OwnerID: owner, Name: "mirror", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Publish(ctx, r, owner); err != nil {
		t.Fatal(err)
	}
	reload := func() delivery.Repository {
		t.Helper()
		v, e := store.ByID(ctx, ws, r.ID)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	r = reload()
	unavailable := errors.New("queue unavailable")
	var timer delivery.MirrorTask
	records := pgstore.NewMirrorStore(store, func(_ context.Context, _ pgx.Tx, task delivery.MirrorTask, at time.Time) error {
		if at.IsZero() {
			return unavailable
		}
		if task.WorkspaceID != ws || !id.ValidGitMirror(task.MirrorID) || task.OperationID == "" {
			t.Fatal("invalid schedule")
		}
		timer = task
		return nil
	})
	require := func(err error, code string) {
		t.Helper()
		if app, ok := apperr.As(err); !ok || app.Code != code {
			t.Fatalf("want %s got %v", code, err)
		}
	}
	input := delivery.RepositoryMirror{ID: id.NewGitMirror(), WorkspaceID: ws, RepositoryID: r.ID, Direction: delivery.MirrorPull,
		Remote: delivery.ImportSource{URL: "https://EXAMPLE.com/repo.git"}, MirrorScope: delivery.MirrorScope{AllowedBranches: []string{}, AllowedTags: []string{}},
		Enabled: true, Status: "idle", SyncIntervalMinutes: 5}
	_, err = records.SaveMirror(ctx, r, other, input, "git.mirror.create", false)
	require(err, "FORBIDDEN")
	m, err := records.SaveMirror(ctx, r, owner, input, "git.mirror.create", false)
	if err != nil || m.Remote.URL != "https://example.com/repo.git" || m.NextSyncAt == nil {
		t.Fatal(m, err)
	}
	staleTimer := timer
	r = reload()
	conflict := input
	conflict.ID, conflict.Direction, conflict.ConfirmExternalPublish = id.NewGitMirror(), delivery.MirrorPush, true
	conflict.Remote.URL = "https://other.example.com/unrelated"
	_, err = records.SaveMirror(ctx, r, owner, conflict, "git.mirror.create", false)
	require(err, "MIRROR_BIDIRECTIONAL_FORBIDDEN")
	conflict.Direction, conflict.Remote.URL = delivery.MirrorPull, "https://example.com/second"
	_, err = records.SaveMirror(ctx, r, owner, conflict, "git.mirror.create", false)
	require(err, "MIRROR_PULL_EXISTS")
	queued := m
	queued.OperationActor, queued.ActiveOperationID = owner, id.NewOperation().String()
	_, err = records.QueueMirror(ctx, r, queued, "")
	if !errors.Is(err, unavailable) {
		t.Fatal(err)
	}
	current, err := records.Mirrors(ctx, r, m.ID)
	if err != nil || len(current) != 1 || current[0].Status != "idle" || current[0].ActiveOperationID != "" || current[0].NextSyncAt == nil {
		t.Fatal("enqueue rollback lost timer", err)
	}
	m.SyncIntervalMinutes = 10
	m, err = records.SaveMirror(ctx, r, owner, m, "git.mirror.update", false)
	if err != nil || m.NextSyncAt == nil || timer.OperationID == staleTimer.OperationID {
		t.Fatal("timer not replaced", err)
	}
	if got, claimed, e := records.ClaimMirror(ctx, timer); e == nil || claimed || got.ID != "" {
		t.Fatalf("early timer was consumed: %v %v %v", got, claimed, e)
	} else if retry, ok := errors.AsType[*delivery.RetryAfterError](e); !ok || retry.Delay <= 9*time.Minute || retry.Delay > 10*time.Minute {
		t.Fatalf("wrong timer delay: %v", e)
	}
	// Advance the persisted deadline so the test can exercise the same claim as a due River job.
	exec("UPDATE delivery.repository_mirrors SET next_sync_at=now() WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, r.ID, m.ID)
	for _, obsolete := range []delivery.MirrorTask{staleTimer, {WorkspaceID: id.NewWorkspace().String(), MirrorID: m.ID, OperationID: timer.OperationID}} {
		if got, claimed, e := records.ClaimMirror(ctx, obsolete); e != nil || claimed || got.ID != "" {
			t.Fatal("invalid timer claimed the mirror", e)
		}
	}
	job, claimed, err := records.ClaimMirror(ctx, timer)
	if err != nil || !claimed || job.OperationActor != owner || job.ActiveOperationID != timer.OperationID || job.Status != "syncing" {
		t.Fatal("due timer was not claimed", err)
	}
	r = reload()
	_, err = records.SaveMirror(ctx, r, owner, m, "git.mirror.delete", true)
	require(err, "MIRROR_CHANGED")
	job.Status = "paused"
	job.LastResult = &delivery.MirrorSyncResult{Blocked: []delivery.MirrorRefPlan{{Name: "refs/heads/main", Action: delivery.MirrorDiverged, TargetOID: strings.Repeat("a", 40), SourceOID: strings.Repeat("b", 40)}}}
	job.LastBaseline = map[string]string{"refs/heads/main": strings.Repeat("a", 40)}
	if err = records.FinishMirror(ctx, job); err != nil {
		t.Fatal(err)
	}
	current, err = records.Mirrors(ctx, r, m.ID)
	if err != nil || len(current) != 1 || current[0].NextSyncAt != nil {
		t.Fatal("paused job retained timer", err)
	}
	approved := current[0]
	approved.OperationActor, approved.ActiveOperationID = owner, id.NewOperation().String()
	approved.ApprovedForceActions = []delivery.MirrorForceAction{approved.LastResult.Blocked[0].ForceAction()}
	// Keep the timestamp and target unchanged so only the locked report comparison can catch the race.
	exec(`UPDATE delivery.repository_mirrors SET last_result=jsonb_set(last_result,'{Blocked,0,SourceOID}','""')
		WHERE workspace_id=$1 AND repository_id=$2 AND id=$3`, ws, r.ID, m.ID)
	_, err = records.QueueMirror(ctx, r, approved, approved.LastResult.ReportDigest())
	require(err, "MIRROR_APPROVAL_CHANGED")
	if _, err = records.SaveMirror(ctx, r, owner, current[0], "git.mirror.detach", true); err != nil {
		t.Fatal(err)
	}
	if locked, e := store.HasPullMirror(ctx, r); e != nil || locked || reload().PolicyVersion != r.PolicyVersion+1 || !cmp.Equal(detached, job.LastBaseline) {
		t.Fatal("detach lost the audit baseline or left a lock", e)
	}
}

func TestAccessHardeningUpgrade(t *testing.T) {
	t.Parallel()
	ctx, pool := t.Context(), pgdb.OpenTestPool(t)
	db := pgdb.OpenStdDB(pool)
	t.Cleanup(func() { _ = db.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.DownTo(ctx, 25); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	ws, owner, repo, deleted := id.NewWorkspace().String(), id.NewUser().String(), id.NewRepository(), id.NewRepository()
	hook, oldHook, job := id.NewGitWebhook(), id.NewGitWebhook(), id.NewGitWebhookDelivery()
	exec("INSERT INTO access.workspaces (id,slug,name,kind) VALUES ($1,'upgrade','Upgrade','team')", ws)
	exec("INSERT INTO access.users (id,username,password_hash,role) VALUES ($1,'owner','-','member')", owner)
	exec(`INSERT INTO delivery.repositories (workspace_id,owner_id,id,name,default_branch,state,deleted_at)
		VALUES ($1,$2,$3,'live','main','ready',NULL),($1,$2,$4,'retired','main','ready',now())`, ws, owner, repo, deleted)
	exec(`INSERT INTO delivery.webhooks (workspace_id,created_by,id,repository_id,target_url)
		VALUES ($1,$2,$3,$4,'https://example.org/a'),($1,$2,$5,$6,'https://example.org/b')`, ws, owner, hook, repo, oldHook, deleted)
	exec(`INSERT INTO delivery.webhook_deliveries (workspace_id,repository_id,webhook_id,id,event_id,event_type,payload,status,job_id)
		VALUES ($1,$2,$3,$4,$5,'ping','{}','queued',1)`, ws, repo, hook, job, id.NewEvent().String())
	exec(`UPDATE delivery.webhook_deliveries SET last_response_summary='unsafe fragment' WHERE workspace_id=$1 AND id=$2`, ws, job)
	exec(`INSERT INTO delivery.webhook_attempts (workspace_id,repository_id,delivery_id,attempt,status_code,response_summary,error_code,duration_ms)
		VALUES ($1,$2,$3,1,503,'unsafe fragment','HTTP_ERROR',1)`, ws, repo, job)
	exec(`INSERT INTO delivery.repository_mirrors (workspace_id,repository_id,created_by,id,direction,remote_url,canonical_key,confirm_external_publish)
		VALUES ($1,$2,$3,$4,'pull','https://example.org/a','a',false),($1,$2,$3,$5,'push','https://example.org/b','b',true)`, ws, repo, owner, id.NewGitMirror(), id.NewGitMirror())
	if err = migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	store := pgstore.New(pool, nil)
	r, err := store.ByID(ctx, ws, repo)
	if err != nil || r.AllowPrivateFork {
		t.Fatal(r, err)
	}
	hooks := pgstore.NewWebhookStore(store, nil)
	v, w, err := hooks.WebhookJob(ctx, ws, job, 1)
	var summary string
	var backfilled bool
	if e := pool.QueryRow(ctx, `SELECT a.response_summary,w.effective_at=w.updated_at FROM delivery.webhook_attempts a
		JOIN delivery.webhooks w ON w.workspace_id=a.workspace_id AND w.repository_id=a.repository_id
		WHERE a.workspace_id=$1 AND a.delivery_id=$2 AND w.id=$3`, ws, job, hook).Scan(&summary, &backfilled); e != nil || !backfilled || summary != "[REDACTED]" || v.LastResponseSummary != "[REDACTED]" {
		t.Fatal("unsafe upgrade", summary, backfilled, v.LastResponseSummary, e)
	}
	if err != nil || !w.Active || v.WebhookConfigVersion == w.ConfigVersion {
		t.Fatal("legacy payload inherited the current destination", err)
	}
	retired, err := hooks.Webhooks(ctx, delivery.Repository{ID: deleted, WorkspaceID: ws}, oldHook)
	if err != nil || len(retired) != 1 || retired[0].Active {
		t.Fatal(retired, err)
	}
	mirrors, err := pgstore.NewMirrorStore(store, nil).Mirrors(ctx, r, "")
	if err != nil || len(mirrors) != 2 {
		t.Fatal(mirrors, err)
	}
	for _, m := range mirrors {
		if m.Enabled != (m.Direction == delivery.MirrorPull) || len(m.ApprovedForceActions) != 0 {
			t.Fatal(m)
		}
	}
	if _, err = provider.DownTo(ctx, 25); err != nil {
		t.Fatal(err)
	}
	if err = migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookSweepIsolatesFailedWorkspace(t *testing.T) {
	t.Parallel()
	ctx, pool := t.Context(), pgdb.OpenTestPool(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	owner := id.NewUser().String()
	exec("INSERT INTO access.users (id,username,password_hash,role) VALUES ($1,'owner','-','member')", owner)
	bad, good := id.NewWorkspace().String(), id.NewWorkspace().String()
	for _, ws := range []string{bad, good} {
		repo := id.NewRepository()
		exec("INSERT INTO access.workspaces (id,slug,name,kind) VALUES ($1,$1,'Events','team')", ws)
		exec(`INSERT INTO delivery.repositories(workspace_id,id,owner_id,name,state,default_branch) VALUES ($1,$2,$3,'project','ready','main')`, ws, repo, owner)
		if ws == bad {
			exec(`INSERT INTO delivery.webhook_outbox(workspace_id,repository_id,id,event_id,event_type,payload)
				SELECT $1,$2,'broken-'||n,'broken-'||n,'push','{}' FROM generate_series(1,100) n`, ws, repo)
			continue
		}
		exec(`INSERT INTO delivery.webhook_outbox(workspace_id,repository_id,id,event_id,event_type,payload)
			VALUES ($1,$2,'valid','event','push',jsonb_build_object('eventId','event','eventType','push','repositoryId',$2::text))`, ws, repo)
	}
	hooks := pgstore.NewWebhookStore(pgstore.New(pool, nil), nil)
	if err := hooks.DispatchOutbox(ctx, "", ""); err == nil {
		t.Fatal("broken events were not reported")
	}
	for ws, want := range map[string]int{bad: 100, good: 0} {
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM delivery.webhook_outbox WHERE workspace_id=$1 AND dispatched_at IS NULL", ws).Scan(&count); err != nil || count != want {
			t.Fatal(ws, count, err)
		}
	}
}

func TestRestoreSourceRetention(t *testing.T) {
	t.Parallel()
	ctx, pool := t.Context(), pgdb.OpenTestPool(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	ws, repo, owner := id.NewWorkspace().String(), id.NewRepository(), id.NewUser().String()
	exec("INSERT INTO access.users (id,username,password_hash,role) VALUES ($1,'owner','-','member')", owner)
	exec("INSERT INTO access.workspaces (id,slug,name,kind) VALUES ($1,'backup','Backup','team')", ws)
	exec("INSERT INTO access.workspace_members(workspace_id,user_id,role) VALUES ($1,$2,'owner')", ws, owner)
	exec(`INSERT INTO delivery.repositories(workspace_id,id,owner_id,name,state,default_branch) VALUES ($1,$2,$3,'project','ready','main')`, ws, repo, owner)
	exec(`INSERT INTO delivery.repository_backup_schedules(workspace_id,repository_id,updated_by,retain_count) VALUES ($1,$2,$3,1)`, ws, repo, owner)
	store := pgstore.New(pool, func(context.Context, pgx.Tx, access.AuditEntry) error { return nil })
	r, err := store.ByID(ctx, ws, repo)
	if err != nil {
		t.Fatal(err)
	}
	source, expired, newest := id.NewGitBackup(), id.NewGitBackup(), id.NewGitBackup()
	op, last := id.NewOperation().String(), id.NewOperation().String()
	exec(`INSERT INTO delivery.repository_backups(workspace_id,repository_id,created_by,id,trigger_kind,status,operation_id,expired_at)
		VALUES ($1,$2,$3,$4,'scheduled','ready',$5,NULL),($1,$2,$3,$6,'scheduled','ready',$7,now()),($1,$2,$3,$8,'scheduled','running',$9,NULL)`,
		ws, repo, owner, source, id.NewOperation().String(), expired, id.NewOperation().String(), newest, last)
	before := delivery.RepositoryBackup{ID: delivery.PreRestoreID(op), TriggerKind: "pre_restore", CreatedBy: owner, OperationID: op, RestoreSourceID: expired}
	if _, err = store.StartBackup(ctx, r, before); err == nil {
		t.Fatal("expired recovery point accepted")
	}
	before.RestoreSourceID = newest
	if _, err = store.StartBackup(ctx, r, before); err == nil {
		t.Fatal("running recovery point accepted")
	}
	before.RestoreSourceID = source
	if _, err = store.StartBackup(ctx, r, before); err != nil {
		t.Fatal(err)
	}
	// An earlier scheduled capture may finish after the overwrite has taken its fence.
	exec("UPDATE delivery.repository_backups SET created_at=clock_timestamp() WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, repo, newest)
	if _, err = store.FinishBackup(ctx, r, delivery.RepositoryBackup{ID: newest, CreatedBy: owner, OperationID: last, Status: "ready", TriggerKind: "scheduled"}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.GetBackup(ctx, r, source); err != nil {
		t.Fatal("retention expired the pinned source", err)
	}
	exec("UPDATE delivery.repository_backups SET expired_at=now() WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, repo, source)
	if _, err = store.GetBackup(ctx, r, source); err == nil {
		t.Fatal("expired backup visible")
	}
	if _, err = store.GetRestoreSource(ctx, r, source, id.NewOperation().String()); err == nil {
		t.Fatal("another operation read expired source")
	}
	if _, err = store.GetRestoreSource(ctx, r, source, op); err != nil {
		t.Fatal("legacy expiration broke reconciliation", err)
	}
}
