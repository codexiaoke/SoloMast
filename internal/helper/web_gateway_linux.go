package helper

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"solomast/internal/platform/webspec"
)

const (
	docker       = "/usr/bin/docker"
	systemctl    = "/usr/bin/systemctl"
	nginxInclude = "/etc/nginx/conf.d/solomast-managed.conf"
	caddySocket  = "unix//run/solomast-caddy.sock"
)

func container(h hosted) string { return "solomast-" + h.ID }
func unit(h hosted) string {
	if h.Engine == "nginx" {
		return "nginx.service"
	}
	return container(h) + ".service"
}

func nginxReload(run runner) error {
	if e := run("/usr/sbin/nginx", "-t"); e != nil {
		return e
	}
	return run(systemctl, "reload", "nginx.service")
}

func gatewayArgs(engine string, test bool) []string {
	if engine == "caddy" {
		verb := "run"
		if test {
			verb = "validate"
		}
		return []string{"caddy", verb, "--config", webRoot + "/Caddyfile", "--adapter", "caddyfile"}
	}
	cmd := []string{"openresty", "-c", webRoot + "/nginx.conf"}
	if test {
		return append(cmd, "-t")
	}
	return append(cmd, "-g", "daemon off;")
}

func startGateway(run runner, p webspec.Plan, old hosted, config string) error {
	h := hosted{ID: p.ID, Engine: p.Spec.Engine}
	if h.Engine == "nginx" {
		// Only an explicitly owned include may be replaced; never edit nginx.conf.
		b, err := os.ReadFile(nginxInclude)
		if !os.IsNotExist(err) && (err != nil || old.ID == "" || !bytes.Equal(b, []byte(config))) {
			return ErrActionNotAllowed
		}
		return replaceChecked(nginxInclude, []byte(config), func() error {
			if err := run("/usr/sbin/nginx", "-T"); err != nil {
				return err
			}
			return nginxReload(run)
		})
	}
	file, image := "nginx.conf", "openresty/openresty:alpine"
	if h.Engine == "caddy" {
		file, image = "Caddyfile", "caddy:2-alpine"
	}
	if old.ID != "" {
		return replaceChecked(webRoot+"/"+file, []byte(config), func() error {
			if !running(run, old) {
				if err := run(docker, "start", container(old)); err != nil {
					return err
				}
			}
			return reload(run, old)
		})
	}
	mounts := []string{"--network", "host", "--mount", "type=bind,src=" + webRoot + ",dst=" + webRoot + ",readonly", "--mount", "type=bind,src=" + webRoot + "/logs,dst=" + webRoot + "/logs"}
	if h.Engine == "caddy" {
		mounts = append(mounts, "--volume", container(h)+"-tls:/data")
	}
	if e := replaceFile(webRoot+"/"+file, []byte(config), 0600); e != nil {
		return e
	}
	check := append([]string{docker, "run", "--rm"}, mounts...)
	check = append(check, image)
	if e := run(append(check, gatewayArgs(h.Engine, true)...)...); e != nil {
		return e
	}
	args := append([]string{docker, "create", "--name", container(h), "--restart", "unless-stopped"}, mounts...)
	args = append(args, image)
	if e := run(append(args, gatewayArgs(h.Engine, false)...)...); e != nil {
		return e
	}
	if err := run(docker, "start", container(h)); err != nil {
		_ = run(docker, "rm", "-f", container(h))
		return err
	}
	if err := reload(run, h); err != nil {
		_ = run(docker, "rm", "-f", container(h))
		return err
	}
	return nil
}

func reload(run runner, h hosted) error {
	if h.Engine == "nginx" {
		return nginxReload(run)
	}
	cmd := []string{docker, "exec", container(h)}
	if e := run(append(cmd, gatewayArgs(h.Engine, true)...)...); e != nil {
		return e
	}
	if h.Engine == "caddy" {
		return run(append(cmd, "caddy", "reload", "--address", caddySocket, "--config", webRoot+"/Caddyfile", "--adapter", "caddyfile")...)
	}
	return run(append(cmd, "openresty", "-c", webRoot+"/nginx.conf", "-s", "reload")...)
}

