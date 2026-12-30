package gitexec

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

// RestoreGuard supplies the live registration snapshot and the last authorization check.
type RestoreGuard struct {
	ManifestDigest string
	Metadata       json.RawMessage
	BeforeSwap     func(context.Context) error
}

// ErrRestoreUncertain prevents cleanup or a new publication when the disk outcome is ambiguous.
var ErrRestoreUncertain = errors.New("restore outcome requires reconciliation")

type restoreJournal struct {
	OperationID    string `json:"operationId"`
	WorkspaceID    string `json:"workspaceId"`
	RepositoryID   string `json:"repositoryId"`
	BackupID       string `json:"backupId"`
	ManifestDigest string `json:"manifestDigest"`
	AssetStage     string `json:"assetStage"`
	Phase          string `json:"phase"`
}

// Sync children before their directory entries, including empty directories.
func syncTree(ctx context.Context, dir string) error {
	return walkTree(ctx, dir, 1<<20, func(rel string) error {
		f, err := openRegular(filepath.Join(dir, rel))
		if err != nil {
			return err
		}
		return errors.Join(f.Sync(), f.Close())
	}, (*os.File).Sync)
}

func syncDir(dir string) error {
	f, err := openBackupDir(dir)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func (j restoreJournal) save(root, phase string) error {
	dir := filepath.Join(root, ".restore-journal")
	if err := ensureDir(dir); err != nil {
		return err
	}
	file := filepath.Join(dir, j.OperationID+".json")
	if phase == "staged" {
		if err := requireAbsent(file); err != nil {
			return err
		}
	}
	j.Phase = phase
	tmp, err := os.CreateTemp(dir, ".journal-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	err = json.NewEncoder(tmp).Encode(j)
	if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), file); err != nil {
		return err
	}
	if err = syncDir(dir); err != nil {
		return err
	}
	if phase == "staged" {
		// The journal, backup and LFS roots may all have been created during this operation.
		return syncDir(root)
	}
	return nil
}

// ReconcileRestore verifies the existing publication without performing another directory exchange.
func (s *Storage) ReconcileRestore(ctx context.Context, op string, r delivery.Repository, m delivery.BackupManifest) error {
	if _, err := id.ParseOperation(op); err != nil || r.RestoreOperationID != op {
		return ErrRestoreUncertain
	}
	dir := filepath.Join(s.root, ".restore-journal")
	if err := checkDir(dir, true); err != nil {
		return ErrRestoreUncertain
	}
	data, err := readBackupFile(filepath.Join(dir, op+".json"), 4096)
	var j restoreJournal
	if err != nil || json.Unmarshal(data, &j) != nil || j.OperationID != op || j.WorkspaceID != r.WorkspaceID || j.RepositoryID != r.ID || j.BackupID != m.BackupID || j.ManifestDigest != delivery.ManifestDigest(m) {
		return ErrRestoreUncertain
	}
	if j.Phase != "swapped" && j.Phase != "verified" && j.Phase != "swapping" {
		return ErrRestoreUncertain
	}
	return s.verifyPublication(ctx, r, m, j)
}

func (s *Storage) verifyPublication(ctx context.Context, r delivery.Repository, m delivery.BackupManifest, j restoreJournal) error {
	// The repository is moved last. Its operation marker distinguishes a completed exchange
	// from an interrupted asset swap even when the old and new branch tips are identical.
	dir, err := s.path(r)
	if err != nil {
		return err
	}
	marker, err := readBackupFile(filepath.Join(dir, "solomast-restore"), 128)
	if err != nil || string(marker) != j.OperationID {
		return ErrRestoreUncertain
	}
	live, err := s.liveSnapshot(ctx, r)
	if err != nil || live.DefaultBranch != m.DefaultBranch || live.ObjectFormat != m.ObjectFormat || !slices.Equal(live.Refs, m.Refs) {
		return ErrRestoreUncertain
	}
	files, err := assets(ctx, filepath.Join(s.root, "lfs", r.ID), "", true)
	if err != nil || !slices.Equal(files, m.LFSObjects) {
		return ErrRestoreUncertain
	}
	// A previous attempt may have crashed after exchange but before syncing the live parents.
	if j.Phase == "swapping" {
		if err = syncDir(filepath.Dir(dir)); err != nil {
			return err
		}
		if err = syncDir(filepath.Join(s.root, "lfs")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return j.save(s.root, "verified")
}
