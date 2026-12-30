package httpapi

import (
	"context"
	"mime"
	"strings"

	"solomast/internal/delivery"
	"solomast/internal/httpapi/generated"
)

func attachmentDTO(f delivery.Attachment) generated.GitAttachment {
	return generated.GitAttachment{Id: f.ID, Filename: f.Filename, ContentType: f.ContentType, SizeBytes: f.SizeBytes, Sha256: f.SHA256, Public: f.Public, CreatedAt: f.CreatedAt}
}

func releaseDTO(v delivery.Release) generated.GitRelease {
	return generated.GitRelease{Id: v.ID, TagName: v.TagName, TagOid: v.TagOID, CommitOid: v.CommitOID, TagState: generated.GitReleaseTagState(v.TagState), Title: v.Title, Body: v.Body, Draft: v.Draft, Prerelease: v.Prerelease, PublishedAt: v.PublishedAt, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt, Attachments: pullItems(v.Attachments, attachmentDTO)}
}

func gitPage(limit, offset *int32) (int32, int32) {
	var n, start int32 = 30, 0
	if limit != nil {
		n = *limit
	}
	if offset != nil {
		start = *offset
	}
	return n, start
}

// ListGitReleases filters drafts before applying the page window.
func (h *apiHandler) ListGitReleases(ctx context.Context, req generated.ListGitReleasesRequestObject) (generated.ListGitReleasesResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	n, start := gitPage(req.Params.Limit, req.Params.Offset)
	items, err := h.git.ListReleases(ctx, a, req.RepositoryId, n, start)
	if err != nil {
		return nil, err
	}
	return generated.ListGitReleases200JSONResponse{Items: pullItems(items, releaseDTO)}, nil
}

// ListPublicGitReleases exposes published snapshots without user metadata.
func (h *apiHandler) ListPublicGitReleases(ctx context.Context, req generated.ListPublicGitReleasesRequestObject) (generated.ListPublicGitReleasesResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	n, start := gitPage(req.Params.Limit, req.Params.Offset)
	items, err := h.git.PublicListReleases(ctx, req.WorkspaceId, req.Name, n, start)
	if err != nil {
		return nil, err
	}
	return generated.ListPublicGitReleases200JSONResponse{Body: generated.GitReleaseList{Items: pullItems(items, releaseDTO)}}, nil
}

// GetGitRelease includes the latest tag comparison.
func (h *apiHandler) GetGitRelease(ctx context.Context, req generated.GetGitReleaseRequestObject) (generated.GetGitReleaseResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	v, err := h.git.GetRelease(ctx, a, req.RepositoryId, req.ReleaseId)
	if err != nil {
		return nil, err
	}
	return generated.GetGitRelease200JSONResponse(releaseDTO(v)), nil
}

// GetPublicGitRelease excludes all nonpublic attachment identifiers.
func (h *apiHandler) GetPublicGitRelease(ctx context.Context, req generated.GetPublicGitReleaseRequestObject) (generated.GetPublicGitReleaseResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	v, err := h.git.PublicGetRelease(ctx, req.WorkspaceId, req.Name, req.ReleaseId)
	if err != nil {
		return nil, err
	}
	return generated.GetPublicGitRelease200JSONResponse{Body: releaseDTO(v)}, nil
}

// CreateGitRelease accepts an optional start revision for missing tags.
func (h *apiHandler) CreateGitRelease(ctx context.Context, req generated.CreateGitReleaseRequestObject) (generated.CreateGitReleaseResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitQuery()
	}
	v, err := h.git.CreateRelease(ctx, a, req.RepositoryId, delivery.ReleasePatch{TagName: &b.TagName, TargetRef: b.TargetRef, Title: &b.Title, Body: b.Body, Draft: b.Draft, Prerelease: b.Prerelease})
	if err != nil {
		return nil, err
	}
	return generated.CreateGitRelease201JSONResponse(releaseDTO(v)), nil
}

// UpdateGitRelease preserves the distinction between omitted fields and publication.
func (h *apiHandler) UpdateGitRelease(ctx context.Context, req generated.UpdateGitReleaseRequestObject) (generated.UpdateGitReleaseResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitQuery()
	}
	v, err := h.git.UpdateRelease(ctx, a, req.RepositoryId, req.ReleaseId, delivery.ReleasePatch{TagName: b.TagName, TargetRef: b.TargetRef, Title: b.Title, Body: b.Body, Draft: b.Draft, Prerelease: b.Prerelease})
	if err != nil {
		return nil, err
	}
	return generated.UpdateGitRelease200JSONResponse(releaseDTO(v)), nil
}

