package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// BackupEnqueuer couples timer replacement to the caller's database transaction.
type BackupEnqueuer func(context.Context, pgx.Tx, delivery.BackupTask, time.Time) error

// BindBackupQueue attaches the panel's queue before any requests or jobs are admitted.
func (s *Store) BindBackupQueue(enqueue BackupEnqueuer) { s.enqueueBackup = enqueue }

// CountPendingPushes exposes only a host-wide count to the local diagnostic endpoint.
func (s *Store) CountPendingPushes(ctx context.Context) (int64, error) {
	return s.q.CountPendingPushes(ctx)
}

// BackupMetadata uses one MVCC snapshot and a fixed projection shared with the host.
func (s *Store) BackupMetadata(ctx context.Context, r delivery.Repository) (json.RawMessage, error) {
	return s.q.BackupMetadata(ctx, dbgen.BackupMetadataParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
}

func backupRow(row dbgen.DeliveryRepositoryBackup) (delivery.RepositoryBackup, error) {
	b := delivery.RepositoryBackup{ID: row.ID, WorkspaceID: row.WorkspaceID, RepositoryID: row.RepositoryID,
		RestoreSourceID: row.RestoreSourceID, CreatedBy: row.CreatedBy, TriggerKind: row.TriggerKind, Status: row.Status, OperationID: row.OperationID,
		SizeBytes: row.SizeBytes, ErrorCode: row.ErrorCode, ErrorMessage: row.ErrorMessage,
		CreatedAt: row.CreatedAt, VerifiedAt: row.VerifiedAt, FinishedAt: row.FinishedAt}
	if row.Manifest != nil {
		if err := json.Unmarshal(row.Manifest, &b.Manifest); err != nil {
			return b, err
		}
	}
	if row.Verification != nil {
		if err := json.Unmarshal(row.Verification, &b.Verification); err != nil {
			return b, err
		}
	}
	return b, nil
}

// GetBackup never resolves an ID without both tenancy boundaries.
func (s *Store) GetBackup(ctx context.Context, r delivery.Repository, key string) (delivery.RepositoryBackup, error) {
	row, err := s.q.GetBackup(ctx, dbgen.GetBackupParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.RepositoryBackup{}, delivery.BackupMissing()
	}
	if err != nil {
		return delivery.RepositoryBackup{}, err
	}
	return backupRow(row)
}

// GetRestoreSource admits an expired point only for its outstanding restore operation.
func (s *Store) GetRestoreSource(ctx context.Context, r delivery.Repository, key, operation string) (delivery.RepositoryBackup, error) {
	row, err := s.q.GetRestoreSource(ctx, dbgen.GetRestoreSourceParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: key, OperationID: operation})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.RepositoryBackup{}, delivery.BackupMissing()
	}
	if err != nil {
		return delivery.RepositoryBackup{}, err
	}
	return backupRow(row)
}

