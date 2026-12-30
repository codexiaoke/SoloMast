package gitexec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"solomast/internal/platform/id"
)

func TestHostDiagnosticsRechecksLiveStorage(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", true)
	ctx := t.Context()
	d, err := f.HostDiagnostics(ctx)
	if err != nil || !d.HooksHealthy || !strings.HasPrefix(d.GitVersion, "git version ") || d.StorageTotalBytes < d.StorageAvailableBytes || d.StorageAvailableBytes == 0 || d.CheckedAt.IsZero() {
		t.Fatal(d, err)
	}
	for _, name := range []string{"hooks/pre-receive", "hooks/reference-transaction", ".solomast-git"} {
		path := filepath.Join(f.root, name)
		data := backupFileText(t, path)
		putBackupFile(t, path, "changed")
		if got, err := f.HostDiagnostics(ctx); err != nil || got.HooksHealthy || got.GitVersion != d.GitVersion {
			t.Fatal(name, got, err)
		}
		if ValidStorageMarker(f.root) != (name != ".solomast-git") {
			t.Fatal(name)
		}
		putBackupFile(t, path, data)
	}
	markerPath := filepath.Join(f.root, ".solomast-git")
	if err := os.Rename(markerPath, markerPath+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(markerPath+".old", markerPath); err != nil {
		t.Fatal(err)
	}
	if ValidStorageMarker(f.root) {
		t.Fatal("accepted a linked mount marker")
	}
}

func TestBackupInventoryRequiresTypedID(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", true)
	for _, key := range []string{"", "../manifest.json", id.NewGitMirror(), "pre-restore-" + id.NewOperation().String()} {
		if _, err := f.BackupInventory(key); err == nil {
			t.Fatalf("accepted key %q", key)
		}
	}
}
