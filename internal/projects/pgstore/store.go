// Package pgstore implements the projects domain Store and Tx interfaces against
// PostgreSQL 17 using sqlc-generated workspace-scoped queries and short pgx transactions.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	"solomast/internal/projects/pgstore/dbgen"
)

const pgUniqueViolationCode = "23505"

// TxHooks allows the composition root (cmd/panel) to attach same-transaction
// timeline, audit, and research carry-over callbacks without cross-pgstore imports.
type TxHooks struct {
	OnTimeline       func(ctx context.Context, tx pgx.Tx, rec projects.TimelineRecord) error
	OnAudit          func(ctx context.Context, tx pgx.Tx, rec projects.AuditRecord) error
	LoadIdeaResearch func(ctx context.Context, tx pgx.Tx, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]projects.ResearchCarryOver, error)
}

// Store implements projects.Store backed by a shared PostgreSQL 17 connection pool.
type Store struct {
	pool  *pgxpool.Pool
	hooks TxHooks
	txStore
}

// New constructs a PostgreSQL-backed projects Store.
func New(pool *pgxpool.Pool, hooks TxHooks) *Store {
	return &Store{
		pool:    pool,
		hooks:   hooks,
		txStore: txStore{q: dbgen.New(pool), hooks: hooks},
	}
}

// InTx executes fn inside a short PostgreSQL transaction bound to sqlc queries
// and the configured cross-domain timeline/audit hooks.
func (s *Store) InTx(ctx context.Context, fn func(projects.Tx) error) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{
			q:     s.q.WithTx(tx),
			tx:    tx,
			hooks: s.hooks,
		})
	})
}

type txStore struct {
	q     *dbgen.Queries
	tx    pgx.Tx
	hooks TxHooks
}

func (s *txStore) CreateIdea(ctx context.Context, idea projects.Idea) (projects.Idea, error) {
	row, err := s.q.CreateIdea(ctx, dbgen.CreateIdeaParams{
		WorkspaceID: idea.WorkspaceID.String(),
		ID:          idea.ID.String(),
		Title:       idea.Title,
		Summary:     idea.Summary,
		CategoryID:  optCategoryID(idea.CategoryID),
		Category:    idea.Category,
		Tags:        nonNilStrings(idea.Tags),
		Starred:     idea.Starred,
		Pinned:      idea.Pinned,
		CreatedBy:   idea.CreatedBy.String(),
	})
	if err != nil {
		return projects.Idea{}, err
	}
	return toIdea(row), nil
}

func (s *txStore) GetIdea(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID) (projects.Idea, error) {
	row, err := s.q.GetIdea(ctx, dbgen.GetIdeaParams{
		WorkspaceID: workspaceID.String(),
		ID:          ideaID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.Idea{}, projects.ErrNotFound
		}
		return projects.Idea{}, err
	}
	return toIdea(row), nil
}

func (s *txStore) LockIdeaForConversion(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID) (projects.Idea, error) {
	row, err := s.q.LockIdeaForConversion(ctx, dbgen.LockIdeaForConversionParams{
		WorkspaceID: workspaceID.String(),
		ID:          ideaID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.Idea{}, projects.ErrNotFound
		}
		return projects.Idea{}, err
	}
	return toIdea(row), nil
}

func (s *txStore) UpdateIdea(ctx context.Context, idea projects.Idea) (projects.Idea, error) {
	row, err := s.q.UpdateIdea(ctx, dbgen.UpdateIdeaParams{
		WorkspaceID: idea.WorkspaceID.String(),
		ID:          idea.ID.String(),
		Title:       idea.Title,
		Summary:     idea.Summary,
		CategoryID:  optCategoryID(idea.CategoryID),
		Category:    idea.Category,
		Tags:        nonNilStrings(idea.Tags),
		Status:      string(idea.Status),
		Starred:     idea.Starred,
		Pinned:      idea.Pinned,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.Idea{}, projects.ErrNotFound
		}
		return projects.Idea{}, err
	}
	return toIdea(row), nil
}

