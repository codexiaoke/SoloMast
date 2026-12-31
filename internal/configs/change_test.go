package configs

import (
	"solomast/internal/platform/id"
	"testing"
)

func TestTemplates(t *testing.T) {
	for _, tc := range []struct {
		format, content string
		valid           bool
	}{
		{"yaml", "db:\n  password: ${secret.db}", true}, {"properties", "db.password=${secret.db}", true},
		{"json", `{"log":"info"}`, true}, {"toml", "[web]\nport=8080", true}, {"env", "PORT=0\nOPEN=false", true},
		{"variable", "", true}, {"yaml", "a: [", false}, {"json", "{", false}, {"toml", "[", false},
		{"env", "NAME=1\nNAME=2", false}, {"json", `{"db":{"password":"bad"}}`, false},
		{"env", "API_KEY=bad", false}, {"properties", "db.password=bad", false},
		{"variable", "postgres://admin:bad@localhost", false},
	} {
		t.Run(tc.format, func(t *testing.T) {
			if err := validate(Entry{Format: tc.format, Content: tc.content, ProjectID: "p", Name: "DATA"}); (err == nil) != tc.valid {
				t.Fatalf("validation mismatch: %v", err)
			}
		})
	}
}

func TestInheritanceAndScope(t *testing.T) {
	e := Entry{ProjectID: "p", Name: "FLAG", Format: "variable", Content: "false"}
	test := e
	test.Environment = "test"
	test.Content = "0"
	target := Target{ProjectID: "p", Environment: "test", ID: "api"}
	rows := []Revision{{Entry: test, Revision: 1}, {Entry: e, Revision: 1}}
	_, files := Resolve(target, rows)
	if len(files) != 1 || files[0].Content != "0" {
		t.Fatal("zero lost")
	}
	idx := Index{Entries: rows, Targets: []Target{target, {ProjectID: "p", Environment: "prod", ID: "web"}}}
	a := Actor{Agent: id.NewAgent()}
	e.Content = "true"
	p, err := Plan(a, Change{Entry: e, Action: "preview", BaseRevision: 1}, idx)
	if err != nil || !p.Approval || p.Impacts[0].Changed || !p.Impacts[1].Changed {
		t.Fatal(p, err)
	}
	test.ServiceID = "api"
	idx.Entries = append(rows, Revision{Entry: Entry{Format: "policy", Name: "agents.directWrites", Content: "true", ProjectID: "p", Environment: "test", ServiceID: "api"}})
	test.Content = "1"
	p, err = Plan(a, Change{Entry: test, Action: "preview"}, idx)
	if err != nil || p.Approval {
		t.Fatal(p, err)
	}
	if _, err = Plan(a, Change{Entry: idx.Entries[2].Entry, Action: "preview"}, idx); err == nil {
		t.Fatal("agent policy escalation")
	}
}
