package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"solomast/internal/platform/appcompose"
	proto "solomast/internal/platform/deviceproto"
)

var instanceName = regexp.MustCompile(`^app_[0-7][0-9a-hjkmnp-tv-z]{25}$`)

const composeWaitSeconds = 70

func runApplication(parent context.Context, in proto.Frame, out *proto.Frame, docker string, env []string) error {
	if !instanceName.MatchString(in.Target) {
		return ErrActionNotAllowed
	}
	spec, err := appcompose.Inspect(in.Content)
	if err != nil {
		return ErrActionNotAllowed
	}
	ctx, cancel := context.WithTimeout(parent, 4*time.Minute)
	defer cancel()
	project := "sm-" + in.Target
	// Ignore the invoking user's Compose project, .env and Docker context.
	dir, err := os.MkdirTemp("", "solomast-compose-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	compose := func(content string, stdout io.Writer, action ...string) error {
		args := []string{"compose", "--project-name", project, "--env-file", "/dev/null", "-f", "-"}
		cmd := exec.CommandContext(ctx, docker, append(args, action...)...) //nolint:gosec // The installed Docker executable receives only fixed verbs and a validated project ID.
		cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout = dir, env, strings.NewReader(content), stdout
		return cmd.Run()
	}
	if compose(spec.Content, nil, "config", "--quiet") != nil {
		out.Content = "invalid"
		return nil
	}
	switch in.Destination {
	case "check":
		out.Content = "ready"
		return nil
	case "deploy":
		if in.Payload != "" {
			old, err := appcompose.Inspect(in.Payload)
			if err != nil {
				return ErrActionNotAllowed
			}
			if len(old.Volumes) > 0 {
				// Resolve new images before interrupting a healthy installation.
				if compose(spec.Content, nil, "pull", "--policy", "missing") != nil {
					out.Content = "failed"
					return nil
				}
				if compose(old.Content, nil, "stop", "--timeout", "20") != nil {
					out.Content = "failed"
					return nil
				}
				if err := snapshotVolumes(ctx, "/var/lib/docker/volumes", "/var/lib/solomast-apps", project, old.Volumes); err != nil {
					if in.Revision == "running" {
						_ = compose(old.Content, nil, "start")
					}
					out.Content = "backup_failed"
					return nil
				}
			}
		}
		err = compose(spec.Content, nil, "up", "-d", "--remove-orphans", "--wait", "--wait-timeout", strconv.Itoa(composeWaitSeconds))
	case "start", "stop", "restart":
		err = compose(spec.Content, nil, in.Destination)
	case "remove":
		// Never pass --volumes. The owner can recover data even after uninstalling.
		err = compose(spec.Content, nil, "down", "--remove-orphans")
		if err == nil {
			out.Content = "removed"
			return nil
		}
	case "inspect":
	default:
		return ErrActionNotAllowed
	}
	if err != nil {
		out.Content = "failed"
		return nil
	}
	// Unlike up --wait, start and restart return before the first health check.
	wait := in.Destination == "start" || in.Destination == "restart"
	deadline := time.Now().Add(composeWaitSeconds * time.Second)
	for {
		var rows bytes.Buffer
		if compose(spec.Content, &rows, "ps", "--all", "--format", "json") != nil {
			out.Content = "unknown"
			return nil
		}
		state := composeState(rows.Bytes(), spec.Services)
		if state != "starting" {
			out.Content = state
			return nil
		}
		if !wait || time.Now().After(deadline) {
			out.Content = "degraded"
			return nil
		}
		select {
		case <-ctx.Done():
			out.Content = "unknown"
			return nil
		case <-time.After(time.Second):
		}
	}
}

func composeState(data []byte, services []string) string {
	type row struct{ Service, State, Health string }
	var rows []row
	// Compose emits either an array or a stream of JSON objects depending on version.
	if json.Unmarshal(data, &rows) != nil {
		dec := json.NewDecoder(bytes.NewReader(data))
		for dec.More() {
			var r row
			if dec.Decode(&r) != nil {
				return "unknown"
			}
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 {
		return "missing"
	}
	states := map[string]string{}
	starting := false
	for _, r := range rows {
		if r.Health == "unhealthy" {
			return "degraded"
		}
		starting = starting || r.Health == "starting"
		states[r.Service] = r.State
	}
	running, stopped := 0, 0
	for _, s := range services {
		switch states[s] {
		case "running":
			running++
		case "exited", "created":
			stopped++
		}
	}
	if running == len(services) {
		if starting {
			return "starting"
		}
		return "running"
	}
	if stopped == len(services) {
		return "stopped"
	}
	return "degraded"
}

func snapshotVolumes(ctx context.Context, dataRoot, root, project string, volumes []string) error {
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(root, project+"-")
	if err != nil {
		return err
	}
	for _, v := range volumes {
		path := filepath.Join(dataRoot, project+"_"+v, "_data")
		// Restrict backups to default local named volumes. Custom data roots fail closed.
		cmd := exec.CommandContext(ctx, "/usr/bin/tar", "--one-file-system", "-cf", dir+"/"+v+".tar", "-C", path, ".") //nolint:gosec // Names are validated Compose volume keys below a fixed project root.
		if err = cmd.Run(); err != nil {
			_ = os.RemoveAll(dir)
			return err
		}
		// A successful exit alone does not guarantee a readable recovery point.
		verify := exec.CommandContext(ctx, "/usr/bin/tar", "-tf", filepath.Join(dir, v+".tar")) //nolint:gosec // The archive name is derived from a validated volume key.
		if err = verify.Run(); err != nil {
			_ = os.RemoveAll(dir)
			return err
		}
	}
	return nil
}
