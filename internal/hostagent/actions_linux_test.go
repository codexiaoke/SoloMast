package hostagent

import (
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
