-- Projects domain SQL queries covering workspace-scoped ideas and projects.
-- Every read and write explicitly scopes by workspace_id = $1 to enforce tenant isolation.

-- name: CreateIdea :one
INSERT INTO ideas (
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
FROM ideas
WHERE workspace_id = $1 AND id = $2;

-- name: LockIdeaForConversion :one
SELECT id, workspace_id, title, summary, category, tags, status, starred, pinned, project_id, created_by, created_at, updated_at, category_id
FROM ideas
WHERE workspace_id = $1 AND id = $2
FOR UPDATE;

-- name: UpdateIdea :one
UPDATE ideas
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
UPDATE ideas
SET
    project_id = $3,
    status = 'converted',
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, title, summary, category, tags, status, starred, pinned, project_id, created_by, created_at, updated_at, category_id;

-- name: ListIdeas :many
SELECT id, workspace_id, title, summary, category, tags, status, starred, pinned, project_id, created_by, created_at, updated_at, category_id
FROM ideas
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
FROM ideas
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
INSERT INTO projects (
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
FROM projects
WHERE workspace_id = $1 AND id = $2;

-- name: GetProjectBySourceIdea :one
SELECT id, workspace_id, name, slug, summary, stage, visibility, repo_url, metadata, source_idea_id, created_by, created_at, updated_at
FROM projects
WHERE workspace_id = $1 AND source_idea_id = $2;

-- name: UpdateProject :one
UPDATE projects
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
FROM projects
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
FROM projects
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
INSERT INTO project_memories (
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
FROM project_memories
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
FROM idea_categories c
LEFT JOIN ideas i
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
FROM idea_categories c
LEFT JOIN ideas i
    ON i.workspace_id = c.workspace_id
   AND i.category_id = c.id
WHERE c.workspace_id = $1 AND c.id = $2
GROUP BY c.id;

-- name: GetIdeaCategoryByName :one
SELECT id, workspace_id, name, sort_order, created_by, created_at, updated_at
FROM idea_categories
WHERE workspace_id = $1 AND LOWER(name) = LOWER($2);

-- name: CreateIdeaCategory :one
INSERT INTO idea_categories (
    id,
    workspace_id,
    name,
    sort_order,
    created_by
) VALUES ($2, $1, $3, $4, $5)
RETURNING id, workspace_id, name, sort_order, created_by, created_at, updated_at;

-- name: UpdateIdeaCategory :one
UPDATE idea_categories
SET
    name = $3,
    sort_order = $4,
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, name, sort_order, created_by, created_at, updated_at;

-- name: SyncIdeasCategoryName :exec
UPDATE ideas
SET category = $3
WHERE workspace_id = $1 AND category_id = $2;

-- name: ClearIdeasCategory :exec
UPDATE ideas
SET category = '', category_id = NULL
WHERE workspace_id = $1 AND category_id = $2;

-- name: DeleteIdeaCategory :execrows
DELETE FROM idea_categories
WHERE workspace_id = $1 AND id = $2;
