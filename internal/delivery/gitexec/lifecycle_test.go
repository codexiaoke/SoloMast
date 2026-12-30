package gitexec_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/id"
)

func TestRepositoryTemplates(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "git")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	disk, err := gitexec.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ignore, pattern, license, notice string
		readme                           bool
	}{
		{"go", "*.test", "mit", "Copyright (c) 2026 shop contributors", true},
		{"node", "node_modules/", "apache-2.0", "END OF TERMS AND CONDITIONS", false},
		{"rust", "target/", "gpl-3.0", "END OF TERMS AND CONDITIONS", false},
		{"python", "__pycache__/", "bsd-3-clause", "BSD 3-Clause License", false},
		{"java", "*.class", "", "", false},
		{"generic", ".DS_Store", "", "", false},
		{"", "", "mit", "MIT License", false},
		{"", "", "", "", true},
		{"", "", "", "", false},
	} {
		t.Run(tc.ignore+"-"+tc.license, func(t *testing.T) {
			r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), Name: "shop",
				State: "provisioning", DefaultBranch: "release/v1", Description: "Example project", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
				InitReadme: tc.readme, GitignoreTemplate: tc.ignore, LicenseTemplate: tc.license}
			bare := filepath.Join(root, "repositories", r.ID+".git")
			git := func(args ...string) string {
				t.Helper()
				cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir=" + bare}, args...)...)
				cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("git %v: %s: %v", args, out, err)
				}
				return strings.TrimSpace(string(out))
			}
			if err := disk.Prepare(ctx, r); err != nil {
				t.Fatal(err)
			}
			refs, err := disk.Refs(ctx, r)
			if err != nil || git("symbolic-ref", "HEAD") != "refs/heads/release/v1" {
				t.Fatalf("initial refs: %v, %v", refs, err)
			}
			changed := r
			changed.InitReadme = !r.InitReadme
			if disk.Prepare(ctx, changed) == nil {
				t.Fatal("accepted mismatched provisioning retry")
			}
			if err := disk.Prepare(ctx, r); err != nil {
				t.Fatal(err)
			}
			r.State = "ready"
			if err := disk.SetDefaultBranch(ctx, r, "absent"); !errors.Is(err, gitexec.ErrBranchMissing) {
				t.Fatalf("missing branch: %v", err)
			}
			if r.Templates() == (delivery.Templates{}) {
				stats, err := disk.StorageStats(ctx, r)
				if len(refs) != 0 || err != nil || stats.ObjectCount != 0 || stats.BranchCount != 0 || stats.StorageBytes < 1 {
					t.Fatalf("nonempty bare repository: %v %+v %v", refs, stats, err)
				}
				return
			}
			if len(refs) != 1 || refs[0].OID != git("rev-parse", "HEAD") || git("rev-list", "--count", "HEAD") != "1" {
				t.Fatalf("unexpected history after retry: %v", refs)
			}
			clone := filepath.Join(t.TempDir(), "checkout")
			git("clone", "-q", bare, clone)
			for file, want := range map[string]string{"README.md": "# shop\n\nExample project\n", ".gitignore": tc.pattern, "LICENSE": tc.notice} {
				data, err := os.ReadFile(filepath.Join(clone, file))
				if want == "" || file == "README.md" && !tc.readme {
					if !os.IsNotExist(err) {
						t.Fatalf("unexpected file %s: %v", file, err)
					}
				} else if err != nil || !strings.Contains(string(data), want) {
					t.Fatalf("missing %q in %s: %v", want, file, err)
				}
			}
			git("update-ref", "refs/heads/topic", refs[0].OID)
			git("update-ref", "refs/tags/v1", refs[0].OID)
			if err := disk.SetDefaultBranch(ctx, r, "topic"); err != nil || git("symbolic-ref", "HEAD") != "refs/heads/topic" {
				t.Fatalf("switch HEAD: %v", err)
			}
			if err := disk.SetDefaultBranch(ctx, r, "v1"); !errors.Is(err, gitexec.ErrBranchMissing) {
				t.Fatalf("tag became default branch: %v", err)
			}
			stats, err := disk.StorageStats(ctx, r)
			if err != nil || stats.BranchCount != 2 || stats.TagCount != 1 || stats.StorageBytes < 1 || stats.ObjectCount < 3 {
				t.Fatalf("stats: %+v, %v", stats, err)
			}
			if tc.ignore == "go" {
				git("repack", "-ad")
				packed, err := disk.StorageStats(ctx, r)
				if err != nil || packed.ObjectCount != stats.ObjectCount {
					t.Fatalf("packed object count: %+v, %v", packed, err)
				}
				stats = packed
			}
			if err := os.Symlink(clone, filepath.Join(bare, "external")); err != nil {
				t.Fatal(err)
			}
			after, err := disk.StorageStats(ctx, r)
			if err != nil || stats != after {
				t.Fatalf("symlink followed: %+v, %v", after, err)
			}
		})
	}
	if entries, err := os.ReadDir(filepath.Join(root, "staging")); err != nil || len(entries) != 0 {
		t.Fatalf("staging leaked: %v %v", entries, err)
	}
}
