package helper

import (
	"strings"
	"testing"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

func TestRelayLocalGrant(t *testing.T) {
	in := proto.Frame{RootAccess: true, Destination: "install", Target: "edge", Content: id.NewWorkspace().String(), Payload: id.NewDevice().String()}
	settings := "SOLOMAST_MESH_NODE=edge\nSOLOMAST_MESH_DEVICE_ID=" + in.Payload + "\nSOLOMAST_MESH_WORKSPACE_ID=" + in.Content + "\n"
	if !approvesRelay(in, settings) {
		t.Fatal("valid grant rejected")
	}
	for _, raw := range []string{"", settings + settings, settings + "SOLOMAST_MESH_NODE=override", strings.ReplaceAll(settings, in.Payload, id.NewDevice().String()), strings.ReplaceAll(settings, in.Content, id.NewWorkspace().String()), "DATA=abc\\\n" + settings} {
		if approvesRelay(in, raw) {
			t.Fatal("invalid grant accepted")
		}
	}
	in.RootAccess = false
	if approvesRelay(in, settings) {
		t.Fatal("requires persistent administration")
	}
}
