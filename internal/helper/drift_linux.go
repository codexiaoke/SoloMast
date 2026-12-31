package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/driftprobe"
	"solomast/internal/platform/id"
)

func runDrift(parent context.Context, in proto.Frame, out *proto.Frame) error {
	ctx, cancel := context.WithTimeout(parent, 9*time.Second)
	defer cancel()
	switch in.Destination {
	case "scan":
		var report driftprobe.Report
		if _, err := os.Stat(docker); err == nil {
			rows, e := dockerInventory(ctx)
			report.Partial = e != nil
			report.Items = rows
		} else if !os.IsNotExist(err) {
			report.Partial = true
		}
		for _, src := range []struct{ kind, root, dir string }{
			{"site", webRoot + "/sites", "."}, {"nginx", "/etc/nginx", "conf.d"}, {"nginx", "/etc/nginx", "sites-enabled"},
			{"systemd", "/etc/systemd/system", "."}, {"cron", "/etc/cron.d", "."},
		} {
			scanConfigs(ctx, &report, src.kind, src.root, src.dir)
		}
		b, err := json.Marshal(report)
		if err != nil || len(b) > 1<<20 {
			return ErrActionNotAllowed
		}
		out.Data = b
		return nil
	case "restore":
		var before driftprobe.Reading
		if json.Unmarshal(in.Data, &before) != nil || before.Kind != "docker" || !before.Valid() || !driftprobe.Policy(in.Content) {
			return ErrActionNotAllowed
		}
		return restorePolicy(ctx, before, in.Content, out, dockerCommand)
	}
	return ErrActionNotAllowed
}

func scanConfigs(ctx context.Context, report *driftprobe.Report, kind, base, dir string) {
	root, e := os.OpenRoot(base)
	if os.IsNotExist(e) {
		return
	}
	if e != nil {
		report.Partial = true
		return
	}
	defer func() { _ = root.Close() }()
	d, e := root.Open(dir)
	if os.IsNotExist(e) {
		return
	}
	if e != nil {
		report.Partial = true
		return
	}
	defer func() { _ = d.Close() }()
	entries, e := d.ReadDir(1025)
	if e != nil && e != io.EOF || len(entries) > 1024 {
		report.Partial = true
	}
	for _, entry := range entries {
		if len(report.Items) >= 1024 || ctx.Err() != nil {
			report.Partial = true
			return
		}
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || kind == "nginx" && path == "conf.d/solomast-managed.conf" ||
			kind == "nginx" && dir == "conf.d" && !strings.HasSuffix(path, ".conf") ||
			kind == "systemd" && (!strings.HasSuffix(path, ".service") || strings.HasPrefix(path, "solomast-")) {
			continue
		}
		r := driftprobe.Reading{Kind: kind, Key: path, Name: path}
		if kind == "site" {
			ext := filepath.Ext(path)
			key := strings.TrimSuffix(path, ext)
			if !id.ValidHosting(key) || ext != ".conf" && ext != ".stream" {
				continue
			}
			// Temporary ACME challenge snippets are not deployed site revisions.
			if _, err := os.Stat(filepath.Join(base, "..", "state", key+".proof")); !os.IsNotExist(err) {
				continue
			}
			r.Key, r.Name, r.Owner = key, key, key
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if kind != "nginx" {
				continue
			}
			// Accept Debian's sites-enabled links only within the Nginx tree.
			target, err := filepath.EvalSymlinks(filepath.Join(base, path))
			if err != nil || !strings.HasPrefix(target, base+"/") {
				report.Partial = true
				continue
			}
			path = strings.TrimPrefix(target, base+"/")
		}
		r.Actual, r.Ports = configSummary(root, path, kind)
		if !r.Valid() {
			report.Partial = true
			continue
		}
		report.Items = append(report.Items, r)
	}
}

