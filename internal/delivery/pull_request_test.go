package delivery

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func TestPRThreadInput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		file, side string
		line       int32
		valid      bool
	}{
		{"", "", 0, true}, {"a.txt", "left", 1, true}, {"src/说明.txt", "right", 42, true},
		{"", "right", 1, false}, {"a", "", 1, false}, {"a", "right", 0, false}, {"a", "other", 1, false},
		{"../a", "left", 1, false}, {"dir/../a", "left", 1, false}, {"/tmp/file", "right", 1, false},
		{"a\\b", "right", 1, false}, {"a\x00b", "left", 1, false},
	} {
		in := PRThreadInput{Path: tc.file, Side: tc.side, Line: tc.line, Body: "text"}
		if in.valid() != tc.valid {
			t.Errorf("unexpected anchor validity for %+v", in)
		}
	}
}

func TestPRCheckURL(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "https://ci.example.test/run?id=a#build", "https://ci.example.test:8443/"} {
		if !validCheckURL(raw) {
			t.Errorf("rejected %q", raw)
		}
	}
	for _, raw := range []string{"javascript:alert(1)", "//bad", "http://bad", "https://", "https:///bad", "https://:123", " https://ci.test",
		"https://user:secret@ci.test", "https://host\\evil", "https://ci.test/\nx", "https://" + strings.Repeat("a", 2049)} {
		if validCheckURL(raw) {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestPREffectiveReviews(t *testing.T) {
	t.Parallel()
	votes := []PRReviewEntry{
		{ReviewerID: "a", HeadOID: "old", State: "approved"},
		{ReviewerID: "a", HeadOID: "new", State: "changes_requested"},
		{ReviewerID: "a", HeadOID: "new", State: "approved"},
		{ReviewerID: "a", HeadOID: "new", State: "commented"},
		{ReviewerID: "b", HeadOID: "new", State: "approved"},
		{ReviewerID: "b", HeadOID: "new", State: "changes_requested", DismissedAt: new(time.Now())},
	}
	want := []PRReview{{ReviewerID: "a", HeadOID: "new", State: "commented"}, {ReviewerID: "a", HeadOID: "new", State: "approved"}, {ReviewerID: "a", HeadOID: "old", State: "approved"}}
	if diff := cmp.Diff(want, effectiveReviews(votes)); diff != "" {
		t.Fatal(diff)
	}
}

type pullHost struct {
	Hosting
	cancel context.CancelFunc
	merged MergeRequest
	err    error
}

func (*pullHost) Refs(context.Context, Repository) ([]Ref, error) {
	return []Ref{{Name: "refs/heads/topic", OID: "head"}, {Name: "refs/heads/main", OID: "base"}}, nil
}

func (*pullHost) CheckMerge(_ context.Context, _ Repository, base, head string) (MergeCheckResult, error) {
	return MergeCheckResult{BaseOID: base, HeadOID: head, Mergeable: true}, nil
}

func (h *pullHost) MergePullRequest(_ context.Context, _ Repository, in MergeRequest) (MergeResult, error) {
	h.merged = in
	h.cancel()
	return MergeResult{Strategy: in.Strategy, ResultOID: "result"}, h.err
}

type pullStore struct {
	Store
	r        Repository
	p        PullRequest
	op       string
	finished bool
}

func (s *pullStore) ByID(context.Context, string, string) (Repository, error) { return s.r, nil }
func (s *pullStore) PullRequest(context.Context, Repository, int32) (PullRequest, error) {
	return s.p, nil
}
func (*pullStore) ListPRReviews(context.Context, Repository, PullRequest) ([]PRReviewEntry, error) {
	return nil, nil
}
func (*pullStore) CountUnresolvedPRThreads(context.Context, Repository, string) (int, error) {
	return 0, nil
}
func (*pullStore) ListPRChecks(context.Context, Repository, PullRequest) ([]PRCheckEntry, error) {
	return nil, nil
}
func (*pullStore) ProtectionRules(context.Context, Repository) ([]ProtectionRule, error) {
	return nil, nil
}
func (*pullStore) CanReadWorkspace(context.Context, id.UserID, id.WorkspaceID) error  { return nil }
func (*pullStore) CanWriteWorkspace(context.Context, id.UserID, id.WorkspaceID) error { return nil }
func (s *pullStore) BeginPRMerge(_ context.Context, _ Repository, _ PullRequest, _, op string, _ MergeStrategy) error {
	s.op = op
	return nil
}
func (s *pullStore) FinishPRMerge(ctx context.Context, _ Repository, _ PullRequest, _, op string, result *MergeResult) (PullRequest, error) {
	if ctx.Err() != nil {
		return PullRequest{}, ctx.Err()
	}
	s.finished = s.op != "" && s.op == op
	if result != nil {
		s.p.State = "merged"
	}
	return s.p, nil
}

type pullRefChanged struct{}

func (pullRefChanged) Error() string                { return "late branch update" }
func (pullRefChanged) ControlStatus() (int, string) { return 409, "REF_CHANGED" }

func TestPRMergeReceiptAfterDisconnect(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, state string
		gitErr      error
	}{
		{"published", "merged", nil}, {"late source update", "open", pullRefChanged{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a := Scope{Workspace: id.NewWorkspace(), User: id.NewUser()}
			store := &pullStore{r: Repository{ID: id.NewRepository(), WorkspaceID: a.Workspace.String(), OwnerID: a.User.String(), State: "ready"},
				p: PullRequest{ID: id.NewPullRequest(), Number: 1, State: "open", SourceBranch: "topic", TargetBranch: "main", CurrentRevision: PullRevision{HeadOID: "head", BaseOID: "base"}}}
			host := &pullHost{cancel: cancel, err: tc.gitErr}
			svc := New(store, store, host)
			_, err := svc.MergePullRequest(ctx, a, store.r.ID, 1, MergePullInput{ExpectedHeadOID: "head", ExpectedBaseOID: "base", Strategy: MergeSquash})
			if tc.gitErr == nil && err != nil {
				t.Fatal(err)
			}
			if problem, ok := apperr.As(err); tc.gitErr != nil && (!ok || problem.Code != "REF_CHANGED") {
				t.Fatalf("wrong error: %v", err)
			}
			if !store.finished || store.p.State != tc.state || host.merged.ExpectedHeadOID != "head" || host.merged.ExpectedBaseOID != "base" {
				t.Fatalf("lost reviewed inputs or receipt: %+v %+v", store, host.merged)
			}
		})
	}
}
