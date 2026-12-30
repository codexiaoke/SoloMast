package gitexec

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

const collaboration = `{"pullRequests":[{"number":7,"comments":["ship it"]}],"rules":["review"]}`

func putBackupFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func backupFileText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Reuse the native Git helpers without starting any remote server.
func backupFixture(t *testing.T, format string, empty bool) *remoteFixture {
	t.Helper()
	root := filepath.Join(t.TempDir(), "store")
	if err := Initialize(root); err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), Name: "project", DefaultBranch: "trunk", State: "provisioning"}
	dir := filepath.Join(s.root, "repositories", r.ID+".git")
	f := &remoteFixture{Storage: s, repo: r, source: dir}
	if format == "sha1" {
		if err = s.Prepare(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	} else {
		if err = os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		f.git(t, "", "init", "--bare", "--initial-branch=trunk", "--template=", "--object-format="+format)
		putBackupFile(t, filepath.Join(dir, "solomast-id"), identity(r))
	}
	f.repo.State = "ready"
	if !empty {
		first := f.commit(t, "", map[string]string{"removed": "history", "main": "v1"})
		tip := f.commit(t, first, map[string]string{"main": "v2", "file": "payload", "binary": "\x00\xff"})
		other := f.commit(t, first, map[string]string{"main": "branch"})
		f.git(t, "", "update-ref", "refs/heads/trunk", tip)
		f.git(t, "", "update-ref", "refs/heads/feature/topic", other)
		f.git(t, "", "tag", "base", first)
		f.git(t, "", "tag", "-a", "release", "-m", "release notes")
	}
	return f
}

func newRestoreTarget(f *remoteFixture) delivery.Repository {
	return delivery.Repository{ID: id.NewRepository(), WorkspaceID: f.repo.WorkspaceID, Name: "copy", DefaultBranch: "main"}
}

func addBackupAssets(t *testing.T, f *remoteFixture) {
	t.Helper()
	putBackupFile(t, filepath.Join(f.root, "lfs", f.repo.ID, "objects", "ab", "blob"), "large\x00object")
	putBackupFile(t, filepath.Join(f.root, "attachments", f.repo.ID, "pr", "notes.txt"), "comment")
}

func createTestBackup(t *testing.T, f *remoteFixture, name string) delivery.BackupManifest {
	t.Helper()
	m, v, err := f.CreateBackup(t.Context(), f.repo, name, []byte(collaboration))
	if err != nil || !v.Valid || !v.ChecksumMatches || !v.FsckPassed || v.BackupID != name || v.RefCount != len(m.Refs) {
		t.Fatalf("create backup: %+v, %v", v, err)
	}
	return m
}

func checkStandaloneClone(t *testing.T, f *remoteFixture, source string, m delivery.BackupManifest) {
	t.Helper()
	checkout := filepath.Join(t.TempDir(), "checkout")
	f.git(t, "", "clone", "-q", source, checkout)
	for _, ref := range m.Refs {
		name := strings.Replace(ref.Name, heads, "refs/remotes/origin/", 1)
		if oid := f.git(t, "", "-C", checkout, "rev-parse", name); oid != ref.OID {
			t.Errorf("%s: got %q, want %q", name, oid, ref.OID)
		}
	}
	if head := f.git(t, "", "-C", checkout, "symbolic-ref", "HEAD"); head != heads+m.DefaultBranch {
		t.Fatal(head)
	}
	for file, expected := range map[string]string{"main": "v2", "file": "payload", "binary": "\x00\xff"} {
		if got := backupFileText(t, filepath.Join(checkout, file)); got != expected {
			t.Fatalf("cloned %s: %q", file, got)
		}
	}
	for rev, expected := range map[string]string{"origin/feature/topic:main": "branch", "base:removed": "history", "release:main": "v2"} {
		if got := f.git(t, "", "-C", checkout, "show", rev); got != expected {
			t.Fatalf("cloned %s: %q", rev, got)
		}
	}
}