// DeleteGitRelease revokes the complete download set.
func (h *apiHandler) DeleteGitRelease(ctx context.Context, req generated.DeleteGitReleaseRequestObject) (generated.DeleteGitReleaseResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if err = h.git.DeleteRelease(ctx, a, req.RepositoryId, req.ReleaseId); err != nil {
		return nil, err
	}
	return generated.DeleteGitRelease204Response{}, nil
}

// UploadGitAttachment streams untrusted content without decoding or rendering it.
func (h *apiHandler) UploadGitAttachment(ctx context.Context, req generated.UploadGitAttachmentRequestObject) (generated.UploadGitAttachmentResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	p := req.Params
	f, err := h.git.UploadAttachment(ctx, a, req.RepositoryId, req.ReleaseId, delivery.Attachment{Filename: p.Filename, Public: derefBool(p.Public), AttachmentDigest: delivery.AttachmentDigest{SizeBytes: p.SizeBytes, SHA256: p.Sha256}}, req.Body)
	if err != nil {
		return nil, err
	}
	return generated.UploadGitAttachment201JSONResponse(attachmentDTO(f)), nil
}

// DeleteGitAttachment revokes one release-scoped asset.
func (h *apiHandler) DeleteGitAttachment(ctx context.Context, req generated.DeleteGitAttachmentRequestObject) (generated.DeleteGitAttachmentResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if err = h.git.DeleteAttachment(ctx, a, req.RepositoryId, req.ReleaseId, req.AttachmentId); err != nil {
		return nil, err
	}
	return generated.DeleteGitAttachment204Response{}, nil
}

func attachmentHeaders(name string) generated.DownloadGitAttachment200ResponseHeaders {
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	if strings.HasPrefix(disposition, "attachment; filename*=") {
		disposition = strings.Replace(disposition, "attachment;", `attachment; filename="download";`, 1)
	} else if !strings.HasPrefix(disposition, `attachment; filename="`) {
		disposition = `attachment; filename="` + name + `"`
	}
	return generated.DownloadGitAttachment200ResponseHeaders{CacheControl: new("no-store"), ContentDisposition: &disposition, XContentTypeOptions: new("nosniff")}
}

// DownloadGitAttachment forces a binary download even for active HTML or SVG content.
func (h *apiHandler) DownloadGitAttachment(ctx context.Context, req generated.DownloadGitAttachmentRequestObject) (generated.DownloadGitAttachmentResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	f, body, err := h.git.DownloadAttachment(ctx, a, req.RepositoryId, req.ReleaseId, req.AttachmentId)
	if err != nil {
		return nil, err
	}
	return generated.DownloadGitAttachment200ApplicationoctetStreamResponse{Body: body, Headers: attachmentHeaders(f.Filename), ContentLength: f.SizeBytes}, nil
}

// DownloadPublicGitAttachment repeats authorization for every anonymous transfer.
func (h *apiHandler) DownloadPublicGitAttachment(ctx context.Context, req generated.DownloadPublicGitAttachmentRequestObject) (generated.DownloadPublicGitAttachmentResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	f, body, err := h.git.PublicDownloadAttachment(ctx, req.WorkspaceId, req.Name, req.ReleaseId, req.AttachmentId)
	if err != nil {
		return nil, err
	}
	return generated.DownloadPublicGitAttachment200ApplicationoctetStreamResponse{Body: body, Headers: generated.DownloadPublicGitAttachment200ResponseHeaders(attachmentHeaders(f.Filename)), ContentLength: f.SizeBytes}, nil
}

func webhookDTO(w delivery.Webhook) generated.GitWebhook {
	return generated.GitWebhook{Id: w.ID, TargetUrl: delivery.RedactedWebhookURL(w.TargetURL), SecretId: w.SecretID, RequiresSecret: w.RequiresSecret, Events: pullItems(w.Events, func(v string) generated.GitWebhookEvent { return generated.GitWebhookEvent(v) }), Active: w.Active, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}
}

func deliveryDTO(v delivery.WebhookDelivery) generated.GitWebhookDelivery {
	return generated.GitWebhookDelivery{Id: v.ID, WebhookId: v.WebhookID, EventId: v.EventID, EventType: v.EventType, Status: generated.GitWebhookDeliveryStatus(v.Status), Attempts: v.Attempts, LastStatusCode: v.LastStatusCode, LastResponseSummary: v.LastResponseSummary, LastError: v.LastError, DurationMs: v.DurationMS, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt, DeliveredAt: v.DeliveredAt}
}

