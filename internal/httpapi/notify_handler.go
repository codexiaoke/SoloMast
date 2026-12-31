package httpapi

import (
	"context"
	"strings"

	"solomast/internal/httpapi/generated"
	"solomast/internal/notify"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) notifyService() (*notify.Service, error) {
	if h.notify == nil {
		return nil, apperr.Unavailable("NOTIFY_UNAVAILABLE", "Notification service is unavailable.", nil)
	}
	return h.notify, nil
}

func notificationMessageDTO(m notify.Message) generated.NotificationMessage {
	return generated.NotificationMessage{
		Id:             m.ID,
		WorkspaceId:    m.WorkspaceID.String(),
		WorkspaceName:  m.WorkspaceName,
		Category:       generated.NotificationCategory(m.Category),
		EventType:      m.EventType,
		Severity:       generated.NotificationSeverity(m.Severity),
		Title:          m.Title,
		Body:           m.Body,
		LinkPath:       m.LinkPath,
		ResourceType:   m.ResourceType,
		ResourceId:     m.ResourceID,
		ReadAt:         m.ReadAt,
		AcknowledgedAt: m.AcknowledgedAt,
		CreatedAt:      m.CreatedAt,
	}
}

func notificationChannelDTO(c notify.Channel) generated.NotificationChannel {
	events := c.Events
	if events == nil {
		events = []string{}
	}
	return generated.NotificationChannel{
		Id:            c.ID,
		WorkspaceId:   c.WorkspaceID.String(),
		Name:          c.Name,
		Kind:          generated.NotificationChannelKind(c.Kind),
		Enabled:       c.Enabled,
		Events:        events,
		MinSeverity:   generated.NotificationSeverity(c.MinSeverity),
		TargetSummary: c.TargetSummary,
		LastStatus:    c.LastStatus,
		LastError:     c.LastError,
		LastTestedAt:  c.LastTestedAt,
		CreatedAt:     c.CreatedAt,
		UpdatedAt:     c.UpdatedAt,
	}
}

func notificationDeliveryDTO(d notify.Delivery) generated.NotificationDelivery {
	return generated.NotificationDelivery{
		Id:           d.ID,
		WorkspaceId:  d.WorkspaceID.String(),
		ChannelId:    d.ChannelID,
		ChannelName:  d.ChannelName,
		ChannelKind:  generated.NotificationChannelKind(d.ChannelKind),
		MessageId:    d.MessageID,
		EventType:    d.EventType,
		Title:        d.Title,
		Status:       generated.NotificationDeliveryStatus(d.Status),
		AttemptCount: int(d.AttemptCount),
		HttpStatus:   int(d.HTTPStatus),
		ErrorMessage: d.ErrorMessage,
		CreatedAt:    d.CreatedAt,
		DeliveredAt:  d.DeliveredAt,
	}
}

func channelConfigFromDTO(in generated.NotificationChannelConfigInput) notify.ChannelConfig {
	var to []string
	if in.ToEmails != nil {
		to = *in.ToEmails
	}
	return notify.ChannelConfig{
		WebhookURL:    derefString(in.WebhookUrl),
		SigningSecret: derefString(in.SigningSecret),
		APIKey:        derefString(in.ApiKey),
		FromEmail:     derefString(in.FromEmail),
		ToEmails:      to,
		SMTPHost:      derefString(in.SmtpHost),
		SMTPPort:      derefInt(in.SmtpPort),
		SMTPUsername:  derefString(in.SmtpUsername),
		SMTPPassword:  derefString(in.SmtpPassword),
		SMTPUseTLS:    derefBool(in.SmtpUseTls),
	}
}

