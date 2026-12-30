-- +goose Up
-- M1-B cloud Agent Harness schema: private user harness sessions, persisted
-- conversation messages with compaction and pinning, cited idea research reports,
-- and project memory entries carried over on idea-to-project conversion.

CREATE TABLE harness_sessions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    owner_user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    model_id TEXT NOT NULL,
    idea_id TEXT,
    project_id TEXT,
    compacted_summary TEXT NOT NULL DEFAULT '',
    compacted_before_seq INTEGER NOT NULL DEFAULT 0 CHECK (compacted_before_seq >= 0),
    total_tokens BIGINT NOT NULL DEFAULT 0 CHECK (total_tokens >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, model_id) REFERENCES ai_models (workspace_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (workspace_id, idea_id) REFERENCES ideas (workspace_id, id) ON DELETE SET NULL,
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects (workspace_id, id) ON DELETE SET NULL
);

CREATE INDEX idx_harness_sessions_workspace_owner
    ON harness_sessions (workspace_id, owner_user_id, updated_at DESC, id DESC);
CREATE INDEX idx_harness_sessions_workspace_idea
    ON harness_sessions (workspace_id, idea_id, updated_at DESC)
    WHERE idea_id IS NOT NULL;

CREATE TABLE harness_messages (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    session_id TEXT NOT NULL,
    seq INTEGER NOT NULL CHECK (seq > 0),
    role TEXT NOT NULL CHECK (role IN ('system', 'user', 'assistant', 'tool')),
    content TEXT NOT NULL,
    tool_name TEXT NOT NULL DEFAULT '',
    tool_call_id TEXT NOT NULL DEFAULT '',
    model_id TEXT,
    pinned BOOLEAN NOT NULL DEFAULT FALSE,
    token_estimate INTEGER NOT NULL DEFAULT 0 CHECK (token_estimate >= 0),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, session_id, seq),
    FOREIGN KEY (workspace_id, session_id) REFERENCES harness_sessions (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_harness_messages_session_seq
    ON harness_messages (workspace_id, session_id, seq ASC);

CREATE TABLE idea_research_reports (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    idea_id TEXT NOT NULL,
    session_id TEXT,
    task_id TEXT,
    operation_id TEXT,
    actor_id TEXT NOT NULL REFERENCES users(id),
    model_id TEXT NOT NULL,
    mode TEXT NOT NULL CHECK (mode IN ('focused', 'comprehensive')),
    topic TEXT NOT NULL,
    question TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    markdown_body TEXT NOT NULL,
    sources JSONB NOT NULL DEFAULT '[]'::jsonb,
    open_questions JSONB NOT NULL DEFAULT '[]'::jsonb,
    stop_reason TEXT NOT NULL DEFAULT 'completed'
        CHECK (stop_reason IN ('completed', 'step_limit', 'token_budget', 'timeout', 'canceled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, idea_id) REFERENCES ideas (workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, session_id) REFERENCES harness_sessions (workspace_id, id) ON DELETE SET NULL
);

CREATE INDEX idx_idea_research_reports_idea_created
    ON idea_research_reports (workspace_id, idea_id, created_at DESC, id DESC);

-- Project memory table stores original idea context, carried-over research reports
-- (marked confirmed=FALSE as reference material), and future decisions/handoffs.
CREATE TABLE project_memories (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('idea_origin', 'research_report', 'decision', 'handoff', 'note')),
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    source_type TEXT NOT NULL DEFAULT '',
    source_id TEXT NOT NULL DEFAULT '',
    confirmed BOOLEAN NOT NULL DEFAULT FALSE,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects (workspace_id, id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX idx_project_memories_source_dedup
    ON project_memories (workspace_id, project_id, source_type, source_id)
    WHERE source_id <> '';

CREATE INDEX idx_project_memories_project
    ON project_memories (workspace_id, project_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS project_memories;
DROP TABLE IF EXISTS idea_research_reports;
DROP TABLE IF EXISTS harness_messages;
DROP TABLE IF EXISTS harness_sessions;
