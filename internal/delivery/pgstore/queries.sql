-- name: Reserve :execrows
INSERT INTO delivery.repositories (id, workspace_id, owner_id, name, default_branch, description, init_readme, gitignore_template, license_template,
    fork_parent_workspace_id, fork_parent_repository_id, fork_private_upstream)
SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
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

-- name: LockRepository :one
SELECT * FROM delivery.repositories WHERE workspace_id = $1 AND id = $2 FOR UPDATE;

-- name: IsGitPrincipal :one
SELECT EXISTS (SELECT 1 FROM access.git_principals WHERE workspace_id = $1 AND user_id = $2);

-- name: AdvancePolicyVersion :exec
UPDATE delivery.repositories SET policy_version = policy_version + 1 WHERE workspace_id = $1 AND id = $2;

-- name: CanReadRepository :one
SELECT delivery.can_read_repository(sqlc.arg(workspace_id)::text, sqlc.arg(repository_id)::text, sqlc.arg(actor_id)::text)::boolean AS allowed;

-- name: ListForks :many
SELECT r.* FROM delivery.repositories r
WHERE r.fork_parent_workspace_id = $1 AND r.fork_parent_repository_id = $2
AND delivery.can_read_repository(r.workspace_id, r.id, sqlc.arg(actor_id)::text)
ORDER BY r.created_at DESC, r.id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: VisibleRepositories :many
-- Filter before pagination. Tombstones are discoverable only for recovery by administrators.
SELECT r.* FROM delivery.repositories r WHERE r.workspace_id = $1
AND (NOT r.fork_private_upstream OR delivery.can_read_repository(r.fork_parent_workspace_id, r.fork_parent_repository_id, sqlc.arg(actor_id)::text))
AND (sqlc.arg(include_archived)::boolean OR r.archived_at IS NULL)
AND (sqlc.arg(include_deleted)::boolean OR r.deleted_at IS NULL)
AND (r.owner_id = sqlc.arg(actor_id)::text OR EXISTS (
    SELECT 1 FROM delivery.repository_grants g
    WHERE g.workspace_id = $1 AND g.repository_id = r.id AND g.user_id = sqlc.arg(actor_id)
    AND g.revoked_at IS NULL AND (g.expires_at IS NULL OR g.expires_at > now())
    AND (g.source_kind = 'direct' OR g.source_id <> '')
    HAVING bool_or(g.role <> '' OR g.extra_actions @> '["read"]')
    AND (r.deleted_at IS NULL OR bool_or(g.role = 'admin' OR g.extra_actions @> '["admin"]'))
))
ORDER BY r.created_at DESC, r.id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: Publish :execrows
UPDATE delivery.repositories AS r SET state = 'ready', updated_at = now()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND state = 'provisioning'
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = $3)
AND (r.fork_parent_repository_id IS NULL OR delivery.can_read_repository(r.fork_parent_workspace_id, r.fork_parent_repository_id, $3))
AND NOT EXISTS (SELECT 1 FROM delivery.repository_imports i WHERE i.workspace_id = $1 AND i.repository_id = $2);

-- name: EditRepository :one
UPDATE delivery.repositories AS r
SET name = $4, description = $5, homepage = sqlc.arg(homepage), topics = sqlc.arg(topics),
    visibility = $6, allow_private_fork = sqlc.arg(allow_private_fork), updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.updated_at = $7
AND r.state = 'ready' AND r.deleted_at IS NULL AND r.archived_at IS NULL
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = sqlc.arg(actor_id)::text)
RETURNING *;

-- name: SetDefaultBranch :one
UPDATE delivery.repositories AS r SET default_branch = $4, updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.updated_at = $5
AND r.state = 'ready' AND r.deleted_at IS NULL AND r.archived_at IS NULL
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = sqlc.arg(actor_id)::text)
RETURNING *;

-- name: SetArchived :one
UPDATE delivery.repositories AS r
SET archived_at = CASE WHEN sqlc.arg(archive)::boolean THEN now() ELSE NULL END, updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.updated_at = $4
AND r.state = 'ready' AND r.deleted_at IS NULL AND (r.archived_at IS NULL) = sqlc.arg(archive)::boolean
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = sqlc.arg(actor_id)::text)
RETURNING *;

-- name: DeleteRepository :one
UPDATE delivery.repositories AS r SET deleted_at = now(), updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.name = $4 AND r.updated_at = $5
AND r.state = 'ready' AND r.deleted_at IS NULL
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = sqlc.arg(actor_id)::text)
RETURNING *;

-- name: RestoreRepository :one
UPDATE delivery.repositories AS r SET deleted_at = NULL, name = $4, visibility = 'private', updated_at = clock_timestamp()
WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3 AND r.updated_at = $5
AND r.state = 'ready' AND r.deleted_at IS NOT NULL
AND EXISTS (SELECT 1 FROM access.git_principals p WHERE p.workspace_id = $1 AND p.user_id = sqlc.arg(actor_id)::text)
RETURNING *;

-- name: DisableWebhooks :exec
UPDATE delivery.webhooks SET active = false, config_version = config_version + 1, updated_at = clock_timestamp(),
    effective_at = CASE WHEN active THEN clock_timestamp() ELSE effective_at END
WHERE workspace_id = $1 AND repository_id = $2;

