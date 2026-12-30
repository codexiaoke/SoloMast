package pgstore

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// WebhookStore keeps River insertion inside the delivery metadata transaction.
type WebhookStore struct {
	*Store
	enqueue func(context.Context, pgx.Tx, string, string) (int64, error)
}

// NewWebhookStore binds queue insertion without exposing a database transaction to the domain.
func NewWebhookStore(store *Store, enqueue func(context.Context, pgx.Tx, string, string) (int64, error)) *WebhookStore {
	return &WebhookStore{Store: store, enqueue: enqueue}
}

func webhook(row dbgen.DeliveryWebhook) (delivery.Webhook, error) {
	w := delivery.Webhook{ID: row.ID, ConfigVersion: row.ConfigVersion, CreatedBy: row.CreatedBy, TargetURL: row.TargetUrl, SecretID: row.SecretID, RequiresSecret: row.RequiresSecret, Active: row.Active, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	err := json.Unmarshal(row.Events, &w.Events)
	return w, err
}

func deliveryRecord(row dbgen.DeliveryWebhookDelivery) delivery.WebhookDelivery {
	return delivery.WebhookDelivery{ID: row.ID, WorkspaceID: row.WorkspaceID, RepositoryID: row.RepositoryID, WebhookID: row.WebhookID, EventID: row.EventID, EventType: row.EventType,
		WebhookConfigVersion: row.WebhookConfigVersion, Payload: row.Payload, Status: row.Status, JobID: row.JobID, Attempts: row.Attempts, LastStatusCode: row.LastStatusCode, LastResponseSummary: row.LastResponseSummary,
		LastError: row.LastError, DurationMS: row.DurationMs, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, DeliveredAt: row.DeliveredAt}
}

// Webhooks restricts subscription configuration to one workspace and repository.
func (s *WebhookStore) Webhooks(ctx context.Context, r delivery.Repository, key string) ([]delivery.Webhook, error) {
	rows, err := s.q.ListWebhooks(ctx, dbgen.ListWebhooksParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, HookID: key})
	if err != nil {
		return nil, err
	}
	items := make([]delivery.Webhook, len(rows))
	for i, row := range rows {
		if items[i], err = webhook(row); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// SaveWebhook rejects stale patches and audits identifiers without endpoint credentials.
func (s *WebhookStore) SaveWebhook(ctx context.Context, r delivery.Repository, actor string, v delivery.Webhook) (delivery.Webhook, error) {
	events, err := json.Marshal(v.Events)
	if err != nil {
		return delivery.Webhook{}, err
	}
	action := "git.webhook.update"
	if v.CreatedAt.IsZero() {
		action = "git.webhook.create"
	}
	var row dbgen.DeliveryWebhook
	err = s.mutate(ctx, r, actor, id.NewOperation().String(), action, map[string]any{"webhookId": v.ID, "active": v.Active, "events": v.Events, "signed": v.RequiresSecret}, func(q *dbgen.Queries) (int64, error) {
		if e := lockAuthorized(ctx, q, r, actor, false, delivery.ActionAdmin); e != nil {
			return 0, e
		}
		var e error
		if v.CreatedAt.IsZero() {
			row, e = q.InsertWebhook(ctx, dbgen.InsertWebhookParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: v.ID, TargetUrl: v.TargetURL, SecretID: v.SecretID, RequiresSecret: v.RequiresSecret, Events: events, Active: v.Active, CreatedBy: actor})
		} else {
			row, e = q.UpdateWebhook(ctx, dbgen.UpdateWebhookParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: v.ID, TargetUrl: v.TargetURL, SecretID: v.SecretID, RequiresSecret: v.RequiresSecret, Events: events, Active: v.Active, UpdatedAt: v.UpdatedAt})
		}
		if errors.Is(e, pgx.ErrNoRows) {
			return 0, apperr.Conflict("WEBHOOK_CHANGED", "Webhook changed. Reload and retry.")
		}
		if pg, ok := errors.AsType[*pgconn.PgError](e); ok && pg.Code == "23503" {
			return 0, apperr.NotFound("SECRET_NOT_FOUND", "Secret unavailable.")
		}
		return 1, e
	})
	if err != nil {
		return delivery.Webhook{}, err
	}
	return webhook(row)
}

// DeleteWebhook revokes the subscription before any later job lookup.
func (s *WebhookStore) DeleteWebhook(ctx context.Context, r delivery.Repository, actor, key string) error {
	return s.mutate(ctx, r, actor, id.NewOperation().String(), "git.webhook.delete", map[string]any{"webhookId": key}, func(q *dbgen.Queries) (int64, error) {
		if err := lockAuthorized(ctx, q, r, actor, false, delivery.ActionAdmin); err != nil {
			return 0, err
		}
		_, err := q.DeleteWebhook(ctx, dbgen.DeleteWebhookParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: key})
		return 1, err
	})
}

func (s *WebhookStore) queue(ctx context.Context, tx pgx.Tx, v dbgen.DeliveryWebhookDelivery) (dbgen.DeliveryWebhookDelivery, error) {
	job, err := s.enqueue(ctx, tx, v.WorkspaceID, v.ID)
	if err != nil {
		return v, err
	}
	return s.q.WithTx(tx).QueueWebhookDelivery(ctx, dbgen.QueueWebhookDeliveryParams{WorkspaceID: v.WorkspaceID, RepositoryID: v.RepositoryID, WebhookID: v.WebhookID, ID: v.ID, JobID: job})
}