func (s *txStore) LinkIdeaToProject(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID, projectID id.ProjectID) (projects.Idea, error) {
	pid := projectID.String()
	row, err := s.q.LinkIdeaToProject(ctx, dbgen.LinkIdeaToProjectParams{
		WorkspaceID: workspaceID.String(),
		ID:          ideaID.String(),
		ProjectID:   &pid,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.Idea{}, projects.ErrNotFound
		}
		return projects.Idea{}, err
	}
	return toIdea(row), nil
}

func (s *txStore) ListIdeas(ctx context.Context, filter projects.ListIdeasFilter) ([]projects.Idea, int64, error) {
	wsID := filter.WorkspaceID.String()
	var statusPtr *string
	if filter.Status != nil {
		st := string(*filter.Status)
		statusPtr = &st
	}

	total, err := s.q.CountIdeas(ctx, dbgen.CountIdeasParams{
		WorkspaceID: wsID,
		Status:      statusPtr,
		Category:    filter.Category,
		Tag:         filter.Tag,
		Starred:     filter.Starred,
		Pinned:      filter.Pinned,
		Query:       filter.Query,
	})
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	rows, err := s.q.ListIdeas(ctx, dbgen.ListIdeasParams{
		WorkspaceID: wsID,
		Status:      statusPtr,
		Category:    filter.Category,
		Tag:         filter.Tag,
		Starred:     filter.Starred,
		Pinned:      filter.Pinned,
		Query:       filter.Query,
		LimitRows:   int32(filter.Limit),  //nolint:gosec // limit is bounded to <= 100 in service layer
		OffsetRows:  int32(filter.Offset), //nolint:gosec // offset is bounded to <= 1_000_000 in service layer
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]projects.Idea, 0, len(rows))
	for _, row := range rows {
		out = append(out, toIdea(row))
	}
	return out, total, nil
}

func (s *txStore) ListIdeaCategories(ctx context.Context, workspaceID id.WorkspaceID) ([]projects.IdeaCategory, error) {
	rows, err := s.q.ListIdeaCategories(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]projects.IdeaCategory, 0, len(rows))
	for _, row := range rows {
		out = append(out, projects.IdeaCategory{
			ID:          id.CategoryID(row.ID),
			WorkspaceID: id.WorkspaceID(row.WorkspaceID),
			Name:        row.Name,
			SortOrder:   int(row.SortOrder),
			IdeaCount:   row.IdeaCount,
			CreatedBy:   id.UserID(row.CreatedBy),
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		})
	}
	return out, nil
}

