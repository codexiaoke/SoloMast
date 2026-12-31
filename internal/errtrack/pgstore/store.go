// Package pgstore persists project error sources, grouped issues, and sanitized
// error events in the errtrack PostgreSQL schema.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/errtrack"
	"solomast/internal/errtrack/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// AuditWriter appends an audit record inside the caller's database transaction.
type AuditWriter func(context.Context, pgx.Tx, access.AuditEntry) error

// Store implements errtrack.Store backed by PostgreSQL 17.
type Store struct {
	pool  *pgxpool.Pool
	q     *dbgen.Queries
	audit AuditWriter
}

// New constructs a PostgreSQL error tracking store.
func New(pool *pgxpool.Pool, audit AuditWriter) *Store {
	return &Store{pool: pool, q: dbgen.New(pool), audit: audit}
}

func (s *Store) recordAudit(ctx context.Context, tx pgx.Tx, ws id.WorkspaceID, actor id.UserID, action, targetType, targetID string, details map[string]any) error {
	if s.audit == nil {
		return nil
	}
	return s.audit(ctx, tx, access.AuditEntry{
		ID:          id.NewAudit(),
		WorkspaceID: ws,
		OperationID: id.NewOperation(),
		ActorID:     actor,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		Result:      access.AuditResultSuccess,
		Details:     details,
	})
}

// ListSources lists configured project error tracking sources inside a workspace.
func (s *Store) ListSources(ctx context.Context, workspaceID id.WorkspaceID) ([]errtrack.Source, error) {
	rows, err := s.q.ListSources(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]errtrack.Source, len(rows))
	for i, r := range rows {
		out[i] = sourceFromListRow(r)
	}
	return out, nil
}

// GetSourceByProject fetches a single project's error tracking source.
func (s *Store) GetSourceByProject(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (errtrack.Source, error) {
	row, err := s.q.GetSourceByProject(ctx, dbgen.GetSourceByProjectParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errtrack.Source{}, errtrack.ErrNotFound
		}
		return errtrack.Source{}, err
	}
	return sourceFromProjectRow(row), nil
}

// GetSourceByKeyHash resolves an active ingest key hash to its project source.
func (s *Store) GetSourceByKeyHash(ctx context.Context, keyHash string) (errtrack.Source, error) {
	row, err := s.q.GetSourceByKeyHash(ctx, keyHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errtrack.Source{}, errtrack.ErrNotFound
		}
		return errtrack.Source{}, err
	}
	return sourceFromKeyHashRow(row), nil
}

// UpsertSource enables or updates error tracking settings for a project and records an audit entry.
func (s *Store) UpsertSource(ctx context.Context, src errtrack.Source, keyHash string, actorID id.UserID) (errtrack.Source, bool, error) {
	var saved errtrack.Source
	var inserted bool
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).UpsertSource(ctx, dbgen.UpsertSourceParams{
			ID:                 src.ID,
			WorkspaceID:        src.WorkspaceID.String(),
			ProjectID:          src.ProjectID.String(),
			Enabled:            src.Enabled,
			IngestKeyHash:      keyHash,
			IngestKeyPrefix:    src.IngestKeyPrefix,
			DailyLimit:         src.DailyLimit,
			RetentionDays:      src.RetentionDays,
			SampleRate:         src.SampleRate,
			NotifyOnNew:        src.NotifyOnNew,
			NotifyOnRegression: src.NotifyOnRegression,
			AllowedOrigins:     nonNilStrings(src.AllowedOrigins),
		})
		if err != nil {
			if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23503" {
				return errtrack.ErrProjectNotFound
			}
			return err
		}
		inserted = row.Inserted
		saved = sourceFromUpsertRow(row)
		return s.recordAudit(ctx, tx, saved.WorkspaceID, actorID, "errtrack.source.upsert", "error_source", saved.ID, map[string]any{
			"projectId":  saved.ProjectID.String(),
			"enabled":    saved.Enabled,
			"dailyLimit": saved.DailyLimit,
		})
	})
	return saved, inserted, err
}

