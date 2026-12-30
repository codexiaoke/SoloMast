package pgstore

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func pullChanged() error {
	return apperr.Conflict("REF_CHANGED", "The pull request or its reviews changed. Reload and retry.")
}

func pullError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return pullChanged()
	}
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.ConstraintName == "pull_requests_open_pair" {
		return apperr.Conflict("PULL_REQUEST_EXISTS", "An active pull request already covers these branches.")
	}
	return err
}

func revision(v dbgen.DeliveryPullRevision) delivery.PullRevision {
	return delivery.PullRevision{ID: v.ID, HeadOID: v.HeadOid, BaseOID: v.BaseOid, MergeBaseOID: v.MergeBaseOid, RevisionNumber: v.RevisionNumber, CreatedAt: v.CreatedAt}
}

func pull(row dbgen.DeliveryPullRequest, v delivery.PullRevision) (delivery.PullRequest, error) {
	p := delivery.PullRequest{ID: row.ID, Number: row.Number, Title: row.Title, Description: row.Description, AuthorID: row.AuthorID, State: row.State,
		SourceWorkspaceID: row.SourceWorkspaceID, SourceRepositoryID: row.SourceRepositoryID, ConfirmPublicContribution: row.ConfirmPublicContribution,
		SourceBranch: row.SourceBranch, TargetBranch: row.TargetBranch, SourceMissing: row.SourceMissing, CurrentRevision: v,
		MergeOperationID: row.MergeOperationID, MergeActorID: row.MergeActorID, MergeStrategy: delivery.MergeStrategy(row.MergeStrategy), MergeCommitOID: row.MergeCommitOid, MergedBy: row.MergedBy, MergedAt: row.MergedAt,
		ClosedAt: row.ClosedAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	if row.MergeCandidate != nil {
		if err := json.Unmarshal(row.MergeCandidate, &p.MergeCandidate); err != nil {
			return p, err
		}
	}
	if err := json.Unmarshal(row.ReviewerIds, &p.ReviewerIDs); err != nil {
		return p, err
	}
	err := json.Unmarshal(row.RebasedCommits, &p.RebasedCommits)
	return p, err
}

// PullRequest reads both metadata and its matching revision in a single snapshot.
func (s *Store) PullRequest(ctx context.Context, r delivery.Repository, number int32) (delivery.PullRequest, error) {
	row, err := s.q.PullRequest(ctx, dbgen.PullRequestParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, Number: number})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.PullRequest{}, apperr.NotFound("PULL_REQUEST_NOT_FOUND", "Pull request not found.")
	}
	if err != nil {
		return delivery.PullRequest{}, err
	}
	return pull(row.DeliveryPullRequest, revision(row.DeliveryPullRevision))
}

// PullRevision never resolves a version outside the requested repository and PR.
func (s *Store) PullRevision(ctx context.Context, r delivery.Repository, pr string, number int32) (delivery.PullRevision, error) {
	row, err := s.q.PullRevision(ctx, dbgen.PullRevisionParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: pr, RevisionNumber: number})
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.NotFound("PR_REVISION_NOT_FOUND", "Pull request revision not found.")
	}
	return revision(row), err
}

// ListPullRequests uses the denormalized tips to avoid loading historical revisions.
func (s *Store) ListPullRequests(ctx context.Context, r delivery.Repository, f delivery.PullFilter) ([]delivery.PullRequest, error) {
	rows, err := s.q.ListPullRequests(ctx, dbgen.ListPullRequestsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, State: f.State, PublicOnly: f.PublicOnly,
		SourceBranch: f.SourceBranch, TargetBranch: f.TargetBranch, PageSize: f.Limit, PageOffset: f.Offset})
	if err != nil {
		return nil, err
	}
	list := make([]delivery.PullRequest, len(rows))
	for i, row := range rows {
		list[i], err = pull(row, delivery.PullRevision{ID: row.CurrentRevisionID, HeadOID: row.HeadOid, BaseOID: row.BaseOid, MergeBaseOID: row.MergeBaseOid})
		if err != nil {
			return nil, err
		}
	}
	return list, nil
}

