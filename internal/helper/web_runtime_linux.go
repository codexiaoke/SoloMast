package helper

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"solomast/internal/platform/webspec"
)

func startRuntime(run runner, p webspec.Plan, old hosted) error {
	v := p.Spec
	dir, err := filepath.EvalSymlinks(v.Directory)
	if err != nil || dir != v.Directory {
		return ErrActionNotAllowed
	}
	if v.Type != "php" {
		info, e := os.Lstat(filepath.Join(dir, v.Entry))
		if e != nil || !info.Mode().IsRegular() {
			return ErrActionNotAllowed
		}
	}
	h := hosted{ID: p.ID, Mode: v.Mode}
	if v.Mode == "native" {
		return startNative(run, p, old)
	}
	name := container(h)
	if err = run(docker, "image", "inspect", p.Image()); err != nil {
		if err = run(docker, "pull", p.Image()); err != nil {
			return err
		}
	}
	port := strconv.Itoa(v.Port)
	args := []string{docker, "create", "--name", name, "--restart", "unless-stopped", "--user", "65534:65534", "--security-opt", "no-new-privileges", "--cap-drop", "ALL", "--workdir", "/app", "--mount", "type=bind,src=" + dir + ",dst=/app,readonly", "--publish", "127.0.0.1:" + port + ":" + port, "--env", "PORT=" + port, "--env", "ASPNETCORE_URLS=http://0.0.0.0:" + port, p.Image()}
	if old.ID != "" {
		if err = run(docker, "rename", name, name+"-previous"); err != nil {
			return err
		}
		if err = run(docker, "stop", name+"-previous"); err != nil {
			_ = run(docker, "rename", name+"-previous", name)
			return err
		}
	}
	err = run(append(args, p.Command()...)...)
	if err == nil {
		// Only a successful create grants ownership of this name for cleanup.
		err = run(docker, "start", name)
		if err == nil {
			err = run(docker, "exec", name, "true")
		}
		if err != nil {
			_ = run(docker, "rm", "-f", name)
		}
	}
	if err != nil {
		if old.ID != "" {
			if run(docker, "rename", name+"-previous", name) == nil {
				_ = run(docker, "start", name)
			}
		}
	} else if old.ID != "" {
		_ = run(docker, "rm", name+"-previous")
	}
	return err
}

// Systemd expands specifiers and environment references even in quoted arguments.
func nativeUnit(p webspec.Plan) string {
	v := p.Spec
	args := p.Command()
	if v.Type == "go" {
		args[0] = v.Directory + "/" + v.Entry
	} else {
		args[0] = "/usr/bin/" + args[0]
	}
	for i, a := range args {
		args[i] = strconv.Quote(strings.ReplaceAll(a, "%", "%%"))
	}
	port := strconv.Itoa(v.Port)
	return `[Unit]
Description=SoloMast runtime
After=network.target
[Service]
Type=exec
DynamicUser=yes
PrivateTmp=yes
ProtectHome=yes
ProtectSystem=strict
NoNewPrivileges=yes
WorkingDirectory=` + v.Directory + `
Environment=PORT=` + port + `
Environment=ASPNETCORE_URLS=http://127.0.0.1:` + port + `
ExecStart=:` + strings.Join(args, " ") + `
Restart=on-failure
[Install]
WantedBy=multi-user.target
`
}

func startNative(run runner, p webspec.Plan, old hosted) error {
	name := unit(hosted{ID: p.ID})
	path := "/etc/systemd/system/" + name
	if _, e := os.Lstat(path); old.ID == "" && !os.IsNotExist(e) {
		return ErrActionNotAllowed
	}
	err := replaceChecked(path, []byte(nativeUnit(p)), func() error {
		if e := run(systemctl, "daemon-reload"); e != nil {
			return e
		}
		if _, e := os.Stat(path); os.IsNotExist(e) {
			return nil
		}
		if e := run(systemctl, "restart", name); e != nil {
			return e
		}
		return run(systemctl, "enable", name)
	})
	if err != nil && old.ID == "" {
		_ = run(systemctl, "stop", name)
	}
	return err
}

func stopRuntime(run runner, h hosted) error {
	if h.Mode == "docker" {
		return run(docker, "rm", "-f", container(h))
	}
	if e := run(systemctl, "disable", "--now", unit(h)); e != nil {
		return e
	}
	if e := os.Remove("/etc/systemd/system/" + unit(h)); e != nil {
		return e
	}
	return run(systemctl, "daemon-reload")
}