// RotateSourceKey replaces a project's ingest key hash and audits the rotation.
func (s *Store) RotateSourceKey(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, keyHash, keyPrefix string, actorID id.UserID) (errtrack.Source, error) {
	var saved errtrack.Source
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).RotateSourceKey(ctx, dbgen.RotateSourceKeyParams{
			WorkspaceID:     workspaceID.String(),
			ProjectID:       projectID.String(),
			IngestKeyHash:   keyHash,
			IngestKeyPrefix: keyPrefix,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errtrack.ErrNotFound
			}
			return err
		}
		saved = sourceFromRotateRow(row)
		return s.recordAudit(ctx, tx, saved.WorkspaceID, actorID, "errtrack.source.rotate_key", "error_source", saved.ID, map[string]any{
			"projectId": saved.ProjectID.String(),
			"keyPrefix": saved.IngestKeyPrefix,
		})
	})
	return saved, err
}

// IngestTx atomically checks daily quota, deduplicates clientEventId, groups into an issue, and inserts the event.
func (s *Store) IngestTx(ctx context.Context, src errtrack.Source, event errtrack.Event, issueDraft errtrack.Issue) (errtrack.IngestResult, errtrack.Issue, error) {
	tagsJSON, err := json.Marshal(event.Tags)
	if err != nil {
		return errtrack.IngestResult{}, errtrack.Issue{}, err
	}
	ctxJSON, err := json.Marshal(event.Context)
	if err != nil {
		return errtrack.IngestResult{}, errtrack.Issue{}, err
	}

	var res errtrack.IngestResult
	var savedIssue errtrack.Issue
	var quotaExceeded bool

	txErr := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)

		// 1. Check clientEventId deduplication before consuming daily quota so retries are free.
		if event.ClientEventID != "" {
			dup, dErr := q.FindDedupEvent(ctx, dbgen.FindDedupEventParams{
				WorkspaceID:   event.WorkspaceID.String(),
				ProjectID:     event.ProjectID.String(),
				ClientEventID: event.ClientEventID,
			})
			if dErr == nil {
				res = errtrack.IngestResult{
					EventID:      dup.EventID,
					IssueID:      dup.IssueID,
					ShortCode:    dup.ShortCode,
					Deduplicated: true,
				}
				return nil
			}
			if !errors.Is(dErr, pgx.ErrNoRows) {
				return dErr
			}
		}

		// 2. Enforce daily quota on non-test events and persist dropped count if exceeded.
		if !event.IsTest {
			quotaRow, qErr := q.LockSourceForQuota(ctx, src.ID)
			if qErr != nil {
				return qErr
			}
			today := time.Now().UTC().Truncate(24 * time.Hour)
			eventsToday := quotaRow.EventsToday
			if !quotaRow.QuotaDate.Valid || !quotaRow.QuotaDate.Time.UTC().Truncate(24*time.Hour).Equal(today) {
				eventsToday = 0
			}
			if eventsToday >= quotaRow.DailyLimit {
				if err := q.IncrementSourceDropped(ctx, src.ID); err != nil {
					return err
				}
				quotaExceeded = true
				return nil
			}
			if err := q.IncrementSourceAccepted(ctx, src.ID); err != nil {
				return err
			}
		}

		// 3. Upsert or update the grouped issue row under row lock.
		existing, lockErr := q.LockIssueByFingerprint(ctx, dbgen.LockIssueByFingerprintParams{
			WorkspaceID: issueDraft.WorkspaceID.String(),
			ProjectID:   issueDraft.ProjectID.String(),
			Fingerprint: issueDraft.Fingerprint,
			IsTest:      issueDraft.IsTest,
		})

		if errors.Is(lockErr, pgx.ErrNoRows) {
			var affectedCount int64
			if event.UserHash != "" {
				affectedCount = 1
			}
			row, iErr := q.InsertIssue(ctx, dbgen.InsertIssueParams{
				ID:                 issueDraft.ID,
				WorkspaceID:        issueDraft.WorkspaceID.String(),
				ProjectID:          issueDraft.ProjectID.String(),
				Fingerprint:        issueDraft.Fingerprint,
				ShortCode:          issueDraft.ShortCode,
				ExceptionType:      issueDraft.ExceptionType,
				Title:              issueDraft.Title,
				Culprit:            issueDraft.Culprit,
				Level:              string(issueDraft.Level),
				Platform:           string(issueDraft.Platform),
				Environment:        issueDraft.Environment,
				Status:             string(issueDraft.Status),
				IsTest:             issueDraft.IsTest,
				AffectedUsersKnown: event.UserHash != "",
				AffectedUsersCount: affectedCount,
				FirstRelease:       issueDraft.FirstRelease,
				LastRelease:        issueDraft.LastRelease,
				FirstSeenAt:        issueDraft.FirstSeenAt,
				LastSeenAt:         issueDraft.LastSeenAt,
			})
			if iErr != nil {
				return iErr
			}
			savedIssue = issueFromInsertRow(row)
			event.IssueID = savedIssue.ID
			if err := q.InsertEvent(ctx, dbgen.InsertEventParams{
				ID:             event.ID,
				WorkspaceID:    event.WorkspaceID.String(),
				ProjectID:      event.ProjectID.String(),
				IssueID:        event.IssueID,
				ClientEventID:  event.ClientEventID,
				ExceptionType:  event.ExceptionType,
				Message:        event.Message,
				StackTrace:     event.StackTrace,
				Level:          string(event.Level),
				Platform:       string(event.Platform),
				Environment:    event.Environment,
				ReleaseVersion: event.ReleaseVersion,
				Channel:        event.Channel,
				UserHash:       event.UserHash,
				Tags:           tagsJSON,
				Context:        ctxJSON,
				IsTest:         event.IsTest,
				OccurredAt:     event.OccurredAt,
				ReceivedAt:     event.ReceivedAt,
			}); err != nil {
				return err
			}
			res = errtrack.IngestResult{
				EventID:    event.ID,
				IssueID:    savedIssue.ID,
				ShortCode:  savedIssue.ShortCode,
				IsNewIssue: true,
			}
			return nil
		}
		if lockErr != nil {
			return lockErr
		}

		// Existing issue found: insert event first, then compute distinct affected users & regression transition.
		event.IssueID = existing.ID
		if err := q.InsertEvent(ctx, dbgen.InsertEventParams{
			ID:             event.ID,
			WorkspaceID:    event.WorkspaceID.String(),
			ProjectID:      event.ProjectID.String(),
			IssueID:        event.IssueID,
			ClientEventID:  event.ClientEventID,
			ExceptionType:  event.ExceptionType,
			Message:        event.Message,
			StackTrace:     event.StackTrace,
			Level:          string(event.Level),
			Platform:       string(event.Platform),
			Environment:    event.Environment,
			ReleaseVersion: event.ReleaseVersion,
			Channel:        event.Channel,
			UserHash:       event.UserHash,
			Tags:           tagsJSON,
			Context:        ctxJSON,
			IsTest:         event.IsTest,
			OccurredAt:     event.OccurredAt,
			ReceivedAt:     event.ReceivedAt,
		}); err != nil {
			return err
		}

		distinctUsers := existing.AffectedUsersCount
		if event.UserHash != "" {
			cnt, cErr := q.CountDistinctIssueUsers(ctx, dbgen.CountDistinctIssueUsersParams{
				WorkspaceID: event.WorkspaceID.String(),
				IssueID:     existing.ID,
			})
			if cErr != nil {
				return cErr
			}
			distinctUsers = cnt
		}

		nextStatus := errtrack.Status(existing.Status)
		regressed := false
		if nextStatus == errtrack.StatusResolved && !event.IsTest {
			if errtrack.ShouldRegress(existing.ResolvedRelease, event.ReleaseVersion) {
				nextStatus = errtrack.StatusRegressed
				regressed = true
			}
		}
		nextLevel := elevateLevel(errtrack.Level(existing.Level), event.Level)

		updRow, uErr := q.UpdateIssueOnIngest(ctx, dbgen.UpdateIssueOnIngestParams{
			WorkspaceID:        event.WorkspaceID.String(),
			ID:                 existing.ID,
			Status:             string(nextStatus),
			Level:              string(nextLevel),
			Column5:            event.ReleaseVersion,
			Column6:            event.OccurredAt,
			Column7:            event.UserHash != "",
			AffectedUsersCount: distinctUsers,
		})
		if uErr != nil {
			return uErr
		}
		savedIssue = issueFromIngestUpdateRow(updRow)
		res = errtrack.IngestResult{
			EventID:   event.ID,
			IssueID:   savedIssue.ID,
			ShortCode: savedIssue.ShortCode,
			Regressed: regressed,
		}
		return nil
	})
	if txErr != nil {
		return errtrack.IngestResult{}, errtrack.Issue{}, txErr
	}
	if quotaExceeded {
		return errtrack.IngestResult{}, errtrack.Issue{}, errtrack.ErrQuotaExceeded
	}
	return res, savedIssue, nil
}

