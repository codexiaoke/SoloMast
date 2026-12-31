package topology

import (
	"context"
	"strings"
	"testing"

	"solomast/internal/platform/id"
)

type testStore struct{ written Change }

func (s *testStore) Read(context.Context, Actor, string) (Snapshot, error) {
	return Snapshot{Nodes: []Node{{ID: "here", Kind: "device", State: "offline"}, {ID: "away", Kind: "device", State: "offline"}, {ID: "app", Kind: "app", State: "running"}}}, nil
}
func (s *testStore) Write(_ context.Context, _ Actor, c Change) error { s.written = c; return nil }

func TestTopologyLiveStatus(t *testing.T) {
	a := Actor{Workspace: id.NewWorkspace()}
	s := Service{Store: &testStore{}, Online: func(w, d string) bool { return w == a.Workspace.String() && d == "here" }}
	g, err := s.Read(t.Context(), a, "away")
	if err != nil || g.Nodes[0].State != "online" || g.Nodes[1].State != "offline" || g.Nodes[2].State != "running" {
		t.Fatal(g, err)
	}
}

func TestTopologyManualInputs(t *testing.T) {
	store := &testStore{}
	s := Service{Store: store}
	for _, c := range []Change{
		{Action: "delete"}, {Action: "unlink"}, {Action: "forget"},
		{Action: "register", Kind: "device", Label: "Fake host"},
		{Action: "register", Kind: "external", Label: " \n "},
		{Action: "register", Kind: "database", Label: strings.Repeat("长", 101)},
		{Action: "link", Consumer: "a", Provider: "a", Relation: "requires"},
		{Action: "link", Consumer: "a", Provider: "b", Relation: "runsOn"},
	} {
		if _, err := s.Change(t.Context(), Actor{}, c); err == nil || store.written.Action != "" {
			t.Fatalf("accepted %+v", c)
		}
	}
	if key, err := s.Change(t.Context(), Actor{}, Change{Action: "register", Kind: "storage", ID: "override", Label: "  NAS "}); err != nil || !strings.HasPrefix(key, "res_") || store.written.Label != "NAS" {
		t.Fatal(key, err)
	}
}
