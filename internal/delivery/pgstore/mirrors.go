package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// MirrorStore keeps job insertion inside the same transaction as each operation fence.
type MirrorStore struct {
	*Store
	enqueue func(context.Context, pgx.Tx, delivery.MirrorTask, time.Time) error
}

// NewMirrorStore binds the Git queue without giving the domain a database handle.
func NewMirrorStore(store *Store, enqueue func(context.Context, pgx.Tx, delivery.MirrorTask, time.Time) error) *MirrorStore {
	return &MirrorStore{store, enqueue}
}

// HasPullMirror includes paused and failed replicas until explicitly disabled.
func (s *Store) HasPullMirror(ctx context.Context, r delivery.Repository) (bool, error) {
	return s.q.HasPullMirror(ctx, dbgen.HasPullMirrorParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
}

func mirror(row dbgen.DeliveryRepositoryMirror) (delivery.RepositoryMirror, error) {
	m := delivery.RepositoryMirror{ID: row.ID, WorkspaceID: row.WorkspaceID, RepositoryID: row.RepositoryID, Direction: delivery.MirrorDirection(row.Direction),
		Remote:         delivery.ImportSource{URL: row.RemoteUrl, AuthUsername: row.AuthUsername, SSHKnownHost: row.SshKnownHost, SSHHostFingerprint: row.SshHostFingerprint},
		RequiresSecret: row.RequiresSecret, Enabled: row.Enabled, SyncIntervalMinutes: row.SyncIntervalMinutes, ConfirmExternalPublish: row.ConfirmExternalPublish,
		Status: row.Status, ActiveOperationID: row.ActiveOperationID, LastErrorCode: row.LastErrorCode, LastErrorMessage: row.LastErrorMessage,
		LastSyncedAt: row.LastSyncedAt, NextSyncAt: row.NextSyncAt, CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	if row.SecretID != nil {
		m.Remote.SecretID = *row.SecretID
	}
	if row.OperationActor != nil {
		m.OperationActor = *row.OperationActor
	}
	if err := json.Unmarshal(row.AllowedBranches, &m.AllowedBranches); err != nil {
		return m, err
	}
	if err := json.Unmarshal(row.AllowedTags, &m.AllowedTags); err != nil {
		return m, err
	}
	if err := json.Unmarshal(row.LastBaseline, &m.LastBaseline); err != nil {
		return m, err
	}
	if err := json.Unmarshal(row.ApprovedForceActions, &m.ApprovedForceActions); err != nil {
		return m, err
	}
	if row.LastResult != nil {
		if err := json.Unmarshal(row.LastResult, &m.LastResult); err != nil {
			return m, err
		}
	}
	return m, nil
}

func lockMirror(ctx context.Context, q *dbgen.Queries, r delivery.Repository, actor string, direction delivery.MirrorDirection) error {
	action, err := r.MirrorAction(direction)
	if err != nil {
		return err
	}
	return lockAuthorized(ctx, q, r, actor, false, delivery.ActionAdmin, action)
}

// Mirrors scopes reports to the authorized repository, including single-item lookups.
func (s *MirrorStore) Mirrors(ctx context.Context, r delivery.Repository, key string) ([]delivery.RepositoryMirror, error) {
	rows, err := s.q.ListMirrors(ctx, dbgen.ListMirrorsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, MirrorID: key})
	if err != nil {
		return nil, err
	}
	items := make([]delivery.RepositoryMirror, len(rows))
	for i, row := range rows {
		if items[i], err = mirror(row); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (s *MirrorStore) schedule(ctx context.Context, tx pgx.Tx, m delivery.RepositoryMirror) (string, *time.Time, error) {
	if !m.Enabled || m.Status != "idle" || m.SyncIntervalMinutes == 0 {
		return "", nil, nil
	}
	at := time.Now().UTC().Add(time.Duration(m.SyncIntervalMinutes) * time.Minute)
	t := delivery.MirrorTask{WorkspaceID: m.WorkspaceID, MirrorID: m.ID, OperationID: id.NewOperation().String()}
	return t.OperationID, &at, s.enqueue(ctx, tx, t, at)
}

func (s *MirrorStore) auditMirror(ctx context.Context, tx pgx.Tx, m delivery.RepositoryMirror, actor, op, action string) error {
	result := access.AuditResultSuccess
	details := map[string]any{"repositoryId": m.RepositoryID, "direction": m.Direction, "enabled": m.Enabled}
	if action == "git.mirror.detach" {
		details["lastBaseline"] = m.LastBaseline
	}
	if action == "git.mirror.sync" {
		details["status"], details["errorCode"] = m.Status, m.LastErrorCode
		if m.Status != "idle" {
			result = access.AuditResultFailed
		}
	}
	if action == "git.mirror.sync.requested" {
		details["approvedForceActions"] = m.ApprovedForceActions
	}
	return s.audit(ctx, tx, access.AuditEntry{ID: id.NewAudit(), WorkspaceID: id.WorkspaceID(m.WorkspaceID), ActorID: id.UserID(actor),
		OperationID: id.OperationID(op), Action: action, TargetType: "repository_mirror", TargetID: m.ID, Result: result, Details: details})
}

func mirrorMutationError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.MirrorChanged()
	}
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		if pg.ConstraintName == "repository_mirrors_single_pull" {
			return apperr.Conflict("MIRROR_PULL_EXISTS", "The repository already has an enabled pull mirror.")
		}
		if pg.Code == "23503" {
			return apperr.NotFound("SECRET_NOT_FOUND", "Mirror credential is unavailable.")
		}
	}
	return err
}

