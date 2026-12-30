-- +goose Up
-- Isolate module-owned tables out of public into domain-aligned PostgreSQL schemas
-- matching Go's internal/<domain>/ bounded contexts, plus a dedicated river schema.
-- After this migration, public contains zero business tables (only goose_db_version).

CREATE SCHEMA IF NOT EXISTS access;
CREATE SCHEMA IF NOT EXISTS projects;
CREATE SCHEMA IF NOT EXISTS harness;
CREATE SCHEMA IF NOT EXISTS agents;
CREATE SCHEMA IF NOT EXISTS system;
CREATE SCHEMA IF NOT EXISTS river;

-- access domain: identity, workspaces, memberships, encrypted secrets, security audit
ALTER TABLE public.workspaces SET SCHEMA access;
ALTER TABLE public.users SET SCHEMA access;
ALTER TABLE public.user_totp SET SCHEMA access;
ALTER TABLE public.user_sessions SET SCHEMA access;
ALTER TABLE public.auth_challenges SET SCHEMA access;
ALTER TABLE public.system_settings SET SCHEMA access;
ALTER TABLE public.workspace_members SET SCHEMA access;
ALTER TABLE public.secrets SET SCHEMA access;
ALTER TABLE public.audit_logs SET SCHEMA access;

-- projects domain: idea pool, categories, projects, memories, work items, sources
ALTER TABLE public.idea_categories SET SCHEMA projects;
ALTER TABLE public.ideas SET SCHEMA projects;
ALTER TABLE public.projects SET SCHEMA projects;
ALTER TABLE public.project_memories SET SCHEMA projects;
ALTER TABLE public.work_items SET SCHEMA projects;
ALTER TABLE public.project_sources SET SCHEMA projects;

-- harness domain: AI models, token metering, cloud sessions, messages, research reports
ALTER TABLE public.ai_models SET SCHEMA harness;
ALTER TABLE public.ai_usage_records SET SCHEMA harness;
ALTER TABLE public.harness_sessions SET SCHEMA harness;
ALTER TABLE public.harness_messages SET SCHEMA harness;
ALTER TABLE public.idea_research_reports SET SCHEMA harness;

-- agents domain: external agent identities, per-project grants, progress/handover reports
ALTER TABLE public.external_agents SET SCHEMA agents;
ALTER TABLE public.agent_project_grants SET SCHEMA agents;
ALTER TABLE public.agent_reports SET SCHEMA agents;

-- system domain: unified operation timeline and background task center
ALTER TABLE public.timeline_events SET SCHEMA system;
ALTER TABLE public.background_tasks SET SCHEMA system;

-- +goose Down
ALTER TABLE system.background_tasks SET SCHEMA public;
ALTER TABLE system.timeline_events SET SCHEMA public;

ALTER TABLE agents.agent_reports SET SCHEMA public;
ALTER TABLE agents.agent_project_grants SET SCHEMA public;
ALTER TABLE agents.external_agents SET SCHEMA public;

ALTER TABLE harness.idea_research_reports SET SCHEMA public;
ALTER TABLE harness.harness_messages SET SCHEMA public;
ALTER TABLE harness.harness_sessions SET SCHEMA public;
ALTER TABLE harness.ai_usage_records SET SCHEMA public;
ALTER TABLE harness.ai_models SET SCHEMA public;

ALTER TABLE projects.project_sources SET SCHEMA public;
ALTER TABLE projects.work_items SET SCHEMA public;
ALTER TABLE projects.project_memories SET SCHEMA public;
ALTER TABLE projects.projects SET SCHEMA public;
ALTER TABLE projects.ideas SET SCHEMA public;
ALTER TABLE projects.idea_categories SET SCHEMA public;

ALTER TABLE access.audit_logs SET SCHEMA public;
ALTER TABLE access.secrets SET SCHEMA public;
ALTER TABLE access.workspace_members SET SCHEMA public;
ALTER TABLE access.system_settings SET SCHEMA public;
ALTER TABLE access.auth_challenges SET SCHEMA public;
ALTER TABLE access.user_sessions SET SCHEMA public;
ALTER TABLE access.user_totp SET SCHEMA public;
ALTER TABLE access.users SET SCHEMA public;
ALTER TABLE access.workspaces SET SCHEMA public;

DROP SCHEMA IF EXISTS system;
DROP SCHEMA IF EXISTS agents;
DROP SCHEMA IF EXISTS harness;
DROP SCHEMA IF EXISTS projects;
DROP SCHEMA IF EXISTS access;
