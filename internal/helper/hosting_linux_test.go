package helper

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

func TestHostingRejectsUnprivilegedAndMalformedRequests(t *testing.T) {
	in := proto.Frame{Action: "hosting", Target: "../other", Destination: "apply"}
	for _, admin := range []bool{true, false} {
		if err := execute(t.Context(), in, &proto.Frame{}, admin); !errors.Is(err, ErrActionNotAllowed) {
			t.Fatal("unexpected access")
		}
	}
}

func TestReloadRestoresPreviousSite(t *testing.T) {
	file := filepath.Join(t.TempDir(), "site.conf")
	if err := os.WriteFile(file, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	err := replaceChecked(file, []byte("bad"), func() error {
		calls++
		b, e := os.ReadFile(file)
		if e != nil {
			return e
		}
		if string(b) == "bad" {
			return errors.New("reload rejected")
		}
		if string(b) != "old" {
			t.Fatal("previous state was lost")
		}
		return nil
	})
	if err == nil || calls != 2 {
		t.Fatal("did not restore and retry")
	}
}

func TestRuntimePlans(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "start"), []byte("app"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"node", "go", "php", "dotnet", "python", "java"} {
		p := webspec.Plan{ID: id.NewHosting(), Revision: 1, Spec: webspec.Spec{Name: "service", Type: language, Mode: "docker", Kind: "runtime", Directory: dir, Entry: "start", Version: "1", Port: 8100, Args: []string{"%t", "$PATH"}}}
		var commands []string
		run := func(args ...string) error { commands = append(commands, strings.Join(args, " ")); return nil }
		if e := startRuntime(run, p, hosted{}); e != nil {
			t.Fatal(e)
		}
		if len(commands) < 3 || !strings.Contains(commands[1], "127.0.0.1:8100:8100") || !strings.Contains(commands[1], "--user 65534:65534") || !strings.Contains(commands[1], p.Image()) {
			t.Fatal(commands)
		}
		p.Spec.Mode = "native"
		u := nativeUnit(p)
		if !strings.Contains(u, "ExecStart=:") || !strings.Contains(u, "DynamicUser=yes") || !strings.Contains(u, "%%t") {
			t.Fatal(u)
		}
	}
}

func TestRuntimeFailedCreatePreservesExistingContainers(t *testing.T) {
	p := webspec.Plan{ID: id.NewHosting(), Revision: 2, Spec: webspec.Spec{Kind: "runtime", Type: "php", Mode: "docker", Directory: t.TempDir(), Version: "8.4", Port: 8080}}
	for _, tc := range []struct {
		fail             string
		previous, remove bool
	}{
		{"create", false, false}, {"create", true, false}, {"start", true, true}, {"exec", true, true},
	} {
		var old hosted
		if tc.previous {
			old.ID = p.ID
		}
		var calls []string
		failed := false
		run := func(args ...string) error {
			calls = append(calls, strings.Join(args[1:], " "))
			if args[1] == tc.fail && !failed {
				failed = true
				return errors.New("rejected")
			}
			return nil
		}
		if startRuntime(run, p, old) == nil || !failed {
			t.Fatal("did not fail")
		}
		name := container(hosted{ID: p.ID})
		if strings.Contains(strings.Join(calls, "\n"), "rm -f "+name) != tc.remove {
			t.Fatalf("incorrect cleanup: %v", calls)
		}
		if tc.previous && (calls[len(calls)-2] != "rename "+name+"-previous "+name || calls[len(calls)-1] != "start "+name) {
			t.Fatalf("missing rollback: %v", calls)
		}
	}
}

func TestHostingNativeGatewayCheck(t *testing.T) {
	for _, flag := range []string{"-T", "-t"} {
		cmd := hostCmd(t.Context(), "/usr/sbin/nginx", flag)
		args := strings.Join(cmd.Args, " ")
		if cmd.Path != "/usr/bin/systemd-run" || !strings.Contains(args, "--pipe") || !strings.Contains(args, "RuntimeMaxSec=30") || !strings.HasSuffix(args, " /usr/sbin/nginx "+flag) {
			t.Fatal(args)
		}
	}
	if cmd := hostCmd(t.Context(), docker, "image", "inspect", "example"); cmd.Path != docker {
		t.Fatal("unrelated command delegated")
	}
}

func TestHostingCertificateRollback(t *testing.T) {
	for _, nextKey := range []string{"oldKey", "newKey"} {
		t.Run(nextKey, func(t *testing.T) {
			dir := t.TempDir()
			for file, value := range map[string]string{"private.pem": "oldKey", "chain.pem": "oldChain"} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(value), 0600); err != nil {
					t.Fatal(err)
				}
			}
			check := func(key, chain string) {
				t.Helper()
				for file, want := range map[string]string{"private.pem": key, "chain.pem": chain} {
					got, err := os.ReadFile(filepath.Join(dir, file))
					if err != nil || string(got) != want {
						t.Fatalf("incorrect %s during reload: %v", file, err)
					}
				}
			}
			rejected := errors.New("reload rejected")
			restored := false
			err := replaceActivePair(dir, nextKey, "newChain", func() error {
				check(nextKey, "newChain")
				return rejected
			}, func() error {
				check("oldKey", "oldChain")
				restored = true
				return nil
			})
			if !errors.Is(err, rejected) || !restored {
				t.Fatal("previous pair not restored")
			}
			check("oldKey", "oldChain")
			if err = replaceActivePair(dir, nextKey, "newChain", func() error { return nil }, func() error { t.Fatal("unexpected rollback"); return nil }); err != nil {
				t.Fatal(err)
			}
			check(nextKey, "newChain")
		})
	}
}