// SaveMirror serializes opposite directions on the repository, including concurrent first inserts.
func (s *MirrorStore) SaveMirror(ctx context.Context, r delivery.Repository, actor string, m delivery.RepositoryMirror, action string, remove bool) (delivery.RepositoryMirror, error) {
	loc, err := delivery.ParseRemoteLocator(m.Remote.URL)
	if err != nil || r.ID != m.RepositoryID || r.WorkspaceID != m.WorkspaceID {
		return m, delivery.MirrorChanged()
	}
	branches, err := json.Marshal(m.AllowedBranches)
	if err != nil {
		return m, err
	}
	tags, err := json.Marshal(m.AllowedTags)
	if err != nil {
		return m, err
	}
	var secret *string
	if m.Remote.SecretID != "" {
		secret = &m.Remote.SecretID
	}
	err = pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// A separate lookup after the row lock sees the previous administrator's committed changes.
		if remove && action == "git.mirror.delete" {
			if err := lockAuthorized(ctx, q, r, actor, false, delivery.ActionAdmin); err != nil {
				return err
			}
		} else if err := lockMirror(ctx, q, r, actor, m.Direction); err != nil {
			return err
		}
		if m.Direction == delivery.MirrorPull {
			if err := q.AdvancePolicyVersion(ctx, dbgen.AdvancePolicyVersionParams{WorkspaceID: r.WorkspaceID, ID: r.ID}); err != nil {
				return err
			}
		}
		if remove {
			n, err := q.DeleteMirror(ctx, dbgen.DeleteMirrorParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: m.ID, UpdatedAt: m.UpdatedAt})
			if err != nil {
				return err
			}
			if n == 0 {
				return delivery.MirrorChanged()
			}
		} else {
			conflict, err := q.MirrorConflict(ctx, dbgen.MirrorConflictParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, Direction: string(m.Direction)})
			if err != nil {
				return err
			}
			if conflict && m.Enabled {
				return delivery.BidirectionalMirror()
			}
			timer, next, err := s.schedule(ctx, tx, m)
			if err != nil {
				return err
			}
			var row dbgen.DeliveryRepositoryMirror
			if m.CreatedAt.IsZero() {
				row, err = q.InsertMirror(ctx, dbgen.InsertMirrorParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: m.ID, Direction: string(m.Direction),
					RemoteUrl: loc.RedactedURL(), CanonicalKey: loc.CanonicalKey(), SecretID: secret, RequiresSecret: m.RequiresSecret, AuthUsername: m.Remote.AuthUsername,
					SshKnownHost: m.Remote.SSHKnownHost, SshHostFingerprint: m.Remote.SSHHostFingerprint, AllowedBranches: branches, AllowedTags: tags,
					Enabled: m.Enabled, SyncIntervalMinutes: m.SyncIntervalMinutes, ConfirmExternalPublish: m.ConfirmExternalPublish, CreatedBy: actor, ScheduledOperationID: timer, NextSyncAt: next})
			} else {
				row, err = q.UpdateMirror(ctx, dbgen.UpdateMirrorParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: m.ID, SecretID: secret, RequiresSecret: m.RequiresSecret,
					AuthUsername: m.Remote.AuthUsername, SshKnownHost: m.Remote.SSHKnownHost, SshHostFingerprint: m.Remote.SSHHostFingerprint,
					AllowedBranches: branches, AllowedTags: tags, Enabled: m.Enabled, SyncIntervalMinutes: m.SyncIntervalMinutes, UpdatedAt: m.UpdatedAt, ScheduledOperationID: timer, NextSyncAt: next})
			}
			if err != nil {
				return mirrorMutationError(err)
			}
			if m, err = mirror(row); err != nil {
				return err
			}
		}
		return s.auditMirror(ctx, tx, m, actor, id.NewOperation().String(), action)
	})
	return m, err
}