-- name: DisablePushMirrors :exec
UPDATE delivery.repository_mirrors
SET enabled = false, scheduled_operation_id = '', next_sync_at = NULL, active_operation_id = '',
    status = 'idle', operation_actor = NULL, approved_force_refs = '{}', approved_force_actions = '[]', updated_at = clock_timestamp()
WHERE workspace_id = $1 AND repository_id = $2 AND direction = 'push' AND enabled;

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
    ON p.workspace_id = r.workspace_id AND p.user_id = $8
    WHERE r.workspace_id = $2 AND r.id = $3 AND r.state = 'ready'
    AND r.archived_at IS NULL AND r.deleted_at IS NULL AND r.updated_at = $9
    -- Serialize issuance with deletion so revocation cannot miss a concurrent insert.
    FOR UPDATE OF r
)
RETURNING *;

-- name: Credentials :many
SELECT * FROM delivery.repository_credentials
WHERE workspace_id = $1 AND repository_id = $2 AND revoked_at IS NULL
AND (sqlc.arg(is_admin)::boolean OR user_id = sqlc.arg(actor_id)::text)
ORDER BY created_at DESC, id DESC;

-- name: RevokeCredential :one
-- Preserve idempotent retries without acknowledging another member's credential as revoked.
WITH revoked AS (
    UPDATE delivery.repository_credentials SET revoked_at = now()
    WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND revoked_at IS NULL
    AND (sqlc.arg(is_admin)::boolean OR user_id = sqlc.arg(actor_id)::text)
    RETURNING id
)
SELECT EXISTS (SELECT 1 FROM revoked) AS changed,
    EXISTS (SELECT 1 FROM delivery.repository_credentials c
        WHERE c.workspace_id = $1 AND c.repository_id = $2 AND c.id = $3
        AND NOT sqlc.arg(is_admin)::boolean AND c.user_id <> sqlc.arg(actor_id)::text) AS denied;

-- name: Authorize :one
SELECT c.id, c.user_id, c.writable, r.owner_id, r.archived_at, r.default_branch,
    EXISTS (SELECT 1 FROM delivery.repository_mirrors m WHERE m.workspace_id = c.workspace_id
        AND m.repository_id = c.repository_id AND m.direction = 'pull' AND m.enabled) AS pull_mirror
FROM delivery.repository_credentials c
JOIN delivery.repositories r ON r.id = c.repository_id AND r.workspace_id = c.workspace_id
JOIN access.git_principals p ON p.workspace_id = c.workspace_id AND p.user_id = c.user_id
WHERE c.workspace_id = $1 AND c.repository_id = $2 AND c.kind = $3 AND c.fingerprint = $4
AND r.state = 'ready' AND r.deleted_at IS NULL AND r.name = sqlc.arg(repository_name)
AND (NOT sqlc.arg(writing)::boolean OR (c.writable AND r.archived_at IS NULL AND r.restore_operation_id = ''))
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

-- name: RepositoryGrants :many
SELECT * FROM delivery.repository_grants
WHERE workspace_id = $1 AND repository_id = $2 AND revoked_at IS NULL
AND (sqlc.arg(member)::text = '' OR (user_id = sqlc.arg(member)
    AND (expires_at IS NULL OR expires_at > now())))
ORDER BY created_at DESC, id DESC;

-- name: CreateGrant :execrows
INSERT INTO delivery.repository_grants
    (id, workspace_id, repository_id, user_id, source_kind, source_id, role, extra_actions, expires_at, created_by)
SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10
WHERE EXISTS (SELECT 1 FROM access.git_principals WHERE workspace_id = $2 AND user_id = $4);

-- name: RevokeGrant :execrows
UPDATE delivery.repository_grants SET revoked_at = now()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND revoked_at IS NULL;

-- name: ProtectionRules :many
SELECT * FROM delivery.protection_rules
WHERE workspace_id = $1 AND repository_id = $2 ORDER BY pattern, id;

-- name: CreateProtectionRule :one
INSERT INTO delivery.protection_rules
    (workspace_id, repository_id, id, pattern, deny_force_push, deny_delete, require_pull_request,
     required_approvals, dismiss_stale_approvals, disallow_self_approval,
     require_conversation_resolution, require_linear_history, required_checks, bypass_user_ids)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
RETURNING *;

-- name: UpdateProtectionRule :one
-- Apply sparse patches atomically so independent concurrent edits do not overwrite each other.
UPDATE delivery.protection_rules SET
    pattern = COALESCE(sqlc.narg(pattern), pattern),
    deny_force_push = COALESCE(sqlc.narg(deny_force_push), deny_force_push),
    deny_delete = COALESCE(sqlc.narg(deny_delete), deny_delete),
    require_pull_request = COALESCE(sqlc.narg(require_pull_request), require_pull_request),
    required_approvals = COALESCE(sqlc.narg(required_approvals), required_approvals),
    dismiss_stale_approvals = COALESCE(sqlc.narg(dismiss_stale_approvals), dismiss_stale_approvals),
    disallow_self_approval = COALESCE(sqlc.narg(disallow_self_approval), disallow_self_approval),
    require_conversation_resolution = COALESCE(sqlc.narg(require_conversation_resolution), require_conversation_resolution),
    require_linear_history = COALESCE(sqlc.narg(require_linear_history), require_linear_history),
    required_checks = COALESCE(sqlc.narg(required_checks), required_checks),
    bypass_user_ids = COALESCE(sqlc.narg(bypass_user_ids), bypass_user_ids),
    updated_at = clock_timestamp()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3
