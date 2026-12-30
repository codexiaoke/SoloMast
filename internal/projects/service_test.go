package projects_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
)

type fakeAccess struct {
	mu      sync.Mutex
	allowed map[string]bool
}

func newFakeAccess() *fakeAccess {
	return &fakeAccess{allowed: make(map[string]bool)}
}

func (f *fakeAccess) Allow(wsID id.WorkspaceID, userID id.UserID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.allowed[wsID.String()+":"+userID.String()] = true
}

func (f *fakeAccess) Revoke(wsID id.WorkspaceID, userID id.UserID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.allowed, wsID.String()+":"+userID.String())
}

func (f *fakeAccess) CanReadWorkspace(_ context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	return f.check(actorID, workspaceID)
}

func (f *fakeAccess) CanWriteWorkspace(_ context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	return f.check(actorID, workspaceID)
}

func (f *fakeAccess) check(actorID id.UserID, workspaceID id.WorkspaceID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.allowed[workspaceID.String()+":"+actorID.String()] {
		return nil
	}
	return apperr.Forbidden("WORKSPACE_ACCESS_DENIED", "workspace access denied")
}

type memoryStore struct {
	projects.DocumentQueries
	projects.PlanQueries
	projects.EnvironmentQueries
	mu              sync.Mutex
	ideas           map[id.IdeaID]projects.Idea
	categories      map[id.CategoryID]projects.IdeaCategory
	projects        map[id.ProjectID]projects.Project
	workItems       map[id.WorkItemID]projects.WorkItem
	sources         map[id.ProjectSourceID]projects.ProjectSource
	memories        []projects.ProjectMemory
	carryOverByIdea map[id.IdeaID][]projects.ResearchCarryOver
	timelines       []projects.TimelineRecord
	audits          []projects.AuditRecord
	failTimeline    string
	onAfterLockFn   func()
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		ideas:           make(map[id.IdeaID]projects.Idea),
		categories:      make(map[id.CategoryID]projects.IdeaCategory),
		projects:        make(map[id.ProjectID]projects.Project),
		workItems:       make(map[id.WorkItemID]projects.WorkItem),
		sources:         make(map[id.ProjectSourceID]projects.ProjectSource),
		carryOverByIdea: make(map[id.IdeaID][]projects.ResearchCarryOver),
	}
}

func (m *memoryStore) InTx(_ context.Context, fn func(projects.Tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	tx := &memoryTx{
		ideas:           make(map[id.IdeaID]projects.Idea, len(m.ideas)),
		categories:      make(map[id.CategoryID]projects.IdeaCategory, len(m.categories)),
		projects:        make(map[id.ProjectID]projects.Project, len(m.projects)),
		workItems:       make(map[id.WorkItemID]projects.WorkItem, len(m.workItems)),
		sources:         make(map[id.ProjectSourceID]projects.ProjectSource, len(m.sources)),
		memories:        append([]projects.ProjectMemory(nil), m.memories...),
		carryOverByIdea: m.carryOverByIdea,
		timelines:       append([]projects.TimelineRecord(nil), m.timelines...),
		audits:          append([]projects.AuditRecord(nil), m.audits...),
		failTimeline:    m.failTimeline,
		onAfterLockFn:   m.onAfterLockFn,
	}
	maps.Copy(tx.ideas, m.ideas)
	maps.Copy(tx.categories, m.categories)
	maps.Copy(tx.projects, m.projects)
	maps.Copy(tx.workItems, m.workItems)
	maps.Copy(tx.sources, m.sources)

	if err := fn(tx); err != nil {
		return err
	}
	m.ideas = tx.ideas
	m.categories = tx.categories
	m.projects = tx.projects
	m.workItems = tx.workItems
	m.sources = tx.sources
	m.memories = tx.memories
	m.timelines = tx.timelines
	m.audits = tx.audits
	return nil
}

func (m *memoryStore) view(fn func(*memoryTx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx := &memoryTx{
		ideas:           m.ideas,
		categories:      m.categories,
		projects:        m.projects,
		workItems:       m.workItems,
		sources:         m.sources,
		memories:        m.memories,
		carryOverByIdea: m.carryOverByIdea,
		timelines:       m.timelines,
		audits:          m.audits,
		failTimeline:    m.failTimeline,
	}
	err := fn(tx)
	m.memories = tx.memories
	m.timelines = tx.timelines
	m.audits = tx.audits
	return err
}

func (m *memoryStore) CreateIdea(ctx context.Context, idea projects.Idea) (projects.Idea, error) {
	var out projects.Idea
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.CreateIdea(ctx, idea); return e })
	return out, err
}