// QueueMirror supersedes any old timer and atomically records single-use approvals.
func (s *MirrorStore) QueueMirror(ctx context.Context, r delivery.Repository, m delivery.RepositoryMirror, digest string) (delivery.RepositoryMirror, error) {
	if m.ApprovedForceActions == nil {
		m.ApprovedForceActions = []delivery.MirrorForceAction{}
	}
	approved, err := json.Marshal(m.ApprovedForceActions)
	if err != nil {
		return m, err
	}
	err = pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := lockMirror(ctx, q, r, m.OperationActor, m.Direction); err != nil {
			return err
		}
		if len(m.ApprovedForceActions) > 0 {
			// A completed sync can replace the report while the caller waits for the repository lock.
			locked, e := q.LockMirrorReport(ctx, dbgen.LockMirrorReportParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: m.ID})
			if errors.Is(e, pgx.ErrNoRows) {
				return delivery.MirrorApprovalChanged()
			}
			if e != nil {
				return e
			}
			current, e := mirror(locked)
			if e != nil {
				return e
			}
			if current.Status != "paused" || current.LastResult == nil || m.LastResult == nil ||
				current.LastResult.ReportDigest() != digest || !slices.Equal(current.LastResult.Blocked, m.LastResult.Blocked) {
				return delivery.MirrorApprovalChanged()
			}
		}
		row, err := q.QueueMirror(ctx, dbgen.QueueMirrorParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: m.ID, ActiveOperationID: m.ActiveOperationID, OperationActor: &m.OperationActor, ApprovedForceActions: approved, UpdatedAt: m.UpdatedAt})
		if err != nil {
			return mirrorMutationError(err)
		}
		if m, err = mirror(row); err != nil {
			return err
		}
		t := delivery.MirrorTask{WorkspaceID: m.WorkspaceID, MirrorID: m.ID, OperationID: m.ActiveOperationID}
		if err = s.enqueue(ctx, tx, t, time.Time{}); err != nil {
			return err
		}
		return s.auditMirror(ctx, tx, m, m.OperationActor, t.OperationID, "git.mirror.sync.requested")
	})
	return m, err
}

// ActiveMirror lets the host recover the exact configuration without trusting control parameters.
func (s *Store) ActiveMirror(ctx context.Context, t delivery.MirrorTask) (delivery.RepositoryMirror, error) {
	row, err := s.q.ActiveMirror(ctx, dbgen.ActiveMirrorParams{WorkspaceID: t.WorkspaceID, ID: t.MirrorID, ActiveOperationID: t.OperationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.RepositoryMirror{}, nil
	}
	if err != nil {
		return delivery.RepositoryMirror{}, err
	}
	return mirror(row)
}

// ClaimMirror distinguishes obsolete jobs from rescued operations with uncertain remote effects.
func (s *MirrorStore) ClaimMirror(ctx context.Context, t delivery.MirrorTask) (delivery.RepositoryMirror, bool, error) {
	row, err := s.q.ClaimMirror(ctx, dbgen.ClaimMirrorParams{WorkspaceID: t.WorkspaceID, ID: t.MirrorID, ActiveOperationID: t.OperationID})
	if errors.Is(err, pgx.ErrNoRows) {
		// A valid timer can become due between UPDATE and this check. Keep it retryable
		// until claimed or superseded, even across the deadline boundary.
		pending, e := s.q.PendingMirrorTimer(ctx, dbgen.PendingMirrorTimerParams{WorkspaceID: t.WorkspaceID, ID: t.MirrorID, ScheduledOperationID: t.OperationID})
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return delivery.RepositoryMirror{}, false, e
		}
		if pending != nil {
			return delivery.RepositoryMirror{}, false, &delivery.RetryAfterError{Delay: max(time.Second, time.Until(*pending))}
		}
		m, err := s.ActiveMirror(ctx, t)
		return m, false, err
	}
	if err != nil {
		return delivery.RepositoryMirror{}, false, err
	}
	m, err := mirror(row)
	return m, true, err
}

// FinishMirror commits the baseline, next timer and redacted outcome together.
func (s *MirrorStore) FinishMirror(ctx context.Context, m delivery.RepositoryMirror) error {
	baseline, err := json.Marshal(m.LastBaseline)
	if err != nil {
		return err
	}
	var result []byte
	if m.LastResult != nil {
		if result, err = json.Marshal(m.LastResult); err != nil {
			return err
		}
	}
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		timer, next, err := s.schedule(ctx, tx, m)
		if err != nil {
			return err
		}
		n, err := s.q.WithTx(tx).FinishMirror(ctx, dbgen.FinishMirrorParams{WorkspaceID: m.WorkspaceID, ID: m.ID, ActiveOperationID: m.ActiveOperationID, Status: m.Status, LastBaseline: baseline, LastResult: result, LastErrorCode: m.LastErrorCode, LastErrorMessage: m.LastErrorMessage, ScheduledOperationID: timer, NextSyncAt: next})
		if err != nil {
			return err
		}
		if n == 0 {
			return delivery.MirrorChanged()
		}
		return s.auditMirror(ctx, tx, m, m.OperationActor, m.ActiveOperationID, "git.mirror.sync")
	})
}
