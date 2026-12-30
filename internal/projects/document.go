package projects

import (
	"context"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// DocumentHeader describes a version without fetching its Markdown.
type DocumentHeader struct {
	ID          id.DocumentID `json:"id"`
	Version     int32         `json:"version"`
	Path        string        `json:"path"`
	Repository  string        `json:"repository"`
	Commit      string        `json:"commit"`
	Title       string        `json:"title"`
	Category    string        `json:"category"`
	Status      string        `json:"status"`
	Summary     string        `json:"summary"`
	Decision    string        `json:"decision"`
	AgentID     id.AgentID    `json:"agentId"`
	AgentName   string        `json:"agentName"`
	CreatedAt   time.Time     `json:"createdAt"`
	WorkItemIDs []string      `json:"workItemIds"`
}

// DocumentSection attaches discussion and execution context to a heading in a single revision.
type DocumentSection struct {
	Line        int32    `json:"line"`
	Status      string   `json:"status"`
	Decision    string   `json:"decision"`
	WorkItemIDs []string `json:"workItemIds"`
}

// DocumentReview records an attributed opinion on the full revision or a heading.
type DocumentReview struct {
	ID         id.DocumentReviewID `json:"id"`
	Version    int32               `json:"version"`
	Line       int32               `json:"line"`
	Body       string              `json:"body"`
	AgentID    id.AgentID          `json:"agentId"`
	AgentName  string              `json:"agentName"`
	CreatedAt  time.Time           `json:"createdAt"`
	Status     string              `json:"status"`
	Resolution string              `json:"resolution"`
	ResolvedBy string              `json:"resolvedBy"`
}

// DocumentVersion is an immutable snapshot, with no implicit access to a repository.
type DocumentVersion struct {
	Info     DocumentHeader    `json:"info"`
	Markdown string            `json:"markdown"`
	Sections []DocumentSection `json:"sections"`
}

// DocumentDetail includes revision-specific content and the version index for the reader.
type DocumentDetail struct {
	DocumentVersion
	History []DocumentHeader `json:"history"`
	Reviews []DocumentReview `json:"reviews"`
}

// DocumentQueries are part of the project transaction, including its timeline and audit hooks.
type DocumentQueries interface {
	DocumentHeaders(context.Context, ProjectScope, id.DocumentID, string) ([]DocumentHeader, error)
	DocumentVersion(context.Context, ProjectScope, id.DocumentID, int32) (DocumentVersion, error)
	InsertDocumentVersion(context.Context, ProjectScope, DocumentVersion) (DocumentVersion, error)
	DocumentReviews(context.Context, ProjectScope, id.DocumentID) ([]DocumentReview, error)
	SaveDocumentReview(context.Context, ProjectScope, id.DocumentID, DocumentReview) (DocumentReview, error)
}

// ListDocuments searches the latest snapshot only, avoiding obsolete matches.
func (s *Service) ListDocuments(ctx context.Context, scope ProjectScope, term string) ([]DocumentHeader, error) {
	if _, err := s.GetProject(ctx, scope.ActorID, scope.WorkspaceID, scope.ProjectID); err != nil {
		return nil, err
	}
	if len(term) > 800 {
		return nil, invalidDocument("Search is too long.")
	}
	return s.store.DocumentHeaders(ctx, scope, "", strings.TrimSpace(term))
}

// GetDocument reads a historical snapshot or the current one when version is zero.
func (s *Service) GetDocument(ctx context.Context, scope ProjectScope, doc id.DocumentID, version int32) (DocumentDetail, error) {
	var result DocumentDetail
	if _, err := s.GetProject(ctx, scope.ActorID, scope.WorkspaceID, scope.ProjectID); err != nil {
		return result, err
	}
	if doc == "" || version < 0 {
		return result, invalidDocument("Invalid document or version.")
	}
	var err error
	result.DocumentVersion, err = s.store.DocumentVersion(ctx, scope, doc, version)
	if err != nil {
		return result, err
	}
	result.History, err = s.store.DocumentHeaders(ctx, scope, doc, "")
	if err != nil {
		return result, err
	}
	result.Reviews, err = s.store.DocumentReviews(ctx, scope, doc)
	return result, err
}

func invalidDocument(message string) error {
	return apperr.InvalidArgument("INVALID_DOCUMENT", message)
}
