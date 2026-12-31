-- Artifacts distribution domain SQL queries (strictly inside artifacts schema).

-- name: CreateApp :one
INSERT INTO artifacts.apps (
    id, workspace_id, project_id, slug, name, summary,
    public_enabled, default_channel, min_version, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, workspace_id, project_id, slug, name, summary,
    public_enabled, default_channel, min_version, created_by, created_at, updated_at;

-- name: GetApp :one
SELECT
    a.id, a.workspace_id, a.project_id, a.slug, a.name, a.summary,
    a.public_enabled, a.default_channel, a.min_version, a.created_by, a.created_at, a.updated_at,
    (SELECT COUNT(*)::bigint FROM artifacts.releases r WHERE r.workspace_id = a.workspace_id AND r.app_id = a.id) AS release_count,
    (SELECT COALESCE(SUM(f.download_count), 0)::bigint FROM artifacts.files f WHERE f.workspace_id = a.workspace_id AND f.app_id = a.id) AS total_downloads,
    COALESCE((SELECT r.version FROM artifacts.releases r WHERE r.workspace_id = a.workspace_id AND r.app_id = a.id AND r.status = 'published' ORDER BY r.published_at DESC NULLS LAST, r.created_at DESC LIMIT 1), '')::text AS latest_version
FROM artifacts.apps a
WHERE a.workspace_id = $1 AND a.id = $2;

-- name: GetPublicAppBySlug :one
SELECT
    a.id, a.workspace_id, a.project_id, a.slug, a.name, a.summary,
    a.public_enabled, a.default_channel, a.min_version, a.created_by, a.created_at, a.updated_at,
    (SELECT COUNT(*)::bigint FROM artifacts.releases r WHERE r.workspace_id = a.workspace_id AND r.app_id = a.id AND r.status = 'published') AS release_count,
    (SELECT COALESCE(SUM(f.download_count), 0)::bigint FROM artifacts.files f WHERE f.workspace_id = a.workspace_id AND f.app_id = a.id) AS total_downloads,
    COALESCE((SELECT r.version FROM artifacts.releases r WHERE r.workspace_id = a.workspace_id AND r.app_id = a.id AND r.status = 'published' ORDER BY r.published_at DESC NULLS LAST, r.created_at DESC LIMIT 1), '')::text AS latest_version
FROM artifacts.apps a
WHERE a.slug = $1 AND a.public_enabled = TRUE;

-- name: ListApps :many
SELECT
    a.id, a.workspace_id, a.project_id, a.slug, a.name, a.summary,
    a.public_enabled, a.default_channel, a.min_version, a.created_by, a.created_at, a.updated_at,
    (SELECT COUNT(*)::bigint FROM artifacts.releases r WHERE r.workspace_id = a.workspace_id AND r.app_id = a.id) AS release_count,
    (SELECT COALESCE(SUM(f.download_count), 0)::bigint FROM artifacts.files f WHERE f.workspace_id = a.workspace_id AND f.app_id = a.id) AS total_downloads,
    COALESCE((SELECT r.version FROM artifacts.releases r WHERE r.workspace_id = a.workspace_id AND r.app_id = a.id AND r.status = 'published' ORDER BY r.published_at DESC NULLS LAST, r.created_at DESC LIMIT 1), '')::text AS latest_version
FROM artifacts.apps a
WHERE a.workspace_id = $1
ORDER BY a.updated_at DESC, a.id DESC;

-- name: UpdateApp :one
UPDATE artifacts.apps
SET name = $3, summary = $4, public_enabled = $5, default_channel = $6, min_version = $7, updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, project_id, slug, name, summary,
    public_enabled, default_channel, min_version, created_by, created_at, updated_at;

-- name: DeleteApp :execrows
DELETE FROM artifacts.apps
WHERE workspace_id = $1 AND id = $2;

-- name: CreateRelease :one
INSERT INTO artifacts.releases (
    id, workspace_id, app_id, version, channel, status,
    rollout_percent, mandatory, min_supported_version, release_notes, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, workspace_id, app_id, version, channel, status,
    rollout_percent, mandatory, min_supported_version, release_notes, pause_reason, published_at,
    created_by, created_at, updated_at;

-- name: GetRelease :one
SELECT id, workspace_id, app_id, version, channel, status,
    rollout_percent, mandatory, min_supported_version, release_notes, pause_reason, published_at,
    created_by, created_at, updated_at
FROM artifacts.releases
WHERE workspace_id = $1 AND app_id = $2 AND id = $3;

-- name: ListReleases :many
SELECT id, workspace_id, app_id, version, channel, status,
    rollout_percent, mandatory, min_supported_version, release_notes, pause_reason, published_at,
    created_by, created_at, updated_at
FROM artifacts.releases
WHERE workspace_id = $1 AND app_id = $2
ORDER BY created_at DESC, id DESC;

-- name: ListPublishedReleases :many
SELECT id, workspace_id, app_id, version, channel, status,
    rollout_percent, mandatory, min_supported_version, release_notes, pause_reason, published_at,
    created_by, created_at, updated_at
FROM artifacts.releases
WHERE workspace_id = $1 AND app_id = $2 AND status = 'published'
ORDER BY published_at DESC NULLS LAST, created_at DESC, id DESC;

-- name: UpdateRelease :one
UPDATE artifacts.releases
SET status = $4, rollout_percent = $5, mandatory = $6, min_supported_version = $7,
    release_notes = $8, pause_reason = $9, published_at = $10, updated_at = NOW()
WHERE workspace_id = $1 AND app_id = $2 AND id = $3
RETURNING id, workspace_id, app_id, version, channel, status,
    rollout_percent, mandatory, min_supported_version, release_notes, pause_reason, published_at,
    created_by, created_at, updated_at;

-- name: DeleteRelease :execrows
DELETE FROM artifacts.releases
WHERE workspace_id = $1 AND app_id = $2 AND id = $3;

-- name: CreateFile :one
INSERT INTO artifacts.files (
    id, workspace_id, app_id, release_id, filename, platform, arch,
    content_type, size_bytes, sha256, storage_rel_path, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, workspace_id, app_id, release_id, filename, platform, arch,
    content_type, size_bytes, sha256, storage_rel_path, download_count, created_by, created_at;

-- name: GetFile :one
SELECT id, workspace_id, app_id, release_id, filename, platform, arch,
    content_type, size_bytes, sha256, storage_rel_path, download_count, created_by, created_at
FROM artifacts.files
WHERE workspace_id = $1 AND app_id = $2 AND id = $3;

-- name: ListFilesForApp :many
SELECT id, workspace_id, app_id, release_id, filename, platform, arch,
    content_type, size_bytes, sha256, storage_rel_path, download_count, created_by, created_at
FROM artifacts.files
WHERE workspace_id = $1 AND app_id = $2
ORDER BY created_at ASC, id ASC;

-- name: DeleteFile :one
DELETE FROM artifacts.files
WHERE workspace_id = $1 AND app_id = $2 AND release_id = $3 AND id = $4
RETURNING id, workspace_id, app_id, release_id, filename, platform, arch,
    content_type, size_bytes, sha256, storage_rel_path, download_count, created_by, created_at;

-- name: IncrementFileDownloadCount :exec
UPDATE artifacts.files
SET download_count = download_count + 1
WHERE workspace_id = $1 AND id = $2;
