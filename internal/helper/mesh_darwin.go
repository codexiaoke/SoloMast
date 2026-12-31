package helper

import (
	"context"
	"encoding/hex"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"solomast/internal/platform/meshspec"
)

const meshCoreName = "easytier-core"

func privateFile(_ string, info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == 0 && info.Mode().Perm()&0077 == 0
}

// ServeMesh serves a launchd-managed socket for a single locally approved account.
func ServeMesh(ctx context.Context) error {
	base := filepath.Dir(meshspec.TunnelSocket)
	if os.Geteuid() != 0 {
		return ErrActionNotAllowed
	}
	for _, path := range []string{filepath.Dir(base), base, filepath.Join(base, "private"), filepath.Join(base, meshCoreName)} {
		st, err := os.Lstat(path)
		if err != nil || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0022 != 0 {
			return ErrActionNotAllowed
		}
		if stat, ok := st.Sys().(*syscall.Stat_t); !ok || stat.Uid != 0 {
			return ErrActionNotAllowed
		}
		if filepath.Base(path) == "private" && st.Mode().Perm()&0077 != 0 {
			return ErrActionNotAllowed
		}
	}
	raw, err := approvedFile(filepath.Join(base, "private", "account"))
	fields := strings.Fields(string(raw))
	if err != nil || len(fields) != 2 {
		return ErrActionNotAllowed
	}
	uid, err := strconv.ParseUint(fields[0], 10, 32)
	if err != nil || uid == 0 {
		return ErrActionNotAllowed
	}
	if hash, err := hex.DecodeString(fields[1]); err != nil || len(hash) != 20 {
		return ErrActionNotAllowed
	}
	if st, err := os.Lstat(meshspec.TunnelSocket); err == nil && st.Mode()&os.ModeSocket != 0 {
		_ = os.Remove(meshspec.TunnelSocket)
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "unix", meshspec.TunnelSocket)
	if err != nil {
		return err
	}
	if os.Chmod(meshspec.TunnelSocket, 0600) != nil || os.Chown(meshspec.TunnelSocket, int(uid), -1) != nil {
		_ = ln.Close()
		return ErrActionNotAllowed
	}
	s := &meshService{base: base, owner: strings.Join(fields, " ")}
	return s.serve(ctx, ln)
}

func (s *meshService) verifyAgent(ctx context.Context, c net.Conn) bool {
	conn, ok := c.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		return false
	}
	owner, hash, _ := strings.Cut(s.owner, " ")
	pid := 0
	err = raw.Control(func(fd uintptr) {
		peer, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		if err != nil || strconv.FormatUint(uint64(peer.Uid), 10) != owner {
			return
		}
		pid, _ = unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
	})
	if err != nil || pid <= 0 {
		return false
	}
	// Verify the running process against the administrator-pinned CodeDirectory hash, never a path supplied by the client.
	verify, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return exec.CommandContext(verify, "/usr/bin/codesign", "-v", `-R=cdhash H"`+hash+`"`, strconv.Itoa(pid)).Run() == nil //nolint:gosec // G204: Both peer PID and validated hash are local.
}

func (s *meshService) coreCommand(ctx context.Context, dir string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, filepath.Join(s.base, meshCoreName), args...) //nolint:gosec // G204: The launchd service owns the executable and arguments.
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "HOME=" + dir, "TMPDIR=" + dir}
	return cmd
}

// launchd reaps the service process group when the helper exits.
func bindCoreLifetime(_ *os.Process) (func(), error) { return func() {}, nil }
