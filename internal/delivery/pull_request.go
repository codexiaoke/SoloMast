package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// PullRequestStore keeps Git I/O outside transactions that record review facts and audit entries.
type PullRequestStore interface {
	CreatePullRequest(context.Context, Repository, PullRequest) (PullRequest, error)
	ListPullRequests(context.Context, Repository, PullFilter) ([]PullRequest, error)
	PullRequest(context.Context, Repository, int32) (PullRequest, error)
	PullRevision(context.Context, Repository, string, int32) (PullRevision, error)
	UpdatePullRequest(ctx context.Context, r Repository, actor string, p PullRequest, refresh, validateReviewers bool) (PullRequest, error)
	CountUnresolvedPRThreads(context.Context, Repository, string) (int, error)
	ListPRThreads(context.Context, Repository, PullRequest) ([]PRThread, error)
	CreatePRThread(context.Context, Repository, PullRequest, PRThread, PRComment) (PRThread, error)
	ReplyPRThread(context.Context, Repository, PullRequest, PRComment) (PRComment, error)
	SetPRThreadResolved(ctx context.Context, r Repository, p PullRequest, actor, thread string, resolved bool) error
	ListPRReviews(context.Context, Repository, PullRequest) ([]PRReviewEntry, error)
	SubmitPRReview(context.Context, Repository, PullRequest, PRReviewEntry) (PRReviewEntry, error)
	DismissPRReview(ctx context.Context, r Repository, p PullRequest, actor, review string, admin bool) error
	ListPRChecks(context.Context, Repository, PullRequest) ([]PRCheckEntry, error)
	UpsertPRCheck(context.Context, Repository, PullRequest, PRCheckEntry) (PRCheckEntry, error)
	BeginPRMerge(ctx context.Context, r Repository, p PullRequest, actor, op string, strategy MergeStrategy) error
	FinishPRMerge(ctx context.Context, r Repository, p PullRequest, actor, op string, result *MergeResult) (PullRequest, error)
}

// PullRevision pins both inputs independently of moving branches.
type PullRevision struct {
	SourceSnapshot                     *Repository `json:"-"`
	ID, HeadOID, BaseOID, MergeBaseOID string
	RevisionNumber                     int32
	CreatedAt                          time.Time
}

// PullRequest keeps the current snapshot even after its source is deleted.
type PullRequest struct {
	SourceWorkspaceID, SourceRepositoryID                               string
	ConfirmPublicContribution                                           bool
	ID, AuthorID, Title, Description, State, SourceBranch, TargetBranch string
	Number                                                              int32
	CurrentRevision                                                     PullRevision
	SourceMissing                                                       bool
	ReviewerIDs                                                         []string
	MergeStrategy                                                       MergeStrategy
	MergeCommitOID                                                      string
	MergeOperationID, MergeActorID                                      string
	MergeCandidate                                                      *MergeResult
	RebasedCommits                                                      []RebasedCommit
	MergedBy                                                            *string
	MergedAt, ClosedAt                                                  *time.Time
	CreatedAt, UpdatedAt                                                time.Time
}

// PullFilter scopes and pages requests by descending repository number.
type PullFilter struct {
	PublicOnly                        bool
	State, SourceBranch, TargetBranch string
	Limit, Offset                     int32
}

// CreatePullInput excludes server-assigned authorship and revision fields.
type CreatePullInput struct {
	SourceWorkspaceID, SourceRepositoryID          string
	ConfirmPublicContribution                      bool
	SourceBranch, TargetBranch, Title, Description string
	Draft                                          bool
	ReviewerIDs                                    []string
}

// PullPatch distinguishes omission from clearing assigned reviewers.
type PullPatch struct {
	Title, Description, State *string
	ReviewerIDs               *[]string
}

// PullDetail summarizes the current head while retaining unresolved older discussions.
type PullDetail struct {
	PullRequest
	Approved, ChangesRequested, Commented, UnresolvedThreads int
	Checks                                                   []PRCheckEntry
}

// PRThread keeps the original anchor when the source advances.
type PRThread struct {
	ID, RevisionID, HeadOID, Path, Side, CreatedBy string
	Line                                           int32
	Outdated                                       bool
	ResolvedAt                                     *time.Time
	ResolvedBy                                     *string
	CreatedAt, UpdatedAt                           time.Time
	Comments                                       []PRComment
}

// PRComment is an immutable discussion message.
type PRComment struct {
	ID, ThreadID, AuthorID, Body string
	CreatedAt, UpdatedAt         time.Time
}

// PRThreadInput optionally pins the head seen by the commenter.
type PRThreadInput struct {
	Path, Side, Body, ExpectedHeadOID string
	Line                              int32
}

// PRReviewEntry retains dismissed and superseded reviews for history.
type PRReviewEntry struct {
	ID, RevisionID, HeadOID, ReviewerID, State, Body string
	Outdated                                         bool
	DismissedAt                                      *time.Time
	DismissedBy                                      *string
	CreatedAt                                        time.Time
}

// PRCheckEntry identifies the actor behind the latest result for a named check.
type PRCheckEntry struct {
	ID, HeadOID, Name, Status, Summary, DetailsURL, UpdatedBy string
	UpdatedAt                                                 time.Time
}

// PullMergeability includes every blocking rule, even when Git also found conflicts.
type PullMergeability struct {
	HeadOID, BaseOID string
	Mergeable        bool
	ConflictFiles    []string
	PolicyDecision   PolicyDecision
}

// MergePullInput requires confirmation of both displayed branch tips.
type MergePullInput struct {
	ExpectedHeadOID, ExpectedBaseOID, Message string
	Strategy                                  MergeStrategy
	DeleteSourceBranch                        bool
}

// PullMergeResult separates optional cleanup from the committed merge.
type PullMergeResult struct {
	PullRequest         PullRequest
	SourceBranchDeleted bool
}

// RevertPullInput selects a direct inverse commit or a new review branch.
type RevertPullInput struct {
	CreatePullRequest                      bool
	RevertBranch, ExpectedHeadOID, Message string
}

