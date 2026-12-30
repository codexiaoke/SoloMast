-- name: Reserve :execrows
INSERT INTO delivery.repositories (id, workspace_id, owner_id, name, default_branch)
SELECT $1, $2, $3, $4, $5
WHERE EXISTS (SELECT 1 FROM access.git_principals WHERE workspace_id = $2 AND user_id = $3)
ON CONFLICT (workspace_id, name) DO NOTHING;

-- name: RepositoryByName :one
SELECT * FROM delivery.repositories WHERE workspace_id = $1 AND name = $2;

-- name: RepositoryByID :one
SELECT * FROM delivery.repositories WHERE workspace_id = $1 AND id = $2;

-- name: OwnedRepositories :many
SELECT * FROM delivery.repositories WHERE workspace_id = $1 AND owner_id = $2
ORDER BY created_at DESC, id DESC LIMIT $3 OFFSET $4;

-- name: Publish :execrows
UPDATE delivery.repositories AS r SET state = 'ready'
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND state = 'provisioning'
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = $3);

-- name: SetVisibility :one
UPDATE delivery.repositories AS r SET visibility = $4
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND state = 'ready'
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = $3)
RETURNING *;

-- name: InsertCredential :one
INSERT INTO delivery.repository_credentials
    (id, workspace_id, repository_id, kind, fingerprint, writable, expires_at, user_id)
SELECT $1, $2, $3, $4, $5, $6, $7, $8
WHERE EXISTS (
    SELECT 1 FROM delivery.repositories r JOIN access.git_principals p
    ON p.workspace_id = r.workspace_id AND p.user_id = r.owner_id
    WHERE r.workspace_id = $2 AND r.id = $3 AND r.owner_id = $8 AND r.state = 'ready'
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
AND (NOT sqlc.arg(writing)::boolean OR c.writable) AND r.state = 'ready'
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
