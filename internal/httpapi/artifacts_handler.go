package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"solomast/internal/artifacts"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) requireArtifactsService() (*artifacts.Service, error) {
	if h.artifacts == nil {
		return nil, apperr.Unavailable("ARTIFACTS_UNAVAILABLE", "Artifact distribution service is not configured.", nil)
	}
	return h.artifacts, nil
}

// ListDistributionApps returns all distribution apps in a workspace.
func (h *apiHandler) ListDistributionApps(
	ctx context.Context,
	request generated.ListDistributionAppsRequestObject,
) (generated.ListDistributionAppsResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	items, err := svc.ListApps(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	out := make([]generated.DistributionAppItem, len(items))
	for i, a := range items {
		out[i] = toDistributionAppDTO(a)
	}
	return generated.ListDistributionApps200JSONResponse{Items: out}, nil
}

// CreateDistributionApp registers a distribution app bound to a project.
func (h *apiHandler) CreateDistributionApp(
	ctx context.Context,
	request generated.CreateDistributionAppRequestObject,
) (generated.CreateDistributionAppResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(request.Body.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	var ch artifacts.Channel
	if request.Body.DefaultChannel != nil {
		ch = artifacts.Channel(*request.Body.DefaultChannel)
	}
	created, err := svc.CreateApp(ctx, artifacts.CreateAppInput{
		ActorID:        actor.UserID,
		WorkspaceID:    wsID,
		ProjectID:      prjID,
		Slug:           request.Body.Slug,
		Name:           request.Body.Name,
		Summary:        derefString(request.Body.Summary),
		PublicEnabled:  request.Body.PublicEnabled != nil && *request.Body.PublicEnabled,
		DefaultChannel: ch,
		MinVersion:     derefString(request.Body.MinVersion),
		IPAddr:         requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateDistributionApp201JSONResponse(toDistributionAppDTO(created)), nil
}

// UpdateDistributionApp updates a distribution app's settings.
func (h *apiHandler) UpdateDistributionApp(
	ctx context.Context,
	request generated.UpdateDistributionAppRequestObject,
) (generated.UpdateDistributionAppResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	var chPtr *artifacts.Channel
	if request.Body.DefaultChannel != nil {
		c := artifacts.Channel(*request.Body.DefaultChannel)
		chPtr = &c
	}
	updated, err := svc.UpdateApp(ctx, artifacts.UpdateAppInput{
		ActorID:        actor.UserID,
		WorkspaceID:    wsID,
		AppID:          request.AppId,
		Name:           request.Body.Name,
		Summary:        request.Body.Summary,
		PublicEnabled:  request.Body.PublicEnabled,
		DefaultChannel: chPtr,
		MinVersion:     request.Body.MinVersion,
		IPAddr:         requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateDistributionApp200JSONResponse(toDistributionAppDTO(updated)), nil
}

// DeleteDistributionApp removes a distribution app and cleans up its stored artifacts.
func (h *apiHandler) DeleteDistributionApp(
	ctx context.Context,
	request generated.DeleteDistributionAppRequestObject,
) (generated.DeleteDistributionAppResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	if err := svc.DeleteApp(ctx, actor.UserID, wsID, request.AppId, requestMetaFromContext(ctx).IPAddr); err != nil {
		return nil, err
	}
	return generated.DeleteDistributionApp204Response{}, nil
}

// ListDistributionReleases lists all releases and attached files for a distribution app.
func (h *apiHandler) ListDistributionReleases(
	ctx context.Context,
	request generated.ListDistributionReleasesRequestObject,
) (generated.ListDistributionReleasesResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	apps, err := svc.ListApps(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	var slug string
	for _, a := range apps {
		if a.ID == request.AppId {
			slug = a.Slug
			break
		}
	}
	rels, err := svc.ListReleases(ctx, actor.UserID, wsID, request.AppId)
	if err != nil {
		return nil, err
	}
	out := make([]generated.DistributionReleaseItem, len(rels))
	for i, r := range rels {
		out[i] = toDistributionReleaseDTO(r, slug)
	}
	return generated.ListDistributionReleases200JSONResponse{Items: out}, nil
}

// CreateDistributionRelease creates a new draft release on a channel.
func (h *apiHandler) CreateDistributionRelease(
	ctx context.Context,
	request generated.CreateDistributionReleaseRequestObject,
) (generated.CreateDistributionReleaseResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	rollout := 100
	if request.Body.RolloutPercent != nil {
		rollout = *request.Body.RolloutPercent
	}
	var ch artifacts.Channel
	if request.Body.Channel != nil {
		ch = artifacts.Channel(*request.Body.Channel)
	}
	created, err := svc.CreateRelease(ctx, artifacts.CreateReleaseInput{
		ActorID:             actor.UserID,
		WorkspaceID:         wsID,
		AppID:               request.AppId,
		Version:             request.Body.Version,
		Channel:             ch,
		RolloutPercent:      rollout,
		Mandatory:           request.Body.Mandatory != nil && *request.Body.Mandatory,
		MinSupportedVersion: derefString(request.Body.MinSupportedVersion),
		ReleaseNotes:        derefString(request.Body.ReleaseNotes),
		IPAddr:              requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateDistributionRelease201JSONResponse(toDistributionReleaseDTO(created, "")), nil
}

// UpdateDistributionRelease publishes, pauses, resumes, yanks, or edits a release.
func (h *apiHandler) UpdateDistributionRelease(
	ctx context.Context,
	request generated.UpdateDistributionReleaseRequestObject,
) (generated.UpdateDistributionReleaseResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	var statusPtr *artifacts.ReleaseStatus
	if request.Body.Status != nil {
		st := artifacts.ReleaseStatus(*request.Body.Status)
		statusPtr = &st
	}
	updated, err := svc.UpdateRelease(ctx, artifacts.UpdateReleaseInput{
		ActorID:             actor.UserID,
		WorkspaceID:         wsID,
		AppID:               request.AppId,
		ReleaseID:           request.ReleaseId,
		Status:              statusPtr,
		RolloutPercent:      request.Body.RolloutPercent,
		Mandatory:           request.Body.Mandatory,
		MinSupportedVersion: request.Body.MinSupportedVersion,
		ReleaseNotes:        request.Body.ReleaseNotes,
		PauseReason:         request.Body.PauseReason,
		IPAddr:              requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateDistributionRelease200JSONResponse(toDistributionReleaseDTO(updated, "")), nil
}

// DeleteDistributionRelease deletes an unpublished or paused release.
func (h *apiHandler) DeleteDistributionRelease(
	ctx context.Context,
	request generated.DeleteDistributionReleaseRequestObject,
) (generated.DeleteDistributionReleaseResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	if err := svc.DeleteRelease(ctx, actor.UserID, wsID, request.AppId, request.ReleaseId, requestMetaFromContext(ctx).IPAddr); err != nil {
		return nil, err
	}
	return generated.DeleteDistributionRelease204Response{}, nil
}

// DeleteDistributionFile deletes an uploaded binary artifact from a release.
func (h *apiHandler) DeleteDistributionFile(
	ctx context.Context,
	request generated.DeleteDistributionFileRequestObject,
) (generated.DeleteDistributionFileResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	if err := svc.DeleteFile(ctx, actor.UserID, wsID, request.AppId, request.ReleaseId, request.FileId, requestMetaFromContext(ctx).IPAddr); err != nil {
		return nil, err
	}
	return generated.DeleteDistributionFile204Response{}, nil
}

// PreviewDistributionUpdate simulates a client auto-update check for an operator.
func (h *apiHandler) PreviewDistributionUpdate(
	ctx context.Context,
	request generated.PreviewDistributionUpdateRequestObject,
) (generated.PreviewDistributionUpdateResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	var ch artifacts.Channel
	if request.Body.Channel != nil {
		ch = artifacts.Channel(*request.Body.Channel)
	}
	res, err := svc.PreviewUpdate(ctx, actor.UserID, wsID, request.AppId, artifacts.UpdateCheckInput{
		Channel:        ch,
		Platform:       artifacts.Platform(request.Body.Platform),
		Arch:           artifacts.Arch(request.Body.Arch),
		CurrentVersion: derefString(request.Body.CurrentVersion),
		ClientID:       derefString(request.Body.ClientId),
	})
	if err != nil {
		return nil, err
	}
	return generated.PreviewDistributionUpdate200JSONResponse(toUpdateCheckDTO(res, "")), nil
}

// GetPublicDistributionPortal returns public distribution portal data for visitors.
func (h *apiHandler) GetPublicDistributionPortal(
	ctx context.Context,
	request generated.GetPublicDistributionPortalRequestObject,
) (generated.GetPublicDistributionPortalResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	portal, err := svc.GetPublicPortal(ctx, request.Slug)
	if err != nil {
		return nil, err
	}
	rels := make([]generated.DistributionReleaseItem, len(portal.Releases))
	for i, r := range portal.Releases {
		rels[i] = toDistributionReleaseDTO(r, portal.App.Slug)
	}
	return generated.GetPublicDistributionPortal200JSONResponse{
		App:      toDistributionAppDTO(portal.App),
		Releases: rels,
	}, nil
}

// CheckPublicDistributionUpdate evaluates an anonymous client auto-update check.
func (h *apiHandler) CheckPublicDistributionUpdate(
	ctx context.Context,
	request generated.CheckPublicDistributionUpdateRequestObject,
) (generated.CheckPublicDistributionUpdateResponseObject, error) {
	svc, err := h.requireArtifactsService()
	if err != nil {
		return nil, err
	}
	var ch artifacts.Channel
	if request.Params.Channel != nil {
		ch = artifacts.Channel(*request.Params.Channel)
	}
	res, err := svc.CheckPublicUpdate(ctx, request.Slug, artifacts.UpdateCheckInput{
		Channel:        ch,
		Platform:       artifacts.Platform(request.Params.Platform),
		Arch:           artifacts.Arch(request.Params.Arch),
		CurrentVersion: derefString(request.Params.CurrentVersion),
		ClientID:       derefString(request.Params.ClientId),
	})
	if err != nil {
		return nil, err
	}
	return generated.CheckPublicDistributionUpdate200JSONResponse(toUpdateCheckDTO(res, request.Slug)), nil
}

func handleUploadDistributionFile(svc *artifacts.Service, logger *slog.Logger, trustProxy bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svc == nil {
			writeError(w, r, logger, apperr.Unavailable("ARTIFACTS_UNAVAILABLE", "Artifact distribution service is not configured.", nil))
			return
		}
		actor, ok := actorFromContext(r.Context())
		if !ok {
			writeError(w, r, logger, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required."))
			return
		}
		wsID, err := id.ParseWorkspace(chi.URLParam(r, "workspaceId"))
		if err != nil {
			writeError(w, r, logger, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID."))
			return
		}
		q := r.URL.Query()
		created, err := svc.UploadFile(r.Context(), artifacts.UploadFileInput{
			ActorID:     actor.UserID,
			WorkspaceID: wsID,
			AppID:       chi.URLParam(r, "appId"),
			ReleaseID:   chi.URLParam(r, "releaseId"),
			Filename:    q.Get("filename"),
			Platform:    artifacts.Platform(q.Get("platform")),
			Arch:        artifacts.Arch(q.Get("arch")),
			ContentType: r.Header.Get("Content-Type"),
			Body:        r.Body,
			IPAddr:      extractClientIP(r, trustProxy),
		})
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(toDistributionFileDTO(created, ""))
	}
}

func handleDownloadPublicDistributionFile(svc *artifacts.Service, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svc == nil {
			writeError(w, r, logger, apperr.Unavailable("ARTIFACTS_UNAVAILABLE", "Artifact distribution service is not configured.", nil))
			return
		}
		slug := chi.URLParam(r, "slug")
		fileID := chi.URLParam(r, "fileId")
		f, rc, err := svc.OpenPublicDownload(r.Context(), slug, fileID)
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		defer func() { _ = rc.Close() }()

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", strings.ReplaceAll(f.Filename, `"`, "")))
		w.Header().Set("Content-Length", strconv.FormatInt(f.SizeBytes, 10))
		w.Header().Set("ETag", `"`+f.SHA256+`"`)
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, rc)
	}
}

func toDistributionAppDTO(a artifacts.App) generated.DistributionAppItem {
	return generated.DistributionAppItem{
		Id:             a.ID,
		WorkspaceId:    a.WorkspaceID.String(),
		ProjectId:      a.ProjectID.String(),
		Slug:           a.Slug,
		Name:           a.Name,
		Summary:        a.Summary,
		PublicEnabled:  a.PublicEnabled,
		DefaultChannel: generated.DistributionChannel(a.DefaultChannel),
		MinVersion:     a.MinVersion,
		ReleaseCount:   int(a.ReleaseCount),
		TotalDownloads: int(a.TotalDownloads),
		LatestVersion:  a.LatestVersion,
		CreatedAt:      a.CreatedAt,
		UpdatedAt:      a.UpdatedAt,
	}
}

func toDistributionFileDTO(f artifacts.File, slug string) generated.DistributionFileItem {
	dto := generated.DistributionFileItem{
		Id:            f.ID,
		ReleaseId:     f.ReleaseID,
		Filename:      f.Filename,
		Platform:      generated.DistributionPlatform(f.Platform),
		Arch:          generated.DistributionArch(f.Arch),
		ContentType:   f.ContentType,
		SizeBytes:     f.SizeBytes,
		Sha256:        f.SHA256,
		DownloadCount: f.DownloadCount,
		CreatedAt:     f.CreatedAt,
	}
	if slug != "" {
		p := fmt.Sprintf("/api/v1/public/distributions/%s/files/%s/download", slug, f.ID)
		dto.DownloadPath = &p
	}
	return dto
}

func toDistributionReleaseDTO(r artifacts.Release, slug string) generated.DistributionReleaseItem {
	files := make([]generated.DistributionFileItem, len(r.Files))
	for i, f := range r.Files {
		files[i] = toDistributionFileDTO(f, slug)
	}
	return generated.DistributionReleaseItem{
		Id:                  r.ID,
		AppId:               r.AppID,
		Version:             r.Version,
		Channel:             generated.DistributionChannel(r.Channel),
		Status:              generated.DistributionReleaseStatus(r.Status),
		RolloutPercent:      r.RolloutPercent,
		Mandatory:           r.Mandatory,
		MinSupportedVersion: r.MinSupportedVersion,
		ReleaseNotes:        r.ReleaseNotes,
		PauseReason:         r.PauseReason,
		PublishedAt:         r.PublishedAt,
		Files:               files,
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
	}
}

func toUpdateCheckDTO(res artifacts.UpdateCheckResult, slug string) generated.UpdateCheckResponse {
	dto := generated.UpdateCheckResponse{
		UpdateAvailable: res.UpdateAvailable,
		Mandatory:       res.Mandatory,
		Reason:          res.Reason,
		RolloutBucket:   res.RolloutBucket,
	}
	if res.Release != nil {
		r := toDistributionReleaseDTO(*res.Release, slug)
		dto.Release = &r
	}
	if res.MatchedFile != nil {
		f := toDistributionFileDTO(*res.MatchedFile, slug)
		dto.File = &f
	}
	return dto
}