func (s *txStore) GetIdeaCategory(ctx context.Context, workspaceID id.WorkspaceID, categoryID id.CategoryID) (projects.IdeaCategory, error) {
	row, err := s.q.GetIdeaCategory(ctx, dbgen.GetIdeaCategoryParams{
		WorkspaceID: workspaceID.String(),
		ID:          categoryID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.IdeaCategory{}, projects.ErrNotFound
		}
		return projects.IdeaCategory{}, err
	}
	return projects.IdeaCategory{
		ID:          id.CategoryID(row.ID),
		WorkspaceID: id.WorkspaceID(row.WorkspaceID),
		Name:        row.Name,
		SortOrder:   int(row.SortOrder),
		IdeaCount:   row.IdeaCount,
		CreatedBy:   id.UserID(row.CreatedBy),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (s *txStore) GetIdeaCategoryByName(ctx context.Context, workspaceID id.WorkspaceID, name string) (projects.IdeaCategory, error) {
	row, err := s.q.GetIdeaCategoryByName(ctx, dbgen.GetIdeaCategoryByNameParams{
		WorkspaceID: workspaceID.String(),
		Lower:       name,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.IdeaCategory{}, projects.ErrNotFound
		}
		return projects.IdeaCategory{}, err
	}
	return toIdeaCategory(row), nil
}

func (s *txStore) CreateIdeaCategory(ctx context.Context, cat projects.IdeaCategory) (projects.IdeaCategory, error) {
	// Use a savepoint when inside a transaction so a concurrent category name collision
	// can recover without aborting the surrounding PostgreSQL transaction.
	var sp pgx.Tx
	if s.tx != nil {
		var err error
		sp, err = s.tx.Begin(ctx)
		if err != nil {
			return projects.IdeaCategory{}, fmt.Errorf("begin category insert savepoint: %w", err)
		}
	}
	q := s.q
	if sp != nil {
		q = s.q.WithTx(sp)
	}

	row, err := q.CreateIdeaCategory(ctx, dbgen.CreateIdeaCategoryParams{
		WorkspaceID: cat.WorkspaceID.String(),
		ID:          cat.ID.String(),
		Name:        cat.Name,
		SortOrder:   int32(cat.SortOrder), //nolint:gosec // sort order is bounded to <= 10000 in service layer
		CreatedBy:   cat.CreatedBy.String(),
	})
	if err != nil {
		if sp != nil {
			_ = sp.Rollback(ctx)
		}
		return projects.IdeaCategory{}, mapProjectWriteErr(err)
	}
	if sp != nil {
		if err := sp.Commit(ctx); err != nil {
			return projects.IdeaCategory{}, fmt.Errorf("commit category insert savepoint: %w", err)
		}
	}
	return toIdeaCategory(row), nil
}

func (s *txStore) UpdateIdeaCategory(ctx context.Context, cat projects.IdeaCategory) (projects.IdeaCategory, error) {
	row, err := s.q.UpdateIdeaCategory(ctx, dbgen.UpdateIdeaCategoryParams{
		WorkspaceID: cat.WorkspaceID.String(),
		ID:          cat.ID.String(),
		Name:        cat.Name,
		SortOrder:   int32(cat.SortOrder), //nolint:gosec // sort order is bounded to <= 10000 in service layer
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.IdeaCategory{}, projects.ErrNotFound
		}
		return projects.IdeaCategory{}, mapProjectWriteErr(err)
	}
	return toIdeaCategory(row), nil
}

func (s *txStore) SyncIdeasCategoryName(ctx context.Context, workspaceID id.WorkspaceID, categoryID id.CategoryID, name string) error {
	cid := categoryID.String()
	return s.q.SyncIdeasCategoryName(ctx, dbgen.SyncIdeasCategoryNameParams{
		WorkspaceID: workspaceID.String(),
		CategoryID:  &cid,
		Category:    name,
	})
}

func (s *txStore) ClearIdeasCategory(ctx context.Context, workspaceID id.WorkspaceID, categoryID id.CategoryID) error {
	cid := categoryID.String()
	return s.q.ClearIdeasCategory(ctx, dbgen.ClearIdeasCategoryParams{
		WorkspaceID: workspaceID.String(),
		CategoryID:  &cid,
	})
}

func (s *txStore) DeleteIdeaCategory(ctx context.Context, workspaceID id.WorkspaceID, categoryID id.CategoryID) (int64, error) {
	return s.q.DeleteIdeaCategory(ctx, dbgen.DeleteIdeaCategoryParams{
		WorkspaceID: workspaceID.String(),
		ID:          categoryID.String(),
	})
}

func (s *txStore) CreateProject(ctx context.Context, project projects.Project) (projects.Project, error) {
	metaJSON := []byte("{}")
	if len(project.Metadata) > 0 {
		encoded, err := json.Marshal(project.Metadata)
		if err != nil {
			return projects.Project{}, fmt.Errorf("marshal project metadata: %w", err)
		}
		metaJSON = encoded
	}

	// Use a savepoint when inside a transaction so an auto-slug retry can recover
	// cleanly after a unique violation without aborting the outer PostgreSQL transaction.
	var sp pgx.Tx
	if s.tx != nil {
		var err error
		sp, err = s.tx.Begin(ctx)
		if err != nil {
			return projects.Project{}, fmt.Errorf("begin project insert savepoint: %w", err)
		}
	}

	q := s.q
	if sp != nil {
		q = s.q.WithTx(sp)
	}

	row, err := q.CreateProject(ctx, dbgen.CreateProjectParams{
		WorkspaceID:  project.WorkspaceID.String(),
		ID:           project.ID.String(),
		Name:         project.Name,
		Slug:         project.Slug,
		Summary:      project.Summary,
		Stage:        string(project.Stage),
		Visibility:   string(project.Visibility),
		RepoUrl:      project.RepoURL,
		Metadata:     metaJSON,
		SourceIdeaID: optIdeaID(project.SourceIdeaID),
		CreatedBy:    project.CreatedBy.String(),
	})
	if err != nil {
		if sp != nil {
			_ = sp.Rollback(ctx)
		}
		return projects.Project{}, mapProjectWriteErr(err)
	}
	if sp != nil {
		if err := sp.Commit(ctx); err != nil {
			return projects.Project{}, fmt.Errorf("commit project insert savepoint: %w", err)
		}
	}
	return toProject(row)
}

func (s *txStore) GetProject(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (projects.Project, error) {
	row, err := s.q.GetProject(ctx, dbgen.GetProjectParams{
		WorkspaceID: workspaceID.String(),
		ID:          projectID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.Project{}, projects.ErrNotFound
		}
		return projects.Project{}, err
	}
	return toProject(row)
}

func (s *txStore) UpdateProject(ctx context.Context, project projects.Project) (projects.Project, error) {
	metaJSON := []byte("{}")
	if len(project.Metadata) > 0 {
		encoded, err := json.Marshal(project.Metadata)
		if err != nil {
			return projects.Project{}, fmt.Errorf("marshal project metadata: %w", err)
		}
		metaJSON = encoded
	}
	row, err := s.q.UpdateProject(ctx, dbgen.UpdateProjectParams{
		WorkspaceID: project.WorkspaceID.String(),
		ID:          project.ID.String(),
		Name:        project.Name,
		Slug:        project.Slug,
		Summary:     project.Summary,
		Stage:       string(project.Stage),
		Visibility:  string(project.Visibility),
		RepoUrl:     project.RepoURL,
		Metadata:    metaJSON,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.Project{}, projects.ErrNotFound
		}
		return projects.Project{}, mapProjectWriteErr(err)
	}
	return toProject(row)
}

func (s *txStore) ListProjects(ctx context.Context, filter projects.ListProjectsFilter) ([]projects.Project, int64, error) {
	wsID := filter.WorkspaceID.String()
	var stagePtr *string
	if filter.Stage != nil {
		st := string(*filter.Stage)
		stagePtr = &st
	}

	total, err := s.q.CountProjects(ctx, dbgen.CountProjectsParams{
		WorkspaceID: wsID,
		Stage:       stagePtr,
		Query:       filter.Query,
	})
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	rows, err := s.q.ListProjects(ctx, dbgen.ListProjectsParams{
		WorkspaceID: wsID,
		Stage:       stagePtr,
		Query:       filter.Query,
		LimitRows:   int32(filter.Limit),  //nolint:gosec // limit is bounded to <= 100 in service layer
		OffsetRows:  int32(filter.Offset), //nolint:gosec // offset is bounded to <= 1_000_000 in service layer
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]projects.Project, 0, len(rows))
	for _, row := range rows {
		prj, convErr := toProject(row)
		if convErr != nil {
			return nil, 0, convErr
		}
		out = append(out, prj)
	}
	return out, total, nil
}

func (s *txStore) RecordTimeline(ctx context.Context, rec projects.TimelineRecord) error {
	if s.hooks.OnTimeline == nil {
		return nil
	}
	if s.tx == nil {
		return errors.New("timeline hook requires active transaction")
	}
	return s.hooks.OnTimeline(ctx, s.tx, rec)
}

func (s *txStore) RecordAudit(ctx context.Context, rec projects.AuditRecord) error {
	if s.hooks.OnAudit == nil {
		return nil
	}
	if s.tx == nil {
		return errors.New("audit hook requires active transaction")
	}
	return s.hooks.OnAudit(ctx, s.tx, rec)
}

func (s *txStore) InsertProjectMemory(ctx context.Context, mem projects.ProjectMemory) (projects.ProjectMemory, error) {
	metaJSON := []byte("{}")
	if len(mem.Metadata) > 0 {
		encoded, err := json.Marshal(mem.Metadata)
		if err != nil {
			return projects.ProjectMemory{}, fmt.Errorf("marshal project memory metadata: %w", err)
		}
		metaJSON = encoded
	}
	if mem.ID.IsZero() {
		mem.ID = id.NewMemory()
	}
	row, err := s.q.InsertProjectMemory(ctx, dbgen.InsertProjectMemoryParams{
		WorkspaceID: mem.WorkspaceID.String(),
		ID:          mem.ID.String(),
		ProjectID:   mem.ProjectID.String(),
		Kind:        string(mem.Kind),
		Title:       mem.Title,
		Content:     mem.Content,
		SourceType:  mem.SourceType,
		SourceID:    mem.SourceID,
		Confirmed:   mem.Confirmed,
		Metadata:    metaJSON,
		CreatedBy:   mem.CreatedBy.String(),
	})
	if err != nil {
		return projects.ProjectMemory{}, err
	}
	return toProjectMemory(row)
}

func (s *txStore) ListProjectMemories(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]projects.ProjectMemory, error) {
	rows, err := s.q.ListProjectMemories(ctx, dbgen.ListProjectMemoriesParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]projects.ProjectMemory, 0, len(rows))
	for _, row := range rows {
		mem, convErr := toProjectMemory(row)
		if convErr != nil {
			return nil, convErr
		}
		out = append(out, mem)
	}
	return out, nil
}

func (s *txStore) LoadIdeaResearchCarryOvers(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]projects.ResearchCarryOver, error) {
	if s.hooks.LoadIdeaResearch == nil || s.tx == nil {
		return nil, nil
	}
	return s.hooks.LoadIdeaResearch(ctx, s.tx, workspaceID, ideaID)
}

