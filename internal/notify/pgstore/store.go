// Package pgstore persists unified inbox notifications, encrypted channels,
// and external delivery attempts in the notify PostgreSQL schema.
package pgstore

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/notify"
	"solomast/internal/notify/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// AuditWriter appends an audit record inside the caller's database transaction.
type AuditWriter func(context.Context, pgx.Tx, access.AuditEntry) error

// DeliveryEnqueuer inserts a River job for an external delivery inside the caller's transaction.
type DeliveryEnqueuer func(ctx context.Context, tx pgx.Tx, workspaceID id.WorkspaceID, deliveryID string) error

// Store implements notify.Store backed by PostgreSQL 17.
type Store struct {
	pool    *pgxpool.Pool
	q       *dbgen.Queries
	audit   AuditWriter
	enqueue DeliveryEnqueuer
}

// New constructs a PostgreSQL notification store.
func New(pool *pgxpool.Pool, audit AuditWriter, enqueue DeliveryEnqueuer) *Store {
	return &Store{
		pool:    pool,
		q:       dbgen.New(pool),
		audit:   audit,
		enqueue: enqueue,
	}
}

func (s *Store) recordAudit(ctx context.Context, tx pgx.Tx, ws id.WorkspaceID, actor id.UserID, action, targetType, targetID string, details map[string]any) error {
	if s.audit == nil {
		return nil
	}
	return s.audit(ctx, tx, access.AuditEntry{
		ID:          id.NewAudit(),
		WorkspaceID: ws,
		OperationID: id.NewOperation(),
		ActorID:     actor,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		Result:      access.AuditResultSuccess,
		Details:     details,
	})
}

// ListMessages lists cross-workspace in-app notifications visible to userID and returns total and unread counts.
func (s *Store) ListMessages(ctx context.Context, userID id.UserID, filter notify.ListMessagesFilter) ([]notify.Message, int64, int64, error) {
	var wsID, cat string
	if filter.WorkspaceID != nil {
		wsID = filter.WorkspaceID.String()
	}
	if filter.Category != nil {
		cat = string(*filter.Category)
	}
	total, err := s.q.CountMessages(ctx, dbgen.CountMessagesParams{
		RecipientUserID: userID.String(),
		WorkspaceID:     wsID,
		Category:        cat,
		UnreadOnly:      filter.UnreadOnly,
	})
	if err != nil {
		return nil, 0, 0, err
	}
	unread, err := s.q.CountUnreadMessages(ctx, dbgen.CountUnreadMessagesParams{
		RecipientUserID: userID.String(),
		WorkspaceID:     wsID,
	})
	if err != nil {
		return nil, 0, 0, err
	}
	rows, err := s.q.ListMessages(ctx, dbgen.ListMessagesParams{
		RecipientUserID: userID.String(),
		WorkspaceID:     wsID,
		Category:        cat,
		UnreadOnly:      filter.UnreadOnly,
		PageLimit:       clampInt32(filter.Limit),
		PageOffset:      clampInt32(filter.Offset),
	})
	if err != nil {
		return nil, 0, 0, err
	}
	out := make([]notify.Message, len(rows))
	for i, r := range rows {
		out[i] = msgFromListRow(r)
	}
	return out, total, unread, nil
}

// MarkMessageRead marks a single notification read if userID is still an active member of its workspace.
func (s *Store) MarkMessageRead(ctx context.Context, userID id.UserID, messageID string) (notify.Message, error) {
	row, err := s.q.MarkMessageRead(ctx, dbgen.MarkMessageReadParams{
		ID:              messageID,
		RecipientUserID: userID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notify.Message{}, notify.ErrNotFound
		}
		return notify.Message{}, err
	}
	return msgFromMarkReadRow(row), nil
}

