// Package pgstore persists feedback portals, items, and votes in the feedback PostgreSQL schema.
package pgstore

import (
	"context"
	"errors"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/feedback"
	"solomast/internal/feedback/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// AuditWriter appends to the access audit log inside the caller's transaction.
type AuditWriter func(context.Context, pgx.Tx, access.AuditEntry) error

// Store implements feedback.Store backed by PostgreSQL 17.
type Store struct {
	pool  *pgxpool.Pool
	q     *dbgen.Queries
	audit AuditWriter
}

// New constructs a PostgreSQL feedback store.
func New(pool *pgxpool.Pool, audit AuditWriter) *Store {
	return &Store{pool: pool, q: dbgen.New(pool), audit: audit}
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

// ListPortals lists all configured project feedback portals inside a workspace.
func (s *Store) ListPortals(ctx context.Context, workspaceID id.WorkspaceID) ([]feedback.Portal, error) {
	rows, err := s.q.ListPortals(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]feedback.Portal, len(rows))
	for i, r := range rows {
		out[i] = feedback.Portal{
			ID:               r.ID,
			WorkspaceID:      id.WorkspaceID(r.WorkspaceID),
			ProjectID:        id.ProjectID(r.ProjectID),
			ProjectName:      r.ProjectName,
			ProjectSlug:      r.ProjectSlug,
			Slug:             r.Slug,
			Enabled:          r.Enabled,
			DisplayName:      r.DisplayName,
			WelcomeMessage:   r.WelcomeMessage,
			AccentColor:      r.AccentColor,
			AllowPublicBoard: r.AllowPublicBoard,
			CreatedAt:        r.CreatedAt,
			UpdatedAt:        r.UpdatedAt,
		}
	}
	return out, nil
}

// UpsertPortal creates or updates a project feedback portal and writes an audit record.
func (s *Store) UpsertPortal(ctx context.Context, p feedback.Portal, actorID id.UserID) (feedback.Portal, error) {
	var saved feedback.Portal
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).UpsertPortal(ctx, dbgen.UpsertPortalParams{
			ID:               p.ID,
			WorkspaceID:      p.WorkspaceID.String(),
			ProjectID:        p.ProjectID.String(),
			Slug:             p.Slug,
			Enabled:          p.Enabled,
			DisplayName:      p.DisplayName,
			WelcomeMessage:   p.WelcomeMessage,
			AccentColor:      p.AccentColor,
			AllowPublicBoard: p.AllowPublicBoard,
		})
		if err != nil {
			if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
				if pg.Code == "23505" && pg.ConstraintName == "portals_slug_key" {
					return feedback.ErrSlugTaken
				}
				if pg.Code == "23503" {
					return feedback.ErrProjectNotFound
				}
			}
			return err
		}
		saved = feedback.Portal{
			ID:               row.ID,
			WorkspaceID:      id.WorkspaceID(row.WorkspaceID),
			ProjectID:        id.ProjectID(row.ProjectID),
			ProjectName:      row.ProjectName,
			ProjectSlug:      row.ProjectSlug,
			Slug:             row.Slug,
			Enabled:          row.Enabled,
			DisplayName:      row.DisplayName,
			WelcomeMessage:   row.WelcomeMessage,
			AccentColor:      row.AccentColor,
			AllowPublicBoard: row.AllowPublicBoard,
			CreatedAt:        row.CreatedAt,
			UpdatedAt:        row.UpdatedAt,
		}
		return s.recordAudit(ctx, tx, saved.WorkspaceID, actorID, "feedback.portal.upsert", "feedback_portal", saved.ID, map[string]any{
			"projectId": saved.ProjectID.String(),
			"slug":      saved.Slug,
			"enabled":   saved.Enabled,
		})
	})
	return saved, err
}

// PortalBySlug resolves a portal by its public slug.
func (s *Store) PortalBySlug(ctx context.Context, slug string) (feedback.Portal, error) {
	row, err := s.q.PortalBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return feedback.Portal{}, feedback.ErrNotFound
		}
		return feedback.Portal{}, err
	}
	return feedback.Portal{
		ID:               row.ID,
		WorkspaceID:      id.WorkspaceID(row.WorkspaceID),
		ProjectID:        id.ProjectID(row.ProjectID),
		ProjectName:      row.ProjectName,
		ProjectSlug:      row.ProjectSlug,
		Slug:             row.Slug,
		Enabled:          row.Enabled,
		DisplayName:      row.DisplayName,
		WelcomeMessage:   row.WelcomeMessage,
		AccentColor:      row.AccentColor,
		AllowPublicBoard: row.AllowPublicBoard,
		CreatedAt:        row.CreatedAt,
		UpdatedAt:        row.UpdatedAt,
	}, nil
}