func insertEvent(ctx context.Context, q *dbgen.Queries, r delivery.Repository, hook string, version int64, event delivery.WebhookEvent) (dbgen.DeliveryWebhookDelivery, error) {
	payload, err := json.Marshal(event)
	if err != nil {
		return dbgen.DeliveryWebhookDelivery{}, err
	}
	return q.InsertWebhookDelivery(ctx, dbgen.InsertWebhookDeliveryParams{ID: id.NewGitWebhookDelivery(), WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, WebhookID: hook, WebhookConfigVersion: version, EventID: event.ID, EventType: event.Type, Payload: payload})
}

// Dispatch queues only newly inserted event/subscription pairs.
func (s *WebhookStore) Dispatch(ctx context.Context, r delivery.Repository, event delivery.WebhookEvent) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		hooks, err := q.WebhookSubscribers(ctx, dbgen.WebhookSubscribersParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, EventType: event.Type})
		if err != nil {
			return err
		}
		for _, hook := range hooks {
			v, err := insertEvent(ctx, q, r, hook.ID, hook.ConfigVersion, event)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if _, err = s.queue(ctx, tx, v); err != nil {
				return err
			}
		}
		return nil
	})
}

// QueueWebhook coalesces concurrent retries under the repository and delivery locks.
func (s *WebhookStore) QueueWebhook(ctx context.Context, r delivery.Repository, actor, hook, key string) (delivery.WebhookDelivery, error) {
	var row dbgen.DeliveryWebhookDelivery
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := lockAuthorized(ctx, q, r, actor, false, delivery.ActionAdmin); err != nil {
			return err
		}
		hooks, err := q.ListWebhooks(ctx, dbgen.ListWebhooksParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, HookID: hook})
		if err != nil {
			return err
		}
		if len(hooks) == 0 {
			return delivery.Missing()
		}
		action := "git.webhook.ping"
		if key != "" {
			action = "git.webhook.retry"
			row, err = q.LockWebhookDelivery(ctx, dbgen.LockWebhookDeliveryParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, WebhookID: hook, ID: key})
			if errors.Is(err, pgx.ErrNoRows) {
				return delivery.Missing()
			}
			if err != nil {
				return err
			}
			if row.WebhookConfigVersion != hooks[0].ConfigVersion {
				return apperr.Conflict("WEBHOOK_CONFIG_CHANGED", "The webhook configuration has changed since this event.")
			}
		}
		if !hooks[0].Active {
			return apperr.Conflict("WEBHOOK_INACTIVE", "Enable the subscription before sending.")
		}
		if row.Status == "queued" {
			return nil
		}
		if key == "" {
			row, err = insertEvent(ctx, q, r, hook, hooks[0].ConfigVersion, delivery.WebhookEvent{ID: id.NewEvent().String(), Type: "ping", RepositoryID: r.ID, Action: "ping"})
			if err != nil {
				return err
			}
		}
		row, err = s.queue(ctx, tx, row)
		if err != nil {
			return err
		}
		return s.audit(ctx, tx, access.AuditEntry{ID: id.NewAudit(), WorkspaceID: id.WorkspaceID(r.WorkspaceID), ActorID: id.UserID(actor), OperationID: id.NewOperation(), Action: action, TargetType: "repository", TargetID: r.ID, Result: access.AuditResultSuccess, Details: map[string]any{"webhookId": hook, "deliveryId": row.ID}})
	})
	return deliveryRecord(row), err
}

// Deliveries lists prior sends without consulting River retention.
func (s *WebhookStore) Deliveries(ctx context.Context, r delivery.Repository, hook string, limit, offset int32) ([]delivery.WebhookDelivery, error) {
	rows, err := s.q.ListWebhookDeliveries(ctx, dbgen.ListWebhookDeliveriesParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, WebhookID: hook, PageSize: limit, PageOffset: offset})
	if err != nil {
		return nil, err
	}
	items := make([]delivery.WebhookDelivery, len(rows))
	for i, row := range rows {
		items[i] = deliveryRecord(row)
	}
	return items, nil
}

// WebhookJob ignores deleted, completed and superseded work.
func (s *WebhookStore) WebhookJob(ctx context.Context, ws, key string, job int64) (delivery.WebhookDelivery, delivery.Webhook, error) {
	row, err := s.q.WebhookJob(ctx, dbgen.WebhookJobParams{WorkspaceID: ws, ID: key, JobID: job})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.WebhookDelivery{}, delivery.Webhook{}, nil
	}
	if err != nil {
		return delivery.WebhookDelivery{}, delivery.Webhook{}, err
	}
	w, err := webhook(row.DeliveryWebhook)
	return deliveryRecord(row.DeliveryWebhookDelivery), w, err
}

// FinishDelivery appends one result and updates the delivery summary atomically.
func (s *WebhookStore) FinishDelivery(ctx context.Context, v delivery.WebhookDelivery) error {
	_, err := s.q.FinishWebhookAttempt(ctx, dbgen.FinishWebhookAttemptParams{WorkspaceID: v.WorkspaceID, ID: v.ID, JobID: v.JobID, Status: v.Status, LastStatusCode: v.LastStatusCode, LastResponseSummary: v.LastResponseSummary, LastError: v.LastError, DurationMs: v.DurationMS})
	return err
}
