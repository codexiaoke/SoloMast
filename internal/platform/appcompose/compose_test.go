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
