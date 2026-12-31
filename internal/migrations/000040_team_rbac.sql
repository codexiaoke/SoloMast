-- +goose Up
-- Multi-user account lifecycle, team workspace invitations, member groups,
-- project-level RBAC role assignments, and per-user permission overrides.

ALTER TABLE access.users
    ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE access.workspace_invitations (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    role TEXT NOT NULL CHECK (role IN ('admin', 'member')),
    account_role TEXT NOT NULL DEFAULT 'member' CHECK (account_role IN ('member', 'temporary')),
    target_username TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    account_expires_at TIMESTAMPTZ,
    created_by TEXT NOT NULL REFERENCES access.users(id),
    accepted_by TEXT REFERENCES access.users(id),
    accepted_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_workspace_invitations_workspace
    ON access.workspace_invitations (workspace_id, created_at DESC, id DESC);

CREATE TABLE access.member_groups (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, name)
);

CREATE INDEX idx_member_groups_workspace
    ON access.member_groups (workspace_id, created_at ASC, id ASC);

CREATE TABLE access.member_group_members (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    group_id TEXT NOT NULL REFERENCES access.member_groups(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES access.users(id) ON DELETE CASCADE,
    added_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (workspace_id, group_id, user_id)
);

CREATE INDEX idx_member_group_members_user
    ON access.member_group_members (workspace_id, user_id);

CREATE TABLE access.project_role_assignments (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    subject_type TEXT NOT NULL CHECK (subject_type IN ('user', 'group')),
    subject_id TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('lead', 'developer', 'operator', 'tester', 'guest')),
    expires_at TIMESTAMPTZ,
    granted_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, project_id, subject_type, subject_id, role),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects.projects (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_project_role_assignments_project
    ON access.project_role_assignments (workspace_id, project_id, created_at ASC);
CREATE INDEX idx_project_role_assignments_subject
    ON access.project_role_assignments (workspace_id, subject_type, subject_id);

CREATE TABLE access.project_permission_overrides (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    user_id TEXT NOT NULL REFERENCES access.users(id) ON DELETE CASCADE,
    permission TEXT NOT NULL,
    effect TEXT NOT NULL CHECK (effect IN ('allow', 'deny')),
    reason TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ,
    granted_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, project_id, user_id, permission),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects.projects (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_project_permission_overrides_project
    ON access.project_permission_overrides (workspace_id, project_id, user_id);

-- +goose Down
DROP TABLE IF EXISTS access.project_permission_overrides;
DROP TABLE IF EXISTS access.project_role_assignments;
DROP TABLE IF EXISTS access.member_group_members;
DROP TABLE IF EXISTS access.member_groups;
DROP TABLE IF EXISTS access.workspace_invitations;
ALTER TABLE access.users
    DROP COLUMN IF EXISTS must_change_password,
    DROP COLUMN IF EXISTS expires_at;