// ListNotifications returns the signed-in user's cross-workspace unified message inbox.
func (h *apiHandler) ListNotifications(ctx context.Context, req generated.ListNotificationsRequestObject) (generated.ListNotificationsResponseObject, error) {
	svc, err := h.notifyService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	filter := notify.ListMessagesFilter{
		UnreadOnly: derefBool(req.Params.UnreadOnly),
		Limit:      derefInt(req.Params.Limit),
		Offset:     derefInt(req.Params.Offset),
	}
	if req.Params.WorkspaceId != nil && strings.TrimSpace(*req.Params.WorkspaceId) != "" {
		wsID, wErr := id.ParseWorkspace(*req.Params.WorkspaceId)
		if wErr != nil {
			return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace filter.")
		}
		filter.WorkspaceID = &wsID
	}
	if req.Params.Category != nil {
		cat := notify.Category(*req.Params.Category)
		filter.Category = &cat
	}
	page, err := svc.ListMessages(ctx, actor.UserID, filter)
	if err != nil {
		return nil, err
	}
	items := make([]generated.NotificationMessage, len(page.Items))
	for i, m := range page.Items {
		items[i] = notificationMessageDTO(m)
	}
	return generated.ListNotifications200JSONResponse{
		Items:       items,
		Total:       page.Total,
		UnreadCount: page.UnreadCount,
		Limit:       page.Limit,
		Offset:      page.Offset,
	}, nil
}

// MarkAllNotificationsRead marks all unread messages for the signed-in user as read.
func (h *apiHandler) MarkAllNotificationsRead(ctx context.Context, req generated.MarkAllNotificationsReadRequestObject) (generated.MarkAllNotificationsReadResponseObject, error) {
	svc, err := h.notifyService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	var wsFilter *id.WorkspaceID
	if req.Body != nil && req.Body.WorkspaceId != nil && strings.TrimSpace(*req.Body.WorkspaceId) != "" {
		wsID, wErr := id.ParseWorkspace(*req.Body.WorkspaceId)
		if wErr != nil {
			return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
		}
		wsFilter = &wsID
	}
	updated, err := svc.MarkAllRead(ctx, actor.UserID, wsFilter)
	if err != nil {
		return nil, err
	}
	return generated.MarkAllNotificationsRead200JSONResponse{Updated: updated}, nil
}

// MarkNotificationRead marks a single in-app notification as read.
func (h *apiHandler) MarkNotificationRead(ctx context.Context, req generated.MarkNotificationReadRequestObject) (generated.MarkNotificationReadResponseObject, error) {
	svc, err := h.notifyService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	msg, err := svc.MarkRead(ctx, actor.UserID, req.NotificationId)
	if err != nil {
		return nil, err
	}
	return generated.MarkNotificationRead200JSONResponse(notificationMessageDTO(msg)), nil
}

// AcknowledgeNotification marks a single in-app notification as acknowledged.
func (h *apiHandler) AcknowledgeNotification(ctx context.Context, req generated.AcknowledgeNotificationRequestObject) (generated.AcknowledgeNotificationResponseObject, error) {
	svc, err := h.notifyService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	msg, err := svc.Acknowledge(ctx, actor.UserID, req.NotificationId)
	if err != nil {
		return nil, err
	}
	return generated.AcknowledgeNotification200JSONResponse(notificationMessageDTO(msg)), nil
}

// ListNotificationChannels lists workspace notification channels without secret values.
func (h *apiHandler) ListNotificationChannels(ctx context.Context, req generated.ListNotificationChannelsRequestObject) (generated.ListNotificationChannelsResponseObject, error) {
	svc, err := h.notifyService()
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
	channels, err := svc.ListChannels(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.NotificationChannel, len(channels))
	for i, ch := range channels {
		items[i] = notificationChannelDTO(ch)
	}
	return generated.ListNotificationChannels200JSONResponse{Items: items}, nil
}

