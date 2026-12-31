package httpapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"solomast/internal/feedback"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

const (
	publicFeedbackSubmitLimit = 10
	publicFeedbackUpvoteLimit = 30
	publicFeedbackWindow      = time.Minute
	maxTrackedRateKeys        = 4096
)

type feedbackRateLimiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
}

func newFeedbackRateLimiter() *feedbackRateLimiter {
	return &feedbackRateLimiter{buckets: make(map[string][]time.Time)}
}

func (l *feedbackRateLimiter) allow(key string, limit int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-publicFeedbackWindow)
	if len(l.buckets) > maxTrackedRateKeys {
		for k, times := range l.buckets {
			if len(times) == 0 || times[len(times)-1].Before(cutoff) {
				delete(l.buckets, k)
			}
		}
	}
	entries := l.buckets[key]
	kept := entries[:0]
	for _, ts := range entries {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= limit {
		l.buckets[key] = kept
		return false
	}
	l.buckets[key] = append(kept, now)
	return true
}

func (h *apiHandler) feedbackService() (*feedback.Service, error) {
	if h.feedback == nil {
		return nil, apperr.Unavailable("FEEDBACK_UNAVAILABLE", "Feedback service is unavailable.", nil)
	}
	return h.feedback, nil
}

func feedbackPortalDTO(p feedback.Portal) generated.FeedbackPortal {
	return generated.FeedbackPortal{
		Id:               p.ID,
		WorkspaceId:      p.WorkspaceID.String(),
		ProjectId:        p.ProjectID.String(),
		ProjectName:      p.ProjectName,
		ProjectSlug:      p.ProjectSlug,
		Slug:             p.Slug,
		Enabled:          p.Enabled,
		DisplayName:      p.DisplayName,
		WelcomeMessage:   p.WelcomeMessage,
		AccentColor:      p.AccentColor,
		AllowPublicBoard: p.AllowPublicBoard,
		CreatedAt:        p.CreatedAt,
		UpdatedAt:        p.UpdatedAt,
	}
}

func feedbackItemDTO(item feedback.Item) generated.FeedbackItem {
	out := generated.FeedbackItem{
		Id:              item.ID,
		WorkspaceId:     item.WorkspaceID.String(),
		ProjectId:       item.ProjectID.String(),
		ProjectName:     item.ProjectName,
		ProjectSlug:     item.ProjectSlug,
		TrackingCode:    item.TrackingCode,
		Category:        generated.FeedbackCategory(item.Category),
		Source:          generated.FeedbackSource(item.Source),
		Status:          generated.FeedbackStatus(item.Status),
		IsPublic:        item.IsPublic,
		Title:           item.Title,
		Detail:          item.Detail,
		ReporterName:    item.ReporterName,
		ReporterContact: item.ReporterContact,
		AppVersion:      item.AppVersion,
		PublicReply:     item.PublicReply,
		InternalNotes:   item.InternalNotes,
		MergedIntoId:    item.MergedIntoID,
		ShippedVersion:  item.ShippedVersion,
		UpvoteCount:     int(item.UpvoteCount),
		CreatedAt:       item.CreatedAt,
		UpdatedAt:       item.UpdatedAt,
	}
	if item.LinkedWorkItemID != nil {
		s := item.LinkedWorkItemID.String()
		out.LinkedWorkItemId = &s
	}
	return out
}

func publicFeedbackItemDTO(item feedback.PublicItem) generated.PublicFeedbackItem {
	return generated.PublicFeedbackItem{
		Id:             item.ID,
		TrackingCode:   item.TrackingCode,
		Category:       generated.FeedbackCategory(item.Category),
		Status:         generated.FeedbackStatus(item.Status),
		Title:          item.Title,
		Detail:         item.Detail,
		AppVersion:     item.AppVersion,
		PublicReply:    item.PublicReply,
		ShippedVersion: item.ShippedVersion,
		UpvoteCount:    int(item.UpvoteCount),
		CreatedAt:      item.CreatedAt,
		UpdatedAt:      item.UpdatedAt,
	}
}

