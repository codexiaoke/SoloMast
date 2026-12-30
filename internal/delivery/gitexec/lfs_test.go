package gitexec_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

func lfsDigest(content string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
}

func lfsBase(f *browseFixture) string {
	return filepath.Join(filepath.Dir(filepath.Dir(f.dir)), "lfs", f.repo.ID)
}

func lfsPath(f *browseFixture, oid string) string {
	return filepath.Join(lfsBase(f), oid[:2], oid[2:4], oid)
}

func putLFS(t *testing.T, f *browseFixture, content string) string {
	t.Helper()
	oid := lfsDigest(content)
	expectError(t, f.PutLFSObject(t.Context(), f.repo, oid, int64(len(content)), strings.NewReader(content), 0, nil), nil)
	return oid
}

func assertNoTemp(t *testing.T, f *browseFixture) {
	t.Helper()
	items, err := os.ReadDir(filepath.Join(lfsBase(f), ".tmp"))
	if !errors.Is(err, os.ErrNotExist) && (err != nil || len(items) != 0) {
		t.Fatalf("unexpected temporary files: %v, %v", items, err)
	}
}

type lfsProbe func([]byte) (int, error)

func (p lfsProbe) Read(buf []byte) (int, error) { return p(buf) }

func TestLFSAtomicStreaming(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	const total = 4 << 20
	chunk := strings.Repeat("a", 32<<10)
	digest := sha256.New()
	for range total / len(chunk) {
		_, _ = io.WriteString(digest, chunk)
	}
	oid := fmt.Sprintf("%x", digest.Sum(nil))
	sent := 0
	body := lfsProbe(func(buf []byte) (int, error) {
		if sent == total {
			return 0, io.EOF
		}
		if sent == total/2 {
			if found, _, err := f.HasLFSObject(t.Context(), r, oid); err != nil || found {
				t.Fatalf("partial upload visible: %v %v", found, err)
			}
			items, err := os.ReadDir(filepath.Join(lfsBase(f), ".tmp"))
			if err != nil || len(items) != 1 {
				t.Fatalf("missing staging file: %v %v", items, err)
			}
			if info, err := items[0].Info(); err != nil || info.Size() != int64(sent) || info.Mode().Perm() != 0600 {
				t.Fatalf("upload was not streamed: %v %v", info, err)
			}
		}
		n := copy(buf, chunk)
		sent += n
		return n, nil
	})
	expectError(t, f.PutLFSObject(ctx, r, oid, total, body, total, nil), nil)
	assertNoTemp(t, f)
	if found, size, err := f.HasLFSObject(t.Context(), r, oid); err != nil || !found || size != total {
		t.Fatalf("stored object: %v %d %v", found, size, err)
	}
	path := lfsPath(f, oid)
	for dir := filepath.Dir(path); dir != filepath.Dir(filepath.Dir(lfsBase(f))); dir = filepath.Dir(dir) {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
			t.Fatalf("unsafe LFS directory: %v %v", info, err)
		}
	}
	file, size, err := f.OpenLFSObject(ctx, r, oid)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := file.WriteString("bad"); err == nil {
		t.Fatal("writable object handle")
	}
	digest.Reset()
	if n, err := io.Copy(digest, file); n != total || size != total || err != nil || fmt.Sprintf("%x", digest.Sum(nil)) != oid {
		t.Fatalf("corrupt read: %d %d %v", n, size, err)
	}
	expectError(t, f.PutLFSObject(ctx, r, oid, total, io.LimitReader(file, 0), 0, nil), delivery.ErrLFSSizeMismatch)
	putLFS(t, f, "duplicate")
	putLFS(t, f, "duplicate")
	empty := putLFS(t, f, "")
	if found, size, err := f.HasLFSObject(t.Context(), r, empty); err != nil || !found || size != 0 {
		t.Fatalf("zero length object: %v %d %v", found, size, err)
	}
	assertNoTemp(t, f)
}

