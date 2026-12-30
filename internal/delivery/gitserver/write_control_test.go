package gitserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/id"
)

type writeStore struct {
	browseStore
	archived, recoveryFailed, holdNext   atomic.Bool
	mirror, granted, protected, inactive atomic.Bool
	started, release                     chan struct{}
}

func (s *writeStore) ByID(ctx context.Context, ws, repo string) (delivery.Repository, error) {
	r, err := s.browseStore.ByID(ctx, ws, repo)
	if s.archived.Load() {
		now := time.Now().UTC()
		r.ArchivedAt = &now
	}
	return r, err
}

func (s *writeStore) IsGitPrincipal(context.Context, string, string) (bool, error) {
	return !s.inactive.Load(), nil
}
func (s *writeStore) Grants(_ context.Context, r delivery.Repository, actor string) ([]delivery.RepositoryGrant, error) {
	if s.granted.Load() {
		return []delivery.RepositoryGrant{{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, UserID: actor, Role: delivery.RoleDeveloper, SourceKind: delivery.GrantDirect}}, nil
	}
	return nil, nil
}
func (s *writeStore) ProtectionRules(context.Context, delivery.Repository) ([]delivery.ProtectionRule, error) {
	if s.protected.Load() {
		return []delivery.ProtectionRule{{Pattern: "topic", RequirePullRequest: true, DenyDelete: true}}, nil
	}
	return nil, nil
}
func (s *writeStore) RecordPRMergeCandidate(context.Context, delivery.Repository, string, delivery.MergeRequest, delivery.MergeResult) error {
	return nil
}

func (s *writeStore) PendingPush(ctx context.Context, _ delivery.Repository) (delivery.Push, error) {
	if s.recoveryFailed.Load() {
		return delivery.Push{}, errors.New("private receipt failure")
	}
	if s.holdNext.CompareAndSwap(true, false) {
		close(s.started)
		select {
		case <-s.release:
		case <-ctx.Done():
			return delivery.Push{}, ctx.Err()
		}
	}
	return delivery.Push{}, nil
}

type writeFixture struct {
	*gitlocal.Client
	server *Server
	store  *writeStore
	repo   delivery.Repository
}

