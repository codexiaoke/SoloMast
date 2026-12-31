package hostagent

import (
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"

	proto "solomast/internal/platform/deviceproto"
)

func TestStaleFileRequests(t *testing.T) {
	for _, mode := range []HostingMode{"", HostingModeRestricted, HostingModeFull} {
		target := "/"
		if mode == HostingModeFull {
			target = "relative"
		}
		if perform(t.Context(), proto.Frame{Action: "files", Target: target}, &proto.Frame{}, PolicySnapshot{HostingMode: mode}) == nil {
			t.Fatal("a stale request crossed hosting scopes")
		}
	}
}

func TestStalePrivileges(t *testing.T) {
	privileged := PolicySnapshot{HostingMode: HostingModeFull, RootAccess: true, PrivilegeMode: PrivilegePersistent}
	if !privileged.administrative() || privileged.terminalPath() == (PolicySnapshot{}).terminalPath() {
		t.Fatal("wrong terminal socket")
	}
	for _, policy := range []PolicySnapshot{
		{HostingMode: HostingModeFull, PrivilegeMode: PrivilegePersistent},
		{HostingMode: HostingModeRestricted, RootAccess: true, PrivilegeMode: PrivilegePersistent},
		{HostingMode: HostingModeFull, RootAccess: true, PrivilegeMode: PrivilegeNone},
	} {
		if policy.administrative() {
			t.Fatal("implicit root")
		}
		if err := perform(t.Context(), proto.Frame{Action: "files", Target: "/", RootAccess: true}, &proto.Frame{}, policy); err != errDenied {
			t.Fatal("accepted unexpected root flag", err)
		}
	}
	for _, action := range []string{"files", "save", "stop"} {
		if err := perform(t.Context(), proto.Frame{Action: action, Target: "/"}, &proto.Frame{}, privileged); err != errDenied {
			t.Fatal("accepted stale ordinary request", err)
		}
	}
}

func TestHostingLocalPolicy(t *testing.T) {
	for _, policy := range []PolicySnapshot{{HostingMode: HostingModeRestricted, AllowApps: true}, {HostingMode: HostingModeFull, PrivilegeMode: PrivilegePersistent, RootAccess: true}} {
		for _, action := range []string{"hosting", "drift"} {
			if e := perform(t.Context(), proto.Frame{Action: action, RootAccess: true}, &proto.Frame{}, policy); e != errDenied {
				t.Fatalf("%s requires a local application grant", action)
			}
		}
	}
}

func TestProcessInventory(t *testing.T) {
	var out proto.Frame
	if err := perform(t.Context(), proto.Frame{Action: "processes"}, &out, PolicySnapshot{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range out.Rows {
		if row.Value == strconv.Itoa(os.Getpid()) && row.Name != "" {
			return
		}
	}
	t.Fatal("procps did not return the current process")
}

func TestPortInventory(t *testing.T) {
	t.Setenv("PATH", "/usr/bin:/usr/sbin:/bin:/sbin")
	if _, err := exec.LookPath("ss"); err != nil {
		t.Skip("iproute is not installed")
	}
	// Device services can have a restricted PATH even when ss is installed under sbin.
	t.Setenv("PATH", t.TempDir())
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	var out proto.Frame
	if err := perform(t.Context(), proto.Frame{Action: "ports"}, &out, PolicySnapshot{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range out.Rows {
		if row.Value == "TCP" && row.Name == listener.Addr().String() {
			return
		}
	}
	t.Fatal("ss did not return the test listener")
}