func TestLFSRejectedUploads(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	oid := lfsDigest("abc")
	overlong := strings.NewReader("abcdefghi")
	interrupted := errors.New("body interrupted")
	for _, tc := range []struct {
		oid       string
		size, max int64
		body      io.Reader
		want      error
	}{
		{oid, 3, 0, strings.NewReader("ab"), delivery.ErrLFSSizeMismatch},
		{oid, 3, 3, overlong, delivery.ErrLFSSizeMismatch},
		{oid, 3, 0, strings.NewReader("xyz"), delivery.ErrLFSDigestMismatch},
		{oid, 3, 0, iotest.ErrReader(interrupted), interrupted},
		{oid, -1, 0, nil, delivery.ErrLFSSizeMismatch},
		{oid, 3, 2, nil, delivery.ErrLFSObjectTooLarge},
		{oid, (2 << 30) + 1, 0, nil, delivery.ErrLFSObjectTooLarge},
		{strings.ToUpper(oid), 3, 0, nil, delivery.ErrLFSInvalidOID},
		{oid[:63], 3, 0, nil, delivery.ErrLFSInvalidOID},
		{"../" + oid, 3, 0, nil, delivery.ErrLFSInvalidOID},
	} {
		expectError(t, f.PutLFSObject(ctx, r, tc.oid, tc.size, tc.body, tc.max, nil), tc.want)
		assertNoTemp(t, f)
		if found, _, err := f.HasLFSObject(t.Context(), r, oid); err != nil || found {
			t.Fatalf("rejected upload visible: %v %v", found, err)
		}
	}
	if overlong.Len() != 5 {
		t.Fatal("oversize body was drained")
	}
	cancelled, cancel := context.WithCancel(ctx)
	body := lfsProbe(func(p []byte) (int, error) {
		cancel()
		return copy(p, "abc"), nil
	})
	expectError(t, f.PutLFSObject(cancelled, r, oid, 3, body, 0, nil), context.Canceled)
	assertNoTemp(t, f)
	_, _, err := f.OpenLFSObject(ctx, r, oid)
	expectError(t, err, delivery.ErrLFSObjectNotFound)
}

func TestLFSIsolation(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	oid := putLFS(t, f, "abc")
	for _, other := range []delivery.Repository{{ID: "../" + r.ID}, {ID: r.ID, WorkspaceID: id.NewWorkspace().String()}} {
		if _, _, err := f.HasLFSObject(t.Context(), other, oid); err == nil {
			t.Fatal("accepted mismatched repository")
		}
		if _, err := f.GCLFSObjects(ctx, other, 0, nil); err == nil {
			t.Fatal("collected mismatched repository")
		}
	}
	path := lfsPath(f, oid)
	outside := filepath.Join(t.TempDir(), "outside")
	expectError(t, os.Rename(filepath.Dir(path), outside), nil)
	expectError(t, os.Symlink(outside, filepath.Dir(path)), nil)
	if _, _, err := f.OpenLFSObject(ctx, r, oid); err == nil {
		t.Fatal("followed shard link")
	}
	if err := f.PutLFSObject(ctx, r, oid, 3, strings.NewReader("abc"), 0, nil); err == nil {
		t.Fatal("published through shard link")
	}
	result, err := f.GCLFSObjects(ctx, r, time.Hour, nil)
	if err != nil || result.ScannedObjects != 0 {
		t.Fatalf("GC traversed shard link: %+v %v", result, err)
	}
	_, err = os.Stat(filepath.Join(outside, oid))
	expectError(t, err, nil)
	assertNoTemp(t, f)
}

