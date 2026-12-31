-- name: ListPortals :many
SELECT
    p.id, p.workspace_id, p.project_id, prj.name AS project_name, prj.slug AS project_slug,
    p.slug, p.enabled, p.display_name, p.welcome_message, p.accent_color, p.allow_public_board,
    p.created_at, p.updated_at
FROM feedback.portals p
JOIN projects.projects prj ON prj.workspace_id = p.workspace_id AND prj.id = p.project_id
WHERE p.workspace_id = $1
ORDER BY prj.name ASC, p.id ASC;

-- name: UpsertPortal :one
WITH upserted AS (
    INSERT INTO feedback.portals (
        id, workspace_id, project_id, slug, enabled, display_name, welcome_message, accent_color, allow_public_board
    )
    VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
    ON CONFLICT (workspace_id, project_id) DO UPDATE SET
        slug = EXCLUDED.slug,
        enabled = EXCLUDED.enabled,
        display_name = EXCLUDED.display_name,
        welcome_message = EXCLUDED.welcome_message,
        accent_color = EXCLUDED.accent_color,
        allow_public_board = EXCLUDED.allow_public_board,
        updated_at = clock_timestamp()
    RETURNING *
)
SELECT
    u.id, u.workspace_id, u.project_id, prj.name AS project_name, prj.slug AS project_slug,
    u.slug, u.enabled, u.display_name, u.welcome_message, u.accent_color, u.allow_public_board,
    u.created_at, u.updated_at
FROM upserted u
JOIN projects.projects prj ON prj.workspace_id = u.workspace_id AND prj.id = u.project_id;

-- name: PortalBySlug :one
SELECT
    p.id, p.workspace_id, p.project_id, prj.name AS project_name, prj.slug AS project_slug,
    p.slug, p.enabled, p.display_name, p.welcome_message, p.accent_color, p.allow_public_board,
    p.created_at, p.updated_at
FROM feedback.portals p
JOIN projects.projects prj ON prj.workspace_id = p.workspace_id AND prj.id = p.project_id
WHERE p.slug = $1;

-- name: CountItems :one
SELECT count(*)::bigint FROM feedback.items i
WHERE i.workspace_id = $1
  AND (sqlc.arg(project_id)::text = '' OR i.project_id = sqlc.arg(project_id))
  AND (sqlc.arg(status)::text = '' OR i.status = sqlc.arg(status))
  AND (sqlc.arg(category)::text = '' OR i.category = sqlc.arg(category))
  AND (sqlc.arg(source)::text = '' OR i.source = sqlc.arg(source))
  AND (sqlc.arg(query)::text = '' OR i.title ILIKE '%' || sqlc.arg(query) || '%' OR i.detail ILIKE '%' || sqlc.arg(query) || '%' OR i.tracking_code ILIKE '%' || sqlc.arg(query) || '%');

-- name: ListItems :many
SELECT
    i.id, i.workspace_id, i.project_id, prj.name AS project_name, prj.slug AS project_slug,
    i.tracking_code, i.category, i.source, i.status, i.is_public, i.title, i.detail,
    i.reporter_name, i.reporter_contact, i.app_version, i.public_reply, i.internal_notes,
    i.linked_work_item_id, i.merged_into_id, i.shipped_version, i.upvote_count,
    i.created_at, i.updated_at
FROM feedback.items i
JOIN projects.projects prj ON prj.workspace_id = i.workspace_id AND prj.id = i.project_id
WHERE i.workspace_id = $1
  AND (sqlc.arg(project_id)::text = '' OR i.project_id = sqlc.arg(project_id))
  AND (sqlc.arg(status)::text = '' OR i.status = sqlc.arg(status))
  AND (sqlc.arg(category)::text = '' OR i.category = sqlc.arg(category))
  AND (sqlc.arg(source)::text = '' OR i.source = sqlc.arg(source))
  AND (sqlc.arg(query)::text = '' OR i.title ILIKE '%' || sqlc.arg(query) || '%' OR i.detail ILIKE '%' || sqlc.arg(query) || '%' OR i.tracking_code ILIKE '%' || sqlc.arg(query) || '%')
ORDER BY i.created_at DESC, i.id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetItem :one
SELECT
    i.id, i.workspace_id, i.project_id, prj.name AS project_name, prj.slug AS project_slug,
    i.tracking_code, i.category, i.source, i.status, i.is_public, i.title, i.detail,
    i.reporter_name, i.reporter_contact, i.app_version, i.public_reply, i.internal_notes,
    i.linked_work_item_id, i.merged_into_id, i.shipped_version, i.upvote_count,
    i.created_at, i.updated_at
FROM feedback.items i
JOIN projects.projects prj ON prj.workspace_id = i.workspace_id AND prj.id = i.project_id
WHERE i.workspace_id = $1 AND i.id = $2;