// ListBackups returns the retained inventory in stable creation order.
func (s *Store) ListBackups(ctx context.Context, r delivery.Repository, limit, offset int32) ([]delivery.RepositoryBackup, error) {
	rows, err := s.q.ListBackups(ctx, dbgen.ListBackupsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, PageLimit: limit, PageOffset: offset})
	if err != nil {
		return nil, err
	}
	items := make([]delivery.RepositoryBackup, len(rows))
	for i, row := range rows {
		if items[i], err = backupRow(row); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (s *Store) backupAudit(ctx context.Context, tx pgx.Tx, r delivery.Repository, actor, op, action, key string, success bool) error {
	result := access.AuditResultSuccess
	if !success {
		result = access.AuditResultFailed
	}
	details := map[string]any{}
	if key != "" {
		details["backupId"] = key
	}
	return s.audit(ctx, tx, access.AuditEntry{ID: id.NewAudit(), WorkspaceID: id.WorkspaceID(r.WorkspaceID), ActorID: id.UserID(actor),
		OperationID: id.OperationID(op), Action: action, TargetType: "repository", TargetID: r.ID, Result: result, Details: details})
}

// GetBackupSchedule also serves the defaults before the first configuration write.
func (s *Store) GetBackupSchedule(ctx context.Context, r delivery.Repository) (delivery.BackupSchedule, error) {
	row, err := s.q.GetBackupSchedule(ctx, dbgen.GetBackupScheduleParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.BackupSchedule{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, IntervalHours: 24, RetainCount: 7}, nil
	}
	return delivery.BackupSchedule(row), err
}

func (s *Store) arm(ctx context.Context, tx pgx.Tx, r delivery.Repository, op string, at *time.Time) error {
	if s.enqueueBackup == nil {
		return delivery.Offline(errors.New("repository backup queue unavailable"))
	}
	return s.enqueueBackup(ctx, tx, delivery.BackupTask{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, OperationID: op}, *at)
}

func nextBackup(hours int32) (string, *time.Time) {
	next := time.Now().UTC().Add(time.Duration(hours) * time.Hour)
	return id.NewOperation().String(), &next
}

// PutBackupSchedule replaces the operation fence in the same commit as its River timer.
func (s *Store) PutBackupSchedule(ctx context.Context, r delivery.Repository, in delivery.BackupSchedule) (delivery.BackupSchedule, error) {
	var row dbgen.DeliveryRepositoryBackupSchedule
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := lockAuthorized(ctx, q, r, in.UpdatedBy, false, delivery.ActionAdmin); err != nil {
			return err
		}
		args := dbgen.PutBackupScheduleParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, Enabled: in.Enabled, IntervalHours: in.IntervalHours, RetainCount: in.RetainCount, UpdatedBy: in.UpdatedBy}
		if in.Enabled {
			args.ScheduledOperationID, args.NextBackupAt = nextBackup(in.IntervalHours)
			if err := s.arm(ctx, tx, r, args.ScheduledOperationID, args.NextBackupAt); err != nil {
				return err
			}
		}
		var err error
		row, err = q.PutBackupSchedule(ctx, args)
		if err != nil {
			return err
		}
		return s.backupAudit(ctx, tx, r, in.UpdatedBy, id.NewOperation().String(), "git.backup.schedule", "", true)
	})
	return delivery.BackupSchedule(row), err
}

// StartBackup consumes a due timer exactly once. Scheduling its successor here means
// a failed or interrupted disk operation cannot silently stop the series.
func (s *Store) StartBackup(ctx context.Context, r delivery.Repository, b delivery.RepositoryBackup) (delivery.RepositoryBackup, error) {
	var row dbgen.DeliveryRepositoryBackup
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		actions := []delivery.RepositoryAction{delivery.ActionAdmin}
		if b.TriggerKind == "pre_restore" && r.Visibility == "public" {
			actions = append(actions, delivery.ActionPublish)
		}
		if err := lockAuthorized(ctx, q, r, b.CreatedBy, false, actions...); err != nil {
			return err
		}
		if b.TriggerKind == "pre_restore" {
			if !id.ValidGitBackup(b.RestoreSourceID) || b.ID != delivery.PreRestoreID(b.OperationID) {
				return delivery.BackupMissing()
			}
			// Retention also locks the repository first. No sweep can pass between validation and pinning.
			_, err := q.LockRestoreSource(ctx, dbgen.LockRestoreSourceParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: b.RestoreSourceID})
			if errors.Is(err, pgx.ErrNoRows) {
				return delivery.BackupMissing()
			}
			if err != nil {
				return err
			}
			n, err := q.FenceRestore(ctx, dbgen.FenceRestoreParams{WorkspaceID: r.WorkspaceID, ID: r.ID, RestoreOperationID: b.OperationID})
			if err != nil {
				return err
			}
			if n != 1 {
				return delivery.PullMirrorReadOnly()
			}
		}
		if b.TriggerKind == "scheduled" {
			schedule, err := q.GetBackupSchedule(ctx, dbgen.GetBackupScheduleParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
			if err != nil {
				return err
			}
			op, at := nextBackup(schedule.IntervalHours)
			n, err := q.AdvanceBackupSchedule(ctx, dbgen.AdvanceBackupScheduleParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID,
				UpdatedBy: b.CreatedBy, ScheduledOperationID: b.OperationID, NextOperationID: op, NextBackupAt: at})
			if err != nil {
				return err
			}
			if n == 0 {
				if schedule.Enabled && schedule.ScheduledOperationID == b.OperationID {
					// River can promote a timer slightly before the server clock reaches its deadline.
					if schedule.NextBackupAt == nil {
						return errors.New("missing backup schedule deadline")
					}
					return &delivery.RetryAfterError{Delay: max(time.Second, time.Until(*schedule.NextBackupAt))}
				}
				return nil
			}
			if err = s.arm(ctx, tx, r, op, at); err != nil {
				return err
			}
		}
		var err error
		row, err = q.InsertBackup(ctx, dbgen.InsertBackupParams{ID: b.ID, WorkspaceID: r.WorkspaceID, RepositoryID: r.ID,
			RestoreSourceID: b.RestoreSourceID, OperationID: b.OperationID, TriggerKind: b.TriggerKind, CreatedBy: b.CreatedBy})
		return err
	})
	if err != nil {
		return delivery.RepositoryBackup{}, err
	}
	return backupRow(row)
}