// AcknowledgeMessage marks a notification acknowledged and read for userID.
func (s *Store) AcknowledgeMessage(ctx context.Context, userID id.UserID, messageID string) (notify.Message, error) {
	row, err := s.q.AcknowledgeMessage(ctx, dbgen.AcknowledgeMessageParams{
		ID:              messageID,
		RecipientUserID: userID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notify.Message{}, notify.ErrNotFound
		}
		return notify.Message{}, err
	}
	return msgFromAckRow(row), nil
}

// MarkAllMessagesRead marks unread messages for userID as read.
func (s *Store) MarkAllMessagesRead(ctx context.Context, userID id.UserID, workspaceID *id.WorkspaceID) (int64, error) {
	var ws string
	if workspaceID != nil {
		ws = workspaceID.String()
	}
	return s.q.MarkAllMessagesRead(ctx, dbgen.MarkAllMessagesReadParams{
		RecipientUserID: userID.String(),
		WorkspaceID:     ws,
	})
}

// ListChannels lists workspace notification channels without secret envelopes.
func (s *Store) ListChannels(ctx context.Context, workspaceID id.WorkspaceID) ([]notify.Channel, error) {
	rows, err := s.q.ListChannels(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]notify.Channel, len(rows))
	for i, r := range rows {
		out[i] = notify.Channel{
			ID:            r.ID,
			WorkspaceID:   id.WorkspaceID(r.WorkspaceID),
			CreatedBy:     id.UserID(r.CreatedBy),
			Name:          r.Name,
			Kind:          notify.ChannelKind(r.Kind),
			Enabled:       r.Enabled,
			Events:        nonNilSlice(r.Events),
			MinSeverity:   notify.Severity(r.MinSeverity),
			TargetSummary: r.TargetSummary,
			LastStatus:    r.LastStatus,
			LastError:     r.LastError,
			LastTestedAt:  r.LastTestedAt,
			CreatedAt:     r.CreatedAt,
			UpdatedAt:     r.UpdatedAt,
		}
	}
	return out, nil
}

// GetChannel loads a channel record including its encrypted secret envelope.
func (s *Store) GetChannel(ctx context.Context, workspaceID id.WorkspaceID, channelID string) (notify.ChannelRecord, error) {
	row, err := s.q.GetChannel(ctx, dbgen.GetChannelParams{
		WorkspaceID: workspaceID.String(),
		ID:          channelID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notify.ChannelRecord{}, notify.ErrNotFound
		}
		return notify.ChannelRecord{}, err
	}
	return channelRecordFromModel(row), nil
}

// CreateChannel persists a new notification channel and records an audit log entry.
func (s *Store) CreateChannel(ctx context.Context, rec notify.ChannelRecord, actorID id.UserID) (notify.Channel, error) {
	var created notify.Channel
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).CreateChannel(ctx, dbgen.CreateChannelParams{
			ID:             rec.ID,
			WorkspaceID:    rec.WorkspaceID.String(),
			CreatedBy:      rec.CreatedBy.String(),
			Name:           rec.Name,
			Kind:           string(rec.Kind),
			Enabled:        rec.Enabled,
			Events:         nonNilSlice(rec.Events),
			MinSeverity:    string(rec.MinSeverity),
			TargetSummary:  rec.TargetSummary,
			SecretEnvelope: rec.SecretEnvelope,
		})
		if err != nil {
			return err
		}
		created = notify.Channel{
			ID:            row.ID,
			WorkspaceID:   id.WorkspaceID(row.WorkspaceID),
			CreatedBy:     id.UserID(row.CreatedBy),
			Name:          row.Name,
			Kind:          notify.ChannelKind(row.Kind),
			Enabled:       row.Enabled,
			Events:        nonNilSlice(row.Events),
			MinSeverity:   notify.Severity(row.MinSeverity),
			TargetSummary: row.TargetSummary,
			LastStatus:    row.LastStatus,
			LastError:     row.LastError,
			LastTestedAt:  row.LastTestedAt,
			CreatedAt:     row.CreatedAt,
			UpdatedAt:     row.UpdatedAt,
		}
		return s.recordAudit(ctx, tx, created.WorkspaceID, actorID, "notify.channel.create", "notify_channel", created.ID, map[string]any{
			"name":    created.Name,
			"kind":    string(created.Kind),
			"enabled": created.Enabled,
		})
	})
	return created, err
}

