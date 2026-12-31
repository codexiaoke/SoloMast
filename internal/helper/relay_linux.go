package helper

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

const relayUnit = "solomast-mesh-relay.service"
const relaySource = "/opt/solomast/" + relayUnit

func approvesRelay(in proto.Frame, raw string) bool {
	if _, err := id.ParseWorkspace(in.Content); err != nil {
		return false
	}
	if _, err := id.ParseDevice(in.Payload); err != nil {
		return false
	}
	if !in.RootAccess || in.Destination != "install" || len(in.Target) > 29 || !webspec.Hostname(in.Target) || strings.Contains(in.Target, ".") {
		return false
	}
	// Require a single literal assignment for each local grant. Never source the file in a shell.
	expected := map[string]string{"SOLOMAST_MESH_WORKSPACE_ID": in.Content, "SOLOMAST_MESH_DEVICE_ID": in.Payload, "SOLOMAST_MESH_NODE": in.Target}
	matched := 0
	for line := range strings.Lines(raw) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != k || strings.ContainsAny(line, "\\\"'") {
			return false
		}
		if want, found := expected[k]; found {
			if v != want || want == "" {
				return false
			}
			expected[k] = ""
			matched++
		}
	}
	return matched == 3
}

func installRelay(ctx context.Context, in proto.Frame, out *proto.Frame) error {
	dir, err := os.Lstat("/etc/solomast-relay")
	if err != nil || !dir.IsDir() || dir.Mode().Perm()&0022 != 0 {
		return ErrActionNotAllowed
	}
	if st, ok := dir.Sys().(*syscall.Stat_t); !ok || st.Uid != 0 {
		return ErrActionNotAllowed
	}
	f, err := os.OpenFile("/etc/solomast-relay/node.env", os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return ErrActionNotAllowed
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || !trustedFile(st) || st.Mode().Perm()&0077 != 0 || st.Size() > 16384 {
		return ErrActionNotAllowed
	}
	raw, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(raw) > 16384 || !approvesRelay(in, string(raw)) {
		return ErrActionNotAllowed
	}
	for _, path := range []string{relaySource, "/opt/solomast/mesh-relay"} {
		info, err := os.Lstat(path)
		if err != nil || !trustedFile(info) {
			return ErrActionNotAllowed
		}
	}
	// Do not take over an unrelated unit installed by the host administrator.
	dest := "/etc/systemd/system/" + relayUnit
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		if path, err := filepath.EvalSymlinks(dest); err != nil || path != relaySource {
			return ErrActionNotAllowed
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	run := func(args ...string) bool {
		cmd := exec.CommandContext(ctx, "/usr/bin/systemctl", append([]string{"--no-ask-password"}, args...)...) //nolint:gosec // G204: Only fixed unit paths and verbs are passed.
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}
		return cmd.Run() == nil
	}
	if !run("link", "--", relaySource) || !run("start", "--", relayUnit) || !run("enable", "--", relayUnit) || !run("is-enabled", "--quiet", relayUnit) || !run("is-active", "--quiet", relayUnit) {
		return ErrActionNotAllowed
	}
	out.Content = "active"
	return nil
}