func reviewers(ctx context.Context, q *dbgen.Queries, ws string, members []string, validate bool) ([]byte, error) {
	if validate && len(members) > 0 {
		n, err := q.CountPRMembers(ctx, dbgen.CountPRMembersParams{WorkspaceID: ws, Members: members})
		if err != nil {
			return nil, err
		}
		if n != int64(len(members)) {
			return nil, apperr.InvalidArgument("INVALID_PR_REVIEWERS", "Choose distinct active workspace members.")
		}
	}
	if members == nil {
		members = []string{}
	}
	return json.Marshal(members)
}

func saveRevision(ctx context.Context, q *dbgen.Queries, r delivery.Repository, row dbgen.DeliveryPullRequest, v delivery.PullRevision) (delivery.PullRequest, error) {
	if v.CreatedAt.IsZero() {
		created, err := q.CreatePullRevision(ctx, dbgen.CreatePullRevisionParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: row.ID,
			ID: v.ID, RevisionNumber: v.RevisionNumber, HeadOid: v.HeadOID, BaseOid: v.BaseOID, MergeBaseOid: v.MergeBaseOID})
		if err != nil {
			return delivery.PullRequest{}, err
		}
		v = revision(created)
	}
	return pull(row, v)
}

func pullEvent(r delivery.Repository, p delivery.PullRequest, action string) delivery.WebhookEvent {
	key := id.NewEvent().String()
	if action == "merged" {
		key = p.ID
	}
	return delivery.WebhookEvent{ID: key, RepositoryID: r.ID, Type: "pull_request", Action: action, Data: map[string]any{"pullRequestId": p.ID, "number": p.Number, "state": p.State, "headOid": p.CurrentRevision.HeadOID, "targetBranch": p.TargetBranch}}
}

func pullAudit(p delivery.PullRequest) map[string]any {
	v := p.CurrentRevision
	return map[string]any{"pullRequestId": p.ID, "number": p.Number, "revisionId": v.ID, "headOid": v.HeadOID, "baseOid": v.BaseOID, "state": p.State}
}

// Snapshot creation is outside the transaction. Lock both repositories by stable ID
// before rechecking grants, visibility and the policy versions used for the Git read.
func lockContribution(ctx context.Context, q *dbgen.Queries, target delivery.Repository, p delivery.PullRequest, actor string, assigns bool) error {
	if p.SourceRepositoryID == target.ID {
		return lockAgainstRestore(ctx, q, target)
	}
	source := p.CurrentRevision.SourceSnapshot
	var required []delivery.RepositoryAction
	if actor != p.AuthorID || target.Visibility != "public" || assigns {
		required = append(required, delivery.ActionRead)
	}
	if source == nil {
		if p.CurrentRevision.CreatedAt.IsZero() {
			return pullChanged()
		}
		// A withdrawn source may still be marked missing without importing any new history.
		return lockAuthorized(ctx, q, target, actor, false, required...)
	}
	if source.ID != p.SourceRepositoryID || source.WorkspaceID != p.SourceWorkspaceID || !source.ForkOf(target) {
		return pullChanged()
	}
	currentSource, currentTarget, err := lockRepositoryPair(ctx, q, *source, target)
	if err != nil {
		return err
	}
	if !currentSource.ForkOf(currentTarget) || currentSource.Visibility != source.Visibility || currentTarget.Visibility != target.Visibility ||
		currentTarget.Visibility == "public" && !p.ConfirmPublicContribution {
		return pullChanged()
	}
	if err := authorizeLocked(ctx, q, currentTarget, target, actor, false, required...); err != nil {
		return err
	}
	if actor != p.AuthorID && currentTarget.Visibility != "public" {
		if err := authorizeLocked(ctx, q, currentTarget, target, p.AuthorID, false, delivery.ActionRead); err != nil {
			return err
		}
	}
	var actions []delivery.RepositoryAction
	if currentSource.Visibility != "public" {
		actions = append(actions, delivery.ContributionAction(currentSource, currentTarget))
	}
	return authorizeLocked(ctx, q, currentSource, *source, p.AuthorID, false, actions...)
}