func TestBackupRestore(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			f := backupFixture(t, format, false)
			addBackupAssets(t, f)
			f.repo.DefaultBranch = "stale"
			m := createTestBackup(t, f, "backup-1")
			refs, err := f.Refs(ctx, f.repo)
			if err != nil || len(refs) != 4 || !cmp.Equal(refs, m.Refs) || m.ObjectFormat != format || m.DefaultBranch != "trunk" ||
				m.Version != backupVersion || m.EmptyRepository || m.RepositoryID != f.repo.ID || m.WorkspaceID != f.repo.WorkspaceID ||
				m.RepositoryName != f.repo.Name || m.CreatedAt.IsZero() || m.MetadataSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(collaboration))) ||
				len(m.LFSObjects) != 1 || len(m.Attachments) != 1 || m.LFSObjects[0].OID != fmt.Sprintf("%x", sha256.Sum256([]byte("large\x00object"))) {
				t.Fatalf("manifest %+v, %v", m, err)
			}
			archive := filepath.Join(f.root, "backups", m.BackupID)
			bundle := backupFileText(t, filepath.Join(archive, bundleFile))
			if int64(len(bundle)) != m.BundleSize || fmt.Sprintf("%x", sha256.Sum256([]byte(bundle))) != m.BundleSHA256 {
				t.Fatal("bad bundle size or checksum")
			}
			if err := filepath.WalkDir(archive, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				st, err := d.Info()
				if err != nil {
					return err
				}
				if d.IsDir() && st.Mode().Perm() != 0700 || !d.IsDir() && st.Mode().Perm() != 0600 {
					t.Errorf("%s: %s", path, st.Mode())
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			v, err := f.VerifyBackup(ctx, m.BackupID)
			if err != nil || !v.Valid || !v.FsckPassed || !v.ChecksumMatches || v.SampledBlobCount != 5 || v.RefCount != 4 {
				t.Fatalf("verification %+v, %v", v, err)
			}
			target := newRestoreTarget(f)
			p, err := f.PreviewRestore(ctx, m.BackupID, target, false)
			if err != nil || p.Overwrite || p.TargetRepositoryID != target.ID || !cmp.Equal(p.AddedRefs, m.Refs) {
				t.Fatalf("preview %+v, %v", p, err)
			}
			if err := f.RestoreBackup(ctx, m.BackupID, id.NewOperation().String(), target, false, RestoreGuard{}); err != nil {
				t.Fatal(err)
			}
			got, err := f.Refs(ctx, target)
			if err != nil || !cmp.Equal(got, m.Refs) {
				t.Fatalf("refs %+v, %v", got, err)
			}
			checkStandaloneClone(t, f, filepath.Join(f.root, "repositories", target.ID+".git"), m)
			if _, err := os.Stat(filepath.Join(f.root, "attachments", target.ID)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("orphan attachments installed")
			}
			for group, file := range map[string]string{"lfs": "objects/ab/blob"} {
				restored := filepath.Join(f.root, group, target.ID, file)
				original := filepath.Join(f.root, group, f.repo.ID, file)
				backup := filepath.Join(archive, group, file)
				want := backupFileText(t, original)
				if backupFileText(t, restored) != want {
					t.Fatal("restored asset differs")
				}
				putBackupFile(t, restored, "changed")
				if backupFileText(t, backup) != want || backupFileText(t, original) != want {
					t.Fatal("shared mutable asset")
				}
			}
			if _, err := f.PreviewRestore(ctx, m.BackupID, target, false); err == nil {
				t.Fatal("preview accepted existing target")
			}
			if err := f.RestoreBackup(ctx, m.BackupID, id.NewOperation().String(), target, false, RestoreGuard{}); err == nil {
				t.Fatal("overwrote target without permission")
			}
		})
	}
}

