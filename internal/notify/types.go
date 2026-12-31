// Package notify implements the unified cross-workspace message center and
// SSRF-protected external notification channels (Feishu, Webhook, Resend, SMTP).
package notify

import (
	"context"
	"errors"
	"time"

	"solomast/internal/platform/id"
)

// Category classifies an in-app notification message by source domain.
type Category string

const (
	// CategoryFeedback marks messages originating from user feedback portals.
	CategoryFeedback Category = "feedback"
	// CategoryGit marks messages originating from Git hosting or pull requests.
	CategoryGit Category = "git"
	// CategoryProject marks messages originating from project tasks or milestones.
	CategoryProject Category = "project"
	// CategorySystem marks messages originating from system tasks or diagnostics.
	CategorySystem Category = "system"
	// CategorySecurity marks messages originating from access or security events.
	CategorySecurity Category = "security"
)

// Severity grades notification urgency for filtering and channel thresholds.
type Severity string

const (
	// SeverityInfo denotes ordinary informational notifications.
	SeverityInfo Severity = "info"
	// SeverityWarn denotes warnings requiring attention.
	SeverityWarn Severity = "warn"
	// SeverityCritical denotes high-priority alerts.
	SeverityCritical Severity = "critical"
)

// ChannelKind enumerates supported external notification transports.
type ChannelKind string

const (
	// ChannelKindFeishu delivers messages to a Feishu custom bot webhook.
	ChannelKindFeishu ChannelKind = "feishu"
	// ChannelKindWebhook delivers signed JSON payloads to a generic HTTP endpoint.
	ChannelKindWebhook ChannelKind = "webhook"
	// ChannelKindEmailResend delivers transactional email via the Resend REST API.
	ChannelKindEmailResend ChannelKind = "email_resend"
	// ChannelKindEmailSMTP delivers transactional email via an SMTP server.
	ChannelKindEmailSMTP ChannelKind = "email_smtp"
)

// DeliveryStatus tracks the lifecycle of one outbound channel delivery attempt.
type DeliveryStatus string

const (
	// DeliveryStatusQueued indicates the delivery is waiting for River worker execution.
	DeliveryStatusQueued DeliveryStatus = "queued"
	// DeliveryStatusSucceeded indicates the external endpoint accepted the payload.
	DeliveryStatusSucceeded DeliveryStatus = "succeeded"
	// DeliveryStatusFailed indicates the attempt failed and may be retried.
	DeliveryStatusFailed DeliveryStatus = "failed"
)

// ErrNotFound signals a missing notification, channel, or delivery record.
var ErrNotFound = errors.New("notification resource not found")

// Message represents a persisted in-app notification for a single user.
type Message struct {
	ID              string
	WorkspaceID     id.WorkspaceID
	WorkspaceName   string
	RecipientUserID id.UserID
	Category        Category
	EventType       string
	Severity        Severity
	Title           string
	Body            string
	LinkPath        string
	ResourceType    string
	ResourceID      string
	ReadAt          *time.Time
	AcknowledgedAt  *time.Time
	CreatedAt       time.Time
}

// MessagePage bundles paginated inbox notifications with the caller's unread counter.
type MessagePage struct {
	Items       []Message
	Total       int64
	UnreadCount int64
	Limit       int
	Offset      int
}

// ListMessagesFilter narrows cross-workspace inbox queries for the current user.
type ListMessagesFilter struct {
	WorkspaceID *id.WorkspaceID
	Category    *Category
	UnreadOnly  bool
	Limit       int
	Offset      int
}

