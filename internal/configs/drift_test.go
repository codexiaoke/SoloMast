package configs

import (
	"strings"
	"testing"
	"time"

	"solomast/internal/platform/driftprobe"
	"solomast/internal/platform/id"
)

func TestDriftMaintenanceWindow(t *testing.T) {
	item := DriftItem{Reading: driftprobe.Reading{Kind: "docker", Actual: "no"}, Expected: "always", Revision: 2}
	for _, tc := range []struct {
		start, end, hour int
		due              bool
	}{
		{22, 6, 13, false}, {22, 6, 14, true}, {22, 6, 21, true}, {22, 6, 22, false}, {8, 12, 0, true}, {8, 12, 4, false}, {0, 24, 18, true},
	} {
		if err := item.decide(DriftChange{Action: "policy", Revision: 2, Policy: "auto", StartHour: tc.start, EndHour: tc.end}); err != nil {
			t.Fatal(err)
		}
		if item.due(time.Date(2026, 1, 1, tc.hour, 0, 0, 0, time.UTC)) != tc.due {
			t.Error(tc)
		}
	}
	for _, c := range []DriftChange{
		{Action: "policy", Revision: 2, Policy: "auto", StartHour: 0, EndHour: 0},
		{Action: "policy", Revision: 2, Policy: "auto", StartHour: 16, EndHour: 16},
		{Action: "policy", Revision: 2, Policy: "auto", StartHour: -1, EndHour: 24},
		{Action: "policy", Revision: 2, Policy: "force"},
		{Action: "adopt", Revision: 1},
	} {
		if item.decide(c) == nil {
			t.Fatal("accepted", c)
		}
	}
	item.Policy = "observe"
	if item.decide(DriftChange{Revision: 2, Action: "restore"}) == nil {
		t.Fatal("observation wrote a device setting")
	}
	item.Reading.Kind = "nginx"
	if item.decide(DriftChange{Revision: 2, Action: "policy", Policy: "auto", EndHour: 24}) == nil {
		t.Fatal("automatic file write")
	}
}

func TestDriftPinsDeploymentAndIdentity(t *testing.T) {
	owner := id.NewAppInstance()
	r := driftprobe.Reading{Kind: "docker", Name: "db", Actual: "no", Key: strings.Repeat("a", 64), Owner: owner, Service: "db"}
	src := DriftSource{Kind: "docker", Revision: 1, Expected: "always"}
	var h DriftHost
	now := time.Now()
	sample := func() {
		now = now.Add(time.Minute)
		h.reconcile(driftprobe.Report{Items: []driftprobe.Reading{r}}, map[string]DriftSource{owner + "/db": src}, now)
	}
	sample()
	i := &h.Items[0]
	rev := i.Revision
	sample()
	if i.Revision != rev || len(i.History) != 1 || !i.CheckedAt.Equal(now) {
		t.Fatal("duplicate change")
	}
	i.Policy = "auto"
	src.Protected = true
	sample()
	if i.due(now) || i.Writable() || i.decide(DriftChange{Revision: i.Revision, Action: "adopt"}) == nil {
		t.Fatal("protected resource")
	}
	src.Protected = false
	src.Revision = 2
	src.Expected = "unless-stopped"
	sample()
	if i.Policy != "assist" || i.Expected != src.Expected || i.Version != 2 {
		t.Fatal(i)
	}
	i.Policy = "auto"
	r.Key = strings.Repeat("b", 64)
	sample()
	if len(h.Items) != 2 || !h.Items[0].Pending || h.Items[1].Policy != "assist" || h.Items[0].ID == h.Items[1].ID {
		t.Fatal("reused container authorization")
	}
	r.Actual = src.Expected
	sample()
	if h.Items[1].State() != "matched" {
		t.Fatal("self recovery")
	}
}