func (s *txStore) CanParentWorkItem(ctx context.Context, wsID id.WorkspaceID, projectID id.ProjectID, childID, parentID id.WorkItemID) (bool, error) {
	// Serialize reparenting per project before reading the path. Concurrent opposite moves
	// must not both validate against the old tree. Key-share locks for FKs stay compatible.
	if _, err := s.q.LockWorkItemTree(ctx, dbgen.LockWorkItemTreeParams{WorkspaceID: wsID.String(), ID: projectID.String()}); err != nil {
		return false, err
	}
	ok, err := s.q.CanParentWorkItem(ctx, dbgen.CanParentWorkItemParams{
		WorkspaceID: wsID.String(), ProjectID: optProjectID(projectID), ID: parentID.String(), ChildID: childID.String(),
	})
	return ok.Valid && ok.Bool, err
}

func (s *txStore) DetachWorkItemChildren(ctx context.Context, wsID id.WorkspaceID, projectID id.ProjectID, parentID id.WorkItemID) error {
	return s.q.DetachWorkItemChildren(ctx, dbgen.DetachWorkItemChildrenParams{
		WorkspaceID: wsID.String(), ProjectID: optProjectID(projectID), ParentID: optWorkItemID(parentID),
	})
}

func optWorkItemID(v id.WorkItemID) *string {
	if v.IsZero() {
		return nil
	}
	raw := v.String()
	return &raw
}

