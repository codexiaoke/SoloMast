package appstore

import (
	"strings"
	"testing"
)

func TestCatalog(t *testing.T) {
	s, err := official()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Releases) < 8 {
		t.Fatal("catalog incomplete")
	}
	for _, r := range s.Releases {
		p, raw, err := render(r, r.Compose, nil, nil)
		if err != nil || len(p.Services) == 0 || strings.Contains(raw, "${") {
			t.Fatal(r.App, err)
		}
	}
}
func TestCatalogRejectsUnsafeInput(t *testing.T) {
	for _, raw := range []string{"services: {db: {image: 'redis:7', privileged: true}}", "services: {db: {image: 'redis:7', environment: {PASSWORD: 'abc'}}}", "services: {db: {image: 'redis:7', environment: {PASSWORD: '${PASSWORD:-abc}'}}}"} {
		r := Release{Compose: raw}
		if r.prepare() == nil {
			t.Fatal("unsafe template")
		}
	}
}

func TestEnvironmentListAndRequiredPort(t *testing.T) {
	r := Release{Compose: "services:\n  app:\n    image: redis:7\n    command: redis-server\n    environment: [\"REDIS_PASSWORD=${PASSWORD}\"]\n    ports: [\"127.0.0.1:${PORT}:6379\"]"}
	if err := r.prepare(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := render(r, r.Compose, nil, nil); err == nil {
		t.Fatal("missing required port")
	}
	plan, _, err := render(r, r.Compose, map[string]string{"PORT": "7777"}, nil)
	if err != nil || !strings.Contains(plan.Content, "SM_REDACTED_PASSWORD") {
		t.Fatalf("unexpected preview: %v", err)
	}
	for _, key := range []string{"HOME", "REDIS_PASSWORD=literal"} {
		r = Release{Compose: "services: {db: {image: 'redis:7', environment: ['" + key + "']}}"}
		if r.prepare() == nil {
			t.Fatal("unsafe environment")
		}
	}
}

func TestDetachedVersion(t *testing.T) {
	current := Release{App: "cache", Version: "2", Compose: "current"}
	old := Release{App: "cache", Version: "1", Compose: "original"}
	i := Instance{Generation: 3, SourceID: "catalog", SourceName: "Detached", App: current.App, Current: Revision{Release: current}}
	sources := []Source{{ID: "catalog", Name: "Detached", Releases: []Release{current}}, {ID: "catalog", Name: "Detached", Releases: []Release{old}}}
	if err := selectRelease(&i, Change{Version: "1", Compose: "local"}, sources); err != nil || i.Current.Release.Compose != "original" || i.Current.Compose != "local" {
		t.Fatal("historical release unavailable", err)
	}
}

func TestCatalogRejectsDisguisedCredentialDefaults(t *testing.T) {
	for _, raw := range []string{
		"services: {db: {image: 'redis:7', environment: {PASSWORD: '${VALUE:-inline}'}}}",
		"services: {db: {image: 'redis:7', environment: {PASSWORD: '${PASSWORD}', ADMIN_PASSWORD: '${PASSWORD:-inline}'}}}",
		"services: {db: {image: 'redis:7', environment: {DATABASE_URL: 'postgres://user:pass@database:5432'}}}",
	} {
		release := Release{Compose: raw}
		if release.prepare() == nil {
			t.Errorf("inline secret was accepted")
		}
	}
}