// UpdateChannel persists updates to a notification channel and writes an audit entry.
func (s *Store) UpdateChannel(ctx context.Context, rec notify.ChannelRecord, actorID id.UserID) (notify.Channel, error) {
	var updated notify.Channel
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).UpdateChannel(ctx, dbgen.UpdateChannelParams{
			WorkspaceID:    rec.WorkspaceID.String(),
			ID:             rec.ID,
			Name:           rec.Name,
			Enabled:        rec.Enabled,
			Events:         nonNilSlice(rec.Events),
			MinSeverity:    string(rec.MinSeverity),
			TargetSummary:  rec.TargetSummary,
			SecretEnvelope: rec.SecretEnvelope,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notify.ErrNotFound
			}
			return err
		}
		updated = notify.Channel{
			ID:            row.ID,
			WorkspaceID:   id.WorkspaceID(row.WorkspaceID),
			CreatedBy:     id.UserID(row.CreatedBy),
			Name:          row.Name,
			Kind:          notify.ChannelKind(row.Kind),
			Enabled:       row.Enabled,
			Events:        nonNilSlice(row.Events),
			MinSeverity:   notify.Severity(row.MinSeverity),
			TargetSummary: row.TargetSummary,
			LastStatus:    row.LastStatus,
			LastError:     row.LastError,
			LastTestedAt:  row.LastTestedAt,
			CreatedAt:     row.CreatedAt,
			UpdatedAt:     row.UpdatedAt,
		}
		return s.recordAudit(ctx, tx, updated.WorkspaceID, actorID, "notify.channel.update", "notify_channel", updated.ID, map[string]any{
			"name":    updated.Name,
			"enabled": updated.Enabled,
		})
	})
	return updated, err
}

// DeleteChannel deletes a notification channel inside a workspace and audits the deletion.
func (s *Store) DeleteChannel(ctx context.Context, workspaceID id.WorkspaceID, channelID string, actorID id.UserID) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).DeleteChannel(ctx, dbgen.DeleteChannelParams{
			WorkspaceID: workspaceID.String(),
			ID:          channelID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return notify.ErrNotFound
		}
		return s.recordAudit(ctx, tx, workspaceID, actorID, "notify.channel.delete", "notify_channel", channelID, nil)
	})
}

// UpdateChannelStatus stores the latest delivery or connectivity test status for a channel.
func (s *Store) UpdateChannelStatus(ctx context.Context, workspaceID id.WorkspaceID, channelID, status, lastError string, testedAt *time.Time) error {
	return s.q.UpdateChannelStatus(ctx, dbgen.UpdateChannelStatusParams{
		WorkspaceID:  workspaceID.String(),
		ID:           channelID,
		LastStatus:   status,
		LastError:    lastError,
		LastTestedAt: testedAt,
	})
}