-- name: CreateItem :one
WITH inserted AS (
    INSERT INTO feedback.items (
        id, workspace_id, project_id, tracking_code, tracking_token_hash,
        category, source, status, is_public, title, detail,
        reporter_name, reporter_contact, app_version, public_reply, internal_notes
    )
    VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
    RETURNING *
)
SELECT
    i.id, i.workspace_id, i.project_id, prj.name AS project_name, prj.slug AS project_slug,
    i.tracking_code, i.category, i.source, i.status, i.is_public, i.title, i.detail,
    i.reporter_name, i.reporter_contact, i.app_version, i.public_reply, i.internal_notes,
    i.linked_work_item_id, i.merged_into_id, i.shipped_version, i.upvote_count,
    i.created_at, i.updated_at
FROM inserted i
JOIN projects.projects prj ON prj.workspace_id = i.workspace_id AND prj.id = i.project_id;

-- name: UpdateItem :one
WITH updated AS (
    UPDATE feedback.items AS item
    SET category = $3, status = $4, is_public = $5, public_reply = $6,
        internal_notes = $7, shipped_version = $8, merged_into_id = $9, updated_at = clock_timestamp()
    WHERE item.workspace_id = $1 AND item.id = $2
    RETURNING *
)
SELECT
    i.id, i.workspace_id, i.project_id, prj.name AS project_name, prj.slug AS project_slug,
    i.tracking_code, i.category, i.source, i.status, i.is_public, i.title, i.detail,
    i.reporter_name, i.reporter_contact, i.app_version, i.public_reply, i.internal_notes,
    i.linked_work_item_id, i.merged_into_id, i.shipped_version, i.upvote_count,
    i.created_at, i.updated_at
FROM updated i
JOIN projects.projects prj ON prj.workspace_id = i.workspace_id AND prj.id = i.project_id;

-- name: LinkWorkItem :one
WITH updated AS (
    UPDATE feedback.items AS item
    SET linked_work_item_id = $3, status = $4, public_reply = $5, updated_at = clock_timestamp()
    WHERE item.workspace_id = $1 AND item.id = $2 AND item.linked_work_item_id IS NULL
    RETURNING *
)
SELECT
    i.id, i.workspace_id, i.project_id, prj.name AS project_name, prj.slug AS project_slug,
    i.tracking_code, i.category, i.source, i.status, i.is_public, i.title, i.detail,
    i.reporter_name, i.reporter_contact, i.app_version, i.public_reply, i.internal_notes,
    i.linked_work_item_id, i.merged_into_id, i.shipped_version, i.upvote_count,
    i.created_at, i.updated_at
FROM updated i
JOIN projects.projects prj ON prj.workspace_id = i.workspace_id AND prj.id = i.project_id;

-- name: DeleteItem :execrows
DELETE FROM feedback.items WHERE workspace_id = $1 AND id = $2;

-- name: ListPublicItems :many
SELECT
    id, tracking_code, category, status, title, detail, app_version,
    public_reply, shipped_version, upvote_count, created_at, updated_at
FROM feedback.items
WHERE workspace_id = $1 AND project_id = $2 AND is_public = true AND status <> 'duplicate'
ORDER BY upvote_count DESC, created_at DESC, id DESC
LIMIT $3;

-- name: GetItemByTokenHash :one
SELECT
    i.id, i.workspace_id, i.project_id, prj.name AS project_name, prj.slug AS project_slug,
    i.tracking_code, i.category, i.source, i.status, i.is_public, i.title, i.detail,
    i.reporter_name, i.reporter_contact, i.app_version, i.public_reply, i.internal_notes,
    i.linked_work_item_id, i.merged_into_id, i.shipped_version, i.upvote_count,
    i.created_at, i.updated_at
FROM feedback.items i
JOIN projects.projects prj ON prj.workspace_id = i.workspace_id AND prj.id = i.project_id
WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.tracking_token_hash = $3;

-- name: LockPublicItemForVote :one
SELECT id FROM feedback.items
WHERE workspace_id = $1 AND project_id = $2 AND id = $3 AND is_public = true AND status <> 'duplicate'
FOR UPDATE;

-- name: InsertVote :execrows
INSERT INTO feedback.votes (item_id, voter_hash)
VALUES ($1, $2)
ON CONFLICT (item_id, voter_hash) DO NOTHING;

-- name: DeleteVote :execrows
DELETE FROM feedback.votes WHERE item_id = $1 AND voter_hash = $2;

-- name: SyncUpvoteCount :one
UPDATE feedback.items
SET upvote_count = (SELECT count(*)::integer FROM feedback.votes WHERE item_id = $1)
WHERE id = $1
RETURNING upvote_count;
