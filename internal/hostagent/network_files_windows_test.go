package hostagent

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsGrantACL(t *testing.T) {
	g := testGrant(t)
	s := &LocalControlServer{stateDir: t.TempDir()}
	if err := s.installGrant(g); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.networkProfile(g.InstanceID, g.PanelURL); !ok {
		t.Fatal("owner cannot read the new grant")
	}
	path := filepath.Join(s.stateDir, "network-grants", "mesh-"+g.InstanceID+".json")
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FR;;;WD)(A;;FA;;;SY)")
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(path); err != nil {
		t.Fatal("test requires a readable grant", err)
	}
	if _, ok := s.networkProfile(g.InstanceID, g.PanelURL); ok {
		t.Fatal("accepted a grant readable by everyone")
	}
}