func (m *memoryStore) GetIdea(ctx context.Context, wsID id.WorkspaceID, ideaID id.IdeaID) (projects.Idea, error) {
	var out projects.Idea
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.GetIdea(ctx, wsID, ideaID); return e })
	return out, err
}

func (m *memoryStore) LockIdeaForConversion(ctx context.Context, wsID id.WorkspaceID, ideaID id.IdeaID) (projects.Idea, error) {
	return m.GetIdea(ctx, wsID, ideaID)
}

func (m *memoryStore) UpdateIdea(ctx context.Context, idea projects.Idea) (projects.Idea, error) {
	var out projects.Idea
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.UpdateIdea(ctx, idea); return e })
	return out, err
}

func (m *memoryStore) LinkIdeaToProject(ctx context.Context, wsID id.WorkspaceID, ideaID id.IdeaID, prjID id.ProjectID) (projects.Idea, error) {
	var out projects.Idea
	err := m.view(func(tx *memoryTx) error {
		var e error
		out, e = tx.LinkIdeaToProject(ctx, wsID, ideaID, prjID)
		return e
	})
	return out, err
}

func (m *memoryStore) ListIdeas(ctx context.Context, filter projects.ListIdeasFilter) ([]projects.Idea, int64, error) {
	var items []projects.Idea
	var total int64
	err := m.view(func(tx *memoryTx) error { var e error; items, total, e = tx.ListIdeas(ctx, filter); return e })
	return items, total, err
}

func (m *memoryStore) ListIdeaCategories(ctx context.Context, wsID id.WorkspaceID) ([]projects.IdeaCategory, error) {
	var items []projects.IdeaCategory
	err := m.view(func(tx *memoryTx) error { var e error; items, e = tx.ListIdeaCategories(ctx, wsID); return e })
	return items, err
}

func (m *memoryStore) GetIdeaCategory(ctx context.Context, wsID id.WorkspaceID, catID id.CategoryID) (projects.IdeaCategory, error) {
	var out projects.IdeaCategory
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.GetIdeaCategory(ctx, wsID, catID); return e })
	return out, err
}

func (m *memoryStore) GetIdeaCategoryByName(ctx context.Context, wsID id.WorkspaceID, name string) (projects.IdeaCategory, error) {
	var out projects.IdeaCategory
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.GetIdeaCategoryByName(ctx, wsID, name); return e })
	return out, err
}

func (m *memoryStore) CreateIdeaCategory(ctx context.Context, cat projects.IdeaCategory) (projects.IdeaCategory, error) {
	var out projects.IdeaCategory
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.CreateIdeaCategory(ctx, cat); return e })
	return out, err
}

func (m *memoryStore) UpdateIdeaCategory(ctx context.Context, cat projects.IdeaCategory) (projects.IdeaCategory, error) {
	var out projects.IdeaCategory
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.UpdateIdeaCategory(ctx, cat); return e })
	return out, err
}

func (m *memoryStore) SyncIdeasCategoryName(ctx context.Context, wsID id.WorkspaceID, catID id.CategoryID, name string) error {
	return m.view(func(tx *memoryTx) error { return tx.SyncIdeasCategoryName(ctx, wsID, catID, name) })
}

func (m *memoryStore) ClearIdeasCategory(ctx context.Context, wsID id.WorkspaceID, catID id.CategoryID) error {
	return m.view(func(tx *memoryTx) error { return tx.ClearIdeasCategory(ctx, wsID, catID) })
}

func (m *memoryStore) DeleteIdeaCategory(ctx context.Context, wsID id.WorkspaceID, catID id.CategoryID) (int64, error) {
	var rows int64
	err := m.view(func(tx *memoryTx) error { var e error; rows, e = tx.DeleteIdeaCategory(ctx, wsID, catID); return e })
	return rows, err
}

func (m *memoryStore) CreateProject(ctx context.Context, prj projects.Project) (projects.Project, error) {
	var out projects.Project
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.CreateProject(ctx, prj); return e })
	return out, err
}

func (m *memoryStore) GetProject(ctx context.Context, wsID id.WorkspaceID, prjID id.ProjectID) (projects.Project, error) {
	var out projects.Project
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.GetProject(ctx, wsID, prjID); return e })
	return out, err
}

func (m *memoryStore) UpdateProject(ctx context.Context, prj projects.Project) (projects.Project, error) {
	var out projects.Project
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.UpdateProject(ctx, prj); return e })
	return out, err
}