func encodeTaskDetails(details *projects.WorkItemDetails) ([]byte, error) {
	if details == nil {
		return nil, nil
	}
	return json.Marshal(details)
}

func (s *txStore) CreateWorkItem(ctx context.Context, item projects.WorkItem) (projects.WorkItem, error) {
	due, err := toPgDate(item.DueDate)
	if err != nil {
		return projects.WorkItem{}, fmt.Errorf("parse work item due date: %w", err)
	}
	planned, err := toPgDate(item.PlannedDate)
	if err != nil {
		return projects.WorkItem{}, fmt.Errorf("parse work item planned date: %w", err)
	}
	details, err := encodeTaskDetails(item.Details)
	if err != nil {
		return projects.WorkItem{}, fmt.Errorf("encode work item details: %w", err)
	}
	row, err := s.q.CreateWorkItem(ctx, dbgen.CreateWorkItemParams{
		ParentID:     optWorkItemID(item.ParentID),
		AgentDetails: details,
		WorkspaceID:  item.WorkspaceID.String(),
		ID:           item.ID.String(),
		ProjectID:    optProjectID(item.ProjectID),
		Title:        item.Title,
		Description:  item.Description,
		Status:       string(item.Status),
		Priority:     string(item.Priority),
		AssigneeID:   optUserID(item.AssigneeID),
		DueDate:      due,
		PlannedDate:  planned,
		PersonalOnly: item.PersonalOnly,
		Tags:         nonNilStrings(item.Tags),
		CreatedBy:    item.CreatedBy.String(),
		CompletedAt:  item.CompletedAt,
	})
	if err != nil {
		return projects.WorkItem{}, err
	}
	return toWorkItem(row)
}

