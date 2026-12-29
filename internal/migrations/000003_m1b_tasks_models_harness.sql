-- +goose Up
-- M1-B foundation schema: encrypted secret vault, unified background task center,
-- AI model management profiles, and token/cost usage tracking.

CREATE TABLE secrets (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    scope TEXT NOT NULL CHECK (scope IN ('personal', 'workspace', 'project', 'environment')),
    owner_user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('llm_api_key', 'generic')),
    description TEXT NOT NULL DEFAULT '',
    ciphertext TEXT NOT NULL,
    hint TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    CHECK ((scope = 'personal' AND owner_user_id IS NOT NULL) OR (scope <> 'personal' AND owner_user_id IS NULL))
);

-- Allow separate users to reuse personal secret names while keeping shared names unique per workspace.
CREATE UNIQUE INDEX idx_secrets_workspace_scope_name
    ON secrets (workspace_id, scope, COALESCE(owner_user_id, ''), LOWER(name));

CREATE INDEX idx_secrets_workspace_list
    ON secrets (workspace_id, scope, updated_at DESC, id DESC);

CREATE TABLE background_tasks (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    operation_id TEXT NOT NULL UNIQUE,
    kind TEXT NOT NULL,
    queue TEXT NOT NULL DEFAULT 'default',
    title TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'canceling', 'canceled', 'succeeded', 'failed')),
    current_step TEXT NOT NULL DEFAULT '',
    progress SMALLINT CHECK (progress IS NULL OR (progress >= 0 AND progress <= 100)),
    resource_type TEXT NOT NULL DEFAULT '',
    resource_id TEXT NOT NULL DEFAULT '',
    project_id TEXT,
    idea_id TEXT,
    actor_id TEXT NOT NULL REFERENCES users(id),
    river_job_id BIGINT,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    result JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_code TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    attempts INTEGER NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    cancel_requested_at TIMESTAMPTZ,
    cancel_requested_by TEXT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id)
);

CREATE INDEX idx_background_tasks_workspace_list
    ON background_tasks (workspace_id, created_at DESC, id DESC);
CREATE INDEX idx_background_tasks_workspace_status
    ON background_tasks (workspace_id, status, updated_at DESC);
CREATE INDEX idx_background_tasks_workspace_kind
    ON background_tasks (workspace_id, kind, created_at DESC);
CREATE INDEX idx_background_tasks_workspace_project
    ON background_tasks (workspace_id, project_id, created_at DESC)
    WHERE project_id IS NOT NULL;
CREATE INDEX idx_background_tasks_workspace_idea
    ON background_tasks (workspace_id, idea_id, created_at DESC)
    WHERE idea_id IS NOT NULL;

CREATE TABLE ai_models (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    provider TEXT NOT NULL CHECK (provider IN ('openai_compatible', 'anthropic', 'gemini', 'ollama')),
    model_name TEXT NOT NULL,
    base_url TEXT NOT NULL DEFAULT '',
    access_mode TEXT NOT NULL CHECK (access_mode IN ('personal', 'team', 'local')),
    owner_user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
    secret_id TEXT,
    device_label TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    input_cost_per_1m_micros BIGINT NOT NULL DEFAULT 0 CHECK (input_cost_per_1m_micros >= 0),
    output_cost_per_1m_micros BIGINT NOT NULL DEFAULT 0 CHECK (output_cost_per_1m_micros >= 0),
    cost_known BOOLEAN NOT NULL DEFAULT FALSE,
    monthly_budget_micros BIGINT CHECK (monthly_budget_micros IS NULL OR monthly_budget_micros >= 0),
    max_tokens_per_request INTEGER NOT NULL DEFAULT 4096 CHECK (max_tokens_per_request > 0),
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    -- Composite FK guarantees models can only reference secrets within the same workspace
    -- and prevents deleting a secret still referenced by a configured model.
    FOREIGN KEY (workspace_id, secret_id) REFERENCES secrets (workspace_id, id) ON DELETE RESTRICT,
    CHECK ((access_mode = 'personal' AND owner_user_id IS NOT NULL) OR (access_mode <> 'personal' AND owner_user_id IS NULL))
);

CREATE INDEX idx_ai_models_workspace_list
    ON ai_models (workspace_id, enabled DESC, updated_at DESC, id DESC);

CREATE TABLE ai_usage_records (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    model_id TEXT NOT NULL,
    actor_id TEXT NOT NULL REFERENCES users(id),
    operation_id TEXT,
    project_id TEXT,
    idea_id TEXT,
    provider TEXT NOT NULL,
    model_name TEXT NOT NULL,
    input_tokens BIGINT NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
    output_tokens BIGINT NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
    total_tokens BIGINT NOT NULL DEFAULT 0 CHECK (total_tokens >= 0),
    estimated_cost_micros BIGINT CHECK (estimated_cost_micros IS NULL OR estimated_cost_micros >= 0),
    cost_basis TEXT NOT NULL DEFAULT 'unknown' CHECK (cost_basis IN ('configured_rate', 'local_zero', 'unknown')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (workspace_id, model_id) REFERENCES ai_models (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_ai_usage_workspace_created
    ON ai_usage_records (workspace_id, created_at DESC, id DESC);
CREATE INDEX idx_ai_usage_workspace_model_created
    ON ai_usage_records (workspace_id, model_id, created_at DESC);
CREATE INDEX idx_ai_usage_workspace_actor_created
    ON ai_usage_records (workspace_id, actor_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS ai_usage_records;
DROP TABLE IF EXISTS ai_models;
DROP TABLE IF EXISTS background_tasks;
DROP TABLE IF EXISTS secrets;