func configSummary(root *os.Root, path, kind string) (string, string) {
	st, err := root.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return "", ""
	}
	f, err := root.Open(path)
	if err != nil {
		return "", ""
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	after, e := f.Stat()
	if err != nil || e != nil || !os.SameFile(st, after) || int64(len(b)) != st.Size() || !st.ModTime().Equal(after.ModTime()) {
		return "", ""
	}
	ports := ""
	if kind == "site" || kind == "nginx" {
		ports = driftprobe.ListenPorts(b)
	}
	return driftprobe.Digest(b), ports
}

type dockerRead func(context.Context, ...string) ([]byte, error)

func dockerCommand(ctx context.Context, args ...string) ([]byte, error) {
	cmd := hostCmd(ctx, append([]string{docker}, args...)...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(pipe, (1<<20)+1))
	_ = pipe.Close()
	if cmd.Wait() != nil || err != nil || len(data) > 1<<20 {
		return nil, ErrActionNotAllowed
	}
	return data, nil
}

func dockerInventory(ctx context.Context) ([]driftprobe.Reading, error) {
	data, err := dockerCommand(ctx, "container", "ls", "-aq", "--no-trunc")
	if err != nil {
		return nil, err
	}
	keys := strings.Fields(string(data))
	if len(keys) == 0 {
		return nil, nil
	}
	if len(keys) > 1024 {
		return nil, ErrActionNotAllowed
	}
	return inspectPolicies(ctx, keys, dockerCommand)
}

// Project just the two Compose labels. Never collect Env, mounts or command lines.
const policyFormat = `[{{json .Id}},{{json .Name}},{{json .HostConfig.RestartPolicy.Name}},{{.HostConfig.RestartPolicy.MaximumRetryCount}},{{json (index .Config.Labels "com.docker.compose.project")}},{{json (index .Config.Labels "com.docker.compose.service")}}]`

func inspectPolicies(ctx context.Context, keys []string, run dockerRead) ([]driftprobe.Reading, error) {
	for _, key := range keys {
		if !driftprobe.ContainerID(key) {
			return nil, ErrActionNotAllowed
		}
	}
	raw, err := run(ctx, append([]string{"container", "inspect", "--format", policyFormat}, keys...)...)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	rows := make([]driftprobe.Reading, 0, len(keys))
	for _, key := range keys {
		row := driftprobe.Reading{Kind: "docker"}
		var count int
		var project, svc string
		values := []any{&row.Key, &row.Name, &row.Actual, &count, &project, &svc}
		if dec.Decode(&values) != nil || len(values) != 6 || row.Key != key {
			return nil, ErrActionNotAllowed
		}
		row.Name = strings.TrimPrefix(row.Name, "/")
		if row.Actual == "" {
			row.Actual = "no"
		}
		if count > 0 {
			row.Actual += ":" + strconv.Itoa(count)
		}
		if owner := strings.TrimPrefix(project, "sm-"); project != owner && instanceName.MatchString(owner) {
			row.Owner, row.Service = owner, svc
		} else if owner := strings.TrimPrefix(row.Name, "solomast-"); owner != row.Name && id.ValidHosting(owner) {
			row.Owner = owner
		}
		if !row.Valid() {
			return nil, ErrActionNotAllowed
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func restorePolicy(ctx context.Context, before driftprobe.Reading, want string, out *proto.Frame, run dockerRead) error {
	read := func() (driftprobe.Reading, error) {
		rows, e := inspectPolicies(ctx, []string{before.Key}, run)
		if e != nil {
			return driftprobe.Reading{}, e
		}
		return rows[0], nil
	}
	current, e := read()
	if e != nil || current != before {
		return ErrActionNotAllowed
	}
	if _, e = run(ctx, "container", "update", "--restart="+want, before.Key); e != nil {
		return e
	}
	current, e = read()
	before.Actual = want
	if e != nil || current != before {
		return ErrActionNotAllowed
	}
	out.Content = current.Actual
	return nil
}
