package delivery

import (
	"context"
	"errors"
	"slices"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// Webhook stores a vault reference, never the signing key.
type Webhook struct {
	ID, CreatedBy          string
	ConfigVersion          int64
	TargetURL              string `json:"-"`
	SecretID               *string
	RequiresSecret, Active bool
	Events                 []string
	CreatedAt, UpdatedAt   time.Time
}

// WebhookPatch distinguishes unchanged fields from an explicit signing opt-out.
type WebhookPatch struct {
	TargetURL, SecretID *string
	Events              *[]string
	Active              *bool
}

// WebhookDelivery retains a stable receiver identifier across River jobs.
type WebhookDelivery struct {
	ID, WorkspaceID, RepositoryID, WebhookID, EventID, EventType string
	Payload                                                      []byte `json:"-"`
	Status                                                       string
	JobID, WebhookConfigVersion                                  int64
	Attempts, LastStatusCode                                     int32
	LastResponseSummary, LastError                               string
	DurationMS                                                   int32
	CreatedAt, UpdatedAt                                         time.Time
	DeliveredAt                                                  *time.Time
}

// WebhookEvent contains only the explicit event projection, never subscription data.
type WebhookEvent struct {
	ID           string         `json:"eventId"`
	Type         string         `json:"eventType"`
	RepositoryID string         `json:"repositoryId"`
	Action       string         `json:"action"`
	Data         map[string]any `json:"data,omitempty"`
}

// WebhookStore binds delivery creation and queue insertion to one transaction.
type WebhookStore interface {
	Webhooks(context.Context, Repository, string) ([]Webhook, error)
	SaveWebhook(context.Context, Repository, string, Webhook) (Webhook, error)
	DeleteWebhook(context.Context, Repository, string, string) error
	Dispatch(context.Context, Repository, WebhookEvent) error
	QueueWebhook(context.Context, Repository, string, string, string) (WebhookDelivery, error)
	Deliveries(context.Context, Repository, string, int32, int32) ([]WebhookDelivery, error)
	WebhookJob(context.Context, string, string, int64) (WebhookDelivery, Webhook, error)
	FinishDelivery(context.Context, WebhookDelivery) error
}

// WebhookService coordinates subscription management and deferred delivery.
type WebhookService struct {
	git     *Service
	store   WebhookStore
	secrets SecretResolver
	onError func(string)
	// Policy is zero in production. Loopback exceptions are injected only by tests.
	Policy OutboundPolicy
}

// NewWebhookService connects post-commit events before the panel starts serving.
func NewWebhookService(git *Service, store WebhookStore, secrets SecretResolver, onError func(string)) *WebhookService {
	h := &WebhookService{git: git, store: store, secrets: secrets, onError: onError}
	git.webhooks = h
	return h
}

func (s *Service) emit(ctx context.Context, r Repository, key, kind, action string, data map[string]any) {
	if s.webhooks == nil {
		return
	}
	// A completed Git mutation survives both disconnects and queue failures.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	event := WebhookEvent{ID: key, Type: kind, RepositoryID: r.ID, Action: action, Data: data}
	if err := s.webhooks.store.Dispatch(finish, r, event); err != nil && s.webhooks.onError != nil {
		s.webhooks.onError(kind)
	}
}

func (s *Service) pullEvent(ctx context.Context, r Repository, p PullRequest, action string) {
	key := id.NewEvent().String()
	if action == "merged" {
		key = p.ID
	}
	s.emit(ctx, r, key, "pull_request", action, map[string]any{"pullRequestId": p.ID, "number": p.Number, "state": p.State, "headOid": p.CurrentRevision.HeadOID, "targetBranch": p.TargetBranch})
	if action == "merged" {
		s.emit(ctx, r, "merge:"+p.ID, "push", "merge", map[string]any{"branch": p.TargetBranch, "commitOid": p.MergeCommitOID})
	}
}

func (h *WebhookService) admin(ctx context.Context, a Scope, repo string) (Repository, error) {
	r, err := h.git.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return Repository{}, err
	}
	return r, r.ready()
}