// ListItems lists and counts filtered feedback entries inside a workspace.
func (s *Store) ListItems(ctx context.Context, filter feedback.ListFilter) ([]feedback.Item, int64, error) {
	var projectID, status, category, source string
	if filter.ProjectID != nil {
		projectID = filter.ProjectID.String()
	}
	if filter.Status != nil {
		status = string(*filter.Status)
	}
	if filter.Category != nil {
		category = string(*filter.Category)
	}
	if filter.Source != nil {
		source = string(*filter.Source)
	}

	total, err := s.q.CountItems(ctx, dbgen.CountItemsParams{
		WorkspaceID: filter.WorkspaceID.String(),
		ProjectID:   projectID,
		Status:      status,
		Category:    category,
		Source:      source,
		Query:       filter.Query,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.ListItems(ctx, dbgen.ListItemsParams{
		WorkspaceID: filter.WorkspaceID.String(),
		ProjectID:   projectID,
		Status:      status,
		Category:    category,
		Source:      source,
		Query:       filter.Query,
		PageLimit:   clampInt32(filter.Limit),
		PageOffset:  clampInt32(filter.Offset),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]feedback.Item, len(rows))
	for i, r := range rows {
		out[i] = itemFromListRow(r)
	}
	return out, total, nil
}

// GetItem fetches one feedback entry scoped to its workspace.
func (s *Store) GetItem(ctx context.Context, workspaceID id.WorkspaceID, feedbackID string) (feedback.Item, error) {
	row, err := s.q.GetItem(ctx, dbgen.GetItemParams{WorkspaceID: workspaceID.String(), ID: feedbackID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return feedback.Item{}, feedback.ErrNotFound
		}
		return feedback.Item{}, err
	}
	return itemFromGetRow(row), nil
}

// CreateItem inserts a new feedback record, auditing workspace-authenticated submissions.
func (s *Store) CreateItem(ctx context.Context, item feedback.Item, tokenHash string, actorID *id.UserID) (feedback.Item, error) {
	var created feedback.Item
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).CreateItem(ctx, dbgen.CreateItemParams{
			ID:                item.ID,
			WorkspaceID:       item.WorkspaceID.String(),
			ProjectID:         item.ProjectID.String(),
			TrackingCode:      item.TrackingCode,
			TrackingTokenHash: tokenHash,
			Category:          string(item.Category),
			Source:            string(item.Source),
			Status:            string(item.Status),
			IsPublic:          item.IsPublic,
			Title:             item.Title,
			Detail:            item.Detail,
			ReporterName:      item.ReporterName,
			ReporterContact:   item.ReporterContact,
			AppVersion:        item.AppVersion,
			PublicReply:       item.PublicReply,
			InternalNotes:     item.InternalNotes,
		})
		if err != nil {
			if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23503" {
				return feedback.ErrProjectNotFound
			}
			return err
		}
		created = itemFromCreateRow(row)
		if actorID != nil {
			return s.recordAudit(ctx, tx, created.WorkspaceID, *actorID, "feedback.item.create", "feedback_item", created.ID, map[string]any{
				"projectId":    created.ProjectID.String(),
				"trackingCode": created.TrackingCode,
				"source":       string(created.Source),
			})
		}
		return nil
	})
	return created, err
}

// UpdateItem persists triage updates and records an audit entry.
func (s *Store) UpdateItem(ctx context.Context, item feedback.Item, actorID id.UserID) (feedback.Item, error) {
	var updated feedback.Item
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := s.q.WithTx(tx).UpdateItem(ctx, dbgen.UpdateItemParams{
			WorkspaceID:    item.WorkspaceID.String(),
			ID:             item.ID,
			Category:       string(item.Category),
			Status:         string(item.Status),
			IsPublic:       item.IsPublic,
			PublicReply:    item.PublicReply,
			InternalNotes:  item.InternalNotes,
			ShippedVersion: item.ShippedVersion,
			MergedIntoID:   item.MergedIntoID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return feedback.ErrNotFound
			}
			return err
		}
		updated = itemFromUpdateRow(row)
		return s.recordAudit(ctx, tx, updated.WorkspaceID, actorID, "feedback.item.update", "feedback_item", updated.ID, map[string]any{
			"status":         string(updated.Status),
			"isPublic":       updated.IsPublic,
			"shippedVersion": updated.ShippedVersion,
		})
	})
	return updated, err
}