func (s *txStore) GetWorkItem(ctx context.Context, workspaceID id.WorkspaceID, workItemID id.WorkItemID) (projects.WorkItem, error) {
	var row dbgen.ProjectsWorkItem
	var err error
	params := dbgen.GetWorkItemParams{WorkspaceID: workspaceID.String(), ID: workItemID.String()}
	// Only transactional reads precede a full-row write; lock to preserve concurrent patches.
	if s.tx != nil {
		row, err = s.q.LockWorkItem(ctx, dbgen.LockWorkItemParams(params))
	} else {
		row, err = s.q.GetWorkItem(ctx, params)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.WorkItem{}, projects.ErrNotFound
		}
		return projects.WorkItem{}, err
	}
	return toWorkItem(row)
}

func (s *txStore) UpdateWorkItem(ctx context.Context, item projects.WorkItem) (projects.WorkItem, error) {
	due, err := toPgDate(item.DueDate)
	if err != nil {
		return projects.WorkItem{}, fmt.Errorf("parse work item due date: %w", err)
	}
	planned, err := toPgDate(item.PlannedDate)
	if err != nil {
		return projects.WorkItem{}, fmt.Errorf("parse work item planned date: %w", err)
	}
	details, err := encodeTaskDetails(item.Details)
	if err != nil {
		return projects.WorkItem{}, fmt.Errorf("encode work item details: %w", err)
	}
	row, err := s.q.UpdateWorkItem(ctx, dbgen.UpdateWorkItemParams{
		ParentID:     optWorkItemID(item.ParentID),
		AgentDetails: details,
		WorkspaceID:  item.WorkspaceID.String(),
		ID:           item.ID.String(),
		ProjectID:    optProjectID(item.ProjectID),
		Title:        item.Title,
		Description:  item.Description,
		Status:       string(item.Status),
		Priority:     string(item.Priority),
		AssigneeID:   optUserID(item.AssigneeID),
		DueDate:      due,
		PlannedDate:  planned,
		PersonalOnly: item.PersonalOnly,
		Tags:         nonNilStrings(item.Tags),
		CompletedAt:  item.CompletedAt,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return projects.WorkItem{}, projects.ErrNotFound
		}
		return projects.WorkItem{}, err
	}
	return toWorkItem(row)
}

func (s *txStore) DeleteWorkItem(ctx context.Context, workspaceID id.WorkspaceID, workItemID id.WorkItemID) (int64, error) {
	return s.q.DeleteWorkItem(ctx, dbgen.DeleteWorkItemParams{
		WorkspaceID: workspaceID.String(),
		ID:          workItemID.String(),
	})
}

func (s *txStore) ListWorkItems(ctx context.Context, filter projects.ListWorkItemsFilter) ([]projects.WorkItem, int64, error) {
	wsID := filter.WorkspaceID.String()
	actorID := filter.ActorID.String()
	var prjPtr, statusPtr, prioPtr, scopePtr *string
	if filter.ProjectID != nil && !filter.ProjectID.IsZero() {
		v := filter.ProjectID.String()
		prjPtr = &v
	}
	if filter.Status != nil {
		v := string(*filter.Status)
		statusPtr = &v
	}
	if filter.Priority != nil {
		v := string(*filter.Priority)
		prioPtr = &v
	}
	if filter.Scope != nil {
		v := string(*filter.Scope)
		scopePtr = &v
	}

	total, err := s.q.CountWorkItems(ctx, dbgen.CountWorkItemsParams{
		WorkspaceID: wsID,
		ActorID:     actorID,
		ProjectID:   prjPtr,
		Status:      statusPtr,
		Priority:    prioPtr,
		Scope:       scopePtr,
		Query:       filter.Query,
	})
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	rows, err := s.q.ListWorkItems(ctx, dbgen.ListWorkItemsParams{
		WorkspaceID: wsID,
		ActorID:     actorID,
		ProjectID:   prjPtr,
		Status:      statusPtr,
		Priority:    prioPtr,
		Scope:       scopePtr,
		Query:       filter.Query,
		LimitRows:   int32(filter.Limit),  //nolint:gosec // limit is bounded to <= 100 in service layer
		OffsetRows:  int32(filter.Offset), //nolint:gosec // offset is bounded to <= 1_000_000 in service layer
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]projects.WorkItem, 0, len(rows))
	for _, row := range rows {
		item, decodeErr := toWorkItem(row)
		if decodeErr != nil {
			return nil, 0, decodeErr
		}
		out = append(out, item)
	}
	return out, total, nil
}

