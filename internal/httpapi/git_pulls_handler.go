package httpapi

import (
	"context"

	"solomast/internal/delivery"
	"solomast/internal/httpapi/generated"
)

func pullItems[T, U any](list []T, convert func(T) U) []U {
	out := make([]U, len(list))
	for i, item := range list {
		out[i] = convert(item)
	}
	return out
}

func pullFilter(q generated.ListGitPullRequestsParams) delivery.PullFilter {
	f := delivery.PullFilter{Limit: 30, State: derefString((*string)(q.State)), SourceBranch: derefString(q.SourceBranch), TargetBranch: derefString(q.TargetBranch)}
	if q.Limit != nil {
		f.Limit = *q.Limit
	}
	if q.Offset != nil {
		f.Offset = *q.Offset
	}
	return f
}

func pullDTO(p delivery.PullRequest) generated.GitPullRequest {
	v := p.CurrentRevision
	out := generated.GitPullRequest{Id: p.ID, AuthorId: p.AuthorID, Number: p.Number, Title: p.Title, Description: p.Description, State: generated.GitPullState(p.State),
		SourceWorkspaceId: &p.SourceWorkspaceID, SourceRepositoryId: &p.SourceRepositoryID, ConfirmPublicContribution: &p.ConfirmPublicContribution,
		SourceBranch: p.SourceBranch, TargetBranch: p.TargetBranch, SourceMissing: p.SourceMissing, HeadOid: v.HeadOID, BaseOid: v.BaseOID,
		MergeBaseOid: v.MergeBaseOID, CurrentRevisionId: v.ID, ReviewerIds: p.ReviewerIDs, MergedAt: p.MergedAt, MergedBy: p.MergedBy,
		ClosedAt: p.ClosedAt, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		RebasedCommits: pullItems(p.RebasedCommits, func(c delivery.RebasedCommit) generated.GitRebasedCommit {
			return generated.GitRebasedCommit{NewOid: c.NewOID, OldOid: c.OldOID}
		})}
	if p.MergeCommitOID != "" {
		out.MergeCommitOid = &p.MergeCommitOID
		out.MergeStrategy = new(generated.GitMergeStrategy(p.MergeStrategy))
	}
	return out
}

func pullDetailDTO(d delivery.PullDetail) generated.GitPullRequestDetail {
	p, v := pullDTO(d.PullRequest), d.CurrentRevision
	return generated.GitPullRequestDetail{Id: p.Id, AuthorId: p.AuthorId, Number: p.Number, Title: p.Title, Description: p.Description, State: p.State,
		SourceWorkspaceId: p.SourceWorkspaceId, SourceRepositoryId: p.SourceRepositoryId, ConfirmPublicContribution: p.ConfirmPublicContribution,
		SourceBranch: p.SourceBranch, TargetBranch: p.TargetBranch, SourceMissing: p.SourceMissing, HeadOid: p.HeadOid, BaseOid: p.BaseOid,
		MergeBaseOid: p.MergeBaseOid, CurrentRevisionId: p.CurrentRevisionId, ReviewerIds: p.ReviewerIds, MergedAt: p.MergedAt, MergedBy: p.MergedBy,
		ClosedAt: p.ClosedAt, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, RebasedCommits: p.RebasedCommits, MergeStrategy: p.MergeStrategy, MergeCommitOid: p.MergeCommitOid,
		CurrentRevision:   generated.GitPullRevision{Id: v.ID, RevisionNumber: v.RevisionNumber, HeadOid: v.HeadOID, BaseOid: v.BaseOID, MergeBaseOid: v.MergeBaseOID, CreatedAt: v.CreatedAt},
		ReviewSummary:     generated.GitReviewSummary{Approved: d.Approved, ChangesRequested: d.ChangesRequested, Commented: d.Commented},
		UnresolvedThreads: d.UnresolvedThreads, Checks: pullItems(d.Checks, checkDTO)}
}