// ListDeliveries lists and counts external delivery attempts within a workspace.
func (s *Store) ListDeliveries(ctx context.Context, filter notify.ListDeliveriesFilter) ([]notify.Delivery, int64, error) {
	var st string
	if filter.Status != nil {
		st = string(*filter.Status)
	}
	total, err := s.q.CountDeliveries(ctx, dbgen.CountDeliveriesParams{
		WorkspaceID: filter.WorkspaceID.String(),
		ChannelID:   filter.ChannelID,
		Status:      st,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.ListDeliveries(ctx, dbgen.ListDeliveriesParams{
		WorkspaceID: filter.WorkspaceID.String(),
		ChannelID:   filter.ChannelID,
		Status:      st,
		PageLimit:   clampInt32(filter.Limit),
		PageOffset:  clampInt32(filter.Offset),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]notify.Delivery, len(rows))
	for i, r := range rows {
		out[i] = deliveryFromListRow(r)
	}
	return out, total, nil
}

// GetDelivery loads a single delivery record scoped to its workspace.
func (s *Store) GetDelivery(ctx context.Context, workspaceID id.WorkspaceID, deliveryID string) (notify.Delivery, error) {
	row, err := s.q.GetDelivery(ctx, dbgen.GetDeliveryParams{
		WorkspaceID: workspaceID.String(),
		ID:          deliveryID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notify.Delivery{}, notify.ErrNotFound
		}
		return notify.Delivery{}, err
	}
	return deliveryFromGetRow(row), nil
}

// CreateTestDelivery persists the outcome of a synchronous channel connectivity test.
func (s *Store) CreateTestDelivery(ctx context.Context, d notify.Delivery) (notify.Delivery, error) {
	createdAt := d.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	row, err := s.q.InsertDelivery(ctx, dbgen.InsertDeliveryParams{
		ID:           d.ID,
		WorkspaceID:  d.WorkspaceID.String(),
		ChannelID:    d.ChannelID,
		MessageID:    d.MessageID,
		EventType:    d.EventType,
		Title:        d.Title,
		Status:       string(d.Status),
		AttemptCount: d.AttemptCount,
		HttpStatus:   d.HTTPStatus,
		ErrorMessage: d.ErrorMessage,
		CreatedAt:    createdAt,
		DeliveredAt:  d.DeliveredAt,
	})
	if err != nil {
		return notify.Delivery{}, err
	}
	return deliveryFromInsertRow(row), nil
}

// RecordDeliveryResult increments attempt count and records status/HTTP code for a delivery attempt.
func (s *Store) RecordDeliveryResult(ctx context.Context, workspaceID id.WorkspaceID, deliveryID string, status notify.DeliveryStatus, httpStatus int, errMsg string, deliveredAt *time.Time) (notify.Delivery, error) {
	row, err := s.q.RecordDeliveryResult(ctx, dbgen.RecordDeliveryResultParams{
		WorkspaceID:  workspaceID.String(),
		ID:           deliveryID,
		Status:       string(status),
		HttpStatus:   clampInt32(httpStatus),
		ErrorMessage: errMsg,
		DeliveredAt:  deliveredAt,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notify.Delivery{}, notify.ErrNotFound
		}
		return notify.Delivery{}, err
	}
	return deliveryFromRecordRow(row), nil
}

// RequeueDelivery resets a delivery to queued and enqueues its River job in the same transaction.
func (s *Store) RequeueDelivery(ctx context.Context, workspaceID id.WorkspaceID, deliveryID string, actorID id.UserID) (notify.Delivery, error) {
	var out notify.Delivery
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).RequeueDelivery(ctx, dbgen.RequeueDeliveryParams{
			WorkspaceID: workspaceID.String(),
			ID:          deliveryID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notify.ErrNotFound
			}
			return err
		}
		out = deliveryFromRequeueRow(row)
		if s.enqueue != nil {
			if err := s.enqueue(ctx, tx, workspaceID, deliveryID); err != nil {
				return err
			}
		}
		return s.recordAudit(ctx, tx, workspaceID, actorID, "notify.delivery.retry", "notify_delivery", deliveryID, map[string]any{
			"channelId": out.ChannelID,
		})
	})
	return out, err
}