func newWriteFixture(t *testing.T) writeFixture {
	t.Helper()
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "storage")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	disk, err := gitexec.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(),
		OwnerID: id.NewUser().String(), Name: "test", State: "provisioning", DefaultBranch: "main"}
	if err = disk.Prepare(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.State = "ready"
	store := &writeStore{browseStore: browseStore{ready: r, deleted: id.NewRepository(), pending: id.NewRepository(), offline: id.NewRepository()},
		started: make(chan struct{}), release: make(chan struct{})}
	s := New(store, disk)
	t.Cleanup(s.cancelReads)
	mux := s.ControlHandler()

	// Darwin socket paths are shorter than some Go test directories.
	dir, err := os.MkdirTemp("/tmp", "sm-write-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "git.sock")
	listener, err := (&net.ListenConfig{}).Listen(ctx, "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	host := httptest.NewUnstartedServer(mux)
	_ = host.Listener.Close()
	host.Listener = listener
	host.Config.ConnContext = withConn
	host.Start()
	t.Cleanup(host.Close)
	return writeFixture{Client: gitlocal.New(socket), server: s, store: store, repo: r}
}

var writeIdentity = delivery.CommitIdentity{Name: "Editor", Email: "editor@example.org", When: time.Unix(1700000000, 0).UTC()}

func editRequest(branch, tip string, ops ...delivery.FileOperation) delivery.WebCommitRequest {
	return delivery.WebCommitRequest{Branch: branch, ExpectedHeadOID: tip, Operations: ops,
		Message: "Edit files", Author: writeIdentity, Committer: writeIdentity}
}

func (f writeFixture) edit(t *testing.T, branch, tip string, ops ...delivery.FileOperation) delivery.WebCommitResult {
	t.Helper()
	result, err := f.ApplyWebCommit(t.Context(), f.repo, id.UserID(f.repo.OwnerID), editRequest(branch, tip, ops...))
	if err != nil || result.Branch != branch || result.BaseOID != tip || result.CommitOID == "" || result.TreeOID == "" {
		t.Fatalf("edit %s: %+v %v", branch, result, err)
	}
	return result
}

func expectWriteFailure(t *testing.T, err error, status int, code string) {
	t.Helper()
	failure, ok := errors.AsType[*gitlocal.Error](err)
	if !ok || failure.StatusCode != status || failure.Code != code || failure.Message == "" || strings.Contains(failure.Message, "private") {
		t.Fatalf("want %d %s, got %v", status, code, err)
	}
}

func TestWriteControlOverUnixSocket(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	first := f.edit(t, "main", "", delivery.FileOperation{Kind: delivery.FileCreate, Path: "docs/one", Content: []byte("base")})
	for _, branch := range []string{"topic", "pick"} {
		if err := f.CreateBranch(ctx, r, id.UserID(f.repo.OwnerID), branch, "main"); err != nil {
			t.Fatal(err)
		}
	}
	expectWriteFailure(t, f.CreateBranch(ctx, r, id.UserID(f.repo.OwnerID), "topic", "main"), 409, "REF_EXISTS")
	expectWriteFailure(t, f.CreateBranch(ctx, r, id.UserID(f.repo.OwnerID), "bad", "unknown"), 404, "REF_NOT_FOUND")
	expectWriteFailure(t, f.DeleteBranch(ctx, r, id.UserID(f.repo.OwnerID), "main", first.CommitOID), 409, "PROTECTED_DEFAULT_BRANCH")
	tag := delivery.TagMutation{Name: "v1", TargetRef: "main", Annotated: true, Message: "Release", Tagger: writeIdentity}
	if err := f.CreateTag(ctx, r, id.UserID(f.repo.OwnerID), tag); err != nil {
		t.Fatal(err)
	}
	tags, err := f.Tags(ctx, r)
	if err != nil || len(tags) != 1 || !tags[0].Annotated || tags[0].TargetOID != first.CommitOID {
		t.Fatalf("unexpected tag %+v %v", tags, err)
	}
	expectWriteFailure(t, f.DeleteTag(ctx, r, id.UserID(f.repo.OwnerID), tag.Name, first.CommitOID), 409, "REF_CHANGED")
	if err = f.DeleteTag(ctx, r, id.UserID(f.repo.OwnerID), tag.Name, tags[0].OID); err != nil {
		t.Fatal(err)
	}
	if tags, err = f.Tags(ctx, r); err != nil || len(tags) != 0 {
		t.Fatal(tags, err)
	}
	head := f.edit(t, "topic", first.CommitOID,
		delivery.FileOperation{Kind: delivery.FileDelete, Path: "docs/one"},
		delivery.FileOperation{Kind: delivery.FileCreate, Path: "new", Content: []byte(strings.Repeat("x", 8192))})
	preview, err := f.CheckMerge(ctx, r, "main", "topic")
	if err != nil || !preview.Mergeable || preview.HeadOID != head.CommitOID || preview.BaseOID != first.CommitOID || preview.TreeOID != head.TreeOID {
		t.Fatal(preview, err)
	}
	pick, err := f.CherryPick(ctx, r, id.UserID(f.repo.OwnerID), delivery.CherryPickRequest{TargetBranch: "pick", ExpectedHeadOID: first.CommitOID,
		CommitRef: head.CommitOID, Committer: writeIdentity, MessageOverride: "Pick"})
	if err != nil || pick.NewCommitOID == "" || pick.SourceCommitOID != head.CommitOID || pick.TreeOID != head.TreeOID {
		t.Fatal(pick, err)
	}
	expectWriteFailure(t, f.DeleteBranch(ctx, r, id.UserID(f.repo.OwnerID), "pick", first.CommitOID), 409, "REF_CHANGED")
	if err = f.DeleteBranch(ctx, r, id.UserID(f.repo.OwnerID), "pick", pick.NewCommitOID); err != nil {
		t.Fatal(err)
	}
	req := delivery.MergeRequest{OperationID: id.NewOperation().String(), PullRequestID: id.NewPullRequest(), TargetBranch: "main", SourceBranch: "topic", ExpectedBaseOID: first.CommitOID,
		ExpectedHeadOID: head.CommitOID, Strategy: delivery.MergeCommit, Message: "Merge", Author: writeIdentity, Committer: writeIdentity}
	// A competing push after preview must invalidate the old approval even if the old object is still visible.
	advanced := f.edit(t, "topic", head.CommitOID, delivery.FileOperation{Kind: delivery.FileUpdate, Path: "new", Content: []byte("latest")})
	_, err = f.MergePullRequest(ctx, r, id.UserID(f.repo.OwnerID), req)
	expectWriteFailure(t, err, 409, "REF_CHANGED")
	req.ExpectedHeadOID = advanced.CommitOID
	check := f.server.recordCandidate(r, r.OwnerID, req)
	_, err = f.server.disk.MergePullRequest(ctx, r, req, func(ctx context.Context, result delivery.MergeResult) error {
		if result.ResultOID == "" {
			t.Fatal("candidate missing")
		}
		f.store.mirror.Store(true)
		defer f.store.mirror.Store(false)
		return check(ctx, result)
	})
	if err == nil || err.Error() != delivery.PullMirrorReadOnly().Error() {
		t.Fatalf("late mirror enablement: %v", err)
	}
	if tip, e := f.server.disk.ResolveCommit(ctx, r, "main"); e != nil || tip != first.CommitOID {
		t.Fatalf("merge changed target: %s %v", tip, e)
	}
	merged, err := f.MergePullRequest(ctx, r, id.UserID(f.repo.OwnerID), req)
	if err != nil || merged.ResultOID == "" || merged.HeadOID != advanced.CommitOID || merged.BaseOID != first.CommitOID {
		t.Fatal(merged, err)
	}
	blob, err := f.Blob(ctx, r, "main", "new", 0)
	if err != nil || blob.CommitOID != merged.ResultOID || blob.Content != "latest" {
		t.Fatal(blob, err)
	}
	reverted, err := f.RevertCommit(ctx, r, id.UserID(f.repo.OwnerID), delivery.RevertRequest{TargetBranch: "main", ExpectedHeadOID: merged.ResultOID,
		CommitRef: merged.ResultOID, MainlineParent: 1, Message: "Undo", Author: writeIdentity, Committer: writeIdentity})
	if err != nil || reverted.RevertedOID != merged.ResultOID || reverted.TreeOID != first.TreeOID {
		t.Fatal(reverted, err)
	}
	blob, err = f.Blob(ctx, r, "main", "docs/one", 0)
	if err != nil || blob.CommitOID != reverted.NewCommitOID || blob.Content != "base" {
		t.Fatal(blob, err)
	}
	branches, err := f.Branches(ctx, r)
	if err != nil || len(branches) != 2 {
		t.Fatal(branches, err)
	}
	for _, tc := range []struct {
		op     delivery.FileOperation
		status int
		code   string
	}{
		{delivery.FileOperation{Kind: delivery.FileCreate, Path: "docs/one"}, 409, "PATH_EXISTS"},
		{delivery.FileOperation{Kind: delivery.FileUpdate, Path: "docs/one", Content: []byte("base")}, 409, "EMPTY_COMMIT"},
		{delivery.FileOperation{Kind: delivery.FileDelete, Path: "absent"}, 404, "PATH_NOT_FOUND"},
		{delivery.FileOperation{Kind: delivery.FileDelete, Path: "docs"}, 400, "INVALID_GIT_REQUEST"},
		{delivery.FileOperation{Kind: delivery.FileCreate, Path: "../unsafe"}, 400, "INVALID_GIT_REQUEST"},
	} {
		_, err = f.ApplyWebCommit(ctx, r, id.UserID(f.repo.OwnerID), editRequest("main", reverted.NewCommitOID, tc.op))
		expectWriteFailure(t, err, tc.status, tc.code)
	}
}

func TestWriteConflictFilesOverUnixSocket(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	paths := []string{"a", "docs/文 件\tline\n&+", "raw-\xff"}
	// Native pushes can introduce byte sequences that a web editor cannot send as JSON.
	seed := func(branch, tip, content string, kind delivery.FileOperationKind) string {
		t.Helper()
		var ops []delivery.FileOperation
		for _, path := range paths {
			ops = append(ops, delivery.FileOperation{Kind: kind, Path: path, Content: []byte(content)})
		}
		result, err := f.server.disk.ApplyWebCommit(ctx, r, editRequest(branch, tip, ops...))
		if err != nil {
			t.Fatal(err)
		}
		return result.CommitOID
	}
	root := seed("main", "", "initial", delivery.FileCreate)
	if err := f.CreateBranch(ctx, r, id.UserID(f.repo.OwnerID), "topic", "main"); err != nil {
		t.Fatal(err)
	}
	base := seed("main", root, "target", delivery.FileUpdate)
	head := seed("topic", root, "source", delivery.FileUpdate)
	preview, err := f.CheckMerge(ctx, r, "main", "topic")
	if err != nil || preview.Mergeable || !cmp.Equal(preview.ConflictFiles, paths) {
		t.Fatalf("conflict preview: %q %v", preview.ConflictFiles, err)
	}
	check := func(err error) {
		t.Helper()
		expectWriteFailure(t, err, 409, "MERGE_CONFLICT")
		conflict, ok := errors.AsType[*delivery.MergeConflictError](err)
		if !ok || !cmp.Equal(conflict.Files, paths) || strings.Contains(err.Error(), "docs/") {
			t.Fatalf("lost or exposed paths: %+v %v", conflict, err)
		}
	}
	for _, strategy := range []delivery.MergeStrategy{delivery.MergeCommit, delivery.MergeSquash, delivery.MergeRebase} {
		_, err = f.MergePullRequest(ctx, r, id.UserID(f.repo.OwnerID), delivery.MergeRequest{OperationID: id.NewOperation().String(), PullRequestID: id.NewPullRequest(), TargetBranch: "main", ExpectedBaseOID: base,
			SourceBranch: "topic", ExpectedHeadOID: head, Strategy: strategy, Message: "Merge", Author: writeIdentity, Committer: writeIdentity})
		check(err)
	}
	_, err = f.CherryPick(ctx, r, id.UserID(f.repo.OwnerID), delivery.CherryPickRequest{TargetBranch: "main", ExpectedHeadOID: base,
		CommitRef: head, Committer: writeIdentity})
	check(err)
	_, err = f.RevertCommit(ctx, r, id.UserID(f.repo.OwnerID), delivery.RevertRequest{TargetBranch: "main", ExpectedHeadOID: base,
		CommitRef: head, Message: "Undo", Author: writeIdentity, Committer: writeIdentity})
	check(err)
	after, err := f.CheckMerge(ctx, r, "main", "topic")
	if err != nil || !cmp.Equal(after, preview) {
		t.Fatalf("conflict moved a branch: %+v %v", after, err)
	}
}

func TestWriteAdmissionOverUnixSocket(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	base := f.edit(t, "main", "", delivery.FileOperation{Kind: delivery.FileCreate, Path: "file"})
	create := func() error { return f.CreateBranch(ctx, r, id.UserID(f.repo.OwnerID), "topic", "main") }
	preview := func() {
		t.Helper()
		result, err := f.CheckMerge(ctx, r, "main", base.CommitOID)
		if err != nil || !result.Mergeable || result.BaseOID != base.CommitOID {
			t.Fatal(result, err)
		}
	}
	for _, tc := range []struct {
		repo   string
		status int
		code   string
	}{
		{f.store.deleted, 404, "REPOSITORY_NOT_FOUND"}, {f.store.pending, 409, "REPOSITORY_NOT_READY"},
		{f.store.offline, 503, "UNAVAILABLE"}, {id.NewRepository(), 404, "REPOSITORY_NOT_FOUND"},
		{"invalid", 400, "INVALID_GIT_REQUEST"},
	} {
		other := r
		other.ID = tc.repo
		expectWriteFailure(t, f.CreateBranch(ctx, other, id.UserID(f.repo.OwnerID), "topic", "main"), tc.status, tc.code)
		_, err := f.CheckMerge(ctx, other, "main", "topic")
		expectWriteFailure(t, err, tc.status, tc.code)
	}
	f.store.archived.Store(true)
	expectWriteFailure(t, create(), 409, "REPOSITORY_ARCHIVED")
	preview()
	f.store.archived.Store(false)
	f.store.recoveryFailed.Store(true)
	expectWriteFailure(t, create(), 503, "UNAVAILABLE")
	preview()
	f.store.recoveryFailed.Store(false)

	// Pause inside recovery to exercise a second request against a real admitted writer.
	f.store.holdNext.Store(true)
	release := sync.OnceFunc(func() { close(f.store.release) })
	defer release()
	finished := make(chan error, 1)
	go func() { finished <- create() }()
	select {
	case <-f.store.started:
	case err := <-finished:
		t.Fatalf("write skipped recovery: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("write did not reach recovery")
	}
	expectWriteFailure(t, create(), 503, "UNAVAILABLE")
	preview()
	f.server.mu.Lock()
	f.server.status.State = "draining"
	f.server.mu.Unlock()
	f.server.cancelReads()
	expectWriteFailure(t, create(), 503, "UNAVAILABLE")
	_, err := f.CheckMerge(ctx, r, "main", "topic")
	expectWriteFailure(t, err, 503, "UNAVAILABLE")
	release()
	if err = <-finished; err != nil || f.server.snapshot().ActiveTransfers != 0 {
		t.Fatal("accepted write did not finish during drain", err)
	}
}

func TestWriteControlDecodingAndRecovery(t *testing.T) {
	t.Parallel()
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), State: "ready"}
	store := &writeStore{browseStore: browseStore{ready: r}}
	store.recoveryFailed.Store(true)
	s := New(store, nil)
	defer s.cancelReads()
	mux := http.NewServeMux()
	s.RegisterWriteControl(mux)
	check := func(op, body string, status int, code string) {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/repos/"+r.WorkspaceID+"/"+r.ID+"/"+op, strings.NewReader(body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var got gitlocal.Error
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != status || got.Code != code || strings.Contains(got.Message, "private") {
			t.Fatalf("%s: got %d %s, want %d %s", op, rec.Code, rec.Body, status, code)
		}
	}
	for _, op := range []string{"branches", "branches/delete", "tags", "tags/delete", "web-commit", "cherry-pick", "merge", "revert"} {
		check(op, `{"unknown":true}`, 400, "INVALID_GIT_REQUEST")
		check(op, `{}`, 503, "UNAVAILABLE")
		store.archived.Store(true)
		check(op, `{}`, 409, "REPOSITORY_ARCHIVED")
		store.archived.Store(false)
	}
	for _, body := range []string{"", "null", "[]", `{"unknown":true}`, `{"operations":[{"unknown":true}]}`, "{} {}", "{} trailing"} {
		check("web-commit", body, 400, "INVALID_GIT_REQUEST")
	}
	check("merge-check", `{"unknown":true}`, 400, "INVALID_GIT_REQUEST")
	check("branches?other=true", "{}", 400, "INVALID_GIT_REQUEST")
	check("web-commit", `{"message":"`+strings.Repeat("x", 16<<20)+`"}`, 413, "REQUEST_TOO_LARGE")
	check("tags", "{}"+strings.Repeat(" ", 1<<20), 413, "REQUEST_TOO_LARGE")
	if s.snapshot().ActiveTransfers != 0 {
		t.Fatal("leaked transfer slot")
	}
}

func TestMergeCheckCancellation(t *testing.T) {
	t.Parallel()
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), State: "ready"}
	store := &drainStore{ready: r, readStarted: make(chan context.Context, 1)}
	s := New(store, nil)
	defer s.cancelReads()
	mux := http.NewServeMux()
	s.RegisterWriteControl(mux)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/repos/"+r.WorkspaceID+"/"+r.ID+"/merge-check", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		mux.ServeHTTP(rec, req)
	}()
	select {
	case <-store.readStarted:
		s.cancelReads()
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	<-done
	if ctx.Err() != nil || rec.Code != 503 || s.snapshot().ActiveTransfers != 0 {
		t.Fatal("merge preview did not drain", ctx.Err(), rec.Code)
	}
}