// CreatePullRequest rolls back number allocation together with any failed insert or audit.
func (s *Store) CreatePullRequest(ctx context.Context, r delivery.Repository, p delivery.PullRequest) (delivery.PullRequest, error) {
	var result delivery.PullRequest
	var event delivery.WebhookEvent
	if p.SourceRepositoryID == "" {
		p.SourceWorkspaceID, p.SourceRepositoryID = r.WorkspaceID, r.ID
	}
	details := pullAudit(p)
	details["sourceWorkspaceId"], details["sourceRepositoryId"], details["confirmPublicContribution"] = p.SourceWorkspaceID, p.SourceRepositoryID, p.ConfirmPublicContribution
	err := s.mutate(ctx, r, p.AuthorID, id.NewOperation().String(), "git.pr.create", details, func(q *dbgen.Queries) (int64, error) {
		if err := lockContribution(ctx, q, r, p, p.AuthorID, len(p.ReviewerIDs) > 0); err != nil {
			return 0, err
		}
		members, err := reviewers(ctx, q, r.WorkspaceID, p.ReviewerIDs, true)
		if err != nil {
			return 0, err
		}
		number, err := q.NextPRNumber(ctx, dbgen.NextPRNumberParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
		if err != nil {
			return 0, err
		}
		details["number"] = number
		v := p.CurrentRevision
		row, err := q.CreatePullRequest(ctx, dbgen.CreatePullRequestParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: p.ID, Number: number,
			SourceWorkspaceID: p.SourceWorkspaceID, SourceRepositoryID: p.SourceRepositoryID, ConfirmPublicContribution: p.ConfirmPublicContribution,
			AuthorID: p.AuthorID, Title: p.Title, Description: p.Description, State: p.State, SourceBranch: p.SourceBranch, TargetBranch: p.TargetBranch,
			HeadOid: v.HeadOID, BaseOid: v.BaseOID, MergeBaseOid: v.MergeBaseOID, CurrentRevisionID: v.ID, ReviewerIds: members})
		if err != nil {
			return 0, pullError(err)
		}
		result, err = saveRevision(ctx, q, r, row, v)
		event = pullEvent(r, result, "opened")
		return 1, err
	}, &event)
	return result, err
}

// UpdatePullRequest rejects stale observations before appending a new revision.
func (s *Store) UpdatePullRequest(ctx context.Context, r delivery.Repository, actor string, p delivery.PullRequest, refresh, validateReviewers bool, previous string) (delivery.PullRequest, error) {
	var result delivery.PullRequest
	var event delivery.WebhookEvent
	action := "git.pr.update"
	if refresh {
		action = "git.pr.refresh"
	}
	details := pullAudit(p)
	details["sourceMissing"] = p.SourceMissing
	if validateReviewers {
		details["reviewerIds"] = p.ReviewerIDs
	}
	err := s.mutate(ctx, r, actor, id.NewOperation().String(), action, details, func(q *dbgen.Queries) (int64, error) {
		if err := lockContribution(ctx, q, r, p, actor, validateReviewers); err != nil {
			return 0, err
		}
		members, err := reviewers(ctx, q, r.WorkspaceID, p.ReviewerIDs, validateReviewers)
		if err != nil {
			return 0, err
		}
		v := p.CurrentRevision
		row, err := q.UpdatePullRequest(ctx, dbgen.UpdatePullRequestParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: p.ID, UpdatedAt: p.UpdatedAt,
			Title: p.Title, Description: p.Description, State: p.State, HeadOid: v.HeadOID, BaseOid: v.BaseOID, MergeBaseOid: v.MergeBaseOID,
			CurrentRevisionID: v.ID, ReviewerIds: members, SourceMissing: p.SourceMissing})
		if err != nil {
			return 0, pullError(err)
		}
		result, err = saveRevision(ctx, q, r, row, v)
		if !refresh && previous != p.State {
			transition := p.State
			if previous == "closed" {
				transition = "reopened"
			}
			event = pullEvent(r, result, transition)
		}
		return 1, err
	}, &event)
	return result, err
}