// ListIssues lists filtered error issues alongside workspace summary health metrics.
func (s *Store) ListIssues(ctx context.Context, filter errtrack.ListIssuesFilter) ([]errtrack.Issue, int64, errtrack.SummaryStats, error) {
	var projectID, status, level, platform string
	if filter.ProjectID != nil {
		projectID = filter.ProjectID.String()
	}
	if filter.Status != nil {
		status = string(*filter.Status)
	}
	if filter.Level != nil {
		level = string(*filter.Level)
	}
	if filter.Platform != nil {
		platform = string(*filter.Platform)
	}
	total, err := s.q.CountIssues(ctx, dbgen.CountIssuesParams{
		WorkspaceID:    filter.WorkspaceID.String(),
		ProjectID:      projectID,
		Status:         status,
		Level:          level,
		Platform:       platform,
		Environment:    filter.Environment,
		ReleaseVersion: filter.Release,
		IncludeTest:    filter.IncludeTest,
		Query:          filter.Query,
	})
	if err != nil {
		return nil, 0, errtrack.SummaryStats{}, err
	}
	statsRow, err := s.q.GetWorkspaceSummaryStats(ctx, filter.WorkspaceID.String())
	if err != nil {
		return nil, 0, errtrack.SummaryStats{}, err
	}
	rows, err := s.q.ListIssues(ctx, dbgen.ListIssuesParams{
		WorkspaceID:    filter.WorkspaceID.String(),
		ProjectID:      projectID,
		Status:         status,
		Level:          level,
		Platform:       platform,
		Environment:    filter.Environment,
		ReleaseVersion: filter.Release,
		IncludeTest:    filter.IncludeTest,
		Query:          filter.Query,
		PageLimit:      clampInt32(filter.Limit),
		PageOffset:     clampInt32(filter.Offset),
	})
	if err != nil {
		return nil, 0, errtrack.SummaryStats{}, err
	}
	out := make([]errtrack.Issue, len(rows))
	for i, r := range rows {
		out[i] = issueFromListRow(r)
	}
	return out, total, errtrack.SummaryStats{
		OpenCount:      statsRow.OpenCount,
		RegressedCount: statsRow.RegressedCount,
		Events24h:      statsRow.Events24h,
		DroppedToday:   statsRow.DroppedToday,
	}, nil
}

