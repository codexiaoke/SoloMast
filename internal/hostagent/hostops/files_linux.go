package hostops

import (
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	proto "solomast/internal/platform/deviceproto"
)

const readFlags = unix.O_NOFOLLOW | unix.O_NONBLOCK

// Exclude service identities, private mounts and kernel interfaces even if readable by the daemon.
var protectedPaths = []string{
	"/proc", "/sys", "/dev", "/run",
	"/etc/solomast", "/etc/solomast-device", "/opt/solomast", "/var/lib/solomast-device",
	"/var/lib/solomast", "/var/lib/postgresql", "/var/lib/solomast-postgres",
}
var privatePaths = []string{
	"/boot", "/root", "/home", "/tmp", "/var/tmp", "/etc/ssh", "/etc/shadow", "/etc/gshadow", "/etc/ssl/private",
}

func fullPathAllowed(name string, admin bool) bool {
	// Absolute paths distinguish a full-mode request from a stale restricted-mode request.
	if !path.IsAbs(name) || path.Clean(name) != name || len(name) > 1024 || strings.ContainsAny(name, "\\\x00\r\n") {
		return false
	}
	if !admin && protected(name, privatePaths) {
		return false
	}
	return !protected(name, protectedPaths)
}

func protected(name string, paths []string) bool {
	for _, p := range paths {
		if name == p || strings.HasPrefix(name, p+"/") {
			return true
		}
	}
	return false
}

type hostDirectory struct {
	root *os.Root
	fd   int
}

func openHostDirectory(dir string) (*hostDirectory, error) {
	// Pin each component without following links, including on kernels without openat2.
	const flags = unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_PATH
	fd, err := unix.Open("/", flags, 0)
	if err != nil {
		return nil, err
	}
	for part := range strings.SplitSeq(dir, "/") {
		if part == "" {
			continue
		}
		next, err := unix.Openat(fd, part, flags, 0)
		_ = unix.Close(fd)
		if err != nil {
			return nil, err
		}
		fd = next
	}
	r, err := os.OpenRoot("/proc/self/fd/" + strconv.Itoa(fd))
	if err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	return &hostDirectory{root: r, fd: fd}, nil
}

func (d *hostDirectory) close() {
	_ = d.root.Close()
	_ = unix.Close(d.fd)
}

func (d *hostDirectory) access(name string, mode uint32) bool {
	return unix.Faccessat(d.fd, name, mode, unix.AT_SYMLINK_NOFOLLOW) == nil
}

func (d *hostDirectory) list(name string, out *proto.Frame, admin bool) error {
	if err := filesAt(d.root, d.root, proto.Frame{Action: "files"}, out); err != nil {
		return err
	}
	writable := d.access(".", unix.W_OK|unix.X_OK)
	out.Writable = &writable
	out.Rows = slices.DeleteFunc(out.Rows, func(row proto.Row) bool {
		return !fullPathAllowed(path.Join(name, row.Name), admin)
	})
	for i := range out.Rows {
		r := &out.Rows[i]
		mask := uint32(unix.R_OK)
		if r.Value == "dir" {
			mask |= unix.X_OK
		}
		r.Allowed = r.Allowed && d.access(r.Name, mask)
		r.ReadOnly = !writable || !d.access(r.Name, unix.W_OK)
	}
	return nil
}

// HostFiles accepts absolute paths only from an executor running under the expected identity.
func HostFiles(in proto.Frame, out *proto.Frame, admin bool) error {
	if (os.Geteuid() == 0) != admin || !fullPathAllowed(in.Target, admin) {
		return errDenied
	}
	dir := path.Dir(in.Target)
	if in.Action == "files" {
		dir = in.Target
	} else if in.Target == "/" {
		return errDenied
	}
	from, err := openHostDirectory(dir)
	if err != nil {
		return err
	}
	defer from.close()
	if in.Action == "files" {
		return from.list(dir, out, admin)
	}
	name := path.Base(in.Target)
	switch in.Action {
	case "remove", "move":
		if admin {
			// Moving a parent would expose a hidden identity directory under a different name.
			for _, hidden := range protectedPaths {
				if strings.HasPrefix(hidden, in.Target+"/") {
					return errDenied
				}
			}
		}
		fallthrough
	case "save":
		// An atomic rename only checks parent permissions. Do not replace a read-only file.
		if (in.Action != "save" || in.Revision != "") && !from.access(name, unix.W_OK) {
			return errDenied
		}
	}
	to := from
	if in.Action == "move" || in.Action == "copy" {
		dest := in.Destination
		if !fullPathAllowed(dest, admin) || dest == "/" || dest == in.Target || strings.HasPrefix(dest, in.Target+"/") {
			return errDenied
		}
		if parent := path.Dir(dest); parent != dir {
			to, err = openHostDirectory(parent)
			if err != nil {
				return err
			}
			defer to.close()
		}
		in.Destination = path.Base(dest)
	}
	in.Target = name
	return filesAt(from.root, to.root, in, out)
}

// Anchor both directories under the grant and never replace a concurrent upload.
func moveExclusive(root, destination *os.Root, name, dest string) error {
	from, err := root.Open(path.Dir(name))
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	to, err := destination.Open(path.Dir(dest))
	if err != nil {
		return err
	}
	defer func() { _ = to.Close() }()
	return unix.Renameat2(int(from.Fd()), path.Base(name), int(to.Fd()), path.Base(dest), unix.RENAME_NOREPLACE)
}

func preserveMetadata(file *os.File, info os.FileInfo) error {
	// Replacing a system file with root:root 0640 would break service access.
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return errDenied
	}
	if os.Geteuid() == 0 {
		if err := file.Chown(int(stat.Uid), int(stat.Gid)); err != nil {
			return err
		}
	}
	return file.Chmod(info.Mode().Perm())
}