func finishBackup(ctx context.Context, q *dbgen.Queries, r delivery.Repository, b delivery.RepositoryBackup) (dbgen.DeliveryRepositoryBackup, error) {
	args := dbgen.FinishBackupParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: b.ID, OperationID: b.OperationID,
		Status: b.Status, SizeBytes: b.SizeBytes, ErrorCode: b.ErrorCode, ErrorMessage: b.ErrorMessage}
	if b.Manifest != nil {
		var err error
		if args.Manifest, err = json.Marshal(b.Manifest); err != nil {
			return dbgen.DeliveryRepositoryBackup{}, err
		}
		if args.Verification, err = json.Marshal(b.Verification); err != nil {
			return dbgen.DeliveryRepositoryBackup{}, err
		}
	}
	return q.FinishBackup(ctx, args)
}

// FinishBackup retires only verified scheduled points. Failed captures cannot evict good copies.
func (s *Store) FinishBackup(ctx context.Context, r delivery.Repository, b delivery.RepositoryBackup) (delivery.RepositoryBackup, error) {
	var row dbgen.DeliveryRepositoryBackup
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// This is a system receipt, not a new operation by the original administrator.
		if _, err := q.LockRepository(ctx, dbgen.LockRepositoryParams{WorkspaceID: r.WorkspaceID, ID: r.ID}); err != nil {
			return err
		}
		var err error
		if row, err = finishBackup(ctx, q, r, b); err != nil {
			return err
		}
		if row.TriggerKind == "pre_restore" {
			if b.Status != "failed" {
				return delivery.RepositoryRestoring()
			}
			n, err := q.AbortRestore(ctx, dbgen.AbortRestoreParams{WorkspaceID: r.WorkspaceID, ID: r.ID, RestoreOperationID: b.OperationID})
			if err != nil {
				return err
			}
			if n != 1 {
				return delivery.RepositoryRestoring()
			}
		}
		if row.TriggerKind == "scheduled" && row.Status == "ready" {
			retain, err := q.CompleteScheduledBackup(ctx, dbgen.CompleteScheduledBackupParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
			if err != nil {
				return err
			}
			if err = q.ExpireBackups(ctx, dbgen.ExpireBackupsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, RetainCount: retain}); err != nil {
				return err
			}
		}
		return s.backupAudit(ctx, tx, r, row.CreatedBy, row.OperationID, "git.backup.create", b.ID, b.Status == "ready")
	})
	if err != nil {
		return delivery.RepositoryBackup{}, err
	}
	return backupRow(row)
}

// RecordVerification retains the original manifest even if this drill detects corruption.
func (s *Store) RecordVerification(ctx context.Context, r delivery.Repository, actor string, v delivery.BackupVerification) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	args := dbgen.VerifyBackupParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: v.BackupID, Verification: data, Status: "ready"}
	if !v.Valid {
		args.Status, args.ErrorCode, args.ErrorMessage = "corrupted", "GIT_BACKUP_CORRUPTED", "Backup integrity check failed."
	}
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := lockAuthorized(ctx, q, r, actor, false, delivery.ActionAdmin); err != nil {
			return err
		}
		n, err := q.VerifyBackup(ctx, args)
		if err != nil {
			return err
		}
		if n == 0 {
			return delivery.BackupMissing()
		}
		return s.backupAudit(ctx, tx, r, actor, id.NewOperation().String(), "git.backup.verify", v.BackupID, v.Valid)
	})
}

// CheckRestoreName treats retired paths as occupied even for an administrator.
func (s *Store) CheckRestoreName(ctx context.Context, r delivery.Repository, name string) error {
	taken, err := s.q.BackupTargetTaken(ctx, dbgen.BackupTargetTakenParams{WorkspaceID: r.WorkspaceID, Name: name})
	if err != nil {
		return err
	}
	if !taken.Valid || taken.Bool {
		return delivery.NameTaken()
	}
	return nil
}

