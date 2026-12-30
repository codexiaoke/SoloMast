package gitexec

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

// InspectHost runs the same checks offline, even when a damaged hook would prevent startup.
func InspectHost(ctx context.Context, root string) (string, delivery.HostDiagnostics, error) {
	git, err := exec.LookPath("git")
	if err != nil || !filepath.IsAbs(git) {
		return "", delivery.HostDiagnostics{}, errors.New("git not found")
	}
	if !filepath.IsAbs(root) {
		return git, delivery.HostDiagnostics{}, errors.New("absolute Git storage path required")
	}
	disk := &Storage{root: root, git: git}
	report, err := disk.HostDiagnostics(ctx)
	return git, report, err
}

// HostDiagnostics checks the live mount and managed hooks on every request.
func (s *Storage) HostDiagnostics(ctx context.Context) (delivery.HostDiagnostics, error) {
	report := delivery.HostDiagnostics{CheckedAt: time.Now().UTC(), HooksHealthy: ValidStorageMarker(s.root) && s.checkBackupRoot() == nil}
	version, err := s.command(ctx, "--version").Output()
	if err != nil {
		return report, errors.New("cannot determine Git version")
	}
	report.GitVersion = strings.TrimSpace(string(version))
	var st unix.Statfs_t
	if err = unix.Statfs(s.root, &st); err != nil {
		return report, err
	}
	// Bsize has different signedness on Darwin and Linux. Bound both products
	// before converting file-system counters to the signed wire format.
	if st.Bsize <= 0 || st.Blocks > math.MaxInt64/uint64(st.Bsize) || st.Bavail > st.Blocks {
		return report, errors.New("invalid Git volume size")
	}
	bytesFor := func(blocks uint64) int64 {
		//nolint:gosec // G115: both counts are bounded by MaxInt64/Bsize above.
		return int64(blocks * uint64(st.Bsize))
	}
	report.StorageTotalBytes = bytesFor(st.Blocks)
	report.StorageAvailableBytes = bytesFor(st.Bavail)
	return report, nil
}

// BackupInventory resolves a public recovery point without trusting paths from the caller.
// The kernel names automatic safety copies after the overwrite operation.
func (s *Storage) BackupInventory(key string) (delivery.BackupManifest, error) {
	if !id.ValidGitBackup(key) {
		return delivery.BackupManifest{}, ErrInvalidQuery
	}
	dir, err := s.backupPath(key, false)
	if err != nil {
		// A broken mount or hook prevents every drill, regardless of archive integrity.
		return delivery.BackupManifest{}, delivery.Offline(err)
	}
	if _, err = os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		key = "pre-restore-opr_" + strings.TrimPrefix(key, "bkp_")
		dir = filepath.Join(filepath.Dir(dir), key)
	}
	return loadManifest(dir, key)
}

// ValidStorageMarker rejects links and malformed storage markers before offline checks.
func ValidStorageMarker(root string) bool {
	if !filepath.IsAbs(root) {
		return false
	}
	data, err := readBackupFile(filepath.Join(root, ".solomast-git"), int64(len(marker)))
	return err == nil && string(data) == marker
}