func TestBackupEmpty(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", true)
	ctx := t.Context()
	m, v, err := f.CreateBackup(ctx, f.repo, "empty", nil)
	if err != nil || !m.EmptyRepository || len(m.Refs) != 0 || v.SampledBlobCount != 0 || !v.FsckPassed || !v.Valid {
		t.Fatalf("empty backup: %+v %+v %v", m, v, err)
	}
	for _, file := range []string{bundleFile, metadataFile} {
		if _, err := os.Lstat(filepath.Join(f.root, "backups", "empty", file)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected file: %s", file)
		}
	}
	target := newRestoreTarget(f)
	if err = f.RestoreBackup(ctx, m.BackupID, id.NewOperation().String(), target, false, RestoreGuard{}); err != nil {
		t.Fatal(err)
	}
	if refs, err := f.Refs(ctx, target); err != nil || len(refs) != 0 {
		t.Fatalf("empty restore: %+v %v", refs, err)
	}
	if head := f.git(t, "", "--git-dir="+filepath.Join(f.root, "repositories", target.ID+".git"), "symbolic-ref", "HEAD"); head != "refs/heads/trunk" {
		t.Fatal(head)
	}
}

func unpackTestExport(t *testing.T, f *remoteFixture, metadata []byte) (delivery.ExportManifest, map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	if err := f.ExportRepository(t.Context(), f.repo, delivery.ExportSelection{Metadata: metadata}, &buf); err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	files := make(map[string]string)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg || !filepath.IsLocal(h.Name) || h.Mode != 0600 {
			t.Fatalf("unsafe tar entry %+v", h)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		files[h.Name] = string(data)
	}
	if _, err = io.Copy(io.Discard, gz); err != nil {
		t.Fatal(err)
	}
	if err = gz.Close(); err != nil {
		t.Fatal(err)
	}
	var m delivery.ExportManifest
	if err = json.Unmarshal([]byte(files["export-manifest.json"]), &m); err != nil {
		t.Fatal(err)
	}
	return m, files
}

func TestExportRepository(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", false)
	addBackupAssets(t, f)
	f.git(t, "", "update-ref", "refs/reviews/private", f.commit(t, "", map[string]string{"hidden": "internal"}))
	m, files := unpackTestExport(t, f, []byte(collaboration))
	refs, err := f.Refs(t.Context(), f.repo)
	if err != nil || len(files) != 3 || m.BundleFile != bundleFile || m.MetadataFile != metadataFile || m.LFSCount != 0 || m.AttachmentCount != 0 ||
		m.DefaultBranch != "trunk" || m.ObjectFormat != "sha1" || !cmp.Equal(m.Refs, refs) || m.RepositoryID != f.repo.ID || m.GeneratedAt.IsZero() ||
		files[metadataFile] != collaboration {
		t.Fatalf("export %+v %v", m, err)
	}
	bundle := filepath.Join(t.TempDir(), bundleFile)
	putBackupFile(t, bundle, files[bundleFile])
	if strings.Contains(f.git(t, "", "bundle", "list-heads", bundle), "refs/reviews") {
		t.Fatal("exported internal refs")
	}
	checkStandaloneClone(t, f, bundle, delivery.BackupManifest{Refs: m.Refs, DefaultBranch: m.DefaultBranch})
}

func TestExportRejectsReplacedBytesBeforeWriting(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "file")
	putBackupFile(t, path, "hidden")
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	err := tarAsset(t.Context(), w, "allowed", path, 6, fmt.Sprintf("%x", sha256.Sum256([]byte("public"))))
	if err == nil || buf.Len() != 0 {
		t.Fatalf("exported unapproved bytes: %d %v", buf.Len(), err)
	}
}

func TestExportRepositoryEmptyAndInterrupted(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", true)
	m, files := unpackTestExport(t, f, nil)
	if len(files) != 2 || files[metadataFile] != "{}" || m.BundleFile != "" || len(m.Refs) != 0 || m.DefaultBranch != "trunk" {
		t.Fatalf("empty export: %+v", m)
	}
	reader, writer := io.Pipe()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.ExportRepository(t.Context(), f.repo, delivery.ExportSelection{}, writer); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("lost downstream error: %v", err)
	}
	if entries, err := os.ReadDir(filepath.Join(f.root, "staging")); err != nil || len(entries) != 0 {
		t.Fatalf("staging not cleaned: %v %v", entries, err)
	}
}

