package gitexec_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/id"
)

func TestInsightsAndEmptyRepository(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "storage")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatalf("initialize storage: %v", err)
	}
	storage, err := gitexec.Open(ctx, root)
	if err != nil {
		t.Fatalf("open storage: %v", err)
	}

	emptyRepo := delivery.Repository{
		ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(),
		Name: "empty-repo", DefaultBranch: "main", State: "provisioning",
	}
	if err := storage.Prepare(ctx, emptyRepo); err != nil {
		t.Fatalf("prepare empty repo: %v", err)
	}
	emptyRepo.State = "ready"
	emptyInsights, err := storage.Insights(ctx, emptyRepo, "")
	if err != nil {
		t.Fatalf("empty insights: %v", err)
	}
	if emptyInsights.CommitCount != 0 || len(emptyInsights.Languages) != 0 || len(emptyInsights.Contributors) != 0 {
		t.Fatalf("expected empty insights, got %+v", emptyInsights)
	}

	repo := delivery.Repository{
		ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(),
		Name: "sample-insights", DefaultBranch: "main", State: "provisioning",
		InitReadme: true, LicenseTemplate: "mit",
	}
	if err := storage.Prepare(ctx, repo); err != nil {
		t.Fatalf("prepare repo: %v", err)
	}
	repo.State = "ready"

	head, err := storage.ResolveCommit(ctx, repo, "main")
	if err != nil {
		t.Fatalf("resolve initial commit: %v", err)
	}

	alice := delivery.CommitIdentity{Name: "Alice", Email: "alice@example.com", When: time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)}
	bob := delivery.CommitIdentity{Name: "Bob", Email: "bob@example.com", When: time.Date(2026, 2, 2, 10, 0, 0, 0, time.UTC)}

	res1, err := storage.ApplyWebCommit(ctx, repo, delivery.WebCommitRequest{
		Branch:          "main",
		ExpectedHeadOID: head,
		Message:         "add core sources and governance docs",
		Author:          alice,
		Committer:       alice,
		Operations: []delivery.FileOperation{
			createFile("cmd/main.go", "package main\n\nfunc main() {\n\tprintln(\"hello solomast\")\n}\n"),
			createFile("web/app.tsx", "export function App() { return <div>SoloMast</div>; }\n"),
			createFile("node_modules/ignored.js", "/* vendored bundle should not count */ "+strings.Repeat("x", 5000)),
			createFile("CONTRIBUTING.md", "# Contributing\n"),
			createFile("SECURITY.md", "# Security Policy\n"),
			createFile("CODE_OF_CONDUCT.md", "# Code of Conduct\n"),
		},
	})
	if err != nil {
		t.Fatalf("commit alice: %v", err)
	}

	if _, err := storage.ApplyWebCommit(ctx, repo, delivery.WebCommitRequest{
		Branch:          "main",
		ExpectedHeadOID: res1.CommitOID,
		Message:         "add css styles",
		Author:          bob,
		Committer:       bob,
		Operations: []delivery.FileOperation{
			createFile("web/theme.css", ":root { --accent: #3178c6; }\n"),
		},
	}); err != nil {
		t.Fatalf("commit bob: %v", err)
	}

	got, err := storage.Insights(ctx, repo, "main")
	if err != nil {
		t.Fatalf("insights: %v", err)
	}
	if got.CommitCount != 3 || got.CommitCountCapped {
		t.Fatalf("expected 3 commits, got %d (capped=%v)", got.CommitCount, got.CommitCountCapped)
	}
	if got.Community.ReadmePath != "README.md" ||
		got.Community.LicensePath != "LICENSE" ||
		got.Community.LicenseName != "MIT License" ||
		got.Community.ContributingPath != "CONTRIBUTING.md" ||
		got.Community.SecurityPath != "SECURITY.md" ||
		got.Community.CodeOfConductPath != "CODE_OF_CONDUCT.md" {
		t.Fatalf("unexpected community profile: %+v", got.Community)
	}
	if len(got.Languages) != 3 {
		t.Fatalf("expected 3 languages (excluding node_modules and markdown), got %+v", got.Languages)
	}
	for _, l := range got.Languages {
		if l.Name == "JavaScript" {
			t.Fatalf("vendored node_modules JS should be excluded: %+v", got.Languages)
		}
	}
	if got.ContributorCount < 2 || len(got.Contributors) < 2 {
		t.Fatalf("expected at least 2 contributors, got %+v", got.Contributors)
	}
}
