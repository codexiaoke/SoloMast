package helper

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

func TestApplicationLimits(t *testing.T) {
	for _, in := range []proto.Frame{
		{Target: "--help", Content: "services: {db: {image: 'redis:7'}}"},
		{Target: id.NewAppInstance(), Content: "services: {db: {image: 'redis:7', privileged: true}}"},
	} {
		if err := runApplication(t.Context(), in, &proto.Frame{}, "/does-not-exist", nil); err == nil {
			t.Fatal("invalid deployment passed validation")
		}
	}
}

func TestComposeHealth(t *testing.T) {
	const api = `{"Service":"api","State":"running","Health":"starting"}`
	for _, tc := range []struct{ name, rows, want string }{
		{"pending", api + "\n" + `{"Service":"db","State":"running"}`, "starting"},
		{"unhealthy dependency", "[" + api + `,{"Service":"db","State":"running","Health":"unhealthy"}]`, "degraded"},
		{"missing dependency", api, "degraded"},
		{"healthy", `[{"Service":"api","State":"running","Health":"healthy"},{"Service":"db","State":"running"}]`, "running"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := composeState([]byte(tc.rows), []string{"api", "db"}); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLocalApplicationLifecycle(t *testing.T) {
	if os.Getenv("SOLOMAST_TEST_DOCKER") != "1" {
		t.Skip("requires isolated Docker test project")
	}
	docker, err := exec.LookPath("docker")
	if err != nil {
		t.Fatal(err)
	}
	container := "cache-" + id.NewAppInstance()
	in := proto.Frame{Target: id.NewAppInstance(), Content: `services:
  db:
    image: redis:7.4-alpine
    container_name: ` + container + `
    cpus: 0.5
    mem_limit: 128m
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 2s
      timeout: 1s
      retries: 5
    volumes: [data:/data]
volumes:
  data: {}
`}
	t.Cleanup(func() {
		cmd := exec.CommandContext(context.Background(), docker, "compose", "-p", "sm-"+in.Target, "down", "--volumes")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("cleanup: %s", output)
		}
	})
	for _, step := range [][2]string{{"check", "ready"}, {"deploy", "running"}, {"stop", "stopped"}, {"start", "running"}, {"restart", "running"}, {"inspect", "running"}, {"remove", "removed"}, {"inspect", "missing"}} {
		in.Destination = step[0]
		var out proto.Frame
		err := runApplication(t.Context(), in, &out, docker, os.Environ())
		if step[0] == "deploy" && out.Content == "running" {
			got, err := exec.CommandContext(t.Context(), docker, "inspect", "--format", "{{.HostConfig.NanoCpus}} {{.HostConfig.Memory}}", container).Output()
			if err != nil || strings.TrimSpace(string(got)) != "500000000 134217728" {
				t.Fatalf("runtime limits: %s %v", got, err)
			}
		}
		if err != nil || out.Content != step[1] {
			t.Fatalf("%s: got %q, %v", step[0], out.Content, err)
		}
	}
}

func TestBundledComposeConfig(t *testing.T) {
	if os.Getenv("SOLOMAST_TEST_DOCKER") != "1" {
		t.Skip("requires Docker Compose")
	}
	docker, err := exec.LookPath("docker")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../appstore/catalog/index.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Releases []struct {
			App, Version, Compose string
			Parameters            []struct{ Key, Type, Default string }
		}
	}
	if err = json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	for _, r := range catalog.Releases {
		t.Run(r.App+"-"+r.Version, func(t *testing.T) {
			input := r.Compose
			for _, p := range r.Parameters {
				value := p.Default
				if p.Type == "secret" {
					value = "syntheticCredential"
				}
				input = strings.ReplaceAll(input, "${"+p.Key+"}", value)
			}
			f := proto.Frame{Target: id.NewAppInstance(), Content: input, Destination: "check"}
			var out proto.Frame
			if err := runApplication(t.Context(), f, &out, docker, os.Environ()); err != nil || out.Content != "ready" {
				t.Fatal("invalid Compose project", err)
			}
		})
	}
}

func TestApplicationSnapshots(t *testing.T) {
	if _, err := os.Stat("/usr/bin/tar"); err != nil {
		t.Skip("requires tar")
	}
	data, backups := t.TempDir(), t.TempDir()
	project := "sm-" + id.NewAppInstance()
	path := data + "/" + project + "_db/_data"
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+"/example", []byte("persisted"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := snapshotVolumes(t.Context(), data, backups, project, []string{"db", "missing"}); err == nil {
		t.Fatal("missing volume should block deployment")
	}
	if err := snapshotVolumes(t.Context(), data, backups, project, []string{"db"}); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(backups)
	if err != nil || len(files) != 1 {
		t.Fatal("partial recovery point exposed")
	}
	restored, err := exec.CommandContext(t.Context(), "/usr/bin/tar", "-xOf", backups+"/"+files[0].Name()+"/db.tar", "./example").Output()
	if err != nil || string(restored) != "persisted" {
		t.Fatal("data recovery failed", err)
	}
}
