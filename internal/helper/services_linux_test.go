package helper

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"

	proto "solomast/internal/platform/deviceproto"
)

func TestRejectedOperationIsNotAnExecutorFailure(t *testing.T) {
	for _, action := range []string{"files", "save", "restart"} {
		in := proto.Frame{ID: "request", Action: action, RootAccess: true, Target: "/proc", Content: "private"}
		var buf bytes.Buffer
		if err := replyToDevice(t.Context(), &buf, in, true); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		var got proto.Frame
		if err := json.NewDecoder(&buf).Decode(&got); err != nil {
			t.Fatal(err)
		}
		want := proto.Frame{ID: in.ID, Kind: "result", Error: "rejected"}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Fatalf("%s (-want +got): %s", action, diff)
		}
	}
}

func TestServiceAllowlist(t *testing.T) {
	for _, test := range []struct {
		verb, name string
		allow      bool
	}{{"restart", "sample.service", true}, {"enable", "sample.service", false}, {"start", "ssh.service", false}, {"start", "--help.service", false}, {"stop", "*.service", false}} {
		if serviceAllowed(test.verb, test.name, "sample.service --help.service *.service", false) != test.allow {
			t.Fatal(test)
		}
	}
}

func TestRootGrant(t *testing.T) {
	const full = "SOLOMAST_HOSTING=full\n"
	const root = "SOLOMAST_ROOT=1\n"
	const term = "SOLOMAST_TERMINAL=1\n"
	for _, tc := range []struct {
		settings              string
		admin, console, allow bool
	}{
		{full + term, true, true, false},
		{full, false, false, true},
		{full + root, true, true, false},
		{full + root, true, false, true},
		{full + root + term, true, true, true},
		{full + root + term, false, false, false},
		{"SOLOMAST_HOSTING=restricted\n" + root + term, true, true, false},
		{full + root + term + root, true, true, false},
		{full + root + "SOLOMAST_TERMINAL=0", true, true, false},
	} {
		if localGrant(tc.settings, tc.admin, tc.console) != tc.allow {
			t.Fatal(tc)
		}
	}
}

func TestAdministrativeServices(t *testing.T) {
	for _, name := range []string{"ssh.service", "docker.service", "postgresql@17-solomast.service"} {
		if !serviceAllowed("restart", name, "", true) {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"--help.service", "ss*.service", "x@.service", "../a.service", "a.timer", "one two.service", "example.service\n"} {
		if serviceAllowed("start", name, "", true) {
			t.Fatal(name)
		}
	}
	if serviceAllowed("enable", "ssh.service", "", true) {
		t.Fatal("unexpected service verb")
	}
	if devicePeer() {
		t.Fatal("test process admitted as daemon")
	}
}
