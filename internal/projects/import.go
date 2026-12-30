package projects

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

const maxImportBatchSize = 50

// NormalizeLocator produces a canonical comparison key for deduplicating Git URLs,
// local directory paths, and service identifiers across devices and import batches.
func NormalizeLocator(kind ProjectSourceKind, raw string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	switch kind {
	case ProjectSourceGitRepo:
		s := strings.ToLower(cleaned)
		s = strings.TrimPrefix(s, "https://")
		s = strings.TrimPrefix(s, "http://")
		s = strings.TrimPrefix(s, "ssh://")
		if after, ok := strings.CutPrefix(s, "git@"); ok {
			// Convert SCP-style host:owner/repo into host/owner/repo.
			s = strings.Replace(after, ":", "/", 1)
		}
		s = strings.TrimSuffix(s, "/")
		s = strings.TrimSuffix(s, ".git")
		return s
	case ProjectSourceLocalDir:
		s := strings.ReplaceAll(cleaned, "\\", "/")
		return strings.TrimRight(s, "/")
	case ProjectSourceService:
		return strings.ToLower(cleaned)
	default:
		return strings.ToLower(cleaned)
	}
}

// DeriveProjectNameFromLocator extracts a readable default project name from a repo URL or path.
func DeriveProjectNameFromLocator(kind ProjectSourceKind, raw string) string {
	norm := NormalizeLocator(kind, raw)
	if norm == "" {
		return "Untitled Project"
	}
	base := path.Base(norm)
	if base == "" || base == "." || base == "/" {
		return norm
	}
	return base
}

// ListProjectSources lists all repositories, directories, and services bound to a project.
func (s *Service) ListProjectSources(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]ProjectSource, error) {
	if workspaceID.IsZero() || projectID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_ID", "Workspace ID and project ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	if _, err := s.store.GetProject(ctx, workspaceID, projectID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
		}
		return nil, fmt.Errorf("verify project for sources: %w", err)
	}
	sources, err := s.store.ListProjectSources(ctx, workspaceID, projectID)
	if err != nil {
		return nil, fmt.Errorf("list project sources: %w", err)
	}
	return sources, nil
}

// PreviewProjectImport analyzes a batch of candidate repositories or local directories
// against existing workspace projects and sources to surface duplicate merge recommendations.
func (s *Service) PreviewProjectImport(
	ctx context.Context,
	actorID id.UserID,
	workspaceID id.WorkspaceID,
	candidates []ImportCandidateInput,
) ([]ImportCandidatePreview, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	if len(candidates) == 0 || len(candidates) > maxImportBatchSize {
		return nil, apperr.InvalidArgument("INVALID_IMPORT_BATCH", "Import batch must contain 1 to 50 candidates.")
	}

	existingProjects, _, err := s.store.ListProjects(ctx, ListProjectsFilter{
		WorkspaceID: workspaceID,
		Limit:       100,
		Offset:      0,
	})
	if err != nil {
		return nil, fmt.Errorf("list workspace projects for import preview: %w", err)
	}
	existingSources, err := s.store.ListWorkspaceProjectSources(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workspace sources for import preview: %w", err)
	}

	projectByID := make(map[id.ProjectID]Project, len(existingProjects))
	byNormLocator := make(map[string]Project, len(existingProjects)+len(existingSources))
	bySlug := make(map[string]Project, len(existingProjects))
	for _, prj := range existingProjects {
		projectByID[prj.ID] = prj
		bySlug[strings.ToLower(prj.Slug)] = prj
		if norm := NormalizeLocator(ProjectSourceGitRepo, prj.RepoURL); norm != "" {
			byNormLocator[norm] = prj
		}
	}
	for _, src := range existingSources {
		if prj, ok := projectByID[src.ProjectID]; ok && src.NormalizedLocator != "" {
			byNormLocator[src.NormalizedLocator] = prj
		}
	}

	out := make([]ImportCandidatePreview, 0, len(candidates))
	for i, cand := range candidates {
		if !isValidProjectSourceKind(cand.Kind) {
			return nil, apperr.InvalidArgument("INVALID_SOURCE_KIND", "Unsupported project source kind.")
		}
		locator := strings.TrimSpace(cand.Locator)
		if locator == "" {
			return nil, apperr.InvalidArgument("INVALID_LOCATOR", "Candidate locator is required.")
		}
		norm := NormalizeLocator(cand.Kind, locator)
		suggestedName := strings.TrimSpace(cand.Name)
		if suggestedName == "" {
			suggestedName = DeriveProjectNameFromLocator(cand.Kind, locator)
		}

		preview := ImportCandidatePreview{
			Index:             i,
			Kind:              cand.Kind,
			SuggestedName:     suggestedName,
			Locator:           locator,
			NormalizedLocator: norm,
			Branch:            strings.TrimSpace(cand.Branch),
			DeviceLabel:       strings.TrimSpace(cand.DeviceLabel),
			Summary:           strings.TrimSpace(cand.Summary),
			SuggestedAction:   "create",
		}

		if matched, ok := byNormLocator[norm]; ok {
			preview.SuggestedAction = "merge"
			preview.DuplicateOfProjectID = matched.ID
			preview.DuplicateOfProjectName = matched.Name
			preview.DuplicateReason = fmt.Sprintf("Matches existing source bound to project %q (%s).", matched.Name, matched.Slug)
		} else if slugCandidate := slugify(suggestedName); slugCandidate != "" {
			if matched, ok := bySlug[slugCandidate]; ok {
				preview.SuggestedAction = "merge"
				preview.DuplicateOfProjectID = matched.ID
				preview.DuplicateOfProjectName = matched.Name
				preview.DuplicateReason = fmt.Sprintf("Same slug as existing project %q; confirm whether to merge or create separately.", matched.Name)
			}
		}

		out = append(out, preview)
	}
	return out, nil
}

