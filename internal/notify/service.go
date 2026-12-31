package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
)

const (
	defaultPageLimit    = 30
	maxPageLimit        = 100
	maxPageOffset       = 1_000_000
	maxChannelNameLen   = 100
	maxTitleLen         = 200
	maxBodyLen          = 4_000
	maxEventFilters     = 32
	maxRecipientsPerMsg = 20
)

// Option configures optional dependencies on a notify Service.
type Option func(*Service)

// WithEventSink attaches a real-time workspace event sink (such as SSEBroker).
func WithEventSink(sink EventSink) Option {
	return func(s *Service) {
		s.events = sink
	}
}

// WithOutboundPolicy overrides SSRF/endpoint policy (used by integration tests).
func WithOutboundPolicy(policy OutboundPolicy) Option {
	return func(s *Service) {
		s.policy = policy
	}
}

// Service coordinates the unified cross-workspace message center and external channels.
type Service struct {
	store  Store
	access AccessChecker
	cipher SecretCipher
	clock  clock.Clock
	events EventSink
	policy OutboundPolicy
}

// New constructs a notify Service with explicit dependencies.
func New(store Store, access AccessChecker, cipher SecretCipher, clk clock.Clock, opts ...Option) (*Service, error) {
	if store == nil {
		return nil, errors.New("notify store is required")
	}
	if access == nil {
		return nil, errors.New("notify access checker is required")
	}
	if cipher == nil {
		return nil, errors.New("notify secret cipher is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	svc := &Service{
		store:  store,
		access: access,
		cipher: cipher,
		clock:  clk,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	return svc, nil
}

// ListMessages lists cross-workspace in-app notifications visible to actorID.
// Active workspace membership is enforced in SQL so removed members lose visibility immediately.
func (s *Service) ListMessages(ctx context.Context, actorID id.UserID, filter ListMessagesFilter) (MessagePage, error) {
	if actorID.IsZero() {
		return MessagePage{}, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if filter.WorkspaceID != nil {
		if err := s.access.CanReadWorkspace(ctx, actorID, *filter.WorkspaceID); err != nil {
			return MessagePage{}, err
		}
	}
	if filter.Category != nil && !validCategory(*filter.Category) {
		return MessagePage{}, apperr.InvalidArgument("INVALID_CATEGORY", "Unsupported notification category.")
	}
	if filter.Limit <= 0 {
		filter.Limit = defaultPageLimit
	}
	if filter.Limit > maxPageLimit {
		filter.Limit = maxPageLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Offset > maxPageOffset {
		filter.Offset = maxPageOffset
	}
	items, total, unread, err := s.store.ListMessages(ctx, actorID, filter)
	if err != nil {
		return MessagePage{}, fmt.Errorf("list notification messages: %w", err)
	}
	return MessagePage{
		Items:       items,
		Total:       total,
		UnreadCount: unread,
		Limit:       filter.Limit,
		Offset:      filter.Offset,
	}, nil
}

// MarkRead marks a single notification message as read for actorID.
func (s *Service) MarkRead(ctx context.Context, actorID id.UserID, messageID string) (Message, error) {
	if actorID.IsZero() {
		return Message{}, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if !id.ValidNotification(messageID) {
		return Message{}, notFound("NOTIFICATION_NOT_FOUND", "Notification not found.")
	}
	msg, err := s.store.MarkMessageRead(ctx, actorID, messageID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Message{}, notFound("NOTIFICATION_NOT_FOUND", "Notification not found.")
		}
		return Message{}, fmt.Errorf("mark notification read: %w", err)
	}
	return msg, nil
}

// Acknowledge marks a notification as acknowledged (and read) for actorID.
func (s *Service) Acknowledge(ctx context.Context, actorID id.UserID, messageID string) (Message, error) {
	if actorID.IsZero() {
		return Message{}, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if !id.ValidNotification(messageID) {
		return Message{}, notFound("NOTIFICATION_NOT_FOUND", "Notification not found.")
	}
	msg, err := s.store.AcknowledgeMessage(ctx, actorID, messageID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Message{}, notFound("NOTIFICATION_NOT_FOUND", "Notification not found.")
		}
		return Message{}, fmt.Errorf("acknowledge notification: %w", err)
	}
	return msg, nil
}

// MarkAllRead marks all unread messages for actorID (optionally restricted to one workspace) as read.
func (s *Service) MarkAllRead(ctx context.Context, actorID id.UserID, workspaceID *id.WorkspaceID) (int64, error) {
	if actorID.IsZero() {
		return 0, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if workspaceID != nil {
		if err := s.access.CanReadWorkspace(ctx, actorID, *workspaceID); err != nil {
			return 0, err
		}
	}
	updated, err := s.store.MarkAllMessagesRead(ctx, actorID, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("mark all notifications read: %w", err)
	}
	return updated, nil
}

// ListChannels lists workspace notification channels with redacted destination summaries only.
func (s *Service) ListChannels(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]Channel, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	channels, err := s.store.ListChannels(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list notification channels: %w", err)
	}
	return channels, nil
}

// CreateChannel validates, encrypts, and stores a workspace notification channel.
func (s *Service) CreateChannel(ctx context.Context, in CreateChannelInput) (Channel, error) {
	if in.WorkspaceID.IsZero() {
		return Channel{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Channel{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || !validText(name, maxChannelNameLen) {
		return Channel{}, apperr.InvalidArgument("INVALID_CHANNEL_NAME", "Channel name must be 1-100 valid characters.")
	}
	if !validChannelKind(in.Kind) {
		return Channel{}, apperr.InvalidArgument("INVALID_CHANNEL_KIND", "Unsupported notification channel kind.")
	}
	minSeverity := in.MinSeverity
	if minSeverity == "" {
		minSeverity = SeverityInfo
	}
	if !validSeverity(minSeverity) {
		return Channel{}, apperr.InvalidArgument("INVALID_SEVERITY", "Unsupported minimum severity.")
	}
	events, err := normalizeEvents(in.Events)
	if err != nil {
		return Channel{}, err
	}
	summary, normalizedCfg, err := s.validateAndSummarizeConfig(in.Kind, in.Config)
	if err != nil {
		return Channel{}, err
	}

	channelID := id.NewNotifyChannel()
	envelope, err := s.sealConfig(in.WorkspaceID, channelID, normalizedCfg)
	if err != nil {
		return Channel{}, fmt.Errorf("seal channel config: %w", err)
	}

	created, err := s.store.CreateChannel(ctx, ChannelRecord{
		Channel: Channel{
			ID:            channelID,
			WorkspaceID:   in.WorkspaceID,
			CreatedBy:     in.ActorID,
			Name:          name,
			Kind:          in.Kind,
			Enabled:       in.Enabled,
			Events:        events,
			MinSeverity:   minSeverity,
			TargetSummary: summary,
		},
		SecretEnvelope: envelope,
	}, in.ActorID)
	if err != nil {
		return Channel{}, fmt.Errorf("create notification channel: %w", err)
	}
	return created, nil
}

// UpdateChannel modifies an existing channel's metadata, filters, or encrypted transport config.
func (s *Service) UpdateChannel(ctx context.Context, in UpdateChannelInput) (Channel, error) {
	if in.WorkspaceID.IsZero() {
		return Channel{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidNotifyChannel(in.ChannelID) {
		return Channel{}, notFound("CHANNEL_NOT_FOUND", "Notification channel not found.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Channel{}, err
	}

	current, err := s.store.GetChannel(ctx, in.WorkspaceID, in.ChannelID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Channel{}, notFound("CHANNEL_NOT_FOUND", "Notification channel not found.")
		}
		return Channel{}, fmt.Errorf("load notification channel: %w", err)
	}

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || !validText(name, maxChannelNameLen) {
			return Channel{}, apperr.InvalidArgument("INVALID_CHANNEL_NAME", "Channel name must be 1-100 valid characters.")
		}
		current.Name = name
	}
	if in.Enabled != nil {
		current.Enabled = *in.Enabled
	}
	if in.MinSeverity != nil {
		if !validSeverity(*in.MinSeverity) {
			return Channel{}, apperr.InvalidArgument("INVALID_SEVERITY", "Unsupported minimum severity.")
		}
		current.MinSeverity = *in.MinSeverity
	}
	if in.Events != nil {
		events, nErr := normalizeEvents(*in.Events)
		if nErr != nil {
			return Channel{}, nErr
		}
		current.Events = events
	}
	if in.Config != nil {
		existingCfg, decErr := s.openConfig(in.WorkspaceID, current.ID, current.SecretEnvelope)
		if decErr != nil {
			return Channel{}, fmt.Errorf("open existing channel config: %w", decErr)
		}
		merged := mergeChannelConfig(existingCfg, *in.Config)
		summary, normalizedCfg, vErr := s.validateAndSummarizeConfig(current.Kind, merged)
		if vErr != nil {
			return Channel{}, vErr
		}
		envelope, sealErr := s.sealConfig(in.WorkspaceID, current.ID, normalizedCfg)
		if sealErr != nil {
			return Channel{}, fmt.Errorf("seal updated channel config: %w", sealErr)
		}
		current.TargetSummary = summary
		current.SecretEnvelope = envelope
	}

	updated, err := s.store.UpdateChannel(ctx, current, in.ActorID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Channel{}, notFound("CHANNEL_NOT_FOUND", "Notification channel not found.")
		}
		return Channel{}, fmt.Errorf("update notification channel: %w", err)
	}
	return updated, nil
}

// DeleteChannel removes a notification channel and its delivery history inside a workspace.
func (s *Service) DeleteChannel(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, channelID string) error {
	if workspaceID.IsZero() {
		return apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidNotifyChannel(channelID) {
		return notFound("CHANNEL_NOT_FOUND", "Notification channel not found.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}
	if err := s.store.DeleteChannel(ctx, workspaceID, channelID, actorID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return notFound("CHANNEL_NOT_FOUND", "Notification channel not found.")
		}
		return fmt.Errorf("delete notification channel: %w", err)
	}
	return nil
}

// TestChannel sends a synchronous test notification through the channel and records the delivery outcome.
func (s *Service) TestChannel(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, channelID string) (Delivery, error) {
	if workspaceID.IsZero() {
		return Delivery{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidNotifyChannel(channelID) {
		return Delivery{}, notFound("CHANNEL_NOT_FOUND", "Notification channel not found.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return Delivery{}, err
	}
	rec, err := s.store.GetChannel(ctx, workspaceID, channelID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Delivery{}, notFound("CHANNEL_NOT_FOUND", "Notification channel not found.")
		}
		return Delivery{}, fmt.Errorf("load channel for test: %w", err)
	}
	cfg, err := s.openConfig(workspaceID, rec.ID, rec.SecretEnvelope)
	if err != nil {
		return Delivery{}, fmt.Errorf("decrypt channel config: %w", err)
	}

	now := s.clock.Now().UTC()
	deliveryID := id.NewNotifyDelivery()
	payload := DeliveryPayload{
		DeliveryID:  deliveryID,
		WorkspaceID: workspaceID.String(),
		Category:    CategorySystem,
		EventType:   "notify.test",
		Severity:    SeverityInfo,
		Title:       "SoloMast 通知渠道连通性测试",
		Body:        fmt.Sprintf("渠道「%s」已成功接入 SoloMast 统一消息中心。", rec.Name),
		LinkPath:    "/settings?tab=notifications",
		OccurredAt:  now,
	}

	outcome, sendErr := deliverExternal(ctx, rec.Kind, cfg, payload, s.policy)
	status := DeliveryStatusSucceeded
	errMsg := ""
	var deliveredAt *time.Time
	if sendErr != nil {
		status = DeliveryStatusFailed
		errMsg = outcome.ErrorMessage
		if errMsg == "" {
			errMsg = "External notification test delivery failed."
		}
	} else {
		deliveredAt = &now
	}

	created, err := s.store.CreateTestDelivery(ctx, Delivery{
		ID:           deliveryID,
		WorkspaceID:  workspaceID,
		ChannelID:    rec.ID,
		ChannelName:  rec.Name,
		ChannelKind:  rec.Kind,
		EventType:    payload.EventType,
		Title:        payload.Title,
		Status:       status,
		AttemptCount: 1,
		HTTPStatus:   clampInt32(outcome.HTTPStatus),
		ErrorMessage: errMsg,
		DeliveredAt:  deliveredAt,
	})
	if err != nil {
		return Delivery{}, fmt.Errorf("persist test delivery: %w", err)
	}
	_ = s.store.UpdateChannelStatus(ctx, workspaceID, rec.ID, string(status), errMsg, &now)
	return created, nil
}

// ListDeliveries returns paginated external delivery history for a workspace.
func (s *Service) ListDeliveries(ctx context.Context, actorID id.UserID, filter ListDeliveriesFilter) (DeliveryPage, error) {
	if filter.WorkspaceID.IsZero() {
		return DeliveryPage{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, filter.WorkspaceID); err != nil {
		return DeliveryPage{}, err
	}
	if filter.ChannelID != "" && !id.ValidNotifyChannel(filter.ChannelID) {
		return DeliveryPage{}, apperr.InvalidArgument("INVALID_CHANNEL_ID", "Invalid channel filter.")
	}
	if filter.Status != nil && !validDeliveryStatus(*filter.Status) {
		return DeliveryPage{}, apperr.InvalidArgument("INVALID_STATUS", "Unsupported delivery status.")
	}
	if filter.Limit <= 0 {
		filter.Limit = defaultPageLimit
	}
	if filter.Limit > maxPageLimit {
		filter.Limit = maxPageLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Offset > maxPageOffset {
		filter.Offset = maxPageOffset
	}
	items, total, err := s.store.ListDeliveries(ctx, filter)
	if err != nil {
		return DeliveryPage{}, fmt.Errorf("list notification deliveries: %w", err)
	}
	return DeliveryPage{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}, nil
}

// RetryDelivery re-enqueues a failed external delivery onto the River notify queue.
func (s *Service) RetryDelivery(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, deliveryID string) (Delivery, error) {
	if workspaceID.IsZero() {
		return Delivery{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidNotifyDelivery(deliveryID) {
		return Delivery{}, notFound("DELIVERY_NOT_FOUND", "Delivery record not found.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return Delivery{}, err
	}
	delivery, err := s.store.RequeueDelivery(ctx, workspaceID, deliveryID, actorID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Delivery{}, notFound("DELIVERY_NOT_FOUND", "Delivery record not found.")
		}
		return Delivery{}, fmt.Errorf("retry notification delivery: %w", err)
	}
	return delivery, nil
}

// Dispatch creates in-app messages for workspace members and enqueues external channel deliveries.
func (s *Service) Dispatch(ctx context.Context, in DispatchInput) (DispatchResult, error) {
	if in.WorkspaceID.IsZero() {
		return DispatchResult{}, errors.New("workspace ID is required")
	}
	cat := in.Category
	if !validCategory(cat) {
		cat = CategorySystem
	}
	sev := in.Severity
	if !validSeverity(sev) {
		sev = SeverityInfo
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return DispatchResult{}, errors.New("notification title is required")
	}
	if utf8.RuneCountInString(title) > maxTitleLen {
		title = string([]rune(title)[:maxTitleLen])
	}
	body := strings.TrimSpace(in.Body)
	if utf8.RuneCountInString(body) > maxBodyLen {
		body = string([]rune(body)[:maxBodyLen])
	}
	eventType := strings.TrimSpace(in.EventType)
	if eventType == "" {
		eventType = string(cat) + ".event"
	}

	recipients := in.RecipientUserIDs
	if len(recipients) == 0 {
		var err error
		recipients, err = s.store.ListWorkspaceMemberIDs(ctx, in.WorkspaceID)
		if err != nil {
			return DispatchResult{}, fmt.Errorf("list workspace notification recipients: %w", err)
		}
	}

	now := s.clock.Now().UTC()
	messages := make([]Message, 0, len(recipients))
	firstMsgID := ""
	for _, uid := range recipients {
		if uid.IsZero() {
			continue
		}
		msgID := id.NewNotification()
		if firstMsgID == "" {
			firstMsgID = msgID
		}
		messages = append(messages, Message{
			ID:              msgID,
			WorkspaceID:     in.WorkspaceID,
			RecipientUserID: uid,
			Category:        cat,
			EventType:       eventType,
			Severity:        sev,
			Title:           title,
			Body:            body,
			LinkPath:        strings.TrimSpace(in.LinkPath),
			ResourceType:    strings.TrimSpace(in.ResourceType),
			ResourceID:      strings.TrimSpace(in.ResourceID),
			CreatedAt:       now,
		})
	}

	channels, err := s.store.ListEnabledChannels(ctx, in.WorkspaceID)
	if err != nil {
		return DispatchResult{}, fmt.Errorf("list enabled notification channels: %w", err)
	}
	deliveries := make([]Delivery, 0, len(channels))
	for _, ch := range channels {
		if !channelMatches(ch.Channel, cat, eventType, sev) {
			continue
		}
		deliveries = append(deliveries, Delivery{
			ID:          id.NewNotifyDelivery(),
			WorkspaceID: in.WorkspaceID,
			ChannelID:   ch.ID,
			MessageID:   firstMsgID,
			EventType:   eventType,
			Title:       title,
			Status:      DeliveryStatusQueued,
			CreatedAt:   now,
		})
	}

	if len(messages) == 0 && len(deliveries) == 0 {
		return DispatchResult{}, nil
	}
	if err := s.store.DispatchTx(ctx, in.WorkspaceID, messages, deliveries); err != nil {
		return DispatchResult{}, fmt.Errorf("dispatch notifications: %w", err)
	}
	if s.events != nil && len(messages) > 0 {
		s.events.PublishWorkspaceEvent(in.WorkspaceID, "notification.created", map[string]any{
			"category":  string(cat),
			"eventType": eventType,
			"severity":  string(sev),
			"title":     title,
		})
	}
	return DispatchResult{
		MessageCount:  len(messages),
		DeliveryCount: len(deliveries),
	}, nil
}

// ExecuteDelivery executes a queued external notification delivery from the River notify worker.
func (s *Service) ExecuteDelivery(ctx context.Context, workspaceID id.WorkspaceID, deliveryID string) error {
	if workspaceID.IsZero() || !id.ValidNotifyDelivery(deliveryID) {
		return ErrNotFound
	}
	delivery, err := s.store.GetDelivery(ctx, workspaceID, deliveryID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return fmt.Errorf("load delivery: %w", err)
	}
	if delivery.Status == DeliveryStatusSucceeded {
		return nil
	}

	rec, err := s.store.GetChannel(ctx, workspaceID, delivery.ChannelID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			_, _ = s.store.RecordDeliveryResult(ctx, workspaceID, deliveryID, DeliveryStatusFailed, 0, "Channel was deleted before delivery.", nil)
			return nil
		}
		return fmt.Errorf("load delivery channel: %w", err)
	}
	if !rec.Enabled {
		_, _ = s.store.RecordDeliveryResult(ctx, workspaceID, deliveryID, DeliveryStatusFailed, 0, "Channel is disabled.", nil)
		return nil
	}

	cfg, decErr := s.openConfig(workspaceID, rec.ID, rec.SecretEnvelope)
	if decErr != nil {
		_, _ = s.store.RecordDeliveryResult(ctx, workspaceID, deliveryID, DeliveryStatusFailed, 0, "Failed to decrypt channel credentials.", nil)
		//nolint:nilerr // Permanent decryption failure is recorded on the delivery row; retrying cannot recover it.
		return nil
	}

	now := s.clock.Now().UTC()
	payload := DeliveryPayload{
		DeliveryID:  delivery.ID,
		WorkspaceID: workspaceID.String(),
		Category:    categoryFromEvent(delivery.EventType),
		EventType:   delivery.EventType,
		Severity:    rec.MinSeverity,
		Title:       delivery.Title,
		Body:        delivery.Title,
		OccurredAt:  now,
	}

	outcome, sendErr := deliverExternal(ctx, rec.Kind, cfg, payload, s.policy)
	if sendErr != nil {
		errMsg := outcome.ErrorMessage
		if errMsg == "" {
			errMsg = "External notification delivery failed."
		}
		_, _ = s.store.RecordDeliveryResult(ctx, workspaceID, deliveryID, DeliveryStatusFailed, outcome.HTTPStatus, errMsg, nil)
		_ = s.store.UpdateChannelStatus(ctx, workspaceID, rec.ID, string(DeliveryStatusFailed), errMsg, nil)
		// Do not retry SSRF-blocked destinations.
		if errors.Is(sendErr, ErrOutboundBlocked) {
			return nil
		}
		return sendErr
	}

	if _, err := s.store.RecordDeliveryResult(ctx, workspaceID, deliveryID, DeliveryStatusSucceeded, outcome.HTTPStatus, "", &now); err != nil {
		return fmt.Errorf("record delivery success: %w", err)
	}
	_ = s.store.UpdateChannelStatus(ctx, workspaceID, rec.ID, string(DeliveryStatusSucceeded), "", nil)
	return nil
}

func (s *Service) sealConfig(wsID id.WorkspaceID, channelID string, cfg ChannelConfig) (string, error) {
	raw, err := json.Marshal(cfg) //nolint:gosec // G117: marshaled credentials are immediately AES-256-GCM sealed below and never logged.
	if err != nil {
		return "", err
	}
	return s.cipher.Encrypt(string(raw), channelAAD(wsID, channelID))
}

func (s *Service) openConfig(wsID id.WorkspaceID, channelID, envelope string) (ChannelConfig, error) {
	plain, err := s.cipher.Decrypt(envelope, channelAAD(wsID, channelID))
	if err != nil {
		return ChannelConfig{}, err
	}
	var cfg ChannelConfig
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return ChannelConfig{}, err
	}
	return cfg, nil
}

func channelAAD(wsID id.WorkspaceID, channelID string) string {
	return "notify:channel:" + wsID.String() + ":" + channelID
}

func (s *Service) validateAndSummarizeConfig(kind ChannelKind, in ChannelConfig) (string, ChannelConfig, error) {
	out := ChannelConfig{}
	switch kind {
	case ChannelKindFeishu, ChannelKindWebhook:
		u, err := parseSafeHTTPURL(in.WebhookURL, s.policy.AllowLoopback)
		if err != nil {
			return "", ChannelConfig{}, apperr.InvalidArgument("INVALID_WEBHOOK_URL", err.Error())
		}
		out.WebhookURL = strings.TrimSpace(in.WebhookURL)
		out.SigningSecret = strings.TrimSpace(in.SigningSecret)
		return summarizeURL(u), out, nil

	case ChannelKindEmailResend:
		apiKey := strings.TrimSpace(in.APIKey)
		if apiKey == "" {
			return "", ChannelConfig{}, apperr.InvalidArgument("INVALID_API_KEY", "Resend API key is required.")
		}
		from, err := validateEmail(in.FromEmail)
		if err != nil {
			return "", ChannelConfig{}, apperr.InvalidArgument("INVALID_FROM_EMAIL", "Valid sender email is required.")
		}
		to, err := validateEmailList(in.ToEmails)
		if err != nil {
			return "", ChannelConfig{}, apperr.InvalidArgument("INVALID_TO_EMAILS", err.Error())
		}
		out.APIKey = apiKey
		out.FromEmail = from
		out.ToEmails = to
		return fmt.Sprintf("Resend -> %s", strings.Join(to, ", ")), out, nil

	case ChannelKindEmailSMTP:
		host := strings.TrimSpace(in.SMTPHost)
		if host == "" || (!s.policy.AllowLoopback && isBlockedHostname(host)) {
			return "", ChannelConfig{}, apperr.InvalidArgument("INVALID_SMTP_HOST", "Valid public SMTP host is required.")
		}
		port := in.SMTPPort
		if port == 0 {
			port = 587
		}
		if port < 1 || port > 65535 {
			return "", ChannelConfig{}, apperr.InvalidArgument("INVALID_SMTP_PORT", "SMTP port must be between 1 and 65535.")
		}
		from, err := validateEmail(in.FromEmail)
		if err != nil {
			return "", ChannelConfig{}, apperr.InvalidArgument("INVALID_FROM_EMAIL", "Valid sender email is required.")
		}
		to, err := validateEmailList(in.ToEmails)
		if err != nil {
			return "", ChannelConfig{}, apperr.InvalidArgument("INVALID_TO_EMAILS", err.Error())
		}
		out.SMTPHost = host
		out.SMTPPort = port
		out.SMTPUsername = strings.TrimSpace(in.SMTPUsername)
		out.SMTPPassword = in.SMTPPassword
		out.SMTPUseTLS = in.SMTPUseTLS
		out.FromEmail = from
		out.ToEmails = to
		return fmt.Sprintf("%s:%d -> %s", host, port, strings.Join(to, ", ")), out, nil
	default:
		return "", ChannelConfig{}, apperr.InvalidArgument("INVALID_CHANNEL_KIND", "Unsupported notification channel kind.")
	}
}

func mergeChannelConfig(existing, patch ChannelConfig) ChannelConfig {
	merged := existing
	if strings.TrimSpace(patch.WebhookURL) != "" {
		merged.WebhookURL = patch.WebhookURL
	}
	if strings.TrimSpace(patch.SigningSecret) != "" {
		merged.SigningSecret = patch.SigningSecret
	}
	if strings.TrimSpace(patch.APIKey) != "" {
		merged.APIKey = patch.APIKey
	}
	if strings.TrimSpace(patch.FromEmail) != "" {
		merged.FromEmail = patch.FromEmail
	}
	if len(patch.ToEmails) > 0 {
		merged.ToEmails = patch.ToEmails
	}
	if strings.TrimSpace(patch.SMTPHost) != "" {
		merged.SMTPHost = patch.SMTPHost
	}
	if patch.SMTPPort > 0 {
		merged.SMTPPort = patch.SMTPPort
	}
	if strings.TrimSpace(patch.SMTPUsername) != "" {
		merged.SMTPUsername = patch.SMTPUsername
	}
	if patch.SMTPPassword != "" {
		merged.SMTPPassword = patch.SMTPPassword
	}
	merged.SMTPUseTLS = patch.SMTPUseTLS
	return merged
}

func summarizeURL(u *url.URL) string {
	path := u.Path
	if len(path) > 18 {
		path = path[:14] + "…"
	}
	return u.Host + path
}

func validateEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address == "" {
		return "", errors.New("invalid email address")
	}
	return addr.Address, nil
}

func validateEmailList(raw []string) ([]string, error) {
	if len(raw) == 0 || len(raw) > maxRecipientsPerMsg {
		return nil, fmt.Errorf("provide between 1 and %d recipient email addresses", maxRecipientsPerMsg)
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		addr, err := validateEmail(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid recipient email %q", entry)
		}
		if !slices.Contains(out, addr) {
			out = append(out, addr)
		}
	}
	return out, nil
}

func normalizeEvents(raw []string) ([]string, error) {
	if len(raw) > maxEventFilters {
		return nil, apperr.InvalidArgument("TOO_MANY_EVENTS", "Too many event filters.")
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		clean := strings.ToLower(strings.TrimSpace(item))
		if clean == "" || clean == "*" {
			continue
		}
		if !validText(clean, 64) {
			return nil, apperr.InvalidArgument("INVALID_EVENT_FILTER", "Invalid event filter value.")
		}
		if !slices.Contains(out, clean) {
			out = append(out, clean)
		}
	}
	return out, nil
}

func channelMatches(ch Channel, cat Category, eventType string, sev Severity) bool {
	if !ch.Enabled {
		return false
	}
	if severityRank(sev) < severityRank(ch.MinSeverity) {
		return false
	}
	if len(ch.Events) == 0 {
		return true
	}
	catStr := strings.ToLower(string(cat))
	evStr := strings.ToLower(eventType)
	for _, sub := range ch.Events {
		if sub == catStr || sub == evStr || strings.HasPrefix(evStr, sub+".") {
			return true
		}
	}
	return false
}

func severityRank(s Severity) int {
	switch s {
	case SeverityInfo:
		return 1
	case SeverityWarn:
		return 2
	case SeverityCritical:
		return 3
	default:
		return 0
	}
}

func categoryFromEvent(eventType string) Category {
	prefix, _, _ := strings.Cut(strings.ToLower(eventType), ".")
	if validCategory(Category(prefix)) {
		return Category(prefix)
	}
	return CategorySystem
}

func validCategory(c Category) bool {
	switch c {
	case CategoryFeedback, CategoryGit, CategoryProject, CategorySystem, CategorySecurity:
		return true
	default:
		return false
	}
}

func validSeverity(s Severity) bool {
	switch s {
	case SeverityInfo, SeverityWarn, SeverityCritical:
		return true
	default:
		return false
	}
}

func validChannelKind(k ChannelKind) bool {
	switch k {
	case ChannelKindFeishu, ChannelKindWebhook, ChannelKindEmailResend, ChannelKindEmailSMTP:
		return true
	default:
		return false
	}
}

func validDeliveryStatus(st DeliveryStatus) bool {
	switch st {
	case DeliveryStatusQueued, DeliveryStatusSucceeded, DeliveryStatusFailed:
		return true
	default:
		return false
	}
}

func validText(s string, maxRunes int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= maxRunes
}

func clampInt32(v int) int32 {
	if v < 0 {
		return 0
	}
	if v > 1<<31-1 {
		return 1<<31 - 1
	}
	return int32(v)
}

func notFound(code, msg string) error {
	return apperr.NotFound(code, msg)
}
