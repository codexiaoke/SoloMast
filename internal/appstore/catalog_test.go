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
