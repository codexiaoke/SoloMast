package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

type mirrorTimerStore struct{ delivery.MirrorStore }

func (mirrorTimerStore) ClaimMirror(context.Context, delivery.MirrorTask) (delivery.RepositoryMirror, bool, error) {
	return delivery.RepositoryMirror{}, false, &delivery.RetryAfterError{Delay: time.Minute}
}

type backupTimerStore struct {
	delivery.Store
	delivery.Membership
	repo delivery.Repository
	op   string
	err  error
}

func (s backupTimerStore) ByID(context.Context, string, string) (delivery.Repository, error) {
	return s.repo, nil
}
func (s backupTimerStore) GetBackupSchedule(context.Context, delivery.Repository) (delivery.BackupSchedule, error) {
	return delivery.BackupSchedule{Enabled: true, ScheduledOperationID: s.op, UpdatedBy: s.repo.OwnerID}, nil
}
func (backupTimerStore) CanWriteWorkspace(context.Context, id.UserID, id.WorkspaceID) error {
	return nil
}
func (s backupTimerStore) StartBackup(context.Context, delivery.Repository, delivery.RepositoryBackup) (delivery.RepositoryBackup, error) {
	return delivery.RepositoryBackup{}, s.err
}

func TestGitTimersSnooze(t *testing.T) {
	t.Parallel()
	ws, op := id.NewWorkspace().String(), id.NewOperation().String()
	check := func(err error, delay time.Duration) {
		t.Helper()
		if snooze, ok := errors.AsType[*river.JobSnoozeError](err); !ok || snooze.Duration != delay {
			t.Fatalf("expected snooze %v, got %v", delay, err)
		}
	}
	mirror := gitMirrorWorker{service: delivery.NewMirrorService(nil, mirrorTimerStore{}, nil, nil)}
	check(mirror.Work(t.Context(), &river.Job[GitMirrorJobArgs]{Args: GitMirrorJobArgs{WorkspaceID: ws, MirrorID: id.NewGitMirror(), OperationID: op}}), time.Minute)
	repo := delivery.Repository{ID: id.NewRepository(), WorkspaceID: ws, OwnerID: id.NewUser().String(), State: "ready"}
	store := &backupTimerStore{repo: repo, op: op, err: &delivery.RetryAfterError{Delay: 2 * time.Minute}}
	backup := gitBackupWorker{service: delivery.New(store, store, nil)}
	job := &river.Job[GitBackupJobArgs]{Args: GitBackupJobArgs{WorkspaceID: ws, RepositoryID: repo.ID, OperationID: op}}
	check(backup.Work(t.Context(), job), 2*time.Minute)
	store.err = delivery.RepositoryRestoring()
	check(backup.Work(t.Context(), job), 30*time.Second)
	store.repo.RestoreOperationID = id.NewOperation().String()
	store.err = errors.New("must not claim a fenced repository")
	check(backup.Work(t.Context(), job), 30*time.Second)
}