// LinkWorkItem binds a newly created project work item to the feedback entry.
func (s *Store) LinkWorkItem(ctx context.Context, workspaceID id.WorkspaceID, feedbackID string, workItemID id.WorkItemID, status feedback.Status, publicReply string, actorID id.UserID) (feedback.Item, error) {
	var updated feedback.Item
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		wid := workItemID.String()
		row, err := s.q.WithTx(tx).LinkWorkItem(ctx, dbgen.LinkWorkItemParams{
			WorkspaceID:      workspaceID.String(),
			ID:               feedbackID,
			LinkedWorkItemID: &wid,
			Status:           string(status),
			PublicReply:      publicReply,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return feedback.ErrNotFound
			}
			return err
		}
		updated = itemFromLinkRow(row)
		return s.recordAudit(ctx, tx, updated.WorkspaceID, actorID, "feedback.item.convert_task", "feedback_item", updated.ID, map[string]any{
			"workItemId": workItemID.String(),
			"status":     string(updated.Status),
		})
	})
	return updated, err
}

// DeleteItem deletes a feedback item inside its workspace.
func (s *Store) DeleteItem(ctx context.Context, workspaceID id.WorkspaceID, feedbackID string, actorID id.UserID) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := s.q.WithTx(tx).DeleteItem(ctx, dbgen.DeleteItemParams{
			WorkspaceID: workspaceID.String(),
			ID:          feedbackID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return feedback.ErrNotFound
		}
		return s.recordAudit(ctx, tx, workspaceID, actorID, "feedback.item.delete", "feedback_item", feedbackID, nil)
	})
}

// ListPublicItems lists published, non-duplicate roadmap items for an enabled portal.
func (s *Store) ListPublicItems(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, limit int) ([]feedback.PublicItem, error) {
	rows, err := s.q.ListPublicItems(ctx, dbgen.ListPublicItemsParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
		Limit:       clampInt32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]feedback.PublicItem, len(rows))
	for i, r := range rows {
		out[i] = feedback.PublicItem{
			ID:             r.ID,
			TrackingCode:   r.TrackingCode,
			Category:       feedback.Category(r.Category),
			Status:         feedback.Status(r.Status),
			Title:          r.Title,
			Detail:         r.Detail,
			AppVersion:     r.AppVersion,
			PublicReply:    r.PublicReply,
			ShippedVersion: r.ShippedVersion,
			UpvoteCount:    r.UpvoteCount,
			CreatedAt:      r.CreatedAt,
			UpdatedAt:      r.UpdatedAt,
		}
	}
	return out, nil
}

// GetItemByTokenHash resolves a submitter's item and, if merged, its canonical target.
func (s *Store) GetItemByTokenHash(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, tokenHash string) (feedback.Item, *feedback.Item, error) {
	row, err := s.q.GetItemByTokenHash(ctx, dbgen.GetItemByTokenHashParams{
		WorkspaceID:       workspaceID.String(),
		ProjectID:         projectID.String(),
		TrackingTokenHash: tokenHash,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return feedback.Item{}, nil, feedback.ErrNotFound
		}
		return feedback.Item{}, nil, err
	}
	own := itemFromTokenRow(row)
	if own.MergedIntoID == nil || *own.MergedIntoID == "" {
		return own, nil, nil
	}
	targetRow, err := s.q.GetItem(ctx, dbgen.GetItemParams{
		WorkspaceID: workspaceID.String(),
		ID:          *own.MergedIntoID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return own, nil, nil
		}
		return feedback.Item{}, nil, err
	}
	target := itemFromGetRow(targetRow)
	return own, &target, nil
}

// ToggleUpvote atomically inserts or removes a voter's upvote on a public item.
func (s *Store) ToggleUpvote(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, feedbackID, voterHash string) (feedback.UpvoteResult, error) {
	var res feedback.UpvoteResult
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.LockPublicItemForVote(ctx, dbgen.LockPublicItemForVoteParams{
			WorkspaceID: workspaceID.String(),
			ProjectID:   projectID.String(),
			ID:          feedbackID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return feedback.ErrNotFound
			}
			return err
		}
		deleted, err := q.DeleteVote(ctx, dbgen.DeleteVoteParams{ItemID: feedbackID, VoterHash: voterHash})
		if err != nil {
			return err
		}
		upvoted := false
		if deleted == 0 {
			if _, err := q.InsertVote(ctx, dbgen.InsertVoteParams{ItemID: feedbackID, VoterHash: voterHash}); err != nil {
				return err
			}
			upvoted = true
		}
		count, err := q.SyncUpvoteCount(ctx, feedbackID)
		if err != nil {
			return err
		}
		res = feedback.UpvoteResult{UpvoteCount: count, Upvoted: upvoted}
		return nil
	})
	return res, err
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

