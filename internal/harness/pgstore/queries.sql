-- Harness domain SQL queries covering AI model profiles and usage accounting.
-- Every read and write explicitly scopes by workspace_id = $1 to enforce tenant isolation.

-- name: CreateAIModel :one
INSERT INTO ai_models (
    id,
    workspace_id,
    name,
    provider,
    model_name,
    base_url,
    access_mode,
    owner_user_id,
    secret_id,
    device_label,
    enabled,
    input_cost_per_1m_micros,
    output_cost_per_1m_micros,
    cost_known,
    monthly_budget_micros,
    max_tokens_per_request,
    created_by
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
RETURNING id, workspace_id, name, provider, model_name, base_url, access_mode, owner_user_id, secret_id, device_label, enabled, input_cost_per_1m_micros, output_cost_per_1m_micros, cost_known, monthly_budget_micros, max_tokens_per_request, created_by, created_at, updated_at;

-- name: GetAIModel :one
SELECT id, workspace_id, name, provider, model_name, base_url, access_mode, owner_user_id, secret_id, device_label, enabled, input_cost_per_1m_micros, output_cost_per_1m_micros, cost_known, monthly_budget_micros, max_tokens_per_request, created_by, created_at, updated_at
FROM ai_models
WHERE workspace_id = $1 AND id = $2;

-- name: ListAIModelsVisibleToUser :many
SELECT id, workspace_id, name, provider, model_name, base_url, access_mode, owner_user_id, secret_id, device_label, enabled, input_cost_per_1m_micros, output_cost_per_1m_micros, cost_known, monthly_budget_micros, max_tokens_per_request, created_by, created_at, updated_at
FROM ai_models
WHERE workspace_id = $1
  AND (access_mode <> 'personal' OR owner_user_id = $2)
ORDER BY enabled DESC, updated_at DESC, id DESC;

-- name: UpdateAIModel :one
UPDATE ai_models
SET
    name = $3,
    model_name = $4,
    base_url = $5,
    secret_id = $6,
    device_label = $7,
    enabled = $8,
    input_cost_per_1m_micros = $9,
    output_cost_per_1m_micros = $10,
    cost_known = $11,
    monthly_budget_micros = $12,
    max_tokens_per_request = $13,
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, name, provider, model_name, base_url, access_mode, owner_user_id, secret_id, device_label, enabled, input_cost_per_1m_micros, output_cost_per_1m_micros, cost_known, monthly_budget_micros, max_tokens_per_request, created_by, created_at, updated_at;

-- name: DeleteAIModel :execrows
DELETE FROM ai_models
WHERE workspace_id = $1 AND id = $2;

-- name: InsertAIUsageRecord :one
INSERT INTO ai_usage_records (
    id,
    workspace_id,
    model_id,
    actor_id,
    operation_id,
    project_id,
    idea_id,
    provider,
    model_name,
    input_tokens,
    output_tokens,
    total_tokens,
    estimated_cost_micros,
    cost_basis,
    created_at
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING id, workspace_id, model_id, actor_id, operation_id, project_id, idea_id, provider, model_name, input_tokens, output_tokens, total_tokens, estimated_cost_micros, cost_basis, created_at;

-- name: SumModelSpendMicrosSince :one
SELECT COALESCE(SUM(estimated_cost_micros), 0)::bigint
FROM ai_usage_records
WHERE workspace_id = $1
  AND model_id = $2
  AND created_at >= $3;

-- name: SummarizeAIUsageByModel :many
SELECT
    model_id,
    provider,
    model_name,
    COUNT(*)::bigint AS request_count,
    COALESCE(SUM(input_tokens), 0)::bigint AS input_tokens,
    COALESCE(SUM(output_tokens), 0)::bigint AS output_tokens,
    COALESCE(SUM(total_tokens), 0)::bigint AS total_tokens,
    COALESCE(SUM(estimated_cost_micros), 0)::bigint AS known_cost_micros,
    COUNT(*) FILTER (WHERE estimated_cost_micros IS NULL)::bigint AS unknown_cost_requests
FROM ai_usage_records
WHERE workspace_id = $1
  AND (sqlc.narg('model_id')::text IS NULL OR model_id = sqlc.narg('model_id')::text)
  AND (sqlc.narg('project_id')::text IS NULL OR project_id = sqlc.narg('project_id')::text)
  AND (sqlc.narg('idea_id')::text IS NULL OR idea_id = sqlc.narg('idea_id')::text)
  AND (sqlc.narg('from_time')::timestamptz IS NULL OR created_at >= sqlc.narg('from_time')::timestamptz)
  AND (sqlc.narg('to_time')::timestamptz IS NULL OR created_at <= sqlc.narg('to_time')::timestamptz)
GROUP BY model_id, provider, model_name
ORDER BY total_tokens DESC, model_id ASC;