// DispatchTx atomically writes in-app messages, external delivery records, and River jobs in one transaction.
func (s *Store) DispatchTx(ctx context.Context, wsID id.WorkspaceID, messages []notify.Message, deliveries []notify.Delivery) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		for _, m := range messages {
			if err := q.InsertMessage(ctx, dbgen.InsertMessageParams{
				ID:              m.ID,
				WorkspaceID:     m.WorkspaceID.String(),
				RecipientUserID: m.RecipientUserID.String(),
				Category:        string(m.Category),
				EventType:       m.EventType,
				Severity:        string(m.Severity),
				Title:           m.Title,
				Body:            m.Body,
				LinkPath:        m.LinkPath,
				ResourceType:    m.ResourceType,
				ResourceID:      m.ResourceID,
				CreatedAt:       m.CreatedAt,
			}); err != nil {
				return err
			}
		}
		for _, d := range deliveries {
			if _, err := q.InsertDelivery(ctx, dbgen.InsertDeliveryParams{
				ID:           d.ID,
				WorkspaceID:  d.WorkspaceID.String(),
				ChannelID:    d.ChannelID,
				MessageID:    d.MessageID,
				EventType:    d.EventType,
				Title:        d.Title,
				Status:       string(d.Status),
				AttemptCount: 0,
				HttpStatus:   0,
				ErrorMessage: "",
				CreatedAt:    d.CreatedAt,
				DeliveredAt:  nil,
			}); err != nil {
				return err
			}
			if s.enqueue != nil {
				if err := s.enqueue(ctx, tx, wsID, d.ID); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// ListWorkspaceMemberIDs lists active user IDs belonging to workspaceID.
func (s *Store) ListWorkspaceMemberIDs(ctx context.Context, workspaceID id.WorkspaceID) ([]id.UserID, error) {
	rows, err := s.q.ListWorkspaceMemberIDs(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]id.UserID, len(rows))
	for i, uid := range rows {
		out[i] = id.UserID(uid)
	}
	return out, nil
}

// ListEnabledChannels loads all enabled notification channels for a workspace.
func (s *Store) ListEnabledChannels(ctx context.Context, workspaceID id.WorkspaceID) ([]notify.ChannelRecord, error) {
	rows, err := s.q.ListEnabledChannels(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]notify.ChannelRecord, len(rows))
	for i, r := range rows {
		out[i] = channelRecordFromModel(r)
	}
	return out, nil
}

func clampInt32(v int) int32 {
	if v < 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func channelRecordFromModel(r dbgen.NotifyChannel) notify.ChannelRecord {
	return notify.ChannelRecord{
		Channel: notify.Channel{
			ID:            r.ID,
			WorkspaceID:   id.WorkspaceID(r.WorkspaceID),
			CreatedBy:     id.UserID(r.CreatedBy),
			Name:          r.Name,
			Kind:          notify.ChannelKind(r.Kind),
			Enabled:       r.Enabled,
			Events:        nonNilSlice(r.Events),
			MinSeverity:   notify.Severity(r.MinSeverity),
			TargetSummary: r.TargetSummary,
			LastStatus:    r.LastStatus,
			LastError:     r.LastError,
			LastTestedAt:  r.LastTestedAt,
			CreatedAt:     r.CreatedAt,
			UpdatedAt:     r.UpdatedAt,
		},
		SecretEnvelope: r.SecretEnvelope,
	}
}

func msgFromListRow(r dbgen.ListMessagesRow) notify.Message {
	return notify.Message{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), WorkspaceName: r.WorkspaceName,
		RecipientUserID: id.UserID(r.RecipientUserID), Category: notify.Category(r.Category),
		EventType: r.EventType, Severity: notify.Severity(r.Severity), Title: r.Title,
		Body: r.Body, LinkPath: r.LinkPath, ResourceType: r.ResourceType, ResourceID: r.ResourceID,
		ReadAt: r.ReadAt, AcknowledgedAt: r.AcknowledgedAt, CreatedAt: r.CreatedAt,
	}
}

func msgFromMarkReadRow(r dbgen.MarkMessageReadRow) notify.Message {
	return notify.Message{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), WorkspaceName: r.WorkspaceName,
		RecipientUserID: id.UserID(r.RecipientUserID), Category: notify.Category(r.Category),
		EventType: r.EventType, Severity: notify.Severity(r.Severity), Title: r.Title,
		Body: r.Body, LinkPath: r.LinkPath, ResourceType: r.ResourceType, ResourceID: r.ResourceID,
		ReadAt: r.ReadAt, AcknowledgedAt: r.AcknowledgedAt, CreatedAt: r.CreatedAt,
	}
}