func (s *txStore) UpsertProjectSource(ctx context.Context, src projects.ProjectSource) (projects.ProjectSource, error) {
	row, err := s.q.UpsertProjectSource(ctx, dbgen.UpsertProjectSourceParams{
		WorkspaceID:       src.WorkspaceID.String(),
		ID:                src.ID.String(),
		ProjectID:         src.ProjectID.String(),
		Kind:              string(src.Kind),
		Label:             src.Label,
		Locator:           src.Locator,
		NormalizedLocator: src.NormalizedLocator,
		Branch:            src.Branch,
		DeviceLabel:       src.DeviceLabel,
		SyncState:         string(src.SyncState),
		CreatedBy:         src.CreatedBy.String(),
	})
	if err != nil {
		return projects.ProjectSource{}, err
	}
	return toProjectSource(row), nil
}

func (s *txStore) ListProjectSources(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]projects.ProjectSource, error) {
	rows, err := s.q.ListProjectSources(ctx, dbgen.ListProjectSourcesParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]projects.ProjectSource, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProjectSource(row))
	}
	return out, nil
}

func (s *txStore) ListWorkspaceProjectSources(ctx context.Context, workspaceID id.WorkspaceID) ([]projects.ProjectSource, error) {
	rows, err := s.q.ListWorkspaceProjectSources(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]projects.ProjectSource, 0, len(rows))
	for _, row := range rows {
		out = append(out, toProjectSource(row))
	}
	return out, nil
}