// ListWebhooks reveals endpoint configuration only to repository administrators.
func (h *WebhookService) ListWebhooks(ctx context.Context, a Scope, repo string) ([]Webhook, error) {
	r, err := h.admin(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	return h.store.Webhooks(ctx, r, "")
}

func invalidWebhook() error {
	return apperr.InvalidArgument("INVALID_WEBHOOK", "Invalid HTTPS endpoint, secret reference or event selection.")
}

func (h *WebhookService) save(ctx context.Context, r Repository, a Scope, v Webhook, p WebhookPatch) (Webhook, error) {
	if p == (WebhookPatch{}) {
		return Webhook{}, invalidWebhook()
	}
	v.TargetURL = ruleValue(p.TargetURL, v.TargetURL)
	v.Events = ruleValue(p.Events, v.Events)
	v.Active = ruleValue(p.Active, v.Active)
	if _, err := ValidateWebhookURL(v.TargetURL); err != nil || len(v.Events) < 1 || len(v.Events) > 3 {
		return Webhook{}, invalidWebhook()
	}
	for i, e := range v.Events {
		if !slices.Contains([]string{"push", "pull_request", "release"}, e) || slices.Contains(v.Events[:i], e) {
			return Webhook{}, invalidWebhook()
		}
	}
	if p.SecretID != nil {
		v.SecretID = nil
		v.RequiresSecret = *p.SecretID != ""
		if v.RequiresSecret {
			v.SecretID = p.SecretID
		}
	}
	// Changing an endpoint must not let a different admin use a personal signing key.
	if v.SecretID != nil && (p.SecretID != nil || p.TargetURL != nil) {
		key, err := id.ParseSecret(*v.SecretID)
		if err != nil {
			return Webhook{}, invalidWebhook()
		}
		if err = checkGitSecret(ctx, h.secrets, a.User, a.Workspace, key, false); err != nil {
			return Webhook{}, err
		}
		if v.CreatedBy != a.User.String() {
			if err = checkGitSecret(ctx, h.secrets, id.UserID(v.CreatedBy), a.Workspace, key, false); err != nil {
				return Webhook{}, err
			}
		}
	}
	return h.store.SaveWebhook(ctx, r, a.User.String(), v)
}

// CreateWebhook requires explicit subscriptions and validates the vault reference.
func (h *WebhookService) CreateWebhook(ctx context.Context, a Scope, repo string, p WebhookPatch) (Webhook, error) {
	r, err := h.admin(ctx, a, repo)
	if err != nil {
		return Webhook{}, err
	}
	return h.save(ctx, r, a, Webhook{ID: id.NewGitWebhook(), CreatedBy: a.User.String(), Active: true}, p)
}

func (h *WebhookService) lookup(ctx context.Context, r Repository, key string) (Webhook, error) {
	if !id.ValidGitWebhook(key) {
		return Webhook{}, Missing()
	}
	rows, err := h.store.Webhooks(ctx, r, key)
	if err != nil {
		return Webhook{}, err
	}
	if len(rows) == 0 {
		return Webhook{}, Missing()
	}
	return rows[0], nil
}

// UpdateWebhook preserves the signing requirement after a vault deletion.
func (h *WebhookService) UpdateWebhook(ctx context.Context, a Scope, repo, key string, p WebhookPatch) (Webhook, error) {
	r, err := h.admin(ctx, a, repo)
	if err != nil {
		return Webhook{}, err
	}
	v, err := h.lookup(ctx, r, key)
	if err != nil {
		return Webhook{}, err
	}
	return h.save(ctx, r, a, v, p)
}

// DeleteWebhook removes the subscription and pending delivery snapshots.
func (h *WebhookService) DeleteWebhook(ctx context.Context, a Scope, repo, key string) error {
	r, err := h.admin(ctx, a, repo)
	if err != nil {
		return err
	}
	if !id.ValidGitWebhook(key) {
		return Missing()
	}
	return h.store.DeleteWebhook(ctx, r, a.User.String(), key)
}

// ListWebhookDeliveries exposes redacted outcomes instead of event bodies.
func (h *WebhookService) ListWebhookDeliveries(ctx context.Context, a Scope, repo, hook string, limit, offset int32) ([]WebhookDelivery, error) {
	r, err := h.admin(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	if err = validPage(limit, offset); err != nil {
		return nil, err
	}
	if _, err = h.lookup(ctx, r, hook); err != nil {
		return nil, err
	}
	return h.store.Deliveries(ctx, r, hook, limit, offset)
}

// RetryWebhookDelivery preserves the original delivery ID and signed event bytes.
func (h *WebhookService) RetryWebhookDelivery(ctx context.Context, a Scope, repo, hook, key string) (WebhookDelivery, error) {
	r, err := h.admin(ctx, a, repo)
	if err != nil {
		return WebhookDelivery{}, err
	}
	if !id.ValidGitWebhook(hook) || !id.ValidGitWebhookDelivery(key) {
		return WebhookDelivery{}, Missing()
	}
	return h.store.QueueWebhook(ctx, r, a.User.String(), hook, key)
}

// PingWebhook targets exactly one active subscription regardless of its event selection.
func (h *WebhookService) PingWebhook(ctx context.Context, a Scope, repo, hook string) (WebhookDelivery, error) {
	r, err := h.admin(ctx, a, repo)
	if err != nil {
		return WebhookDelivery{}, err
	}
	if !id.ValidGitWebhook(hook) {
		return WebhookDelivery{}, Missing()
	}
	return h.store.QueueWebhook(ctx, r, a.User.String(), hook, "")
}

func (h *WebhookService) attempt(ctx context.Context, v WebhookDelivery, w Webhook) (WebhookDeliveryOutcome, string, bool) {
	// Jobs outlive grants and endpoint edits. Never authorize the send as the retrying administrator.
	if v.WebhookConfigVersion != w.ConfigVersion {
		return WebhookDeliveryOutcome{}, "WEBHOOK_CONFIG_CHANGED", false
	}
	if !w.Active {
		return WebhookDeliveryOutcome{}, "WEBHOOK_INACTIVE", false
	}
	actor := Scope{User: id.UserID(w.CreatedBy), Workspace: id.WorkspaceID(v.WorkspaceID)}
	if _, err := h.admin(ctx, actor, v.RepositoryID); err != nil {
		if app, ok := apperr.As(err); ok && (app.Kind == apperr.KindForbidden || app.Kind == apperr.KindNotFound) {
			return WebhookDeliveryOutcome{}, "WEBHOOK_ACTOR_REVOKED", false
		}
		return WebhookDeliveryOutcome{}, "WEBHOOK_AUTH_UNAVAILABLE", true
	}
	req := WebhookDeliveryRequest{DeliveryID: v.ID, TargetURL: w.TargetURL, EventType: v.EventType, Payload: v.Payload, Policy: h.Policy}
	if w.RequiresSecret {
		if w.SecretID == nil {
			return WebhookDeliveryOutcome{}, "SECRET_NOT_FOUND", false
		}
		key := id.SecretID(*w.SecretID)
		var value string
		err := checkGitSecret(ctx, h.secrets, actor.User, actor.Workspace, key, false)
		if err == nil {
			value, err = h.secrets.ResolveSecretValue(ctx, actor.User, actor.Workspace, key)
		}
		if app, ok := apperr.As(err); ok && app.Kind == apperr.KindForbidden {
			return WebhookDeliveryOutcome{}, "SECRET_PURPOSE_FORBIDDEN", false
		}
		if err != nil {
			if app, ok := apperr.As(err); ok && app.Kind == apperr.KindNotFound {
				return WebhookDeliveryOutcome{}, "SECRET_NOT_FOUND", false
			}
			return WebhookDeliveryOutcome{}, "SECRET_UNAVAILABLE", true
		}
		if value == "" {
			return WebhookDeliveryOutcome{}, "SECRET_NOT_FOUND", false
		}
		req.Secret = value
	}
	result, err := (WebhookDeliverer{}).Deliver(ctx, req)
	if err != nil {
		return result, "DELIVERY_FAILED", true
	}
	if !result.Success {
		return result, "HTTP_ERROR", true
	}
	return result, "", false
}

// ExecuteDelivery resolves signing material only after loading the current subscription.
func (h *WebhookService) ExecuteDelivery(ctx context.Context, workspace, key string, jobID int64) error {
	v, w, err := h.store.WebhookJob(ctx, workspace, key, jobID)
	if err != nil || v.ID == "" {
		return err
	}
	result, code, retry := h.attempt(ctx, v, w)
	v.Status = "failed"
	if result.Success {
		v.Status = "succeeded"
	}
	v.LastError, v.LastResponseSummary = code, result.ResponseSummary
	if result.StatusCode >= 100 && result.StatusCode <= 999 {
		v.LastStatusCode = int32(result.StatusCode)
	} else {
		v.LastStatusCode = 0
	}
	v.DurationMS = int32(min(max(result.Duration.Milliseconds(), 0), int64(1<<31-1)))
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err = h.store.FinishDelivery(finish, v); err != nil {
		return err
	}
	if retry {
		return errors.New("webhook delivery unsuccessful")
	}
	return nil
}