// Channel represents a workspace notification channel without plaintext secrets.
type Channel struct {
	ID            string
	WorkspaceID   id.WorkspaceID
	CreatedBy     id.UserID
	Name          string
	Kind          ChannelKind
	Enabled       bool
	Events        []string
	MinSeverity   Severity
	TargetSummary string
	LastStatus    string
	LastError     string
	LastTestedAt  *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ChannelRecord pairs a persisted Channel with its encrypted secret envelope for worker execution.
type ChannelRecord struct {
	Channel
	SecretEnvelope string
}

// ChannelConfig holds plaintext transport parameters before envelope encryption.
type ChannelConfig struct {
	WebhookURL    string   `json:"webhookUrl,omitempty"`
	SigningSecret string   `json:"signingSecret,omitempty"`
	APIKey        string   `json:"apiKey,omitempty"`
	FromEmail     string   `json:"fromEmail,omitempty"`
	ToEmails      []string `json:"toEmails,omitempty"`
	SMTPHost      string   `json:"smtpHost,omitempty"`
	SMTPPort      int      `json:"smtpPort,omitempty"`
	SMTPUsername  string   `json:"smtpUsername,omitempty"`
	SMTPPassword  string   `json:"smtpPassword,omitempty"`
	SMTPUseTLS    bool     `json:"smtpUseTls,omitempty"`
}

// CreateChannelInput carries validated parameters to create a workspace notification channel.
type CreateChannelInput struct {
	WorkspaceID id.WorkspaceID
	ActorID     id.UserID
	Name        string
	Kind        ChannelKind
	Enabled     bool
	Events      []string
	MinSeverity Severity
	Config      ChannelConfig
}

// UpdateChannelInput carries mutable fields for updating an existing channel.
type UpdateChannelInput struct {
	WorkspaceID id.WorkspaceID
	ActorID     id.UserID
	ChannelID   string
	Name        *string
	Enabled     *bool
	Events      *[]string
	MinSeverity *Severity
	Config      *ChannelConfig
}

// Delivery represents one external delivery record for a workspace channel.
type Delivery struct {
	ID           string
	WorkspaceID  id.WorkspaceID
	ChannelID    string
	ChannelName  string
	ChannelKind  ChannelKind
	MessageID    string
	EventType    string
	Title        string
	Status       DeliveryStatus
	AttemptCount int32
	HTTPStatus   int32
	ErrorMessage string
	CreatedAt    time.Time
	DeliveredAt  *time.Time
}

// DeliveryPage bundles paginated delivery history for a workspace.
type DeliveryPage struct {
	Items  []Delivery
	Total  int64
	Limit  int
	Offset int
}

// ListDeliveriesFilter narrows delivery history queries inside a workspace.
type ListDeliveriesFilter struct {
	WorkspaceID id.WorkspaceID
	ChannelID   string
	Status      *DeliveryStatus
	Limit       int
	Offset      int
}

// DispatchInput triggers both in-app inbox notifications and matching external deliveries.
type DispatchInput struct {
	WorkspaceID  id.WorkspaceID
	Category     Category
	EventType    string
	Severity     Severity
	Title        string
	Body         string
	LinkPath     string
	ResourceType string
	ResourceID   string
	// RecipientUserIDs optionally overrides default active workspace members.
	RecipientUserIDs []id.UserID
}

// DispatchResult reports how many in-app messages and external deliveries were created.
type DispatchResult struct {
	MessageCount  int
	DeliveryCount int
}

// OutboundPolicy controls SSRF guardrails and test endpoint overrides for external transports.
type OutboundPolicy struct {
	// AllowLoopback permits 127.0.0.1 / ::1 destinations in isolated integration tests only.
	AllowLoopback bool
	// ResendBaseURL overrides https://api.resend.com for local test receivers.
	ResendBaseURL string
}

// AccessChecker verifies workspace read/write authorization.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// EventSink broadcasts real-time workspace events (such as SSE notifications).
type EventSink interface {
	PublishWorkspaceEvent(workspaceID id.WorkspaceID, eventType string, payload any)
}

// SecretCipher seals and opens channel credentials with domain-bound associated data.
type SecretCipher interface {
	Encrypt(plaintext, aad string) (string, error)
	Decrypt(envelope, aad string) (string, error)
}

// DeliveryPayload is the normalized event body handed to external channel transports.
type DeliveryPayload struct {
	DeliveryID  string
	WorkspaceID string
	Category    Category
	EventType   string
	Severity    Severity
	Title       string
	Body        string
	LinkPath    string
	OccurredAt  time.Time
}

// DeliveryOutcome records the HTTP status and sanitized error summary of one delivery attempt.
type DeliveryOutcome struct {
	HTTPStatus   int
	ErrorMessage string
}

// Store defines PostgreSQL persistence required by the notify domain service.
type Store interface {
	ListMessages(ctx context.Context, userID id.UserID, filter ListMessagesFilter) ([]Message, int64, int64, error)
	MarkMessageRead(ctx context.Context, userID id.UserID, messageID string) (Message, error)
	AcknowledgeMessage(ctx context.Context, userID id.UserID, messageID string) (Message, error)
	MarkAllMessagesRead(ctx context.Context, userID id.UserID, workspaceID *id.WorkspaceID) (int64, error)

	ListChannels(ctx context.Context, workspaceID id.WorkspaceID) ([]Channel, error)
	GetChannel(ctx context.Context, workspaceID id.WorkspaceID, channelID string) (ChannelRecord, error)
	CreateChannel(ctx context.Context, rec ChannelRecord, actorID id.UserID) (Channel, error)
	UpdateChannel(ctx context.Context, rec ChannelRecord, actorID id.UserID) (Channel, error)
	DeleteChannel(ctx context.Context, workspaceID id.WorkspaceID, channelID string, actorID id.UserID) error
	UpdateChannelStatus(ctx context.Context, workspaceID id.WorkspaceID, channelID, status, lastError string, testedAt *time.Time) error

	ListDeliveries(ctx context.Context, filter ListDeliveriesFilter) ([]Delivery, int64, error)
	GetDelivery(ctx context.Context, workspaceID id.WorkspaceID, deliveryID string) (Delivery, error)
	CreateTestDelivery(ctx context.Context, d Delivery) (Delivery, error)
	RecordDeliveryResult(ctx context.Context, workspaceID id.WorkspaceID, deliveryID string, status DeliveryStatus, httpStatus int, errMsg string, deliveredAt *time.Time) (Delivery, error)
	RequeueDelivery(ctx context.Context, workspaceID id.WorkspaceID, deliveryID string, actorID id.UserID) (Delivery, error)

	DispatchTx(ctx context.Context, wsID id.WorkspaceID, messages []Message, deliveries []Delivery) error
	ListWorkspaceMemberIDs(ctx context.Context, workspaceID id.WorkspaceID) ([]id.UserID, error)
	ListEnabledChannels(ctx context.Context, workspaceID id.WorkspaceID) ([]ChannelRecord, error)
}