func TestBackupOverwrite(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := backupFixture(t, "sha1", false)
	addBackupAssets(t, f)
	m := createTestBackup(t, f, "stable")
	main := f.git(t, "", "rev-parse", "HEAD")
	newTip := f.commit(t, main, map[string]string{"main": "after backup"})
	f.git(t, "", "update-ref", "refs/heads/trunk", newTip)
	f.git(t, "", "update-ref", "-d", "refs/heads/feature/topic")
	f.git(t, "", "tag", "later", newTip)
	f.git(t, "", "tag", "-f", "release", newTip)
	oldTag := f.git(t, "", "rev-parse", "refs/tags/release")
	attachment := filepath.Join(f.root, "attachments", f.repo.ID, "pr", "notes.txt")
	late := filepath.Join(f.root, "lfs", f.repo.ID, "later")
	putBackupFile(t, attachment, "modified")
	putBackupFile(t, late, "new asset")
	now, err := f.Refs(ctx, f.repo)
	if err != nil {
		t.Fatal(err)
	}
	want := delivery.RestorePreview{
		BackupID: m.BackupID, TargetRepositoryID: f.repo.ID, Overwrite: true,
		AddedRefs: []delivery.Ref{m.Refs[0]},
		UpdatedRefs: []delivery.RefDiff{
			{Name: "refs/heads/trunk", CurrentOID: newTip, BackupOID: main},
			{Name: "refs/tags/release", CurrentOID: oldTag, BackupOID: m.Refs[3].OID},
		},
		RemovedRefs: []delivery.Ref{{Name: "refs/tags/later", OID: newTip}},
	}
	p, err := f.PreviewRestore(ctx, m.BackupID, f.repo, true)
	if diff := cmp.Diff(want, p); err != nil || diff != "" {
		t.Fatalf("preview (-want +got): %s %v", diff, err)
	}
	op := id.NewOperation().String()
	safety := "pre-restore-" + op
	if err := f.RestoreBackup(ctx, m.BackupID, op, f.repo, true, RestoreGuard{}); err != nil {
		t.Fatal(err)
	}
	got, err := f.Refs(ctx, f.repo)
	if diff := cmp.Diff(m.Refs, got); err != nil || diff != "" {
		t.Fatalf("restored refs: %s %v", diff, err)
	}
	if backupFileText(t, attachment) != "modified" || f.git(t, "", "show", "HEAD:main") != "v2" {
		t.Fatal("live data differs from recovery point")
	}
	if _, err = os.Lstat(late); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale LFS object remained")
	}
	if v, err := f.VerifyBackup(ctx, safety); err != nil || !v.Valid {
		t.Fatalf("pre-restore backup: %+v %v", v, err)
	}
	target := newRestoreTarget(f)
	if err = f.RestoreBackup(ctx, safety, id.NewOperation().String(), target, false, RestoreGuard{}); err != nil {
		t.Fatal(err)
	}
	got, err = f.Refs(ctx, target)
	if diff := cmp.Diff(now, got); err != nil || diff != "" {
		t.Fatalf("pre-restore refs: %s %v", diff, err)
	}
	if backupFileText(t, filepath.Join(f.root, "backups", safety, "attachments", "pr", "notes.txt")) != "modified" ||
		backupFileText(t, filepath.Join(f.root, "lfs", target.ID, "later")) != "new asset" {
		t.Fatal("pre-restore snapshot lost assets")
	}
}