// GetIssue loads a single error issue scoped to its workspace.
func (s *Store) GetIssue(ctx context.Context, workspaceID id.WorkspaceID, issueID string) (errtrack.Issue, error) {
	row, err := s.q.GetIssue(ctx, dbgen.GetIssueParams{
		WorkspaceID: workspaceID.String(),
		ID:          issueID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errtrack.Issue{}, errtrack.ErrNotFound
		}
		return errtrack.Issue{}, err
	}
	return issueFromGetRow(row), nil
}

// ListIssueEvents returns the most recent sanitized event occurrences for an issue.
func (s *Store) ListIssueEvents(ctx context.Context, workspaceID id.WorkspaceID, issueID string, limit int) ([]errtrack.Event, error) {
	rows, err := s.q.ListIssueEvents(ctx, dbgen.ListIssueEventsParams{
		WorkspaceID: workspaceID.String(),
		IssueID:     issueID,
		Limit:       clampInt32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]errtrack.Event, len(rows))
	for i, r := range rows {
		tags := make(map[string]string)
		_ = json.Unmarshal(r.Tags, &tags)
		ctxMap := make(map[string]any)
		_ = json.Unmarshal(r.Context, &ctxMap)
		out[i] = errtrack.Event{
			ID:             r.ID,
			WorkspaceID:    id.WorkspaceID(r.WorkspaceID),
			ProjectID:      id.ProjectID(r.ProjectID),
			IssueID:        r.IssueID,
			ClientEventID:  r.ClientEventID,
			ExceptionType:  r.ExceptionType,
			Message:        r.Message,
			StackTrace:     r.StackTrace,
			Level:          errtrack.Level(r.Level),
			Platform:       errtrack.Platform(r.Platform),
			Environment:    r.Environment,
			ReleaseVersion: r.ReleaseVersion,
			Channel:        r.Channel,
			UserHash:       r.UserHash,
			Tags:           tags,
			Context:        ctxMap,
			IsTest:         r.IsTest,
			OccurredAt:     r.OccurredAt,
			ReceivedAt:     r.ReceivedAt,
		}
	}
	return out, nil
}

