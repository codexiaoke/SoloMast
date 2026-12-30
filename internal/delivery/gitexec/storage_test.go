package gitexec_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/id"
)

func TestStorageIdentity(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "git")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	disk, err := gitexec.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), DefaultBranch: "main", State: "provisioning"}
	if err = disk.Prepare(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if err = disk.Prepare(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	other := r
	other.WorkspaceID = id.NewWorkspace().String()
	if _, err = disk.Refs(t.Context(), other); err == nil {
		t.Fatal("accepted mismatched workspace")
	}
	r.State = "ready"
	if err = os.Rename(filepath.Join(root, "repositories", r.ID+".git"), filepath.Join(root, "original")); err != nil {
		t.Fatal(err)
	}
	if err = disk.Prepare(t.Context(), r); err == nil {
		t.Fatal("replaced missing registered repository")
	}
	if err = os.Remove(filepath.Join(root, "hooks", "pre-receive")); err != nil {
		t.Fatal(err)
	}
	if _, err = gitexec.Open(t.Context(), root); err == nil {
		t.Fatal("started without a receive hook")
	}
}

func TestPrivateHookSocket(t *testing.T) {
	base, err := os.MkdirTemp("/tmp", "sm-hook-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	long := filepath.Join(base, strings.Repeat("x", 90))
	if err := os.Mkdir(long, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ tmp, want string }{{base, base}, {long, "/tmp"}} {
		t.Setenv("TMPDIR", tc.tmp)
		var dir string
		err := gitexec.WithHooks(t.Context(), nil, func(socket string) error {
			dir = filepath.Dir(socket)
			if filepath.Dir(dir) != tc.want || len(socket) > 96 {
				t.Errorf("unexpected callback socket %q for TMPDIR %q", socket, tc.tmp)
			}
			if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0700 {
				t.Errorf("expected private callback directory, got %v, %v", st, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("callback directory still present: %v", err)
		}
	}
}
