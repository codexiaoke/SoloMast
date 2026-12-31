package helper

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/driftprobe"
)

func TestDriftScanFiles(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"sites-enabled", "sites-available"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0700); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(dir, "sites-available", "dev")
	data := []byte("listen 8080;\nproxy_set_header Authorization PRIVATE;")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"dev": file, "escape": "/etc/passwd"} {
		if err := os.Symlink(target, filepath.Join(dir, "sites-enabled", name)); err != nil {
			t.Fatal(err)
		}
	}
	var report driftprobe.Report
	scanConfigs(t.Context(), &report, "nginx", dir, "sites-enabled")
	if !report.Partial || len(report.Items) != 1 || report.Items[0].Ports != "8080" || report.Items[0].Actual != driftprobe.Digest(data) || report.Items[0].Key != "sites-enabled/dev" {
		t.Fatal(report)
	}
}

func TestDriftRestoreGuards(t *testing.T) {
	key := strings.Repeat("a", 64)
	before := driftprobe.Reading{Kind: "docker", Name: "cache", Key: key, Actual: "no"}
	raw, _ := json.Marshal(before)
	in := proto.Frame{Action: "drift", Destination: "restore", Data: raw, Content: "--privileged"}
	if execute(t.Context(), in, &proto.Frame{}, true) == nil || execute(t.Context(), in, &proto.Frame{}, false) == nil {
		t.Fatal("invalid action accepted")
	}
	for _, tc := range []struct {
		first, last string
		writes      int
		ok          bool
	}{
		{"always", "always", 0, false}, {"no", "no", 1, false}, {"no", "always", 1, true},
	} {
		writes := 0
		run := func(_ context.Context, args ...string) ([]byte, error) {
			if args[len(args)-1] != key {
				t.Fatal("not using immutable ID")
			}
			if args[1] == "update" {
				if len(args) != 4 || args[2] != "--restart=always" {
					t.Fatal(args)
				}
				writes++
				return nil, nil
			}
			policy := tc.first
			if writes > 0 {
				policy = tc.last
			}
			return fmt.Appendf(nil, `["%s","/cache","%s",0,"",""]`, key, policy), nil
		}
		err := restorePolicy(t.Context(), before, "always", &proto.Frame{}, run)
		if (err == nil) != tc.ok || writes != tc.writes {
			t.Fatal(tc, err, writes)
		}
	}
}

func TestDriftDockerFixture(t *testing.T) {
	key := os.Getenv("SOLOMAST_TEST_DRIFT_CONTAINER")
	if key == "" {
		t.Skip("requires a disposable Redis test container")
	}
	var out proto.Frame
	if err := execute(t.Context(), proto.Frame{Action: "drift", Destination: "scan"}, &out, true); err != nil {
		t.Fatal(err)
	}
	var report driftprobe.Report
	if json.Unmarshal(out.Data, &report) != nil || strings.Contains(string(out.Data), "NEVER_CAPTURE") {
		t.Fatal("invalid inventory")
	}
	for _, r := range report.Items {
		if r.Key != key {
			continue
		}
		if !strings.HasPrefix(r.Name, "solomast-drift-test-") || r.Actual != "no" || r.Owner != "" {
			t.Fatal("unexpected fixture")
		}
		raw, _ := json.Marshal(r)
		in := proto.Frame{Action: "drift", Destination: "restore", Content: "on-failure:3", Data: raw}
		if err := execute(t.Context(), in, &out, true); err != nil || out.Content != "on-failure:3" {
			t.Fatal("unverified update", err)
		}
		if execute(t.Context(), in, &out, true) == nil {
			t.Fatal("accepted stale request")
		}
		return
	}
	t.Fatalf("fixture missing; partial=%v", report.Partial)
}
