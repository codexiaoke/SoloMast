package gitexec_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/id"
)

func TestReleaseAttachmentIntegrity(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r, key := t.Context(), f.repo, id.NewGitAttachment()
	dir := filepath.Join(filepath.Dir(filepath.Dir(f.dir)), "attachments", r.ID)
	path := filepath.Join(dir, key)
	want := delivery.AttachmentDigest{SizeBytes: 4, SHA256: lfsDigest("data")}
	for _, in := range []struct {
		key  string
		size int64
		src  io.Reader
	}{
		{key, 3, strings.NewReader("data")}, {key, 5, strings.NewReader("data")}, {key, 4, strings.NewReader("oops")},
		{key, 4, iotest.ErrReader(io.ErrUnexpectedEOF)}, {key, delivery.MaxAttachmentSize + 1, strings.NewReader("")}, {"../escape", 4, strings.NewReader("data")},
	} {
		d := want
		d.SizeBytes = in.size
		if _, err := f.PutAttachment(ctx, r, in.key, d, in.src); err == nil {
			t.Fatal("invalid upload admitted")
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 0 {
			t.Fatalf("partial file: %v %v", files, err)
		}
	}
	if got, err := f.PutAttachment(ctx, r, key, want, strings.NewReader("data")); err != nil || got != want {
		t.Fatal(got, err)
	}
	for name, mode := range map[string]os.FileMode{path: 0600, dir: 0700} {
		if st, err := os.Lstat(name); err != nil || st.Mode().Perm() != mode {
			t.Fatal(st, err)
		}
	}
	if _, err := f.PutAttachment(ctx, r, key, want, strings.NewReader("data")); !errors.Is(err, gitexec.ErrPathExists) {
		t.Fatal(err)
	}
	idForLink := id.NewGitAttachment()
	if err := os.Symlink(path, filepath.Join(dir, idForLink)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.OpenAttachment(r, idForLink); err == nil {
		t.Fatal("followed attachment symlink")
	}
	if err := f.DeleteAttachment(r, idForLink); err == nil {
		t.Fatal("accepted link deletion")
	}
	if err := f.DeleteAttachment(r, key); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dir+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir+"-old", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := f.PutAttachment(ctx, r, key, want, strings.NewReader("data")); err == nil {
		t.Fatal("followed repository symlink")
	}
}