func commentDTO(c delivery.PRComment) generated.GitPRComment {
	return generated.GitPRComment{Id: c.ID, ThreadId: c.ThreadID, AuthorId: c.AuthorID, Body: c.Body, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func threadDTO(t delivery.PRThread) generated.GitPRThread {
	return generated.GitPRThread{Id: t.ID, RevisionId: t.RevisionID, HeadOid: t.HeadOID, Path: t.Path, Side: t.Side, Line: t.Line, Outdated: t.Outdated,
		ResolvedAt: t.ResolvedAt, ResolvedBy: t.ResolvedBy, CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Comments: pullItems(t.Comments, commentDTO)}
}

func reviewDTO(v delivery.PRReviewEntry) generated.GitPRReview {
	return generated.GitPRReview{Id: v.ID, RevisionId: v.RevisionID, HeadOid: v.HeadOID, ReviewerId: v.ReviewerID, State: generated.GitReviewState(v.State),
		Body: v.Body, Outdated: v.Outdated, DismissedAt: v.DismissedAt, DismissedBy: v.DismissedBy, CreatedAt: v.CreatedAt}
}

func checkDTO(c delivery.PRCheckEntry) generated.GitPRCheck {
	return generated.GitPRCheck{Id: c.ID, HeadOid: c.HeadOID, Name: c.Name, Status: generated.GitCheckStatus(c.Status),
		Summary: c.Summary, DetailsUrl: c.DetailsURL, UpdatedBy: c.UpdatedBy, UpdatedAt: c.UpdatedAt}
}

func mergeabilityDTO(m delivery.PullMergeability) generated.GitPullMergeability {
	files := m.ConflictFiles
	if files == nil {
		files = []string{}
	}
	return generated.GitPullMergeability{HeadOid: m.HeadOID, BaseOid: m.BaseOID, Mergeable: m.Mergeable, ConflictFiles: files,
		PolicyDecision: generated.GitPolicyDecision{Allowed: m.PolicyDecision.Allowed, Violations: pullItems(m.PolicyDecision.Violations, func(v delivery.PolicyViolation) generated.GitPolicyViolation {
			return generated.GitPolicyViolation{Code: v.Code, RuleId: v.RuleID, Message: v.Message}
		})}}
}

func publicPullDTO(p delivery.PublicPullRequest) generated.PublicGitPullRequest {
	out := generated.PublicGitPullRequest{Number: p.Number, Title: p.Title, Description: p.Description, State: generated.GitPullState(p.State),
		SourceBranch: p.SourceBranch, TargetBranch: p.TargetBranch, SourceMissing: p.SourceMissing, HeadOid: p.HeadOID, BaseOid: p.BaseOID, MergeBaseOid: p.MergeBaseOID,
		MergedAt: p.MergedAt, ClosedAt: p.ClosedAt, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
	if p.MergeCommitOID != "" {
		out.MergeCommitOid = &p.MergeCommitOID
	}
	return out
}

func publicThreadDTO(t delivery.PublicPRThread) generated.PublicGitPRThread {
	return generated.PublicGitPRThread{HeadOid: t.HeadOID, Path: t.Path, Side: t.Side, Line: t.Line, Outdated: t.Outdated, ResolvedAt: t.ResolvedAt,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Comments: pullItems(t.Comments, func(c delivery.PublicPRComment) generated.PublicGitPRComment {
			return generated.PublicGitPRComment{Body: c.Body, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
		})}
}

func publicReviewDTO(v delivery.PublicPRReview) generated.PublicGitPRReview {
	return generated.PublicGitPRReview{HeadOid: v.HeadOID, State: generated.GitReviewState(v.State), Body: v.Body, Outdated: v.Outdated, DismissedAt: v.DismissedAt, CreatedAt: v.CreatedAt}
}

// ListGitPullRequests pages pull requests visible to the member.
func (h *apiHandler) ListGitPullRequests(ctx context.Context, req generated.ListGitPullRequestsRequestObject) (generated.ListGitPullRequestsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	out, err := h.git.ListPullRequests(ctx, a, req.RepositoryId, pullFilter(req.Params))
	if err != nil {
		return nil, err
	}
	return generated.ListGitPullRequests200JSONResponse{Items: pullItems(out, pullDTO)}, nil
}

// CreateGitPullRequest opens a draft or reviewable proposal.
func (h *apiHandler) CreateGitPullRequest(ctx context.Context, req generated.CreateGitPullRequestRequestObject) (generated.CreateGitPullRequestResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	in := delivery.CreatePullInput{SourceWorkspaceID: derefString(b.SourceWorkspaceId), SourceRepositoryID: derefString(b.SourceRepositoryId), ConfirmPublicContribution: derefBool(b.ConfirmPublicContribution),
		SourceBranch: b.SourceBranch, TargetBranch: b.TargetBranch, Title: b.Title, Description: derefString(b.Description), Draft: derefBool(b.Draft)}
	if b.ReviewerIds != nil {
		// Preserve explicit empty assignments for the external-author permission check.
		in.ReviewerIDs = append([]string{}, (*b.ReviewerIds)...)
	}
	out, err := h.git.CreatePullRequest(ctx, a, req.RepositoryId, in)
	if err != nil {
		return nil, err
	}
	return generated.CreateGitPullRequest201JSONResponse(pullDTO(out)), nil
}

// GetGitPullRequest includes checks and the current review summary.
func (h *apiHandler) GetGitPullRequest(ctx context.Context, req generated.GetGitPullRequestRequestObject) (generated.GetGitPullRequestResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	out, err := h.git.GetPullRequest(ctx, a, req.RepositoryId, req.Number)
	if err != nil {
		return nil, err
	}
	return generated.GetGitPullRequest200JSONResponse(pullDetailDTO(out)), nil
}

// UpdateGitPullRequest preserves omitted metadata.
func (h *apiHandler) UpdateGitPullRequest(ctx context.Context, req generated.UpdateGitPullRequestRequestObject) (generated.UpdateGitPullRequestResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil || b.State != nil && !b.State.Valid() {
		return nil, invalidGitBody()
	}
	out, err := h.git.UpdatePullRequest(ctx, a, req.RepositoryId, req.Number, delivery.PullPatch{Title: b.Title, Description: b.Description, State: (*string)(b.State), ReviewerIDs: b.ReviewerIds})
	if err != nil {
		return nil, err
	}
	return generated.UpdateGitPullRequest200JSONResponse(pullDTO(out)), nil
}

// RefreshGitPullRequest observes the live branch pair.
func (h *apiHandler) RefreshGitPullRequest(ctx context.Context, req generated.RefreshGitPullRequestRequestObject) (generated.RefreshGitPullRequestResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	out, err := h.git.RefreshPullRequest(ctx, a, req.RepositoryId, req.Number)
	if err != nil {
		return nil, err
	}
	return generated.RefreshGitPullRequest200JSONResponse(pullDTO(out)), nil
}

// GetGitPullRequestDiff compares one reviewed snapshot.
func (h *apiHandler) GetGitPullRequestDiff(ctx context.Context, req generated.GetGitPullRequestDiffRequestObject) (generated.GetGitPullRequestDiffResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	out, err := h.git.GetPullRequestDiff(ctx, a, req.RepositoryId, req.Number, req.Params.RevisionNumber, derefString(req.Params.Path))
	if err != nil {
		return nil, err
	}
	return generated.GetGitPullRequestDiff200JSONResponse(gitCompareDTO(out)), nil
}

// GetGitPullRequestMergeability previews the selected merge strategy.
func (h *apiHandler) GetGitPullRequestMergeability(ctx context.Context, req generated.GetGitPullRequestMergeabilityRequestObject) (generated.GetGitPullRequestMergeabilityResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}

	strategy := delivery.MergeCommit
	if req.Params.Strategy != nil {
		if !req.Params.Strategy.Valid() {
			return nil, invalidGitQuery()
		}
		strategy = delivery.MergeStrategy(*req.Params.Strategy)
	}
	out, err := h.git.GetPullRequestMergeability(ctx, a, req.RepositoryId, req.Number, strategy)
	if err != nil {
		return nil, err
	}
	return generated.GetGitPullRequestMergeability200JSONResponse(mergeabilityDTO(out)), nil
}

// MergeGitPullRequest publishes only the confirmed pair of tips.
func (h *apiHandler) MergeGitPullRequest(ctx context.Context, req generated.MergeGitPullRequestRequestObject) (generated.MergeGitPullRequestResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	out, err := h.git.MergePullRequest(ctx, a, req.RepositoryId, req.Number, delivery.MergePullInput{ExpectedHeadOID: b.ExpectedHeadOid, ExpectedBaseOID: b.ExpectedBaseOid, Strategy: delivery.MergeStrategy(b.Strategy),
		Message: derefString(b.Message), DeleteSourceBranch: derefBool(b.DeleteSourceBranch)})
	if err != nil {
		return nil, err
	}
	return generated.MergeGitPullRequest200JSONResponse{PullRequest: pullDTO(out.PullRequest), SourceBranchDeleted: out.SourceBranchDeleted}, nil
}

// RevertGitPullRequest returns the inverse commit and any new review.
func (h *apiHandler) RevertGitPullRequest(ctx context.Context, req generated.RevertGitPullRequestRequestObject) (generated.RevertGitPullRequestResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil || b.CreatePullRequest == nil {
		return nil, invalidGitBody()
	}
	out, err := h.git.RevertPullRequest(ctx, a, req.RepositoryId, req.Number, delivery.RevertPullInput{CreatePullRequest: *b.CreatePullRequest,
		RevertBranch: derefString(b.RevertBranch), ExpectedHeadOID: derefString(b.ExpectedHeadOid), Message: derefString(b.Message)})
	if err != nil {
		return nil, err
	}
	r := out.Result
	var pr *generated.GitPullRequest
	if out.PullRequest != nil {
		pr = new(pullDTO(*out.PullRequest))
	}
	return generated.RevertGitPullRequest200JSONResponse{Result: generated.GitRevertResult{Branch: r.Branch, NewCommitOid: r.NewCommitOID, RevertedOid: r.RevertedOID, TreeOid: r.TreeOID}, PullRequest: pr}, nil
}

// ListGitPRThreads lists pull request threads.
func (h *apiHandler) ListGitPRThreads(ctx context.Context, req generated.ListGitPRThreadsRequestObject) (generated.ListGitPRThreadsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	out, err := h.git.ListPRThreads(ctx, a, req.RepositoryId, req.Number)
	if err != nil {
		return nil, err
	}
	return generated.ListGitPRThreads200JSONResponse{Items: pullItems(out, threadDTO)}, nil
}

// ListGitPRReviews lists pull request reviews.
func (h *apiHandler) ListGitPRReviews(ctx context.Context, req generated.ListGitPRReviewsRequestObject) (generated.ListGitPRReviewsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	out, err := h.git.ListPRReviews(ctx, a, req.RepositoryId, req.Number)
	if err != nil {
		return nil, err
	}
	return generated.ListGitPRReviews200JSONResponse{Items: pullItems(out, reviewDTO)}, nil
}

// ListGitPRChecks lists pull request checks.
func (h *apiHandler) ListGitPRChecks(ctx context.Context, req generated.ListGitPRChecksRequestObject) (generated.ListGitPRChecksResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	out, err := h.git.ListPRChecks(ctx, a, req.RepositoryId, req.Number)
	if err != nil {
		return nil, err
	}
	return generated.ListGitPRChecks200JSONResponse{Items: pullItems(out, checkDTO)}, nil
}

// CreateGitPRThread accepts general and line-level discussions.
func (h *apiHandler) CreateGitPRThread(ctx context.Context, req generated.CreateGitPRThreadRequestObject) (generated.CreateGitPRThreadResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil || b.Line != nil && *b.Line < 1 || b.Side != nil && !b.Side.Valid() {
		return nil, invalidGitBody()
	}
	in := delivery.PRThreadInput{Body: b.Body, ExpectedHeadOID: derefString(b.ExpectedHeadOid), Path: derefString(b.Path), Side: derefString((*string)(b.Side))}
	if b.Line != nil {
		in.Line = *b.Line
	}
	out, err := h.git.CreatePRThread(ctx, a, req.RepositoryId, req.Number, in)
	if err != nil {
		return nil, err
	}
	return generated.CreateGitPRThread201JSONResponse(threadDTO(out)), nil
}

// ReplyGitPRThread adds a message to the selected thread.
func (h *apiHandler) ReplyGitPRThread(ctx context.Context, req generated.ReplyGitPRThreadRequestObject) (generated.ReplyGitPRThreadResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	out, err := h.git.ReplyPRThread(ctx, a, req.RepositoryId, req.Number, req.ThreadId, b.Body)
	if err != nil {
		return nil, err
	}
	return generated.ReplyGitPRThread201JSONResponse(commentDTO(out)), nil
}

// ResolveGitPRThread distinguishes explicit reopening from a missing flag.
func (h *apiHandler) ResolveGitPRThread(ctx context.Context, req generated.ResolveGitPRThreadRequestObject) (generated.ResolveGitPRThreadResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil || b.Resolved == nil {
		return nil, invalidGitBody()
	}

	err = h.git.SetPRThreadResolved(ctx, a, req.RepositoryId, req.Number, req.ThreadId, *b.Resolved)
	if err != nil {
		return nil, err
	}
	return generated.ResolveGitPRThread204Response{}, nil
}

// SubmitGitPRReview records the authenticated reviewer.
func (h *apiHandler) SubmitGitPRReview(ctx context.Context, req generated.SubmitGitPRReviewRequestObject) (generated.SubmitGitPRReviewResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	out, err := h.git.SubmitPRReview(ctx, a, req.RepositoryId, req.Number, string(b.State), derefString(b.Body), derefString(b.ExpectedHeadOid))
	if err != nil {
		return nil, err
	}
	return generated.SubmitGitPRReview201JSONResponse(reviewDTO(out)), nil
}

// DismissGitPRReview withdraws an eligible vote.
func (h *apiHandler) DismissGitPRReview(ctx context.Context, req generated.DismissGitPRReviewRequestObject) (generated.DismissGitPRReviewResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}

	err = h.git.DismissPRReview(ctx, a, req.RepositoryId, req.Number, req.ReviewId)
	if err != nil {
		return nil, err
	}
	return generated.DismissGitPRReview204Response{}, nil
}

// UpsertGitPRCheck records one check against an explicit head.
func (h *apiHandler) UpsertGitPRCheck(ctx context.Context, req generated.UpsertGitPRCheckRequestObject) (generated.UpsertGitPRCheckResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	out, err := h.git.UpsertPRCheck(ctx, a, req.RepositoryId, req.Number, delivery.PRCheckEntry{HeadOID: b.HeadOid, Name: b.Name,
		Status: string(b.Status), Summary: derefString(b.Summary), DetailsURL: derefString(b.DetailsUrl)})
	if err != nil {
		return nil, err
	}
	return generated.UpsertGitPRCheck200JSONResponse(checkDTO(out)), nil
}

// ListPublicGitPullRequests lists only published metadata.
func (h *apiHandler) ListPublicGitPullRequests(ctx context.Context, req generated.ListPublicGitPullRequestsRequestObject) (generated.ListPublicGitPullRequestsResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	out, err := h.git.PublicListPullRequests(ctx, req.WorkspaceId, req.Name, pullFilter(generated.ListGitPullRequestsParams(req.Params)))
	if err != nil {
		return nil, err
	}
	return generated.ListPublicGitPullRequests200JSONResponse{Body: generated.PublicGitPullRequestList{Items: pullItems(out, publicPullDTO)}}, nil
}

// GetPublicGitPullRequest excludes private review assignments and checks.
func (h *apiHandler) GetPublicGitPullRequest(ctx context.Context, req generated.GetPublicGitPullRequestRequestObject) (generated.GetPublicGitPullRequestResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	out, err := h.git.PublicGetPullRequest(ctx, req.WorkspaceId, req.Name, req.Number)
	if err != nil {
		return nil, err
	}
	return generated.GetPublicGitPullRequest200JSONResponse{Body: publicPullDTO(out)}, nil
}

// GetPublicGitPullRequestDiff compares reachable published revisions.
func (h *apiHandler) GetPublicGitPullRequestDiff(ctx context.Context, req generated.GetPublicGitPullRequestDiffRequestObject) (generated.GetPublicGitPullRequestDiffResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	out, err := h.git.PublicGetPullRequestDiff(ctx, req.WorkspaceId, req.Name, req.Number, req.Params.RevisionNumber, derefString(req.Params.Path))
	if err != nil {
		return nil, err
	}
	return generated.GetPublicGitPullRequestDiff200JSONResponse{Body: gitCompareDTO(out)}, nil
}

// ListPublicGitPRThreads returns public thread history.
func (h *apiHandler) ListPublicGitPRThreads(ctx context.Context, req generated.ListPublicGitPRThreadsRequestObject) (generated.ListPublicGitPRThreadsResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	out, err := h.git.PublicListPRThreads(ctx, req.WorkspaceId, req.Name, req.Number)
	if err != nil {
		return nil, err
	}
	return generated.ListPublicGitPRThreads200JSONResponse{Body: generated.PublicGitPRThreadList{Items: pullItems(out, publicThreadDTO)}}, nil
}

// ListPublicGitPRReviews returns public review history.
func (h *apiHandler) ListPublicGitPRReviews(ctx context.Context, req generated.ListPublicGitPRReviewsRequestObject) (generated.ListPublicGitPRReviewsResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	out, err := h.git.PublicListPRReviews(ctx, req.WorkspaceId, req.Name, req.Number)
	if err != nil {
		return nil, err
	}
	return generated.ListPublicGitPRReviews200JSONResponse{Body: generated.PublicGitPRReviewList{Items: pullItems(out, publicReviewDTO)}}, nil
}