// BeginPRMerge freezes both the revision and review facts seen by preflight.
func (s *Store) BeginPRMerge(ctx context.Context, r delivery.Repository, p delivery.PullRequest, actor, op string, strategy delivery.MergeStrategy) error {
	details := pullAudit(p)
	details["strategy"] = strategy
	return s.mutate(ctx, r, actor, op, "git.pr.merge.requested", details, func(q *dbgen.Queries) (int64, error) {
		// Lock the repository before the PR so policy changes and review changes both serialize.
		if err := lockAuthorized(ctx, q, r, actor, false, delivery.ActionMerge); err != nil {
			return 0, err
		}
		n, err := q.BeginPRMerge(ctx, dbgen.BeginPRMergeParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: p.ID, UpdatedAt: p.UpdatedAt, MergeOperationID: op, MergeActorID: actor, MergeStrategy: string(strategy)})
		if err == nil && n == 0 {
			return 0, pullChanged()
		}
		return n, err
	})
}

// RecordPRMergeCandidate fences delayed control requests before Git changes the target.
func (s *Store) RecordPRMergeCandidate(ctx context.Context, r delivery.Repository, actor string, req delivery.MergeRequest, result delivery.MergeResult) error {
	if req.PolicyVersion != r.PolicyVersion {
		return apperr.Conflict("POLICY_CHANGED", "Repository policy changed. Reload and retry.")
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		source := r
		if req.SourceSnapshot != nil {
			source = *req.SourceSnapshot
			if source.ID == r.ID || req.ContributionAuthorID == "" {
				return pullChanged()
			}
			// Lock in repository ID order before reading grants. Neither side may change during admission.
			current, target, err := lockRepositoryPair(ctx, q, source, r)
			if err != nil {
				return err
			}
			if !current.ForkOf(target) || current.Visibility != source.Visibility || target.Visibility != r.Visibility {
				return pullChanged()
			}
			if err = authorizeLocked(ctx, q, target, r, actor, false, delivery.ActionMerge); err != nil {
				return err
			}
			// A public fork permits external authors with anonymous read access.
			action := delivery.ContributionAction(current, target)
			if action == delivery.ActionRead {
				if err = authorizeLocked(ctx, q, current, source, req.ContributionAuthorID, false); err != nil {
					return err
				}
			} else if err = authorizeLocked(ctx, q, current, source, req.ContributionAuthorID, false, action); err != nil {
				return err
			}
			for _, repo := range []delivery.Repository{current, target} {
				allowed, err := q.CanReadRepository(ctx, dbgen.CanReadRepositoryParams{WorkspaceID: repo.WorkspaceID, RepositoryID: repo.ID, ActorID: req.ContributionAuthorID})
				if err != nil {
					return err
				}
				if !allowed {
					return apperr.Forbidden("FORBIDDEN", "Contribution access revoked.")
				}
			}
		} else if err := lockAuthorized(ctx, q, r, actor, false, delivery.ActionMerge); err != nil {
			return err
		}
		n, err := q.RecordPRMergeCandidate(ctx, dbgen.RecordPRMergeCandidateParams{
			SourceWorkspaceID: source.WorkspaceID, SourceRepositoryID: source.ID, AuthorID: req.ContributionAuthorID, PublicTarget: r.Visibility == "public",
			PolicyVersion: r.PolicyVersion, RepositoryUpdatedAt: r.UpdatedAt,
			WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: req.PullRequestID, MergeOperationID: req.OperationID,
			MergeCandidate: raw, MergeActorID: actor, MergeStrategy: string(result.Strategy), HeadOid: result.HeadOID,
			BaseOid: result.BaseOID, TargetBranch: result.TargetBranch, SourceBranch: req.SourceBranch,
		})
		if err == nil && n != 1 {
			return pullChanged()
		}
		return err
	})
}

