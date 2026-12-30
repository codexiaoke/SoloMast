-- +goose Up
CREATE TABLE delivery.repository_pr_counters (
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    next_number INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (workspace_id, repository_id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);

CREATE TABLE delivery.pull_requests (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    number INTEGER NOT NULL CHECK (number >= 1),
    author_id TEXT NOT NULL REFERENCES access.users(id),
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 255),
    description TEXT NOT NULL DEFAULT '' CHECK (char_length(description) <= 20000),
    state TEXT NOT NULL CHECK (state IN ('draft','open','closed','merged')),
    source_branch TEXT NOT NULL,
    target_branch TEXT NOT NULL,
    head_oid TEXT NOT NULL,
    base_oid TEXT NOT NULL,
    merge_base_oid TEXT NOT NULL DEFAULT '',
    current_revision_id TEXT NOT NULL DEFAULT '',
    source_missing BOOLEAN NOT NULL DEFAULT false,
    reviewer_ids JSONB NOT NULL DEFAULT '[]',
    -- Freeze the reviewed inputs across Git I/O without keeping a transaction open.
    merge_operation_id TEXT NOT NULL DEFAULT '',
    merge_strategy TEXT NOT NULL DEFAULT '' CHECK (merge_strategy IN ('','merge','squash','rebase')),
    merge_commit_oid TEXT NOT NULL DEFAULT '',
    rebased_commits JSONB NOT NULL DEFAULT '[]',
    merged_by TEXT REFERENCES access.users(id),
    merged_at TIMESTAMPTZ,
    closed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (source_branch <> target_branch),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, repository_id, id),
    UNIQUE (workspace_id, repository_id, number),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);
CREATE UNIQUE INDEX pull_requests_open_pair ON delivery.pull_requests
    (workspace_id, repository_id, source_branch, target_branch) WHERE state IN ('draft','open');

CREATE TABLE delivery.pull_revisions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    pull_request_id TEXT NOT NULL,
    revision_number INTEGER NOT NULL CHECK (revision_number >= 1),
    head_oid TEXT NOT NULL,
    base_oid TEXT NOT NULL,
    merge_base_oid TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, pull_request_id, revision_number),
    UNIQUE (workspace_id, repository_id, pull_request_id, id, head_oid),
    FOREIGN KEY (workspace_id, repository_id, pull_request_id)
        REFERENCES delivery.pull_requests(workspace_id, repository_id, id)
);

CREATE TABLE delivery.pr_reviews (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    pull_request_id TEXT NOT NULL,
    revision_id TEXT NOT NULL,
    head_oid TEXT NOT NULL,
    reviewer_id TEXT NOT NULL REFERENCES access.users(id),
    state TEXT NOT NULL CHECK (state IN ('commented','approved','changes_requested')),
    body TEXT NOT NULL DEFAULT '' CHECK (char_length(body) <= 20000),
    dismissed_at TIMESTAMPTZ,
    dismissed_by TEXT REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, repository_id, pull_request_id)
        REFERENCES delivery.pull_requests(workspace_id, repository_id, id),
    FOREIGN KEY (workspace_id, repository_id, pull_request_id, revision_id, head_oid)
        REFERENCES delivery.pull_revisions(workspace_id, repository_id, pull_request_id, id, head_oid)
);
CREATE INDEX pr_reviews_by_pull ON delivery.pr_reviews (workspace_id, repository_id, pull_request_id, created_at, id);

CREATE TABLE delivery.pr_threads (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    pull_request_id TEXT NOT NULL,
    revision_id TEXT NOT NULL,
    head_oid TEXT NOT NULL,
    path TEXT NOT NULL DEFAULT '',
    side TEXT NOT NULL DEFAULT '' CHECK (side IN ('','left','right')),
    line INTEGER NOT NULL DEFAULT 0,
    resolved_at TIMESTAMPTZ,
    resolved_by TEXT REFERENCES access.users(id),
    created_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((path = '' AND side = '' AND line = 0) OR (path <> '' AND side <> '' AND line > 0)),
    UNIQUE (workspace_id, repository_id, pull_request_id, id),
    FOREIGN KEY (workspace_id, repository_id, pull_request_id)
        REFERENCES delivery.pull_requests(workspace_id, repository_id, id),
    FOREIGN KEY (workspace_id, repository_id, pull_request_id, revision_id, head_oid)
        REFERENCES delivery.pull_revisions(workspace_id, repository_id, pull_request_id, id, head_oid)
);
CREATE INDEX pr_threads_unresolved ON delivery.pr_threads
    (workspace_id, repository_id, pull_request_id) WHERE resolved_at IS NULL;

CREATE TABLE delivery.pr_comments (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    pull_request_id TEXT NOT NULL,
    thread_id TEXT NOT NULL,
    author_id TEXT NOT NULL REFERENCES access.users(id),
    body TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 20000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, repository_id, pull_request_id)
        REFERENCES delivery.pull_requests(workspace_id, repository_id, id),
    FOREIGN KEY (workspace_id, repository_id, pull_request_id, thread_id)
        REFERENCES delivery.pr_threads(workspace_id, repository_id, pull_request_id, id)
);
CREATE INDEX pr_comments_by_thread ON delivery.pr_comments
    (workspace_id, repository_id, pull_request_id, thread_id, created_at, id);

CREATE TABLE delivery.pr_checks (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    pull_request_id TEXT NOT NULL,
    head_oid TEXT NOT NULL,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 255),
    status TEXT NOT NULL CHECK (status IN ('pending','passed','failed')),
    summary TEXT NOT NULL DEFAULT '' CHECK (char_length(summary) <= 20000),
    details_url TEXT NOT NULL DEFAULT '',
    updated_by TEXT NOT NULL REFERENCES access.users(id),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, pull_request_id, head_oid, name),
    FOREIGN KEY (workspace_id, repository_id, pull_request_id)
        REFERENCES delivery.pull_requests(workspace_id, repository_id, id)
);

-- +goose Down
DROP TABLE delivery.pr_checks;
DROP TABLE delivery.pr_comments;
DROP TABLE delivery.pr_threads;
DROP TABLE delivery.pr_reviews;
DROP TABLE delivery.pull_revisions;
DROP TABLE delivery.pull_requests;
DROP TABLE delivery.repository_pr_counters;