func ptrWorkItem(v *string) *id.WorkItemID {
	if v == nil || *v == "" {
		return nil
	}
	w := id.WorkItemID(*v)
	return &w
}

func itemFromListRow(r dbgen.ListItemsRow) feedback.Item {
	return feedback.Item{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, TrackingCode: r.TrackingCode,
		Category: feedback.Category(r.Category), Source: feedback.Source(r.Source), Status: feedback.Status(r.Status),
		IsPublic: r.IsPublic, Title: r.Title, Detail: r.Detail, ReporterName: r.ReporterName,
		ReporterContact: r.ReporterContact, AppVersion: r.AppVersion, PublicReply: r.PublicReply,
		InternalNotes: r.InternalNotes, LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID),
		MergedIntoID: r.MergedIntoID, ShippedVersion: r.ShippedVersion, UpvoteCount: r.UpvoteCount,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func itemFromGetRow(r dbgen.GetItemRow) feedback.Item {
	return feedback.Item{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, TrackingCode: r.TrackingCode,
		Category: feedback.Category(r.Category), Source: feedback.Source(r.Source), Status: feedback.Status(r.Status),
		IsPublic: r.IsPublic, Title: r.Title, Detail: r.Detail, ReporterName: r.ReporterName,
		ReporterContact: r.ReporterContact, AppVersion: r.AppVersion, PublicReply: r.PublicReply,
		InternalNotes: r.InternalNotes, LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID),
		MergedIntoID: r.MergedIntoID, ShippedVersion: r.ShippedVersion, UpvoteCount: r.UpvoteCount,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func itemFromCreateRow(r dbgen.CreateItemRow) feedback.Item {
	return feedback.Item{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, TrackingCode: r.TrackingCode,
		Category: feedback.Category(r.Category), Source: feedback.Source(r.Source), Status: feedback.Status(r.Status),
		IsPublic: r.IsPublic, Title: r.Title, Detail: r.Detail, ReporterName: r.ReporterName,
		ReporterContact: r.ReporterContact, AppVersion: r.AppVersion, PublicReply: r.PublicReply,
		InternalNotes: r.InternalNotes, LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID),
		MergedIntoID: r.MergedIntoID, ShippedVersion: r.ShippedVersion, UpvoteCount: r.UpvoteCount,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func itemFromUpdateRow(r dbgen.UpdateItemRow) feedback.Item {
	return feedback.Item{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, TrackingCode: r.TrackingCode,
		Category: feedback.Category(r.Category), Source: feedback.Source(r.Source), Status: feedback.Status(r.Status),
		IsPublic: r.IsPublic, Title: r.Title, Detail: r.Detail, ReporterName: r.ReporterName,
		ReporterContact: r.ReporterContact, AppVersion: r.AppVersion, PublicReply: r.PublicReply,
		InternalNotes: r.InternalNotes, LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID),
		MergedIntoID: r.MergedIntoID, ShippedVersion: r.ShippedVersion, UpvoteCount: r.UpvoteCount,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func itemFromLinkRow(r dbgen.LinkWorkItemRow) feedback.Item {
	return feedback.Item{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, TrackingCode: r.TrackingCode,
		Category: feedback.Category(r.Category), Source: feedback.Source(r.Source), Status: feedback.Status(r.Status),
		IsPublic: r.IsPublic, Title: r.Title, Detail: r.Detail, ReporterName: r.ReporterName,
		ReporterContact: r.ReporterContact, AppVersion: r.AppVersion, PublicReply: r.PublicReply,
		InternalNotes: r.InternalNotes, LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID),
		MergedIntoID: r.MergedIntoID, ShippedVersion: r.ShippedVersion, UpvoteCount: r.UpvoteCount,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func itemFromTokenRow(r dbgen.GetItemByTokenHashRow) feedback.Item {
	return feedback.Item{
		ID: r.ID, WorkspaceID: id.WorkspaceID(r.WorkspaceID), ProjectID: id.ProjectID(r.ProjectID),
		ProjectName: r.ProjectName, ProjectSlug: r.ProjectSlug, TrackingCode: r.TrackingCode,
		Category: feedback.Category(r.Category), Source: feedback.Source(r.Source), Status: feedback.Status(r.Status),
		IsPublic: r.IsPublic, Title: r.Title, Detail: r.Detail, ReporterName: r.ReporterName,
		ReporterContact: r.ReporterContact, AppVersion: r.AppVersion, PublicReply: r.PublicReply,
		InternalNotes: r.InternalNotes, LinkedWorkItemID: ptrWorkItem(r.LinkedWorkItemID),
		MergedIntoID: r.MergedIntoID, ShippedVersion: r.ShippedVersion, UpvoteCount: r.UpvoteCount,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}