// FinishPRMerge releases only this operation's reservation and commits its audit in the same transaction.
func (s *Store) FinishPRMerge(ctx context.Context, r delivery.Repository, p delivery.PullRequest, actor, op string, result *delivery.MergeResult) (delivery.PullRequest, error) {
	var merged delivery.PullRequest
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		details := pullAudit(p)
		entry := access.AuditEntry{ID: id.NewAudit(), WorkspaceID: id.WorkspaceID(r.WorkspaceID), ActorID: id.UserID(actor), OperationID: id.OperationID(op),
			Action: "git.pr.merge", TargetType: "repository", TargetID: r.ID, Result: "failed", Details: details}
		if result == nil {
			// A definitive host rejection uses the pre-reservation PR. Recovery can
			// release a candidate only if it was visible before checking the live ref.
			n, err := q.CancelPRMerge(ctx, dbgen.CancelPRMergeParams{
				WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: p.ID, MergeOperationID: op,
				AllowCandidate: p.MergeOperationID == "" || p.MergeCandidate != nil,
			})
			if err != nil {
				return err
			}
			if n != 1 {
				return pullChanged()
			}
			return s.audit(ctx, tx, entry)
		}
		mapping := result.RebasedCommits
		if mapping == nil {
			mapping = []delivery.RebasedCommit{}
		}
		raw, err := json.Marshal(mapping)
		if err != nil {
			return err
		}
		// A syntactically valid but incomplete control response cannot replace the durable candidate.
		candidate, err := json.Marshal(result)
		if err != nil {
			return err
		}
		row, err := q.CompletePRMerge(ctx, dbgen.CompletePRMergeParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: p.ID, MergeOperationID: op,
			MergeStrategy: string(result.Strategy), MergeCommitOid: result.ResultOID, RebasedCommits: raw, MergedBy: &actor, Candidate: candidate})
		if err != nil {
			return pullError(err)
		}
		merged, err = pull(row, p.CurrentRevision)
		if err != nil {
			return err
		}
		entry.Result = "success"
		details["strategy"], details["mergeCommitOid"], details["state"] = result.Strategy, result.ResultOID, merged.State
		details["rebasedCommits"] = mapping
		if err = s.enqueueWebhookOutboxTx(ctx, tx, r, pullEvent(r, merged, "merged")); err != nil {
			return err
		}
		if err = s.enqueueWebhookOutboxTx(ctx, tx, r, delivery.WebhookEvent{ID: "merge:" + merged.ID, Type: "push", RepositoryID: r.ID, Action: "merge", Data: map[string]any{"branch": merged.TargetBranch, "commitOid": merged.MergeCommitOID}}); err != nil {
			return err
		}
		return s.audit(ctx, tx, entry)
	})
	return merged, err
}

func (s *Store) changeReview(ctx context.Context, r delivery.Repository, p delivery.PullRequest, actor, action string, details map[string]any, apply func(*dbgen.Queries) error) error {
	return s.mutate(ctx, r, actor, id.NewOperation().String(), action, details, func(q *dbgen.Queries) (int64, error) {
		// Match the repository-then-PR order used by merge admission and restore fencing.
		if err := lockAgainstRestore(ctx, q, r); err != nil {
			return 0, err
		}
		n, err := q.TouchPullRequest(ctx, dbgen.TouchPullRequestParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: p.ID, CurrentRevisionID: p.CurrentRevision.ID})
		if err != nil {
			return 0, err
		}
		if n == 0 {
			return 0, pullChanged()
		}
		return 1, apply(q)
	})
}

// CountUnresolvedPRThreads includes unresolved discussions on older revisions.
func (s *Store) CountUnresolvedPRThreads(ctx context.Context, r delivery.Repository, pr string) (int, error) {
	n, err := s.q.CountUnresolvedPRThreads(ctx, dbgen.CountUnresolvedPRThreadsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: pr})
	return int(n), err
}

func thread(t dbgen.DeliveryPrThread, p delivery.PullRequest) delivery.PRThread {
	return delivery.PRThread{ID: t.ID, RevisionID: t.RevisionID, HeadOID: t.HeadOid, Path: t.Path, Line: t.Line, Side: t.Side,
		CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, ResolvedAt: t.ResolvedAt, ResolvedBy: t.ResolvedBy, Outdated: t.HeadOid != p.CurrentRevision.HeadOID}
}

