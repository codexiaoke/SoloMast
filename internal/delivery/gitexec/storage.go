// Package gitexec isolates native Git and owns the on-disk repository layout.
package gitexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

const marker = "solomast-git-v1\n"
const hook = `#!/bin/sh
exec "$SOLOMAST_HOOK_BIN" git hook "$@"
`

// Storage accepts only server-generated repository identifiers.
type Storage struct {
	root, git, executable string
	quarantine            string
}

// Initialize creates a new private root. A missing mount must never be initialized during startup.
func Initialize(root string) error {
	if !filepath.IsAbs(root) {
		return errors.New("absolute Git storage path required")
	}
	if err := os.Mkdir(root, 0700); err != nil {
		return fmt.Errorf("create new Git root: %w", err)
	}
	for _, name := range []string{"repositories", "hooks"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			return err
		}
	}
	for _, name := range []string{"pre-receive", "reference-transaction"} {
		path := filepath.Join(root, "hooks", name)
		if err := os.WriteFile(path, []byte(hook), 0600); err != nil {
			return err
		}
		//nolint:gosec // G302: Git requires the private hook to be executable by the service account.
		if err := os.Chmod(path, 0700); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(root, ".solomast-git"), []byte(marker), 0600)
}

// Open verifies the initialized storage root without changing any repository.
func Open(ctx context.Context, root string) (*Storage, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("absolute Git storage path required")
	}
	dir, err := os.Lstat(root)
	if err != nil || !dir.IsDir() || dir.Mode().Perm()&0077 != 0 {
		return nil, errors.New("private Git root required")
	}
	git, err := exec.LookPath("git")
	if err != nil || !filepath.IsAbs(git) {
		return nil, errors.New("git not found")
	}
	bin, err := os.Executable()
	if err != nil {
		return nil, err
	}
	s := &Storage{root: root, git: git, executable: bin}
	if err = s.check(); err != nil {
		return nil, err
	}
	if err = s.command(ctx, "--version").Run(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Storage) check() error {
	data, err := os.ReadFile(filepath.Join(s.root, ".solomast-git"))
	if err != nil || string(data) != marker {
		return errors.New("git storage marker mismatch")
	}
	for _, name := range []string{"repositories", "hooks"} {
		info, err := os.Lstat(filepath.Join(s.root, name))
		if err != nil || !info.IsDir() {
			return errors.New("git storage directory missing")
		}
	}
	for _, name := range []string{"pre-receive", "reference-transaction"} {
		path := filepath.Join(s.root, "hooks", name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&0100 == 0 {
			return errors.New("git hook unavailable")
		}
		if _, err := exec.LookPath(path); err != nil {
			return errors.New("git hook is not executable")
		}
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil || string(data) != hook {
			return errors.New("git hook mismatch")
		}
	}
	return nil
}

func (s *Storage) command(ctx context.Context, args ...string) *exec.Cmd {
	// No client data is passed as a command, shell expression, option or inherited credential.
	base := []string{
		"-c", "core.hooksPath=" + filepath.Join(s.root, "hooks"),
		"-c", "receive.denyNonFastForwards=true",
		"-c", "receive.denyDeleteCurrent=refuse",
		"-c", "receive.fsckObjects=true",
		"-c", "receive.autogc=false",
		"-c", "receive.maxInputSize=1g",
		"-c", "gc.auto=0",
	}
	//nolint:gosec // G204: the Git executable is resolved at startup and callers pass fixed verbs and validated IDs.
	cmd := exec.CommandContext(ctx, s.git, append(base, args...)...)
	cmd.Dir = s.root
	cmd.Env = []string{
		"PATH=/usr/bin:/bin",
		"LC_ALL=C",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0",
		"SOLOMAST_HOOK_BIN=" + s.executable,
	}
	if s.quarantine != "" {
		cmd.Env = append(cmd.Env, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+s.quarantine)
	}
	cmd.WaitDelay = 3 * time.Second
	return cmd
}

func (s *Storage) path(r delivery.Repository) (string, error) {
	if !id.ValidRepository(r.ID) {
		return "", errors.New("invalid repository ID")
	}
	if err := s.check(); err != nil {
		return "", err
	}
	return filepath.Join(s.root, "repositories", r.ID+".git"), nil
}

func identity(r delivery.Repository) string { return r.WorkspaceID + "\n" + r.ID + "\n" }

func checkRepository(dir string, r delivery.Repository) error {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return errors.New("missing repository")
	}
	b, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "solomast-id")))
	if err != nil || string(b) != identity(r) {
		return errors.New("repository identity mismatch")
	}
	info, err = os.Lstat(filepath.Join(dir, "HEAD"))
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("missing HEAD")
	}
	return nil
}

