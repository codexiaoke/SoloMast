-- Projects domain SQL queries covering workspace-scoped ideas, categories,
-- projects, project memories, work items, and project source bindings.
-- Every read and write explicitly scopes by workspace_id = $1 to enforce tenant isolation.

-- name: CreateIdea :one
INSERT INTO projects.ideas (
    id,
    workspace_id,
    title,
    summary,
    category_id,
    category,
    tags,
    status,
    starred,
    pinned,
    created_by
) VALUES ($2, $1, $3, $4, $5, $6, $7, 'active', $8, $9, $10)
RETURNING id, workspace_id, title, summary, category, tags, status, starred, pinned, project_id, created_by, created_at, updated_at, category_id;

-- name: GetIdea :one
SELECT id, workspace_id, title, summary, category, tags, status, starred, pinned, project_id, created_by, created_at, updated_at, category_id
FROM projects.ideas
WHERE workspace_id = $1 AND id = $2;

-- name: LockIdeaForConversion :one
SELECT id, workspace_id, title, summary, category, tags, status, starred, pinned, project_id, created_by, created_at, updated_at, category_id
FROM projects.ideas
WHERE workspace_id = $1 AND id = $2
FOR UPDATE;

-- name: UpdateIdea :one
UPDATE projects.ideas
SET
    title = $3,
    summary = $4,
    category_id = $5,
    category = $6,
    tags = $7,
    status = $8,
    starred = $9,
    pinned = $10,
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, title, summary, category, tags, status, starred, pinned, project_id, created_by, created_at, updated_at, category_id;

-- name: LinkIdeaToProject :one
UPDATE projects.ideas
SET
    project_id = $3,
    status = 'converted',
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, title, summary, category, tags, status, starred, pinned, project_id, created_by, created_at, updated_at, category_id;

-- name: ListIdeas :many
SELECT id, workspace_id, title, summary, category, tags, status, starred, pinned, project_id, created_by, created_at, updated_at, category_id
FROM projects.ideas
WHERE workspace_id = $1
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
  AND (sqlc.narg('tag')::text IS NULL OR sqlc.narg('tag')::text = ANY(tags))
  AND (sqlc.narg('starred')::boolean IS NULL OR starred = sqlc.narg('starred')::boolean)
  AND (sqlc.narg('pinned')::boolean IS NULL OR pinned = sqlc.narg('pinned')::boolean)
  AND (
      sqlc.narg('query')::text IS NULL
      OR strpos(LOWER(title), LOWER(sqlc.narg('query')::text)) > 0
      OR strpos(LOWER(summary), LOWER(sqlc.narg('query')::text)) > 0
  )
ORDER BY pinned DESC, updated_at DESC, id DESC
LIMIT sqlc.arg('limit_rows')::int
OFFSET sqlc.arg('offset_rows')::int;

-- name: CountIdeas :one
SELECT COUNT(*)::bigint
FROM projects.ideas
WHERE workspace_id = $1
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
  AND (sqlc.narg('tag')::text IS NULL OR sqlc.narg('tag')::text = ANY(tags))
  AND (sqlc.narg('starred')::boolean IS NULL OR starred = sqlc.narg('starred')::boolean)
  AND (sqlc.narg('pinned')::boolean IS NULL OR pinned = sqlc.narg('pinned')::boolean)
  AND (
      sqlc.narg('query')::text IS NULL
      OR strpos(LOWER(title), LOWER(sqlc.narg('query')::text)) > 0
      OR strpos(LOWER(summary), LOWER(sqlc.narg('query')::text)) > 0
  );