func (m *memoryStore) ListProjects(ctx context.Context, filter projects.ListProjectsFilter) ([]projects.Project, int64, error) {
	var items []projects.Project
	var total int64
	err := m.view(func(tx *memoryTx) error { var e error; items, total, e = tx.ListProjects(ctx, filter); return e })
	return items, total, err
}

func (m *memoryStore) InsertProjectMemory(ctx context.Context, mem projects.ProjectMemory) (projects.ProjectMemory, error) {
	var out projects.ProjectMemory
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.InsertProjectMemory(ctx, mem); return e })
	return out, err
}

func (m *memoryStore) ListProjectMemories(ctx context.Context, wsID id.WorkspaceID, prjID id.ProjectID) ([]projects.ProjectMemory, error) {
	var out []projects.ProjectMemory
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.ListProjectMemories(ctx, wsID, prjID); return e })
	return out, err
}

func (m *memoryStore) LoadIdeaResearchCarryOvers(ctx context.Context, wsID id.WorkspaceID, ideaID id.IdeaID) ([]projects.ResearchCarryOver, error) {
	var out []projects.ResearchCarryOver
	err := m.view(func(tx *memoryTx) error {
		var e error
		out, e = tx.LoadIdeaResearchCarryOvers(ctx, wsID, ideaID)
		return e
	})
	return out, err
}

func (m *memoryStore) CanParentWorkItem(ctx context.Context, ws id.WorkspaceID, project id.ProjectID, child, parent id.WorkItemID) (bool, error) {
	var ok bool
	err := m.view(func(tx *memoryTx) error {
		var err error
		ok, err = tx.CanParentWorkItem(ctx, ws, project, child, parent)
		return err
	})
	return ok, err
}

func (m *memoryStore) DetachWorkItemChildren(ctx context.Context, ws id.WorkspaceID, project id.ProjectID, parent id.WorkItemID) error {
	return m.view(func(tx *memoryTx) error { return tx.DetachWorkItemChildren(ctx, ws, project, parent) })
}

func (t *memoryTx) CanParentWorkItem(_ context.Context, ws id.WorkspaceID, project id.ProjectID, child, parent id.WorkItemID) (bool, error) {
	for !parent.IsZero() {
		row, ok := t.workItems[parent]
		if !ok || row.WorkspaceID != ws || row.ProjectID != project || row.PersonalOnly || child == parent {
			return false, nil
		}
		parent = row.ParentID
	}
	return true, nil
}

func (t *memoryTx) DetachWorkItemChildren(_ context.Context, ws id.WorkspaceID, project id.ProjectID, parent id.WorkItemID) error {
	for key, row := range t.workItems {
		if row.WorkspaceID == ws && row.ProjectID == project && row.ParentID == parent {
			row.ParentID = ""
			t.workItems[key] = row
		}
	}
	return nil
}

func (m *memoryStore) CreateWorkItem(ctx context.Context, item projects.WorkItem) (projects.WorkItem, error) {
	var out projects.WorkItem
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.CreateWorkItem(ctx, item); return e })
	return out, err
}

func (m *memoryStore) GetWorkItem(ctx context.Context, wsID id.WorkspaceID, itemID id.WorkItemID) (projects.WorkItem, error) {
	var out projects.WorkItem
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.GetWorkItem(ctx, wsID, itemID); return e })
	return out, err
}

func (m *memoryStore) UpdateWorkItem(ctx context.Context, item projects.WorkItem) (projects.WorkItem, error) {
	var out projects.WorkItem
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.UpdateWorkItem(ctx, item); return e })
	return out, err
}

func (m *memoryStore) DeleteWorkItem(ctx context.Context, wsID id.WorkspaceID, itemID id.WorkItemID) (int64, error) {
	var rows int64
	err := m.view(func(tx *memoryTx) error { var e error; rows, e = tx.DeleteWorkItem(ctx, wsID, itemID); return e })
	return rows, err
}

func (m *memoryStore) ListWorkItems(ctx context.Context, filter projects.ListWorkItemsFilter) ([]projects.WorkItem, int64, error) {
	var items []projects.WorkItem
	var total int64
	err := m.view(func(tx *memoryTx) error { var e error; items, total, e = tx.ListWorkItems(ctx, filter); return e })
	return items, total, err
}

func (m *memoryStore) UpsertProjectSource(ctx context.Context, src projects.ProjectSource) (projects.ProjectSource, error) {
	var out projects.ProjectSource
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.UpsertProjectSource(ctx, src); return e })
	return out, err
}