// Prepare atomically publishes a bare repository under an exclusive writer lease.
func (s *Storage) Prepare(ctx context.Context, r delivery.Repository) error {
	dst, err := s.path(r)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		if err := checkRepository(dst, r); err != nil {
			return err
		}
		if r.State == "provisioning" {
			return checkPreparation(dst, r)
		}
		return nil
	}
	if r.State != "provisioning" || !delivery.ValidBranch(r.DefaultBranch) || !r.Templates().Valid() {
		return errors.New("refusing to replace registered repository")
	}
	staging := filepath.Join(s.root, "staging")
	if err := os.Mkdir(staging, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if info, err := os.Lstat(staging); err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return errors.New("private staging directory required")
	}
	tmp, err := os.MkdirTemp(staging, "create-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	// Initializing the unborn HEAD is local setup and has no receive-pack transaction.
	if err = s.command(ctx, "-c", "core.hooksPath=/dev/null", "init", "--bare", "--template=", "--initial-branch="+r.DefaultBranch, tmp).Run(); err != nil {
		return fmt.Errorf("initialize Git: %w", err)
	}
	if r.Templates() != (delivery.Templates{}) {
		if !delivery.ValidName(r.Name) {
			return errors.New("invalid repository name")
		}
		if err = s.initialCommit(ctx, tmp, r); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(tmp, "solomast-init"), preparationDigest(r), 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(tmp, "solomast-id"), []byte(identity(r)), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// Refs bounds listing output even for repositories with very large ref sets.
func (s *Storage) Refs(ctx context.Context, r delivery.Repository) ([]delivery.Ref, error) {
	path, err := s.path(r)
	if err != nil {
		return nil, err
	}
	if err = checkRepository(path, r); err != nil {
		return nil, err
	}
	cmd := s.command(ctx, "--git-dir="+path, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads/", "refs/tags/")
	rd, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	const maxRefs = 4 << 20
	data, readErr := io.ReadAll(io.LimitReader(rd, maxRefs+1))
	_ = rd.Close()
	err = cmd.Wait()
	if readErr != nil || len(data) > maxRefs {
		return nil, errors.New("read Git refs or output limit exceeded")
	}
	if err != nil {
		return nil, err
	}
	refs := []delivery.Ref{}
	for line := range bytes.Lines(data) {
		oid, name, ok := strings.Cut(strings.TrimSuffix(string(line), "\n"), " ")
		if !ok {
			return nil, errors.New("malformed Git ref")
		}
		refs = append(refs, delivery.Ref{Name: name, OID: oid})
	}
	return refs, nil
}

// Transfer streams the native pack protocol without buffering the pack in Go.
func (s *Storage) Transfer(ctx context.Context, r delivery.Repository, t Transfer) error {
	path, err := s.path(r)
	if err != nil {
		return err
	}
	if err = checkRepository(path, r); err != nil {
		return err
	}
	service := "upload-pack"
	if t.Write {
		service = "receive-pack"
	}
	args := []string{service}
	if t.HTTP {
		args = append(args, "--stateless-rpc")
	}
	if t.Advertise {
		args = append(args, "--advertise-refs")
	}
	cmd := s.command(ctx, append(args, path)...)
	if t.V2 && !t.Write {
		cmd.Env = append(cmd.Env, "GIT_PROTOCOL=version=2")
	}
	if t.Write && !t.Advertise {
		if t.HookSocket == "" {
			return errors.New("push without authorization callback")
		}
		cmd.Env = append(cmd.Env, "SOLOMAST_PUSH_SOCKET="+t.HookSocket)
	}
	cmd.Stdin = t.In
	cmd.Stdout = t.Out
	return cmd.Run()
}

// Transfer carries validated protocol options and authenticated streams.
type Transfer struct {
	In                         io.Reader
	Out                        io.Writer
	HTTP, Advertise, Write, V2 bool
	HookSocket                 string
}