// UpdateIssue updates issue triage metadata and writes an audit record.
func (s *Store) UpdateIssue(ctx context.Context, issue errtrack.Issue, actorID id.UserID) (errtrack.Issue, error) {
	var updated errtrack.Issue
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).UpdateIssue(ctx, dbgen.UpdateIssueParams{
			WorkspaceID:     issue.WorkspaceID.String(),
			ID:              issue.ID,
			Status:          string(issue.Status),
			ResolvedRelease: issue.ResolvedRelease,
			LinkedCommit:    issue.LinkedCommit,
			Notes:           issue.Notes,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errtrack.ErrNotFound
			}
			return err
		}
		updated = issueFromUpdateRow(row)
		return s.recordAudit(ctx, tx, updated.WorkspaceID, actorID, "errtrack.issue.update", "error_issue", updated.ID, map[string]any{
			"status":          string(updated.Status),
			"resolvedRelease": updated.ResolvedRelease,
		})
	})
	return updated, err
}

// LinkWorkItem links a project work item to an error issue and writes an audit record.
func (s *Store) LinkWorkItem(ctx context.Context, workspaceID id.WorkspaceID, issueID string, workItemID id.WorkItemID, nextStatus errtrack.Status, actorID id.UserID) (errtrack.Issue, error) {
	var updated errtrack.Issue
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		wid := workItemID.String()
		row, err := s.q.WithTx(tx).LinkWorkItem(ctx, dbgen.LinkWorkItemParams{
			WorkspaceID:      workspaceID.String(),
			ID:               issueID,
			LinkedWorkItemID: &wid,
			Status:           string(nextStatus),
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errtrack.ErrNotFound
			}
			return err
		}
		updated = issueFromLinkRow(row)
		return s.recordAudit(ctx, tx, updated.WorkspaceID, actorID, "errtrack.issue.convert_task", "error_issue", updated.ID, map[string]any{
			"workItemId": workItemID.String(),
		})
	})
	return updated, err
}

// DeleteIssue removes an error issue inside its workspace and records an audit entry.
func (s *Store) DeleteIssue(ctx context.Context, workspaceID id.WorkspaceID, issueID string, actorID id.UserID) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).DeleteIssue(ctx, dbgen.DeleteIssueParams{
			WorkspaceID: workspaceID.String(),
			ID:          issueID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errtrack.ErrNotFound
		}
		return s.recordAudit(ctx, tx, workspaceID, actorID, "errtrack.issue.delete", "error_issue", issueID, nil)
	})
}

func elevateLevel(current, incoming errtrack.Level) errtrack.Level {
	rank := func(l errtrack.Level) int {
		switch l {
		case errtrack.LevelWarning:
			return 1
		case errtrack.LevelError:
			return 2
		case errtrack.LevelFatal:
			return 3
		default:
			return 0
		}
	}
	if rank(incoming) > rank(current) {
		return incoming
	}
	return current
}