func comment(c dbgen.DeliveryPrComment) delivery.PRComment {
	return delivery.PRComment{ID: c.ID, ThreadID: c.ThreadID, AuthorID: c.AuthorID, Body: c.Body, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

// ListPRThreads reads ordered comments together with their original anchors.
func (s *Store) ListPRThreads(ctx context.Context, r delivery.Repository, p delivery.PullRequest) ([]delivery.PRThread, error) {
	rows, err := s.q.ListPRThreads(ctx, dbgen.ListPRThreadsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: p.ID})
	if err != nil {
		return nil, err
	}
	list := []delivery.PRThread{}
	for _, row := range rows {
		if len(list) == 0 || list[len(list)-1].ID != row.DeliveryPrThread.ID {
			list = append(list, thread(row.DeliveryPrThread, p))
		}
		t := &list[len(list)-1]
		t.Comments = append(t.Comments, comment(row.DeliveryPrComment))
	}
	return list, nil
}

func addComment(ctx context.Context, q *dbgen.Queries, r delivery.Repository, pr string, c delivery.PRComment) (delivery.PRComment, error) {
	row, err := q.CreatePRComment(ctx, dbgen.CreatePRCommentParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: pr,
		ThreadID: c.ThreadID, ID: c.ID, AuthorID: c.AuthorID, Body: c.Body})
	return comment(row), err
}

// CreatePRThread guarantees a thread always has an opening comment.
func (s *Store) CreatePRThread(ctx context.Context, r delivery.Repository, p delivery.PullRequest, t delivery.PRThread, c delivery.PRComment) (delivery.PRThread, error) {
	var out delivery.PRThread
	details := pullAudit(p)
	details["threadId"], details["commentId"] = t.ID, c.ID
	err := s.changeReview(ctx, r, p, t.CreatedBy, "git.pr.thread.create", details, func(q *dbgen.Queries) error {
		row, err := q.CreatePRThread(ctx, dbgen.CreatePRThreadParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: p.ID, ID: t.ID, RevisionID: t.RevisionID,
			HeadOid: t.HeadOID, Path: t.Path, Side: t.Side, Line: t.Line, CreatedBy: t.CreatedBy})
		if err != nil {
			return err
		}
		first, err := addComment(ctx, q, r, p.ID, c)
		if err != nil {
			return err
		}
		out = thread(row, p)
		out.Comments = []delivery.PRComment{first}
		return nil
	})
	return out, err
}

func updateThread(ctx context.Context, q *dbgen.Queries, r delivery.Repository, pr, actor, key string, resolved pgtype.Bool) error {
	n, err := q.UpdatePRThread(ctx, dbgen.UpdatePRThreadParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: pr, ID: key, Actor: actor, Resolved: resolved})
	if err == nil && n == 0 {
		return apperr.NotFound("PR_THREAD_NOT_FOUND", "Discussion not found.")
	}
	return err
}

// ReplyPRThread confines the comment and thread timestamp to the same PR.
func (s *Store) ReplyPRThread(ctx context.Context, r delivery.Repository, p delivery.PullRequest, c delivery.PRComment) (delivery.PRComment, error) {
	var out delivery.PRComment
	details := pullAudit(p)
	details["threadId"], details["commentId"] = c.ThreadID, c.ID
	err := s.changeReview(ctx, r, p, c.AuthorID, "git.pr.thread.reply", details, func(q *dbgen.Queries) error {
		if err := updateThread(ctx, q, r, p.ID, c.AuthorID, c.ThreadID, pgtype.Bool{}); err != nil {
			return err
		}
		var err error
		out, err = addComment(ctx, q, r, p.ID, c)
		return err
	})
	return out, err
}

// SetPRThreadResolved clears both resolution fields when reopening.
func (s *Store) SetPRThreadResolved(ctx context.Context, r delivery.Repository, p delivery.PullRequest, actor, key string, resolved bool) error {
	details := pullAudit(p)
	details["threadId"], details["resolved"] = key, resolved
	return s.changeReview(ctx, r, p, actor, "git.pr.thread.resolve", details, func(q *dbgen.Queries) error {
		return updateThread(ctx, q, r, p.ID, actor, key, pgtype.Bool{Bool: resolved, Valid: true})
	})
}

func review(row dbgen.DeliveryPrReview, p delivery.PullRequest) delivery.PRReviewEntry {
	return delivery.PRReviewEntry{ID: row.ID, RevisionID: row.RevisionID, HeadOID: row.HeadOid, ReviewerID: row.ReviewerID, State: row.State,
		Body: row.Body, CreatedAt: row.CreatedAt, DismissedAt: row.DismissedAt, DismissedBy: row.DismissedBy, Outdated: row.HeadOid != p.CurrentRevision.HeadOID}
}

