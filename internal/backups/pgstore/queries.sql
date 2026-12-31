-- name: ListSnapshots :many
SELECT
  id, workspace_id, scope, project_id, label, included_sections, status,
  size_bytes, sha256, storage_rel_path, manifest, verified_at, created_by, created_at
FROM backups.snapshots
WHERE workspace_id = $1
ORDER BY created_at DESC, id DESC;

-- name: GetSnapshot :one
SELECT
  id, workspace_id, scope, project_id, label, included_sections, status,
  size_bytes, sha256, storage_rel_path, manifest, verified_at, created_by, created_at
FROM backups.snapshots
WHERE workspace_id = $1 AND id = $2;

-- name: InsertSnapshot :one
INSERT INTO backups.snapshots (
  id, workspace_id, scope, project_id, label, included_sections, status,
  size_bytes, sha256, storage_rel_path, manifest, created_by, created_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
)
RETURNING id, workspace_id, scope, project_id, label, included_sections, status,
  size_bytes, sha256, storage_rel_path, manifest, verified_at, created_by, created_at;

-- name: UpdateSnapshotVerification :one
UPDATE backups.snapshots
SET
  status = $3,
  verified_at = $4
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, scope, project_id, label, included_sections, status,
  size_bytes, sha256, storage_rel_path, manifest, verified_at, created_by, created_at;

-- name: DeleteSnapshot :exec
DELETE FROM backups.snapshots
WHERE workspace_id = $1 AND id = $2;

-- name: GetSchedule :one
SELECT id, workspace_id, enabled, interval_hours, retention_count, included_sections, last_run_at, next_run_at, updated_at
FROM backups.schedules
WHERE workspace_id = $1;

-- name: UpsertSchedule :one
INSERT INTO backups.schedules (
  id, workspace_id, enabled, interval_hours, retention_count, included_sections, last_run_at, next_run_at, updated_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, NOW()
)
ON CONFLICT (workspace_id) DO UPDATE SET
  enabled = EXCLUDED.enabled,
  interval_hours = EXCLUDED.interval_hours,
  retention_count = EXCLUDED.retention_count,
  included_sections = EXCLUDED.included_sections,
  next_run_at = EXCLUDED.next_run_at,
  updated_at = NOW()
RETURNING id, workspace_id, enabled, interval_hours, retention_count, included_sections, last_run_at, next_run_at, updated_at;
