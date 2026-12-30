package gitserver

import (
	"context"
	"encoding/json"
	"io"
	"testing"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

func (*writeStore) BackupMetadata(context.Context, delivery.Repository) (json.RawMessage, error) {
	return json.RawMessage(`{"protectionRules":[]}`), nil
}

func (*writeStore) CountPendingPushes(context.Context) (int64, error) { return 3, nil }

func TestBackupControlAdmission(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	data, _ := f.store.BackupMetadata(ctx, r)
	key := id.NewGitBackup()
	_, err := f.CreateBackup(ctx, r, id.NewUser().String(), key, data)
	expectWriteFailure(t, err, 403, "FORBIDDEN")
	_, err = f.CreateBackup(ctx, r, r.OwnerID, key, json.RawMessage(`{"protectionRules":[{}]}`))
	expectWriteFailure(t, err, 409, "REPOSITORY_CHANGED")
	f.store.recoveryFailed.Store(true)
	_, err = f.CreateBackup(ctx, r, r.OwnerID, key, data)
	expectWriteFailure(t, err, 503, "UNAVAILABLE")
	f.store.recoveryFailed.Store(false)
	f.store.archived.Store(true)
	f.store.mirror.Store(true)
	if _, err = f.CreateBackup(ctx, r, r.OwnerID, key, data); err != nil {
		t.Fatal(err)
	}
	m, err := f.server.disk.BackupInventory(key)
	if err != nil {
		t.Fatal(err)
	}
	digest := delivery.ManifestDigest(m)
	plan := delivery.RestorePlan{Overwrite: true, TargetID: r.ID, TargetName: r.Name, OperationID: id.NewOperation().String(), ManifestDigest: digest, ConfirmOverwrite: true}
	_, err = f.RestoreBackup(ctx, r, r.OwnerID, key, plan)
	expectWriteFailure(t, err, 409, "REPOSITORY_ARCHIVED")
	f.store.archived.Store(false)
	f.store.mirror.Store(false)
	f.store.inactive.Store(true)
	_, err = f.VerifyBackup(ctx, r, r.OwnerID, key, digest)
	expectWriteFailure(t, err, 403, "FORBIDDEN")
	f.store.inactive.Store(false)
	if !f.server.enter(r.ID, true) {
		t.Fatal("writer unavailable")
	}
	_, err = f.VerifyBackup(ctx, r, r.OwnerID, key, digest)
	expectWriteFailure(t, err, 503, "UNAVAILABLE")
	err = f.ExportRepository(ctx, r, r.OwnerID, delivery.ExportSelection{Metadata: data}, io.Discard)
	expectWriteFailure(t, err, 503, "UNAVAILABLE")
	f.server.leave(r.ID, true)
	if !f.server.enter(r.ID, false) {
		t.Fatal("reader unavailable")
	}
	_, err = f.RestoreBackup(ctx, r, r.OwnerID, key, plan)
	expectWriteFailure(t, err, 503, "RESTORE_BUSY")
	report, err := f.Diagnostics(ctx)
	if err != nil || report.PendingPushes != 3 || report.ActiveTransfers != 1 {
		t.Fatal(report, err)
	}
	f.server.leave(r.ID, false)
	v, err := f.VerifyBackup(ctx, r, r.OwnerID, key, "changed")
	if err != nil || v.Valid {
		t.Fatal("unbound manifest accepted", err)
	}
	plan.ConfirmOverwrite = false
	_, err = f.RestoreBackup(ctx, r, r.OwnerID, key, plan)
	expectWriteFailure(t, err, 400, "INVALID_GIT_REQUEST")
}

func TestBackupControlRejectsForeignInventory(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	for _, workspace := range []string{r.WorkspaceID, id.NewWorkspace().String()} {
		other := delivery.Repository{ID: id.NewRepository(), WorkspaceID: workspace, State: "provisioning", DefaultBranch: "main", Name: "other"}
		if err := f.server.disk.Prepare(ctx, other); err != nil {
			t.Fatal(err)
		}
		other.State = "ready"
		key := id.NewGitBackup()
		m, _, err := f.server.disk.CreateBackup(ctx, other, key, nil)
		if err != nil {
			t.Fatal(err)
		}
		digest := delivery.ManifestDigest(m)
		_, err = f.VerifyBackup(ctx, r, r.OwnerID, key, digest)
		expectWriteFailure(t, err, 404, "GIT_BACKUP_NOT_FOUND")
		plan := delivery.RestorePlan{Overwrite: true, TargetID: r.ID, TargetName: r.Name, OperationID: id.NewOperation().String(), ManifestDigest: digest, ConfirmOverwrite: true}
		_, err = f.PreviewRestore(ctx, r, r.OwnerID, key, plan)
		expectWriteFailure(t, err, 404, "GIT_BACKUP_NOT_FOUND")
		_, err = f.RestoreBackup(ctx, r, r.OwnerID, key, plan)
		expectWriteFailure(t, err, 404, "GIT_BACKUP_NOT_FOUND")
	}
}