func clampInt32(v int) int32 {
	if v < 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

func dateToTime(d pgtype.Date) time.Time {
	if !d.Valid {
		return time.Time{}
	}
	return d.Time
}

func ptrWorkItem(v *string) *id.WorkItemID {
	if v == nil || *v == "" {
		return nil
	}
	w := id.WorkItemID(*v)
	return &w
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func sourceFromListRow(r dbgen.ListSourcesRow) errtrack.Source {
	return errtrack.Source{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Enabled: r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix, DailyLimit: r.DailyLimit, RetentionDays: r.RetentionDays,
		SampleRate: r.SampleRate, NotifyOnNew: r.NotifyOnNew, NotifyOnRegression: r.NotifyOnRegression,
		AllowedOrigins: nonNilStrings(r.AllowedOrigins),
		EventsToday: r.EventsToday, DroppedToday: r.DroppedToday, QuotaDate: dateToTime(r.QuotaDate),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func sourceFromProjectRow(r dbgen.GetSourceByProjectRow) errtrack.Source {
	return errtrack.Source{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Enabled: r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix, DailyLimit: r.DailyLimit, RetentionDays: r.RetentionDays,
		SampleRate: r.SampleRate, NotifyOnNew: r.NotifyOnNew, NotifyOnRegression: r.NotifyOnRegression,
		AllowedOrigins: nonNilStrings(r.AllowedOrigins),
		EventsToday: r.EventsToday, DroppedToday: r.DroppedToday, QuotaDate: dateToTime(r.QuotaDate),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func sourceFromKeyHashRow(r dbgen.GetSourceByKeyHashRow) errtrack.Source {
	return errtrack.Source{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Enabled: r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix, DailyLimit: r.DailyLimit, RetentionDays: r.RetentionDays,
		SampleRate: r.SampleRate, NotifyOnNew: r.NotifyOnNew, NotifyOnRegression: r.NotifyOnRegression,
		AllowedOrigins: nonNilStrings(r.AllowedOrigins),
		EventsToday: r.EventsToday, DroppedToday: r.DroppedToday, QuotaDate: dateToTime(r.QuotaDate),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func sourceFromUpsertRow(r dbgen.UpsertSourceRow) errtrack.Source {
	return errtrack.Source{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Enabled: r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix, DailyLimit: r.DailyLimit, RetentionDays: r.RetentionDays,
		SampleRate: r.SampleRate, NotifyOnNew: r.NotifyOnNew, NotifyOnRegression: r.NotifyOnRegression,
		AllowedOrigins: nonNilStrings(r.AllowedOrigins),
		EventsToday: r.EventsToday, DroppedToday: r.DroppedToday, QuotaDate: dateToTime(r.QuotaDate),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func sourceFromRotateRow(r dbgen.RotateSourceKeyRow) errtrack.Source {
	return errtrack.Source{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Enabled: r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix, DailyLimit: r.DailyLimit, RetentionDays: r.RetentionDays,
		SampleRate: r.SampleRate, NotifyOnNew: r.NotifyOnNew, NotifyOnRegression: r.NotifyOnRegression,
		AllowedOrigins: nonNilStrings(r.AllowedOrigins),
		EventsToday: r.EventsToday, DroppedToday: r.DroppedToday, QuotaDate: dateToTime(r.QuotaDate),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func issueFromInsertRow(r dbgen.InsertIssueRow) errtrack.Issue {
	return errtrack.Issue{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Fingerprint: r.Fingerprint,
		ShortCode: r.ShortCode, ExceptionType: r.ExceptionType, Title: r.Title, Culprit: r.Culprit,
		Level: errtrack.Level(r.Level), Platform: errtrack.Platform(r.Platform), Environment: r.Environment,
		Status: errtrack.Status(r.Status), IsTest: r.IsTest, EventCount: r.EventCount,
		AffectedUsersKnown: r.AffectedUsersKnown, AffectedUsersCount: r.AffectedUsersCount,
		FirstRelease: r.FirstRelease, LastRelease: r.LastRelease, ResolvedRelease: r.ResolvedRelease,
		LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID), LinkedCommit: r.LinkedCommit, Notes: r.Notes,
		FirstSeenAt: r.FirstSeenAt, LastSeenAt: r.LastSeenAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func issueFromIngestUpdateRow(r dbgen.UpdateIssueOnIngestRow) errtrack.Issue {
	return errtrack.Issue{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Fingerprint: r.Fingerprint,
		ShortCode: r.ShortCode, ExceptionType: r.ExceptionType, Title: r.Title, Culprit: r.Culprit,
		Level: errtrack.Level(r.Level), Platform: errtrack.Platform(r.Platform), Environment: r.Environment,
		Status: errtrack.Status(r.Status), IsTest: r.IsTest, EventCount: r.EventCount,
		AffectedUsersKnown: r.AffectedUsersKnown, AffectedUsersCount: r.AffectedUsersCount,
		FirstRelease: r.FirstRelease, LastRelease: r.LastRelease, ResolvedRelease: r.ResolvedRelease,
		LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID), LinkedCommit: r.LinkedCommit, Notes: r.Notes,
		FirstSeenAt: r.FirstSeenAt, LastSeenAt: r.LastSeenAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func issueFromListRow(r dbgen.ListIssuesRow) errtrack.Issue {
	return errtrack.Issue{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Fingerprint: r.Fingerprint,
		ShortCode: r.ShortCode, ExceptionType: r.ExceptionType, Title: r.Title, Culprit: r.Culprit,
		Level: errtrack.Level(r.Level), Platform: errtrack.Platform(r.Platform), Environment: r.Environment,
		Status: errtrack.Status(r.Status), IsTest: r.IsTest, EventCount: r.EventCount,
		AffectedUsersKnown: r.AffectedUsersKnown, AffectedUsersCount: r.AffectedUsersCount,
		FirstRelease: r.FirstRelease, LastRelease: r.LastRelease, ResolvedRelease: r.ResolvedRelease,
		LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID), LinkedCommit: r.LinkedCommit, Notes: r.Notes,
		FirstSeenAt: r.FirstSeenAt, LastSeenAt: r.LastSeenAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func issueFromGetRow(r dbgen.GetIssueRow) errtrack.Issue {
	return errtrack.Issue{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Fingerprint: r.Fingerprint,
		ShortCode: r.ShortCode, ExceptionType: r.ExceptionType, Title: r.Title, Culprit: r.Culprit,
		Level: errtrack.Level(r.Level), Platform: errtrack.Platform(r.Platform), Environment: r.Environment,
		Status: errtrack.Status(r.Status), IsTest: r.IsTest, EventCount: r.EventCount,
		AffectedUsersKnown: r.AffectedUsersKnown, AffectedUsersCount: r.AffectedUsersCount,
		FirstRelease: r.FirstRelease, LastRelease: r.LastRelease, ResolvedRelease: r.ResolvedRelease,
		LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID), LinkedCommit: r.LinkedCommit, Notes: r.Notes,
		FirstSeenAt: r.FirstSeenAt, LastSeenAt: r.LastSeenAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func issueFromUpdateRow(r dbgen.UpdateIssueRow) errtrack.Issue {
	return errtrack.Issue{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Fingerprint: r.Fingerprint,
		ShortCode: r.ShortCode, ExceptionType: r.ExceptionType, Title: r.Title, Culprit: r.Culprit,
		Level: errtrack.Level(r.Level), Platform: errtrack.Platform(r.Platform), Environment: r.Environment,
		Status: errtrack.Status(r.Status), IsTest: r.IsTest, EventCount: r.EventCount,
		AffectedUsersKnown: r.AffectedUsersKnown, AffectedUsersCount: r.AffectedUsersCount,
		FirstRelease: r.FirstRelease, LastRelease: r.LastRelease, ResolvedRelease: r.ResolvedRelease,
		LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID), LinkedCommit: r.LinkedCommit, Notes: r.Notes,
		FirstSeenAt: r.FirstSeenAt, LastSeenAt: r.LastSeenAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func issueFromLinkRow(r dbgen.LinkWorkItemRow) errtrack.Issue {
	return errtrack.Issue{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, Fingerprint: r.Fingerprint,
		ShortCode: r.ShortCode, ExceptionType: r.ExceptionType, Title: r.Title, Culprit: r.Culprit,
		Level: errtrack.Level(r.Level), Platform: errtrack.Platform(r.Platform), Environment: r.Environment,
		Status: errtrack.Status(r.Status), IsTest: r.IsTest, EventCount: r.EventCount,
		AffectedUsersKnown: r.AffectedUsersKnown, AffectedUsersCount: r.AffectedUsersCount,
		FirstRelease: r.FirstRelease, LastRelease: r.LastRelease, ResolvedRelease: r.ResolvedRelease,
		LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID), LinkedCommit: r.LinkedCommit, Notes: r.Notes,
		FirstSeenAt: r.FirstSeenAt, LastSeenAt: r.LastSeenAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}