RETURNING *;

-- name: DeleteProtectionRule :execrows
DELETE FROM delivery.protection_rules WHERE workspace_id = $1 AND repository_id = $2 AND id = $3;

-- name: NextPRNumber :one
INSERT INTO delivery.repository_pr_counters AS c (workspace_id, repository_id, next_number)
VALUES ($1, $2, 2)
ON CONFLICT (workspace_id, repository_id) DO UPDATE SET next_number = c.next_number + 1
RETURNING (next_number - 1)::int AS number;

-- name: CountPRMembers :one
SELECT count(*) FROM access.git_principals
WHERE workspace_id = $1 AND user_id = ANY(sqlc.arg(members)::text[]);

-- name: CreatePullRequest :one
INSERT INTO delivery.pull_requests
    (id, workspace_id, repository_id, number, author_id, title, description, state,
     source_branch, target_branch, head_oid, base_oid, merge_base_oid, current_revision_id, reviewer_ids,
     source_workspace_id, source_repository_id, confirm_public_contribution)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
RETURNING *;

-- name: CreatePullRevision :one
INSERT INTO delivery.pull_revisions
    (workspace_id, repository_id, pull_request_id, id, revision_number, head_oid, base_oid, merge_base_oid)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
RETURNING *;

-- name: PullRequest :one
SELECT sqlc.embed(p), sqlc.embed(v)
FROM delivery.pull_requests p JOIN delivery.pull_revisions v
  ON v.workspace_id = p.workspace_id AND v.repository_id = p.repository_id
 AND v.pull_request_id = p.id AND v.id = p.current_revision_id
WHERE p.workspace_id = $1 AND p.repository_id = $2 AND p.number = $3;

-- name: PullRevision :one
SELECT * FROM delivery.pull_revisions
WHERE workspace_id = $1 AND repository_id = $2 AND pull_request_id = $3 AND revision_number = $4;

-- name: ListPullRequests :many
SELECT * FROM delivery.pull_requests
WHERE workspace_id = $1 AND repository_id = $2
  AND (NOT sqlc.arg(public_only)::boolean OR (state <> 'draft' AND (source_repository_id = repository_id OR confirm_public_contribution)))
  AND (sqlc.arg(state)::text = '' OR state = sqlc.arg(state))
  AND (sqlc.arg(source_branch)::text = '' OR source_branch = sqlc.arg(source_branch))
  AND (sqlc.arg(target_branch)::text = '' OR target_branch = sqlc.arg(target_branch))
ORDER BY number DESC LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: UpdatePullRequest :one
UPDATE delivery.pull_requests SET title = $5, description = $6, state = $7, reviewer_ids = $8,
    head_oid = $9, base_oid = $10, merge_base_oid = $11, current_revision_id = $12, source_missing = $13,
    closed_at = CASE WHEN $7 = 'closed' THEN COALESCE(closed_at, now()) ELSE NULL END,
    updated_at = clock_timestamp()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND updated_at = $4
  AND state <> 'merged' AND merge_operation_id = ''
RETURNING *;

-- name: TouchPullRequest :execrows
-- Serialize review changes before claiming a merge, including changes that do not move refs.
UPDATE delivery.pull_requests SET updated_at = clock_timestamp()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND current_revision_id = $4
  AND merge_operation_id = '' AND state IN ('draft','open');

-- name: BeginPRMerge :execrows
UPDATE delivery.pull_requests SET merge_operation_id = $5, merge_actor_id = $6, merge_strategy = $7
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND updated_at = $4
  AND merge_operation_id = '' AND state = 'open' AND NOT source_missing;

-- name: RecordPRMergeCandidate :execrows
-- A delayed writer must still own the original reservation before moving the ref.
UPDATE delivery.pull_requests AS p SET merge_candidate = $5
WHERE p.workspace_id = $1 AND p.repository_id = $2 AND p.id = $3 AND merge_operation_id = $4
  AND p.source_workspace_id = sqlc.arg(source_workspace_id) AND p.source_repository_id = sqlc.arg(source_repository_id)
  AND (p.source_repository_id = p.repository_id OR (p.author_id = sqlc.arg(author_id)
       AND (NOT sqlc.arg(public_target)::boolean OR p.confirm_public_contribution)))
  AND merge_candidate IS NULL AND merge_actor_id = $6 AND merge_strategy = $7
  AND head_oid = $8 AND base_oid = $9 AND target_branch = $10 AND source_branch = $11
  AND EXISTS (SELECT 1 FROM delivery.repositories r WHERE r.workspace_id = $1 AND r.id = $2
      AND r.state = 'ready' AND r.archived_at IS NULL AND r.deleted_at IS NULL AND r.restore_operation_id = ''
      AND r.policy_version = sqlc.arg(policy_version) AND r.updated_at = sqlc.arg(repository_updated_at))
  AND NOT EXISTS (SELECT 1 FROM delivery.repository_mirrors m WHERE m.workspace_id = $1 AND m.repository_id = $2 AND m.direction = 'pull' AND m.enabled);

