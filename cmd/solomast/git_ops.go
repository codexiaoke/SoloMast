//go:build linux || darwin

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/id"
)

const gitUsage = "usage: solomast git init|serve|status|doctor|backup-verify <backupId>|hook <name>"

func gitStatus(ctx context.Context) error {
	report, err := gitlocal.New(os.Getenv("SOLOMAST_GIT_SOCKET")).Diagnostics(ctx)
	if err != nil {
		return errors.New("cannot read Git diagnostics from the control socket")
	}
	return json.NewEncoder(os.Stdout).Encode(report)
}

func gitPathMode(path string, dir bool, perm os.FileMode) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	parent, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return false
	}
	defer func() { _ = parent.Close() }()
	info, err := parent.Lstat(filepath.Base(path))
	return err == nil && info.Mode().Perm() == perm && (dir && info.IsDir() || !dir && info.Mode().IsRegular())
}

func gitDoctor(ctx context.Context, root string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	healthy := true
	check := func(label string, pass bool) {
		status := "OK"
		if !pass {
			status = "FAIL"
			healthy = false
		}
		fmt.Printf("[%s] %s\n", status, label)
	}
	git, report, err := gitexec.InspectHost(ctx, root)
	check("Git executable "+git, filepath.IsAbs(git))
	check("absolute storage root with mode 0700", gitPathMode(root, true, 0700))
	check(".solomast-git storage marker", gitexec.ValidStorageMarker(root))
	check("managed hooks (pre-receive, reference-transaction)", report.HooksHealthy)
	check("Git version "+report.GitVersion, report.GitVersion != "")
	check(fmt.Sprintf("storage available %d of %d bytes", report.StorageAvailableBytes, report.StorageTotalBytes), err == nil && report.StorageAvailableBytes > 0)
	if path := os.Getenv("SOLOMAST_GIT_HOST_KEY"); path != "" || os.Getenv("SOLOMAST_GIT_SSH_ADDR") != "" {
		check("SSH host key with mode 0600", gitPathMode(path, false, 0600))
	}
	if socket := os.Getenv("SOLOMAST_GIT_SOCKET"); socket != "" {
		_, e := gitlocal.New(socket).Diagnostics(ctx)
		check("Git control socket", e == nil)
	} else {
		fmt.Println("[SKIP] Git control socket (offline, SOLOMAST_GIT_SOCKET unset)")
	}
	if !healthy {
		return errors.New("git health check failed")
	}
	return nil
}

func gitBackupVerify(ctx context.Context, root, key string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if !id.ValidGitBackup(key) {
		return errors.New("invalid Git backup ID")
	}
	disk, err := gitexec.Open(ctx, root)
	var v delivery.BackupVerification
	if err == nil {
		var m delivery.BackupManifest
		m, err = disk.BackupInventory(key)
		if err == nil {
			v, err = disk.VerifyBackup(ctx, m.BackupID)
		}
	}
	v.BackupID = key
	if err != nil && len(v.Errors) == 0 {
		v.Errors = []string{"Cannot open Git storage or backup inventory."}
	}
	if v.Errors == nil {
		v.Errors = []string{}
	}
	if e := json.NewEncoder(os.Stdout).Encode(v); e != nil {
		return e
	}
	if err != nil || !v.Valid || !v.FsckPassed {
		return errors.New("git backup verification failed")
	}
	return nil
}