// IsRestoreTarget rejects ordinary create, import and fork reservations.
func (s *Store) IsRestoreTarget(ctx context.Context, r delivery.Repository) (bool, error) {
	return s.q.IsRestoreTarget(ctx, dbgen.IsRestoreTargetParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
}

// ReserveRestore deliberately withholds the clone path so normal creation retries
// cannot resume this registration while the host is unpacking the archive.
func (s *Store) ReserveRestore(ctx context.Context, r, target delivery.Repository, actor string) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := lockAuthorized(ctx, q, r, actor, false, delivery.ActionAdmin); err != nil {
			return err
		}
		n, err := q.Reserve(ctx, dbgen.ReserveParams{WorkspaceID: r.WorkspaceID, ID: target.ID, Name: target.Name, OwnerID: actor, DefaultBranch: target.DefaultBranch,
			ForkParentWorkspaceID: target.ForkParentWorkspaceID, ForkParentRepositoryID: target.ForkParentRepositoryID, ForkPrivateUpstream: target.ForkPrivateUpstream})
		if err != nil {
			return err
		}
		if n != 1 {
			return delivery.NameTaken()
		}
		return nil
	})
}

// ReleaseRestore discards only a failed reservation without any clone path.
func (s *Store) ReleaseRestore(ctx context.Context, target delivery.Repository) error {
	return s.q.ReleaseRestoreTarget(ctx, dbgen.ReleaseRestoreTargetParams{WorkspaceID: target.WorkspaceID, ID: target.ID, OwnerID: target.OwnerID})
}

// PublishRestore commits the private path or overwrite receipt and audit together.
func (s *Store) PublishRestore(ctx context.Context, r, target delivery.Repository, actor, key, op string, safety *delivery.RepositoryBackup) (delivery.Repository, error) {
	var row dbgen.DeliveryRepository
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Lock both registrations in ID order before rechecking the source grant.
		if safety == nil && target.ID < r.ID {
			if _, err := q.LockRepository(ctx, dbgen.LockRepositoryParams{WorkspaceID: r.WorkspaceID, ID: target.ID}); err != nil {
				return err
			}
		}
		var err error
		action := "git.backup.restore"
		if safety != nil {
			// The immutable operation owns publication even if the initiating session expired after the swap.
			row, err = q.LockRepository(ctx, dbgen.LockRepositoryParams{WorkspaceID: r.WorkspaceID, ID: r.ID})
			if err != nil {
				return err
			}
			saved, e := q.GetBackup(ctx, dbgen.GetBackupParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: delivery.PreRestoreID(op)})
			if e != nil {
				return e
			}
			if saved.OperationID != op || saved.TriggerKind != "pre_restore" || saved.RestoreSourceID != key || safety.ID != saved.ID || safety.OperationID != op || target.ID != r.ID || target.WorkspaceID != r.WorkspaceID {
				return delivery.BackupMissing()
			}
			if saved.Status == "ready" {
				return nil
			}
			if row.RestoreOperationID != op || safety.Status != "ready" {
				return delivery.RepositoryRestoring()
			}
			action = "git.backup.restore_overwrite"
			actor = saved.CreatedBy
			if _, err = finishBackup(ctx, q, r, *safety); err != nil {
				return err
			}
			row, err = q.CompleteRestore(ctx, dbgen.CompleteRestoreParams{WorkspaceID: r.WorkspaceID, ID: r.ID, RestoreOperationID: op, DefaultBranch: target.DefaultBranch})
		} else {
			if err = lockAuthorized(ctx, q, r, actor, false, delivery.ActionAdmin); err != nil {
				return err
			}
			if err = claimPath(ctx, q, target, target.Name); err != nil {
				return err
			}
			n, e := q.Publish(ctx, dbgen.PublishParams{WorkspaceID: r.WorkspaceID, ID: target.ID, OwnerID: actor})
			if e != nil {
				return e
			}
			if n != 1 {
				return apperr.Conflict("REPOSITORY_CHANGED", "Restore reservation changed.")
			}
			row, err = q.RepositoryByID(ctx, dbgen.RepositoryByIDParams{WorkspaceID: r.WorkspaceID, ID: target.ID})
		}
		if err != nil {
			return err
		}
		return s.backupAudit(ctx, tx, target, actor, op, action, key, true)
	})
	return delivery.Repository(row), err
}

// DisableBackupTimer invalidates only the obsolete owner's timer, leaving concurrent edits intact.
func (s *Store) DisableBackupTimer(ctx context.Context, t delivery.BackupTask) error {
	if _, err := id.ParseOperation(t.OperationID); err != nil {
		return err
	}
	return s.q.DisableBackupSchedule(ctx, dbgen.DisableBackupScheduleParams{WorkspaceID: t.WorkspaceID, RepositoryID: t.RepositoryID, TimerID: t.OperationID})
}
