-- +goose Up
-- Dedicated schema for the unified message center and workspace notification channels.
CREATE SCHEMA IF NOT EXISTS notify;

CREATE TABLE notify.messages (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    recipient_user_id TEXT NOT NULL REFERENCES access.users(id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK (category IN ('feedback', 'git', 'project', 'system', 'security')),
    event_type TEXT NOT NULL,
    severity TEXT NOT NULL DEFAULT 'info' CHECK (severity IN ('info', 'warn', 'critical')),
    title TEXT NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    link_path TEXT NOT NULL DEFAULT '',
    resource_type TEXT NOT NULL DEFAULT '',
    resource_id TEXT NOT NULL DEFAULT '',
    read_at TIMESTAMPTZ,
    acknowledged_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notify_messages_recipient_created
    ON notify.messages (recipient_user_id, created_at DESC, id DESC);

CREATE INDEX idx_notify_messages_recipient_ws_created
    ON notify.messages (recipient_user_id, workspace_id, created_at DESC, id DESC);

CREATE INDEX idx_notify_messages_recipient_unread
    ON notify.messages (recipient_user_id)
    WHERE read_at IS NULL;

CREATE TABLE notify.channels (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    created_by TEXT NOT NULL REFERENCES access.users(id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('feishu', 'webhook', 'email_resend', 'email_smtp')),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    events TEXT[] NOT NULL DEFAULT '{}',
    min_severity TEXT NOT NULL DEFAULT 'info' CHECK (min_severity IN ('info', 'warn', 'critical')),
    target_summary TEXT NOT NULL DEFAULT '',
    secret_envelope TEXT NOT NULL,
    last_status TEXT NOT NULL DEFAULT '' CHECK (last_status IN ('', 'succeeded', 'failed')),
    last_error TEXT NOT NULL DEFAULT '',
    last_tested_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notify_channels_workspace_created
    ON notify.channels (workspace_id, created_at DESC, id DESC);

CREATE TABLE notify.deliveries (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL REFERENCES notify.channels(id) ON DELETE CASCADE,
    message_id TEXT NOT NULL DEFAULT '',
    event_type TEXT NOT NULL,
    title TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('queued', 'succeeded', 'failed')),
    attempt_count INTEGER NOT NULL DEFAULT 0,
    http_status INTEGER NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    delivered_at TIMESTAMPTZ
);

CREATE INDEX idx_notify_deliveries_workspace_created
    ON notify.deliveries (workspace_id, created_at DESC, id DESC);

CREATE INDEX idx_notify_deliveries_channel_created
    ON notify.deliveries (workspace_id, channel_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS notify.deliveries;
DROP TABLE IF EXISTS notify.channels;
DROP TABLE IF EXISTS notify.messages;
DROP SCHEMA IF EXISTS notify;