func (m *memoryStore) ListProjectSources(ctx context.Context, wsID id.WorkspaceID, prjID id.ProjectID) ([]projects.ProjectSource, error) {
	var out []projects.ProjectSource
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.ListProjectSources(ctx, wsID, prjID); return e })
	return out, err
}

func (m *memoryStore) ListWorkspaceProjectSources(ctx context.Context, wsID id.WorkspaceID) ([]projects.ProjectSource, error) {
	var out []projects.ProjectSource
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.ListWorkspaceProjectSources(ctx, wsID); return e })
	return out, err
}

func (m *memoryStore) RecordTimeline(ctx context.Context, rec projects.TimelineRecord) error {
	return m.view(func(tx *memoryTx) error { return tx.RecordTimeline(ctx, rec) })
}

func (m *memoryStore) RecordAudit(ctx context.Context, rec projects.AuditRecord) error {
	return m.view(func(tx *memoryTx) error { return tx.RecordAudit(ctx, rec) })
}

type memoryTx struct {
	projects.DocumentQueries
	projects.PlanQueries
	projects.EnvironmentQueries
	ideas           map[id.IdeaID]projects.Idea
	categories      map[id.CategoryID]projects.IdeaCategory
	projects        map[id.ProjectID]projects.Project
	workItems       map[id.WorkItemID]projects.WorkItem
	sources         map[id.ProjectSourceID]projects.ProjectSource
	memories        []projects.ProjectMemory
	carryOverByIdea map[id.IdeaID][]projects.ResearchCarryOver
	timelines       []projects.TimelineRecord
	audits          []projects.AuditRecord
	failTimeline    string
	onAfterLockFn   func()
}

func (t *memoryTx) CreateIdea(_ context.Context, idea projects.Idea) (projects.Idea, error) {
	t.ideas[idea.ID] = idea
	return idea, nil
}

func (t *memoryTx) GetIdea(_ context.Context, wsID id.WorkspaceID, ideaID id.IdeaID) (projects.Idea, error) {
	idea, ok := t.ideas[ideaID]
	if !ok || idea.WorkspaceID != wsID {
		return projects.Idea{}, projects.ErrNotFound
	}
	return idea, nil
}

func (t *memoryTx) LockIdeaForConversion(ctx context.Context, wsID id.WorkspaceID, ideaID id.IdeaID) (projects.Idea, error) {
	idea, err := t.GetIdea(ctx, wsID, ideaID)
	if err != nil {
		return projects.Idea{}, err
	}
	if t.onAfterLockFn != nil {
		t.onAfterLockFn()
	}
	return idea, nil
}

func (t *memoryTx) UpdateIdea(_ context.Context, idea projects.Idea) (projects.Idea, error) {
	existing, ok := t.ideas[idea.ID]
	if !ok || existing.WorkspaceID != idea.WorkspaceID {
		return projects.Idea{}, projects.ErrNotFound
	}
	t.ideas[idea.ID] = idea
	return idea, nil
}

func (t *memoryTx) LinkIdeaToProject(_ context.Context, wsID id.WorkspaceID, ideaID id.IdeaID, prjID id.ProjectID) (projects.Idea, error) {
	idea, ok := t.ideas[ideaID]
	if !ok || idea.WorkspaceID != wsID {
		return projects.Idea{}, projects.ErrNotFound
	}
	idea.ProjectID = prjID
	idea.Status = projects.IdeaStatusConverted
	t.ideas[idea.ID] = idea
	return idea, nil
}

func (t *memoryTx) ListIdeas(_ context.Context, filter projects.ListIdeasFilter) ([]projects.Idea, int64, error) {
	var out []projects.Idea
	for _, idea := range t.ideas {
		if idea.WorkspaceID != filter.WorkspaceID {
			continue
		}
		if filter.Status != nil && idea.Status != *filter.Status {
			continue
		}
		if filter.Query != nil && !strings.Contains(strings.ToLower(idea.Title), strings.ToLower(*filter.Query)) {
			continue
		}
		out = append(out, idea)
	}
	return out, int64(len(out)), nil
}

func (t *memoryTx) ListIdeaCategories(_ context.Context, wsID id.WorkspaceID) ([]projects.IdeaCategory, error) {
	var out []projects.IdeaCategory
	for _, cat := range t.categories {
		if cat.WorkspaceID != wsID {
			continue
		}
		var count int64
		for _, idea := range t.ideas {
			if idea.WorkspaceID == wsID && idea.CategoryID == cat.ID {
				count++
			}
		}
		cat.IdeaCount = count
		out = append(out, cat)
	}
	return out, nil
}