func TestBackupPublicationRollback(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	staged := filepath.Join(root, "staged")
	live := filepath.Join(root, "live")
	putBackupFile(t, filepath.Join(staged, "data"), "restored")
	putBackupFile(t, filepath.Join(live, "data"), "current")
	if err := exchangeDirectories(staged, live); err != nil {
		t.Fatal(err)
	}
	if backupFileText(t, filepath.Join(live, "data")) != "restored" {
		t.Fatal("directory exchange did not take effect")
	}
	if err := exchangeDirectories(staged, live); err != nil {
		t.Fatal(err)
	}
	newAsset := filepath.Join(root, "incoming")
	putBackupFile(t, filepath.Join(newAsset, "asset"), "new")
	repo := filepath.Join(root, "repo")
	putBackupFile(t, filepath.Join(repo, "HEAD"), "current repository")
	// A failed final exchange must undo both a replacement and a new installation.
	err := publishRestore([]restoreMove{
		{staged, live, true},
		{newAsset, filepath.Join(root, "asset"), false},
		{filepath.Join(root, "missing"), repo, true},
	})
	if err == nil || backupFileText(t, filepath.Join(live, "data")) != "current" ||
		backupFileText(t, filepath.Join(newAsset, "asset")) != "new" || backupFileText(t, filepath.Join(repo, "HEAD")) != "current repository" {
		t.Fatalf("rollback: %v", err)
	}
}

func TestBackupCorruption(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", false)
	ctx := t.Context()
	addBackupAssets(t, f)
	m := createTestBackup(t, f, "recover")
	base := filepath.Join(f.root, "backups", m.BackupID)
	for _, name := range []string{bundleFile, metadataFile, manifestFile, manifestDigest, "lfs/objects/ab/blob", "attachments/pr/notes.txt"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(base, name)
			text := backupFileText(t, path)
			data := []byte(text)
			data[len(data)/2] ^= 1
			putBackupFile(t, path, string(data))
			defer putBackupFile(t, path, text)
			v, err := f.VerifyBackup(ctx, m.BackupID)
			if err == nil || v.Valid || v.ChecksumMatches || len(v.Errors) == 0 || !strings.Contains(v.Errors[0], "checksum") {
				t.Fatalf("corruption undetected: %+v %v", v, err)
			}
			if _, err := f.PreviewRestore(ctx, m.BackupID, f.repo, true); err == nil {
				t.Fatal("preview accepted corruption")
			}
			if err := f.RestoreBackup(ctx, m.BackupID, id.NewOperation().String(), f.repo, true, RestoreGuard{}); err == nil {
				t.Fatal("restored corrupt backup")
			}
		})
	}
	// A self-consistent digest must not bypass the actual Git restore drill.
	m.Refs[0].OID = strings.Repeat("1", 40)
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	putBackupFile(t, filepath.Join(base, manifestFile), string(data))
	putBackupFile(t, filepath.Join(base, manifestDigest), digest(data))
	v, err := f.VerifyBackup(ctx, m.BackupID)
	if err == nil || v.Valid || !v.ChecksumMatches || !strings.Contains(err.Error(), "refs differ") {
		t.Fatalf("unverified refs: %+v %v", v, err)
	}
}