func toProjectMemory(row dbgen.ProjectsProjectMemory) (projects.ProjectMemory, error) {
	meta := map[string]any{}
	if len(row.Metadata) > 0 {
		if err := json.Unmarshal(row.Metadata, &meta); err != nil {
			return projects.ProjectMemory{}, fmt.Errorf("unmarshal project memory metadata: %w", err)
		}
	}
	return projects.ProjectMemory{
		ID:          id.MemoryID(row.ID),
		WorkspaceID: id.WorkspaceID(row.WorkspaceID),
		ProjectID:   id.ProjectID(row.ProjectID),
		Kind:        projects.ProjectMemoryKind(row.Kind),
		Title:       row.Title,
		Content:     row.Content,
		SourceType:  row.SourceType,
		SourceID:    row.SourceID,
		Confirmed:   row.Confirmed,
		Metadata:    meta,
		CreatedBy:   id.UserID(row.CreatedBy),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func toIdea(row dbgen.ProjectsIdea) projects.Idea {
	var prjID id.ProjectID
	if row.ProjectID != nil {
		prjID = id.ProjectID(*row.ProjectID)
	}
	var catID id.CategoryID
	if row.CategoryID != nil {
		catID = id.CategoryID(*row.CategoryID)
	}
	tags := row.Tags
	if tags == nil {
		tags = []string{}
	}
	return projects.Idea{
		ID:          id.IdeaID(row.ID),
		WorkspaceID: id.WorkspaceID(row.WorkspaceID),
		Title:       row.Title,
		Summary:     row.Summary,
		CategoryID:  catID,
		Category:    row.Category,
		Tags:        tags,
		Status:      projects.IdeaStatus(row.Status),
		Starred:     row.Starred,
		Pinned:      row.Pinned,
		ProjectID:   prjID,
		CreatedBy:   id.UserID(row.CreatedBy),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func toIdeaCategory(row dbgen.ProjectsIdeaCategory) projects.IdeaCategory {
	return projects.IdeaCategory{
		ID:          id.CategoryID(row.ID),
		WorkspaceID: id.WorkspaceID(row.WorkspaceID),
		Name:        row.Name,
		SortOrder:   int(row.SortOrder),
		CreatedBy:   id.UserID(row.CreatedBy),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func toProject(row dbgen.ProjectsProject) (projects.Project, error) {
	meta := map[string]any{}
	if len(row.Metadata) > 0 {
		if err := json.Unmarshal(row.Metadata, &meta); err != nil {
			return projects.Project{}, fmt.Errorf("unmarshal project metadata: %w", err)
		}
	}
	var srcIdea id.IdeaID
	if row.SourceIdeaID != nil {
		srcIdea = id.IdeaID(*row.SourceIdeaID)
	}
	return projects.Project{
		ID:           id.ProjectID(row.ID),
		WorkspaceID:  id.WorkspaceID(row.WorkspaceID),
		Name:         row.Name,
		Slug:         row.Slug,
		Summary:      row.Summary,
		Stage:        projects.ProjectStage(row.Stage),
		Visibility:   projects.ProjectVisibility(row.Visibility),
		RepoURL:      row.RepoUrl,
		Metadata:     meta,
		SourceIdeaID: srcIdea,
		CreatedBy:    id.UserID(row.CreatedBy),
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}, nil
}

func optIdeaID(v id.IdeaID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optCategoryID(v id.CategoryID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optProjectID(v id.ProjectID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optUserID(v id.UserID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func toPgDate(raw string) (pgtype.Date, error) {
	if raw == "" {
		return pgtype.Date{Valid: false}, nil
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return pgtype.Date{}, err
	}
	return pgtype.Date{Time: parsed, Valid: true}, nil
}

func fromPgDate(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
}

func toWorkItem(row dbgen.ProjectsWorkItem) (projects.WorkItem, error) {
	var parentID id.WorkItemID
	if row.ParentID != nil {
		parentID = id.WorkItemID(*row.ParentID)
	}
	var details *projects.WorkItemDetails
	if len(row.AgentDetails) > 0 {
		if err := json.Unmarshal(row.AgentDetails, &details); err != nil {
			return projects.WorkItem{}, fmt.Errorf("decode work item details: %w", err)
		}
	}
	var prjID id.ProjectID
	if row.ProjectID != nil {
		prjID = id.ProjectID(*row.ProjectID)
	}
	var assigneeID id.UserID
	if row.AssigneeID != nil {
		assigneeID = id.UserID(*row.AssigneeID)
	}
	tags := row.Tags
	if tags == nil {
		tags = []string{}
	}
	return projects.WorkItem{
		Details: details, ParentID: parentID,
		ID:           id.WorkItemID(row.ID),
		WorkspaceID:  id.WorkspaceID(row.WorkspaceID),
		ProjectID:    prjID,
		Title:        row.Title,
		Description:  row.Description,
		Status:       projects.WorkItemStatus(row.Status),
		Priority:     projects.WorkItemPriority(row.Priority),
		AssigneeID:   assigneeID,
		DueDate:      fromPgDate(row.DueDate),
		PlannedDate:  fromPgDate(row.PlannedDate),
		PersonalOnly: row.PersonalOnly,
		Tags:         tags,
		CreatedBy:    id.UserID(row.CreatedBy),
		CompletedAt:  row.CompletedAt,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}, nil
}

func toProjectSource(row dbgen.ProjectsProjectSource) projects.ProjectSource {
	return projects.ProjectSource{
		ID:                id.ProjectSourceID(row.ID),
		WorkspaceID:       id.WorkspaceID(row.WorkspaceID),
		ProjectID:         id.ProjectID(row.ProjectID),
		Kind:              projects.ProjectSourceKind(row.Kind),
		Label:             row.Label,
		Locator:           row.Locator,
		NormalizedLocator: row.NormalizedLocator,
		Branch:            row.Branch,
		DeviceLabel:       row.DeviceLabel,
		SyncState:         projects.ProjectSourceSyncState(row.SyncState),
		CreatedBy:         id.UserID(row.CreatedBy),
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func mapProjectWriteErr(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == pgUniqueViolationCode {
		switch pgErr.ConstraintName {
		case "projects_workspace_id_slug_key":
			return projects.ErrSlugConflict
		case "idx_projects_workspace_source_idea":
			return projects.ErrIdeaAlreadyConverted
		case "idx_idea_categories_workspace_name_lower":
			return projects.ErrCategoryConflict
		}
	}
	return err
}
