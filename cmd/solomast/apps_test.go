package main

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"solomast/internal/appstore"
)

func TestBuildApplicationIndex(t *testing.T) {
	var buf bytes.Buffer
	if err := runApps([]string{"index", "../../examples/app-store"}, &buf); err != nil {
		t.Fatal(err)
	}
	var index struct {
		Releases []appstore.Release `json:"releases"`
	}
	if err := json.Unmarshal(buf.Bytes(), &index); err != nil || len(index.Releases) != 1 {
		t.Fatal("invalid example index", err)
	}
	r := index.Releases[0]
	if r.App != "web" || r.MemoryMB != 64 || len(r.Parameters) != 1 || r.Parameters[0].Default != "8080" || r.Parameters[0].Options == nil {
		t.Fatal("invalid field definitions")
	}
}

func TestRejectInvalidApplicationRepository(t *testing.T) {
	for _, manifest := range []string{"versions: ['../other']", "versions: ['1']\nunknown: true", "versions: []"} {
		root := t.TempDir()
		if err := os.MkdirAll(root+"/stacks/demo", 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(root+"/stacks/demo/app.yaml", []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := runApps([]string{"index", root}, &buf); err == nil || buf.Len() != 0 {
			t.Fatal("published a partial catalog")
		}
	}
}