-- name: CreateProject :one
INSERT INTO projects.projects (
    id,
    workspace_id,
    name,
    slug,
    summary,
    stage,
    visibility,
    repo_url,
    metadata,
    source_idea_id,
    created_by
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, workspace_id, name, slug, summary, stage, visibility, repo_url, metadata, source_idea_id, created_by, created_at, updated_at;

-- name: GetProject :one
SELECT id, workspace_id, name, slug, summary, stage, visibility, repo_url, metadata, source_idea_id, created_by, created_at, updated_at
FROM projects.projects
WHERE workspace_id = $1 AND id = $2;

-- name: GetProjectBySourceIdea :one
SELECT id, workspace_id, name, slug, summary, stage, visibility, repo_url, metadata, source_idea_id, created_by, created_at, updated_at
FROM projects.projects
WHERE workspace_id = $1 AND source_idea_id = $2;

-- name: UpdateProject :one
UPDATE projects.projects
SET
    name = $3,
    slug = $4,
    summary = $5,
    stage = $6,
    visibility = $7,
    repo_url = $8,
    metadata = $9,
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, name, slug, summary, stage, visibility, repo_url, metadata, source_idea_id, created_by, created_at, updated_at;

-- name: ListProjects :many
SELECT id, workspace_id, name, slug, summary, stage, visibility, repo_url, metadata, source_idea_id, created_by, created_at, updated_at
FROM projects.projects
WHERE workspace_id = $1
  AND (sqlc.narg('stage')::text IS NULL OR stage = sqlc.narg('stage')::text)
  AND (
      sqlc.narg('query')::text IS NULL
      OR strpos(LOWER(name), LOWER(sqlc.narg('query')::text)) > 0
      OR strpos(LOWER(slug), LOWER(sqlc.narg('query')::text)) > 0
      OR strpos(LOWER(summary), LOWER(sqlc.narg('query')::text)) > 0
  )
ORDER BY updated_at DESC, id DESC
LIMIT sqlc.arg('limit_rows')::int
OFFSET sqlc.arg('offset_rows')::int;

-- name: CountProjects :one
SELECT COUNT(*)::bigint
FROM projects.projects
WHERE workspace_id = $1
  AND (sqlc.narg('stage')::text IS NULL OR stage = sqlc.narg('stage')::text)
  AND (
      sqlc.narg('query')::text IS NULL
      OR strpos(LOWER(name), LOWER(sqlc.narg('query')::text)) > 0
      OR strpos(LOWER(slug), LOWER(sqlc.narg('query')::text)) > 0
      OR strpos(LOWER(summary), LOWER(sqlc.narg('query')::text)) > 0
  );

-- Project memory queries (strictly scoped by workspace_id = $1).

-- name: InsertProjectMemory :one
INSERT INTO projects.project_memories (
    id,
    workspace_id,
    project_id,
    kind,
    title,
    content,
    source_type,
    source_id,
    confirmed,
    metadata,
    created_by
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (workspace_id, project_id, source_type, source_id) WHERE source_id <> ''
DO UPDATE SET updated_at = NOW()
RETURNING id, workspace_id, project_id, kind, title, content, source_type, source_id, confirmed, metadata, created_by, created_at, updated_at;

-- name: ListProjectMemories :many
SELECT id, workspace_id, project_id, kind, title, content, source_type, source_id, confirmed, metadata, created_by, created_at, updated_at
FROM projects.project_memories
WHERE workspace_id = $1 AND project_id = $2
ORDER BY created_at ASC, id ASC;

-- Idea category queries (strictly scoped by workspace_id = $1).

-- name: ListIdeaCategories :many
SELECT
    c.id,
    c.workspace_id,
    c.name,
    c.sort_order,
    COUNT(i.id)::bigint AS idea_count,
    c.created_by,
    c.created_at,
    c.updated_at
FROM projects.idea_categories c
LEFT JOIN projects.ideas i
    ON i.workspace_id = c.workspace_id
   AND i.category_id = c.id
WHERE c.workspace_id = $1
GROUP BY c.id
ORDER BY c.sort_order ASC, c.created_at ASC, c.id ASC;

-- name: GetIdeaCategory :one
SELECT
    c.id,
    c.workspace_id,
    c.name,
    c.sort_order,
    COUNT(i.id)::bigint AS idea_count,
    c.created_by,
    c.created_at,
    c.updated_at
FROM projects.idea_categories c
LEFT JOIN projects.ideas i
    ON i.workspace_id = c.workspace_id
   AND i.category_id = c.id
WHERE c.workspace_id = $1 AND c.id = $2
GROUP BY c.id;

-- name: GetIdeaCategoryByName :one
SELECT id, workspace_id, name, sort_order, created_by, created_at, updated_at
FROM projects.idea_categories
WHERE workspace_id = $1 AND LOWER(name) = LOWER($2);

-- name: CreateIdeaCategory :one
INSERT INTO projects.idea_categories (
    id,
    workspace_id,
    name,
    sort_order,
    created_by
) VALUES ($2, $1, $3, $4, $5)
RETURNING id, workspace_id, name, sort_order, created_by, created_at, updated_at;

-- name: UpdateIdeaCategory :one
UPDATE projects.idea_categories
SET
    name = $3,
    sort_order = $4,
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, name, sort_order, created_by, created_at, updated_at;

-- name: SyncIdeasCategoryName :exec
UPDATE projects.ideas
SET category = $3
WHERE workspace_id = $1 AND category_id = $2;

-- name: ClearIdeasCategory :exec
UPDATE projects.ideas
SET category = '', category_id = NULL
WHERE workspace_id = $1 AND category_id = $2;

-- name: DeleteIdeaCategory :execrows
DELETE FROM projects.idea_categories
WHERE workspace_id = $1 AND id = $2;

-- Work items queries (strictly scoped by workspace_id = $1; personal_only items restricted to creator).

-- name: CreateWorkItem :one
INSERT INTO projects.work_items (
    id,
    workspace_id,
    project_id,
    title,
    description,
    status,
    priority,
    assignee_id,
    due_date,
    planned_date,
    personal_only,
    tags,
    created_by,
    completed_at
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING id, workspace_id, project_id, title, description, status, priority, assignee_id, due_date, planned_date, personal_only, tags, created_by, completed_at, created_at, updated_at;

-- name: GetWorkItem :one
SELECT id, workspace_id, project_id, title, description, status, priority, assignee_id, due_date, planned_date, personal_only, tags, created_by, completed_at, created_at, updated_at
FROM projects.work_items
WHERE workspace_id = $1 AND id = $2;

-- name: UpdateWorkItem :one
UPDATE projects.work_items
SET
    project_id = $3,
    title = $4,
    description = $5,
    status = $6,
    priority = $7,
    assignee_id = $8,
    due_date = $9,
    planned_date = $10,
    personal_only = $11,
    tags = $12,
    completed_at = $13,
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, project_id, title, description, status, priority, assignee_id, due_date, planned_date, personal_only, tags, created_by, completed_at, created_at, updated_at;

-- name: DeleteWorkItem :execrows
DELETE FROM projects.work_items
WHERE workspace_id = $1 AND id = $2;

-- name: ListWorkItems :many
SELECT id, workspace_id, project_id, title, description, status, priority, assignee_id, due_date, planned_date, personal_only, tags, created_by, completed_at, created_at, updated_at
FROM projects.work_items
WHERE workspace_id = $1
  AND (NOT personal_only OR created_by = sqlc.arg('actor_id')::text)
  AND (sqlc.narg('project_id')::text IS NULL OR project_id = sqlc.narg('project_id')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('priority')::text IS NULL OR priority = sqlc.narg('priority')::text)
  AND (
      sqlc.narg('scope')::text IS NULL
      OR sqlc.narg('scope')::text = 'all'
      OR (sqlc.narg('scope')::text = 'inbox' AND status = 'inbox' AND created_by = sqlc.arg('actor_id')::text)
      OR (sqlc.narg('scope')::text = 'my' AND (assignee_id = sqlc.arg('actor_id')::text OR created_by = sqlc.arg('actor_id')::text))
  )
  AND (
      sqlc.narg('query')::text IS NULL
      OR strpos(LOWER(title), LOWER(sqlc.narg('query')::text)) > 0
      OR strpos(LOWER(description), LOWER(sqlc.narg('query')::text)) > 0
  )
ORDER BY
    CASE status WHEN 'done' THEN 1 WHEN 'canceled' THEN 2 ELSE 0 END ASC,
    CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END ASC,
    COALESCE(planned_date, due_date) ASC NULLS LAST,
    updated_at DESC,
    id DESC
LIMIT sqlc.arg('limit_rows')::int
OFFSET sqlc.arg('offset_rows')::int;

-- name: CountWorkItems :one
SELECT COUNT(*)::bigint
FROM projects.work_items
WHERE workspace_id = $1
  AND (NOT personal_only OR created_by = sqlc.arg('actor_id')::text)
  AND (sqlc.narg('project_id')::text IS NULL OR project_id = sqlc.narg('project_id')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('priority')::text IS NULL OR priority = sqlc.narg('priority')::text)
  AND (
      sqlc.narg('scope')::text IS NULL
      OR sqlc.narg('scope')::text = 'all'
      OR (sqlc.narg('scope')::text = 'inbox' AND status = 'inbox' AND created_by = sqlc.arg('actor_id')::text)
      OR (sqlc.narg('scope')::text = 'my' AND (assignee_id = sqlc.arg('actor_id')::text OR created_by = sqlc.arg('actor_id')::text))
  )
  AND (
      sqlc.narg('query')::text IS NULL
      OR strpos(LOWER(title), LOWER(sqlc.narg('query')::text)) > 0
      OR strpos(LOWER(description), LOWER(sqlc.narg('query')::text)) > 0
  );

-- Project sources queries (strictly scoped by workspace_id = $1).

-- name: UpsertProjectSource :one
INSERT INTO projects.project_sources (
    id,
    workspace_id,
    project_id,
    kind,
    label,
    locator,
    normalized_locator,
    branch,
    device_label,
    sync_state,
    created_by
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (workspace_id, project_id, kind, normalized_locator)
DO UPDATE SET
    label = CASE WHEN EXCLUDED.label <> '' THEN EXCLUDED.label ELSE project_sources.label END,
    branch = CASE WHEN EXCLUDED.branch <> '' THEN EXCLUDED.branch ELSE project_sources.branch END,
    device_label = CASE WHEN EXCLUDED.device_label <> '' THEN EXCLUDED.device_label ELSE project_sources.device_label END,
    updated_at = NOW()
RETURNING id, workspace_id, project_id, kind, label, locator, normalized_locator, branch, device_label, sync_state, created_by, created_at, updated_at;

-- name: ListProjectSources :many
SELECT id, workspace_id, project_id, kind, label, locator, normalized_locator, branch, device_label, sync_state, created_by, created_at, updated_at
FROM projects.project_sources
WHERE workspace_id = $1 AND project_id = $2
ORDER BY created_at ASC, id ASC;

-- name: ListWorkspaceProjectSources :many
SELECT id, workspace_id, project_id, kind, label, locator, normalized_locator, branch, device_label, sync_state, created_by, created_at, updated_at
FROM projects.project_sources
WHERE workspace_id = $1
ORDER BY created_at ASC, id ASC;
