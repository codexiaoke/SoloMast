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
ORDER BY created_at DESC, id DESC;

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
    completed_at,
    parent_id,
    agent_details
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
RETURNING id, workspace_id, project_id, title, description, status, priority, assignee_id, due_date, planned_date, personal_only, tags, created_by, completed_at, created_at, updated_at, parent_id, agent_details;

-- name: GetWorkItem :one
SELECT id, workspace_id, project_id, title, description, status, priority, assignee_id, due_date, planned_date, personal_only, tags, created_by, completed_at, created_at, updated_at, parent_id, agent_details
FROM projects.work_items
WHERE workspace_id = $1 AND id = $2;

-- name: LockWorkItem :one
SELECT * FROM projects.work_items
WHERE workspace_id = $1 AND id = $2
FOR NO KEY UPDATE;

-- name: LockWorkItemTree :one
SELECT id FROM projects.projects
WHERE workspace_id = $1 AND id = $2
FOR NO KEY UPDATE;

-- name: CanParentWorkItem :one
WITH RECURSIVE ancestors AS (
    SELECT root.id, root.parent_id FROM projects.work_items root
    WHERE root.workspace_id = $1 AND root.project_id = $2 AND root.id = $3 AND NOT root.personal_only
    UNION
    SELECT w.id, w.parent_id FROM projects.work_items w
    JOIN ancestors a ON w.id = a.parent_id
    WHERE w.workspace_id = $1 AND w.project_id = $2
)
SELECT EXISTS(SELECT 1 FROM ancestors)
   AND NOT EXISTS(SELECT 1 FROM ancestors WHERE id = sqlc.arg(child_id)::text) AS allowed;

-- name: DetachWorkItemChildren :exec
UPDATE projects.work_items SET parent_id = NULL, updated_at = NOW()
WHERE workspace_id = $1 AND project_id = $2 AND parent_id = $3;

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
    parent_id = $14,
    agent_details = $15,
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, project_id, title, description, status, priority, assignee_id, due_date, planned_date, personal_only, tags, created_by, completed_at, created_at, updated_at, parent_id, agent_details;

-- name: DeleteWorkItem :execrows
DELETE FROM projects.work_items
WHERE workspace_id = $1 AND id = $2;

-- name: ListWorkItems :many
SELECT id, workspace_id, project_id, title, description, status, priority, assignee_id, due_date, planned_date, personal_only, tags, created_by, completed_at, created_at, updated_at, parent_id, agent_details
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

-- name: DocumentHeaders :many
SELECT d.document_id, d.version, d.path, d.repository, d.commit_hash, d.title, d.category,
       d.status, d.summary, d.decision, d.agent_id, d.agent_name, d.created_at, d.work_item_ids
FROM projects.document_versions d
WHERE d.workspace_id = $1 AND d.project_id = $2
  AND (d.document_id = sqlc.arg(filter_id)::text OR (sqlc.arg(filter_id)::text = '' AND NOT EXISTS (
    SELECT 1 FROM projects.document_versions newer
    WHERE newer.workspace_id = $1 AND newer.project_id = $2
      AND newer.document_id = d.document_id AND newer.version > d.version
  )))
  AND (sqlc.arg(term)::text = '' OR strpos(lower(d.title || ' ' || d.category || ' ' || d.path || ' ' || d.markdown), lower(sqlc.arg(term)::text)) > 0)
ORDER BY d.version DESC, d.created_at DESC, d.document_id;

-- name: DocumentVersion :one
SELECT * FROM projects.document_versions
WHERE workspace_id = $1 AND project_id = $2 AND document_id = $3 AND (version = $4 OR $4 = 0)
ORDER BY version DESC LIMIT 1;

