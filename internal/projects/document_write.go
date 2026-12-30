package projects

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// DocumentChange accepts a new source or a patch against a specific revision.
type DocumentChange struct {
	DocumentID  string             `json:"documentId"`
	BaseVersion int32              `json:"baseVersion"`
	Path        string             `json:"path"`
	Repository  string             `json:"repository"`
	Commit      string             `json:"commit"`
	Title       string             `json:"title"`
	Category    string             `json:"category"`
	Status      string             `json:"status"`
	Summary     string             `json:"summary"`
	Decision    string             `json:"decision"`
	Markdown    *string            `json:"markdown"`
	Sections    *[]DocumentSection `json:"sections"`
	WorkItemIDs *[]string          `json:"workItemIds"`
}

var commitPattern = regexp.MustCompile("^[0-9a-f]{40}([0-9a-f]{24})?$")
var headingPattern = regexp.MustCompile("^ {0,3}#{1,6}[ \t]+[^ \t]")

func validDocStatus(status, decision string) bool {
	switch status {
	case "draft", "discussion", "review", "archived":
		return decision == ""
	case "confirmed":
		return strings.TrimSpace(decision) != "" && len(decision) <= 2000
	default:
		return false
	}
}

// DocumentRepositories lists credential-free repository identities for a sync preflight.
func (s *Service) DocumentRepositories(ctx context.Context, scope ProjectScope) ([]string, error) {
	project, err := s.GetProject(ctx, scope.ActorID, scope.WorkspaceID, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	return documentRepositories(ctx, s.store, project)
}

func documentRepositories(ctx context.Context, tx Tx, project Project) ([]string, error) {
	sources, err := tx.ListProjectSources(ctx, project.WorkspaceID, project.ID)
	if err != nil {
		return nil, err
	}
	repos := []string{}
	add := func(raw string) {
		repo := NormalizeLocator(ProjectSourceGitRepo, raw)
		if repo != "" && len(repo) <= 512 && !strings.ContainsAny(repo, "@?#\\") && strings.IndexFunc(repo, unicode.IsControl) < 0 && !slices.Contains(repos, repo) {
			repos = append(repos, repo)
		}
	}
	add(project.RepoURL)
	for _, src := range sources {
		if src.Kind == ProjectSourceGitRepo {
			add(src.Locator)
		}
	}
	return repos, nil
}

func validDocPath(name string) bool {
	return name != "" && len(name) <= 480 && path.Clean(name) == name && !path.IsAbs(name) && !strings.HasPrefix(name, "../") &&
		!strings.ContainsAny(name, "\\:?#") && strings.IndexFunc(name, unicode.IsControl) < 0 && strings.EqualFold(path.Ext(name), ".md")
}

// SaveDocument appends one revision without replacing prior decisions or reviews.
func (s *Service) SaveDocument(ctx context.Context, scope ProjectScope, change DocumentChange) (DocumentHeader, error) {
	var saved DocumentHeader
	err := writeProjectRecord(ctx, s, scope, "document.revised", func(tx Tx, project Project) (id.DocumentID, int32, error) {
		next, err := prepareRevision(ctx, tx, project, scope, change)
		if err != nil {
			return "", 0, err
		}
		if err := checkDocumentLinks(ctx, tx, scope, &next); err != nil {
			return "", 0, err
		}
		row, err := tx.InsertDocumentVersion(ctx, scope, next)
		saved = row.Info
		return saved.ID, saved.Version, err
	})
	return saved, err
}

func prepareRevision(ctx context.Context, tx Tx, project Project, scope ProjectScope, c DocumentChange) (DocumentVersion, error) {
	var next DocumentVersion
	h := &next.Info
	if c.DocumentID == "" {
		if c.BaseVersion != 0 || !validDocPath(c.Path) || c.Markdown == nil {
			return next, invalidDocument("Use a relative .md path and Markdown for a new document.")
		}
		h.ID, h.Path, h.Repository = id.NewDocument(), c.Path, NormalizeLocator(ProjectSourceGitRepo, c.Repository)
		if c.Repository != "" && h.Repository == "" {
			return next, invalidDocument("Invalid repository.")
		}
		h.Status, h.Category = "draft", "其他文档"
		h.Title = strings.TrimSuffix(path.Base(h.Path), path.Ext(h.Path))
		next.Sections = []DocumentSection{}
	} else {
		doc, err := id.ParseDocument(c.DocumentID)
		if err != nil {
			return next, invalidDocument("Invalid documentId.")
		}
		next, err = tx.DocumentVersion(ctx, scope, doc, 0)
		if err != nil {
			return next, err
		}
		if h.Version != c.BaseVersion {
			return next, apperr.Conflict("DOCUMENT_CONFLICT", "Read the latest revision before saving.")
		}
		if (c.Path != "" && c.Path != h.Path) || (c.Repository != "" && NormalizeLocator(ProjectSourceGitRepo, c.Repository) != h.Repository) {
			return next, invalidDocument("Document source cannot be changed.")
		}
	}
	if h.Repository != "" {
		repos, err := documentRepositories(ctx, tx, project)
		if err != nil {
			return next, err
		}
		if !slices.Contains(repos, h.Repository) {
			return next, apperr.Forbidden("UNBOUND_REPOSITORY", "Repository is not registered for this project.")
		}
	}
	if h.Repository != "" && c.Markdown != nil {
		if !commitPattern.MatchString(c.Commit) || h.Commit == c.Commit && next.Markdown != *c.Markdown {
			return next, invalidDocument("A Git snapshot needs the full commit ID matching the Markdown.")
		}
		h.Commit = c.Commit
	} else if h.Repository != "" && c.Status == "archived" && commitPattern.MatchString(c.Commit) {
		h.Commit = c.Commit
	} else if c.Commit != "" {
		return next, invalidDocument("Commit requires a Git Markdown snapshot.")
	}
	if c.Markdown != nil && *c.Markdown != next.Markdown {
		// A line number or a developer's decision is only meaningful for the text they saw.
		next.Markdown = *c.Markdown
		next.Sections = []DocumentSection{}
		h.Status, h.Decision = "draft", ""
	}
	if c.Title != "" {
		h.Title = strings.TrimSpace(c.Title)
	}
	if c.Category != "" {
		h.Category = strings.TrimSpace(c.Category)
	}
	if c.Status != "" {
		h.Status, h.Decision = c.Status, strings.TrimSpace(c.Decision)
	} else if c.Decision != "" {
		return next, invalidDocument("A decision requires confirmed status.")
	}
	if c.Sections != nil {
		next.Sections = *c.Sections
	}
	if c.WorkItemIDs != nil {
		h.WorkItemIDs = *c.WorkItemIDs
	}
	h.Summary = strings.TrimSpace(c.Summary)
	h.Version++
	if !validDocStatus(h.Status, h.Decision) || h.Title == "" || len(h.Title) > 500 || h.Category == "" || len(h.Category) > 100 || len(h.Summary) > 1000 || h.Summary == "" ||
		len(next.Markdown) > 768*1024 || strings.TrimSpace(next.Markdown) == "" || strings.ContainsRune(next.Markdown, 0) {
		return next, invalidDocument("Check title, category, change summary, status and Markdown (1-786432 bytes). Confirmed status requires the developer's decision.")
	}
	return next, nil
}

func documentHeadings(markdown string) map[int32]bool {
	headings := map[int32]bool{}
	var fence string
	var n int32
	for line := range strings.SplitSeq(markdown, "\n") {
		n++
		text := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(text, fence) && strings.Trim(text, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~") {
			fence = text[:len(text)-len(strings.TrimLeft(text, text[:1]))]
		} else if headingPattern.MatchString(line) {
			headings[n] = true
		}
	}
	return headings
}

func checkDocumentLinks(ctx context.Context, tx Tx, scope ProjectScope, next *DocumentVersion) error {
	if len(next.Sections) > 500 {
		return invalidDocument("Too many section annotations.")
	}
	lines := documentHeadings(next.Markdown)
	links := slices.Clone(next.Info.WorkItemIDs)
	for i, section := range next.Sections {
		if !lines[section.Line] || !validDocStatus(section.Status, section.Decision) {
			return invalidDocument("Each section needs a distinct Markdown heading line and valid status.")
		}
		delete(lines, section.Line)
		if section.WorkItemIDs == nil {
			next.Sections[i].WorkItemIDs = []string{}
		}
		links = append(links, section.WorkItemIDs...)
	}
	if len(links) > 100 {
		return invalidDocument("At most 100 work item links are allowed per revision.")
	}
	_, err := linkedProjectTasks(ctx, tx, scope, links)
	return err
}

// ReviewDocument records an opinion or a separate attributed resolution on the exact revision.
func (s *Service) ReviewDocument(ctx context.Context, scope ProjectScope, doc id.DocumentID, review DocumentReview) (DocumentReview, error) {
	var saved DocumentReview
	err := writeProjectRecord(ctx, s, scope, "document.reviewed", func(tx Tx, _ Project) (id.DocumentID, int32, error) {
		if doc == "" || review.Version < 1 {
			return "", 0, invalidDocument("A specific document revision is required.")
		}
		if review.ID == "" {
			if strings.TrimSpace(review.Body) == "" || len(review.Body) > 5000 || review.Status != "" || review.Resolution != "" {
				return "", 0, invalidDocument("New reviews require an opinion without a resolution.")
			}
			snapshot, err := tx.DocumentVersion(ctx, scope, doc, review.Version)
			if err != nil {
				return "", 0, err
			}
			if review.Line != 0 && !documentHeadings(snapshot.Markdown)[review.Line] {
				return "", 0, invalidDocument("Review line must identify a heading.")
			}
		} else if !slices.Contains([]string{"accepted", "declined", "deferred"}, review.Status) || strings.TrimSpace(review.Resolution) == "" || len(review.Resolution) > 2000 || review.Body != "" || review.Line != 0 {
			return "", 0, invalidDocument("Record the developer's decision and reason without replacing the review.")
		}
		var err error
		saved, err = tx.SaveDocumentReview(ctx, scope, doc, review)
		return doc, review.Version, err
	})
	return saved, err
}
