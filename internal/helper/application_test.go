package helper

import (
	"context"
	"os"
	"os/exec"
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
	if composeState([]byte(`{"Service":"api","State":"running"}`), []string{"api", "db"}) != "degraded" {
		t.Fatal("missing dependency")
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
	in := proto.Frame{Target: id.NewAppInstance(), Content: `services:
  db:
    image: redis:7.4-alpine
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
		if err != nil || out.Content != step[1] {
			t.Fatalf("%s: got %q, %v", step[0], out.Content, err)
		}
	}
}