func (t *memoryTx) GetIdeaCategory(_ context.Context, wsID id.WorkspaceID, catID id.CategoryID) (projects.IdeaCategory, error) {
	cat, ok := t.categories[catID]
	if !ok || cat.WorkspaceID != wsID {
		return projects.IdeaCategory{}, projects.ErrNotFound
	}
	return cat, nil
}

func (t *memoryTx) GetIdeaCategoryByName(_ context.Context, wsID id.WorkspaceID, name string) (projects.IdeaCategory, error) {
	for _, cat := range t.categories {
		if cat.WorkspaceID == wsID && strings.EqualFold(cat.Name, name) {
			return cat, nil
		}
	}
	return projects.IdeaCategory{}, projects.ErrNotFound
}

func (t *memoryTx) CreateIdeaCategory(_ context.Context, cat projects.IdeaCategory) (projects.IdeaCategory, error) {
	for _, existing := range t.categories {
		if existing.WorkspaceID == cat.WorkspaceID && strings.EqualFold(existing.Name, cat.Name) {
			return projects.IdeaCategory{}, projects.ErrCategoryConflict
		}
	}
	t.categories[cat.ID] = cat
	return cat, nil
}

func (t *memoryTx) UpdateIdeaCategory(_ context.Context, cat projects.IdeaCategory) (projects.IdeaCategory, error) {
	existing, ok := t.categories[cat.ID]
	if !ok || existing.WorkspaceID != cat.WorkspaceID {
		return projects.IdeaCategory{}, projects.ErrNotFound
	}
	for _, other := range t.categories {
		if other.ID != cat.ID && other.WorkspaceID == cat.WorkspaceID && strings.EqualFold(other.Name, cat.Name) {
			return projects.IdeaCategory{}, projects.ErrCategoryConflict
		}
	}
	t.categories[cat.ID] = cat
	return cat, nil
}

func (t *memoryTx) SyncIdeasCategoryName(_ context.Context, wsID id.WorkspaceID, catID id.CategoryID, name string) error {
	for ideaID, idea := range t.ideas {
		if idea.WorkspaceID == wsID && idea.CategoryID == catID {
			idea.Category = name
			t.ideas[ideaID] = idea
		}
	}
	return nil
}

func (t *memoryTx) ClearIdeasCategory(_ context.Context, wsID id.WorkspaceID, catID id.CategoryID) error {
	for ideaID, idea := range t.ideas {
		if idea.WorkspaceID == wsID && idea.CategoryID == catID {
			idea.CategoryID = ""
			idea.Category = ""
			t.ideas[ideaID] = idea
		}
	}
	return nil
}

func (t *memoryTx) DeleteIdeaCategory(_ context.Context, wsID id.WorkspaceID, catID id.CategoryID) (int64, error) {
	cat, ok := t.categories[catID]
	if !ok || cat.WorkspaceID != wsID {
		return 0, nil
	}
	delete(t.categories, catID)
	return 1, nil
}

func (t *memoryTx) CreateProject(_ context.Context, prj projects.Project) (projects.Project, error) {
	for _, existing := range t.projects {
		if existing.WorkspaceID == prj.WorkspaceID && existing.Slug == prj.Slug {
			return projects.Project{}, projects.ErrSlugConflict
		}
	}
	t.projects[prj.ID] = prj
	return prj, nil
}

func (t *memoryTx) GetProject(_ context.Context, wsID id.WorkspaceID, prjID id.ProjectID) (projects.Project, error) {
	prj, ok := t.projects[prjID]
	if !ok || prj.WorkspaceID != wsID {
		return projects.Project{}, projects.ErrNotFound
	}
	return prj, nil
}

func (t *memoryTx) UpdateProject(_ context.Context, prj projects.Project) (projects.Project, error) {
	existing, ok := t.projects[prj.ID]
	if !ok || existing.WorkspaceID != prj.WorkspaceID {
		return projects.Project{}, projects.ErrNotFound
	}
	for _, other := range t.projects {
		if other.ID != prj.ID && other.WorkspaceID == prj.WorkspaceID && other.Slug == prj.Slug {
			return projects.Project{}, projects.ErrSlugConflict
		}
	}
	t.projects[prj.ID] = prj
	return prj, nil
}