// CommitProjectImport atomically commits user-confirmed batch import decisions (create, merge, skip).
func (s *Service) CommitProjectImport(
	ctx context.Context,
	actorID id.UserID,
	workspaceID id.WorkspaceID,
	items []CommitProjectImportItem,
	ipAddr string,
) (CommitProjectImportSummary, error) {
	if workspaceID.IsZero() {
		return CommitProjectImportSummary{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return CommitProjectImportSummary{}, err
	}
	if len(items) == 0 || len(items) > maxImportBatchSize {
		return CommitProjectImportSummary{}, apperr.InvalidArgument("INVALID_IMPORT_BATCH", "Import batch must contain 1 to 50 items.")
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var summary CommitProjectImportSummary
	summary.Results = make([]CommitProjectImportResult, 0, len(items))

	err := s.store.InTx(ctx, func(tx Tx) error {
		if txErr := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); txErr != nil {
			return txErr
		}

		for _, item := range items {
			locator := strings.TrimSpace(item.Locator)
			if item.Action == "skip" {
				summary.SkippedCount++
				summary.Results = append(summary.Results, CommitProjectImportResult{
					Action:      "skipped",
					ProjectName: strings.TrimSpace(item.Name),
					Locator:     locator,
				})
				continue
			}

			if !isValidProjectSourceKind(item.Kind) {
				return apperr.InvalidArgument("INVALID_SOURCE_KIND", "Unsupported project source kind.")
			}
			if locator == "" {
				return apperr.InvalidArgument("INVALID_LOCATOR", "Source locator is required.")
			}
			norm := NormalizeLocator(item.Kind, locator)

			switch item.Action {
			case "merge":
				if item.TargetProjectID.IsZero() {
					return apperr.InvalidArgument("INVALID_TARGET_PROJECT", "Merge action requires a target project ID.")
				}
				target, getErr := tx.GetProject(ctx, workspaceID, item.TargetProjectID)
				if getErr != nil {
					if errors.Is(getErr, ErrNotFound) {
						return apperr.NotFound("PROJECT_NOT_FOUND", "Target merge project not found in this workspace.")
					}
					return fmt.Errorf("load merge target project: %w", getErr)
				}
				src, srcErr := tx.UpsertProjectSource(ctx, ProjectSource{
					ID:                id.NewProjectSource(),
					WorkspaceID:       workspaceID,
					ProjectID:         target.ID,
					Kind:              item.Kind,
					Label:             strings.TrimSpace(item.Name),
					Locator:           locator,
					NormalizedLocator: norm,
					Branch:            strings.TrimSpace(item.Branch),
					DeviceLabel:       strings.TrimSpace(item.DeviceLabel),
					SyncState:         ProjectSourceSyncUnknown,
					CreatedBy:         actorID,
				})
				if srcErr != nil {
					return fmt.Errorf("attach merged project source: %w", srcErr)
				}
				summary.MergedCount++
				summary.Results = append(summary.Results, CommitProjectImportResult{
					Action:      "merged",
					ProjectID:   target.ID,
					ProjectName: target.Name,
					SourceID:    src.ID,
					Locator:     locator,
				})

			case "create":
				name := strings.TrimSpace(item.Name)
				if name == "" {
					name = DeriveProjectNameFromLocator(item.Kind, locator)
				}
				if len(name) > maxProjectNameLen {
					name = strings.TrimSpace(name[:maxProjectNameLen])
				}
				projectID := id.NewProject()
				slug, _, slugErr := resolveSlug("", name, projectID)
				if slugErr != nil {
					return slugErr
				}
				repoURL := ""
				if item.Kind == ProjectSourceGitRepo {
					repoURL = locator
				}
				prjInput := Project{
					ID:          projectID,
					WorkspaceID: workspaceID,
					Name:        name,
					Slug:        slug,
					Summary:     strings.TrimSpace(item.Summary),
					Stage:       StageBuilding,
					Visibility:  VisibilityPrivate,
					RepoURL:     repoURL,
					Metadata:    map[string]any{"importKind": string(item.Kind)},
					CreatedBy:   actorID,
				}
				createdPrj, createErr := tx.CreateProject(ctx, prjInput)
				if createErr != nil {
					if errors.Is(createErr, ErrSlugConflict) {
						prjInput.Slug = appendSlugSuffix(slug, projectID)
						createdPrj, createErr = tx.CreateProject(ctx, prjInput)
					}
					if createErr != nil {
						return fmt.Errorf("create imported project: %w", createErr)
					}
				}
				src, srcErr := tx.UpsertProjectSource(ctx, ProjectSource{
					ID:                id.NewProjectSource(),
					WorkspaceID:       workspaceID,
					ProjectID:         createdPrj.ID,
					Kind:              item.Kind,
					Label:             createdPrj.Name,
					Locator:           locator,
					NormalizedLocator: norm,
					Branch:            strings.TrimSpace(item.Branch),
					DeviceLabel:       strings.TrimSpace(item.DeviceLabel),
					SyncState:         ProjectSourceSyncUnknown,
					CreatedBy:         actorID,
				})
				if srcErr != nil {
					return fmt.Errorf("attach initial project source: %w", srcErr)
				}
				summary.CreatedCount++
				summary.Results = append(summary.Results, CommitProjectImportResult{
					Action:      "created",
					ProjectID:   createdPrj.ID,
					ProjectName: createdPrj.Name,
					SourceID:    src.ID,
					Locator:     locator,
				})

			default:
				return apperr.InvalidArgument("INVALID_IMPORT_ACTION", "Import action must be create, merge, or skip.")
			}
		}

		if summary.CreatedCount > 0 || summary.MergedCount > 0 {
			if txErr := tx.RecordTimeline(ctx, TimelineRecord{
				ID:           id.NewEvent(),
				WorkspaceID:  workspaceID,
				OperationID:  opID,
				EventType:    "project.imported",
				ActorID:      actorID,
				ResourceType: "project",
				ResourceID:   workspaceID.String(),
				Summary:      fmt.Sprintf("Imported %d new project(s) and merged %d source(s)", summary.CreatedCount, summary.MergedCount),
				Metadata: map[string]any{
					"createdCount": summary.CreatedCount,
					"mergedCount":  summary.MergedCount,
					"skippedCount": summary.SkippedCount,
				},
				OccurredAt: now,
			}); txErr != nil {
				return fmt.Errorf("record project import timeline: %w", txErr)
			}

			if txErr := tx.RecordAudit(ctx, AuditRecord{
				ID:          id.NewAudit(),
				WorkspaceID: workspaceID,
				OperationID: opID,
				ActorID:     actorID,
				Action:      "project.import",
				TargetType:  "workspace",
				TargetID:    workspaceID.String(),
				Result:      "success",
				IPAddr:      ipAddr,
			}); txErr != nil {
				return fmt.Errorf("record project import audit: %w", txErr)
			}
		}
		return nil
	})
	if err != nil {
		return CommitProjectImportSummary{}, err
	}
	return summary, nil
}

func isValidProjectSourceKind(v ProjectSourceKind) bool {
	switch v {
	case ProjectSourceGitRepo, ProjectSourceLocalDir, ProjectSourceService:
		return true
	default:
		return false
	}
}
