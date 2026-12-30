package gitexec

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"solomast/internal/delivery"
)

// ErrBranchMissing distinguishes a nonexistent branch from a Git process failure.
var ErrBranchMissing = errors.New("requested branch does not exist")

func preparationDigest(r delivery.Repository) []byte {
	choices := fmt.Sprintf("%s\x00%s\x00%t\x00%s\x00%s\x00%s", r.Name, r.DefaultBranch, r.InitReadme, r.GitignoreTemplate, r.LicenseTemplate, r.Description)
	sum := sha256.Sum256([]byte(choices))
	return sum[:]
}

func checkPreparation(dir string, r delivery.Repository) error {
	head, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "HEAD")))
	if err != nil || string(head) != "ref: refs/heads/"+r.DefaultBranch+"\n" {
		return errors.New("initial branch mismatch")
	}
	digest, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "solomast-init")))
	// A pre-migration prepare could only have published an empty bare repository.
	if errors.Is(err, os.ErrNotExist) && r.Templates() == (delivery.Templates{}) && r.Description == "" {
		return nil
	}
	if err != nil || !bytes.Equal(digest, preparationDigest(r)) {
		return errors.New("initialization parameters mismatch")
	}
	return nil
}

func (s *Storage) initialCommit(ctx context.Context, dir string, r delivery.Repository) error {
	index := filepath.Join(dir, "init-index")
	run := func(input string, args ...string) (string, error) {
		// There is no receive-pack session or external writer in unpublished staging.
		cmd := s.command(ctx, append([]string{"--git-dir=" + dir, "-c", "core.hooksPath=/dev/null"}, args...)...)
		name := "SoloMast (" + r.Name + ")"
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index,
			"GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL=git@solomast.invalid",
			"GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL=git@solomast.invalid")
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("initialize %s: %w", args[0], err)
		}
		return strings.TrimSpace(string(out)), nil
	}
	for name, text := range initialFiles(r) {
		oid, err := run(text, "hash-object", "-w", "--stdin")
		if err != nil {
			return err
		}
		if _, err = run("", "update-index", "--add", "--cacheinfo", "100644", oid, name); err != nil {
			return err
		}
	}
	tree, err := run("", "write-tree")
	if err != nil {
		return err
	}
	if err := os.Remove(index); err != nil {
		return err
	}
	commit, err := run("Initial commit\n", "commit-tree", tree)
	if err != nil {
		return err
	}
	_, err = run("", "update-ref", "refs/heads/"+r.DefaultBranch, commit, "")
	return err
}

// SetDefaultBranch validates the exact local ref before switching HEAD under a writer lease.
func (s *Storage) SetDefaultBranch(ctx context.Context, r delivery.Repository, branch string) error {
	if !delivery.ValidBranch(branch) {
		return ErrBranchMissing
	}
	dir, err := s.path(r)
	if err != nil {
		return err
	}
	if err = checkRepository(dir, r); err != nil {
		return err
	}
	if err := s.command(ctx, "--git-dir="+dir, "show-ref", "--verify", "--quiet", "refs/heads/"+branch).Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
			return ErrBranchMissing
		}
		return err
	}
	return s.setHEAD(ctx, dir, branch)
}

// RestoreHEAD rolls back an uncommitted switch, including an unborn original HEAD.
func (s *Storage) RestoreHEAD(ctx context.Context, r delivery.Repository) error {
	dir, err := s.path(r)
	if err != nil {
		return err
	}
	if err := checkRepository(dir, r); err != nil {
		return err
	}
	if !delivery.ValidBranch(r.DefaultBranch) {
		return errors.New("invalid recorded branch")
	}
	return s.setHEAD(ctx, dir, r.DefaultBranch)
}

func (s *Storage) setHEAD(ctx context.Context, dir, branch string) error {
	// This control operation changes only HEAD and cannot invoke the receive-pack callback.
	return s.command(ctx, "--git-dir="+dir, "-c", "core.hooksPath=/dev/null", "symbolic-ref", "HEAD", "refs/heads/"+branch).Run()
}

// StorageStats counts regular file bytes without following symlinks or loading entire directories.
func (s *Storage) StorageStats(ctx context.Context, r delivery.Repository) (delivery.RepositoryStats, error) {
	var stats delivery.RepositoryStats
	refs, err := s.Refs(ctx, r)
	if err != nil {
		return stats, err
	}
	for _, ref := range refs {
		if strings.HasPrefix(ref.Name, "refs/heads/") {
			stats.BranchCount++
		} else {
			stats.TagCount++
		}
	}
	dir, err := s.path(r)
	if err != nil {
		return stats, err
	}
	remaining := 1 << 20
	stats.StorageBytes, err = directoryBytes(ctx, dir, 0, &remaining)
	if err != nil {
		return stats, err
	}
	out, err := s.command(ctx, "--git-dir="+dir, "count-objects", "-v").Output()
	if err != nil {
		return stats, err
	}
	for line := range strings.Lines(string(out)) {
		key, value, _ := strings.Cut(line, ": ")
		if key == "count" || key == "in-pack" {
			n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil {
				return stats, err
			}
			stats.ObjectCount += n
		}
	}
	return stats, nil
}

func directoryBytes(ctx context.Context, path string, depth int, remaining *int) (int64, error) {
	if depth > 256 {
		return 0, errors.New("repository directory depth limit exceeded")
	}
	dir, err := os.Open(filepath.Clean(path))
	if err != nil {
		return 0, err
	}
	defer func() { _ = dir.Close() }()
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		entries, err := dir.ReadDir(128)
		if errors.Is(err, io.EOF) {
			return total, nil
		}
		if err != nil {
			return 0, err
		}
		*remaining -= len(entries)
		if *remaining < 0 {
			return 0, errors.New("repository entry limit exceeded")
		}
		for _, entry := range entries {
			if entry.IsDir() {
				size, err := directoryBytes(ctx, filepath.Join(path, entry.Name()), depth+1, remaining)
				if err != nil {
					return 0, err
				}
				total += size
			} else if entry.Type().IsRegular() {
				info, err := entry.Info()
				if err != nil {
					return 0, err
				}
				total += info.Size()
			}
		}
	}
}