// PullRevertResult links an inverse commit to its optional review.
type PullRevertResult struct {
	Result      RevertResult
	PullRequest *PullRequest
}

func invalidPull() error {
	return apperr.InvalidArgument("INVALID_PULL_REQUEST", "Specify valid pull request fields.")
}

func changedPull() error {
	return apperr.Conflict("REF_CHANGED", "The reviewed branches changed. Refresh the pull request and retry.")
}

func validPullText(value string, max int) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= max
}

func (p PullRequest) validate(target Repository) error {
	if p.Title == "" || !validPullText(p.Title, 255) || !validPullText(p.Description, 20000) ||
		!ValidBranch(p.SourceBranch) || !ValidBranch(p.TargetBranch) || !p.crossRepo(target) && p.SourceBranch == p.TargetBranch {
		return invalidPull()
	}
	for _, member := range p.ReviewerIDs {
		if _, err := id.ParseUser(member); err != nil {
			return invalidPull()
		}
	}
	return nil
}

func (p PullRequest) active() bool { return p.State == "open" || p.State == "draft" }

func (s *Service) pullAccess(ctx context.Context, a Scope, repo string, number int32, action RepositoryAction) (Repository, PullRequest, EffectivePermissions, error) {
	r, perms, err := s.repoAccess(ctx, a, repo, action, false)
	if err == nil {
		err = r.ready()
	}
	if err != nil {
		return r, PullRequest{}, nil, err
	}
	p, err := s.store.PullRequest(ctx, r, number)
	return r, p, perms, err
}

// External authors can refresh and discuss their own public contributions
// without acquiring access to the target's internal checks or other proposals.
func (s *Service) proposalAccess(ctx context.Context, a Scope, repo string, number int32) (Repository, PullRequest, EffectivePermissions, error) {
	r, p, perms, err := s.pullAccess(ctx, a, repo, number, ActionRead)
	if app, ok := apperr.As(err); !ok || app.Kind != apperr.KindNotFound && app.Kind != apperr.KindForbidden {
		return r, p, perms, err
	}
	target, lookup := s.contributionRepo(ctx, a, repo)
	if lookup == nil && target.Visibility == "public" {
		proposal, lookup := s.store.PullRequest(ctx, target, number)
		if lookup == nil && proposal.crossRepo(target) && proposal.ConfirmPublicContribution && proposal.AuthorID == a.User.String() {
			return target, proposal, EffectivePermissions{}, nil
		}
	}
	return r, p, perms, err
}

func (s *Service) editPull(ctx context.Context, a Scope, repo string, number int32) (Repository, PullRequest, EffectivePermissions, error) {
	r, p, perms, err := s.proposalAccess(ctx, a, repo, number)
	if err == nil && (!p.crossRepo(r) || p.AuthorID != a.User.String()) {
		err = s.access.CanWriteWorkspace(ctx, a.User, a.Workspace)
	}
	if err == nil {
		err = r.writable()
	}
	return r, p, perms, err
}

func (s *Service) revision(ctx context.Context, r Repository, number int32, base, head string) (PullRevision, error) {
	check, err := s.host.CheckMerge(ctx, r, base, head)
	if err != nil {
		return PullRevision{}, hostError(err)
	}
	return PullRevision{ID: id.NewPullRevision(), RevisionNumber: number, HeadOID: check.HeadOID, BaseOID: check.BaseOID, MergeBaseOID: check.MergeBaseOID}, nil
}

// CreatePullRequest resolves only branch refs, never same-named tags or object abbreviations.
func (s *Service) CreatePullRequest(ctx context.Context, a Scope, repo string, in CreatePullInput) (PullRequest, error) {
	sourceWS, sourceID := cmp.Or(in.SourceWorkspaceID, a.Workspace.String()), cmp.Or(in.SourceRepositoryID, repo)
	if _, err := id.ParseWorkspace(sourceWS); err != nil || !id.ValidRepository(sourceID) || sourceID == repo && sourceWS != a.Workspace.String() {
		return PullRequest{}, invalidPull()
	}
	var r Repository
	var err error
	if sourceID != repo {
		r, err = s.contributionRepo(ctx, a, repo)
		if err == nil && in.ReviewerIDs != nil {
			// Reject even empty reviewer lists before validating individual member IDs.
			if _, e := s.authorizeRepo(ctx, a, repo, ActionRead); e != nil {
				return PullRequest{}, forbidden()
			}
		}
	} else {
		r, err = s.authorizeRepo(ctx, a, repo, ActionContribute)
	}
	if err != nil {
		return PullRequest{}, err
	}
	if err = r.writable(); err != nil {
		return PullRequest{}, err
	}
	p := PullRequest{SourceWorkspaceID: sourceWS, SourceRepositoryID: sourceID, ConfirmPublicContribution: in.ConfirmPublicContribution,
		ID: id.NewPullRequest(), AuthorID: a.User.String(), State: "open", SourceBranch: in.SourceBranch, TargetBranch: in.TargetBranch,
		Title: strings.TrimSpace(in.Title), Description: in.Description, ReviewerIDs: in.ReviewerIDs}
	if in.Draft {
		p.State = "draft"
	}
	if p.ReviewerIDs == nil {
		p.ReviewerIDs = []string{}
	}
	if err = p.validate(r); err != nil {
		return PullRequest{}, err
	}
	if p.crossRepo(r) {
		p.CurrentRevision, err = s.crossRevision(ctx, r, p)
	} else {
		p.CurrentRevision, err = s.revision(ctx, r, 1, "refs/heads/"+p.TargetBranch, "refs/heads/"+p.SourceBranch)
	}
	if err != nil {
		return PullRequest{}, err
	}
	saved, err := s.store.CreatePullRequest(ctx, r, p)
	if err == nil {
		s.pullEvent(ctx, r, saved, "opened")
	}
	return saved, err
}

func (s *Service) pulls(ctx context.Context, r Repository, filter PullFilter) ([]PullRequest, error) {
	if filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || filter.Offset > 1000000 ||
		filter.SourceBranch != "" && !ValidBranch(filter.SourceBranch) || filter.TargetBranch != "" && !ValidBranch(filter.TargetBranch) ||
		!slices.Contains([]string{"", "draft", "open", "closed", "merged"}, filter.State) {
		return nil, invalidPull()
	}
	return s.store.ListPullRequests(ctx, r, filter)
}

