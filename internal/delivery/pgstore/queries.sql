-- name: Reserve :execrows
INSERT INTO delivery.repositories (id, workspace_id, owner_id, name, default_branch, description, init_readme, gitignore_template, license_template)
SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9
WHERE EXISTS (SELECT 1 FROM access.git_principals WHERE workspace_id = $2 AND user_id = $3)
ON CONFLICT (workspace_id, name) DO NOTHING;

-- name: RepositoryByName :one
SELECT r.* FROM delivery.repositories r
JOIN delivery.repository_paths p ON p.workspace_id = r.workspace_id AND p.repository_id = r.id AND p.name = r.name
WHERE p.workspace_id = $1 AND p.name = $2 AND p.retired_at IS NULL AND r.deleted_at IS NULL
AND (r.state = 'ready' OR (sqlc.arg(include_provisioning)::boolean AND NOT EXISTS (
    SELECT 1 FROM delivery.repository_imports i WHERE i.workspace_id = $1 AND i.repository_id = r.id
)));

-- name: ClaimPath :execrows
INSERT INTO delivery.repository_paths (workspace_id, name, repository_id)
VALUES ($1, $2, $3)
ON CONFLICT (workspace_id, name) DO NOTHING;

-- name: RestorePath :execrows
UPDATE delivery.repository_paths SET retired_at = NULL
WHERE workspace_id = $1 AND name = $2 AND repository_id = $3 AND retired_at IS NOT NULL;

-- name: RetirePath :execrows
UPDATE delivery.repository_paths SET retired_at = now()
WHERE workspace_id = $1 AND name = $2 AND repository_id = $3 AND retired_at IS NULL;

-- name: RepositoryByID :one
SELECT * FROM delivery.repositories WHERE workspace_id = $1 AND id = $2;

-- name: OwnedRepositories :many
SELECT * FROM delivery.repositories WHERE workspace_id = $1 AND owner_id = $2
AND (sqlc.arg(include_archived)::boolean OR archived_at IS NULL)
AND (sqlc.arg(include_deleted)::boolean OR deleted_at IS NULL)
ORDER BY created_at DESC, id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: Publish :execrows
UPDATE delivery.repositories AS r SET state = 'ready', updated_at = now()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND state = 'provisioning'
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = $3)
AND NOT EXISTS (SELECT 1 FROM delivery.repository_imports i WHERE i.workspace_id = $1 AND i.repository_id = $2);

-- name: EditRepository :one
UPDATE delivery.repositories AS r
SET name = $4, description = $5, visibility = $6, updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.updated_at = $7
AND r.state = 'ready' AND r.deleted_at IS NULL AND r.archived_at IS NULL
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = $3)
RETURNING *;

-- name: SetDefaultBranch :one
UPDATE delivery.repositories AS r SET default_branch = $4, updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.updated_at = $5
AND r.state = 'ready' AND r.deleted_at IS NULL AND r.archived_at IS NULL
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = $3)
RETURNING *;

-- name: SetArchived :one
UPDATE delivery.repositories AS r
SET archived_at = CASE WHEN sqlc.arg(archive)::boolean THEN now() ELSE NULL END, updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.updated_at = $4
AND r.state = 'ready' AND r.deleted_at IS NULL AND (r.archived_at IS NULL) = sqlc.arg(archive)::boolean
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = $3)
RETURNING *;

-- name: DeleteRepository :one
UPDATE delivery.repositories AS r SET deleted_at = now(), updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.name = $4 AND r.updated_at = $5
AND r.state = 'ready' AND r.deleted_at IS NULL
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = $3)
RETURNING *;

-- name: RestoreRepository :one
UPDATE delivery.repositories AS r SET deleted_at = NULL, name = $4, visibility = 'private', updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.updated_at = $5
AND r.state = 'ready' AND r.deleted_at IS NOT NULL
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = $3)
RETURNING *;

-- name: RevokeAll :execrows
UPDATE delivery.repository_credentials SET revoked_at = now()
WHERE workspace_id = $1 AND repository_id = $2 AND revoked_at IS NULL;

-- name: ActiveCredentialCount :one
SELECT count(*) FROM delivery.repository_credentials
WHERE workspace_id = $1 AND repository_id = $2 AND revoked_at IS NULL AND expires_at > now();

-- name: InsertCredential :one
INSERT INTO delivery.repository_credentials
    (id, workspace_id, repository_id, kind, fingerprint, writable, expires_at, user_id)
SELECT $1, $2, $3, $4, $5, $6, $7, $8
WHERE EXISTS (
    SELECT 1 FROM delivery.repositories r JOIN access.git_principals p
    ON p.workspace_id = r.workspace_id AND p.user_id = r.owner_id
    WHERE r.workspace_id = $2 AND r.id = $3 AND r.owner_id = $8 AND r.state = 'ready'
    AND r.archived_at IS NULL AND r.deleted_at IS NULL AND r.updated_at = $9
    -- Serialize issuance with deletion so revocation cannot miss a concurrent insert.
    FOR UPDATE OF r
)
RETURNING *;

-- name: Credentials :many
SELECT * FROM delivery.repository_credentials
WHERE workspace_id = $1 AND repository_id = $2 AND revoked_at IS NULL
ORDER BY created_at DESC, id DESC;

