-- +goose Up
CREATE TABLE delivery.repository_backups (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    trigger_kind TEXT NOT NULL CHECK (trigger_kind IN ('manual','scheduled','pre_restore')),
    status TEXT NOT NULL CHECK (status IN ('queued','running','ready','corrupted','failed')),
    operation_id TEXT NOT NULL UNIQUE,
    manifest JSONB,
    verification JSONB,
    size_bytes BIGINT NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    error_code TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL REFERENCES access.users(id),
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    expired_at TIMESTAMPTZ,
    UNIQUE (workspace_id, repository_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);

CREATE INDEX repository_backups_recent ON delivery.repository_backups
    (workspace_id, repository_id, created_at DESC, id DESC) WHERE expired_at IS NULL;

CREATE TABLE delivery.repository_backup_schedules (
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT false,
    interval_hours INTEGER NOT NULL DEFAULT 24 CHECK (interval_hours BETWEEN 1 AND 720),
    retain_count INTEGER NOT NULL DEFAULT 7 CHECK (retain_count BETWEEN 1 AND 100),
    scheduled_operation_id TEXT NOT NULL DEFAULT '',
    last_backup_at TIMESTAMPTZ,
    next_backup_at TIMESTAMPTZ,
    updated_by TEXT NOT NULL REFERENCES access.users(id),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, repository_id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);

-- One statement gives the panel a consistent projection. The host can compare it under
-- its lease without permission to read free text, credentials or external integrations.
CREATE VIEW delivery.repository_backup_metadata AS
SELECT r.workspace_id, r.id AS repository_id, jsonb_build_object(
    'protectionRules', COALESCE((SELECT jsonb_agg(jsonb_build_object(
        'pattern', p.pattern, 'denyForcePush', p.deny_force_push, 'denyDelete', p.deny_delete,
        'requirePullRequest', p.require_pull_request, 'requiredApprovals', p.required_approvals,
        'dismissStaleApprovals', p.dismiss_stale_approvals, 'disallowSelfApproval', p.disallow_self_approval,
        'requireConversationResolution', p.require_conversation_resolution, 'requireLinearHistory', p.require_linear_history,
        'requiredChecks', p.required_checks, 'bypassUserIds', p.bypass_user_ids) ORDER BY p.id)
        FROM delivery.protection_rules p WHERE p.workspace_id = r.workspace_id AND p.repository_id = r.id), '[]'),
    'pullRequests', COALESCE((SELECT jsonb_agg(jsonb_build_object(
        'number', p.number, 'state', p.state, 'headOid', p.head_oid, 'baseOid', p.base_oid,
        'sourceBranch', p.source_branch, 'targetBranch', p.target_branch, 'mergeCommitOid', p.merge_commit_oid,
        'reviews', COALESCE((SELECT jsonb_agg(jsonb_build_object('headOid', v.head_oid,
            'state', v.state, 'dismissed', v.dismissed_at IS NOT NULL) ORDER BY v.id)
            FROM delivery.pr_reviews v WHERE v.workspace_id = p.workspace_id AND v.repository_id = p.repository_id
                AND v.pull_request_id = p.id), '[]'),
        'discussions', COALESCE((SELECT jsonb_agg(jsonb_build_object('resolved', t.resolved_at IS NOT NULL,
            'commentCount', (SELECT count(*) FROM delivery.pr_comments c WHERE c.workspace_id = t.workspace_id
                AND c.repository_id = t.repository_id AND c.pull_request_id = t.pull_request_id AND c.thread_id = t.id))
            ORDER BY t.id) FROM delivery.pr_threads t WHERE t.workspace_id = p.workspace_id
                AND t.repository_id = p.repository_id AND t.pull_request_id = p.id), '[]')) ORDER BY p.number)
        FROM delivery.pull_requests p WHERE p.workspace_id = r.workspace_id AND p.repository_id = r.id), '[]'),
    'releases', COALESCE((SELECT jsonb_agg(jsonb_build_object('tagName', l.tag_name,
        'tagOid', l.tag_oid, 'commitOid', l.commit_oid, 'draft', l.draft, 'prerelease', l.prerelease,
        'attachments', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', a.id, 'sha256', a.sha256,
            'sizeBytes', a.size_bytes) ORDER BY a.id) FROM delivery.release_attachments a
            WHERE a.workspace_id = l.workspace_id AND a.repository_id = l.repository_id AND a.release_id = l.id), '[]'))
        ORDER BY l.id) FROM delivery.releases l WHERE l.workspace_id = r.workspace_id AND l.repository_id = r.id), '[]')
) AS metadata FROM delivery.repositories r;

-- +goose Down
DROP VIEW delivery.repository_backup_metadata;
DROP TABLE delivery.repository_backup_schedules;
DROP TABLE delivery.repository_backups;