func msgFromAckRow(r dbgen.AcknowledgeMessageRow) notify.Message {
	return notify.Message{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), WorkspaceName: r.WorkspaceName,
		RecipientUserID: id.UserID(r.RecipientUserID), Category: notify.Category(r.Category),
		EventType: r.EventType, Severity: notify.Severity(r.Severity), Title: r.Title,
		Body: r.Body, LinkPath: r.LinkPath, ResourceType: r.ResourceType, ResourceID: r.ResourceID,
		ReadAt: r.ReadAt, AcknowledgedAt: r.AcknowledgedAt, CreatedAt: r.CreatedAt,
	}
}

func deliveryFromListRow(r dbgen.ListDeliveriesRow) notify.Delivery {
	return notify.Delivery{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ChannelID: r.ChannelID,
		ChannelName: r.ChannelName, ChannelKind: notify.ChannelKind(r.ChannelKind),
		MessageID: r.MessageID, EventType: r.EventType, Title: r.Title,
		Status: notify.DeliveryStatus(r.Status), AttemptCount: r.AttemptCount,
		HTTPStatus: r.HttpStatus, ErrorMessage: r.ErrorMessage,
		CreatedAt: r.CreatedAt, DeliveredAt: r.DeliveredAt,
	}
}

func deliveryFromGetRow(r dbgen.GetDeliveryRow) notify.Delivery {
	return notify.Delivery{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ChannelID: r.ChannelID,
		ChannelName: r.ChannelName, ChannelKind: notify.ChannelKind(r.ChannelKind),
		MessageID: r.MessageID, EventType: r.EventType, Title: r.Title,
		Status: notify.DeliveryStatus(r.Status), AttemptCount: r.AttemptCount,
		HTTPStatus: r.HttpStatus, ErrorMessage: r.ErrorMessage,
		CreatedAt: r.CreatedAt, DeliveredAt: r.DeliveredAt,
	}
}

func deliveryFromInsertRow(r dbgen.InsertDeliveryRow) notify.Delivery {
	return notify.Delivery{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ChannelID: r.ChannelID,
		ChannelName: r.ChannelName, ChannelKind: notify.ChannelKind(r.ChannelKind),
		MessageID: r.MessageID, EventType: r.EventType, Title: r.Title,
		Status: notify.DeliveryStatus(r.Status), AttemptCount: r.AttemptCount,
		HTTPStatus: r.HttpStatus, ErrorMessage: r.ErrorMessage,
		CreatedAt: r.CreatedAt, DeliveredAt: r.DeliveredAt,
	}
}

func deliveryFromRecordRow(r dbgen.RecordDeliveryResultRow) notify.Delivery {
	return notify.Delivery{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ChannelID: r.ChannelID,
		ChannelName: r.ChannelName, ChannelKind: notify.ChannelKind(r.ChannelKind),
		MessageID: r.MessageID, EventType: r.EventType, Title: r.Title,
		Status: notify.DeliveryStatus(r.Status), AttemptCount: r.AttemptCount,
		HTTPStatus: r.HttpStatus, ErrorMessage: r.ErrorMessage,
		CreatedAt: r.CreatedAt, DeliveredAt: r.DeliveredAt,
	}
}

func deliveryFromRequeueRow(r dbgen.RequeueDeliveryRow) notify.Delivery {
	return notify.Delivery{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ChannelID: r.ChannelID,
		ChannelName: r.ChannelName, ChannelKind: notify.ChannelKind(r.ChannelKind),
		MessageID: r.MessageID, EventType: r.EventType, Title: r.Title,
		Status: notify.DeliveryStatus(r.Status), AttemptCount: r.AttemptCount,
		HTTPStatus: r.HttpStatus, ErrorMessage: r.ErrorMessage,
		CreatedAt: r.CreatedAt, DeliveredAt: r.DeliveredAt,
	}
}