func stopGateway(run runner, h hosted) error {
	files, e := os.ReadDir(webRoot + "/sites")
	if e != nil || len(files) > 0 {
		return ErrActionNotAllowed
	}
	if h.Engine != "nginx" {
		return run(docker, "rm", "-f", container(h))
	}
	b, e := os.ReadFile(nginxInclude)
	if e != nil || string(b) != "include "+webRoot+"/sites/*.conf;\n" {
		return ErrActionNotAllowed
	}
	return replaceChecked(nginxInclude, nil, func() error { return nginxReload(run) })
}

func changeSite(run runner, g, h hosted, content []byte) error {
	return replaceChecked(webRoot+"/sites/"+h.ID+"."+h.File, content, func() error { return reload(run, g) })
}

func publishSite(run runner, g, old, h hosted, p webspec.Plan, config string) error {
	if err := stageWeb(p); err != nil {
		return err
	}
	publish := func() error { return changeSite(run, g, h, []byte(config)) }
	if p.Spec.TLS == "certificate" || p.Spec.TLS == "acme" {
		if p.CheckCertificate() != nil {
			return ErrActionNotAllowed
		}
		// Reapplying a live revision shares its certificate directory.
		if old.Revision == p.Revision {
			return replaceActivePair(p.Folder(), p.Key, p.Certificate, publish, func() error { return reload(run, g) })
		}
		if replaceFile(p.Folder()+"/private.pem", []byte(p.Key), 0600) != nil || replaceFile(p.Folder()+"/chain.pem", []byte(p.Certificate), 0600) != nil {
			return ErrActionNotAllowed
		}
	}
	return publish()
}

func stageWeb(p webspec.Plan) error {
	v := p.Spec
	if directory(webRoot+"/data/"+p.ID, 0711) != nil || directory(p.Folder(), 0711) != nil {
		return ErrActionNotAllowed
	}
	if v.Username != "" {
		if err := replaceFile(p.Folder()+"/passwd", []byte(v.Username+":"+p.Hash+"\n"), 0644); err != nil {
			return err
		}
	}
	if v.Type == "child" {
		st, e := os.Stat(p.DocumentRoot())
		if e != nil || !st.IsDir() {
			return ErrActionNotAllowed
		}
	}
	if v.Type != "static" {
		return nil
	}
	root, e := os.MkdirTemp(p.Folder(), "stage-")
	if e != nil {
		return e
	}
	defer func() { _ = os.RemoveAll(root) }()
	write := func(name string, data []byte) error {
		dest := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		return replaceFile(dest, data, 0644)
	}
	if v.Directory == "" {
		e = v.Files(write)
	} else {
		e = copyPublic(v.Directory, write)
	}
	if e != nil {
		return e
	}
	e = filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			return os.Chmod(name, 0755) //nolint:gosec // Static files must be traversable by the unprivileged gateway worker.
		}
		return err
	})
	if e != nil {
		return e
	}
	// Reapplying a revision reuses the exact published file tree.
	if _, e = os.Stat(p.DocumentRoot()); e == nil {
		return nil
	}
	return os.Rename(root, p.DocumentRoot())
}

func copyPublic(dir string, write func(string, []byte) error) error {
	resolved, e := filepath.EvalSymlinks(dir)
	if e != nil || resolved != dir {
		return ErrActionNotAllowed
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer func() { _ = root.Close() }()
	remaining, count := int64(256<<20), 0
	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		count++
		if count > 20000 {
			return ErrActionNotAllowed
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return ErrActionNotAllowed
		}
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(f, min(remaining, 32<<20)+1))
		closeErr := f.Close()
		remaining -= int64(len(b))
		if remaining < 0 || len(b) > 32<<20 {
			return ErrActionNotAllowed
		}
		if err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
		return write(name, b)
	})
}