// CreateNotificationChannel validates and stores an encrypted notification channel.
func (h *apiHandler) CreateNotificationChannel(ctx context.Context, req generated.CreateNotificationChannelRequestObject) (generated.CreateNotificationChannelResponseObject, error) {
	svc, err := h.notifyService()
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
	enabled := true
	if req.Body.Enabled != nil {
		enabled = *req.Body.Enabled
	}
	var events []string
	if req.Body.Events != nil {
		events = *req.Body.Events
	}
	var minSev notify.Severity
	if req.Body.MinSeverity != nil {
		minSev = notify.Severity(*req.Body.MinSeverity)
	}
	created, err := svc.CreateChannel(ctx, notify.CreateChannelInput{
		WorkspaceID: wsID,
		ActorID:     actor.UserID,
		Name:        req.Body.Name,
		Kind:        notify.ChannelKind(req.Body.Kind),
		Enabled:     enabled,
		Events:      events,
		MinSeverity: minSev,
		Config:      channelConfigFromDTO(req.Body.Config),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateNotificationChannel201JSONResponse(notificationChannelDTO(created)), nil
}

// UpdateNotificationChannel modifies an existing workspace notification channel.
func (h *apiHandler) UpdateNotificationChannel(ctx context.Context, req generated.UpdateNotificationChannelRequestObject) (generated.UpdateNotificationChannelResponseObject, error) {
	svc, err := h.notifyService()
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
	in := notify.UpdateChannelInput{
		WorkspaceID: wsID,
		ActorID:     actor.UserID,
		ChannelID:   req.ChannelId,
		Name:        req.Body.Name,
		Enabled:     req.Body.Enabled,
		Events:      req.Body.Events,
	}
	if req.Body.MinSeverity != nil {
		sev := notify.Severity(*req.Body.MinSeverity)
		in.MinSeverity = &sev
	}
	if req.Body.Config != nil {
		cfg := channelConfigFromDTO(*req.Body.Config)
		in.Config = &cfg
	}
	updated, err := svc.UpdateChannel(ctx, in)
	if err != nil {
		return nil, err
	}
	return generated.UpdateNotificationChannel200JSONResponse(notificationChannelDTO(updated)), nil
}

// DeleteNotificationChannel removes a workspace notification channel.
func (h *apiHandler) DeleteNotificationChannel(ctx context.Context, req generated.DeleteNotificationChannelRequestObject) (generated.DeleteNotificationChannelResponseObject, error) {
	svc, err := h.notifyService()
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
	if err := svc.DeleteChannel(ctx, actor.UserID, wsID, req.ChannelId); err != nil {
		return nil, err
	}
	return generated.DeleteNotificationChannel204Response{}, nil
}

// TestNotificationChannel runs a synchronous test delivery on a workspace channel.
func (h *apiHandler) TestNotificationChannel(ctx context.Context, req generated.TestNotificationChannelRequestObject) (generated.TestNotificationChannelResponseObject, error) {
	svc, err := h.notifyService()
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
	delivery, err := svc.TestChannel(ctx, actor.UserID, wsID, req.ChannelId)
	if err != nil {
		return nil, err
	}
	return generated.TestNotificationChannel200JSONResponse(notificationDeliveryDTO(delivery)), nil
}

// ListNotificationDeliveries lists paginated external delivery attempts in a workspace.
func (h *apiHandler) ListNotificationDeliveries(ctx context.Context, req generated.ListNotificationDeliveriesRequestObject) (generated.ListNotificationDeliveriesResponseObject, error) {
	svc, err := h.notifyService()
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
	filter := notify.ListDeliveriesFilter{
		WorkspaceID: wsID,
		ChannelID:   derefString(req.Params.ChannelId),
		Limit:       derefInt(req.Params.Limit),
		Offset:      derefInt(req.Params.Offset),
	}
	if req.Params.Status != nil {
		st := notify.DeliveryStatus(*req.Params.Status)
		filter.Status = &st
	}
	page, err := svc.ListDeliveries(ctx, actor.UserID, filter)
	if err != nil {
		return nil, err
	}
	items := make([]generated.NotificationDelivery, len(page.Items))
	for i, d := range page.Items {
		items[i] = notificationDeliveryDTO(d)
	}
	return generated.ListNotificationDeliveries200JSONResponse{
		Items:  items,
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	}, nil
}

// RetryNotificationDelivery re-enqueues a failed external delivery onto the River notify queue.
func (h *apiHandler) RetryNotificationDelivery(ctx context.Context, req generated.RetryNotificationDeliveryRequestObject) (generated.RetryNotificationDeliveryResponseObject, error) {
	svc, err := h.notifyService()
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
	delivery, err := svc.RetryDelivery(ctx, actor.UserID, wsID, req.DeliveryId)
	if err != nil {
		return nil, err
	}
	return generated.RetryNotificationDelivery200JSONResponse(notificationDeliveryDTO(delivery)), nil
}