// ListPullRequests applies repository authorization before filtering.
func (s *Service) ListPullRequests(ctx context.Context, a Scope, repo string, filter PullFilter) ([]PullRequest, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	return s.pulls(ctx, r, filter)
}

// GetPullRequest reports the recorded revision without requiring a live Git connection.
func (s *Service) GetPullRequest(ctx context.Context, a Scope, repo string, number int32) (PullDetail, error) {
	r, p, _, err := s.pullAccess(ctx, a, repo, number, ActionRead)
	if err != nil {
		return PullDetail{}, err
	}
	d, _, err := s.pullFacts(ctx, r, p)
	return d, err
}

func liveTip(refs []Ref, branch string) string {
	for _, ref := range refs {
		if ref.Name == "refs/heads/"+branch {
			return ref.OID
		}
	}
	return ""
}

// observe leaves closed history unchanged unless the user explicitly reopens it.
func (s *Service) observe(ctx context.Context, r Repository, p *PullRequest) (bool, error) {
	if p.crossRepo(r) {
		next, err := s.crossRevision(ctx, r, *p)
		missing := p.SourceMissing
		if app, ok := apperr.As(err); ok && (app.Kind == apperr.KindNotFound || app.Kind == apperr.KindForbidden) {
			p.SourceMissing = true
			return !missing, nil
		}
		if err != nil {
			return false, err
		}
		p.SourceMissing = false
		if next.HeadOID == p.CurrentRevision.HeadOID && next.BaseOID == p.CurrentRevision.BaseOID {
			p.CurrentRevision.SourceSnapshot = next.SourceSnapshot
			return missing, nil
		}
		p.CurrentRevision = next
		return true, nil
	}
	refs, err := s.host.Refs(ctx, r)
	if err != nil {
		return false, hostError(err)
	}
	head, base := liveTip(refs, p.SourceBranch), liveTip(refs, p.TargetBranch)
	missing := p.SourceMissing
	p.SourceMissing = head == ""
	if p.SourceMissing {
		return !missing, nil
	}
	if base == "" {
		return false, apperr.Conflict("REF_CHANGED", "The target branch no longer exists.")
	}
	rev := p.CurrentRevision
	if rev.HeadOID == head && rev.BaseOID == base {
		return missing, nil
	}
	p.CurrentRevision, err = s.revision(ctx, r, rev.RevisionNumber+1, base, head)
	return true, err
}

// UpdatePullRequest checks live tips before reopening and never rewrites merged history.
func (s *Service) UpdatePullRequest(ctx context.Context, a Scope, repo string, number int32, patch PullPatch) (PullRequest, error) {
	r, p, perms, err := s.editPull(ctx, a, repo, number)
	if err != nil {
		return PullRequest{}, err
	}
	if p.AuthorID != a.User.String() && !perms[ActionMerge] && !perms[ActionAdmin] {
		return PullRequest{}, forbidden()
	}
	if patch.ReviewerIDs != nil && !perms[ActionRead] {
		return PullRequest{}, forbidden()
	}
	if patch == (PullPatch{}) {
		return PullRequest{}, invalidPull()
	}
	next := ruleValue(patch.State, p.State)
	allowed := next == p.State || next == "open" && (p.State == "draft" || p.State == "closed") || next == "closed" && p.active()
	if p.State == "merged" || !allowed {
		return PullRequest{}, apperr.Conflict("INVALID_PR_STATE", "This pull request cannot transition to the requested state.")
	}
	p.Title = strings.TrimSpace(ruleValue(patch.Title, p.Title))
	p.Description = ruleValue(patch.Description, p.Description)
	p.ReviewerIDs = ruleValue(patch.ReviewerIDs, p.ReviewerIDs)
	if err = p.validate(r); err != nil {
		return PullRequest{}, err
	}
	if p.State == "closed" && next == "open" {
		if _, err = s.observe(ctx, r, &p); err != nil {
			return PullRequest{}, err
		}
		if p.SourceMissing {
			return PullRequest{}, changedPull()
		}
	}
	previous := p.State
	p.State = next
	saved, err := s.store.UpdatePullRequest(ctx, r, a.User.String(), p, false, patch.ReviewerIDs != nil)
	if err == nil && next != previous {
		action := next
		if previous == "closed" {
			action = "reopened"
		}
		s.pullEvent(ctx, r, saved, action)
	}
	return visibleProposal(saved, perms), err
}

func visibleProposal(p PullRequest, perms EffectivePermissions) PullRequest {
	// Filter the response only. An external edit must preserve the target's assignments.
	if !perms[ActionRead] {
		p.ReviewerIDs = []string{}
	}
	return p
}

func (s *Service) refresh(ctx context.Context, r Repository, actor string, p PullRequest) (PullRequest, error) {
	if r.ArchivedAt != nil || p.MergeOperationID != "" || !p.active() {
		return p, nil
	}
	changed, err := s.observe(ctx, r, &p)
	if err != nil || !changed {
		return p, err
	}
	return s.store.UpdatePullRequest(ctx, r, actor, p, true, false)
}

// RefreshPullRequest appends a revision only when one of the live OIDs changes.
func (s *Service) RefreshPullRequest(ctx context.Context, a Scope, repo string, number int32) (PullRequest, error) {
	r, p, perms, err := s.proposalAccess(ctx, a, repo, number)
	if err != nil {
		return PullRequest{}, err
	}
	if err = r.writable(); err != nil {
		return PullRequest{}, err
	}
	if p.MergeOperationID != "" {
		p, err = s.reconcilePRMerge(ctx, r, p)
		if err != nil || p.State == "merged" {
			return visibleProposal(p, perms), err
		}
	}
	p, err = s.refresh(ctx, r, a.User.String(), p)
	return visibleProposal(p, perms), err
}

