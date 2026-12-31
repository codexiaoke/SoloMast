package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

const webRoot = webspec.Root

type hosted struct {
	ID, Kind, Engine, Mode, File string
	Revision                     int
}
type runner func(...string) error

func hostCmd(ctx context.Context, args ...string) *exec.Cmd {
	// nginx tests its TCP listeners, while the helper itself only has Unix sockets.
	// Delegate just these two fixed checks, with output confined to the caller's pipe.
	if len(args) == 2 && args[0] == "/usr/sbin/nginx" && (args[1] == "-t" || args[1] == "-T") {
		args = []string{"/usr/bin/systemd-run", "--wait", "--pipe", "--quiet", "--collect",
			"--property=NoNewPrivileges=yes", "--property=PrivateDevices=yes", "--property=RuntimeMaxSec=30",
			"--property=RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6", "/usr/sbin/nginx", args[1]}
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // The helper chooses a fixed absolute executable for each typed action.
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/bin", "HOME=/var/empty", "DOCKER_HOST=unix:///var/run/docker.sock"}
	return cmd
}

func directory(name string, mode fs.FileMode) error {
	if err := os.Mkdir(name, mode); err != nil && !os.IsExist(err) {
		return err
	}
	st, err := os.Lstat(name)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 {
		return ErrActionNotAllowed
	}
	return os.Chmod(name, mode)
}

func replaceFile(name string, b []byte, mode fs.FileMode) error {
	f, e := os.CreateTemp(filepath.Dir(name), ".pending-")
	if e != nil {
		return e
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, e = f.Write(b); e == nil {
		e = f.Chmod(mode)
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), name)
}

// The previous bytes must be restored before the reload is retried.
func replaceChecked(name string, b []byte, check func() error) error {
	old, e := os.ReadFile(name) //nolint:gosec // Only controlled deployment paths are passed by the typed service handlers.
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	set := func(v []byte) error {
		if v == nil {
			err := os.Remove(name)
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		return replaceFile(name, v, 0600)
	}
	if e = set(b); e != nil {
		return e
	}
	if e = check(); e != nil {
		if err := set(old); err != nil {
			return errors.Join(e, err)
		}
		_ = check()
	}
	return e
}

func metadata(key string) (hosted, error) {
	var h hosted
	raw, e := os.ReadFile(webRoot + "/state/" + key) //nolint:gosec // The key is a canonical resource ID or the literal gateway.
	if os.IsNotExist(e) {
		return h, nil
	}
	if e != nil || json.Unmarshal(raw, &h) != nil || !id.ValidHosting(h.ID) || key != "gateway" && key != h.ID {
		return hosted{}, ErrActionNotAllowed
	}
	return h, nil
}

func runHosting(parent context.Context, in proto.Frame, out *proto.Frame) error {
	var p webspec.Plan
	if !id.ValidHosting(in.Target) || json.Unmarshal(in.Data, &p) != nil || p.ID != in.Target || p.Revision < 1 {
		return ErrActionNotAllowed
	}
	key := p.ID
	switch p.Spec.Kind {
	case "gateway":
		key = "gateway"
	case "runtime", "site":
	default:
		return ErrActionNotAllowed
	}
	if directory(webRoot, 0711) != nil {
		return ErrActionNotAllowed
	}
	lock, e := os.Open(webRoot)
	if e != nil {
		return e
	}
	defer func() { _ = lock.Close() }()
	// Separate device connections must not publish overlapping gateway files.
	if unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		out.Content = "conflict"
		return nil
	}
	for sub, mode := range map[string]fs.FileMode{"state": 0700, "sites": 0700, "data": 0711, "logs": 0700} {
		if directory(webRoot+"/"+sub, mode) != nil {
			return ErrActionNotAllowed
		}
	}
	previous, e := metadata(key)
	if e != nil {
		return e
	}
	if previous.ID != "" && (p.ID != previous.ID || p.Spec.Kind != previous.Kind || previous.Revision > p.Revision) {
		out.Content = "conflict"
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 235*time.Second)
	defer cancel()
	run := func(args ...string) error {
		cmd := hostCmd(ctx, args...)
		// A successful syntax test does not prove that a customized nginx.conf includes our snippet.
		if args[0] == "/usr/sbin/nginx" && args[1] == "-T" {
			pipe, err := cmd.StdoutPipe()
			if err != nil {
				return err
			}
			if err = cmd.Start(); err != nil {
				return err
			}
			conf, readErr := io.ReadAll(io.LimitReader(pipe, 8<<20))
			_ = pipe.Close()
			if err = cmd.Wait(); err != nil || readErr != nil || !bytes.Contains(conf, []byte("# configuration file "+nginxInclude+":")) {
				return ErrActionNotAllowed
			}
			return nil
		}
		return cmd.Run()
	}
	h := hosted{ID: p.ID, Kind: p.Spec.Kind, Engine: p.Spec.Engine, Mode: p.Spec.Mode, Revision: p.Revision}
	name := webRoot + "/state/" + key
	out.Content = "failed"
	if h.Kind == "site" && in.Destination != "logs" {
		gateway, err := metadata("gateway")
		if err != nil {
			return err
		}
		if err = restoreProof(run, gateway, p.ID); err != nil {
			return err
		}
		switch in.Destination {
		case "proof", "clearProof", "renew":
			if gateway.ID == "" || gateway.Engine == "caddy" {
				return ErrActionNotAllowed
			}
			if in.Destination == "proof" {
				err = prepareProof(run, gateway, previous, p)
			}
			if in.Destination == "renew" {
				err = renewSite(run, gateway, previous, p)
			}
			if err != nil {
				return err
			}
			out.Content = "ready"
			return nil
		}
	}
	if in.Destination == "logs" {
		out.Content = hostingLogs(ctx, previous)
		return nil
	}
	if in.Destination != "apply" && previous.ID == "" {
		out.Content = "missing"
		return nil
	}
	switch in.Destination {
	case "apply":
		config, err := p.Render()
		if err != nil {
			return ErrActionNotAllowed
		}
		if previous.ID != "" && (previous.Engine != h.Engine || previous.Mode != h.Mode) {
			out.Content = "conflict"
			return nil
		}
		switch h.Kind {
		case "runtime":
			e = startRuntime(run, p, previous)
		case "gateway":
			e = startGateway(run, p, previous, config)
		case "site":
			gateway, err := metadata("gateway")
			if err != nil || gateway.ID == "" || gateway.Engine != p.Gateway.Engine {
				out.Content = "unavailable"
				return nil
			}
			h.File = "conf"
			if p.Spec.Type == "tcp" || p.Spec.Type == "udp" {
				h.File = "stream"
			}
			if previous.ID != "" && previous.File != h.File {
				out.Content = "conflict"
				return nil
			}
			if err = stageWeb(p); err != nil {
				return nil
			}
			e = changeSite(run, gateway, h, []byte(config))
		}
		if e != nil {
			return nil
		}
		b, err := json.Marshal(h)
		if err != nil || replaceFile(name, b, 0600) != nil {
			return ErrActionNotAllowed
		}
		out.Content = "running"
		out.Revision = strconv.Itoa(h.Revision)
	case "stop":
		switch previous.Kind {
		case "runtime":
			e = stopRuntime(run, previous)
		case "gateway":
			e = stopGateway(run, previous)
		case "site":
			g, err := metadata("gateway")
			if err != nil || g.ID == "" {
				return nil
			}
			e = changeSite(run, g, previous, nil)
		}
		if e == nil && os.Remove(name) == nil {
			out.Content = "stopped"
		}
	case "inspect":
		if running(run, previous) {
			out.Content = "running"
			out.Revision = strconv.Itoa(previous.Revision)
		} else {
			out.Content = "unavailable"
		}
	default:
		return ErrActionNotAllowed
	}
	return nil
}

func running(run runner, h hosted) bool {
	switch h.Kind {
	case "site":
		g, e := metadata("gateway")
		_, err := os.Stat(webRoot + "/sites/" + h.ID + "." + h.File)
		return e == nil && g.ID != "" && err == nil && running(run, g)
	case "gateway":
		if h.Engine == "nginx" {
			return run(systemctl, "is-active", "--quiet", "nginx.service") == nil
		}
	case "runtime":
		if h.Mode == "native" {
			return run(systemctl, "is-active", "--quiet", unit(h)) == nil
		}
	}
	return run(docker, "exec", container(h), "true") == nil
}

func hostingLogs(ctx context.Context, h hosted) string {
	if h.ID == "" {
		return ""
	}
	var data []byte
	if h.Kind == "site" {
		f, e := os.Open(webRoot + "/logs/" + h.ID + ".access")
		if e != nil {
			return ""
		}
		defer func() { _ = f.Close() }()
		st, e := f.Stat()
		if e != nil {
			return ""
		}
		data = make([]byte, min(st.Size(), 32<<10))
		_, _ = f.ReadAt(data, st.Size()-int64(len(data)))
	} else {
		args := []string{docker, "logs", "--tail", "80", container(h)}
		if h.Mode == "native" || h.Engine == "nginx" {
			args = []string{"/usr/bin/journalctl", "-n", "80", "--no-pager", "-u", unit(h)}
		}
		cmd := hostCmd(ctx, args...)
		r, e := cmd.StdoutPipe()
		if e != nil {
			return ""
		}
		cmd.Stderr = cmd.Stdout
		if cmd.Start() != nil {
			return ""
		}
		data, _ = io.ReadAll(io.LimitReader(r, 32<<10))
		_ = r.Close()
		_ = cmd.Wait()
	}
	var result bytes.Buffer
	for line := range strings.SplitSeq(string(data), "\n") {
		low := strings.ToLower(line)
		if strings.ContainsAny(line, "?@") || strings.Contains(low, "token") || strings.Contains(low, "password") || strings.Contains(low, "cookie") || strings.Contains(low, "secret") || strings.Contains(low, "authorization") || strings.Contains(low, "private key") {
			line = "[redacted]"
		}
		result.WriteString(line + "\n")
	}
	return result.String()
}