func TestBackupRejectsUnsafeInputs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := backupFixture(t, "sha1", true)
	for _, name := range []string{"", ".", "..", ".tmp-existing", "../outside", "repo/other", "/abs", "repo\\other", strings.Repeat("a", 129)} {
		if _, _, err := f.CreateBackup(ctx, f.repo, name, nil); err == nil {
			t.Errorf("accepted backup name %q", name)
		}
		if v, err := f.VerifyBackup(ctx, name); err == nil || v.Valid || len(v.Errors) == 0 {
			t.Errorf("verified unsafe name %q", name)
		}
	}
	for _, metadata := range []string{`{"broken"`, `{"nested":[{"accessToken":"x"}]}`, `{"privateKey":"x"}`, `{"data":"-----BEGIN OPENSSH PRIVATE KEY-----"}`, `{"password":"x","password":null}`} {
		if _, _, err := f.CreateBackup(ctx, f.repo, "bad", []byte(metadata)); err == nil {
			t.Fatal("unsafe backup metadata")
		}
		var buf bytes.Buffer
		if err := f.ExportRepository(ctx, f.repo, delivery.ExportSelection{Metadata: []byte(metadata)}, &buf); err == nil || buf.Len() != 0 {
			t.Fatal("exported unsafe metadata")
		}
	}
	m := createTestBackup(t, f, "original")
	if _, _, err := f.CreateBackup(ctx, f.repo, m.BackupID, nil); !errors.Is(err, ErrPathExists) {
		t.Fatalf("backup replaced: %v", err)
	}
	if _, err := f.VerifyBackupDir(ctx, filepath.Join(t.TempDir(), m.BackupID)); err == nil {
		t.Fatal("verified arbitrary directory")
	}
	target := newRestoreTarget(f)
	if err := f.RestoreBackup(ctx, m.BackupID, "../other", target, false, RestoreGuard{}); err == nil {
		t.Fatal("accepted unsafe operation ID")
	}
	target.WorkspaceID = id.NewWorkspace().String()
	if err := f.RestoreBackup(ctx, m.BackupID, id.NewOperation().String(), target, false, RestoreGuard{}); err == nil {
		t.Fatal("accepted foreign workspace")
	}
	if _, _, err := f.CreateBackup(ctx, delivery.Repository{ID: f.repo.ID, WorkspaceID: target.WorkspaceID}, "foreign", nil); err == nil {
		t.Fatal("accepted mismatched repository identity")
	}
}