func (t *memoryTx) ListProjects(_ context.Context, filter projects.ListProjectsFilter) ([]projects.Project, int64, error) {
	var out []projects.Project
	for _, prj := range t.projects {
		if prj.WorkspaceID != filter.WorkspaceID {
			continue
		}
		if filter.Stage != nil && prj.Stage != *filter.Stage {
			continue
		}
		out = append(out, prj)
	}
	return out, int64(len(out)), nil
}

func (t *memoryTx) InsertProjectMemory(_ context.Context, mem projects.ProjectMemory) (projects.ProjectMemory, error) {
	t.memories = append(t.memories, mem)
	return mem, nil
}

func (t *memoryTx) ListProjectMemories(_ context.Context, wsID id.WorkspaceID, prjID id.ProjectID) ([]projects.ProjectMemory, error) {
	var out []projects.ProjectMemory
	for _, mem := range t.memories {
		if mem.WorkspaceID == wsID && mem.ProjectID == prjID {
			out = append(out, mem)
		}
	}
	return out, nil
}

func (t *memoryTx) LoadIdeaResearchCarryOvers(_ context.Context, _ id.WorkspaceID, ideaID id.IdeaID) ([]projects.ResearchCarryOver, error) {
	return append([]projects.ResearchCarryOver(nil), t.carryOverByIdea[ideaID]...), nil
}

func (t *memoryTx) CreateWorkItem(_ context.Context, item projects.WorkItem) (projects.WorkItem, error) {
	t.workItems[item.ID] = item
	return item, nil
}

func (t *memoryTx) GetWorkItem(_ context.Context, wsID id.WorkspaceID, itemID id.WorkItemID) (projects.WorkItem, error) {
	item, ok := t.workItems[itemID]
	if !ok || item.WorkspaceID != wsID {
		return projects.WorkItem{}, projects.ErrNotFound
	}
	return item, nil
}

func (t *memoryTx) UpdateWorkItem(_ context.Context, item projects.WorkItem) (projects.WorkItem, error) {
	existing, ok := t.workItems[item.ID]
	if !ok || existing.WorkspaceID != item.WorkspaceID {
		return projects.WorkItem{}, projects.ErrNotFound
	}
	t.workItems[item.ID] = item
	return item, nil
}

func (t *memoryTx) DeleteWorkItem(ctx context.Context, wsID id.WorkspaceID, itemID id.WorkItemID) (int64, error) {
	item, ok := t.workItems[itemID]
	if !ok || item.WorkspaceID != wsID {
		return 0, nil
	}
	if err := t.DetachWorkItemChildren(ctx, wsID, item.ProjectID, itemID); err != nil {
		return 0, err
	}
	delete(t.workItems, itemID)
	return 1, nil
}

func (t *memoryTx) ListWorkItems(_ context.Context, filter projects.ListWorkItemsFilter) ([]projects.WorkItem, int64, error) {
	var out []projects.WorkItem
	for _, item := range t.workItems {
		if item.WorkspaceID != filter.WorkspaceID {
			continue
		}
		if item.PersonalOnly && item.CreatedBy != filter.ActorID {
			continue
		}
		if filter.ProjectID != nil && item.ProjectID != *filter.ProjectID {
			continue
		}
		if filter.Status != nil && item.Status != *filter.Status {
			continue
		}
		out = append(out, item)
	}
	return out, int64(len(out)), nil
}

func (t *memoryTx) UpsertProjectSource(_ context.Context, src projects.ProjectSource) (projects.ProjectSource, error) {
	for existingID, existing := range t.sources {
		if existing.WorkspaceID == src.WorkspaceID && existing.ProjectID == src.ProjectID && existing.Kind == src.Kind && existing.NormalizedLocator == src.NormalizedLocator {
			src.ID = existingID
			t.sources[existingID] = src
			return src, nil
		}
	}
	t.sources[src.ID] = src
	return src, nil
}

func (t *memoryTx) ListProjectSources(_ context.Context, wsID id.WorkspaceID, prjID id.ProjectID) ([]projects.ProjectSource, error) {
	var out []projects.ProjectSource
	for _, src := range t.sources {
		if src.WorkspaceID == wsID && src.ProjectID == prjID {
			out = append(out, src)
		}
	}
	return out, nil
}

func (t *memoryTx) ListWorkspaceProjectSources(_ context.Context, wsID id.WorkspaceID) ([]projects.ProjectSource, error) {
	var out []projects.ProjectSource
	for _, src := range t.sources {
		if src.WorkspaceID == wsID {
			out = append(out, src)
		}
	}
	return out, nil
}

