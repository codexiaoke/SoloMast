package hostops

import (
	"os"
	"path/filepath"
	"testing"

	proto "solomast/internal/platform/deviceproto"
)

func TestFileScopeAndRevisions(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "outside")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"/etc/passwd", "..", "../oops", "outside/escape", "dir/../x"} {
		if Files(dir, proto.Frame{Action: "save", Target: name}, &proto.Frame{}) == nil {
			t.Fatal(name)
		}
	}
	for _, tc := range []struct {
		op, path, content, rev string
		ok                     bool
	}{
		{"mkdir", "test", "", "", true}, {"save", "test/a", "old", "", true}, {"save", "test/a", "new", "", false},
		{"read", "test/a", "", "", true}, {"files", "test", "", "", true}, {"save", "test/a", "new", revision([]byte("old")), true},
		{"remove", "test/a", "", revision([]byte("old")), false}, {"remove", "test/a", "", revision([]byte("new")), true}, {"remove", "test", "", "", true},
	} {
		var out proto.Frame
		err := Files(dir, proto.Frame{Action: tc.op, Target: tc.path, Content: tc.content, Revision: tc.rev}, &out)
		if (err == nil) != tc.ok {
			t.Fatalf("%s %s: %v", tc.op, tc.path, err)
		}
		if tc.op == "read" && out.Content != "old" {
			t.Fatal("unexpected file contents")
		}
	}
}

func TestBinaryTransfersAndMoves(t *testing.T) {
	base := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	call := func(op, target, dest, payload, rev string, ok bool) proto.Frame {
		t.Helper()
		var out proto.Frame
		err := Files(base, proto.Frame{Action: op, Target: target, Destination: dest, Payload: payload, Revision: rev}, &out)
		if (err == nil) != ok {
			t.Fatalf("%s %s -> %s: %v", op, target, dest, err)
		}
		return out
	}
	call("upload", "blob", "", "AP8B", "", true)
	call("upload", "blob", "", "QQ==", "", false)
	call("upload", "invalid", "", "###", "", false)
	call("read", "blob", "", "", "", false)
	blob := call("download", "blob", "", "", "", true)
	if blob.Payload != "AP8B" || blob.Revision == "" {
		t.Fatal("binary did not round trip")
	}
	call("mkdir", "d", "", "", "", true)
	call("move", "blob", "d/blob", "", "stale", false)
	for _, dest := range []string{"../x", "link/x", ".", "/etc/x", "d", "blob", ""} {
		call("move", "blob", dest, "", blob.Revision, false)
		call("copy", "blob", dest, "", blob.Revision, false)
	}
	call("copy", "blob", "d/blob", "", blob.Revision, true)
	call("move", "blob", "d/blob", "", blob.Revision, false)
	call("move", "d", "d/sub", "", "", false)
	call("move", "d", "folder", "", "", true)
	call("move", "blob", "renamed", "", blob.Revision, true)
	call("download", "blob", "", "", "", false)
	call("remove", "renamed", "", "", blob.Revision, true)
	if call("download", "folder/blob", "", "", "", true).Payload != blob.Payload {
		t.Fatal("copy mismatch")
	}
}