func TestBackupRejectsLinksAndUndeclaredFiles(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", true)
	ctx := t.Context()
	addBackupAssets(t, f)
	m := createTestBackup(t, f, "point")
	dst := filepath.Join(f.root, "backups", m.BackupID)
	for _, entry := range []string{"injected", "attachments/extra", "lfs/extra"} {
		path := filepath.Join(dst, entry)
		putBackupFile(t, path, "extra")
		if v, err := f.VerifyBackup(ctx, m.BackupID); err == nil || v.Valid {
			t.Errorf("ignored unexpected %s", entry)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{metadataFile, manifestFile, "attachments", "lfs/objects", "lfs/objects/ab/blob"} {
		path := filepath.Join(dst, name)
		outside := filepath.Join(t.TempDir(), "copy")
		if err := os.Rename(path, outside); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, path); err != nil {
			t.Fatal(err)
		}
		if v, err := f.VerifyBackup(ctx, m.BackupID); err == nil || v.Valid {
			t.Errorf("accepted symlink %s", name)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(outside, path); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{filepath.Join(f.root, "attachments", f.repo.ID, "pr", "link"), filepath.Join(f.source, "objects", "link")} {
		if err := os.Symlink(t.TempDir(), path); err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.CreateBackup(ctx, f.repo, "unsafe", nil); err == nil {
			t.Fatal("accepted linked backup source")
		}
		if err := f.ExportRepository(ctx, f.repo, delivery.ExportSelection{}, io.Discard); err == nil && strings.HasPrefix(path, f.source) {
			t.Fatal("accepted linked export source")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"unsafe", ".tmp-unsafe"} {
		if _, err := os.Lstat(filepath.Join(f.root, "backups", name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("left incomplete backup")
		}
	}
}

func TestBackupRejectsFormatMismatch(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := backupFixture(t, "sha256", false)
	m := createTestBackup(t, f, "sha256")
	target := newRestoreTarget(f)
	target.State = "provisioning"
	if err := f.Prepare(ctx, target); err != nil {
		t.Fatal(err)
	}
	p, err := f.PreviewRestore(ctx, m.BackupID, target, true)
	if err != nil || !p.ObjectFormatMismatch {
		t.Fatalf("preview %+v %v", p, err)
	}
	if err := f.RestoreBackup(ctx, m.BackupID, id.NewOperation().String(), target, true, RestoreGuard{}); err == nil {
		t.Fatal("overwrote incompatible repository")
	}
	if refs, err := f.Refs(ctx, target); err != nil || len(refs) != 0 {
		t.Fatalf("target changed %+v %v", refs, err)
	}
}

func TestBackupRefusesOverwriteWithoutSafetyCopy(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := backupFixture(t, "sha1", false)
	m := createTestBackup(t, f, "stable")
	f.git(t, "", "tag", "later")
	addBackupAssets(t, f)
	op := id.NewOperation().String()
	reserved := filepath.Join(f.root, "backups", "pre-restore-"+op, "existing")
	putBackupFile(t, reserved, "occupied")
	if err := f.RestoreBackup(ctx, m.BackupID, op, f.repo, true, RestoreGuard{}); !errors.Is(err, ErrPathExists) {
		t.Fatalf("expected conflict on safety backup, got %v", err)
	}
	if backupFileText(t, reserved) != "occupied" || backupFileText(t, filepath.Join(f.root, "attachments", f.repo.ID, "pr", "notes.txt")) != "comment" ||
		f.git(t, "", "tag", "--list", "later") != "later" {
		t.Fatal("changed live data or previous snapshot")
	}
	if entries, err := os.ReadDir(filepath.Join(f.root, "staging")); err != nil || len(entries) != 0 {
		t.Fatalf("staging not cleaned: %v %v", entries, err)
	}
}

func TestBackupInternalRefs(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", true)
	ctx := t.Context()
	hidden := f.commit(t, "", map[string]string{"hidden": "private"})
	f.git(t, "", "update-ref", "refs/reviews/tip", hidden)
	m := createTestBackup(t, f, "internal")
	if m.EmptyRepository || len(m.Refs) != 0 || m.BundleSize == 0 {
		t.Fatalf("lost internal-only history: %+v", m)
	}
	bundle := filepath.Join(f.root, "backups", m.BackupID, bundleFile)
	if !strings.Contains(f.git(t, "", "bundle", "list-heads", bundle), hidden+" refs/reviews/tip") {
		t.Fatal("missing internal ref in safety bundle")
	}
	target := newRestoreTarget(f)
	if err := f.RestoreBackup(ctx, m.BackupID, id.NewOperation().String(), target, false, RestoreGuard{}); err != nil {
		t.Fatal(err)
	}
	if got := f.git(t, "", "--git-dir="+filepath.Join(f.root, "repositories", target.ID+".git"), "for-each-ref"); got != "" {
		t.Fatalf("published internal refs: %s", got)
	}
}

func TestBackupRejectsBrokenRefs(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", true)
	putBackupFile(t, filepath.Join(f.source, "refs", "heads", "trunk"), "corrupt\n")
	if _, _, err := f.CreateBackup(t.Context(), f.repo, "broken", nil); err == nil {
		t.Fatal("mistook a broken branch for an empty repository")
	}
}

func TestBackupChecksIndependentInventories(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", false)
	ctx := t.Context()
	oid := digest([]byte("abc"))
	commit := f.commit(t, "", map[string]string{"pointer": "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize 3\n"})
	f.git(t, "", "update-ref", heads+"history", f.commit(t, commit, map[string]string{"gone": "deleted"}))
	path := filepath.Join(f.root, "lfs", f.repo.ID, lfsRelative(oid))
	key := id.NewGitAttachment()
	metadata := []byte(fmt.Sprintf(`{"releases":[{"draft":true,"attachments":[{"id":"%s","sizeBytes":3,"sha256":"%s"}]}]}`, key, oid))
	reject := func(name string, data []byte) {
		t.Helper()
		if _, v, err := f.CreateBackup(ctx, f.repo, name, data); err == nil || v.Valid {
			t.Fatalf("%s succeeded", name)
		}
		if _, err := os.Stat(filepath.Join(f.root, "backups", name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("incomplete backup published")
		}
	}
	reject("missing-lfs", nil)
	f.git(t, "", "update-ref", "refs/review/private", commit)
	f.git(t, "", "update-ref", "-d", heads+"history")
	reject("missing-private-lfs", nil)
	putBackupFile(t, path, "bad")
	reject("bad-lfs", nil)
	putBackupFile(t, path, "abc")
	reject("missing-attachment", metadata)
	file := filepath.Join(f.root, "attachments", f.repo.ID, key)
	putBackupFile(t, file, "bad")
	reject("bad-attachment", metadata)
	putBackupFile(t, file, "abc")
	m, _, err := f.CreateBackup(ctx, f.repo, "complete", metadata)
	if err != nil {
		t.Fatal(err)
	}
	// Even a self-consistent sidecar and inventory cannot hide a missing historical object.
	dir := filepath.Join(f.root, "backups", m.BackupID)
	if err = os.RemoveAll(filepath.Join(dir, "lfs")); err != nil {
		t.Fatal(err)
	}
	m.LFSObjects = nil
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	putBackupFile(t, filepath.Join(dir, manifestFile), string(raw))
	putBackupFile(t, filepath.Join(dir, manifestDigest), digest(raw))
	if v, e := f.VerifyBackup(ctx, m.BackupID); e == nil || v.Valid {
		t.Fatal("drill trusted a rewritten inventory")
	}
}

func TestBackupPreservesFailedRollback(t *testing.T) {
	t.Parallel()
	f := backupFixture(t, "sha1", false)
	addBackupAssets(t, f)
	m := createTestBackup(t, f, "rollback")
	op := id.NewOperation().String()
	var stage string
	guard := RestoreGuard{BeforeSwap: func(context.Context) error {
		var j restoreJournal
		if err := json.Unmarshal([]byte(backupFileText(t, filepath.Join(f.root, ".restore-journal", op+".json"))), &j); err != nil {
			return err
		}
		if j.Phase != "staged" {
			t.Fatal(j)
		}
		if got := backupFileText(t, filepath.Join(f.root, "staging", op, "solomast-restore")); got != op {
			t.Fatal("missing operation marker", got)
		}
		if _, e := os.Stat(filepath.Join(f.root, "backups", "pre-restore-"+op, manifestFile)); e != nil {
			t.Fatal("safety point not published before swap", e)
		}
		stage = filepath.Join(f.root, "staging", j.AssetStage, "lfs")
		// A failed final move followed by an invalid reverse exchange must preserve the old tree.
		if err := os.RemoveAll(stage); err != nil {
			return err
		}
		putBackupFile(t, stage, "invalid")
		return os.RemoveAll(filepath.Join(f.root, "staging", op))
	}}
	err := f.RestoreBackup(t.Context(), m.BackupID, op, f.repo, true, guard)
	if !errors.Is(err, ErrRestoreUncertain) || backupFileText(t, filepath.Join(stage, "objects", "ab", "blob")) != "large\x00object" {
		t.Fatal("lost rollback evidence", err)
	}
}

func TestRestoreParentSyncFailureIsUncertain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	stage, link, live := filepath.Join(root, "staging"), filepath.Join(root, "alias"), filepath.Join(root, "live")
	putBackupFile(t, filepath.Join(stage, "repo", "HEAD"), "new")
	putBackupFile(t, filepath.Join(live, "HEAD"), "old")
	// The exchange resolves the intermediate alias, but a no-follow parent sync must reject it.
	if err := os.Symlink(stage, link); err != nil {
		t.Fatal(err)
	}
	err := publishRestore([]restoreMove{{filepath.Join(link, "repo"), live, true}})
	if !errors.Is(err, ErrRestoreUncertain) || backupFileText(t, filepath.Join(live, "HEAD")) != "new" || backupFileText(t, filepath.Join(stage, "repo", "HEAD")) != "old" {
		t.Fatal("post-exchange sync failure treated as a pre-swap rejection", err)
	}
}