func TestWriteControlErrorMapping(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{gitexec.ErrNoMergeBase, 409, "NO_MERGE_BASE"},
		{gitexec.ErrNotAFile, 400, "INVALID_GIT_REQUEST"},
		{gitexec.ErrRefChanged, 409, "REF_CHANGED"},
		{errors.New("private storage error"), 503, "UNAVAILABLE"},
	} {
		rec := httptest.NewRecorder()
		writeControlError(rec, fmt.Errorf("private details: %w", tc.err))
		var got gitlocal.Error
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Code != tc.code || rec.Code != tc.status || strings.Contains(got.Message, "private") {
			t.Fatalf("%v: %d %s", tc.err, rec.Code, rec.Body)
		}
	}
}

func TestWriteControlRechecksUnderLease(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"revoked", "protected"} {
		t.Run(change, func(t *testing.T) {
			f := newWriteFixture(t)
			ctx, r, actor := t.Context(), f.repo, id.NewUser()
			root := f.edit(t, "main", "", delivery.FileOperation{Kind: delivery.FileCreate, Path: "file", Content: []byte("before")})
			f.store.granted.Store(true)
			if err := f.CreateBranch(ctx, r, actor, "topic", "main"); err != nil {
				t.Fatal(err)
			}
			input := editRequest("topic", root.CommitOID, delivery.FileOperation{Kind: delivery.FileUpdate, Path: "file", Content: []byte("after")})
			f.store.holdNext.Store(true)
			release := sync.OnceFunc(func() { close(f.store.release) })
			defer release()
			finished := make(chan error, 1)
			go func() {
				_, err := f.ApplyWebCommit(ctx, r, actor, input)
				finished <- err
			}()
			select {
			case <-f.store.started:
			case err := <-finished:
				t.Fatalf("skipped recovery: %v", err)
			case <-time.After(5 * time.Second):
				t.Fatal("not admitted")
			}
			_, err := f.MergeReceiptRefs(ctx, r)
			expectWriteFailure(t, err, 503, "UNAVAILABLE")
			if change == "revoked" {
				f.store.granted.Store(false)
			} else {
				f.store.protected.Store(true)
			}
			release()
			if change == "revoked" {
				expectWriteFailure(t, <-finished, 403, "FORBIDDEN")
				expectWriteFailure(t, f.CreateTag(ctx, r, actor, delivery.TagMutation{Name: "denied"}), 403, "FORBIDDEN")
				expectWriteFailure(t, f.DeleteTag(ctx, r, actor, "denied", root.CommitOID), 403, "FORBIDDEN")
			} else {
				expectWriteFailure(t, <-finished, 409, "PULL_REQUEST_REQUIRED")
				expectWriteFailure(t, f.CreateBranch(ctx, r, actor, "topic", "main"), 409, "PULL_REQUEST_REQUIRED")
				expectWriteFailure(t, f.DeleteBranch(ctx, r, actor, "topic", root.CommitOID), 409, "DELETE_DENIED")
				_, err = f.CherryPick(ctx, r, actor, delivery.CherryPickRequest{TargetBranch: "topic"})
				expectWriteFailure(t, err, 409, "PULL_REQUEST_REQUIRED")
				for _, req := range []delivery.RevertRequest{{TargetBranch: "topic"}, {TargetBranch: "main", CreateBranch: "topic"}} {
					_, err = f.RevertCommit(ctx, r, actor, req)
					expectWriteFailure(t, err, 409, "PULL_REQUEST_REQUIRED")
				}
				_, err = f.MergePullRequest(ctx, r, actor, delivery.MergeRequest{})
				expectWriteFailure(t, err, 403, "FORBIDDEN")
			}
			got, err := f.Blob(ctx, r, "topic", "file", 0)
			if err != nil || got.CommitOID != root.CommitOID {
				t.Fatalf("ref changed: %+v %v", got, err)
			}
			for _, bad := range []id.UserID{"", id.UserID(r.WorkspaceID)} {
				expectWriteFailure(t, f.CreateBranch(ctx, r, bad, "invalid", "main"), 400, "INVALID_GIT_REQUEST")
			}
			f.store.inactive.Store(true)
			expectWriteFailure(t, f.CreateBranch(ctx, r, id.UserID(r.OwnerID), "invalid", "main"), 403, "FORBIDDEN")
		})
	}
}