// ListPRReviews returns decisions in submission order so later votes can supersede earlier ones.
func (s *Store) ListPRReviews(ctx context.Context, r delivery.Repository, p delivery.PullRequest) ([]delivery.PRReviewEntry, error) {
	rows, err := s.q.ListPRReviews(ctx, dbgen.ListPRReviewsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: p.ID})
	if err != nil {
		return nil, err
	}
	list := make([]delivery.PRReviewEntry, len(rows))
	for i, row := range rows {
		list[i] = review(row, p)
	}
	return list, nil
}

// SubmitPRReview preserves earlier decisions when a new review is submitted.
func (s *Store) SubmitPRReview(ctx context.Context, r delivery.Repository, p delivery.PullRequest, v delivery.PRReviewEntry) (delivery.PRReviewEntry, error) {
	var out delivery.PRReviewEntry
	details := pullAudit(p)
	details["reviewId"], details["decision"] = v.ID, v.State
	err := s.changeReview(ctx, r, p, v.ReviewerID, "git.pr.review.submit", details, func(q *dbgen.Queries) error {
		row, err := q.CreatePRReview(ctx, dbgen.CreatePRReviewParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: p.ID, ID: v.ID,
			RevisionID: v.RevisionID, HeadOid: v.HeadOID, ReviewerID: v.ReviewerID, State: v.State, Body: v.Body})
		out = review(row, p)
		return err
	})
	return out, err
}

// DismissPRReview checks ownership in the update itself.
func (s *Store) DismissPRReview(ctx context.Context, r delivery.Repository, p delivery.PullRequest, actor, key string, admin bool) error {
	details := pullAudit(p)
	details["reviewId"] = key
	return s.changeReview(ctx, r, p, actor, "git.pr.review.dismiss", details, func(q *dbgen.Queries) error {
		n, err := q.DismissPRReview(ctx, dbgen.DismissPRReviewParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: p.ID, ID: key, Actor: actor, IsAdmin: admin})
		if err == nil && n == 0 {
			return apperr.NotFound("PR_REVIEW_NOT_FOUND", "No dismissible review found.")
		}
		return err
	})
}

func checkEntry(row dbgen.DeliveryPrCheck) delivery.PRCheckEntry {
	return delivery.PRCheckEntry{ID: row.ID, HeadOID: row.HeadOid, Name: row.Name, Status: row.Status, Summary: row.Summary, DetailsURL: row.DetailsUrl, UpdatedBy: row.UpdatedBy, UpdatedAt: row.UpdatedAt}
}

// ListPRChecks cannot mix results from different heads.
func (s *Store) ListPRChecks(ctx context.Context, r delivery.Repository, p delivery.PullRequest) ([]delivery.PRCheckEntry, error) {
	rows, err := s.q.ListPRChecks(ctx, dbgen.ListPRChecksParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: p.ID, HeadOid: p.CurrentRevision.HeadOID})
	if err != nil {
		return nil, err
	}
	list := make([]delivery.PRCheckEntry, len(rows))
	for i, row := range rows {
		list[i] = checkEntry(row)
	}
	return list, nil
}

// UpsertPRCheck preserves the original check ID across repeated reports.
func (s *Store) UpsertPRCheck(ctx context.Context, r delivery.Repository, p delivery.PullRequest, c delivery.PRCheckEntry) (delivery.PRCheckEntry, error) {
	var out delivery.PRCheckEntry
	details := pullAudit(p)
	details["checkHeadOid"], details["name"], details["status"] = c.HeadOID, c.Name, c.Status
	err := s.changeReview(ctx, r, p, c.UpdatedBy, "git.pr.check.upsert", details, func(q *dbgen.Queries) error {
		row, err := q.UpsertPRCheck(ctx, dbgen.UpsertPRCheckParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PullRequestID: p.ID, ID: c.ID,
			HeadOid: c.HeadOID, Name: c.Name, Status: c.Status, Summary: c.Summary, DetailsUrl: c.DetailsURL, UpdatedBy: c.UpdatedBy})
		details["checkId"] = row.ID
		out = checkEntry(row)
		return err
	})
	return out, err
}