func webhookPatch(url, secret *string, events *[]generated.GitWebhookEvent, active *bool) delivery.WebhookPatch {
	p := delivery.WebhookPatch{TargetURL: url, SecretID: secret, Active: active}
	if events != nil {
		p.Events = new(pullItems(*events, func(e generated.GitWebhookEvent) string { return string(e) }))
	}
	return p
}

func (h *apiHandler) webhookScope(ctx context.Context, workspace string) (delivery.Scope, error) {
	if h.gitWebhooks == nil {
		return delivery.Scope{}, delivery.Offline(nil)
	}
	return h.gitScope(ctx, workspace)
}

// ListGitWebhooks restricts endpoint details to administrators.
func (h *apiHandler) ListGitWebhooks(ctx context.Context, req generated.ListGitWebhooksRequestObject) (generated.ListGitWebhooksResponseObject, error) {
	a, err := h.webhookScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	items, err := h.gitWebhooks.ListWebhooks(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	return generated.ListGitWebhooks200JSONResponse{Items: pullItems(items, webhookDTO)}, nil
}

// CreateGitWebhook accepts only a vault reference for signing.
func (h *apiHandler) CreateGitWebhook(ctx context.Context, req generated.CreateGitWebhookRequestObject) (generated.CreateGitWebhookResponseObject, error) {
	a, err := h.webhookScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitQuery()
	}
	v, err := h.gitWebhooks.CreateWebhook(ctx, a, req.RepositoryId, webhookPatch(&b.TargetUrl, b.SecretId, &b.Events, b.Active))
	if err != nil {
		return nil, err
	}
	return generated.CreateGitWebhook201JSONResponse(webhookDTO(v)), nil
}

// UpdateGitWebhook preserves omitted signature settings.
func (h *apiHandler) UpdateGitWebhook(ctx context.Context, req generated.UpdateGitWebhookRequestObject) (generated.UpdateGitWebhookResponseObject, error) {
	a, err := h.webhookScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitQuery()
	}
	v, err := h.gitWebhooks.UpdateWebhook(ctx, a, req.RepositoryId, req.WebhookId, webhookPatch(b.TargetUrl, b.SecretId, b.Events, b.Active))
	if err != nil {
		return nil, err
	}
	return generated.UpdateGitWebhook200JSONResponse(webhookDTO(v)), nil
}

// DeleteGitWebhook stops future delivery attempts.
func (h *apiHandler) DeleteGitWebhook(ctx context.Context, req generated.DeleteGitWebhookRequestObject) (generated.DeleteGitWebhookResponseObject, error) {
	a, err := h.webhookScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if err = h.gitWebhooks.DeleteWebhook(ctx, a, req.RepositoryId, req.WebhookId); err != nil {
		return nil, err
	}
	return generated.DeleteGitWebhook204Response{}, nil
}

// ListGitWebhookDeliveries returns bounded redacted delivery summaries.
func (h *apiHandler) ListGitWebhookDeliveries(ctx context.Context, req generated.ListGitWebhookDeliveriesRequestObject) (generated.ListGitWebhookDeliveriesResponseObject, error) {
	a, err := h.webhookScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	n, start := gitPage(req.Params.Limit, req.Params.Offset)
	items, err := h.gitWebhooks.ListWebhookDeliveries(ctx, a, req.RepositoryId, req.WebhookId, n, start)
	if err != nil {
		return nil, err
	}
	return generated.ListGitWebhookDeliveries200JSONResponse{Items: pullItems(items, deliveryDTO)}, nil
}

// RetryGitWebhookDelivery returns the original receiver identifier.
func (h *apiHandler) RetryGitWebhookDelivery(ctx context.Context, req generated.RetryGitWebhookDeliveryRequestObject) (generated.RetryGitWebhookDeliveryResponseObject, error) {
	a, err := h.webhookScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	v, err := h.gitWebhooks.RetryWebhookDelivery(ctx, a, req.RepositoryId, req.WebhookId, req.DeliveryId)
	if err != nil {
		return nil, err
	}
	return generated.RetryGitWebhookDelivery202JSONResponse(deliveryDTO(v)), nil
}

// PingGitWebhook queues a signed test through the production worker.
func (h *apiHandler) PingGitWebhook(ctx context.Context, req generated.PingGitWebhookRequestObject) (generated.PingGitWebhookResponseObject, error) {
	a, err := h.webhookScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	v, err := h.gitWebhooks.PingWebhook(ctx, a, req.RepositoryId, req.WebhookId)
	if err != nil {
		return nil, err
	}
	return generated.PingGitWebhook202JSONResponse(deliveryDTO(v)), nil
}
