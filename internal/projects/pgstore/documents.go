package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
	"solomast/internal/projects/pgstore/dbgen"
)

func (s *txStore) DocumentHeaders(ctx context.Context, scope projects.ProjectScope, doc id.DocumentID, term string) ([]projects.DocumentHeader, error) {
	rows, err := s.q.DocumentHeaders(ctx, dbgen.DocumentHeadersParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), FilterID: doc.String(), Term: term})
	if err != nil {
		return nil, fmt.Errorf("list document headers: %w", err)
	}
	items := make([]projects.DocumentHeader, 0, len(rows))
	for _, r := range rows {
		items = append(items, projects.DocumentHeader{
			ID: id.DocumentID(r.DocumentID), Version: r.Version, Path: r.Path, Repository: r.Repository, Commit: r.CommitHash,
			Title: r.Title, Category: r.Category, Status: r.Status, Summary: r.Summary, Decision: r.Decision,
			AgentID: id.AgentID(r.AgentID), AgentName: r.AgentName, CreatedAt: r.CreatedAt, WorkItemIDs: r.WorkItemIds,
		})
	}
	return items, nil
}

func (s *txStore) DocumentVersion(ctx context.Context, scope projects.ProjectScope, doc id.DocumentID, version int32) (projects.DocumentVersion, error) {
	row, err := s.q.DocumentVersion(ctx, dbgen.DocumentVersionParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), DocumentID: doc.String(), Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return projects.DocumentVersion{}, apperr.NotFound("DOCUMENT_NOT_FOUND", "Document revision not found in this project.")
	}
	if err != nil {
		return projects.DocumentVersion{}, fmt.Errorf("read document: %w", err)
	}
	return documentVersion(row)
}

func documentVersion(r dbgen.ProjectsDocumentVersion) (projects.DocumentVersion, error) {
	item := projects.DocumentVersion{Info: projects.DocumentHeader{
		ID: id.DocumentID(r.DocumentID), Version: r.Version, Path: r.Path, Repository: r.Repository, Commit: r.CommitHash,
		Title: r.Title, Category: r.Category, Status: r.Status, Summary: r.Summary, Decision: r.Decision,
		AgentID: id.AgentID(r.AgentID), AgentName: r.AgentName, CreatedAt: r.CreatedAt, WorkItemIDs: r.WorkItemIds,
	}, Markdown: r.Markdown}
	if err := json.Unmarshal(r.Sections, &item.Sections); err != nil {
		return item, fmt.Errorf("decode document sections: %w", err)
	}
	return item, nil
}

func (s *txStore) InsertDocumentVersion(ctx context.Context, scope projects.ProjectScope, item projects.DocumentVersion) (projects.DocumentVersion, error) {
	data, err := json.Marshal(item.Sections)
	if err != nil {
		return projects.DocumentVersion{}, err
	}
	h := item.Info
	row, err := s.q.InsertDocumentVersion(ctx, dbgen.InsertDocumentVersionParams{
		WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), ID: id.NewDocumentVersion().String(),
		DocumentID: h.ID.String(), Version: h.Version, Path: h.Path, Repository: h.Repository, CommitHash: h.Commit, Title: h.Title, Category: h.Category,
		Status: h.Status, Summary: h.Summary, Decision: h.Decision, AgentID: scope.AgentID.String(), AgentName: scope.AgentName,
		WorkItemIds: nonNilStrings(h.WorkItemIDs), Markdown: item.Markdown, Sections: data,
	})
	// Unique version keys arbitrate concurrent writers even when both read the same base.
	if errors.Is(err, pgx.ErrNoRows) {
		return projects.DocumentVersion{}, apperr.Conflict("DOCUMENT_CONFLICT", "Document already exists or changed. Read the latest version first.")
	}
	if err != nil {
		return projects.DocumentVersion{}, fmt.Errorf("insert document version: %w", err)
	}
	return documentVersion(row)
}

func documentReview(r dbgen.ProjectsDocumentReview) projects.DocumentReview {
	return projects.DocumentReview{ID: id.DocumentReviewID(r.ID), Version: r.Version, Line: r.HeadingLine, Body: r.Body, AgentID: id.AgentID(r.AgentID),
		AgentName: r.AgentName, CreatedAt: r.CreatedAt, Status: r.Status, Resolution: r.Resolution, ResolvedBy: r.ResolvedBy}
}

func (s *txStore) DocumentReviews(ctx context.Context, scope projects.ProjectScope, doc id.DocumentID) ([]projects.DocumentReview, error) {
	rows, err := s.q.DocumentReviews(ctx, dbgen.DocumentReviewsParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), DocumentID: doc.String()})
	if err != nil {
		return nil, fmt.Errorf("list reviews: %w", err)
	}
	items := make([]projects.DocumentReview, 0, len(rows))
	for _, row := range rows {
		items = append(items, documentReview(row))
	}
	return items, nil
}

func (s *txStore) SaveDocumentReview(ctx context.Context, scope projects.ProjectScope, doc id.DocumentID, review projects.DocumentReview) (projects.DocumentReview, error) {
	var row dbgen.ProjectsDocumentReview
	var err error
	if review.ID == "" {
		row, err = s.q.InsertDocumentReview(ctx, dbgen.InsertDocumentReviewParams{
			WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), DocumentID: doc.String(), Version: review.Version,
			ID: id.NewDocumentReview().String(), HeadingLine: review.Line, Body: review.Body, AgentID: scope.AgentID.String(), AgentName: scope.AgentName,
		})
	} else {
		row, err = s.q.ResolveDocumentReview(ctx, dbgen.ResolveDocumentReviewParams{
			WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), DocumentID: doc.String(), Version: review.Version,
			ID: review.ID.String(), Status: review.Status, Resolution: review.Resolution, ResolvedBy: scope.AgentName,
		})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return projects.DocumentReview{}, apperr.Conflict("REVIEW_CONFLICT", "Review not found on this revision or already resolved.")
	}
	if err != nil {
		return projects.DocumentReview{}, fmt.Errorf("save review: %w", err)
	}
	return documentReview(row), nil
}