-- name: CancelPRMerge :execrows
-- A new candidate after the recovery snapshot may already be entering update-ref.
UPDATE delivery.pull_requests SET merge_operation_id = '', merge_actor_id = '', merge_strategy = '', merge_candidate = NULL
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND merge_operation_id = $4
  AND (merge_candidate IS NULL OR sqlc.arg(allow_candidate)::boolean);

-- name: CompletePRMerge :one
UPDATE delivery.pull_requests SET state = 'merged', merge_operation_id = '', merge_actor_id = '', merge_candidate = NULL, merge_strategy = $5,
    merge_commit_oid = $6, rebased_commits = $7, merged_by = $8, merged_at = now(), updated_at = now()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND merge_operation_id = $4
  AND merge_actor_id = $8 AND merge_strategy = $5 AND merge_candidate = sqlc.arg(candidate)::jsonb
RETURNING *;

-- name: CountUnresolvedPRThreads :one
SELECT count(*) FROM delivery.pr_threads
WHERE workspace_id = $1 AND repository_id = $2 AND pull_request_id = $3 AND resolved_at IS NULL;

-- name: ListPRThreads :many
SELECT sqlc.embed(t), sqlc.embed(c)
FROM delivery.pr_threads t JOIN delivery.pr_comments c
  ON c.workspace_id = t.workspace_id AND c.repository_id = t.repository_id
 AND c.pull_request_id = t.pull_request_id AND c.thread_id = t.id
WHERE t.workspace_id = $1 AND t.repository_id = $2 AND t.pull_request_id = $3
ORDER BY t.created_at, t.id, c.created_at, c.id;

