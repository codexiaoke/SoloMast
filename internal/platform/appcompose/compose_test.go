package appcompose

import (
	"strings"
	"testing"
)

func TestInspect(t *testing.T) {
	raw := `services:
  api:
    image: redis:7-alpine
    ports: ["127.0.0.1:6380:6379"]
    volumes: [data:/data]
    depends_on: [db]
  db:
    image: postgres:17
volumes:
  data: {}
`
	plan, err := Inspect(raw)
	if err != nil || len(plan.Services) != 2 {
		t.Fatal(err)
	}
	next, err := Inspect(plan.Content)
	if err != nil || next.Content != plan.Content {
		t.Fatal("canonical document could not be rechecked", err)
	}
	for _, bad := range []string{"privileged: true", "network_mode: host", "volumes_from: [db]", "env_file: /etc/passwd", "build: .", "environment: {TEST: '$HOME'}", "pid: host", "cap_add: [ALL]", "devices: [/dev/sda]"} {
		if _, err := Inspect(strings.Replace(raw, "image: postgres:17", "image: postgres:17\n    "+bad, 1)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for k, v := range map[string]string{"data:/data": "/:/data", "[db]": "[api]", "6380": "69000", "data: {}": "data: {external: true}", "postgres:17": "postgres:17\n---\nx: y", "redis:7-alpine": "redis"} {
		if _, err := Inspect(strings.Replace(raw, k, v, 1)); err == nil {
			t.Errorf("accepted %s", v)
		}
	}
}

func TestServiceRuntimeSettings(t *testing.T) {
	const base = "services:\n  cache:\n    image: redis:7\n    container_name: cache-dev\n    cpus: 0.5\n    mem_limit: 256m\n"
	plan, err := Inspect(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"container_name":"cache-dev"`, `"cpus":"0.5"`, `"mem_limit":"256m"`} {
		if !strings.Contains(plan.Content, want) {
			t.Errorf("missing %s", want)
		}
	}
	if next, err := Inspect(plan.Content); err != nil || next.Content != plan.Content {
		t.Fatal("device round-trip", err)
	}
	for _, edit := range [][2]string{
		{"cache-dev", "--help"}, {"cache-dev", "../cache"}, {"0.5", "0"}, {"0.5", "0.001"},
		{"0.5", "1025"}, {"0.5", ".inf"}, {"256m", "5m"}, {"256m", "256"}, {"256m", "1.2g"},
		{"256m", "256m\n  other: {image: 'nginx:1', container_name: cache-dev}"},
	} {
		if _, err := Inspect(strings.Replace(base, edit[0], edit[1], 1)); err == nil {
			t.Errorf("accepted %s", edit[1])
		}
	}
}