-- name: InsertDocumentVersion :one
INSERT INTO projects.document_versions (
  workspace_id, project_id, id, document_id, version, path, repository, commit_hash, title, category,
  status, summary, decision, markdown, sections, work_item_ids, agent_id, agent_name
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
ON CONFLICT DO NOTHING RETURNING *;

-- name: DocumentReviews :many
SELECT * FROM projects.document_reviews
WHERE workspace_id = $1 AND project_id = $2 AND document_id = $3
ORDER BY created_at DESC, id DESC;

-- name: InsertDocumentReview :one
INSERT INTO projects.document_reviews (
    workspace_id, project_id, document_id, version, id, heading_line, body, agent_id, agent_name
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
RETURNING *;

-- name: ResolveDocumentReview :one
UPDATE projects.document_reviews SET status = $6, resolution = $7, resolved_by = $8
WHERE workspace_id = $1 AND project_id = $2 AND document_id = $3 AND version = $4 AND id = $5
  AND status IN ('open','deferred')
RETURNING *;

-- name: ListProjectIterations :many
SELECT * FROM projects.iterations
WHERE workspace_id = $1 AND project_id = $2
ORDER BY CASE status WHEN 'active' THEN 0 WHEN 'planned' THEN 1 ELSE 2 END, target_date NULLS LAST, id;

-- name: GetProjectIteration :one
SELECT * FROM projects.iterations WHERE workspace_id = $1 AND project_id = $2 AND id = $3;

-- name: SaveProjectIteration :one
INSERT INTO projects.iterations (
  workspace_id, project_id, id, version, title, goal, status, start_date, target_date,
  blocker, delivery, acceptance, work_item_ids, releases, agent_id, agent_name
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
ON CONFLICT (id) DO UPDATE SET
  version = EXCLUDED.version, title = EXCLUDED.title, goal = EXCLUDED.goal, status = EXCLUDED.status,
  start_date = EXCLUDED.start_date, target_date = EXCLUDED.target_date, blocker = EXCLUDED.blocker,
  delivery = EXCLUDED.delivery, acceptance = EXCLUDED.acceptance, work_item_ids = EXCLUDED.work_item_ids,
  releases = EXCLUDED.releases, agent_id = EXCLUDED.agent_id, agent_name = EXCLUDED.agent_name, updated_at = NOW()
WHERE projects.iterations.workspace_id = $1 AND projects.iterations.project_id = $2
  AND projects.iterations.version = EXCLUDED.version - 1
RETURNING *;

-- name: ListProjectMilestones :many
SELECT * FROM projects.milestones WHERE workspace_id = $1 AND project_id = $2
ORDER BY target_date NULLS LAST, id;

-- name: GetProjectMilestone :one
SELECT * FROM projects.milestones WHERE workspace_id = $1 AND project_id = $2 AND id = $3;

-- name: SaveProjectMilestone :one
INSERT INTO projects.milestones (
  workspace_id, project_id, id, version, iteration_id, title, status, target_date, reached_on, result, agent_id, agent_name
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
ON CONFLICT (id) DO UPDATE SET
  version = EXCLUDED.version, iteration_id = EXCLUDED.iteration_id, title = EXCLUDED.title,
  status = EXCLUDED.status, target_date = EXCLUDED.target_date, reached_on = EXCLUDED.reached_on,
  result = EXCLUDED.result, agent_id = EXCLUDED.agent_id, agent_name = EXCLUDED.agent_name, updated_at = NOW()
WHERE projects.milestones.workspace_id = $1 AND projects.milestones.project_id = $2
  AND projects.milestones.version = EXCLUDED.version - 1
RETURNING *;

-- name: ListEnvironmentServices :many
SELECT * FROM projects.environment_services
WHERE workspace_id = $1 AND project_id = $2
ORDER BY environment, service, id;

-- name: GetEnvironmentService :one
SELECT * FROM projects.environment_services
WHERE workspace_id = $1 AND project_id = $2 AND id = $3;

-- name: SaveEnvironmentService :one
INSERT INTO projects.environment_services (
    workspace_id, project_id, id, revision, environment, service, device, url, port, method,
    repository, branch, current_version, git_commit, health, checked_at, checked_by,
    last_action, last_result, last_target, last_attempt_at, agent_id, agent_name
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)
ON CONFLICT (id) DO UPDATE SET
    revision = EXCLUDED.revision, environment = EXCLUDED.environment, service = EXCLUDED.service,
    device = EXCLUDED.device, url = EXCLUDED.url, port = EXCLUDED.port, method = EXCLUDED.method,
    repository = EXCLUDED.repository, branch = EXCLUDED.branch, current_version = EXCLUDED.current_version,
    git_commit = EXCLUDED.git_commit, health = EXCLUDED.health, checked_at = EXCLUDED.checked_at,
    checked_by = EXCLUDED.checked_by, last_action = EXCLUDED.last_action, last_result = EXCLUDED.last_result,
    last_target = EXCLUDED.last_target, last_attempt_at = EXCLUDED.last_attempt_at,
    agent_id = EXCLUDED.agent_id, agent_name = EXCLUDED.agent_name, updated_at = NOW()
WHERE projects.environment_services.workspace_id = $1 AND projects.environment_services.project_id = $2
    AND projects.environment_services.revision = EXCLUDED.revision - 1
RETURNING *;

-- name: InsertDeployment :exec
INSERT INTO projects.deployments (
    workspace_id, project_id, id, service_id, revision, action, result, source, occurred_at,
    from_version, target_version, git_commit, notes, failure_reason, agent_id, agent_name, snapshot
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17);

-- name: ListDeployments :many
SELECT * FROM projects.deployments
WHERE workspace_id = $1 AND project_id = $2 AND (sqlc.arg(service_id)::text = '' OR service_id = sqlc.arg(service_id))
ORDER BY occurred_at DESC, id DESC
LIMIT sqlc.arg(limit_rows)::int OFFSET sqlc.arg(offset_rows)::int;