-- name: RevokeCredential :execrows
UPDATE delivery.repository_credentials SET revoked_at = now()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND revoked_at IS NULL;

-- name: Authorize :one
SELECT c.id, c.user_id FROM delivery.repository_credentials c
JOIN delivery.repositories r ON r.id = c.repository_id AND r.workspace_id = c.workspace_id
JOIN access.git_principals p ON p.workspace_id = c.workspace_id AND p.user_id = c.user_id
WHERE c.workspace_id = $1 AND c.repository_id = $2 AND c.kind = $3 AND c.fingerprint = $4
AND r.state = 'ready' AND r.deleted_at IS NULL AND r.name = sqlc.arg(repository_name)
AND (NOT sqlc.arg(writing)::boolean OR (c.writable AND r.archived_at IS NULL))
AND c.revoked_at IS NULL AND c.expires_at > now()
ORDER BY c.created_at DESC, c.id DESC LIMIT 1;

-- name: BeginPush :exec
INSERT INTO delivery.git_pushes (id, workspace_id, repository_id, credential_id, actor_id, protocol, changes)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: PendingPush :one
SELECT * FROM delivery.git_pushes WHERE workspace_id = $1 AND repository_id = $2 AND finished_at IS NULL;

-- name: FinishPush :execrows
UPDATE delivery.git_pushes SET finished_at = now(), applied = $4
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND actor_id = $5 AND finished_at IS NULL;

-- name: ImportForRepository :one
SELECT operation_id, status, verification FROM delivery.repository_imports
WHERE workspace_id = $1 AND repository_id = $2;

-- name: InsertImport :exec
INSERT INTO delivery.repository_imports (
    id, workspace_id, owner_id, repository_id, operation_id, task_id, target_name,
    default_branch, description, source_url, canonical_key, secret_id, requires_secret,
    auth_username, ssh_known_host, ssh_host_fingerprint, selected_branches, selected_tags,
    preview_snapshot, status
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,'queued');

-- name: RetryImport :execrows
UPDATE delivery.repository_imports AS i
SET operation_id = $4, task_id = $5, status = 'queued', verification = NULL,
    error_code = '', error_message = '', finished_at = NULL, updated_at = now()
WHERE i.workspace_id = $1 AND i.owner_id = $2 AND i.id = $3
AND i.operation_id = sqlc.arg(previous_operation) AND i.status IN ('failed','partial','canceled')
AND (NOT i.requires_secret OR i.secret_id IS NOT NULL)
AND EXISTS (
    SELECT 1 FROM delivery.repositories r JOIN access.git_principals p
    ON p.workspace_id = r.workspace_id AND p.user_id = r.owner_id
    WHERE r.workspace_id = $1 AND r.id = i.repository_id AND r.owner_id = $2
    AND r.state = 'provisioning' AND r.visibility = 'private' AND r.name = i.target_name
    AND r.deleted_at IS NULL AND r.archived_at IS NULL
);

-- name: GetImport :one
SELECT * FROM delivery.repository_imports WHERE workspace_id = $1 AND owner_id = $2 AND id = $3;

-- name: ListImports :many
SELECT * FROM delivery.repository_imports WHERE workspace_id = $1 AND owner_id = $2
ORDER BY created_at DESC, id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: ClaimImport :execrows
UPDATE delivery.repository_imports SET status = 'running', updated_at = now()
WHERE workspace_id = $1 AND owner_id = $2 AND id = $3 AND operation_id = $4
AND status = 'queued';

-- name: FenceImportPublication :execrows
-- Cancellation and publication compete for the same row before the filesystem rename.
UPDATE delivery.repository_imports AS i SET verification = $5, updated_at = now()
WHERE i.workspace_id = $1 AND owner_id = $2 AND id = $3 AND operation_id = $4
AND status = 'running' AND verification IS NULL
AND (NOT requires_secret OR secret_id IS NOT NULL)
AND EXISTS (SELECT 1 FROM access.git_principals WHERE workspace_id = $1 AND user_id = $2);

-- name: FinishImport :one
UPDATE delivery.repository_imports
SET status = $5, verification = COALESCE(sqlc.narg(report)::jsonb, verification),
    error_code = $6, error_message = $7, updated_at = now(), finished_at = now()
WHERE workspace_id = $1 AND owner_id = $2 AND id = $3 AND operation_id = $4
AND (
    ($5 = 'canceled' AND (status IN ('queued','partial') OR (status = 'running' AND verification IS NULL)))
    OR ($5 = 'partial' AND status = 'running' AND verification IS NULL)
    OR ($5 = 'failed' AND status = 'running')
    OR ($5 = 'succeeded' AND status = 'running' AND verification IS NOT NULL)
)
RETURNING *;

-- name: PublishImportedRepository :execrows
-- Admission is already sealed. A retry after rename must finish the original receipt.
UPDATE delivery.repositories AS r SET state = 'ready', default_branch = i.default_branch, updated_at = now()
FROM delivery.repository_imports i
WHERE r.workspace_id = $1 AND r.owner_id = $2 AND r.state = 'provisioning' AND r.visibility = 'private'
AND i.workspace_id = $1 AND i.owner_id = $2 AND i.id = $3 AND i.operation_id = $4
AND i.repository_id = r.id AND i.status = 'succeeded';
