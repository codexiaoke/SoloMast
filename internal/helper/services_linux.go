package helper

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"solomast/internal/hostagent/hostops"
	proto "solomast/internal/platform/deviceproto"
)

func serviceAllowed(action, unit, allowlist string, admin bool) bool {
	if action != "start" && action != "stop" && action != "restart" || !hostops.ServiceName(unit) {
		return false
	}
	return admin || slices.Contains(strings.Fields(allowlist), unit)
}

// Check the installed executable as well as the dedicated peer account.
// A process that only has filesystem access to the socket must never be trusted.
func devicePeer() bool {
	cred, err := unix.GetsockoptUcred(0, unix.SOL_SOCKET, unix.SO_PEERCRED)
	if err != nil || cred.Pid <= 0 || os.Geteuid() != 0 {
		return false
	}
	account, err := user.Lookup("solomast-device")
	if err != nil || strconv.FormatUint(uint64(cred.Uid), 10) != account.Uid {
		return false
	}
	installed, err := os.Stat("/opt/solomast/device")
	if err != nil || !trustedFile(installed) {
		return false
	}
	exe, err := os.Stat("/proc/" + strconv.Itoa(int(cred.Pid)) + "/exe")
	return err == nil && os.SameFile(installed, exe)
}

func trustedFile(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == 0 && info.Mode().IsRegular() && info.Mode().Perm()&0022 == 0
}

func localGrant(raw string, admin, terminal bool) bool {
	settings := map[string]string{}
	for line := range strings.Lines(raw) {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		if _, duplicate := settings[k]; duplicate {
			return false
		}
		settings[k] = v
	}
	if terminal && (!admin || settings["SOLOMAST_TERMINAL"] != "1") {
		return false
	}
	if !admin {
		return settings["SOLOMAST_ROOT"] == ""
	}
	return settings["SOLOMAST_HOSTING"] == "full" && settings["SOLOMAST_ROOT"] == "1"
}

func authorized(admin, terminal, apps bool) bool {
	if _, err := os.Lstat("/etc/solomast-device/paused"); !os.IsNotExist(err) {
		return false
	}
	f, err := os.OpenFile("/etc/solomast-device/config", os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !trustedFile(info) || info.Size() > 8192 {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(f, 8193))
	if apps && (!admin || !slices.Contains(strings.Split(string(raw), "\n"), "SOLOMAST_APPS=1")) {
		return false
	}
	return err == nil && len(raw) <= 8192 && localGrant(string(raw), admin, terminal)
}

// ServeConsole admits a root PTY only on the independently enabled terminal socket.
func ServeConsole() error {
	if !devicePeer() || !authorized(true, true, false) {
		return ErrActionNotAllowed
	}
	return hostops.Console(true)
}

// ServeService checks local grants after receiving one bounded operation. The
// execution mode is fixed by the installed unit and cannot be selected by a frame.
func ServeService(ctx context.Context, admin bool) error {
	if !devicePeer() {
		return ErrActionNotAllowed
	}
	var in proto.Frame
	if json.NewDecoder(io.LimitReader(os.Stdin, 2<<20)).Decode(&in) != nil ||
		in.RootAccess != admin || !authorized(admin, false, in.Action == "application" || in.Action == "hosting" || in.Action == "drift" || in.Action == "relay") {
		return ErrActionNotAllowed
	}
	return replyToDevice(ctx, os.Stdout, in, admin)
}

func replyToDevice(ctx context.Context, w io.Writer, in proto.Frame, admin bool) error {
	out := proto.Frame{Kind: "result", ID: in.ID}
	// A declined operation must not leave a failed systemd instance or partial file data.
	if err := execute(ctx, in, &out, admin); err != nil {
		out = proto.Frame{Kind: "result", ID: in.ID, Error: "rejected"}
	}
	return json.NewEncoder(w).Encode(out)
}

func execute(ctx context.Context, in proto.Frame, out *proto.Frame, admin bool) error {
	switch in.Action {
	case "application", "hosting", "drift", "relay":
		if !admin {
			return ErrActionNotAllowed
		}
		if in.Action == "relay" {
			return installRelay(ctx, in, out)
		}
		if in.Action == "drift" {
			return runDrift(ctx, in, out)
		}
		if in.Action == "hosting" {
			return runHosting(ctx, in, out)
		}
		return runApplication(ctx, in, out, "/usr/bin/docker", []string{"PATH=/usr/bin:/bin", "HOME=/var/empty", "DOCKER_HOST=unix:///var/run/docker.sock"})
	case "start", "stop", "restart":
		var raw []byte
		if !admin {
			var err error
			raw, err = os.ReadFile("/etc/solomast-device/services")
			if err != nil {
				return ErrActionNotAllowed
			}
		}
		if !serviceAllowed(in.Action, in.Target, string(raw), admin) {
			return ErrActionNotAllowed
		}
		ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "/usr/bin/systemctl", "--no-ask-password", in.Action, "--", in.Target) //nolint:gosec // Both the verb and a single literal service name were validated above.
		if cmd.Run() != nil {
			return ErrActionNotAllowed
		}
	case "files", "read", "save", "mkdir", "remove", "move", "copy", "upload", "download", "fileRevision":
		if !admin || hostops.HostFiles(in, out, true) != nil {
			return ErrActionNotAllowed
		}
	default:
		return ErrActionNotAllowed
	}
	return nil
}
