package hostops

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	proto "solomast/internal/platform/deviceproto"
)

func TestHostingScope(t *testing.T) {
	if fullPathAllowed("/var/lib/solomast-postgres/pg_hba.conf", true) {
		t.Fatal("database files must be protected in administrator mode")
	}
	for _, target := range []string{"", "relative", "/../srv", "//etc", "/srv//file", "/srv/./file", "/srv/../etc", "/sys", "/proc/self/environ", "/dev/null", "/run/credentials", "/home/user", "/root", "/etc/solomast/master.key", "/etc/solomast-device/pair", "/var/lib/solomast-device/identity.json", "/var/lib/postgresql"} {
		if fullPathAllowed(target, false) {
			t.Fatalf("unexpected grant for %q", target)
		}
	}
	for _, target := range []string{"/", "/etc", "/var/www", "/srv/solomast", "/srv/home", "/etc/solomast-example"} {
		if !fullPathAllowed(target, false) {
			t.Fatalf("unexpected rejection for %q", target)
		}
	}
}

func TestFullHostFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("needs an ordinary Linux account")
	}
	call := func(in proto.Frame, ok bool) proto.Frame {
		t.Helper()
		var out proto.Frame
		err := HostFiles(in, &out, false)
		if (err == nil) != ok {
			t.Fatalf("%s %s: %v", in.Action, in.Target, err)
		}
		return out
	}
	list := call(proto.Frame{Action: "files", Target: "/"}, true)
	if list.Writable == nil || *list.Writable || len(list.Rows) == 0 {
		t.Fatal("expected read-only host root")
	}
	for _, r := range list.Rows {
		if !fullPathAllowed("/"+r.Name, false) || !r.ReadOnly {
			t.Fatal(r.Name)
		}
	}
	call(proto.Frame{Action: "read", Target: "/etc/solomast-device/pair"}, false)
	dir := t.TempDir()
	if !fullPathAllowed(dir, false) {
		t.Skip("set TMPDIR to a writable non-private directory to test host writes")
	}
	if err := os.Symlink(dir, dir+"/alias"); err != nil {
		t.Fatal(err)
	}
	call(proto.Frame{Action: "files", Target: dir + "/alias"}, false)
	f := filepath.Join(dir, "a")
	call(proto.Frame{Action: "save", Target: f, Content: "abc"}, true)
	v := call(proto.Frame{Action: "read", Target: f}, true).Revision
	call(proto.Frame{Action: "mkdir", Target: dir + "/child"}, true)
	call(proto.Frame{Action: "copy", Target: f, Destination: dir + "/alias/b", Revision: v}, false)
	call(proto.Frame{Action: "move", Target: f, Destination: "relative", Revision: v}, false)
	call(proto.Frame{Action: "move", Target: f, Destination: "/proc/blocked", Revision: v}, false)
	call(proto.Frame{Action: "copy", Target: f, Destination: dir + "/child/a", Revision: v}, true)
	call(proto.Frame{Action: "move", Target: f, Destination: dir + "/child/a", Revision: v}, false)
	call(proto.Frame{Action: "move", Target: f, Destination: dir + "/child/b", Revision: v}, true)
	f = dir + "/child/b"
	if err := os.Chmod(f, 0400); err != nil {
		t.Fatal(err)
	}
	call(proto.Frame{Action: "save", Target: f, Content: "x", Revision: v}, false)
	call(proto.Frame{Action: "remove", Target: f, Revision: v}, false)
	out := call(proto.Frame{Action: "files", Target: dir + "/child"}, true)
	if out.Writable == nil || !*out.Writable || len(out.Rows) != 2 || out.Rows[0].ReadOnly || !out.Rows[1].ReadOnly {
		t.Fatal("incorrect per-entry permissions")
	}
}

func TestAdministratorFiles(t *testing.T) {
	for _, name := range []string{"/root", "/home/test", "/etc/nginx", "/tmp"} {
		if !fullPathAllowed(name, true) {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"/proc/1/environ", "/sys", "/dev", "/run", "/etc/solomast-device/config", "/root/../etc", "relative", "/var/lib/solomast-device/identity.json"} {
		if fullPathAllowed(name, true) {
			t.Fatal(name)
		}
	}
	if os.Geteuid() != 0 {
		if HostFiles(proto.Frame{Target: "/", Action: "files"}, &proto.Frame{}, true) == nil {
			t.Fatal("ordinary account accepted root request")
		}
		return
	}
	dir := t.TempDir()
	target := dir + "/config"
	if err := os.WriteFile(target, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(target, 70, 70); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0751); err != nil {
		t.Fatal(err)
	}
	op := func(in proto.Frame, want bool) proto.Frame {
		t.Helper()
		var out proto.Frame
		if err := HostFiles(in, &out, true); (err == nil) != want {
			t.Fatalf("%s: %v", in.Action, err)
		}
		return out
	}
	list := op(proto.Frame{Action: "files", Target: dir}, true)
	if list.Writable == nil || !*list.Writable {
		t.Fatal("root cannot write to authorized directory")
	}
	v := op(proto.Frame{Action: "read", Target: target}, true).Revision
	op(proto.Frame{Action: "save", Target: target, Content: "new", Revision: v}, true)
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != 70 || st.Gid != 70 || info.Mode().Perm() != 0751 {
		t.Fatal("metadata lost")
	}
	if err := os.Symlink(dir, dir+"/alias"); err != nil {
		t.Fatal(err)
	}
	op(proto.Frame{Action: "read", Target: dir + "/alias/config"}, false)
	op(proto.Frame{Action: "move", Target: dir, Destination: "/proc/test"}, false)
	op(proto.Frame{Action: "remove", Target: "/"}, false)
	op(proto.Frame{Action: "save", Target: target, Content: "stale", Revision: v}, false)
	if err := os.Link(target, dir+"/linked"); err != nil {
		t.Fatal(err)
	}
	v = op(proto.Frame{Action: "read", Target: target}, true).Revision
	op(proto.Frame{Action: "save", Target: target, Content: "bad", Revision: v}, false)
}