func trackedFeedbackDTO(item feedback.TrackedItem) generated.TrackedFeedbackItem {
	return generated.TrackedFeedbackItem{
		TrackingCode:   item.TrackingCode,
		Category:       generated.FeedbackCategory(item.Category),
		Status:         generated.FeedbackStatus(item.Status),
		Title:          item.Title,
		Detail:         item.Detail,
		AppVersion:     item.AppVersion,
		PublicReply:    item.PublicReply,
		ShippedVersion: item.ShippedVersion,
		Merged:         item.Merged,
		CreatedAt:      item.CreatedAt,
		UpdatedAt:      item.UpdatedAt,
	}
}

// ListFeedbackPortals lists project feedback portal configurations in a workspace.
func (h *apiHandler) ListFeedbackPortals(ctx context.Context, req generated.ListFeedbackPortalsRequestObject) (generated.ListFeedbackPortalsResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	portals, err := svc.ListPortals(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.FeedbackPortal, len(portals))
	for i, p := range portals {
		items[i] = feedbackPortalDTO(p)
	}
	return generated.ListFeedbackPortals200JSONResponse{Items: items}, nil
}

// UpsertFeedbackPortal configures a project's opt-in public feedback page.
func (h *apiHandler) UpsertFeedbackPortal(ctx context.Context, req generated.UpsertFeedbackPortalRequestObject) (generated.UpsertFeedbackPortalResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	prjID, err := id.ParseProject(req.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project.")
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	saved, err := svc.UpsertPortal(ctx, feedback.UpsertPortalInput{
		WorkspaceID:      wsID,
		ProjectID:        prjID,
		ActorID:          actor.UserID,
		Slug:             req.Body.Slug,
		Enabled:          req.Body.Enabled,
		DisplayName:      derefString(req.Body.DisplayName),
		WelcomeMessage:   derefString(req.Body.WelcomeMessage),
		AccentColor:      derefString(req.Body.AccentColor),
		AllowPublicBoard: req.Body.AllowPublicBoard,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpsertFeedbackPortal200JSONResponse(feedbackPortalDTO(saved)), nil
}

// ListFeedbackItems lists filtered feedback entries in a workspace.
func (h *apiHandler) ListFeedbackItems(ctx context.Context, req generated.ListFeedbackItemsRequestObject) (generated.ListFeedbackItemsResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	filter := feedback.ListFilter{
		WorkspaceID: wsID,
		Query:       derefString(req.Params.Q),
		Limit:       derefInt(req.Params.Limit),
		Offset:      derefInt(req.Params.Offset),
	}
	if req.Params.ProjectId != nil && strings.TrimSpace(*req.Params.ProjectId) != "" {
		prjID, pErr := id.ParseProject(*req.Params.ProjectId)
		if pErr != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project filter.")
		}
		filter.ProjectID = &prjID
	}
	if req.Params.Status != nil {
		st := feedback.Status(*req.Params.Status)
		filter.Status = &st
	}
	if req.Params.Category != nil {
		cat := feedback.Category(*req.Params.Category)
		filter.Category = &cat
	}
	if req.Params.Source != nil {
		src := feedback.Source(*req.Params.Source)
		filter.Source = &src
	}
	page, err := svc.ListItems(ctx, actor.UserID, filter)
	if err != nil {
		return nil, err
	}
	items := make([]generated.FeedbackItem, len(page.Items))
	for i, item := range page.Items {
		items[i] = feedbackItemDTO(item)
	}
	return generated.ListFeedbackItems200JSONResponse{
		Items:  items,
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	}, nil
}

// CreateFeedbackItem records a manual or open-API feedback entry inside a workspace.
func (h *apiHandler) CreateFeedbackItem(ctx context.Context, req generated.CreateFeedbackItemRequestObject) (generated.CreateFeedbackItemResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	prjID, err := id.ParseProject(req.Body.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project.")
	}
	var src feedback.Source
	if req.Body.Source != nil {
		src = feedback.Source(*req.Body.Source)
	}
	created, err := svc.CreateItem(ctx, feedback.CreateItemInput{
		WorkspaceID:     wsID,
		ProjectID:       prjID,
		ActorID:         actor.UserID,
		Category:        feedback.Category(req.Body.Category),
		Source:          src,
		Title:           req.Body.Title,
		Detail:          derefString(req.Body.Detail),
		ReporterName:    derefString(req.Body.ReporterName),
		ReporterContact: derefString(req.Body.ReporterContact),
		AppVersion:      derefString(req.Body.AppVersion),
		IsPublic:        derefBool(req.Body.IsPublic),
		PublicReply:     derefString(req.Body.PublicReply),
		InternalNotes:   derefString(req.Body.InternalNotes),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateFeedbackItem201JSONResponse(feedbackItemDTO(created)), nil
}

// GetFeedbackItem returns a single feedback entry with private triage fields.
func (h *apiHandler) GetFeedbackItem(ctx context.Context, req generated.GetFeedbackItemRequestObject) (generated.GetFeedbackItemResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	item, err := svc.GetItem(ctx, actor.UserID, wsID, req.FeedbackId)
	if err != nil {
		return nil, err
	}
	return generated.GetFeedbackItem200JSONResponse(feedbackItemDTO(item)), nil
}

// UpdateFeedbackItem updates triage status, visibility, replies, notes, release version, or merge target.
func (h *apiHandler) UpdateFeedbackItem(ctx context.Context, req generated.UpdateFeedbackItemRequestObject) (generated.UpdateFeedbackItemResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	in := feedback.UpdateItemInput{
		WorkspaceID:    wsID,
		ActorID:        actor.UserID,
		FeedbackID:     req.FeedbackId,
		IsPublic:       req.Body.IsPublic,
		PublicReply:    req.Body.PublicReply,
		InternalNotes:  req.Body.InternalNotes,
		ShippedVersion: req.Body.ShippedVersion,
		MergedIntoID:   req.Body.MergedIntoId,
		ClearMerge:     derefBool(req.Body.ClearMerge),
	}
	if req.Body.Category != nil {
		cat := feedback.Category(*req.Body.Category)
		in.Category = &cat
	}
	if req.Body.Status != nil {
		st := feedback.Status(*req.Body.Status)
		in.Status = &st
	}
	updated, err := svc.UpdateItem(ctx, in)
	if err != nil {
		return nil, err
	}
	return generated.UpdateFeedbackItem200JSONResponse(feedbackItemDTO(updated)), nil
}

// DeleteFeedbackItem removes a feedback record inside its workspace.
func (h *apiHandler) DeleteFeedbackItem(ctx context.Context, req generated.DeleteFeedbackItemRequestObject) (generated.DeleteFeedbackItemResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	if err := svc.DeleteItem(ctx, actor.UserID, wsID, req.FeedbackId); err != nil {
		return nil, err
	}
	return generated.DeleteFeedbackItem204Response{}, nil
}

// ConvertFeedbackToTask creates a linked project work item from a feedback entry.
func (h *apiHandler) ConvertFeedbackToTask(ctx context.Context, req generated.ConvertFeedbackToTaskRequestObject) (generated.ConvertFeedbackToTaskResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	var priority string
	if req.Body != nil && req.Body.Priority != nil {
		priority = string(*req.Body.Priority)
	}
	updated, err := svc.ConvertToTask(ctx, feedback.ConvertTaskInput{
		WorkspaceID: wsID,
		ActorID:     actor.UserID,
		FeedbackID:  req.FeedbackId,
		Priority:    priority,
	})
	if err != nil {
		return nil, err
	}
	return generated.ConvertFeedbackToTask200JSONResponse(feedbackItemDTO(updated)), nil
}

func publicFeedbackNoStoreHeaders() *string { return new("no-store") }

// GetPublicFeedbackPortal returns an enabled portal and its explicitly published roadmap items.
func (h *apiHandler) GetPublicFeedbackPortal(ctx context.Context, req generated.GetPublicFeedbackPortalRequestObject) (generated.GetPublicFeedbackPortalResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	portal, err := svc.GetPublicPortal(ctx, req.Slug)
	if err != nil {
		return nil, err
	}
	items := make([]generated.PublicFeedbackItem, len(portal.Items))
	for i, item := range portal.Items {
		items[i] = publicFeedbackItemDTO(item)
	}
	return generated.GetPublicFeedbackPortal200JSONResponse{
		Body: generated.PublicFeedbackPortal{
			Slug:             portal.Slug,
			DisplayName:      portal.DisplayName,
			WelcomeMessage:   portal.WelcomeMessage,
			AccentColor:      portal.AccentColor,
			AllowPublicBoard: portal.AllowPublicBoard,
			Items:            items,
		},
		Headers: generated.GetPublicFeedbackPortal200ResponseHeaders{
			CacheControl: publicFeedbackNoStoreHeaders(),
		},
	}, nil
}

// SubmitPublicFeedback records an anonymous submission and returns its one-time tracking token.
func (h *apiHandler) SubmitPublicFeedback(ctx context.Context, req generated.SubmitPublicFeedbackRequestObject) (generated.SubmitPublicFeedbackResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	ip := requestMetaFromContext(ctx).IPAddr
	if h.feedbackLimiter != nil && !h.feedbackLimiter.allow("submit:"+ip, publicFeedbackSubmitLimit, h.clock.Now()) {
		return nil, &apperr.Error{
			Kind:      apperr.KindTooManyRequests,
			Code:      "RATE_LIMITED",
			Message:   "Too many feedback submissions. Please try again shortly.",
			Retryable: true,
		}
	}
	res, err := svc.SubmitPublic(ctx, feedback.SubmitPublicInput{
		PortalSlug:      req.Slug,
		Category:        feedback.Category(req.Body.Category),
		Title:           req.Body.Title,
		Detail:          req.Body.Detail,
		ReporterName:    derefString(req.Body.ReporterName),
		ReporterContact: derefString(req.Body.ReporterContact),
		AppVersion:      derefString(req.Body.AppVersion),
	})
	if err != nil {
		return nil, err
	}
	return generated.SubmitPublicFeedback201JSONResponse{
		Body: generated.SubmitPublicFeedbackResponse{
			Item:          trackedFeedbackDTO(res.Item),
			TrackingToken: res.TrackingToken,
		},
		Headers: generated.SubmitPublicFeedback201ResponseHeaders{
			CacheControl: publicFeedbackNoStoreHeaders(),
		},
	}, nil
}

// TrackPublicFeedback resolves one submitter's report using its secret tracking token.
func (h *apiHandler) TrackPublicFeedback(ctx context.Context, req generated.TrackPublicFeedbackRequestObject) (generated.TrackPublicFeedbackResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	item, err := svc.TrackPublic(ctx, req.Slug, req.Params.Token)
	if err != nil {
		return nil, err
	}
	return generated.TrackPublicFeedback200JSONResponse{
		Body: trackedFeedbackDTO(item),
		Headers: generated.TrackPublicFeedback200ResponseHeaders{
			CacheControl: publicFeedbackNoStoreHeaders(),
		},
	}, nil
}

// UpvotePublicFeedback toggles an anonymous upvote on a published item.
func (h *apiHandler) UpvotePublicFeedback(ctx context.Context, req generated.UpvotePublicFeedbackRequestObject) (generated.UpvotePublicFeedbackResponseObject, error) {
	svc, err := h.feedbackService()
	if err != nil {
		return nil, err
	}
	meta := requestMetaFromContext(ctx)
	if h.feedbackLimiter != nil && !h.feedbackLimiter.allow("upvote:"+meta.IPAddr, publicFeedbackUpvoteLimit, h.clock.Now()) {
		return nil, &apperr.Error{
			Kind:      apperr.KindTooManyRequests,
			Code:      "RATE_LIMITED",
			Message:   "Too many vote requests. Please slow down.",
			Retryable: true,
		}
	}
	voterKey := meta.IPAddr + "|" + meta.UserAgent
	if actor, ok := actorFromContext(ctx); ok {
		voterKey = "usr:" + actor.UserID.String()
	}
	res, err := svc.UpvotePublic(ctx, req.Slug, req.FeedbackId, voterKey)
	if err != nil {
		return nil, err
	}
	return generated.UpvotePublicFeedback200JSONResponse{
		Body: generated.UpvotePublicFeedbackResponse{
			UpvoteCount: int(res.UpvoteCount),
			Upvoted:     res.Upvoted,
		},
		Headers: generated.UpvotePublicFeedback200ResponseHeaders{
			CacheControl: publicFeedbackNoStoreHeaders(),
		},
	}, nil
}

// withPublicFeedbackNoStore ensures error responses on public feedback endpoints are never cached.
func withPublicFeedbackNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/public/feedback/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