func (t *memoryTx) RecordTimeline(_ context.Context, rec projects.TimelineRecord) error {
	if t.failTimeline != "" && rec.EventType == t.failTimeline {
		return errors.New("simulated timeline write failure")
	}
	t.timelines = append(t.timelines, rec)
	return nil
}

func (t *memoryTx) RecordAudit(_ context.Context, rec projects.AuditRecord) error {
	t.audits = append(t.audits, rec)
	return nil
}

func TestConvertIdeaIdempotencyAccessRecheckAndRollback(t *testing.T) {
	t.Parallel()

	wsA := id.NewWorkspace()
	wsB := id.NewWorkspace()
	userA := id.NewUser()
	userB := id.NewUser()

	acc := newFakeAccess()
	acc.Allow(wsA, userA)
	acc.Allow(wsB, userB)

	store := newMemoryStore()
	svc, err := projects.New(store, acc, clock.Fixed{Current: time.Date(2026, 12, 29, 21, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("projects.New: %v", err)
	}

	ctx := t.Context()
	idea, err := svc.CreateIdea(ctx, projects.CreateIdeaInput{
		ActorID:     userA,
		WorkspaceID: wsA,
		Title:       "SoloMast Cloud Runner",
		Summary:     "Build a self-hosted workbench",
		Tags:        []string{"go", "Go", "infra"},
	})
	if err != nil {
		t.Fatalf("CreateIdea: %v", err)
	}
	if len(idea.Tags) != 2 {
		t.Fatalf("expected case-insensitive tag deduplication, got %v", idea.Tags)
	}

	// Cross-workspace user cannot read or convert workspace A's idea.
	if _, err := svc.GetIdea(ctx, userB, wsA, idea.ID); err == nil {
		t.Fatalf("expected cross-workspace GetIdea to fail")
	}
	if _, err := svc.ConvertIdea(ctx, projects.ConvertIdeaInput{ActorID: userB, WorkspaceID: wsA, IdeaID: idea.ID}); err == nil {
		t.Fatalf("expected cross-workspace ConvertIdea to fail")
	}

	// Simulated timeline failure rolls back conversion completely.
	store.failTimeline = "idea.converted"
	if _, err := svc.ConvertIdea(ctx, projects.ConvertIdeaInput{ActorID: userA, WorkspaceID: wsA, IdeaID: idea.ID}); err == nil {
		t.Fatalf("expected ConvertIdea to fail when timeline write fails")
	}
	if len(store.projects) != 0 {
		t.Fatalf("expected 0 projects after rollback, got %d", len(store.projects))
	}
	store.failTimeline = ""

	// Attach a simulated prior research report so conversion verifies carry-over semantics.
	store.carryOverByIdea[idea.ID] = []projects.ResearchCarryOver{
		{
			ReportID:     id.NewReport().String(),
			Topic:        "Competitor Matrix",
			Summary:      "3 comparable self-hosted tools evaluated",
			MarkdownBody: "# Competitor Matrix\n\n- Tool A\n- Tool B",
			StopReason:   "completed",
			SourceCount:  2,
		},
	}

	// First conversion succeeds with Created=true.
	conv1, err := svc.ConvertIdea(ctx, projects.ConvertIdeaInput{
		ActorID:     userA,
		WorkspaceID: wsA,
		IdeaID:      idea.ID,
	})
	if err != nil {
		t.Fatalf("ConvertIdea #1: %v", err)
	}
	if !conv1.Created || conv1.ProjectID.IsZero() || conv1.Project.SourceIdeaID != idea.ID {
		t.Fatalf("unexpected ConvertIdea #1 result: %+v", conv1)
	}

	// Verify idea origin is recorded as confirmed memory and research report as unconfirmed reference.
	memories, err := svc.ListProjectMemories(ctx, userA, wsA, conv1.ProjectID)
	if err != nil {
		t.Fatalf("ListProjectMemories: %v", err)
	}
	if len(memories) != 2 {
		t.Fatalf("expected 2 project memories (origin + research), got %d", len(memories))
	}
	var sawOrigin, sawResearch bool
	for _, mem := range memories {
		switch mem.Kind {
		case projects.MemoryKindIdeaOrigin:
			if !mem.Confirmed {
				t.Fatalf("idea_origin memory must be confirmed")
			}
			sawOrigin = true
		case projects.MemoryKindResearchReport:
			if mem.Confirmed {
				t.Fatalf("carried-over research_report memory must be unconfirmed by default")
			}
			sawResearch = true
		case projects.MemoryKindDecision, projects.MemoryKindHandoff, projects.MemoryKindNote:
			t.Fatalf("unexpected memory kind %q", mem.Kind)
		}
	}
	if !sawOrigin || !sawResearch {
		t.Fatalf("expected both idea_origin and research_report memories, got %+v", memories)
	}

	// Second conversion is idempotent and returns Created=false with the same ProjectID.
	conv2, err := svc.ConvertIdea(ctx, projects.ConvertIdeaInput{
		ActorID:     userA,
		WorkspaceID: wsA,
		IdeaID:      idea.ID,
	})
	if err != nil {
		t.Fatalf("ConvertIdea #2: %v", err)
	}
	if conv2.Created || conv2.ProjectID != conv1.ProjectID {
		t.Fatalf("unexpected ConvertIdea #2 result: %+v, want project %s created=false", conv2, conv1.ProjectID)
	}

	// Revoking userA AFTER acquiring the lock must reject the retry without revealing ProjectID.
	store.onAfterLockFn = func() {
		acc.Revoke(wsA, userA)
	}
	convRevoked, err := svc.ConvertIdea(ctx, projects.ConvertIdeaInput{
		ActorID:     userA,
		WorkspaceID: wsA,
		IdeaID:      idea.ID,
	})
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindForbidden {
		t.Fatalf("revoked member ConvertIdea err = %v, want 403 Forbidden", err)
	}
	if !convRevoked.ProjectID.IsZero() {
		t.Fatalf("revoked member retry leaked ProjectID %q", convRevoked.ProjectID)
	}
}

func TestManualProjectCreateSlugHandlingAndStageTransition(t *testing.T) {
	t.Parallel()

	ws := id.NewWorkspace()
	user := id.NewUser()
	acc := newFakeAccess()
	acc.Allow(ws, user)
	store := newMemoryStore()

	svc, err := projects.New(store, acc, clock.Fixed{Current: time.Date(2026, 12, 29, 21, 30, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("projects.New: %v", err)
	}
	ctx := t.Context()

	// Non-ASCII project name receives a valid generated fallback slug.
	p1, err := svc.CreateProject(ctx, projects.CreateProjectInput{
		ActorID:     user,
		WorkspaceID: ws,
		Name:        "自托管工作台",
	})
	if err != nil {
		t.Fatalf("CreateProject non-ASCII: %v", err)
	}
	if !strings.HasPrefix(p1.Slug, "project-") {
		t.Fatalf("expected fallback project- slug, got %q", p1.Slug)
	}

	// Explicit duplicate slug returns 409 PROJECT_SLUG_CONFLICT.
	if _, err := svc.CreateProject(ctx, projects.CreateProjectInput{
		ActorID:     user,
		WorkspaceID: ws,
		Name:        "Alpha",
		Slug:        "alpha",
	}); err != nil {
		t.Fatalf("CreateProject alpha: %v", err)
	}
	_, err = svc.CreateProject(ctx, projects.CreateProjectInput{
		ActorID:     user,
		WorkspaceID: ws,
		Name:        "Alpha 2",
		Slug:        "alpha",
	})
	if ae, ok := apperr.As(err); !ok || ae.Code != "PROJECT_SLUG_CONFLICT" {
		t.Fatalf("duplicate slug err = %v, want 409 PROJECT_SLUG_CONFLICT", err)
	}

	// Auto-generated slug collision disambiguates automatically instead of failing.
	pAuto, err := svc.CreateProject(ctx, projects.CreateProjectInput{
		ActorID:     user,
		WorkspaceID: ws,
		Name:        "Alpha",
	})
	if err != nil {
		t.Fatalf("CreateProject auto-disambiguated slug: %v", err)
	}
	if pAuto.Slug == "alpha" || !strings.HasPrefix(pAuto.Slug, "alpha-") {
		t.Fatalf("expected disambiguated alpha-* slug, got %q", pAuto.Slug)
	}

	// Stage transition records a project.stage_changed timeline event.
	nextStage := projects.StageBuilding
	updated, err := svc.UpdateProject(ctx, projects.UpdateProjectInput{
		ActorID:     user,
		WorkspaceID: ws,
		ProjectID:   p1.ID,
		Stage:       &nextStage,
	})
	if err != nil {
		t.Fatalf("UpdateProject stage: %v", err)
	}
	if updated.Stage != projects.StageBuilding {
		t.Fatalf("got stage %q, want building", updated.Stage)
	}
	lastEvent := store.timelines[len(store.timelines)-1]
	if lastEvent.EventType != "project.stage_changed" {
		t.Fatalf("last timeline event = %q, want project.stage_changed", lastEvent.EventType)
	}
}