func (s *Service) pullDiff(ctx context.Context, r Repository, p PullRequest, version *int32, file string) (CompareResult, error) {
	v := p.CurrentRevision
	if version != nil {
		if *version < 1 {
			return CompareResult{}, invalidPull()
		}
		var err error
		v, err = s.store.PullRevision(ctx, r, p.ID, *version)
		if err != nil {
			return CompareResult{}, err
		}
	}
	opts := CompareOptions{Base: v.BaseOID, Head: v.HeadOID, ThreeDot: true, Path: file}
	if p.crossRepo(r) {
		return browseResult(s.host.CompareCrossRepoPRSnapshot(ctx, r, p.ID, opts))
	}
	return browseResult(s.host.Compare(ctx, r, opts))
}

// GetPullRequestDiff uses the original snapshot for explicit historical requests.
func (s *Service) GetPullRequestDiff(ctx context.Context, a Scope, repo string, number int32, version *int32, file string) (CompareResult, error) {
	r, p, _, err := s.proposalAccess(ctx, a, repo, number)
	if err == nil && version == nil {
		p, err = s.refresh(ctx, r, a.User.String(), p)
	}
	if err != nil {
		return CompareResult{}, err
	}
	return s.pullDiff(ctx, r, p, version, file)
}

// ListPRThreads includes all messages even when a thread is outdated.
func (s *Service) ListPRThreads(ctx context.Context, a Scope, repo string, number int32) ([]PRThread, error) {
	r, p, perms, err := s.proposalAccess(ctx, a, repo, number)
	if err != nil {
		return nil, err
	}
	threads, err := s.store.ListPRThreads(ctx, r, p)
	if err != nil || perms[ActionRead] {
		return threads, err
	}
	// External replies need the thread key but no internal member, revision or comment IDs.
	for i, t := range threads {
		comments := make([]PRComment, len(t.Comments))
		for j, c := range t.Comments {
			comments[j] = PRComment{Body: c.Body, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
		}
		threads[i] = PRThread{ID: t.ID, HeadOID: t.HeadOID, Path: t.Path, Side: t.Side, Line: t.Line, Outdated: t.Outdated, ResolvedAt: t.ResolvedAt, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Comments: comments}
	}
	return threads, nil
}

func (s *Service) discuss(ctx context.Context, a Scope, repo string, number int32) (Repository, PullRequest, error) {
	r, p, perms, err := s.editPull(ctx, a, repo, number)
	if err == nil && !perms[ActionReview] && !perms[ActionContribute] && p.AuthorID != a.User.String() {
		err = forbidden()
	}
	return r, p, err
}

func (in PRThreadInput) valid() bool {
	if strings.TrimSpace(in.Body) == "" || !validPullText(in.Body, 20000) {
		return false
	}
	if in.Path == "" {
		return in.Side == "" && in.Line == 0
	}
	return (in.Side == "left" || in.Side == "right") && in.Line > 0 && len(in.Path) <= 4096 && path.Clean(in.Path) == in.Path &&
		!path.IsAbs(in.Path) && in.Path != "." && in.Path != ".." && !strings.HasPrefix(in.Path, "../") &&
		!strings.Contains(in.Path, "\\") && strings.IndexFunc(in.Path, unicode.IsControl) < 0
}

func (s *Service) reviewHead(ctx context.Context, r Repository, a Scope, p PullRequest, expected string) (PullRequest, error) {
	p, err := s.refresh(ctx, r, a.User.String(), p)
	if err != nil {
		return PullRequest{}, err
	}
	if !p.active() {
		return PullRequest{}, apperr.Conflict("PR_NOT_OPEN", "The pull request must be active.")
	}
	if p.SourceMissing || expected != "" && p.CurrentRevision.HeadOID != expected {
		return PullRequest{}, changedPull()
	}
	return p, nil
}

// CreatePRThread pins both the anchor and first comment in one transaction.
func (s *Service) CreatePRThread(ctx context.Context, a Scope, repo string, number int32, in PRThreadInput) (PRThread, error) {
	r, p, err := s.discuss(ctx, a, repo, number)
	if err != nil {
		return PRThread{}, err
	}
	if !in.valid() {
		return PRThread{}, apperr.InvalidArgument("INVALID_PR_THREAD", "Specify a message and a valid file, side and positive line, or omit the anchor.")
	}
	p, err = s.reviewHead(ctx, r, a, p, in.ExpectedHeadOID)
	if err != nil {
		return PRThread{}, err
	}
	if in.Path != "" {
		diff, err := s.pullDiff(ctx, r, p, nil, in.Path)
		if err != nil {
			return PRThread{}, err
		}
		if !slices.ContainsFunc(diff.Files, func(f DiffFileStat) bool {
			return f.Path == in.Path || in.Side == "left" && f.OldPath == in.Path
		}) {
			return PRThread{}, apperr.InvalidArgument("INVALID_PR_THREAD", "Select a changed file in this revision.")
		}
	}
	t := PRThread{ID: id.NewPRThread(), RevisionID: p.CurrentRevision.ID, HeadOID: p.CurrentRevision.HeadOID, Path: in.Path, Side: in.Side, Line: in.Line, CreatedBy: a.User.String()}
	return s.store.CreatePRThread(ctx, r, p, t, PRComment{ID: id.NewPRComment(), ThreadID: t.ID, AuthorID: t.CreatedBy, Body: in.Body})
}

// ReplyPRThread permits follow-up on outdated discussions.
func (s *Service) ReplyPRThread(ctx context.Context, a Scope, repo string, number int32, thread, body string) (PRComment, error) {
	r, p, err := s.discuss(ctx, a, repo, number)
	if err != nil {
		return PRComment{}, err
	}
	if !id.ValidPRThread(thread) || strings.TrimSpace(body) == "" || !validPullText(body, 20000) {
		return PRComment{}, invalidPull()
	}
	return s.store.ReplyPRThread(ctx, r, p, PRComment{ID: id.NewPRComment(), ThreadID: thread, AuthorID: a.User.String(), Body: body})
}

// SetPRThreadResolved resolves or reopens one discussion in its original PR.
func (s *Service) SetPRThreadResolved(ctx context.Context, a Scope, repo string, number int32, thread string, resolved bool) error {
	r, p, err := s.discuss(ctx, a, repo, number)
	if err != nil {
		return err
	}
	if !id.ValidPRThread(thread) {
		return invalidPull()
	}
	return s.store.SetPRThreadResolved(ctx, r, p, a.User.String(), thread, resolved)
}

// ListPRReviews includes the head and dismissal information for every review.
func (s *Service) ListPRReviews(ctx context.Context, a Scope, repo string, number int32) ([]PRReviewEntry, error) {
	r, p, _, err := s.pullAccess(ctx, a, repo, number, ActionRead)
	if err != nil {
		return nil, err
	}
	return s.store.ListPRReviews(ctx, r, p)
}

// SubmitPRReview takes the reviewer identity exclusively from the authenticated session.
func (s *Service) SubmitPRReview(ctx context.Context, a Scope, repo string, number int32, state, body, expected string) (PRReviewEntry, error) {
	r, p, _, err := s.pullAccess(ctx, a, repo, number, ActionReview)
	if err != nil {
		return PRReviewEntry{}, err
	}
	if !slices.Contains([]string{"commented", "approved", "changes_requested"}, state) || !validPullText(body, 20000) ||
		state == "commented" && strings.TrimSpace(body) == "" ||
		(state != "commented" || expected != "") && (!pullOID.MatchString(expected) || strings.Trim(expected, "0") == "") {
		return PRReviewEntry{}, invalidPull()
	}
	p, err = s.reviewHead(ctx, r, a, p, expected)
	if err != nil {
		return PRReviewEntry{}, err
	}
	return s.store.SubmitPRReview(ctx, r, p, PRReviewEntry{ID: id.NewPRReview(), RevisionID: p.CurrentRevision.ID, HeadOID: p.CurrentRevision.HeadOID, ReviewerID: a.User.String(), State: state, Body: body})
}

// DismissPRReview preserves the original vote and restricts withdrawal to its author or an administrator.
func (s *Service) DismissPRReview(ctx context.Context, a Scope, repo string, number int32, review string) error {
	r, p, perms, err := s.editPull(ctx, a, repo, number)
	if err != nil {
		return err
	}
	if !id.ValidPRReview(review) {
		return invalidPull()
	}
	return s.store.DismissPRReview(ctx, r, p, a.User.String(), review, perms[ActionAdmin])
}

// ListPRChecks scopes all displayed results to the currently recorded head.
func (s *Service) ListPRChecks(ctx context.Context, a Scope, repo string, number int32) ([]PRCheckEntry, error) {
	r, p, _, err := s.pullAccess(ctx, a, repo, number, ActionRead)
	if err != nil {
		return nil, err
	}
	return s.store.ListPRChecks(ctx, r, p)
}

var pullOID = regexp.MustCompile("^[0-9a-f]{40}([0-9a-f]{24})?$")

func validCheckURL(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && strings.HasPrefix(raw, "https://") && u.Hostname() != "" && u.User == nil &&
		validPullText(raw, 2048) && !strings.Contains(raw, "\\") && strings.IndexFunc(raw, unicode.IsSpace) < 0
}

// UpsertPRCheck never moves an asynchronous result to a different revision.
func (s *Service) UpsertPRCheck(ctx context.Context, a Scope, repo string, number int32, in PRCheckEntry) (PRCheckEntry, error) {
	r, p, perms, err := s.editPull(ctx, a, repo, number)
	if err != nil {
		return PRCheckEntry{}, err
	}
	if !perms[ActionWrite] && !perms[ActionMerge] && !perms[ActionAdmin] {
		return PRCheckEntry{}, forbidden()
	}
	if !pullOID.MatchString(in.HeadOID) || strings.Trim(in.HeadOID, "0") == "" || strings.TrimSpace(in.Name) == "" || !validPullText(in.Name, 255) ||
		strings.IndexFunc(in.Name, unicode.IsControl) >= 0 || !validPullText(in.Summary, 20000) || !validCheckURL(in.DetailsURL) ||
		!slices.Contains([]string{"pending", "passed", "failed"}, in.Status) {
		return PRCheckEntry{}, apperr.InvalidArgument("INVALID_PR_CHECK", "Specify a full head OID, check name, valid status and an optional HTTPS URL.")
	}
	in.ID, in.UpdatedBy = id.NewPRCheck(), a.User.String()
	return s.store.UpsertPRCheck(ctx, r, p, in)
}

// Only the latest decision by a reviewer on a head counts. Comments do not cancel a vote,
// and dismissing the latest decision must not resurrect a superseded approval.
func effectiveReviews(list []PRReviewEntry) []PRReview {
	var effective []PRReview
	seen := make(map[[2]string]bool)
	for _, v := range slices.Backward(list) {
		key := [2]string{v.ReviewerID, v.HeadOID}
		if v.State != "commented" {
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		if v.DismissedAt == nil {
			effective = append(effective, PRReview{ReviewerID: v.ReviewerID, HeadOID: v.HeadOID, State: v.State})
		}
	}
	return effective
}

func (s *Service) pullFacts(ctx context.Context, r Repository, p PullRequest) (PullDetail, []PRReview, error) {
	d := PullDetail{PullRequest: p}
	reviews, err := s.store.ListPRReviews(ctx, r, p)
	if err != nil {
		return d, nil, err
	}
	votes := effectiveReviews(reviews)
	for _, v := range votes {
		if v.HeadOID != p.CurrentRevision.HeadOID {
			continue
		}
		switch v.State {
		case "approved":
			if v.ReviewerID != p.AuthorID {
				d.Approved++
			}
		case "changes_requested":
			d.ChangesRequested++
		case "commented":
			d.Commented++
		}
	}
	d.UnresolvedThreads, err = s.store.CountUnresolvedPRThreads(ctx, r, p.ID)
	if err == nil {
		d.Checks, err = s.store.ListPRChecks(ctx, r, p)
	}
	return d, votes, err
}

func (s *Service) mergeability(ctx context.Context, r Repository, p PullRequest, strategy MergeStrategy) (PullMergeability, error) {
	v := p.CurrentRevision
	out := PullMergeability{HeadOID: v.HeadOID, BaseOID: v.BaseOID}
	// Deleted sources and completed PRs may no longer have a reachable tip.
	var check MergeCheckResult
	if p.active() && !p.SourceMissing {
		var err error
		if p.crossRepo(r) {
			check, err = s.host.CheckCrossRepoMerge(ctx, r, p.ID, v.BaseOID, v.HeadOID)
		} else {
			check, err = s.host.CheckMerge(ctx, r, v.BaseOID, v.HeadOID)
		}
		if err != nil {
			return out, hostError(err)
		}
		out.ConflictFiles = check.ConflictFiles
	}
	d, votes, err := s.pullFacts(ctx, r, p)
	if err != nil {
		return out, err
	}
	rules, err := s.store.ProtectionRules(ctx, r)
	if err != nil {
		return out, err
	}
	in := PRMergePolicyInput{TargetBranch: "refs/heads/" + p.TargetBranch, HeadOID: v.HeadOID, AuthorID: p.AuthorID, State: p.State,
		Strategy: strategy, Mergeable: check.Mergeable || !p.active() || p.SourceMissing, UnresolvedThreads: d.UnresolvedThreads, Reviews: votes}
	for _, c := range d.Checks {
		in.Checks = append(in.Checks, PRCheck{Name: c.Name, HeadOID: c.HeadOID, Status: c.Status})
	}
	out.PolicyDecision = EvaluatePullRequestMerge(rules, in)
	if locked, err := s.store.HasPullMirror(ctx, r); err != nil {
		return out, err
	} else if locked {
		out.PolicyDecision.deny("REPOSITORY_PULL_MIRROR_READONLY", "", "Detach the pull mirror before merging.")
	}
	if p.MergeOperationID != "" {
		out.PolicyDecision.deny("MERGE_RECONCILIATION_REQUIRED", "", "Refresh the pending merge before retrying.")
	}
	if strategy == MergeRebase {
		switch check.RebaseBlocker {
		case "REBASE_LIMIT_EXCEEDED":
			out.PolicyDecision.deny(check.RebaseBlocker, "", "Rebase supports at most 200 commits.")
		case "REBASE_MERGE_COMMIT":
			out.PolicyDecision.deny(check.RebaseBlocker, "", "Rebase cannot replay merge commits.")
		case "EMPTY_COMMIT":
			if v.BaseOID != v.HeadOID {
				out.PolicyDecision.deny(check.RebaseBlocker, "", "There are no commits to rebase.")
			}
		}
	}
	if p.SourceMissing {
		out.PolicyDecision.deny("SOURCE_MISSING", "", "Restore the source branch before merging.")
	}
	if p.active() && v.BaseOID == v.HeadOID {
		out.PolicyDecision.deny("EMPTY_COMMIT", "", "The branches already point to the same commit.")
	}
	out.Mergeable = out.PolicyDecision.Allowed
	return out, nil
}

// GetPullRequestMergeability previews the same protection rules used at merge time.
func (s *Service) GetPullRequestMergeability(ctx context.Context, a Scope, repo string, number int32, strategy MergeStrategy) (PullMergeability, error) {
	r, p, _, err := s.pullAccess(ctx, a, repo, number, ActionRead)
	if err == nil {
		p, err = s.refresh(ctx, r, a.User.String(), p)
	}
	if err != nil {
		return PullMergeability{}, err
	}
	return s.mergeability(ctx, r, p, strategy)
}

func blockedMerge(check PullMergeability) error {
	violations := make([]map[string]string, 0, len(check.PolicyDecision.Violations))
	for _, v := range check.PolicyDecision.Violations {
		violations = append(violations, map[string]string{"code": v.Code, "ruleId": v.RuleID, "message": v.Message})
	}
	problem := apperr.Conflict("PR_MERGE_BLOCKED", check.PolicyDecision.Violations[0].Message)
	problem.Details = map[string]any{"violations": violations, "conflictFiles": check.ConflictFiles}
	return problem
}

func mergeRejected(err error) bool {
	if _, ok := errors.AsType[*MergeConflictError](err); ok {
		return true
	}
	if failure, ok := errors.AsType[controlError](err); ok {
		status, _ := failure.ControlStatus()
		switch status {
		case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict:
			return true
		}
	}
	return false
}

func pendingReceipt(err error) error {
	return apperr.Unavailable("GIT_MERGE_RECEIPT_PENDING", "Merge result unknown. Refresh the pull request to verify the target branch.", err)
}

func (s *Service) reconcilePRMerge(ctx context.Context, r Repository, p PullRequest) (PullRequest, error) {
	// Only an exclusive observation can distinguish a late writer from a failed one.
	refs, err := s.host.MergeReceiptRefs(ctx, r)
	if err != nil {
		return PullRequest{}, pendingReceipt(err)
	}
	tip := liveTip(refs, p.TargetBranch)
	v, c := p.CurrentRevision, p.MergeCandidate
	if p.MergeActorID != "" && tip != "" {
		if tip == v.BaseOID {
			if _, err = s.store.FinishPRMerge(ctx, r, p, p.MergeActorID, p.MergeOperationID, nil); err != nil {
				return PullRequest{}, err
			}
			return s.store.PullRequest(ctx, r, p.Number)
		}
		// Git hashes the tree, all parents, identities and full message. Matching the
		// pre-publish candidate also recovers the original rebase mapping.
		if c != nil && tip == c.ResultOID && c.BaseOID == v.BaseOID && c.HeadOID == v.HeadOID && c.Strategy == p.MergeStrategy && c.TargetBranch == p.TargetBranch {
			saved, err := s.store.FinishPRMerge(ctx, r, p, p.MergeActorID, p.MergeOperationID, c)
			if err == nil {
				s.pullEvent(ctx, r, saved, "merged")
			}
			return saved, err
		}
	}
	return PullRequest{}, apperr.Conflict("MERGE_RECONCILIATION_REQUIRED", "The target does not match the recorded merge. Verify the operation before retrying.")
}

// MergePullRequest claims a reviewed snapshot before the host atomically verifies both refs.
func (s *Service) MergePullRequest(ctx context.Context, a Scope, repo string, number int32, in MergePullInput) (PullMergeResult, error) {
	var out PullMergeResult
	r, p, _, err := s.pullAccess(ctx, a, repo, number, ActionMerge)
	if err != nil {
		return out, err
	}
	if err = s.writableRefs(ctx, r); err != nil {
		return out, err
	}
	if !slices.Contains([]MergeStrategy{MergeCommit, MergeSquash, MergeRebase}, in.Strategy) || !validPullText(in.Message, 20000) {
		return out, invalidPull()
	}
	actor := a.User.String()
	if p.MergeOperationID != "" {
		p, err = s.reconcilePRMerge(ctx, r, p)
		if err != nil {
			return out, err
		}
		if p.State == "merged" {
			return PullMergeResult{PullRequest: p}, nil
		}
	}
	p, err = s.refresh(ctx, r, actor, p)
	if err != nil {
		return out, err
	}
	if p.SourceMissing || in.ExpectedHeadOID != p.CurrentRevision.HeadOID || in.ExpectedBaseOID != p.CurrentRevision.BaseOID {
		return out, changedPull()
	}
	check, err := s.mergeability(ctx, r, p, in.Strategy)
	if err != nil {
		return out, err
	}
	if !check.Mergeable {
		return out, blockedMerge(check)
	}
	// Keep the preflight version. BeginPRMerge rechecks privileges under the repository lock.
	op := id.NewOperation().String()
	if err = s.store.BeginPRMerge(ctx, r, p, actor, op, in.Strategy); err != nil {
		return out, err
	}
	if strings.TrimSpace(in.Message) == "" {
		in.Message = fmt.Sprintf("Merge #%d: %s", number, p.Title)
	}
	person := a.commitIdentity()
	// Once reserved, a client disconnect must not interrupt receipt processing.
	write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	req := MergeRequest{PullRequestID: p.ID, OperationID: op, PolicyVersion: r.PolicyVersion, Strategy: in.Strategy, SourceBranch: p.SourceBranch, TargetBranch: p.TargetBranch,
		ExpectedHeadOID: in.ExpectedHeadOID, ExpectedBaseOID: in.ExpectedBaseOID, Message: in.Message, Author: person, Committer: person}
	var result MergeResult
	var gitErr error
	if p.crossRepo(r) {
		result, gitErr = s.host.MergeCrossRepoPR(write, r, p, actor, req)
	} else {
		result, gitErr = s.host.MergePullRequest(write, r, a.User, req)
	}
	cancel()
	finish, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer done()
	if gitErr != nil {
		if !mergeRejected(gitErr) {
			return out, pendingReceipt(gitErr)
		}
		if _, err = s.store.FinishPRMerge(finish, r, p, actor, op, nil); err != nil {
			return out, err
		}
		return out, hostError(gitErr)
	}
	out.PullRequest, err = s.store.FinishPRMerge(finish, r, p, actor, op, &result)
	if err != nil {
		return out, pendingReceipt(err)
	}
	s.pullEvent(ctx, r, out.PullRequest, "merged")
	if in.DeleteSourceBranch {
		// Cleanup needs a fresh write grant, deletion policy and a separate expected-tip check.
		if p.crossRepo(r) {
			a.Workspace, repo = id.WorkspaceID(p.SourceWorkspaceID), p.SourceRepositoryID
		}
		out.SourceBranchDeleted = s.DeleteBranch(finish, a, repo, p.SourceBranch, in.ExpectedHeadOID) == nil
	}
	return out, err
}

func revertSource(p PullRequest) (string, int, error) {
	if p.State != "merged" || p.MergeCommitOID == "" {
		return "", 0, apperr.Conflict("PR_NOT_MERGED", "Only a merged pull request can be reverted.")
	}
	switch p.MergeStrategy {
	case MergeCommit:
		return p.MergeCommitOID, 1, nil
	case MergeSquash:
		return p.MergeCommitOID, 0, nil
	case MergeRebase:
		if len(p.RebasedCommits) > 1 {
			return "", 0, apperr.Conflict("REVERT_MULTI_COMMIT_UNSUPPORTED", "Revert the rebased commits individually in reverse order.")
		}
		if len(p.RebasedCommits) == 1 {
			return p.RebasedCommits[0].NewOID, 0, nil
		}
	}
	return "", 0, apperr.Conflict("INVALID_MERGE_HISTORY", "The merge history is incomplete.")
}

// RevertPullRequest publishes an inverse commit without resetting either branch.
func (s *Service) RevertPullRequest(ctx context.Context, a Scope, repo string, number int32, in RevertPullInput) (PullRevertResult, error) {
	var out PullRevertResult
	r, p, perms, err := s.pullAccess(ctx, a, repo, number, ActionWrite)
	if err != nil {
		return out, err
	}
	if err = s.writableRefs(ctx, r); err != nil {
		return out, err
	}
	oid, parent, err := revertSource(p)
	if err != nil {
		return out, err
	}
	if !validPullText(in.Message, 20000) || !in.CreatePullRequest && in.RevertBranch != "" {
		return out, invalidPull()
	}
	branch := p.TargetBranch
	if in.CreatePullRequest {
		if !perms[ActionContribute] {
			return out, forbidden()
		}
		if in.RevertBranch == "" {
			suffix := id.NewPullRequest()
			in.RevertBranch = fmt.Sprintf("revert-pr-%d-%s", number, suffix[len(suffix)-8:])
		}
		if !ValidBranch(in.RevertBranch) || in.RevertBranch == p.TargetBranch {
			return out, invalidPull()
		}
		branch = in.RevertBranch
	}
	if in.ExpectedHeadOID == "" {
		refs, err := s.host.Refs(ctx, r)
		if err != nil {
			return out, hostError(err)
		}
		in.ExpectedHeadOID = liveTip(refs, p.TargetBranch)
		if in.ExpectedHeadOID == "" {
			return out, changedPull()
		}
	}
	title := fmt.Sprintf("Revert #%d: %s", number, p.Title)
	if runes := []rune(title); len(runes) > 255 {
		title = string(runes[:255])
	}
	if strings.TrimSpace(in.Message) == "" {
		in.Message = title
	}
	person := a.commitIdentity()
	err = s.write(ctx, a, repo, "git.pr.revert", refWrite{name: branch}, func(current Repository, details map[string]any) error {
		details["pullRequestId"], details["revertedOid"] = p.ID, oid
		var gitErr error
		out.Result, gitErr = s.host.RevertCommit(ctx, current, a.User, RevertRequest{TargetBranch: p.TargetBranch, ExpectedHeadOID: in.ExpectedHeadOID,
			CreateBranch: in.RevertBranch, CommitRef: oid, MainlineParent: parent, Message: in.Message, Author: person, Committer: person})
		details["newCommitOid"] = out.Result.NewCommitOID
		return gitErr
	})
	if err != nil || !in.CreatePullRequest {
		return out, err
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	inverse, err := s.CreatePullRequest(finish, a, repo, CreatePullInput{SourceBranch: branch, TargetBranch: p.TargetBranch, Title: title})
	if err != nil {
		return out, err
	}
	out.PullRequest = &inverse
	return out, nil
}

// PublicPullRequest deliberately excludes user IDs, reviewer assignments and internal checks.
type PublicPullRequest struct {
	Number                                                                                                int32
	Title, Description, State, SourceBranch, TargetBranch, HeadOID, BaseOID, MergeBaseOID, MergeCommitOID string
	SourceMissing                                                                                         bool
	MergedAt, ClosedAt                                                                                    *time.Time
	CreatedAt, UpdatedAt                                                                                  time.Time
}

// PublicPRComment contains only the published discussion text and timestamps.
type PublicPRComment struct {
	Body                 string
	CreatedAt, UpdatedAt time.Time
}

// PublicPRThread exposes the anchor and resolution without internal identifiers.
type PublicPRThread struct {
	HeadOID, Path, Side  string
	Line                 int32
	Outdated             bool
	ResolvedAt           *time.Time
	CreatedAt, UpdatedAt time.Time
	Comments             []PublicPRComment
}

// PublicPRReview exposes review history without member and dismissal actor IDs.
type PublicPRReview struct {
	HeadOID, State, Body string
	Outdated             bool
	DismissedAt          *time.Time
	CreatedAt            time.Time
}

func publicPull(p PullRequest) PublicPullRequest {
	v := p.CurrentRevision
	return PublicPullRequest{Number: p.Number, Title: p.Title, Description: p.Description, State: p.State, SourceBranch: p.SourceBranch, TargetBranch: p.TargetBranch,
		HeadOID: v.HeadOID, BaseOID: v.BaseOID, MergeBaseOID: v.MergeBaseOID, MergeCommitOID: p.MergeCommitOID, SourceMissing: p.SourceMissing,
		MergedAt: p.MergedAt, ClosedAt: p.ClosedAt, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

func (s *Service) publicRequest(ctx context.Context, ws, name string, number int32) (Repository, PullRequest, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return r, PullRequest{}, err
	}
	p, err := s.store.PullRequest(ctx, r, number)
	if err == nil && p.crossRepo(r) && !p.ConfirmPublicContribution {
		return r, PullRequest{}, apperr.NotFound("PULL_REQUEST_NOT_FOUND", "Pull request not found.")
	}
	return r, p, err
}

// PublicListPullRequests rechecks publication before applying any filter.
func (s *Service) PublicListPullRequests(ctx context.Context, ws, name string, filter PullFilter) ([]PublicPullRequest, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return nil, err
	}
	// Publishing the upstream later cannot grant consent on behalf of the author.
	filter.PublicOnly = true
	list, err := s.pulls(ctx, r, filter)
	if err != nil {
		return nil, err
	}
	public := make([]PublicPullRequest, len(list))
	for i, p := range list {
		public[i] = publicPull(p)
	}
	return public, nil
}

// PublicGetPullRequest returns only the last recorded public snapshot.
func (s *Service) PublicGetPullRequest(ctx context.Context, ws, name string, number int32) (PublicPullRequest, error) {
	_, p, err := s.publicRequest(ctx, ws, name, number)
	return publicPull(p), err
}

// PublicGetPullRequestDiff keeps anonymous reads side-effect free and enforces hosting reachability.
func (s *Service) PublicGetPullRequestDiff(ctx context.Context, ws, name string, number int32, version *int32, file string) (CompareResult, error) {
	r, p, err := s.publicRequest(ctx, ws, name, number)
	if err != nil {
		return CompareResult{}, err
	}
	return s.pullDiff(ctx, r, p, version, file)
}

// PublicListPRThreads projects published discussions without internal membership information.
func (s *Service) PublicListPRThreads(ctx context.Context, ws, name string, number int32) ([]PublicPRThread, error) {
	r, p, err := s.publicRequest(ctx, ws, name, number)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ListPRThreads(ctx, r, p)
	if err != nil {
		return nil, err
	}
	public := make([]PublicPRThread, len(list))
	for i, t := range list {
		comments := make([]PublicPRComment, len(t.Comments))
		for j, c := range t.Comments {
			comments[j] = PublicPRComment{Body: c.Body, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
		}
		public[i] = PublicPRThread{HeadOID: t.HeadOID, Path: t.Path, Side: t.Side, Line: t.Line, Outdated: t.Outdated, ResolvedAt: t.ResolvedAt, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Comments: comments}
	}
	return public, nil
}

// PublicListPRReviews returns public decisions independently of internal approval gates.
func (s *Service) PublicListPRReviews(ctx context.Context, ws, name string, number int32) ([]PublicPRReview, error) {
	r, p, err := s.publicRequest(ctx, ws, name, number)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ListPRReviews(ctx, r, p)
	if err != nil {
		return nil, err
	}
	public := make([]PublicPRReview, len(list))
	for i, v := range list {
		public[i] = PublicPRReview{HeadOID: v.HeadOID, State: v.State, Body: v.Body, Outdated: v.Outdated, DismissedAt: v.DismissedAt, CreatedAt: v.CreatedAt}
	}
	return public, nil
}
