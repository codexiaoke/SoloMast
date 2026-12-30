-- +goose Up
ALTER TABLE delivery.repositories
    ADD COLUMN fork_parent_workspace_id TEXT,
    ADD COLUMN fork_parent_repository_id TEXT,
    ADD COLUMN fork_private_upstream BOOLEAN NOT NULL DEFAULT false,
    ADD CHECK ((fork_parent_workspace_id IS NULL) = (fork_parent_repository_id IS NULL)),
    ADD CHECK (fork_parent_repository_id <> id),
    ADD CHECK (NOT fork_private_upstream OR (fork_parent_repository_id IS NOT NULL AND visibility = 'private')),
    ADD FOREIGN KEY (fork_parent_workspace_id, fork_parent_repository_id)
        REFERENCES delivery.repositories(workspace_id, id);
CREATE INDEX repositories_by_parent ON delivery.repositories (fork_parent_workspace_id, fork_parent_repository_id)
    WHERE fork_parent_repository_id IS NOT NULL;

-- Keep pagination and live checks on the same authorization snapshot, including nested private forks.
-- +goose StatementBegin
CREATE FUNCTION delivery.can_read_repository(ws TEXT, repo TEXT, actor TEXT) RETURNS BOOLEAN
LANGUAGE sql STABLE AS $$
    WITH RECURSIVE lineage AS (
        SELECT r.* FROM delivery.repositories r WHERE r.workspace_id = ws AND r.id = repo
        UNION
        SELECT p.* FROM lineage c JOIN delivery.repositories p
          ON p.workspace_id = c.fork_parent_workspace_id AND p.id = c.fork_parent_repository_id
        WHERE c.fork_private_upstream
    )
    SELECT COALESCE(bool_or(NOT r.fork_private_upstream) AND bool_and(
        r.state = 'ready' AND r.deleted_at IS NULL AND (
            r.visibility = 'public' OR (
                EXISTS (SELECT 1 FROM access.git_principals m WHERE m.workspace_id = r.workspace_id AND m.user_id = actor)
                AND (r.owner_id = actor OR EXISTS (
                    SELECT 1 FROM delivery.repository_grants g
                    WHERE g.workspace_id = r.workspace_id AND g.repository_id = r.id AND g.user_id = actor
                      AND g.revoked_at IS NULL AND (g.expires_at IS NULL OR g.expires_at > now())
                      AND (g.source_kind = 'direct' OR g.source_id <> '')
                      AND (g.role <> '' OR g.extra_actions @> '["read"]')
                ))
            )
        )
    ), false) FROM lineage r
$$;
-- +goose StatementEnd

ALTER TABLE delivery.pull_requests
    ADD COLUMN source_workspace_id TEXT,
    ADD COLUMN source_repository_id TEXT,
    ADD COLUMN confirm_public_contribution BOOLEAN NOT NULL DEFAULT false;
UPDATE delivery.pull_requests SET source_workspace_id = workspace_id, source_repository_id = repository_id;
ALTER TABLE delivery.pull_requests
    ALTER COLUMN source_workspace_id SET NOT NULL,
    ALTER COLUMN source_repository_id SET NOT NULL,
    DROP CONSTRAINT pull_requests_check,
    ADD CONSTRAINT pull_requests_distinct_branches CHECK (source_repository_id <> repository_id OR source_branch <> target_branch),
    ADD FOREIGN KEY (source_workspace_id, source_repository_id) REFERENCES delivery.repositories(workspace_id, id);
DROP INDEX delivery.pull_requests_open_pair;
CREATE UNIQUE INDEX pull_requests_open_pair ON delivery.pull_requests
    (workspace_id, repository_id, source_workspace_id, source_repository_id, source_branch, target_branch)
    WHERE state IN ('draft','open');

-- +goose Down
-- Refuse a downgrade that would silently discard provenance or upstream access restrictions.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM delivery.repositories WHERE fork_parent_repository_id IS NOT NULL)
        OR EXISTS (SELECT 1 FROM delivery.pull_requests WHERE source_repository_id <> repository_id) THEN
        RAISE EXCEPTION 'Cannot downgrade while forks or cross-repository pull requests exist';
    END IF;
END $$;
-- +goose StatementEnd
DROP INDEX delivery.pull_requests_open_pair;
ALTER TABLE delivery.pull_requests
    DROP CONSTRAINT pull_requests_distinct_branches,
    ADD CHECK (source_branch <> target_branch),
    DROP COLUMN source_workspace_id,
    DROP COLUMN source_repository_id,
    DROP COLUMN confirm_public_contribution;
CREATE UNIQUE INDEX pull_requests_open_pair ON delivery.pull_requests
    (workspace_id, repository_id, source_branch, target_branch) WHERE state IN ('draft','open');
DROP FUNCTION delivery.can_read_repository(TEXT, TEXT, TEXT);
ALTER TABLE delivery.repositories
    DROP COLUMN fork_parent_workspace_id,
    DROP COLUMN fork_parent_repository_id,
    DROP COLUMN fork_private_upstream;