func TestLFSHistoryAndGC(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	visible, hidden, extra := lfsDigest("visible"), lfsDigest("private"), lfsDigest("extra")
	pointer := func(oid string) string {
		return "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize 7\n"
	}
	putLFS(t, f, "visible")
	first := f.edit(t, "main", "", createFile("file.bin", pointer(visible)))
	expectError(t, os.Remove(lfsPath(f, visible)), nil)
	tip := f.edit(t, "main", first, updateFile("file.bin", "no pointer at tip"))
	missing, err := f.MissingLFSObjects(ctx, r, visible, extra, extra)
	expectError(t, err, nil)
	want := []delivery.LFSPointerRef{{OID: visible, Size: 7, CommitOID: first, Path: "file.bin"}, {OID: extra}}
	if diff := cmp.Diff(want, missing); diff != "" {
		t.Fatal(diff)
	}
	_, err = f.MissingLFSObjects(ctx, r, "bad")
	expectError(t, err, delivery.ErrLFSInvalidOID)
	putLFS(t, f, "visible")
	if missing, err := f.MissingLFSObjects(ctx, r); err != nil || len(missing) > 0 {
		t.Fatalf("history still incomplete: %v %v", missing, err)
	}
	f.branch(t, "private", tip)
	putLFS(t, f, "private")
	review := f.edit(t, "private", tip, createFile("review.bin", pointer(hidden)))
	f.git(t, "update-ref", "refs/reviews/private", review)
	f.git(t, "update-ref", "-d", "refs/heads/private")
	refs, err := f.ReferencedLFSOIDs(ctx, r)
	expectError(t, err, nil)
	if diff := cmp.Diff(map[string]bool{visible: true}, refs); diff != "" {
		t.Fatal(diff)
	}
	pinned := putLFS(t, f, "backup")
	orphan := putLFS(t, f, "orphan")
	fresh := putLFS(t, f, "fresh")
	old := time.Now().Add(-2 * time.Hour)
	for _, oid := range []string{visible, hidden, pinned, orphan} {
		expectError(t, os.Chtimes(lfsPath(f, oid), old, old), nil)
	}
	keep := map[string]bool{pinned: true}
	got, err := f.GCLFSObjects(ctx, r, time.Hour, keep)
	expectError(t, err, nil)
	if diff := cmp.Diff(delivery.LFSGCResult{ScannedObjects: 5, RetainedObjects: 4, DeletedObjects: 1, ReclaimedBytes: 6}, got); diff != "" {
		t.Fatal(diff)
	}
	for _, oid := range []string{visible, hidden, pinned, orphan, fresh} {
		if found, _, err := f.HasLFSObject(t.Context(), r, oid); err != nil || found != (oid != orphan) {
			t.Fatalf("unexpected GC state for %s: %v %v", oid, found, err)
		}
	}
	f.git(t, "tag", "release", review)
	refs, err = f.ReferencedLFSOIDs(ctx, r)
	if err != nil || !refs[hidden] {
		t.Fatalf("ignored tag history: %v %v", refs, err)
	}
}

func TestLFSGCScanFailure(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	oid := putLFS(t, f, "must survive")
	old := time.Now().Add(-24 * time.Hour)
	expectError(t, os.Chtimes(lfsPath(f, oid), old, old), nil)
	for _, grace := range []time.Duration{-time.Minute, 0, time.Hour} {
		if grace > 0 {
			// A missing Git commit makes reachability unknown, even for an old object.
			broken := filepath.Join(f.dir, "refs", "heads", "broken")
			expectError(t, os.WriteFile(broken, []byte(strings.Repeat("a", 40)+"\n"), 0600), nil)
		}
		result, err := f.GCLFSObjects(t.Context(), f.repo, grace, nil)
		if err == nil || result.DeletedObjects != 0 {
			t.Fatalf("GC succeeded without a valid retention set: %+v %v", result, err)
		}
		if found, _, err := f.HasLFSObject(t.Context(), f.repo, oid); err != nil || !found {
			t.Fatalf("GC lost object: %v %v", found, err)
		}
	}
}

func TestWebCommitAndPushVerifyLFSContent(t *testing.T) {
	t.Parallel()
	ctx, f := t.Context(), newWriteFixture(t)
	base := f.edit(t, "main", "", createFile("root", "first"))
	oid := lfsDigest("abc")
	op := createFile("asset", "version https://git-lfs.github.com/spec/v1\noid sha256:"+oid+"\nsize 3\n")
	for _, damage := range []bool{false, true} {
		if damage {
			putLFS(t, f, "abc")
			expectError(t, os.WriteFile(lfsPath(f, oid), []byte("xyz"), 0600), nil)
		}
		_, err := f.ApplyWebCommit(ctx, f.repo, webRequest("main", base, op))
		expectError(t, err, delivery.ErrLFSObjectNotFound)
		f.expectTip(t, "main", base)
	}
	putLFS(t, f, "abc")
	head := f.edit(t, "main", base, op)
	f.git(t, "update-ref", "refs/heads/main", base, head)
	expectError(t, os.WriteFile(lfsPath(f, oid), []byte("xyz"), 0600), nil)
	err := f.CheckPushLFS(ctx, f.repo, []delivery.Change{{Ref: "refs/heads/main", Old: base, New: head}}, "")
	expectError(t, err, delivery.ErrLFSObjectNotFound)
}