-- name: CreatePRThread :one
INSERT INTO delivery.pr_threads
    (workspace_id, repository_id, pull_request_id, id, revision_id, head_oid, path, side, line, created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
RETURNING *;

-- name: UpdatePRThread :execrows
UPDATE delivery.pr_threads SET updated_at = clock_timestamp(),
    resolved_at = CASE WHEN sqlc.narg(resolved)::bool IS NULL THEN resolved_at
                       WHEN sqlc.narg(resolved) THEN now() ELSE NULL END,
    resolved_by = CASE WHEN sqlc.narg(resolved)::bool IS NULL THEN resolved_by
                       WHEN sqlc.narg(resolved) THEN sqlc.arg(actor)::text ELSE NULL END
WHERE workspace_id = $1 AND repository_id = $2 AND pull_request_id = $3 AND id = $4;

-- name: CreatePRComment :one
INSERT INTO delivery.pr_comments
    (workspace_id, repository_id, pull_request_id, thread_id, id, author_id, body, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,clock_timestamp(),clock_timestamp())
RETURNING *;

-- name: ListPRReviews :many
SELECT * FROM delivery.pr_reviews
WHERE workspace_id = $1 AND repository_id = $2 AND pull_request_id = $3 ORDER BY created_at, id;

-- name: CreatePRReview :one
INSERT INTO delivery.pr_reviews
    (workspace_id, repository_id, pull_request_id, id, revision_id, head_oid, reviewer_id, state, body, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,clock_timestamp())
RETURNING *;

-- name: DismissPRReview :execrows
UPDATE delivery.pr_reviews SET dismissed_at = now(), dismissed_by = sqlc.arg(actor)::text
WHERE workspace_id = $1 AND repository_id = $2 AND pull_request_id = $3 AND id = $4
  AND dismissed_at IS NULL AND (reviewer_id = sqlc.arg(actor) OR sqlc.arg(is_admin)::bool);

-- name: ListPRChecks :many
SELECT * FROM delivery.pr_checks WHERE workspace_id = $1 AND repository_id = $2
  AND pull_request_id = $3 AND head_oid = $4 ORDER BY name;

-- name: UpsertPRCheck :one
INSERT INTO delivery.pr_checks AS c
    (workspace_id, repository_id, pull_request_id, id, head_oid, name, status, summary, details_url, updated_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
ON CONFLICT (workspace_id, pull_request_id, head_oid, name) DO UPDATE SET
    status = EXCLUDED.status, summary = EXCLUDED.summary, details_url = EXCLUDED.details_url,
    updated_by = EXCLUDED.updated_by, updated_at = clock_timestamp()
WHERE c.workspace_id = EXCLUDED.workspace_id AND c.repository_id = EXCLUDED.repository_id
RETURNING *;

-- name: ListReleases :many
SELECT * FROM delivery.releases
WHERE workspace_id = $1 AND repository_id = $2 AND (NOT draft OR sqlc.arg(include_drafts)::boolean)
  AND (sqlc.arg(release_id)::text = '' OR id = sqlc.arg(release_id))
ORDER BY id DESC LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: ReleaseAttachments :many
SELECT * FROM delivery.release_attachments
WHERE workspace_id = $1 AND repository_id = $2 AND release_id = ANY(sqlc.arg(release_ids)::text[])
  AND (is_public OR sqlc.arg(include_private)::boolean)
ORDER BY id;

-- name: ReleaseAttachment :one
SELECT a.* FROM delivery.release_attachments a
JOIN delivery.releases v ON v.workspace_id = a.workspace_id AND v.repository_id = a.repository_id AND v.id = a.release_id
JOIN delivery.repositories r ON r.workspace_id = a.workspace_id AND r.id = a.repository_id
WHERE a.workspace_id = $1 AND a.repository_id = $2 AND a.release_id = $3 AND a.id = $4
  AND r.deleted_at IS NULL AND r.state = 'ready'
  AND (NOT v.draft OR sqlc.arg(include_drafts)::boolean)
  AND (sqlc.arg(include_private)::boolean OR (r.name = sqlc.arg(repo_name) AND r.visibility = 'public' AND a.is_public));

-- name: InsertRelease :one
INSERT INTO delivery.releases (id, workspace_id, repository_id, tag_name, tag_oid, commit_oid, title, body, draft, prerelease, created_by, published_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,CASE WHEN $9 THEN NULL ELSE now() END)
RETURNING *;

-- name: UpdateRelease :one
UPDATE delivery.releases
SET tag_name = $4, tag_oid = $5, commit_oid = $6, title = $7, body = $8, draft = $9, prerelease = $10,
    published_at = CASE WHEN $9 THEN NULL ELSE coalesce(published_at, now()) END, updated_at = clock_timestamp()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND updated_at = $11
RETURNING *;

-- name: DeleteRelease :one
DELETE FROM delivery.releases WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 RETURNING id;

-- name: InsertReleaseAttachment :one
INSERT INTO delivery.release_attachments (id, workspace_id, repository_id, release_id, filename, size_bytes, sha256, is_public, uploaded_by)
SELECT sqlc.arg(id), r.workspace_id, r.repository_id, r.id, sqlc.arg(filename), sqlc.arg(size_bytes), sqlc.arg(sha256), sqlc.arg(is_public), sqlc.arg(uploaded_by)
FROM delivery.releases r WHERE r.workspace_id = sqlc.arg(workspace_id) AND r.repository_id = sqlc.arg(repository_id)
  AND r.id = sqlc.arg(release_id) AND r.updated_at = sqlc.arg(release_updated_at)
RETURNING *;

-- name: TouchRelease :exec
UPDATE delivery.releases SET updated_at = clock_timestamp()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3;

-- name: DeleteReleaseAttachment :one
DELETE FROM delivery.release_attachments
WHERE workspace_id = $1 AND repository_id = $2 AND release_id = $3 AND id = $4 RETURNING id;

-- name: ListWebhooks :many
SELECT * FROM delivery.webhooks WHERE workspace_id = $1 AND repository_id = $2
  AND (sqlc.arg(hook_id)::text = '' OR id = sqlc.arg(hook_id))
ORDER BY id DESC;

-- name: InsertWebhook :one
INSERT INTO delivery.webhooks (id, workspace_id, repository_id, target_url, secret_id, requires_secret, events, active, created_by, effective_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,clock_timestamp()) RETURNING *;

-- name: UpdateWebhook :one
UPDATE delivery.webhooks SET target_url = $4, secret_id = $5, requires_secret = $6, events = $7, active = $8,
    effective_at = CASE WHEN target_url <> $4 OR events <> $7 OR active <> $8 THEN clock_timestamp() ELSE effective_at END,
    config_version = config_version + CASE WHEN target_url <> $4 OR events <> $7 OR active <> $8 THEN 1 ELSE 0 END, updated_at = clock_timestamp()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND updated_at = $9 RETURNING *;

-- name: DeleteWebhook :one
DELETE FROM delivery.webhooks WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 RETURNING id;

-- name: WebhookSubscribers :many
SELECT w.id, w.config_version FROM delivery.webhooks w JOIN delivery.repositories r ON r.workspace_id = w.workspace_id AND r.id = w.repository_id
WHERE w.workspace_id = $1 AND w.repository_id = $2 AND w.active AND r.deleted_at IS NULL AND r.state = 'ready'
  AND w.effective_at <= sqlc.arg(event_at)::timestamptz AND w.events ? sqlc.arg(event_type)::text ORDER BY w.id FOR SHARE OF w;

-- name: InsertWebhookDelivery :one
INSERT INTO delivery.webhook_deliveries (id, workspace_id, repository_id, webhook_id, event_id, event_type, payload, status, job_id, webhook_config_version)
VALUES ($1,$2,$3,$4,$5,$6,$7,'queued',0,$8)
ON CONFLICT (workspace_id, webhook_id, event_id) DO NOTHING RETURNING *;

-- name: QueueWebhookDelivery :one
UPDATE delivery.webhook_deliveries SET job_id = $5, status = 'queued', updated_at = now(), delivered_at = NULL
WHERE workspace_id = $1 AND repository_id = $2 AND webhook_id = $3 AND id = $4 RETURNING *;

-- name: LockWebhookDelivery :one
SELECT * FROM delivery.webhook_deliveries
WHERE workspace_id = $1 AND repository_id = $2 AND webhook_id = $3 AND id = $4 FOR UPDATE;

-- name: ListWebhookDeliveries :many
SELECT * FROM delivery.webhook_deliveries
WHERE workspace_id = $1 AND repository_id = $2 AND webhook_id = $3
ORDER BY id DESC LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: WebhookJob :one
-- Reclaim failed automatic retries before sending, so a concurrent manual retry
-- either owns a new job ID first or observes the original attempt in progress.
UPDATE delivery.webhook_deliveries d SET status = 'queued', updated_at = now()
FROM delivery.webhooks w, delivery.repositories r
WHERE d.workspace_id = $1 AND d.id = $2 AND d.job_id = $3 AND d.status <> 'succeeded'
  AND w.workspace_id = d.workspace_id AND w.repository_id = d.repository_id AND w.id = d.webhook_id
  AND r.workspace_id = d.workspace_id AND r.id = d.repository_id AND r.deleted_at IS NULL AND r.state = 'ready'
RETURNING sqlc.embed(d), sqlc.embed(w);

-- name: VerifyWebhookAdmission :one
SELECT w.secret_id, w.requires_secret FROM delivery.webhook_deliveries d
JOIN delivery.webhooks w ON w.workspace_id = d.workspace_id AND w.repository_id = d.repository_id AND w.id = d.webhook_id
JOIN delivery.repositories r ON r.workspace_id = d.workspace_id AND r.id = d.repository_id
WHERE d.workspace_id = $1 AND d.repository_id = $2 AND d.id = $3 AND d.job_id = $4 AND d.status = 'queued'
  AND w.active AND w.config_version = d.webhook_config_version AND w.config_version = $5
  AND w.created_by = $6 AND w.target_url = $7 AND r.deleted_at IS NULL AND r.state = 'ready';

-- name: FinishWebhookAttempt :execrows
WITH result AS (
    UPDATE delivery.webhook_deliveries
    SET status = $4, attempts = attempts + 1, last_status_code = $5, last_response_summary = $6,
        last_error = $7, duration_ms = $8, updated_at = now(), delivered_at = CASE WHEN $4 = 'succeeded' THEN now() END
    WHERE delivery.webhook_deliveries.workspace_id = $1 AND delivery.webhook_deliveries.id = $2 AND job_id = $3 AND status <> 'succeeded'
    RETURNING *
)
INSERT INTO delivery.webhook_attempts (workspace_id, repository_id, delivery_id, attempt, status_code, response_summary, error_code, duration_ms)
SELECT workspace_id, repository_id, id, attempts, last_status_code, last_response_summary, last_error, duration_ms FROM result;

-- name: HasPullMirror :one
SELECT EXISTS (SELECT 1 FROM delivery.repository_mirrors
    WHERE workspace_id = $1 AND repository_id = $2 AND direction = 'pull' AND enabled);

-- name: ListMirrors :many
SELECT * FROM delivery.repository_mirrors
WHERE workspace_id = $1 AND repository_id = $2 AND (sqlc.arg(mirror_id)::text = '' OR id = sqlc.arg(mirror_id))
ORDER BY id;

-- name: MirrorConflict :one
SELECT EXISTS (SELECT 1 FROM delivery.repository_mirrors
    WHERE workspace_id = $1 AND repository_id = $2 AND enabled AND direction <> $3);

-- name: InsertMirror :one
INSERT INTO delivery.repository_mirrors
    (workspace_id, repository_id, id, direction, remote_url, canonical_key, secret_id, requires_secret,
     auth_username, ssh_known_host, ssh_host_fingerprint, allowed_branches, allowed_tags, enabled,
     sync_interval_minutes, confirm_external_publish, created_by, scheduled_operation_id, next_sync_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
RETURNING *;

-- name: UpdateMirror :one
UPDATE delivery.repository_mirrors
SET secret_id = $4, requires_secret = $5, auth_username = $6, ssh_known_host = $7, ssh_host_fingerprint = $8,
    allowed_branches = $9, allowed_tags = $10, enabled = $11, sync_interval_minutes = $12,
    scheduled_operation_id = $13, next_sync_at = $14, updated_at = clock_timestamp()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND updated_at = $15 AND active_operation_id = ''
RETURNING *;

-- name: DeleteMirror :execrows
DELETE FROM delivery.repository_mirrors
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND updated_at = $4 AND active_operation_id = '';

-- name: LockMirrorReport :one
SELECT * FROM delivery.repository_mirrors WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 FOR UPDATE;

-- name: QueueMirror :one
UPDATE delivery.repository_mirrors
SET active_operation_id = $4, operation_actor = $5, approved_force_refs = '{}', approved_force_actions = $6, status = 'queued',
    scheduled_operation_id = '', next_sync_at = NULL, updated_at = clock_timestamp()
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND enabled AND active_operation_id = '' AND updated_at = $7
RETURNING *;

-- name: ClaimMirror :one
UPDATE delivery.repository_mirrors
SET status = 'syncing', active_operation_id = $3, scheduled_operation_id = '', next_sync_at = NULL,
    operation_actor = COALESCE(operation_actor, created_by), updated_at = clock_timestamp()
WHERE workspace_id = $1 AND id = $2 AND enabled AND
    ((status = 'queued' AND active_operation_id = $3) OR
     (status = 'idle' AND scheduled_operation_id = $3 AND next_sync_at <= now()))
RETURNING *;

-- name: PendingMirrorTimer :one
SELECT next_sync_at FROM delivery.repository_mirrors
WHERE workspace_id = $1 AND id = $2 AND scheduled_operation_id = $3
    AND enabled AND status = 'idle' AND next_sync_at IS NOT NULL;

-- name: ActiveMirror :one
SELECT * FROM delivery.repository_mirrors
WHERE workspace_id = $1 AND id = $2 AND active_operation_id = $3 AND enabled AND status = 'syncing';

-- name: FinishMirror :execrows
UPDATE delivery.repository_mirrors
SET status = $4, last_baseline = $5, last_result = $6, last_error_code = $7, last_error_message = $8,
    last_synced_at = CASE WHEN $4 = 'idle' THEN now() ELSE last_synced_at END,
    scheduled_operation_id = $9, next_sync_at = $10, updated_at = clock_timestamp(),
    active_operation_id = '', operation_actor = NULL, approved_force_refs = '{}', approved_force_actions = '[]'
WHERE workspace_id = $1 AND id = $2 AND active_operation_id = $3 AND status = 'syncing';

-- name: BackupMetadata :one
SELECT metadata::jsonb FROM delivery.repository_backup_metadata
WHERE workspace_id = $1 AND repository_id = $2;

-- name: CountPendingPushes :one
-- Only the host administrator sees this aggregate across the host's repositories.
SELECT count(*) FROM delivery.git_pushes p JOIN delivery.repositories r
    ON p.workspace_id = r.workspace_id AND p.repository_id = r.id
WHERE p.finished_at IS NULL;

-- name: InsertBackup :one
INSERT INTO delivery.repository_backups (workspace_id, repository_id, id, operation_id, trigger_kind, status, created_by, restore_source_id)
VALUES ($1, $2, $3, $4, $5, 'running', $6, $7)
RETURNING *;

-- name: ListBackups :many
SELECT * FROM delivery.repository_backups
WHERE workspace_id = $1 AND repository_id = $2 AND expired_at IS NULL
ORDER BY created_at DESC, id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetBackup :one
SELECT * FROM delivery.repository_backups
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND expired_at IS NULL;

-- name: LockRestoreSource :one
SELECT id FROM delivery.repository_backups
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND status = 'ready' AND expired_at IS NULL FOR UPDATE;

-- name: GetRestoreSource :one
-- A legacy retention sweep may already have expired a still-pinned source.
SELECT b.* FROM delivery.repository_backups b
WHERE b.workspace_id = $1 AND b.repository_id = $2 AND b.id = $3
  AND (b.expired_at IS NULL OR EXISTS (
    SELECT 1 FROM delivery.repository_backups p JOIN delivery.repositories r
      ON r.workspace_id = p.workspace_id AND r.id = p.repository_id AND r.restore_operation_id = p.operation_id
    WHERE p.workspace_id = $1 AND p.repository_id = $2 AND p.restore_source_id = b.id
      AND p.operation_id = $4 AND p.trigger_kind = 'pre_restore' AND p.status = 'running'
  ));

-- name: FinishBackup :one
UPDATE delivery.repository_backups
SET status = $4, manifest = $5, verification = $6, size_bytes = $7, error_code = $8, error_message = $9,
    finished_at = now(), verified_at = CASE WHEN $6::jsonb IS NOT NULL THEN now() END
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND operation_id = $10 AND status = 'running'
RETURNING *;

-- name: VerifyBackup :execrows
UPDATE delivery.repository_backups SET status = $4, verification = $5, verified_at = now(), error_code = $6, error_message = $7
WHERE workspace_id = $1 AND repository_id = $2 AND id = $3 AND expired_at IS NULL AND status IN ('ready','corrupted');

-- name: GetBackupSchedule :one
SELECT * FROM delivery.repository_backup_schedules WHERE workspace_id = $1 AND repository_id = $2;

-- name: PutBackupSchedule :one
INSERT INTO delivery.repository_backup_schedules (workspace_id, repository_id, enabled, interval_hours, retain_count,
    scheduled_operation_id, next_backup_at, updated_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
ON CONFLICT (workspace_id,repository_id) DO UPDATE SET
    enabled = excluded.enabled, interval_hours = excluded.interval_hours, retain_count = excluded.retain_count,
    scheduled_operation_id = excluded.scheduled_operation_id, next_backup_at = excluded.next_backup_at,
    updated_by = excluded.updated_by, updated_at = now()
RETURNING *;

-- name: AdvanceBackupSchedule :execrows
UPDATE delivery.repository_backup_schedules SET scheduled_operation_id = sqlc.arg(next_operation_id), next_backup_at = sqlc.arg(next_backup_at)
WHERE workspace_id = $1 AND repository_id = $2 AND scheduled_operation_id = $3 AND updated_by = $4
    AND enabled AND next_backup_at <= now();

-- name: CompleteScheduledBackup :one
UPDATE delivery.repository_backup_schedules SET last_backup_at = now()
WHERE workspace_id = $1 AND repository_id = $2 RETURNING retain_count;

-- name: ExpireBackups :exec
UPDATE delivery.repository_backups AS old SET expired_at = now()
WHERE old.workspace_id = $1 AND old.repository_id = $2 AND old.id IN (
    SELECT b.id FROM delivery.repository_backups b
    WHERE b.workspace_id = $1 AND b.repository_id = $2 AND b.trigger_kind = 'scheduled'
      AND b.status = 'ready' AND b.expired_at IS NULL
    ORDER BY b.created_at DESC, b.id DESC OFFSET sqlc.arg(retain_count)::int
) AND NOT EXISTS (
    SELECT 1 FROM delivery.repository_backups p WHERE p.workspace_id = $1 AND p.repository_id = $2
      AND p.trigger_kind = 'pre_restore' AND p.status = 'running' AND p.restore_source_id = old.id
);

-- name: BackupTargetTaken :one
SELECT EXISTS (SELECT 1 FROM delivery.repository_paths p WHERE p.workspace_id = $1 AND p.name = $2)
    OR EXISTS (SELECT 1 FROM delivery.repositories r WHERE r.workspace_id = $1 AND r.name = $2) AS taken;

-- name: IsRestoreTarget :one
-- Other provisioning workflows claim the clone path immediately.
SELECT NOT EXISTS (SELECT 1 FROM delivery.repository_paths WHERE workspace_id = $1 AND repository_id = $2) AS reserved;

-- name: ReleaseRestoreTarget :exec
DELETE FROM delivery.repositories r WHERE r.workspace_id = $1 AND r.id = $2 AND r.owner_id = $3
    AND r.state = 'provisioning' AND NOT EXISTS (
        SELECT 1 FROM delivery.repository_paths p WHERE p.workspace_id = $1 AND p.repository_id = $2);

-- name: DisableBackupSchedule :exec
UPDATE delivery.repository_backup_schedules
SET enabled = false, scheduled_operation_id = '', next_backup_at = NULL, updated_at = now()
WHERE workspace_id = $1 AND repository_id = $2 AND enabled
    AND (sqlc.arg(timer_id)::text = '' OR scheduled_operation_id = sqlc.arg(timer_id));

-- name: FenceRestore :execrows
UPDATE delivery.repositories AS r SET restore_operation_id = $3
WHERE r.workspace_id = $1 AND r.id = $2 AND restore_operation_id = '' AND archived_at IS NULL AND deleted_at IS NULL AND state = 'ready'
AND NOT EXISTS (SELECT 1 FROM delivery.repository_mirrors m WHERE m.workspace_id = $1 AND m.repository_id = $2 AND m.direction = 'pull' AND m.enabled);

-- name: CompleteRestore :one
UPDATE delivery.repositories SET restore_operation_id = '', default_branch = $4, updated_at = clock_timestamp()
WHERE workspace_id = $1 AND id = $2 AND restore_operation_id = $3 AND restore_operation_id <> ''
RETURNING *;

-- name: AbortRestore :execrows
UPDATE delivery.repositories SET restore_operation_id = ''
WHERE workspace_id = $1 AND id = $2 AND restore_operation_id = $3 AND restore_operation_id <> '';

-- name: InsertWebhookOutbox :execrows
INSERT INTO delivery.webhook_outbox (id, workspace_id, repository_id, event_id, event_type, payload)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (workspace_id, repository_id, event_id) DO NOTHING;

-- name: WebhookWorkspacePage :many
SELECT id FROM access.workspaces WHERE id > sqlc.arg(after_id)::text ORDER BY id LIMIT 100;

-- name: PendingWebhookOutbox :many
SELECT id FROM delivery.webhook_outbox
WHERE workspace_id = $1 AND dispatched_at IS NULL ORDER BY created_at, id LIMIT 100;

-- name: ClaimWebhookOutbox :one
UPDATE delivery.webhook_outbox SET dispatched_at = clock_timestamp()
WHERE workspace_id = $1 AND id = $2 AND dispatched_at IS NULL RETURNING *;

-- name: SetRepositoryStar :exec
INSERT INTO delivery.repository_stars (workspace_id, repository_id, user_id)
VALUES ($1, $2, $3)
ON CONFLICT (workspace_id, repository_id, user_id) DO NOTHING;

-- name: DeleteRepositoryStar :exec
DELETE FROM delivery.repository_stars
WHERE workspace_id = $1 AND repository_id = $2 AND user_id = $3;

-- name: CountRepositoryStars :one
SELECT count(*)::bigint FROM delivery.repository_stars
WHERE workspace_id = $1 AND repository_id = $2;

-- name: RepositorySocialCounts :many
SELECT
    r.id AS repository_id,
    (SELECT count(*)::bigint FROM delivery.repository_stars s WHERE s.workspace_id = r.workspace_id AND s.repository_id = r.id) AS star_count,
    (CASE WHEN sqlc.arg(actor_id)::text = '' THEN false
          ELSE EXISTS (SELECT 1 FROM delivery.repository_stars s WHERE s.workspace_id = r.workspace_id AND s.repository_id = r.id AND s.user_id = sqlc.arg(actor_id)::text)
     END)::boolean AS starred,
    (SELECT count(*)::bigint FROM delivery.repositories f
     WHERE f.fork_parent_workspace_id = r.workspace_id AND f.fork_parent_repository_id = r.id
     AND f.state = 'ready' AND f.deleted_at IS NULL
     AND (
         (sqlc.arg(actor_id)::text = '' AND f.visibility = 'public')
         OR (sqlc.arg(actor_id)::text <> '' AND delivery.can_read_repository(f.workspace_id, f.id, sqlc.arg(actor_id)::text))
     )) AS fork_count
FROM delivery.repositories r
WHERE r.workspace_id = $1 AND r.id = ANY(sqlc.arg(repository_ids)::text[]);
